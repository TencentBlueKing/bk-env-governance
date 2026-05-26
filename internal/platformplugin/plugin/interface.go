// Package plugin 定义 platform-plugin 的插件框架。
//
// 提供统一的 Plugin 接口、能力声明、模版定义等核心抽象，
// 使各组件插件（Cluster/Namespace/Etcd/MySQL）能够以一致的方式注册和使用。
package plugin

import (
	"context"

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
	// Icon 图标 URL
	Icon string
	// Tags 标签列表
	Tags []string
	// Metadata 元数据
	Metadata map[string]interface{}
	// InstanceTypes 实例类型定义（核心字段）
	// key 为 types.InstanceType 常量（如 types.InstanceTypeManaged）
	InstanceTypes map[types.InstanceType]*InstanceTypeDefinition
}

// InstanceTypeDefinition 实例类型定义
type InstanceTypeDefinition struct {
	// Title 显示标题
	Title string
	// Description 描述
	Description string
	// Lifecycle 该实例类型的生命周期定义
	Lifecycle *UnifiedLifecycle
}

// UnifiedLifecycle 统一生命周期定义（五种标准操作）
type UnifiedLifecycle struct {
	Create      *ActionDefinitionV2
	Update      *ActionDefinitionV2
	Delete      *ActionDefinitionV2
	Get         *ActionDefinitionV2
	HealthCheck *ActionDefinitionV2
}

// ActionDefinitionV2 操作定义（新版，带 schema）
type ActionDefinitionV2 struct {
	Action         string
	Description    string
	TimeoutSeconds int32
	RetryCount     int32
	InputSchema    map[string]interface{}
	OutputSchema   map[string]interface{}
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
