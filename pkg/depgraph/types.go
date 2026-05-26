// Package depgraph 提供依赖图管理和校验功能。
// 支持循环依赖检测、类型约束校验、变量引用校验等。
package depgraph

// Node 依赖图节点接口 - 任何满足此接口的类型都可用于构建依赖图
type Node interface {
	// GetID 返回节点唯一标识
	GetID() string

	// GetType 返回节点类型（用于类型约束校验）
	GetType() string

	// GetDependencies 返回直接依赖列表（邻接表）
	GetDependencies() []Dependency
}

// Dependency 依赖声明接口
type Dependency interface {
	// GetID 返回依赖的节点ID
	GetID() string

	// GetRef 返回节点引用别名
	GetRef() string

	// IsRequired 返回是否为必需依赖
	IsRequired() bool
}

// SimpleNode 简单节点实现，用于测试和简单场景
type SimpleNode struct {
	ID   string             // 节点唯一标识
	Type string             // 节点类型
	Ref  string             // 节点引用别名
	Deps []SimpleDependency // 直接依赖列表
}

// GetID 实现 Node 接口
func (n *SimpleNode) GetID() string {
	return n.ID
}

// GetType 实现 Node 接口
func (n *SimpleNode) GetType() string {
	return n.Type
}

// GetRef 实现 Node 接口
func (n *SimpleNode) GetRef() string {
	return n.Ref
}

// GetDependencies 实现 Node 接口
func (n *SimpleNode) GetDependencies() []Dependency {
	result := make([]Dependency, len(n.Deps))
	for i := range n.Deps {
		result[i] = &n.Deps[i]
	}
	return result
}

// SimpleDependency 简单依赖声明实现
type SimpleDependency struct {
	ID       string // 依赖的节点ID
	Ref      string // 节点引用别名
	Required bool   // 是否必需
}

// GetID 实现 Dependency 接口
func (d *SimpleDependency) GetID() string {
	return d.ID
}

// GetRef 实现 Dependency 接口
func (d *SimpleDependency) GetRef() string {
	return d.Ref
}

// IsRequired 实现 Dependency 接口
func (d *SimpleDependency) IsRequired() bool {
	return d.Required
}

// Ensure SimpleNode implements Node interface
var _ Node = (*SimpleNode)(nil)

// Ensure SimpleDependency implements Dependency interface
var _ Dependency = (*SimpleDependency)(nil)
