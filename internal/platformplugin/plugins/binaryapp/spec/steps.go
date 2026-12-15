package spec

import "fmt"

// 平台注入的发布步骤，名称保留，用户脚本不可使用。
const (
	StepPreparePackage = "prepare_package"
	StepPushConfig     = "push_config"
	StepCleanup        = "cleanup"
)

// 平台步骤超时与脚本步骤的额外余量（覆盖连接与轮询开销）。
const (
	PreparePackageTimeoutSeconds = 1800
	PushConfigTimeoutSeconds     = 600
	CleanupTimeoutSeconds        = 600
	ScriptStepTimeoutSlack       = 60
)

var reservedStepNames = []string{StepPreparePackage, StepPushConfig, StepCleanup}

// Step 展开后的发布步骤。
type Step struct {
	Name           string
	TimeoutSeconds int32
}

// Steps 按操作展开发布步骤：
//   - create / update：prepare_package → push_config → sequences[action] 中的脚本；
//   - delete：sequences.delete 中的脚本 → cleanup。
//
// 脚本步骤超时为脚本 timeout_seconds 加余量。
func Steps(cfg *Config, action string) ([]Step, error) {
	var steps []Step
	switch action {
	case ActionCreate, ActionUpdate:
		steps = append(steps,
			Step{Name: StepPreparePackage, TimeoutSeconds: PreparePackageTimeoutSeconds},
			Step{Name: StepPushConfig, TimeoutSeconds: PushConfigTimeoutSeconds},
		)
	case ActionDelete:
	default:
		return nil, fmt.Errorf("不支持的部署操作 %q", action)
	}
	for _, name := range cfg.Deploy.Sequences[action] {
		script, ok := cfg.Script(name)
		if !ok {
			return nil, fmt.Errorf("deploy.sequences.%s 引用的脚本 %q 未定义", action, name)
		}
		timeout := script.TimeoutSeconds
		if timeout == 0 {
			timeout = DefaultScriptTimeoutSeconds
		}
		steps = append(steps, Step{Name: name, TimeoutSeconds: int32(timeout + ScriptStepTimeoutSlack)})
	}
	if action == ActionDelete {
		steps = append(steps, Step{Name: StepCleanup, TimeoutSeconds: CleanupTimeoutSeconds})
	}
	return steps, nil
}
