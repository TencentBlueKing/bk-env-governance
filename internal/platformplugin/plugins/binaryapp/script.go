package binaryapp

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// 内置脚本的约定退出码。
const (
	exitMountPointBusy   = 96
	exitHostIPUnresolved = 97
	exitVersionDirAbsent = 98
	exitKilled           = 137
)

const (
	// stateRoot E2B 后台脚本状态目录根，按 {task_id}/{step} 分目录
	stateRoot = "/var/tmp/bkenv"
	// stateRetentionDays 状态目录保留天数，启动新脚本时顺带清理
	stateRetentionDays = 7
	// stageDirName 分发暂存目录名，位于包路径同盘目录下
	stageDirName = ".bkenv-tmp"
	// tmpFileSuffix 配置文件临时文件后缀
	tmpFileSuffix = ".bkenv.tmp"
	// fstabMarkPrefix 平台写入 /etc/fstab 的挂载行标记
	fstabMarkPrefix = "# bkenv:"
	// nfsMountOptions CFS 挂载参数；fstab 额外加 _netdev,nofail，避免网络未就绪时阻塞开机
	nfsMountOptions = "vers=4.0,ro,noresvport"
)

// 状态脚本输出首行前缀。
const (
	statusExitPrefix = "bkenv-status:exit:"
	statusRunning    = "bkenv-status:running"
	statusAbsent     = "bkenv-status:absent"
)

// failFunc 内置脚本的失败出口：在 `cmd || __bkenv_fail <阶段与路径>` 中输出到标准错误并保留 cmd 的退出码。
// 参数中的命令替换会把 $? 重置为 0，此时回退为 1，保证失败不被吞掉。
const failFunc = `__bkenv_fail() {
  __bkenv_rc=$?
  [ "$__bkenv_rc" -ne 0 ] || __bkenv_rc=1
  printf 'bkenv: %s\n' "$1" >&2
  exit "$__bkenv_rc"
}
`

// EnvVar 注入脚本的环境变量。
type EnvVar struct {
	Name  string
	Value string
}

// shellQuote 单引号转义，输出可安全拼入 bash 的字面量。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeExports(b *strings.Builder, env []EnvVar) {
	for _, e := range env {
		fmt.Fprintf(b, "export %s=%s\n", e.Name, shellQuote(e.Value))
	}
}

func writePositionalArgs(b *strings.Builder, args []string) {
	if len(args) == 0 {
		return
	}
	b.WriteString("set --")
	for _, a := range args {
		b.WriteByte(' ')
		b.WriteString(shellQuote(a))
	}
	b.WriteByte('\n')
}

// e2bScript E2B 通道脚本：逐台生成，直接写入该主机的 BKENV_HOST_IP。
func e2bScript(env []EnvVar, hostIP, body string) string {
	return e2bScriptWithArgs(env, hostIP, nil, body)
}

// e2bScriptWithArgs E2B 通道脚本（支持经 set -- 安全传递位置参数）。
func e2bScriptWithArgs(env []EnvVar, hostIP string, args []string, body string) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\ncd / || exit 1\n")
	writeExports(&b, env)
	fmt.Fprintf(&b, "export BKENV_HOST_IP=%s\n", shellQuote(hostIP))
	writePositionalArgs(&b, args)
	b.WriteString(body)
	b.WriteString("\n")
	return b.String()
}

// jobScript JOB 通道脚本：单作业覆盖全部主机，按本机地址与 BKENV_HOST_IPS 比对确定 BKENV_HOST_IP。
func jobScript(env []EnvVar, hostIPs []string, body string) string {
	return jobScriptWithArgs(env, hostIPs, nil, body)
}

// jobScriptWithArgs JOB 通道脚本（支持经 set -- 安全传递位置参数）。
func jobScriptWithArgs(env []EnvVar, hostIPs, args []string, body string) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\ncd / || exit 1\n")
	writeExports(&b, env)
	fmt.Fprintf(&b, "export BKENV_HOST_IPS=%s\n", shellQuote(strings.Join(hostIPs, " ")))
	fmt.Fprintf(&b, `BKENV_HOST_IP=''
for __bkenv_local in $(ip -o -4 addr show 2>/dev/null | awk '{split($4, a, "/"); print a[1]}'); do
  for __bkenv_want in $BKENV_HOST_IPS; do
    if [ "$__bkenv_local" = "$__bkenv_want" ]; then BKENV_HOST_IP="$__bkenv_local"; break 2; fi
  done
done
unset __bkenv_local __bkenv_want
if [ -z "$BKENV_HOST_IP" ]; then
  echo "bkenv: 无法确定本机 IP，本机地址均不在 BKENV_HOST_IPS 中" >&2
  exit %d
fi
export BKENV_HOST_IP
`, exitHostIPUnresolved)
	writePositionalArgs(&b, args)
	b.WriteString(body)
	b.WriteString("\n")
	return b.String()
}

// stateDir E2B 后台脚本的状态目录。
func stateDir(taskID, step string) string {
	return path.Join(stateRoot, taskID, step)
}

// startCommand 后台拉起已写入的 script.sh：清理上次结果与过期目录，占位 pid 后以新会话运行，
// 输出写入 log，结束时原子写入 exit。setsid 使进程组号等于 pid，超时时可整组终止。
// 状态目录收紧为 0700，避免脚本输出对主机上其他用户可读（不改 umask，以免影响用户脚本创建的文件）。
func startCommand(dir string) string {
	return fmt.Sprintf(`D=%s
mkdir -p "$D" || exit 1
chmod 0700 "$D" || exit 1
rm -f "$D/exit" "$D/exit.tmp" "$D/log"
chmod 0700 "$D/script.sh" || exit 1
: > "$D/pid"
find %s -mindepth 1 -maxdepth 1 -type d -mtime +%d -exec rm -rf {} + 2>/dev/null
setsid nohup bash -c \
  'bash "$1/script.sh" > "$1/log" 2>&1; echo $? > "$1/exit.tmp"; mv -f "$1/exit.tmp" "$1/exit"' \
  bkenv "$D" > /dev/null 2>&1 < /dev/null &
echo $! > "$D/pid"
`, shellQuote(dir), shellQuote(stateRoot), stateRetentionDays)
}

// statusCommand 读取后台脚本状态：首行为 exit:<code> / running / absent，结束或异常退出时附 log 末尾若干行。
// pid 占位为空表示正在启动，视为运行中。
func statusCommand(dir string, tailLines int) string {
	return fmt.Sprintf(`D=%s
if [ -f "$D/exit" ]; then
  echo "%s$(cat "$D/exit")"
  tail -n %d "$D/log" 2>/dev/null
  exit 0
fi
if [ -f "$D/pid" ]; then
  P=$(cat "$D/pid")
  if [ -z "$P" ] || kill -0 "$P" 2>/dev/null; then echo %s; exit 0; fi
fi
echo %s
tail -n %d "$D/log" 2>/dev/null
exit 0
`, shellQuote(dir), statusExitPrefix, tailLines, statusRunning, statusAbsent, tailLines)
}

// killCommand 终止后台脚本所在进程组、记录退出码 137，并输出 log 末尾若干行。
func killCommand(dir string, tailLines int) string {
	return fmt.Sprintf(`D=%s
P=$(cat "$D/pid" 2>/dev/null)
if [ -n "$P" ]; then kill -9 -- "-$P" 2>/dev/null || kill -9 "$P" 2>/dev/null; fi
echo %d > "$D/exit"
tail -n %d "$D/log" 2>/dev/null
exit 0
`, shellQuote(dir), exitKilled, tailLines)
}

// runState 后台脚本状态。
type runState struct {
	state    string
	exitCode int
	tail     string
}

const (
	stateExited  = "exited"
	stateRunning = "running"
	stateAbsent  = "absent"
)

// parseStatus 解析 statusCommand 输出。
func parseStatus(stdout string) (runState, error) {
	first, rest, _ := strings.Cut(stdout, "\n")
	first = strings.TrimSpace(first)
	switch {
	case first == statusRunning:
		return runState{state: stateRunning}, nil
	case first == statusAbsent:
		return runState{state: stateAbsent, tail: rest}, nil
	case strings.HasPrefix(first, statusExitPrefix):
		code, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(first, statusExitPrefix)))
		if err != nil {
			return runState{}, fmt.Errorf("脚本退出码无法解析: %q", first)
		}
		return runState{state: stateExited, exitCode: code, tail: rest}, nil
	}
	return runState{}, fmt.Errorf("脚本状态无法解析: %q", first)
}

// placeFilesScript 原子替换配置文件：对每个已写入的临时文件 chmod 后 mv -f 到目标路径，任一失败即退出。
func placeFilesScript(files []FileSpec) string {
	var b strings.Builder
	b.WriteString(failFunc)
	for _, f := range files {
		tmp := f.Path + tmpFileSuffix
		fmt.Fprintf(&b, "chmod %s %s || __bkenv_fail %s\n", f.Mode, shellQuote(tmp),
			shellQuote(fmt.Sprintf("修改配置文件 %s 权限为 %s 失败", tmp, f.Mode)))
		fmt.Fprintf(&b, "mv -f %s %s || __bkenv_fail %s\n", shellQuote(tmp), shellQuote(f.Path),
			shellQuote(fmt.Sprintf("替换配置文件 %s 失败", f.Path)))
	}
	return b.String()
}

// mkdirScript 创建配置文件父目录。
func mkdirScript(files []FileSpec) string {
	var b strings.Builder
	b.WriteString(failFunc)
	seen := map[string]bool{}
	for _, f := range files {
		if d := path.Dir(f.Path); !seen[d] {
			seen[d] = true
			fmt.Fprintf(&b, "mkdir -p %s || __bkenv_fail %s\n", shellQuote(d), shellQuote("创建配置目录 "+d+" 失败"))
		}
	}
	return b.String()
}

// placePackageScript 分发后落位：暂存文件存在则 mv -f 到 target，再校验 target 并清理暂存目录（可重入）。
// JOB 第三方文件源落盘的文件名带随机前缀，原名不存在时取暂存目录中唯一以原名结尾的文件。
func placePackageScript(stageDir, fileName, target string) string {
	return failFunc + fmt.Sprintf(`STAGE=%s
NAME=%s
SRC="$STAGE/$NAME"
TARGET=%s
if [ ! -f "$SRC" ] && [ -d "$STAGE" ]; then
  # JOB 第三方文件源（如 bkrepo）落盘时会给文件名加随机前缀：暂存目录按任务独占，取唯一以原文件名结尾的文件
  set -- "$STAGE"/*"$NAME"
  if [ $# -gt 1 ]; then
    echo "bkenv: 暂存目录 $STAGE 中有多个以 $NAME 结尾的文件，无法确定制品包" >&2
    exit 1
  fi
  if [ -f "$1" ]; then SRC=$1; fi
fi
if [ -f "$SRC" ]; then
  TARGET_DIR=$(dirname "$TARGET")
  mkdir -p "$TARGET_DIR" || __bkenv_fail "创建制品包目录 $TARGET_DIR 失败"
  mv -f "$SRC" "$TARGET" || __bkenv_fail "移动制品包 $SRC 到 $TARGET 失败"
fi
if [ ! -f "$TARGET" ]; then
  echo "bkenv: 制品包 $TARGET 不存在" >&2
  exit 1
fi
rm -rf "$STAGE"
`, shellQuote(stageDir), shellQuote(fileName), shellQuote(target))
}

// fstabMark 组件在 /etc/fstab 中的挂载行标记。
func fstabMark(componentID string) string {
	return fstabMarkPrefix + componentID
}

// fstabFuncs 按行尾整段匹配标记读写 /etc/fstab（避免组件 ID 前缀误中），并查询挂载点当前的挂载源。
const fstabFuncs = `__BKENV_IS_MARKED='length($0) >= length(m) && substr($0, length($0) - length(m) + 1) == m'
__bkenv_marked() { awk -v m=" $MARK" "$__BKENV_IS_MARKED" /etc/fstab 2>/dev/null; }
__bkenv_unmarked() { awk -v m=" $MARK" "!($__BKENV_IS_MARKED)" /etc/fstab; }
__bkenv_mounted_src() { awk -v t="$1" '$2 == t { s = $1 } END { print s }' /proc/mounts; }
`

// mountScript CFS 挂载（按组件标记幂等）：
//   - 标记行与期望一致且已按相同源挂载：跳过；
//   - 无标记：写入 fstab 后挂载；
//   - 标记行不同：umount -l 旧挂载点，重写标记行后挂载新源；
//   - target 被非本组件的挂载占用：退出 96。
//
// 先写 fstab 再挂载，中途中断后重入仍能识别为本组件的挂载。最后校验版本目录，缺失退出 98。
func mountScript(componentID, cfsIP, subFolder, target, version string) string {
	src := cfsIP + ":" + subFolder
	line := fmt.Sprintf("%s %s nfs %s,_netdev,nofail 0 0 %s", src, target, nfsMountOptions, fstabMark(componentID))
	return fmt.Sprintf(`MARK=%s
SRC=%s
TARGET=%s
LINE=%s
VERSION_DIR="$TARGET"/%s
`, shellQuote(fstabMark(componentID)), shellQuote(src), shellQuote(target), shellQuote(line), shellQuote(version)) +
		fstabFuncs + failFunc + fmt.Sprintf(`OLD=$(__bkenv_marked | tail -n 1)
OLD_SRC=$(printf '%%s\n' "$OLD" | awk '{print $1}')
OLD_TARGET=$(printf '%%s\n' "$OLD" | awk '{print $2}')
CUR_SRC=$(__bkenv_mounted_src "$TARGET")
if [ "$OLD" = "$LINE" ] && [ "$CUR_SRC" = "$SRC" ]; then
  echo "bkenv: $SRC 已挂载到 $TARGET"
else
  if [ -n "$CUR_SRC" ] && ! { [ "$OLD_TARGET" = "$TARGET" ] && [ "$CUR_SRC" = "$OLD_SRC" ]; }; then
    echo "bkenv: 挂载点 $TARGET 已被 $CUR_SRC 占用" >&2
    exit %d
  fi
  if [ -n "$OLD_TARGET" ] && [ -n "$(__bkenv_mounted_src "$OLD_TARGET")" ]; then
    umount -l "$OLD_TARGET" || __bkenv_fail "卸载旧挂载点 $OLD_TARGET 失败"
  fi
  if [ "$OLD" != "$LINE" ]; then
    { __bkenv_unmarked > /etc/fstab.bkenv.tmp && printf '%%s\n' "$LINE" >> /etc/fstab.bkenv.tmp &&
      cat /etc/fstab.bkenv.tmp > /etc/fstab; } || __bkenv_fail "写入 /etc/fstab 挂载行失败"
    rm -f /etc/fstab.bkenv.tmp
  fi
  mkdir -p "$TARGET" || __bkenv_fail "创建挂载点 $TARGET 失败"
  mount -t nfs -o %s "$SRC" "$TARGET" || __bkenv_fail "挂载 NFS $SRC 到 $TARGET 失败"
fi
if [ ! -d "$VERSION_DIR" ]; then
  echo "bkenv: 版本目录 $VERSION_DIR 不存在" >&2
  exit %d
fi
`, exitMountPointBusy, nfsMountOptions, exitVersionDirAbsent)
}

// cleanupScript 卸载本组件的 CFS 挂载并删除标记行；无标记视为已清理。
func cleanupScript(componentID string) string {
	return fmt.Sprintf("MARK=%s\n", shellQuote(fstabMark(componentID))) + fstabFuncs + failFunc +
		`OLD=$(__bkenv_marked | tail -n 1)
if [ -z "$OLD" ]; then
  echo "bkenv: 未发现挂载标记，无需清理"
  exit 0
fi
OLD_TARGET=$(printf '%s\n' "$OLD" | awk '{print $2}')
if [ -n "$(__bkenv_mounted_src "$OLD_TARGET")" ]; then
  umount -l "$OLD_TARGET" || __bkenv_fail "卸载挂载点 $OLD_TARGET 失败"
fi
{ __bkenv_unmarked > /etc/fstab.bkenv.tmp && cat /etc/fstab.bkenv.tmp > /etc/fstab; } ||
  __bkenv_fail "删除 /etc/fstab 挂载行失败"
rm -f /etc/fstab.bkenv.tmp
`
}
