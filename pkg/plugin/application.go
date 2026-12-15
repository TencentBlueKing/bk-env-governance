package plugin

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
)

// 发布步骤由实例配置动态展开的应用（application.dynamicReleaseSteps=true），其流程规则归插件所有：
// 平台不内置任何应用流程的解析逻辑，经以下保留动作向插件规划发布步骤、校验应用配置。
const (
	// ActionReleasePlan 规划本次操作（create / update / delete）的有序发布步骤，承载 ReleasePlanner 调用。
	ActionReleasePlan = "_release_plan"
	// ActionValidateConfig 保存时校验应用配置的流程语义，承载 ApplicationConfigValidator 调用。
	ActionValidateConfig = "_validate_config"
	// ConfigKeyApplicationRequest 是上述动作输入配置中承载 ApplicationRequest 的字段名。
	ConfigKeyApplicationRequest = "_application"
	// OutputKeyReleaseSteps 是规划动作输出中承载发布步骤列表的字段名。
	OutputKeyReleaseSteps = "steps"
	// ErrorCodeValidation 插件以该错误码表示请求本身不合法（配置不符合应用规则），与插件不可用等系统错误区分。
	ErrorCodeValidation = "VALIDATION_ERROR"
)

// ReleaseStepPlan 是插件规划出的单个发布步骤。
type ReleaseStepPlan struct {
	Name string `json:"name"`
	// TimeoutSeconds 步骤超时（秒），0 表示使用平台默认值
	TimeoutSeconds int32 `json:"timeout_seconds,omitempty"`
}

// CarrierRef 应用部署载体的组件信息：Config 为载体当前配置（草稿优先），为空时插件跳过依赖载体配置的校验。
type CarrierRef struct {
	Type   string         `json:"type"`
	Config map[string]any `json:"config,omitempty"`
}

// ApplicationRequest 是应用保留动作的请求。
type ApplicationRequest struct {
	// Action 规划的操作：create / update / delete（仅 ActionReleasePlan）
	Action string `json:"action,omitempty"`
	// Config 应用实例配置（规划时为本次部署配置，校验时为待保存配置）
	Config map[string]any `json:"config"`
	// Applied 当前生效配置，未部署时为空（仅 ActionValidateConfig）
	Applied map[string]any `json:"applied,omitempty"`
	// Carrier 部署载体（仅 ActionValidateConfig）
	Carrier *CarrierRef `json:"carrier,omitempty"`
}

// ReleasePlanner 由声明 dynamicReleaseSteps 的应用插件实现：按实例配置纯计算本次操作的发布步骤。
// 实现不得访问平台数据库或调用外部系统；配置不合法时返回校验错误。
type ReleasePlanner interface {
	PlanReleaseSteps(ctx context.Context, action string, config map[string]any) ([]ReleaseStepPlan, error)
}

// ApplicationConfigValidator 由声明 dynamicReleaseSteps 的应用插件实现：校验 JSON Schema 之外的流程语义。
// 实现不得访问平台数据库或调用外部系统。
type ApplicationConfigValidator interface {
	ValidateApplicationConfig(ctx context.Context, config, applied map[string]any, carrier *CarrierRef) error
}

// ApplicationRequestFromConfig 从应用保留动作的输入配置中解析请求。
func ApplicationRequestFromConfig(config map[string]any) (*ApplicationRequest, error) {
	raw, ok := config[ConfigKeyApplicationRequest]
	if !ok || raw == nil {
		return nil, fmt.Errorf("missing %s", ConfigKeyApplicationRequest)
	}
	var req ApplicationRequest
	if err := remarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", ConfigKeyApplicationRequest, err)
	}
	if req.Config == nil {
		req.Config = map[string]any{}
	}
	return &req, nil
}

// ReleasePlanToOutput 将规划结果编码为动作输出。
func ReleasePlanToOutput(steps []ReleaseStepPlan) (map[string]any, error) {
	if steps == nil {
		steps = []ReleaseStepPlan{}
	}
	encoded := []any{}
	if err := remarshal(steps, &encoded); err != nil {
		return nil, err
	}
	return map[string]any{OutputKeyReleaseSteps: encoded}, nil
}

// ReleasePlanFromOutput 从规划动作输出中解析发布步骤；缺少 steps 字段视为协议错误。
func ReleasePlanFromOutput(output *structpb.Struct) ([]ReleaseStepPlan, error) {
	if output == nil {
		return nil, fmt.Errorf("release plan output is empty")
	}
	raw, ok := output.GetFields()[OutputKeyReleaseSteps]
	if !ok {
		return nil, fmt.Errorf("release plan output missing %q", OutputKeyReleaseSteps)
	}
	var steps []ReleaseStepPlan
	if err := remarshal(raw.AsInterface(), &steps); err != nil {
		return nil, fmt.Errorf("invalid release plan output: %w", err)
	}
	return steps, nil
}

// ConfigInvalidError 插件判定应用配置不合法；调用方应作为用户输入错误返回，而非系统错误。
type ConfigInvalidError struct {
	Message string
}

func (e *ConfigInvalidError) Error() string { return e.Message }

// IsConfigInvalid 判断错误是否为插件返回的配置不合法。
func IsConfigInvalid(err error) bool {
	var target *ConfigInvalidError
	return errors.As(err, &target)
}

// ApplicationTarget 标识应用保留动作的路由目标。
type ApplicationTarget struct {
	PluginService string
	Provider      string
	ComponentType string
	ComponentID   string
	InstanceType  string
	Timeout       int32
}

// ClientApplication 经 Plugin Manager 的 ExecuteAction 调用应用插件的发布规划与配置校验能力。
type ClientApplication struct {
	Client Client
}

// PlanReleaseSteps 调用插件规划发布步骤；配置不合法时返回 *ConfigInvalidError。
func (c ClientApplication) PlanReleaseSteps(
	ctx context.Context, target ApplicationTarget, action string, config map[string]any,
) ([]ReleaseStepPlan, error) {
	resp, err := c.execute(ctx, ActionReleasePlan, target, &ApplicationRequest{Action: action, Config: config})
	if err != nil {
		return nil, err
	}
	return ReleasePlanFromOutput(resp.Output)
}

// ValidateConfig 调用插件校验应用配置；配置不合法时返回 *ConfigInvalidError。
func (c ClientApplication) ValidateConfig(
	ctx context.Context, target ApplicationTarget, config, applied map[string]any, carrier *CarrierRef,
) error {
	_, err := c.execute(ctx, ActionValidateConfig, target,
		&ApplicationRequest{Config: config, Applied: applied, Carrier: carrier})
	return err
}

func (c ClientApplication) execute(
	ctx context.Context, action string, target ApplicationTarget, req *ApplicationRequest,
) (*ExecuteComponentResponse, error) {
	if c.Client == nil {
		return nil, fmt.Errorf("plugin client is not configured")
	}
	var encoded map[string]any
	if err := remarshal(req, &encoded); err != nil {
		return nil, fmt.Errorf("encode application request: %w", err)
	}
	config, err := structpb.NewStruct(map[string]any{
		"provider":                  target.Provider,
		"component_type":            target.ComponentType,
		"instance_type":             target.InstanceType,
		ConfigKeyApplicationRequest: encoded,
	})
	if err != nil {
		return nil, fmt.Errorf("encode application request: %w", err)
	}
	resp, err := c.Client.ExecuteComponent(ctx, &ExecuteComponentRequest{
		Action:        action,
		PluginService: target.PluginService,
		ProviderType:  target.Provider,
		ComponentID:   target.ComponentID,
		ComponentType: target.ComponentType,
		Config:        config,
		Timeout:       target.Timeout,
		InstanceType:  target.InstanceType,
	})
	if err != nil {
		return nil, fmt.Errorf("调用插件 %s 失败: %w", action, err)
	}
	if !resp.Success {
		if resp.ErrorCode == ErrorCodeValidation {
			return nil, &ConfigInvalidError{Message: resp.ErrorMessage}
		}
		return nil, fmt.Errorf("插件 %s 失败: %s (code: %s)", action, resp.ErrorMessage, resp.ErrorCode)
	}
	return resp, nil
}
