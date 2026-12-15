package binaryapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
)

// failureTailLines 失败主机保留的输出末尾行数。
const failureTailLines = 20

// defaultCollectLogTailLines 成功时收集日志的默认末尾行数，maxHostLogTailBytes 为单台输出截断上限。
const (
	defaultCollectLogTailLines = 100
	maxHostLogTailBytes        = 16 * 1024
)

// Host 载体主机（来自 _carrier.hosts[]）。
type Host struct {
	BkHostID    int64
	BkCloudID   int64
	IP          string
	CloudInstID string
	// Name 沙箱实例名（sandboxID），E2B 通道按此寻址
	Name  string
	Ready bool
}

// ScriptRequest 在载体全部主机上执行的脚本。
type ScriptRequest struct {
	// Step 发布步骤名（可带子作业后缀），用于作业名与状态目录
	Step string
	// Body 脚本正文，执行器负责拼接脚本头
	Body         string
	Timeout      time.Duration
	Hosts        []Host
	Env          []EnvVar
	Args         []string
	CollectLogs  bool
	LogTailLines int
}

// ScriptExecutionResult 脚本执行详情（含单机输出与外部作业链接）。
type ScriptExecutionResult struct {
	Hosts   []HostResult
	JobLink string
}

// DetailedScriptExecutor 可选执行器接口：返回包含单机日志与作业链接的执行详情。
type DetailedScriptExecutor interface {
	RunScriptDetailed(ctx context.Context, req ScriptRequest) (ScriptExecutionResult, error)
}

// HostResult 单台主机的执行结果。
type HostResult struct {
	IP string
	// Name 沙箱实例名（sandboxID），仅用于错误展示
	Name     string
	ExitCode int
	// Reason 未取得脚本退出码时的失败原因（通道异常、JOB 主机异常状态等），非空时不展示退出码
	Reason string
	Tail   string
}

// label 错误行的主机标识：IP (实例名)；无 IP 时回退实例名。
func (h HostResult) label() string {
	switch {
	case h.IP != "" && h.Name != "":
		return h.IP + " (" + h.Name + ")"
	case h.IP != "":
		return h.IP
	case h.Name != "":
		return h.Name
	}
	return "-"
}

// FileSpec 下发到全部主机的配置文件。
type FileSpec struct {
	Path    string
	Mode    string
	Content []byte
}

// HostExecutor 主机执行通道：cvm 走 JOB，sandbox 按 binary_app.sandbox_executor 走 JOB 或 E2B。
type HostExecutor interface {
	// RunScript 在全部主机执行脚本；任一主机非 0 返回 *HostFailureError
	RunScript(ctx context.Context, req ScriptRequest) ([]HostResult, error)
	// WriteFiles 以临时文件 + chmod + mv -f 原子下发配置文件
	WriteFiles(ctx context.Context, step string, hosts []Host, files []FileSpec) error
}

// HostFailureError 部分主机执行失败。
type HostFailureError struct {
	Step  string
	Hosts []HostResult
	// Link 作业详情链接（仅 JOB）
	Link string
}

func (e *HostFailureError) Error() string {
	var b strings.Builder
	if stage := stageName(e.Step); stage != "" {
		fmt.Fprintf(&b, "步骤 %s（%s）在 %d 台主机执行失败", e.Step, stage, len(e.Hosts))
	} else {
		fmt.Fprintf(&b, "步骤 %s 在 %d 台主机执行失败", e.Step, len(e.Hosts))
	}
	if e.Link != "" {
		fmt.Fprintf(&b, "（作业详情：%s）", e.Link)
	}
	for _, h := range e.Hosts {
		if h.Reason != "" {
			fmt.Fprintf(&b, "\n[%s] %s", h.label(), h.Reason)
		} else {
			fmt.Fprintf(&b, "\n[%s] 退出码 %d", h.label(), h.ExitCode)
			if hint := exitCodeHint(e.Step, h.ExitCode); hint != "" {
				fmt.Fprintf(&b, "（%s）", hint)
			}
		}
		if h.Tail != "" {
			b.WriteString(":\n")
			b.WriteString(h.Tail)
		}
	}
	return b.String()
}

// exitCodeHint 内置退出码语义；96 / 98 为 CFS 挂载脚本约定，仅在 prepare_package 步骤解释，避免误读用户脚本的同名退出码。
func exitCodeHint(step string, code int) string {
	switch code {
	case exitHostIPUnresolved:
		return "无法确定本机 IP"
	case exitKilled:
		return "脚本执行超时被终止或进程被强杀"
	}
	if step != app.StepPreparePackage {
		return ""
	}
	switch code {
	case exitMountPointBusy:
		return "挂载点已被其他源占用"
	case exitVersionDirAbsent:
		return "CFS 版本目录不存在"
	}
	return ""
}

// stageName 平台内置步骤（含子作业后缀）的阶段名称；用户脚本步骤返回空。
func stageName(step string) string {
	switch step {
	case app.StepPreparePackage:
		return "挂载 CFS 包目录"
	case app.StepPreparePackage + "-transfer":
		return "分发制品包"
	case app.StepPreparePackage + "-mv":
		return "制品包落位"
	case app.StepPushConfig:
		return "下发配置文件"
	case app.StepPushConfig + "-mv":
		return "配置文件原子替换"
	case app.StepCleanup:
		return "卸载 CFS 挂载"
	}
	if strings.HasPrefix(step, app.StepPushConfig+"-push-") {
		return "上传配置文件"
	}
	return ""
}

// unreachableHint 连接类错误的统一提示。
const unreachableHint = "请先恢复或唤醒载体后重试"

// tailLines 取文本末尾 n 行并截断超长文本。
func tailLines(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > maxHostLogTailBytes {
		out = out[len(out)-maxHostLogTailBytes:]
	}
	return out
}
