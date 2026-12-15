package plugin

import (
	"context"
	"fmt"
)

// ActionCustomAction 是组件自定义动作的保留动作名：组件模板声明的自定义动作（如清档、重建）统一以该动作调用插件。
const ActionCustomAction = "_custom_action"

// ConfigKeyCustomAction 是自定义动作输入配置中承载 CustomActionContext 的字段名，其余字段为组件已发布配置与已有输出。
const ConfigKeyCustomAction = "_custom_action"

// OutputKeyStepResult 用于插件在自定义动作输出中返回仅展示在任务步骤详情的大体量只读结果（如单机脚本日志），
// 任务层将其写入步骤 ShareData，但从 ComponentInstance.OutputValues 中剥离，避免膨胀 DB。
const OutputKeyStepResult = "_step_result"

// CustomActionContext 是单次自定义动作的执行上下文。
type CustomActionContext struct {
	// Name 模板声明的动作名，如 truncate / rebuild / run_script
	Name string `json:"name"`
	// TaskID 当前任务 ID，供插件生成确定性外部作业名（如 JOB 作业续跑）
	TaskID string `json:"task_id,omitempty"`
	// StepKey 当前步骤 ID，同一任务内唯一且重试不变。
	StepKey string `json:"step_key,omitempty"`
	// LegacyJobNames 表示本任务继续使用未按步骤 ID 隔离的历史作业名。
	LegacyJobNames bool `json:"legacy_job_names,omitempty"`
	// Params 动作输入参数（已由平台完成校验与必要的配置集展开/模板渲染）
	Params map[string]any `json:"params,omitempty"`
}

// CustomActionExecutor 由声明了自定义动作的组件插件实现。
// 返回值与 Get 输出同构（含 status）；未就绪时由编排层以 Get 轮询至终态。
type CustomActionExecutor interface {
	ExecuteCustomAction(ctx context.Context, action *CustomActionContext, config map[string]any) (any, error)
}

// CustomActionFromConfig 从自定义动作的输入配置中解析上下文，并返回去掉保留字段的组件配置。
func CustomActionFromConfig(config map[string]any) (*CustomActionContext, map[string]any, error) {
	raw, ok := config[ConfigKeyCustomAction]
	if !ok || raw == nil {
		return nil, nil, fmt.Errorf("missing %s", ConfigKeyCustomAction)
	}
	var action CustomActionContext
	if err := remarshal(raw, &action); err != nil {
		return nil, nil, fmt.Errorf("invalid %s: %w", ConfigKeyCustomAction, err)
	}
	if action.Name == "" {
		return nil, nil, fmt.Errorf("%s.name is required", ConfigKeyCustomAction)
	}
	rest := make(map[string]any, len(config))
	for k, v := range config {
		if k != ConfigKeyCustomAction {
			rest[k] = v
		}
	}
	return &action, rest, nil
}
