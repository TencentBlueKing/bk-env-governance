package binaryapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
)

func newTestE2BExecutor(f *fakeE2B, concurrency int) *e2bExecutor {
	clock := newFakeClock()
	return newE2BExecutor(f, "t1", concurrency, 3*time.Second, clock.now, clock.sleep)
}

func sandboxHosts(n int) []Host {
	hosts := make([]Host, 0, n)
	for i := 1; i <= n; i++ {
		hosts = append(hosts, Host{IP: fmt.Sprintf("10.200.0.%d", i), Name: fmt.Sprintf("sbx-%d", i), Ready: true})
	}
	return hosts
}

const deployDir = "/var/tmp/bkenv/t1/deploy"

func TestE2BExecutor_RunScript_Fresh(t *testing.T) {
	f := newFakeE2B()
	f.runningPolls = 2
	e := newTestE2BExecutor(f, 2)

	res, err := e.RunScript(context.Background(), ScriptRequest{
		Step: "deploy", Body: "echo hi", Timeout: 10 * time.Minute, Hosts: sandboxHosts(5),
		Env: []EnvVar{{Name: "BKENV_ACTION", Value: "create"}},
	})
	require.NoError(t, err)
	assert.Len(t, res, 5)
	assert.LessOrEqual(t, f.maxInFlight, 2, "并发不超过上限")
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("sbx-%d", i)
		assert.Equal(t, 1, f.connects[id], "同一步骤内每主机 connect 一次")
		script := string(f.sandboxes[id].files[deployDir+"/script.sh"])
		assert.Contains(t, script, fmt.Sprintf("export BKENV_HOST_IP='10.200.0.%d'", i))
		assert.Contains(t, script, "export BKENV_ACTION='create'")
		assert.True(t, strings.HasSuffix(script, "echo hi\n"))
		for _, cmd := range f.sandboxes[id].cmds {
			assert.NotContains(t, cmd, "echo hi", "脚本正文不出现在命令行")
		}
	}
}

func TestE2BExecutor_Reentry(t *testing.T) {
	zero, one := 0, 1
	cases := []struct {
		name        string
		prev        *fakeScript
		wantStarted bool
	}{
		{name: "已成功结束复用结果", prev: &fakeScript{started: true, exitCode: &zero}},
		{name: "仍在运行继续轮询", prev: &fakeScript{started: true, running: 2}},
		{name: "上次失败重新拉起", prev: &fakeScript{started: true, exitCode: &one}, wantStarted: true},
		{name: "未启动则拉起", wantStarted: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeE2B()
			if c.prev != nil {
				f.box("sbx-1").scripts[deployDir] = c.prev
			}
			e := newTestE2BExecutor(f, 1)
			_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
			require.NoError(t, err)
			_, wrote := f.sandboxes["sbx-1"].files[deployDir+"/script.sh"]
			assert.Equal(t, c.wantStarted, wrote)
			started := false
			for _, cmd := range f.sandboxes["sbx-1"].cmds {
				started = started || strings.Contains(cmd, "setsid nohup")
			}
			assert.Equal(t, c.wantStarted, started)
		})
	}
}

func TestE2BExecutor_ScriptFailure(t *testing.T) {
	f := newFakeE2B()
	f.exitFor = func(id, _ string) (int, string) {
		if id == "sbx-2" {
			return 96, "bkenv: 挂载点 /data 已被 x 占用\ntoken=abc123\n"
		}
		return 0, ""
	}
	e := newTestE2BExecutor(f, 4)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(3)})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	require.Len(t, fe.Hosts, 1)
	assert.Equal(t, "10.200.0.2", fe.Hosts[0].IP)
	assert.Equal(t, "sbx-2", fe.Hosts[0].Name)
	assert.Equal(t, 96, fe.Hosts[0].ExitCode)
	assert.Contains(t, fe.Hosts[0].Tail, "已被 x 占用")
	assert.NotContains(t, fe.Hosts[0].Tail, "abc123")
	assert.Empty(t, fe.Link)
	assert.Contains(t, err.Error(), "[10.200.0.2 (sbx-2)] 退出码 96")
}

func TestE2BExecutor_TimeoutKills(t *testing.T) {
	f := newFakeE2B()
	f.runningPolls = 1000
	f.runningLog = "starting\nwaiting db\ntoken=abc123\n"
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "sleep 1000", Timeout: 30 * time.Second, Hosts: sandboxHosts(1)})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, exitKilled, fe.Hosts[0].ExitCode)
	assert.Contains(t, fe.Hosts[0].Tail, "脚本执行超时（30s），已终止")
	assert.Contains(t, fe.Hosts[0].Tail, "waiting db", "附带超时前的脚本输出")
	assert.NotContains(t, fe.Hosts[0].Tail, "abc123", "日志经脱敏")
	assert.Contains(t, err.Error(), "退出码 137（脚本执行超时被终止或进程被强杀）")
	killed := false
	statusPolls := 0
	for _, cmd := range f.sandboxes["sbx-1"].cmds {
		if strings.Contains(cmd, "kill -9 -- \"-$P\"") {
			killed = true
			assert.Contains(t, cmd, fmt.Sprintf(`tail -n %d "$D/log"`, failureTailLines))
		}
		if strings.Contains(cmd, statusRunning) {
			statusPolls++
		}
	}
	assert.True(t, killed)
	assert.Equal(t, 11, statusPolls, "首次读状态 + 30s / 3s 次轮询")
}

func TestE2BExecutor_StateLost(t *testing.T) {
	f := newFakeE2B()
	f.runningPolls = 1
	calls := 0
	f.cmdHook = func(_, cmd string) (*e2b.RunResult, bool) {
		if strings.Contains(cmd, statusRunning) {
			calls++
			if calls > 1 {
				return &e2b.RunResult{Stdout: statusAbsent + "\nconnecting db\npassword=hunter2\n"}, true
			}
		}
		return nil, false
	}
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Contains(t, fe.Hosts[0].Reason, "异常退出")
	assert.Contains(t, fe.Hosts[0].Tail, "connecting db", "附带异常退出前的脚本输出")
	assert.NotContains(t, fe.Hosts[0].Tail, "hunter2", "日志经脱敏")
	assert.NotContains(t, err.Error(), "] 退出码", "未取得退出码时不展示退出码")
}

func TestE2BExecutor_StartFailureMergesOutput(t *testing.T) {
	f := newFakeE2B()
	f.cmdHook = func(_, cmd string) (*e2b.RunResult, bool) {
		if strings.Contains(cmd, "setsid nohup") {
			return &e2b.RunResult{ExitCode: 1, Stdout: "chmod: changing permissions: Read-only file system\n"}, true
		}
		return nil, false
	}
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "启动脚本失败（退出码 1）")
	assert.Contains(t, err.Error(), "Read-only file system")
}

func TestE2BExecutor_StatusFailureMergesOutput(t *testing.T) {
	f := newFakeE2B()
	f.cmdHook = func(_, cmd string) (*e2b.RunResult, bool) {
		if strings.Contains(cmd, statusRunning) {
			return &e2b.RunResult{ExitCode: 2, Stdout: "out-detail\n", Stderr: "err-detail\n"}, true
		}
		return nil, false
	}
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取脚本状态失败（退出码 2）")
	assert.Contains(t, err.Error(), "out-detail")
	assert.Contains(t, err.Error(), "err-detail")
}

func TestE2BExecutor_ReconnectOnUnauthorized(t *testing.T) {
	f := newFakeE2B()
	f.unauthorized = 1
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
	require.NoError(t, err)
	assert.Equal(t, 2, f.connects["sbx-1"], "401 / 403 时重新 connect 一次")
}

func TestE2BExecutor_UnauthorizedTwiceFails(t *testing.T) {
	e := newTestE2BExecutor(newFakeE2B(), 1)
	sess := &alwaysUnauthorized{}
	e.connector = staticConnector{sess}
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(1)})
	require.Error(t, err)
	assert.Equal(t, 2, sess.runs, "只重试一次")
}

type alwaysUnauthorized struct{ runs int }

func (a *alwaysUnauthorized) Run(context.Context, string, time.Duration) (*e2b.RunResult, error) {
	a.runs++
	return nil, e2b.ErrUnauthorized
}

func (a *alwaysUnauthorized) WriteFile(context.Context, string, []byte) error { return nil }

type staticConnector struct{ s sandboxSession }

func (c staticConnector) connect(context.Context, string) (sandboxSession, error) { return c.s, nil }

func TestE2BExecutor_ConnectFailureHint(t *testing.T) {
	f := newFakeE2B()
	f.connectErr = e2b.ErrSandboxNotFound
	e := newTestE2BExecutor(f, 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: sandboxHosts(2)})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Len(t, fe.Hosts, 2)
	assert.Equal(t, "sbx-1", fe.Hosts[0].Name)
	assert.Equal(t, "E2B 通道执行失败", fe.Hosts[0].Reason)
	assert.Contains(t, err.Error(), "[10.200.0.1 (sbx-1)] E2B 通道执行失败:\n连接沙箱 sbx-1 失败")
	assert.Contains(t, err.Error(), unreachableHint)
	assert.NotContains(t, err.Error(), "退出码 -1")
}

func TestE2BExecutor_MissingSandboxName(t *testing.T) {
	e := newTestE2BExecutor(newFakeE2B(), 1)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: []Host{{IP: "10.0.0.1"}}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sandboxID")
}

func TestE2BExecutor_WriteFiles(t *testing.T) {
	f := newFakeE2B()
	e := newTestE2BExecutor(f, 2)
	files := []FileSpec{
		{Path: "/data/conf/a.yaml", Mode: "0600", Content: []byte("secret: 1")},
		{Path: "/data/b.json", Mode: "0644", Content: []byte("{}")},
	}
	require.NoError(t, e.WriteFiles(context.Background(), "push_config", sandboxHosts(2), files))
	for _, id := range []string{"sbx-1", "sbx-2"} {
		b := f.sandboxes[id]
		assert.Equal(t, []byte("secret: 1"), b.files["/data/conf/a.yaml.bkenv.tmp"])
		assert.Equal(t, []byte("{}"), b.files["/data/b.json.bkenv.tmp"])
		require.Len(t, b.cmds, 2)
		assert.Contains(t, b.cmds[0], "mkdir -p '/data/conf' || ")
		assert.Contains(t, b.cmds[0], "mkdir -p '/data' || ")
		assert.Contains(t, b.cmds[1], "mv -f '/data/conf/a.yaml.bkenv.tmp' '/data/conf/a.yaml'")
		for _, cmd := range b.cmds {
			assert.NotContains(t, cmd, "secret", "文件内容不出现在命令行")
		}
	}
	assert.NoError(t, e.WriteFiles(context.Background(), "push_config", sandboxHosts(1), nil))
}

func TestE2BExecutor_WriteFilesCommandFailure(t *testing.T) {
	f := newFakeE2B()
	f.cmdHook = func(_, cmd string) (*e2b.RunResult, bool) {
		if strings.Contains(cmd, "mkdir -p") {
			return &e2b.RunResult{ExitCode: 1, Stderr: "mkdir: Permission denied"}, true
		}
		return nil, false
	}
	e := newTestE2BExecutor(f, 1)
	err := e.WriteFiles(context.Background(), "push_config", sandboxHosts(1), []FileSpec{{Path: "/data/a", Mode: "0644"}})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Contains(t, fe.Hosts[0].Tail, "Permission denied")
	assert.Empty(t, f.sandboxes["sbx-1"].files)
}

func TestE2BConnectorAdapter(t *testing.T) {
	_, err := e2bConnector{client: errClient{}}.connect(context.Background(), "x")
	assert.True(t, errors.Is(err, e2b.ErrSandboxNotFound))
}

type errClient struct{}

func (errClient) ConnectSandbox(context.Context, string) (*e2b.Session, error) {
	return nil, e2b.ErrSandboxNotFound
}
