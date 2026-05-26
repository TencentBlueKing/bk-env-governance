// Package plugin provides package functionality.
package plugin

import (
	"sync"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// PluginKey 插件注册表的复合键
// 同一 ComponentType 可注册多个不同 ProviderType 的插件实现
type PluginKey struct {
	Provider      types.ProviderType
	ComponentType types.ComponentType
}

// Registry 插件注册表
// 存储所有已注册的插件，提供按 (Provider, ComponentType) 复合键查询的能力
type Registry struct {
	mu      sync.RWMutex
	plugins map[PluginKey]Plugin
}

// globalRegistry 全局插件注册表单例
var globalRegistry = &Registry{
	plugins: make(map[PluginKey]Plugin),
}

// Register 注册插件到全局注册表
// 使用 (Provider, ComponentType) 复合键，同一 ComponentType 不同 Provider 不会互相覆盖
func Register(p Plugin) {
	globalRegistry.Register(p)
}

// Get 从全局注册表获取指定 (Provider, ComponentType) 的插件
func Get(provider types.ProviderType, ct types.ComponentType) (Plugin, bool) {
	return globalRegistry.Get(provider, ct)
}

// All 返回所有已注册的插件
func All() []Plugin {
	return globalRegistry.All()
}

// GetAllTemplates 返回所有已注册插件的模版定义
// 供 Registrar 调用，向 component-service 注册模版
func GetAllTemplates() []*TemplateDefinition {
	return globalRegistry.GetAllTemplates()
}

// Count 返回已注册插件数量
func Count() int {
	return globalRegistry.Count()
}

// Clear 清空全局注册表（仅用于测试）
func Clear() {
	globalRegistry.Clear()
}

// GetRegistry 返回全局注册表实例
// 供需要直接访问 Registry 的场景使用
func GetRegistry() *Registry {
	return globalRegistry
}

// Register 注册插件到此注册表实例
func (r *Registry) Register(p Plugin) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := PluginKey{Provider: p.Provider(), ComponentType: p.ComponentType()}
	r.plugins[key] = p
}

// Get 从此注册表实例获取指定 (Provider, ComponentType) 的插件
func (r *Registry) Get(provider types.ProviderType, ct types.ComponentType) (Plugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := PluginKey{Provider: provider, ComponentType: ct}
	p, ok := r.plugins[key]
	return p, ok
}

// All 返回此注册表实例中所有已注册的插件
func (r *Registry) All() []Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Plugin, 0, len(r.plugins))
	for _, p := range r.plugins {
		result = append(result, p)
	}
	return result
}

// GetAllTemplates 返回此注册表实例中所有已注册插件的模版定义
func (r *Registry) GetAllTemplates() []*TemplateDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*TemplateDefinition, 0, len(r.plugins))
	for _, p := range r.plugins {
		result = append(result, p.Template())
	}
	return result
}

// Count 返回此注册表实例中已注册插件数量
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.plugins)
}

// Clear 清空此注册表实例（仅用于测试）
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plugins = make(map[PluginKey]Plugin)
}

// NewRegistry 创建新的注册表实例
// 用于测试或需要隔离注册表的场景
func NewRegistry() *Registry {
	return &Registry{
		plugins: make(map[PluginKey]Plugin),
	}
}
