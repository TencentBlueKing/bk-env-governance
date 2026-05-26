// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// BasePlugin 基础插件结构
// 可嵌入到具体插件实现中，提供通用的元数据访问和默认的不支持操作实现
// 具体插件只需覆盖其支持的操作方法即可
type BasePlugin struct {
	provider      types.ProviderType
	componentType types.ComponentType
	template      *TemplateDefinition
	capabilities  *Capabilities
}

// NewBasePlugin 创建基础插件实例
// 自动从 Template.InstanceTypes 生成 Capabilities
func NewBasePlugin(provider types.ProviderType, ct types.ComponentType, tmpl *TemplateDefinition) *BasePlugin {
	return &BasePlugin{
		provider:      provider,
		componentType: ct,
		template:      tmpl,
		capabilities:  CapabilitiesFromInstanceTypes(tmpl.InstanceTypes),
	}
}

// Provider 返回组件提供者
func (b *BasePlugin) Provider() types.ProviderType {
	return b.provider
}

// ComponentType 返回组件类型
func (b *BasePlugin) ComponentType() types.ComponentType {
	return b.componentType
}

// Template 返回组件模版定义
func (b *BasePlugin) Template() *TemplateDefinition {
	return b.template
}

// Capabilities 返回能力声明
func (b *BasePlugin) Capabilities() *Capabilities {
	return b.capabilities
}

// ==================== 默认实现（返回不支持错误）====================
// 具体插件按需覆盖这些方法

// Create 创建资源（默认返回不支持错误）
func (b *BasePlugin) Create(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(b.componentType), "create")
}

// Get 获取资源信息（默认返回不支持错误）
func (b *BasePlugin) Get(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(b.componentType), "get")
}

// Update 更新资源（默认返回不支持错误）
func (b *BasePlugin) Update(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(b.componentType), "update")
}

// Delete 删除资源（默认返回不支持错误）
func (b *BasePlugin) Delete(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(b.componentType), "delete")
}

// HealthCheck 健康检查（默认返回不支持错误）
func (b *BasePlugin) HealthCheck(ctx context.Context, config map[string]interface{}) (*types.HealthCheckResult, error) {
	return nil, types.ErrOperationNotSupported(string(b.componentType), "health_check")
}
