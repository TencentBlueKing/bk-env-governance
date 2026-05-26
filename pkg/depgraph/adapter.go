// Package depgraph provides package functionality.
package depgraph

import (
	"encoding/json"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ComponentNodeAdapter 将 model.ComponentInstance 适配为 Node 接口
// 用于将数据库中的组件实例转换为依赖图节点
type ComponentNodeAdapter struct {
	instance *model.ComponentInstance
	deps     []model.ComponentDependency
}

// NewComponentNodeAdapter 创建适配器
func NewComponentNodeAdapter(instance *model.ComponentInstance) *ComponentNodeAdapter {
	adapter := &ComponentNodeAdapter{
		instance: instance,
	}

	// 解析 Dependencies JSON
	if len(instance.Dependencies) > 0 {
		var deps []model.ComponentDependency
		if err := json.Unmarshal(instance.Dependencies, &deps); err == nil {
			adapter.deps = deps
		}
	}

	return adapter
}

// GetID 实现 Node 接口
func (a *ComponentNodeAdapter) GetID() string {
	return a.instance.ComponentID
}

// GetType 实现 Node 接口
func (a *ComponentNodeAdapter) GetType() string {
	return a.instance.ComponentType
}

// GetRef 实现 Node 接口
func (a *ComponentNodeAdapter) GetRef() string {
	return strings.TrimSpace(a.instance.Name)
}

// GetDependencies 实现 Node 接口
func (a *ComponentNodeAdapter) GetDependencies() []Dependency {
	result := make([]Dependency, len(a.deps))
	for i := range a.deps {
		result[i] = &ComponentDependencyAdapter{dep: &a.deps[i]}
	}
	return result
}

// GetInstance 返回底层的 ComponentInstance（用于需要访问原始数据的场景）
func (a *ComponentNodeAdapter) GetInstance() *model.ComponentInstance {
	return a.instance
}

// ComponentDependencyAdapter 将 model.ComponentDependency 适配为 Dependency 接口
type ComponentDependencyAdapter struct {
	dep *model.ComponentDependency
}

// GetID 实现 Dependency 接口
func (d *ComponentDependencyAdapter) GetID() string {
	return d.dep.ComponentID
}

// GetRef 实现 Dependency 接口
func (d *ComponentDependencyAdapter) GetRef() string {
	return d.dep.ComponentRef
}

// IsRequired 实现 Dependency 接口
func (d *ComponentDependencyAdapter) IsRequired() bool {
	return d.dep.IsRequired
}

// 确保实现了接口
var (
	_ Node       = (*ComponentNodeAdapter)(nil)
	_ Dependency = (*ComponentDependencyAdapter)(nil)
)
