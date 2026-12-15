package plugin

import (
	"context"
	"fmt"
)

// ActionReleaseStep 是应用发布步骤的保留动作名：应用模板声明有序发布步骤时，平台逐步以该动作调用插件。
const ActionReleaseStep = "_release_step"

// ConfigKeyReleaseStep 是发布步骤动作输入配置中承载 ReleaseStepContext 的字段名，其余字段为应用配置。
const ConfigKeyReleaseStep = "_release"

// 发布步骤由实例配置动态展开的应用（如 binary-app），平台在调用前额外注入以下保留字段，其余字段为应用配置。
const (
	// ConfigKeyCarrier 部署载体上下文：type / name / bk_biz_id / bk_cloud_id / image / hosts[]；
	// 删除时载体已不存在则为 {type, name, hosts: [], missing: true}。
	ConfigKeyCarrier = "_carrier"
	// ConfigKeyAppliedOutput 应用上次发布成功的输出。
	ConfigKeyAppliedOutput = "_applied_output"
)

// ReleaseStepContext 是单个发布步骤的执行上下文。
type ReleaseStepContext struct {
	// Step 步骤名，如 render / helm_release / helm_wait
	Step string `json:"step"`
	// Index 步骤序号（从 0 开始）
	Index int `json:"index"`
	// Action 本次应用操作：create / update / delete
	Action string `json:"action"`
	// TaskID 所属任务 ID，同一任务内步骤重入时保持不变，可用于派生幂等的远端作业标识
	TaskID string `json:"task_id,omitempty"`
	// StepKey 当前步骤 ID，包含宿主步骤 ID，同一任务内唯一且重试不变。
	StepKey string `json:"step_key,omitempty"`
	// LegacyJobNames 表示本任务继续使用未按步骤 ID 隔离的历史作业名。
	LegacyJobNames bool `json:"legacy_job_names,omitempty"`
	// Previous 前序已成功步骤的产物，按步骤名索引
	Previous map[string]map[string]any `json:"previous,omitempty"`
}

// ReleaseStepExecutor 由声明了发布步骤的应用插件实现：按步骤名执行一步并返回该步产物。
// 最后一步的产物与前序产物合并后作为应用输出，须包含模板约定的运行端点。
type ReleaseStepExecutor interface {
	ExecuteReleaseStep(ctx context.Context, step *ReleaseStepContext, config map[string]any) (map[string]any, error)
}

// ReleaseStepFromConfig 从发布步骤动作的输入配置中解析上下文，并返回去掉保留字段的应用配置。
func ReleaseStepFromConfig(config map[string]any) (*ReleaseStepContext, map[string]any, error) {
	raw, ok := config[ConfigKeyReleaseStep]
	if !ok || raw == nil {
		return nil, nil, fmt.Errorf("missing %s", ConfigKeyReleaseStep)
	}
	var step ReleaseStepContext
	if err := remarshal(raw, &step); err != nil {
		return nil, nil, fmt.Errorf("invalid %s: %w", ConfigKeyReleaseStep, err)
	}
	rest := make(map[string]any, len(config))
	for k, v := range config {
		if k != ConfigKeyReleaseStep {
			rest[k] = v
		}
	}
	return &step, rest, nil
}
