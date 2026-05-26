// Package depgraph provides package functionality.
package depgraph

import "sync"

// Graph 有向依赖图（邻接表实现）
// 边的方向：from -> to 表示 to 依赖 from（from 被 to 依赖）
type Graph struct {
	mu        sync.RWMutex
	nodes     map[string]Node     // id -> node
	adjacency map[string][]string // id -> 直接依赖的 ids（节点依赖谁）
	reverse   map[string][]string // id -> 被谁依赖（谁依赖这个节点）
	refIndex  map[string]string   // ref -> id（用于变量引用校验）
}

// NewGraph 创建一个空的依赖图
func NewGraph() *Graph {
	return &Graph{
		nodes:     make(map[string]Node),
		adjacency: make(map[string][]string),
		reverse:   make(map[string][]string),
		refIndex:  make(map[string]string),
	}
}

// AddNode 添加节点，自动解析其依赖关系构建邻接表
func (g *Graph) AddNode(node Node) {
	if node == nil {
		return
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	id := node.GetID()
	if id == "" {
		return
	}

	// 如果节点已存在，先移除旧的边关系
	if _, exists := g.nodes[id]; exists {
		if ref := graphNodeRef(g.nodes[id]); ref != "" && g.refIndex[ref] == id {
			delete(g.refIndex, ref)
		}
		g.removeEdgesUnsafe(id)
	}

	// 添加节点
	g.nodes[id] = node
	if ref := graphNodeRef(node); ref != "" {
		g.refIndex[ref] = id
	}

	// 构建邻接表（节点依赖谁）
	deps := node.GetDependencies()
	depIDs := make([]string, 0, len(deps))
	for _, dep := range deps {
		depID := dep.GetID()
		if depID != "" {
			depIDs = append(depIDs, depID)
			// 更新反向邻接表（谁依赖这个节点）
			g.reverse[depID] = appendUnique(g.reverse[depID], id)
		}
	}
	g.adjacency[id] = depIDs
}

// RemoveNode 移除节点及其相关边
func (g *Graph) RemoveNode(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	// 移除边关系
	g.removeEdgesUnsafe(id)

	// 移除节点
	if ref := graphNodeRef(g.nodes[id]); ref != "" && g.refIndex[ref] == id {
		delete(g.refIndex, ref)
	}
	delete(g.nodes, id)
}

// removeEdgesUnsafe 移除节点的所有边关系（不加锁）
func (g *Graph) removeEdgesUnsafe(id string) {
	// 移除该节点的依赖（从邻接表）
	for _, depID := range g.adjacency[id] {
		g.reverse[depID] = removeFromSlice(g.reverse[depID], id)
	}
	delete(g.adjacency, id)

	// 移除其他节点对该节点的依赖（从反向邻接表）
	for _, dependerID := range g.reverse[id] {
		g.adjacency[dependerID] = removeFromSlice(g.adjacency[dependerID], id)
	}
	delete(g.reverse, id)
}

// GetNode 获取节点
func (g *Graph) GetNode(id string) Node {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.nodes[id]
}

// GetNodeByRef 通过 ref 获取节点
func (g *Graph) GetNodeByRef(ref string) Node {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if id, ok := g.refIndex[ref]; ok {
		return g.nodes[id]
	}
	return nil
}

// GetDependencies 获取节点的直接依赖（该节点依赖谁）
func (g *Graph) GetDependencies(id string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	depIDs := g.adjacency[id]
	result := make([]Node, 0, len(depIDs))
	for _, depID := range depIDs {
		if node, ok := g.nodes[depID]; ok {
			result = append(result, node)
		}
	}
	return result
}

// GetDependencyIDs 获取节点的直接依赖 ID 列表
func (g *Graph) GetDependencyIDs(id string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	// 返回副本，避免外部修改
	deps := g.adjacency[id]
	result := make([]string, len(deps))
	copy(result, deps)
	return result
}

// GetDependents 获取依赖该节点的节点列表（谁依赖这个节点）
func (g *Graph) GetDependents(id string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	dependerIDs := g.reverse[id]
	result := make([]Node, 0, len(dependerIDs))
	for _, dependerID := range dependerIDs {
		if node, ok := g.nodes[dependerID]; ok {
			result = append(result, node)
		}
	}
	return result
}

// GetDependentIDs 获取依赖该节点的节点 ID 列表
func (g *Graph) GetDependentIDs(id string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	// 返回副本，避免外部修改
	deps := g.reverse[id]
	result := make([]string, len(deps))
	copy(result, deps)
	return result
}

// GetAllNodes 获取所有节点
func (g *Graph) GetAllNodes() []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	result := make([]Node, 0, len(g.nodes))
	for _, node := range g.nodes {
		result = append(result, node)
	}
	return result
}

// GetAllNodeIDs 获取所有节点 ID
func (g *Graph) GetAllNodeIDs() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	result := make([]string, 0, len(g.nodes))
	for id := range g.nodes {
		result = append(result, id)
	}
	return result
}

// HasNode 检查节点是否存在
func (g *Graph) HasNode(id string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	_, exists := g.nodes[id]
	return exists
}

// HasEdge 检查是否存在边 (from 被 to 依赖，即 to 依赖 from)
func (g *Graph) HasEdge(from, to string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return contains(g.adjacency[to], from)
}

// NodeCount 返回节点数量
func (g *Graph) NodeCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.nodes)
}

func graphNodeRef(node Node) string {
	if node == nil {
		return ""
	}
	refNode, ok := node.(interface{ GetRef() string })
	if !ok {
		return ""
	}
	return refNode.GetRef()
}

// Clone 克隆图（浅拷贝节点，深拷贝边关系）
func (g *Graph) Clone() *Graph {
	g.mu.RLock()
	defer g.mu.RUnlock()

	clone := NewGraph()
	for id, node := range g.nodes {
		clone.nodes[id] = node
	}
	for id, deps := range g.adjacency {
		clone.adjacency[id] = append([]string{}, deps...)
	}
	for id, deps := range g.reverse {
		clone.reverse[id] = append([]string{}, deps...)
	}
	for ref, id := range g.refIndex {
		clone.refIndex[ref] = id
	}
	return clone
}

// 辅助函数

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func appendUnique(slice []string, item string) []string {
	if contains(slice, item) {
		return slice
	}
	return append(slice, item)
}

func removeFromSlice(slice []string, item string) []string {
	result := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != item {
			result = append(result, s)
		}
	}
	return result
}
