package scene

import (
	"fmt"
	"strings"
)

// DeployStep 对应 bkenv DeployEnvironmentRequest.orderedSteps[].deploy。
type DeployStep struct {
	ExpectedAction      string `json:"expectedAction,omitempty"`
	ExpectedSpecVersion int64  `json:"expectedSpecVersion,omitempty"`
}

// OrderedStep 对应 bkenv DeployEnvironmentRequest.orderedSteps[] 单步定义。
type OrderedStep struct {
	ComponentID    string         `json:"componentId"`
	Operation      string         `json:"operation,omitempty"`
	ActionParams   map[string]any `json:"actionParams,omitempty"`
	Deploy         *DeployStep    `json:"deploy,omitempty"`
	TimeoutSeconds int32          `json:"timeoutSeconds,omitempty"`
}

// ReleaseOptions 描述版本线联动发布表单参数。
type ReleaseOptions struct {
	Versions         map[string]int64
	SandboxID        string
	StopBeforeUpdate bool `json:"stopBeforeUpdate"`
	Truncate         bool `json:"truncate"`
}

// BuildReleaseSteps 将版本线联动发布表单翻译为 bkenv DeployEnvironment 的有序步骤。
// 执行顺序：可选停服 -> Tcaplus 改表 -> 可选清档 -> 游戏服更新部署。
func BuildReleaseSteps(gameCompID, tcaplusCompID string, opts ReleaseOptions) ([]OrderedStep, error) {
	gameID := strings.TrimSpace(gameCompID)
	tcaplusID := strings.TrimSpace(tcaplusCompID)
	if len(opts.Versions) == 0 {
		return nil, fmt.Errorf("目标版本已生效，没有待部署的组件变更")
	}

	steps := make([]OrderedStep, 0, 4)
	if opts.StopBeforeUpdate && gameID != "" {
		steps = append(steps, OrderedStep{
			ComponentID: gameID,
			Operation:   "stop",
		})
	}
	addDeploy := func(id string) {
		if version := opts.Versions[id]; id != "" && version > 0 {
			steps = append(steps, OrderedStep{
				ComponentID: id, Deploy: &DeployStep{ExpectedAction: "update", ExpectedSpecVersion: version},
			})
		}
	}
	addDeploy(tcaplusID)
	if opts.Truncate {
		if tcaplusID == "" {
			return nil, fmt.Errorf("清档需要 Tcaplus 组件")
		}
		steps = append(steps, OrderedStep{ComponentID: tcaplusID, Operation: "truncate"})
	}
	addDeploy(opts.SandboxID)
	addDeploy(gameID)
	if opts.StopBeforeUpdate && gameID != "" && opts.Versions[gameID] == 0 {
		steps = append(steps, OrderedStep{ComponentID: gameID, Operation: "start"})
	}
	return steps, nil
}

// ProcessActionSpec 描述进程操作映射结果。
type ProcessActionSpec struct {
	// ActionNames 表示按顺序执行的组件自定义动作名（如 restart -> stop + start）。
	ActionNames []string
}

// TranslateProcessAction 将工作台进程操作（reload/restart/stop/start）翻译为组件动作序列。
func TranslateProcessAction(action string) (ProcessActionSpec, error) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "stop":
		return ProcessActionSpec{ActionNames: []string{"stop"}}, nil
	case "start":
		return ProcessActionSpec{ActionNames: []string{"start"}}, nil
	case "restart":
		return ProcessActionSpec{ActionNames: []string{"stop", "start"}}, nil
	case "reload":
		return ProcessActionSpec{ActionNames: []string{"start"}}, nil
	default:
		return ProcessActionSpec{}, fmt.Errorf("unsupported process action %q", action)
	}
}

// BuildScriptSteps 将脚本执行及可选的脚本后联动进程动作（reload / restart）翻译为有序部署步骤。
// 后续进程步骤严格仅继承 target_ips，剥离 configset / file / args / env / timeout_seconds 等脚本参数。
func BuildScriptSteps(compID string, scriptParams map[string]any, postAction string) ([]OrderedStep, error) {
	id := strings.TrimSpace(compID)
	if id == "" {
		return nil, fmt.Errorf("componentId is required")
	}
	script := OrderedStep{ComponentID: id, Operation: "run_script", ActionParams: scriptParams}
	post := strings.ToLower(strings.TrimSpace(postAction))
	if post == "" {
		return []OrderedStep{script}, nil
	}
	if post != "reload" && post != "restart" {
		return nil, fmt.Errorf("unsupported postAction %q: only reload or restart is allowed", postAction)
	}
	spec, err := TranslateProcessAction(post)
	if err != nil {
		return nil, err
	}

	processParams := extractProcessTargetIPs(scriptParams)
	steps := make([]OrderedStep, 1, 1+len(spec.ActionNames))
	steps[0] = script
	for _, act := range spec.ActionNames {
		var p map[string]any
		if len(processParams) > 0 {
			p = map[string]any{"target_ips": processParams}
		}
		steps = append(steps, OrderedStep{
			ComponentID:  id,
			Operation:    act,
			ActionParams: p,
		})
	}
	return steps, nil
}

func extractProcessTargetIPs(scriptParams map[string]any) []string {
	var out []string
	switch v := scriptParams["target_ips"].(type) {
	case []string:
		for _, ip := range v {
			if trimmed := strings.TrimSpace(ip); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					out = append(out, trimmed)
				}
			}
		}
	}
	return out
}
