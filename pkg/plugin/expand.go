package plugin

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
)

// ActionExpandSubResources 是策略展开的保留动作名，经 ExecuteAction 承载 SubResourceExpander 调用。
const ActionExpandSubResources = "_expand_sub_resources"

// ConfigKeyExpandRequest 是展开动作输入配置中承载 ExpandRequest 的字段名。
const ConfigKeyExpandRequest = "_expand"

// OutputKeyExpandResources 是展开动作输出中承载期望子资源列表的字段名。
const OutputKeyExpandResources = "resources"

// SubResourceExpander 由声明了策略契约的组件插件实现：根据已解析引用的输入纯计算出完整的期望子资源集合。
// 实现不得访问平台数据库或调用外部系统；清空全部策略时返回空列表。
type SubResourceExpander interface {
	ExpandSubResources(ctx context.Context, req *ExpandRequest) (*ExpandResult, error)
}

// ExpandRequest 是策略展开请求。
type ExpandRequest struct {
	InstanceType    string           `json:"instance_type"`
	TemplateVersion string           `json:"template_version"`
	PluginVersion   string           `json:"plugin_version,omitempty"`
	BaseSpec        map[string]any   `json:"base_spec"`
	Policies        []ResolvedPolicy `json:"policies"`
	// OwnerComponentID 策略归属组件 ID，插件以它作为本实例子资源身份键的前缀，使多个组件可共用同一物理宿主
	OwnerComponentID string `json:"owner_component_id,omitempty"`
	// InheritedResources 物理宿主名下已生效的公共子资源（只读），供策略引用，如挂在公共七层监听器下的规则
	InheritedResources []InheritedSub `json:"inherited_resources,omitempty"`
}

// InheritedSub 是物理宿主名下已生效、可被其他归属组件只读引用的公共子资源。
type InheritedSub struct {
	SubType    string         `json:"sub_type"`
	SlotKey    string         `json:"slot_key"`
	PolicyKey  string         `json:"policy_key"`
	Spec       map[string]any `json:"spec,omitempty"`
	Observed   map[string]any `json:"observed,omitempty"`
	AllocValue int            `json:"alloc_value,omitempty"`
}

// Claim 声明子资源在物理宿主上独占的一个整数值（如监听器端口）：Value 非 0 为指定值，否则由平台在 [Min, Max] 内分配。
type Claim struct {
	// Pool 分配池名，由插件定义（如 CLB 的 port/tcp、port/udp）；同一物理宿主同一分配池内的值不可重复
	Pool  string `json:"pool"`
	Value int    `json:"value,omitempty"`
	Min   int    `json:"min,omitempty"`
	Max   int    `json:"max,omitempty"`
}

// ResolvedPolicy 是一条已解析引用的策略条目。
type ResolvedPolicy struct {
	// Field 策略列表字段名，如 listeners / rules / accounts
	Field string `json:"field"`
	// Key 条目 key，按契约 keyFormat 生成，作为子资源的来源 policy_key
	Key  string         `json:"key"`
	Item map[string]any `json:"item"`
}

// ExpandResult 是策略展开结果；Resources 为空表示不再需要任何子资源。
type ExpandResult struct {
	Resources []DesiredSub `json:"resources"`
}

// DesiredSub 是插件展开出的单个期望子资源。
type DesiredSub struct {
	SubType    string         `json:"sub_type"`
	SlotKey    string         `json:"slot_key"`
	ParentType string         `json:"parent_type,omitempty"`
	ParentKey  string         `json:"parent_key,omitempty"`
	PolicyKey  string         `json:"policy_key"`
	Spec       map[string]any `json:"spec"`
	// Claim 子资源需要独占的值，如监听器端口；平台在调用插件执行前预占并经 SubOp.AllocValue 回传
	Claim *Claim `json:"claim,omitempty"`
}

// ExpandRequestFromConfig 从展开动作的输入配置中解析 ExpandRequest。
func ExpandRequestFromConfig(config map[string]any) (*ExpandRequest, error) {
	raw, ok := config[ConfigKeyExpandRequest]
	if !ok || raw == nil {
		return nil, fmt.Errorf("missing %s", ConfigKeyExpandRequest)
	}
	var req ExpandRequest
	if err := remarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", ConfigKeyExpandRequest, err)
	}
	return &req, nil
}

// ExpandResultToOutput 将展开结果编码为动作输出。
func ExpandResultToOutput(result *ExpandResult) (map[string]any, error) {
	resources := []DesiredSub{}
	if result != nil && result.Resources != nil {
		resources = result.Resources
	}
	encoded := []any{}
	if err := remarshal(resources, &encoded); err != nil {
		return nil, err
	}
	return map[string]any{OutputKeyExpandResources: encoded}, nil
}

// ExpandResultFromOutput 从展开动作输出中解析期望子资源列表；输出缺少 resources 字段视为协议错误。
func ExpandResultFromOutput(output *structpb.Struct) (*ExpandResult, error) {
	if output == nil {
		return nil, fmt.Errorf("expand output is empty")
	}
	raw, ok := output.GetFields()[OutputKeyExpandResources]
	if !ok {
		return nil, fmt.Errorf("expand output missing %q", OutputKeyExpandResources)
	}
	var result ExpandResult
	if err := remarshal(raw.AsInterface(), &result.Resources); err != nil {
		return nil, fmt.Errorf("invalid expand output: %w", err)
	}
	return &result, nil
}

// ClientExpander 经 Plugin Manager 的 ExecuteAction 调用组件插件的展开能力。
type ClientExpander struct {
	Client Client
}

// ExpandTarget 标识展开请求的路由目标。
type ExpandTarget struct {
	PluginService string
	Provider      string
	ComponentType string
	ComponentID   string
	Timeout       int32
}

// Expand 调用插件展开策略；插件未实现展开能力或返回失败时返回错误，由调用方阻断规划。
func (e ClientExpander) Expand(ctx context.Context, target ExpandTarget, req *ExpandRequest) (*ExpandResult, error) {
	if e.Client == nil {
		return nil, fmt.Errorf("plugin client is not configured")
	}
	var encoded map[string]any
	if err := remarshal(req, &encoded); err != nil {
		return nil, fmt.Errorf("encode expand request: %w", err)
	}
	config, err := structpb.NewStruct(map[string]any{
		"provider":             target.Provider,
		"component_type":       target.ComponentType,
		"instance_type":        req.InstanceType,
		ConfigKeyExpandRequest: encoded,
	})
	if err != nil {
		return nil, fmt.Errorf("encode expand request: %w", err)
	}
	resp, err := e.Client.ExecuteComponent(ctx, &ExecuteComponentRequest{
		Action:        ActionExpandSubResources,
		PluginService: target.PluginService,
		ProviderType:  target.Provider,
		ComponentID:   target.ComponentID,
		ComponentType: target.ComponentType,
		Config:        config,
		Timeout:       target.Timeout,
		InstanceType:  req.InstanceType,
	})
	if err != nil {
		return nil, fmt.Errorf("调用插件展开策略失败: %w", err)
	}
	if !resp.Success {
		return nil, fmt.Errorf("插件展开策略失败: %s (code: %s)", resp.ErrorMessage, resp.ErrorCode)
	}
	return ExpandResultFromOutput(resp.Output)
}
