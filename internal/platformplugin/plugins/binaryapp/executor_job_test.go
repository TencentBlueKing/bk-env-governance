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

	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

func newTestJobExecutor(f *fakeJOB) *jobExecutor {
	clock := newFakeClock()
	return &jobExecutor{
		client: f, bizID: 2, taskID: "t1", account: "root", pollInterval: 3 * time.Second,
		webURLTmpl: "https://job.example.com/biz/{bk_biz_id}/execute/task/{job_instance_id}",
		now:        clock.now, sleep: clock.sleep,
	}
}

var cvmHosts = []Host{
	{BkHostID: 11, BkCloudID: 0, IP: "10.0.0.1", CloudInstID: "ins-1"},
	{BkHostID: 12, BkCloudID: 0, IP: "10.0.0.2", CloudInstID: "ins-2"},
}

func TestJobExecutor_RunScript_SingleJobAllHosts(t *testing.T) {
	f := newFakeJOB()
	f.runningPolls = 2
	e := newTestJobExecutor(f)

	res, err := e.RunScript(context.Background(), ScriptRequest{
		Step: "deploy", Body: "echo hi", Timeout: 600 * time.Second, Hosts: cvmHosts,
		Env: []EnvVar{{Name: "BKENV_ACTION", Value: "create"}},
	})
	require.NoError(t, err)
	require.Len(t, f.scripts, 1)
	req := f.scripts[0]
	assert.Equal(t, "bkenv-t1-deploy", req.TaskName)
	assert.Equal(t, 600, req.Timeout)
	assert.Equal(t, "root", req.Account)
	assert.Equal(t, int64(2), req.BizID)
	assert.Equal(t, []job.Host{{HostID: 11, IP: "10.0.0.1"}, {HostID: 12, IP: "10.0.0.2"}}, req.Hosts)
	assert.Contains(t, req.Script, "export BKENV_HOST_IPS='10.0.0.1 10.0.0.2'")
	assert.Contains(t, req.Script, "export BKENV_ACTION='create'")
	assert.True(t, strings.HasSuffix(req.Script, "echo hi\n"))
	assert.Equal(t, []HostResult{{IP: "10.0.0.1"}, {IP: "10.0.0.2"}}, res)
}

func TestJobExecutor_IPListFallback(t *testing.T) {
	f := newFakeJOB()
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{
		Step: "deploy", Body: "true", Timeout: time.Minute,
		Hosts: []Host{{BkCloudID: 3, IP: "10.0.0.9"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []job.Host{{CloudID: 3, IP: "10.0.0.9"}}, f.scripts[0].Hosts)
}

func TestJobExecutor_ResumeRunningJob(t *testing.T) {
	f := newFakeJOB()
	f.jobs[7] = &fakeJob{id: 7, name: "bkenv-t1-deploy", hosts: []job.Host{{HostID: 11, IP: "10.0.0.1"}}}
	f.runningPolls = 1
	f.existing = []job.JobInstance{{JobInstanceID: 7, Name: "bkenv-t1-deploy", CreateTime: 1}}
	e := newTestJobExecutor(f)

	res, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "true", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	require.NoError(t, err)
	assert.Empty(t, f.scripts, "同名作业运行中不应重复下发")
	assert.Equal(t, []HostResult{{IP: "10.0.0.1"}}, res)
}

func TestJobExecutor_ResumeSucceededJob(t *testing.T) {
	f := newFakeJOB()
	f.jobs[7] = &fakeJob{id: 7, name: "bkenv-t1-deploy", hosts: []job.Host{{HostID: 11}}}
	f.existing = []job.JobInstance{
		{JobInstanceID: 5, Name: "bkenv-t1-deploy", CreateTime: 1},
		{JobInstanceID: 7, Name: "bkenv-t1-deploy", CreateTime: 2},
	}
	f.statuses[5] = &job.InstanceStatus{Finished: true, Status: job.StatusFailed}
	e := newTestJobExecutor(f)

	res, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "true", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	require.NoError(t, err)
	assert.Empty(t, f.scripts, "取最新的同名作业（已成功）复用结果")
	assert.Equal(t, []HostResult{{IP: "10.0.0.1"}}, res, "缺 IP 时按 bk_host_id 回填")
}

func TestJobExecutor_ResubmitAfterFailedJob(t *testing.T) {
	f := newFakeJOB()
	f.existing = []job.JobInstance{{JobInstanceID: 5, Name: "bkenv-t1-deploy", CreateTime: 1}}
	f.statuses[5] = &job.InstanceStatus{Finished: true, Status: job.StatusFailed}
	e := newTestJobExecutor(f)

	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "true", Timeout: time.Minute, Hosts: cvmHosts})
	require.NoError(t, err)
	assert.Len(t, f.scripts, 1, "上次失败的同名作业应重新下发")
}

func TestJobExecutor_FailureDiagnostics(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "boom"
	f.failExit = 3
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("line-%d", i))
	}
	lines = append(lines, "password=hunter2")
	f.logs["10.0.0.1"] = strings.Join(lines, "\n")
	e := newTestJobExecutor(f)

	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "boom", Timeout: time.Minute, Hosts: cvmHosts})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, "https://job.example.com/biz/2/execute/task/101", fe.Link)
	require.Len(t, fe.Hosts, 2)
	assert.Equal(t, "10.0.0.1", fe.Hosts[0].IP)
	assert.Equal(t, 3, fe.Hosts[0].ExitCode)
	tail := strings.Split(fe.Hosts[0].Tail, "\n")
	assert.Len(t, tail, failureTailLines)
	assert.Equal(t, "line-12", tail[0])
	assert.NotContains(t, fe.Hosts[0].Tail, "hunter2")
	assert.Contains(t, err.Error(), "作业详情：https://job.example.com/biz/2/execute/task/101")
	assert.Contains(t, err.Error(), "[10.0.0.2] 退出码 3")
	require.Len(t, f.logReqs, 1)
	assert.Len(t, f.logReqs[0], 2)
}

func TestJobExecutor_AgentAbnormalHint(t *testing.T) {
	f := newFakeJOB()
	f.jobs[9] = &fakeJob{id: 9}
	f.existing = []job.JobInstance{{JobInstanceID: 9, Name: "bkenv-t1-deploy"}}
	f.statuses[9] = &job.InstanceStatus{Status: job.StatusRunning}
	calls := 0
	e := newTestJobExecutor(f)
	e.sleep = func(context.Context, time.Duration) error {
		calls++
		f.statuses[9] = &job.InstanceStatus{Finished: true, Status: job.StatusFailed, Steps: []job.StepStatus{{
			Hosts: []job.HostResult{{HostID: 11, Status: 2}},
		}}}
		return nil
	}
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "true", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, 1, calls)
	assert.Equal(t, "10.0.0.1", fe.Hosts[0].IP)
	assert.Equal(t, "JOB 主机状态 2（无效的执行对象）", fe.Hosts[0].Reason)
	assert.Contains(t, fe.Hosts[0].Tail, unreachableHint)
	assert.NotContains(t, err.Error(), "退出码 0", "未执行脚本时不展示退出码")
}

func TestJobExecutor_ScriptTimeoutStatus(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "sleep"
	f.failStatus = job.HostStatusScriptTimeout
	f.logs["10.0.0.1"] = "starting\nwaiting db\npassword=hunter2"
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "start", Body: "sleep 1000", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, "JOB 主机状态 102（脚本执行超时）", fe.Hosts[0].Reason)
	assert.Contains(t, fe.Hosts[0].Tail, "waiting db", "附带超时前的脚本输出")
	assert.NotContains(t, fe.Hosts[0].Tail, "hunter2")
	assert.NotContains(t, fe.Hosts[0].Tail, unreachableHint, "超时不是载体不可达")
	assert.Contains(t, err.Error(), "[10.0.0.1] JOB 主机状态 102（脚本执行超时）:\nstarting")
}

func TestJobExecutor_LogFetchFailureHint(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "boom"
	f.failExit = 3
	f.logErr = errors.New("gateway 502 token=abc123")
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "start", Body: "boom", Timeout: time.Minute, Hosts: cvmHosts})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	require.Len(t, fe.Hosts, 2)
	for _, h := range fe.Hosts {
		assert.Equal(t, 3, h.ExitCode)
		assert.Contains(t, h.Tail, "拉取主机日志失败")
		assert.Contains(t, h.Tail, "gateway 502")
		assert.NotContains(t, h.Tail, "abc123")
	}
}

func TestJobExecutor_FailureShowsInstanceName(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "boom"
	f.failExit = 3
	e := newTestJobExecutor(f)
	hosts := []Host{{IP: "10.200.0.1", Name: "sbx-1"}}
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "start", Body: "boom", Timeout: time.Minute, Hosts: hosts})
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, "sbx-1", fe.Hosts[0].Name)
	assert.Contains(t, err.Error(), "[10.200.0.1 (sbx-1)] 退出码 3")
}

func TestJobExecutor_FailureWithoutSteps(t *testing.T) {
	f := newFakeJOB()
	f.statuses[101] = &job.InstanceStatus{Finished: true, Status: job.StatusAbnormal}
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "true", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[-] 作业状态 9")
	assert.NotContains(t, err.Error(), "退出码")
}

func TestJobExecutor_HostIPUnresolvedMessage(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "x"
	f.failExit = exitHostIPUnresolved
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: cvmHosts[:1]})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "无法确定本机 IP")
}

func TestJobExecutor_SubmitError(t *testing.T) {
	f := newFakeJOB()
	f.submitErr = errors.New("gateway down")
	e := newTestJobExecutor(f)
	_, err := e.RunScript(context.Background(), ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: cvmHosts})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bkenv-t1-deploy")
}

func TestJobExecutor_WriteFiles(t *testing.T) {
	f := newFakeJOB()
	e := newTestJobExecutor(f)
	files := []FileSpec{
		{Path: "/data/app/conf/a.yaml", Mode: "0644", Content: []byte("a")},
		{Path: "/data/app/zone.json", Mode: "0600", Content: []byte("z")},
		{Path: "/data/app/conf/b.yaml", Mode: "0644", Content: []byte("b")},
	}
	require.NoError(t, e.WriteFiles(context.Background(), "push_config", cvmHosts, files))

	require.Len(t, f.pushes, 2)
	assert.Equal(t, "bkenv-t1-push_config-push-1", f.pushes[0].TaskName)
	assert.Equal(t, "/data/app/conf", f.pushes[0].TargetPath)
	assert.Equal(t, []job.ConfigFile{
		{Name: "a.yaml.bkenv.tmp", Content: []byte("a")}, {Name: "b.yaml.bkenv.tmp", Content: []byte("b")},
	}, f.pushes[0].Files)
	assert.Equal(t, "bkenv-t1-push_config-push-2", f.pushes[1].TaskName)
	assert.Equal(t, "/data/app", f.pushes[1].TargetPath)

	require.Len(t, f.scripts, 1)
	assert.Equal(t, "bkenv-t1-push_config-mv", f.scripts[0].TaskName)
	assert.Contains(t, f.scripts[0].Script, "mv -f '/data/app/zone.json.bkenv.tmp' '/data/app/zone.json'")
	assert.Contains(t, f.scripts[0].Script, "chmod 0600 '/data/app/zone.json.bkenv.tmp'")

	assert.NoError(t, e.WriteFiles(context.Background(), "push_config", cvmHosts, nil))
	assert.Len(t, f.pushes, 2, "无文件时不下发")
}

func TestJobExecutor_TransferFile(t *testing.T) {
	f := newFakeJOB()
	e := newTestJobExecutor(f)
	src := job.FileSource{FileSourceCode: "repo", Path: "generic/app-1.tgz"}
	require.NoError(t, e.TransferFile(context.Background(), "prepare_package", cvmHosts, src, "/data/.bkenv-tmp/t1", transferTimeout))
	require.Len(t, f.transfers, 1)
	req := f.transfers[0]
	assert.Equal(t, "bkenv-t1-prepare_package-transfer", req.TaskName)
	assert.Equal(t, 1500, req.Timeout)
	assert.Equal(t, "/data/.bkenv-tmp/t1", req.TargetPath)
	assert.Equal(t, src, req.Source)
}

func TestJobExecutor_ContextCanceled(t *testing.T) {
	f := newFakeJOB()
	f.runningPolls = 100
	e := newTestJobExecutor(f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.RunScript(ctx, ScriptRequest{Step: "deploy", Body: "x", Timeout: time.Minute, Hosts: cvmHosts})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestHostFailureError_Error(t *testing.T) {
	cases := []struct {
		name    string
		err     *HostFailureError
		want    []string
		notWant []string
	}{
		{
			name: "挂载步骤的内置退出码附带语义",
			err: &HostFailureError{Step: "prepare_package", Hosts: []HostResult{
				{IP: "10.0.0.1", ExitCode: exitMountPointBusy, Tail: "bkenv: 挂载点 /data 已被 x 占用"},
				{IP: "10.0.0.2", ExitCode: exitVersionDirAbsent},
			}},
			want: []string{
				"步骤 prepare_package（挂载 CFS 包目录）在 2 台主机执行失败",
				"[10.0.0.1] 退出码 96（挂载点已被其他源占用）:\nbkenv: 挂载点 /data 已被 x 占用",
				"[10.0.0.2] 退出码 98（CFS 版本目录不存在）",
			},
		},
		{
			name: "用户脚本的 96 / 98 不附加挂载语义",
			err: &HostFailureError{Step: "start", Hosts: []HostResult{
				{IP: "10.0.0.1", ExitCode: exitMountPointBusy}, {IP: "10.0.0.2", ExitCode: exitVersionDirAbsent},
			}},
			want:    []string{"步骤 start 在 2 台主机执行失败", "[10.0.0.1] 退出码 96", "[10.0.0.2] 退出码 98"},
			notWant: []string{"挂载点", "版本目录"},
		},
		{
			name: "97 与 137 对所有步骤附带语义",
			err: &HostFailureError{Step: "start", Hosts: []HostResult{
				{IP: "10.0.0.1", ExitCode: exitHostIPUnresolved},
				{IP: "10.0.0.2", ExitCode: exitKilled, Tail: "脚本执行超时（30s），已终止\nwaiting db"},
			}},
			want: []string{
				"[10.0.0.1] 退出码 97（无法确定本机 IP）",
				"[10.0.0.2] 退出码 137（脚本执行超时被终止或进程被强杀）:\n脚本执行超时（30s），已终止\nwaiting db",
			},
		},
		{
			name: "通道异常展示原因而非退出码",
			err: &HostFailureError{Step: "start", Hosts: []HostResult{
				{IP: "10.200.0.1", Name: "sbx-1", Reason: "E2B 通道执行失败", Tail: "连接沙箱 sbx-1 失败"},
			}},
			want:    []string{"[10.200.0.1 (sbx-1)] E2B 通道执行失败:\n连接沙箱 sbx-1 失败"},
			notWant: []string{"退出码"},
		},
		{
			name:    "无 IP 时回退展示实例名",
			err:     &HostFailureError{Step: "start", Hosts: []HostResult{{Name: "sbx-2", ExitCode: 3}}},
			want:    []string{"\n[sbx-2] 退出码 3"},
			notWant: []string{"[ ("},
		},
		{
			name: "平台子步骤展示阶段名称",
			err: &HostFailureError{Step: "push_config-mv", Link: "https://job/1", Hosts: []HostResult{
				{IP: "10.0.0.1", ExitCode: 1},
			}},
			want: []string{"步骤 push_config-mv（配置文件原子替换）在 1 台主机执行失败（作业详情：https://job/1）"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			msg := c.err.Error()
			for _, w := range c.want {
				assert.Contains(t, msg, w)
			}
			for _, w := range c.notWant {
				assert.NotContains(t, msg, w)
			}
		})
	}
}

func TestStageName(t *testing.T) {
	cases := map[string]string{
		"prepare_package":          "挂载 CFS 包目录",
		"prepare_package-transfer": "分发制品包",
		"prepare_package-mv":       "制品包落位",
		"push_config":              "下发配置文件",
		"push_config-push-2":       "上传配置文件",
		"push_config-mv":           "配置文件原子替换",
		"cleanup":                  "卸载 CFS 挂载",
		"start":                    "",
	}
	for step, want := range cases {
		assert.Equal(t, want, stageName(step), step)
	}
}

func TestJobExecutor_RunScriptDetailed_CollectsRedactedLogs(t *testing.T) {
	f := newFakeJOB()
	f.logs["10.0.0.1"] = "line-a\ntoken=abc123456\nline-b"
	f.logs["10.0.0.2"] = "ok-2"
	e := newTestJobExecutor(f)

	res, err := e.RunScriptDetailed(context.Background(), ScriptRequest{
		Step: "op-check", Body: "echo ok", Timeout: time.Minute, Hosts: cvmHosts,
		Args: []string{"--check"}, CollectLogs: true, LogTailLines: 10,
	})
	require.NoError(t, err)
	assert.Equal(t, "https://job.example.com/biz/2/execute/task/101", res.JobLink)
	require.Len(t, res.Hosts, 2)
	assert.Contains(t, res.Hosts[0].Tail, "line-a")
	assert.NotContains(t, res.Hosts[0].Tail, "abc123456")
	assert.Equal(t, "ok-2", res.Hosts[1].Tail)
	assert.Contains(t, f.scripts[0].Script, "set -- '--check'")
}
