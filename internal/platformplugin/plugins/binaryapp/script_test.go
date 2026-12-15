package binaryapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runBash(t *testing.T, script string, env ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr)
		return string(out), exitErr.ExitCode()
	}
	return string(out), 0
}

func assertBashSyntax(t *testing.T, name, script string) {
	t.Helper()
	cmd := exec.Command("bash", "-n")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	assert.NoError(t, err, "%s 语法错误: %s\n%s", name, out, script)
}

func TestShellQuote(t *testing.T) {
	cases := []string{"plain", "it's", "a\nb", "$HOME `id` $(id)", "", `\"'\'`}
	for _, c := range cases {
		out, code := runBash(t, "printf '%s' "+shellQuote(c))
		require.Equal(t, 0, code)
		assert.Equal(t, c, out)
	}
}

func TestE2BScript(t *testing.T) {
	env := []EnvVar{{Name: "BKENV_A", Value: "x'y"}, {Name: "BKENV_B", Value: "$(id)"}}
	s := e2bScript(env, "10.0.0.1", `echo "$BKENV_A|$BKENV_B|$BKENV_HOST_IP|$(pwd)"`)
	assert.True(t, strings.HasPrefix(s, "#!/bin/bash\ncd / || exit 1\n"))
	out, code := runBash(t, s)
	require.Equal(t, 0, code)
	assert.Equal(t, "x'y|$(id)|10.0.0.1|/\n", out)
}

func fakeIPCommand(t *testing.T, addrs ...string) string {
	t.Helper()
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("#!/bin/bash\n")
	for i, a := range addrs {
		b.WriteString("echo '")
		b.WriteString(strings.Repeat("x", i+1))
		b.WriteString(": eth0    inet ")
		b.WriteString(a)
		b.WriteString("/24 brd 10.0.0.255 scope global eth0'\n")
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ip"), []byte(b.String()), 0o755))
	return "PATH=" + dir + ":" + os.Getenv("PATH")
}

func TestJobScript_ResolvesHostIP(t *testing.T) {
	env := []EnvVar{{Name: "BKENV_A", Value: "a"}}
	s := jobScript(env, []string{"10.0.0.1", "10.0.0.2"}, `echo "$BKENV_HOST_IP|$BKENV_HOST_IPS|$BKENV_A"`)
	assert.True(t, strings.HasPrefix(s, "#!/bin/bash\ncd / || exit 1\n"))
	assert.Contains(t, s, "ip -o -4 addr show")

	out, code := runBash(t, s, fakeIPCommand(t, "127.0.0.1", "10.0.0.2"))
	require.Equal(t, 0, code, out)
	assert.Equal(t, "10.0.0.2|10.0.0.1 10.0.0.2|a\n", out)
}

func TestJobScript_NoMatchExit97(t *testing.T) {
	s := jobScript(nil, []string{"10.0.0.1"}, "echo should-not-run")
	out, code := runBash(t, s, fakeIPCommand(t, "127.0.0.1", "192.168.1.1"))
	assert.Equal(t, exitHostIPUnresolved, code)
	assert.Contains(t, out, "无法确定本机 IP")
	assert.NotContains(t, out, "should-not-run")
}

func TestStateDir(t *testing.T) {
	assert.Equal(t, "/var/tmp/bkenv/task-1/deploy", stateDir("task-1", "deploy"))
}

func TestStartCommand(t *testing.T) {
	s := startCommand("/var/tmp/bkenv/t/s")
	for _, want := range []string{
		"D='/var/tmp/bkenv/t/s'",
		`chmod 0700 "$D"`,
		`rm -f "$D/exit" "$D/exit.tmp" "$D/log"`,
		`chmod 0700 "$D/script.sh"`,
		`: > "$D/pid"`,
		"find '/var/tmp/bkenv' -mindepth 1 -maxdepth 1 -type d -mtime +7",
		"setsid nohup bash -c",
		`mv -f "$1/exit.tmp" "$1/exit"`,
		`echo $! > "$D/pid"`,
	} {
		assert.Contains(t, s, want)
	}
}

func TestStatusCommand(t *testing.T) {
	dir := t.TempDir()
	cmd := statusCommand(dir, 2)

	out, _ := runBash(t, cmd)
	st, err := parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, stateAbsent, st.state)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "pid"), nil, 0o600))
	out, _ = runBash(t, cmd)
	st, err = parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, stateRunning, st.state, "pid 占位为空视为启动中")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "pid"), []byte("999999\n"), 0o600))
	out, _ = runBash(t, cmd)
	st, err = parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, stateAbsent, st.state, "进程已不存在且无 exit")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(os.Getpid())), 0o600))
	out, _ = runBash(t, cmd)
	st, err = parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, stateRunning, st.state)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "exit"), []byte("3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "log"), []byte("l1\nl2\nl3\n"), 0o600))
	out, _ = runBash(t, cmd)
	st, err = parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, runState{state: stateExited, exitCode: 3, tail: "l2\nl3\n"}, st)
}

func TestStatusCommand_AbsentWithLog(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pid"), []byte("999999\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "log"), []byte("l1\nl2\nl3\n"), 0o600))
	out, _ := runBash(t, statusCommand(dir, 2))
	st, err := parseStatus(out)
	require.NoError(t, err)
	assert.Equal(t, runState{state: stateAbsent, tail: "l2\nl3\n"}, st, "无退出码时附带 log 末尾")
}

func TestKillCommand(t *testing.T) {
	dir := t.TempDir()
	sleeper := exec.Command("sleep", "30")
	require.NoError(t, sleeper.Start())
	t.Cleanup(func() { _ = sleeper.Process.Kill() })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(sleeper.Process.Pid)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "log"), []byte("l1\nl2\nl3\n"), 0o600))

	out, code := runBash(t, killCommand(dir, 2))
	require.Equal(t, 0, code)
	assert.Equal(t, "l2\nl3\n", out, "终止后输出 log 末尾")
	err := sleeper.Wait()
	assert.Error(t, err, "进程应被终止")
	data, err := os.ReadFile(filepath.Join(dir, "exit"))
	require.NoError(t, err)
	assert.Equal(t, "137\n", string(data))
}

func TestFailFunc_KeepsExitCode(t *testing.T) {
	out, code := runBash(t, failFunc+"(exit 7) || __bkenv_fail "+shellQuote("挂载 NFS 1.1.1.1:/a 到 /data 失败")+"\necho unreachable\n")
	assert.Equal(t, 7, code, "保留失败命令的退出码")
	assert.Equal(t, "bkenv: 挂载 NFS 1.1.1.1:/a 到 /data 失败\n", out)

	_, code = runBash(t, failFunc+`(exit 7) || __bkenv_fail "目录 $(dirname /a/b) 失败"`+"\n")
	assert.Equal(t, 1, code, "参数含命令替换导致 $? 为 0 时仍以非 0 退出")
}

func TestParseStatus(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    runState
		wantErr bool
	}{
		{name: "running", in: "bkenv-status:running\n", want: runState{state: stateRunning}},
		{name: "absent", in: "bkenv-status:absent", want: runState{state: stateAbsent}},
		{name: "absent 带日志", in: "bkenv-status:absent\nlast\n", want: runState{state: stateAbsent, tail: "last\n"}},
		{name: "exit", in: "bkenv-status:exit:96\nbusy\n", want: runState{state: stateExited, exitCode: 96, tail: "busy\n"}},
		{name: "exit 无日志", in: "bkenv-status:exit:0", want: runState{state: stateExited}},
		{name: "退出码非数字", in: "bkenv-status:exit:x\n", wantErr: true},
		{name: "未知输出", in: "bash: no such file\n", wantErr: true},
		{name: "空输出", in: "", wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseStatus(c.in)
			if c.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestPlaceFilesScript(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "conf", "a b.conf")
	b := filepath.Join(dir, "conf", "it's.yaml")
	files := []FileSpec{{Path: a, Mode: "0600"}, {Path: b, Mode: "0644"}}

	_, code := runBash(t, mkdirScript(files))
	require.Equal(t, 0, code)
	require.NoError(t, os.WriteFile(a+tmpFileSuffix, []byte("A"), 0o644))
	require.NoError(t, os.WriteFile(b+tmpFileSuffix, []byte("B"), 0o600))
	require.NoError(t, os.WriteFile(b, []byte("old"), 0o644))

	out, code := runBash(t, placeFilesScript(files))
	require.Equal(t, 0, code, out)
	for _, f := range []struct {
		path, content string
		mode          os.FileMode
	}{{a, "A", 0o600}, {b, "B", 0o644}} {
		data, err := os.ReadFile(f.path)
		require.NoError(t, err)
		assert.Equal(t, f.content, string(data))
		info, err := os.Stat(f.path)
		require.NoError(t, err)
		assert.Equal(t, f.mode, info.Mode().Perm())
		assert.NoFileExists(t, f.path+tmpFileSuffix)
	}
	assert.Equal(t, 1, strings.Count(mkdirScript(files), "mkdir -p '"+filepath.Join(dir, "conf")+"'"), "同一父目录只创建一次")
}

func TestPlaceFilesScript_FailureNamesStageAndPath(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.conf")
	b := filepath.Join(dir, "b.conf")
	require.NoError(t, os.WriteFile(b+tmpFileSuffix, []byte("B"), 0o644))

	out, code := runBash(t, placeFilesScript([]FileSpec{{Path: a, Mode: "0600"}, {Path: b, Mode: "0644"}}))
	assert.NotEqual(t, 0, code)
	assert.Contains(t, out, "bkenv: 修改配置文件 "+a+tmpFileSuffix+" 权限为 0600 失败")
	assert.FileExists(t, b+tmpFileSuffix, "首个文件失败后不再替换后续文件")
}

func TestMkdirScript_FailureNamesPath(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	conf := filepath.Join(blocker, "conf")

	out, code := runBash(t, mkdirScript([]FileSpec{{Path: filepath.Join(conf, "a.yaml")}}))
	assert.NotEqual(t, 0, code)
	assert.Contains(t, out, "bkenv: 创建配置目录 "+conf+" 失败")
}

func TestPlacePackageScript_FailureNamesStageAndPath(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, stageDirName, "task-1")
	require.NoError(t, os.MkdirAll(stage, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(stage, "app.tgz"), []byte("pkg"), 0o644))
	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	target := filepath.Join(blocker, "pkgs", "app.tgz")

	out, code := runBash(t, placePackageScript(stage, "app.tgz", target))
	assert.NotEqual(t, 0, code)
	assert.Contains(t, out, "bkenv: 创建制品包目录 "+filepath.Dir(target)+" 失败")
	assert.DirExists(t, stage, "失败时保留暂存目录")

	s := placePackageScript(stage, "app.tgz", target)
	assert.Contains(t, s, `__bkenv_fail "移动制品包 $SRC 到 $TARGET 失败"`)
}

func TestPlacePackageScript(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, "pkg", stageDirName, "task-1")
	target := filepath.Join(dir, "pkg", "app-1.0.tgz")
	require.NoError(t, os.MkdirAll(stage, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(stage, "app.tgz"), []byte("pkg"), 0o644))
	s := placePackageScript(stage, "app.tgz", target)

	out, code := runBash(t, s)
	require.Equal(t, 0, code, out)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "pkg", string(data))
	assert.NoDirExists(t, stage)

	out, code = runBash(t, s)
	assert.Equal(t, 0, code, "重入时暂存已清理但 target 存在，应成功: %s", out)

	require.NoError(t, os.Remove(target))
	out, code = runBash(t, s)
	assert.Equal(t, 1, code)
	assert.Contains(t, out, "不存在")
}

// TestPlacePackageScript_JOBFileSourcePrefix JOB 第三方文件源（如 bkrepo）落盘时给文件名加随机前缀：
// 暂存目录中仅有一个以原文件名结尾的文件时作为制品包落位，多个时不猜测。
func TestPlacePackageScript_JOBFileSourcePrefix(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, "pkg", stageDirName, "task-1")
	target := filepath.Join(dir, "pkg", "bkenv-0.4.5")
	require.NoError(t, os.MkdirAll(stage, 0o755))
	prefixed := filepath.Join(stage, "944c5db5bb9849f8b37a71bd67919de3bkenv-linux-amd64")
	require.NoError(t, os.WriteFile(prefixed, []byte("bin"), 0o644))
	s := placePackageScript(stage, "bkenv-linux-amd64", target)

	out, code := runBash(t, s)
	require.Equal(t, 0, code, out)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "bin", string(data))
	assert.NoDirExists(t, stage)

	// 多个候选时无法确定制品包，失败且保留现场
	require.NoError(t, os.Remove(target))
	require.NoError(t, os.MkdirAll(stage, 0o755))
	for _, name := range []string{"aaaabkenv-linux-amd64", "bbbbbkenv-linux-amd64"} {
		require.NoError(t, os.WriteFile(filepath.Join(stage, name), []byte("x"), 0o644))
	}
	out, code = runBash(t, s)
	assert.Equal(t, 1, code, out)
	assert.Contains(t, out, "多个")
	assert.DirExists(t, stage)
}

func TestMountScript(t *testing.T) {
	s := mountScript("comp-1", "10.1.1.1", "/pkgs", "/data/app", "v1.0")
	for _, want := range []string{
		"MARK='# bkenv:comp-1'",
		"SRC='10.1.1.1:/pkgs'",
		"TARGET='/data/app'",
		"LINE='10.1.1.1:/pkgs /data/app nfs vers=4.0,ro,noresvport,_netdev,nofail 0 0 # bkenv:comp-1'",
		`VERSION_DIR="$TARGET"/'v1.0'`,
		`umount -l "$OLD_TARGET" || __bkenv_fail "卸载旧挂载点 $OLD_TARGET 失败"`,
		`|| __bkenv_fail "写入 /etc/fstab 挂载行失败"`,
		`mkdir -p "$TARGET" || __bkenv_fail "创建挂载点 $TARGET 失败"`,
		`mount -t nfs -o vers=4.0,ro,noresvport "$SRC" "$TARGET" || __bkenv_fail "挂载 NFS $SRC 到 $TARGET 失败"`,
		"exit 96",
		"exit 98",
	} {
		assert.Contains(t, s, want)
	}
	assert.NotContains(t, s, "%!", "格式化占位符未替换")
}

func TestCleanupScript(t *testing.T) {
	s := cleanupScript("comp-1")
	assert.Contains(t, s, "MARK='# bkenv:comp-1'")
	assert.Contains(t, s, `umount -l "$OLD_TARGET" || __bkenv_fail "卸载挂载点 $OLD_TARGET 失败"`)
	assert.Contains(t, s, `__bkenv_fail "删除 /etc/fstab 挂载行失败"`)
	assert.Contains(t, s, "无需清理")
	assert.NotContains(t, s, "%!")
}

// TestFstabFuncs 将标记匹配函数作用于临时文件，验证行尾整段匹配不误中前缀相同的组件 ID。
func TestFstabFuncs(t *testing.T) {
	dir := t.TempDir()
	fstab := filepath.Join(dir, "fstab")
	mounts := filepath.Join(dir, "mounts")
	require.NoError(t, os.WriteFile(fstab, []byte(strings.Join([]string{
		"/dev/vda1 / ext4 defaults 0 0",
		"1.1.1.1:/a /data/a nfs ro 0 0 # bkenv:comp-1",
		"1.1.1.1:/b /data/b nfs ro 0 0 # bkenv:comp-10",
		"",
	}, "\n")), 0o644))
	require.NoError(t, os.WriteFile(mounts, []byte("1.1.1.1:/a /data/a nfs4 ro 0 0\n"), 0o644))

	funcs := strings.NewReplacer("/etc/fstab", fstab, "/proc/mounts", mounts).Replace(fstabFuncs)
	script := "MARK='# bkenv:comp-1'\n" + funcs + `echo "marked=$(__bkenv_marked)"
__bkenv_unmarked | wc -l | tr -d ' '
echo "src=$(__bkenv_mounted_src /data/a)"
echo "none=$(__bkenv_mounted_src /data/b)"
`
	out, code := runBash(t, script)
	require.Equal(t, 0, code, out)
	assert.Equal(t, "marked=1.1.1.1:/a /data/a nfs ro 0 0 # bkenv:comp-1\n2\nsrc=1.1.1.1:/a\nnone=\n", out)
}

func TestBuiltinScriptsSyntax(t *testing.T) {
	files := []FileSpec{{Path: "/etc/app/a.conf", Mode: "0644"}}
	scripts := map[string]string{
		"e2b":          e2bScript([]EnvVar{{Name: "A", Value: "'"}}, "1.1.1.1", "echo ok"),
		"job":          jobScript([]EnvVar{{Name: "A", Value: "'"}}, []string{"1.1.1.1"}, "echo ok"),
		"start":        startCommand("/var/tmp/bkenv/t/s"),
		"status":       statusCommand("/var/tmp/bkenv/t/s", 20),
		"kill":         killCommand("/var/tmp/bkenv/t/s", 20),
		"placeFiles":   placeFilesScript(files),
		"mkdir":        mkdirScript(files),
		"placePackage": placePackageScript("/data/.bkenv-tmp/t", "a'.tgz", "/data/a.tgz"),
		"mount":        mountScript("comp'1", "1.1.1.1", "/", "/data/app", "v1"),
		"cleanup":      cleanupScript("comp'1"),
	}
	for name, s := range scripts {
		assertBashSyntax(t, name, s)
	}
}

func TestPositionalArgs_InjectionSafety(t *testing.T) {
	args := []string{"it's", "$(id)", "`whoami`", "a; echo pwn", "line1\nline2", "--zone=1001"}
	s := e2bScriptWithArgs(nil, "10.0.0.1", args, `printf '%s|%s|%s|%s|%s|%s' "$1" "$2" "$3" "$4" "$5" "$6"`)
	out, code := runBash(t, s)
	require.Equal(t, 0, code, out)
	assert.Equal(t, strings.Join(args, "|"), out)

	js := jobScriptWithArgs(nil, []string{"10.0.0.1"}, args, `printf '%s|%s' "$1" "$4"`)
	out, code = runBash(t, js, fakeIPCommand(t, "10.0.0.1"))
	require.Equal(t, 0, code, out)
	assert.Equal(t, "it's|a; echo pwn", out)
}
