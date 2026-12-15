// Package plugin 定义 platform-plugin 的插件框架。
//
// 提供统一的 Plugin 接口、能力声明、模版定义等核心抽象，
// 使各组件插件（Cluster/Namespace/Etcd/MySQL）能够以一致的方式注册和使用。
package plugin

import (
	"context"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// Plugin 统一插件接口
// 每个组件类型实现此接口，提供完整的生命周期管理能力
// 通过 instance_type 参数区分 imported/managed/derived 的操作语义
type Plugin interface {
	// ==================== 元数据方法 ====================

	// Provider 返回组件提供者（system/DBM/Tencent）
	Provider() types.ProviderType

	// ComponentType 返回组件类型（cluster/namespace/etcd/mysql）
	ComponentType() types.ComponentType

	// Template 返回组件模版定义
	// 包含 InstanceTypes、InputSchema、OutputSchema 等完整元数据
	Template() *TemplateDefinition

	// Capabilities 返回能力声明
	// 标识该插件支持的实例类型和操作
	Capabilities() *Capabilities

	// ==================== 资源操作方法 ====================
	// config 中包含 instance_type 字段，插件按此字段分支执行不同语义
	// imported + create → 导入已有资源
	// managed  + create → 创建新资源
	// derived  + create → 派生资源
	// imported + delete → 解除纳管
	// managed  + delete → 删除真实资源
	// derived  + delete → 解除派生

	// Create 创建资源（按 instance_type 语义分支）
	Create(ctx context.Context, config map[string]interface{}) (interface{}, error)

	// Update 更新资源
	Update(ctx context.Context, config map[string]interface{}) (interface{}, error)

	// Delete 删除资源（按 instance_type 语义分支）
	Delete(ctx context.Context, config map[string]interface{}) (interface{}, error)

	// Get 获取资源信息
	Get(ctx context.Context, config map[string]interface{}) (interface{}, error)

	// HealthCheck 健康检查
	HealthCheck(ctx context.Context, config map[string]interface{}) (*types.HealthCheckResult, error)
}

// ConfigEnricher 可选接口：插件从执行上下文补全 create/update/delete 的 config 字段。
// 未实现的插件保持 handler 传入的 config 不变。
type ConfigEnricher interface {
	EnrichConfig(action types.ActionType, config map[string]interface{}, actx ActionContext)
}

// ActionContext 单次 Action 执行的通用上下文，供 ConfigEnricher 按需读取。
type ActionContext struct {
	// Operator 当前操作人：create 为创建人，update/delete 为操作人（含 fallback 逻辑）
	Operator string
	// ComponentID 组件实例业务 ID（全局唯一且创建后不变），供插件生成确定性的资源名
	ComponentID string
	// RequestContext 对应 ActionRequest.Context 透传字段（如 space_id、business_id）
	RequestContext map[string]string
}

// Capabilities 能力声明
// 标识插件支持的实例类型及各类型下支持的操作
type Capabilities struct {
	// SupportedInstanceTypes 支持的实例类型列表（如 ["managed", "imported"]）
	SupportedInstanceTypes []string
	// InstanceCapabilities 每个实例类型支持的操作列表
	// key: instance_type，value: 支持的 action 列表
	InstanceCapabilities map[string][]string
}

// TemplateDefinition 组件模版定义
// 描述一个组件模版的完整元数据，用于向 component-service 注册
type TemplateDefinition struct {
	// Name 模版名称（唯一标识，如 "cluster"、"mysql"）
	Name string
	// DisplayName 显示名称
	DisplayName string
	// Description 模版描述
	Description string
	// Version 模版版本号
	Version string
	// Category 分类（infrastructure/middleware/config/access/observability/application）
	Category string
	// Provider 组件提供者（system/DBM/Tencent）
	Provider string
	// ComponentType 组件类型（如 cluster、namespace、etcd、mysql）
	ComponentType string
	// Layer 模板层级（可选）：resource/component/application，空表示存量模板未声明
	Layer string
	// Status 模板状态（published/deprecated）；空值按 published 处理，
	// deprecated 表示「已停止新建」，存量实例仍可查看、修改与删除。
	Status string
	// Application 应用定义（仅 layer=application，可选）
	Application *componentpb.ApplicationDefinition
	// Icon 图标 URL
	Icon string
	// Tags 标签列表
	Tags []string
	// Metadata 元数据
	Metadata map[string]interface{}
	// InstanceTypes 实例类型定义（核心字段）
	// key 为 types.InstanceType 常量（如 types.InstanceTypeManaged）
	InstanceTypes map[types.InstanceType]*InstanceTypeDefinition
	// SubResourceTypes 子资源类型声明（可选，未声明表示不支持子资源）
	SubResourceTypes []*SubResourceTypeDefinition
	// PolicyContracts 策略契约声明（可选，未声明表示不支持策略）
	PolicyContracts []*PolicyContractDefinition
}

// SubResourceTypeDefinition 子资源类型定义：子资源归父组件管理，不作为环境 DAG 节点
type SubResourceTypeDefinition struct {
	// Name 子资源类型名称（如 listener/rule/target_group/rs/account）
	Name string
	// Title 显示名称
	Title string
	// ParentTypes 允许的上级子资源类型（空表示直接挂在父组件下）
	ParentTypes []string
	// SpecSchema 子资源配置结构，字段支持 x-update / x-key / x-secret / x-ref 注解
	SpecSchema map[string]interface{}
}

// PolicyContractDefinition 策略契约定义：声明 policies 下一个策略列表的结构、唯一键与展开关系
type PolicyContractDefinition struct {
	// Field policies 下的列表字段名（如 listeners/rules/accounts）
	Field string
	// Title 显示名称
	Title string
	// ItemSchema 列表条目结构
	ItemSchema map[string]interface{}
	// UniqueBy 唯一键字段，同一列表内组合值不可重复
	UniqueBy []string
	// KeyFormat 条目 key 格式（如 account/{name}）
	KeyFormat string
	// SubResourceTypes 该策略展开的子资源类型
	SubResourceTypes []string
	// OutputSchema 条目输出字段结构（无输出可为空）
	OutputSchema map[string]interface{}
}

// InstanceTypeDefinition 实例类型定义
type InstanceTypeDefinition struct {
	// Title 显示标题
	Title string
	// Description 描述
	Description string
	// SpecSchema 基础配置结构（创建与更新共用），支持 x-update / x-key / x-secret / x-ref 注解
	SpecSchema map[string]interface{}
	// Lifecycle 该实例类型的生命周期定义
	Lifecycle *UnifiedLifecycle
}

// UnifiedLifecycle 统一生命周期定义（五种标准操作 + 自定义动作）
type UnifiedLifecycle struct {
	Create      *ActionDefinitionV2
	Update      *ActionDefinitionV2
	Delete      *ActionDefinitionV2
	Get         *ActionDefinitionV2
	HealthCheck *ActionDefinitionV2
	// CustomActions 自定义动作；声明后插件须实现 pkgplugin.CustomActionExecutor
	CustomActions []*CustomActionDefinition
}

// CustomActionDefinition 自定义动作声明
type CustomActionDefinition struct {
	Name        string
	Description string
	// ApplicableStatus 允许触发该动作的组件状态
	ApplicableStatus []string
	// TimeoutSeconds 动作总时长预算（秒），含异步轮询
	TimeoutSeconds int32
	// InputSchema 动作输入参数 Schema（可选，无参数动作可为空）
	InputSchema map[string]interface{}
	// OutputSchema 动作输出结构 Schema（可选）
	OutputSchema map[string]interface{}
}

// ActionDefinitionV2 操作定义（新版，带 schema）
type ActionDefinitionV2 struct {
	Action      string
	Description string
	// TimeoutSeconds 该动作的总时长预算（秒），编排层据此设置整体步骤的超时。
	// 同步动作下它等同于单次插件调用超时；异步动作（首次返回 ComponentReady=false
	// 后由编排层轮询）还需覆盖等待就绪的全过程，因此 DBM 工单类动作会配到千秒级。
	// 轮询期间的单次 Get 调用另由 Get 动作自身的 TimeoutSeconds 约束。
	TimeoutSeconds int32
	InputSchema    map[string]interface{}
	OutputSchema   map[string]interface{}

	// RetryCount 目前是无效字段：会随组件模板落库，但编排层不读取，不影响执行行为。
	RetryCount int32
}

// ExecuteComponentResponse 组件操作响应
// Create/Update/Delete/Get 操作返回此结构，上层据此判断组件状态
type ExecuteComponentResponse struct {
	// Success 操作是否成功提交（不代表资源已就绪）
	Success bool
	// ComponentReady 组件是否已就绪（可被其他组件引用）
	ComponentReady bool
	// ComponentPhase 组件当前阶段（Pending/Running/Success/Failed 等）
	ComponentPhase string
	// Output 输出数据（由上层序列化后存入 component.Instance.output）
	Output interface{}
	// Error 错误信息（Success=false 时设置）
	Error error
}
