// Package depgraph provides package functionality.
package depgraph

import "errors"

// ErrCyclicDependency 循环依赖错误
var ErrCyclicDependency = errors.New("graph contains cyclic dependency")

// TopologyLevel 拓扑层级（同层可并行执行）
type TopologyLevel struct {
	Level int      // 层级编号（从 0 开始）
	Nodes []string // 该层级的节点 ID 列表
}

// TopologySorter 拓扑排序器
type TopologySorter struct{}

// NewTopologySorter 创建拓扑排序器
func NewTopologySorter() *TopologySorter {
	return &TopologySorter{}
}

// Sort 拓扑排序 (Kahn 算法)
// 返回：排序结果、分层结果、错误
// 排序结果：节点 ID 列表，按依赖顺序排列（被依赖的节点在前）
// 分层结果：同层节点可并行执行
func (s *TopologySorter) Sort(g *Graph) (order []string, levels []TopologyLevel, err error) {
	if g == nil {
		return nil, nil, nil
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	// 计算每个节点的入度（被多少节点依赖）
	// 注意：在我们的图中，adjacency[id] 表示 id 依赖的节点
	// 所以入度应该用 reverse 来计算（有多少节点依赖 id）
	// 但对于拓扑排序，我们关注的是"依赖谁"，所以用 adjacency 计算出度
	// 拓扑排序：先处理没有依赖的节点

	// 计算每个节点的出度（依赖多少节点）
	outDegree := make(map[string]int)
	for id := range g.nodes {
		outDegree[id] = len(g.adjacency[id])
	}

	// 找出所有出度为 0 的节点（没有依赖的节点）
	queue := make([]string, 0)
	for id, degree := range outDegree {
		if degree == 0 {
			queue = append(queue, id)
		}
	}

	order = make([]string, 0, len(g.nodes))
	levels = make([]TopologyLevel, 0)
	levelNum := 0

	// Kahn 算法
	for len(queue) > 0 {
		// 当前层级的节点
		currentLevel := TopologyLevel{
			Level: levelNum,
			Nodes: make([]string, len(queue)),
		}
		copy(currentLevel.Nodes, queue)
		levels = append(levels, currentLevel)

		nextQueue := make([]string, 0)
		for _, nodeID := range queue {
			order = append(order, nodeID)

			// 遍历所有依赖此节点的节点，减少它们的出度
			for _, dependerID := range g.reverse[nodeID] {
				outDegree[dependerID]--
				if outDegree[dependerID] == 0 {
					nextQueue = append(nextQueue, dependerID)
				}
			}
		}

		queue = nextQueue
		levelNum++
	}

	// 检查是否所有节点都被处理
	if len(order) != len(g.nodes) {
		return nil, nil, ErrCyclicDependency
	}

	return order, levels, nil
}

// ReverseSort 逆向拓扑排序（用于删除顺序）
// 返回的顺序与 Sort 相反：依赖其他节点的在前，被依赖的在后
func (s *TopologySorter) ReverseSort(g *Graph) (order []string, levels []TopologyLevel, err error) {
	forwardOrder, forwardLevels, err := s.Sort(g)
	if err != nil {
		return nil, nil, err
	}

	// 反转顺序
	order = make([]string, len(forwardOrder))
	for i, id := range forwardOrder {
		order[len(forwardOrder)-1-i] = id
	}

	// 反转层级
	levels = make([]TopologyLevel, len(forwardLevels))
	for i, level := range forwardLevels {
		levels[len(forwardLevels)-1-i] = TopologyLevel{
			Level: len(forwardLevels) - 1 - i,
			Nodes: level.Nodes,
		}
	}

	return order, levels, nil
}

// SubgraphSort 对子图排序（指定节点及其依赖）
// nodeIDs: 要排序的节点 ID 列表
// includeDeps: 是否包含这些节点的依赖
func (s *TopologySorter) SubgraphSort(
	g *Graph,
	nodeIDs []string,
	includeDeps bool,
) (order []string, levels []TopologyLevel, err error) {
	if g == nil || len(nodeIDs) == 0 {
		return nil, nil, nil
	}

	// 构建子图
	subgraph := NewGraph()
	visited := make(map[string]bool)

	// 收集要包含的节点
	toInclude := make(map[string]bool)
	for _, id := range nodeIDs {
		toInclude[id] = true
	}

	// 如果需要包含依赖，则递归收集所有依赖
	if includeDeps {
		for _, id := range nodeIDs {
			s.collectDependencies(g, id, toInclude, visited)
		}
	}

	// 构建子图
	g.mu.RLock()
	for id := range toInclude {
		if node, ok := g.nodes[id]; ok {
			// 创建一个只包含子图内依赖的节点
			filteredNode := &filteredDependencyNode{
				node:      node,
				toInclude: toInclude,
			}
			subgraph.AddNode(filteredNode)
		}
	}
	g.mu.RUnlock()

	return s.Sort(subgraph)
}

// collectDependencies 递归收集节点的所有依赖
func (s *TopologySorter) collectDependencies(
	g *Graph,
	nodeID string,
	toInclude map[string]bool,
	visited map[string]bool,
) {
	if visited[nodeID] {
		return
	}
	visited[nodeID] = true
	toInclude[nodeID] = true

	g.mu.RLock()
	deps := g.adjacency[nodeID]
	g.mu.RUnlock()

	for _, depID := range deps {
		s.collectDependencies(g, depID, toInclude, visited)
	}
}

// filteredDependencyNode 过滤依赖的节点包装
type filteredDependencyNode struct {
	node      Node
	toInclude map[string]bool
}

func (n *filteredDependencyNode) GetID() string   { return n.node.GetID() }
func (n *filteredDependencyNode) GetType() string { return n.node.GetType() }
func (n *filteredDependencyNode) GetDependencies() []Dependency {
	deps := n.node.GetDependencies()
	filtered := make([]Dependency, 0, len(deps))
	for _, dep := range deps {
		if n.toInclude[dep.GetID()] {
			filtered = append(filtered, dep)
		}
	}
	return filtered
}

// Ensure filteredDependencyNode implements Node
var _ Node = (*filteredDependencyNode)(nil)

// GetDeployOrder 获取部署顺序（Sort 的别名，语义更清晰）
func (s *TopologySorter) GetDeployOrder(g *Graph) (order []string, levels []TopologyLevel, err error) {
	return s.Sort(g)
}

// GetDeleteOrder 获取删除顺序（ReverseSort 的别名，语义更清晰）
func (s *TopologySorter) GetDeleteOrder(g *Graph) (order []string, levels []TopologyLevel, err error) {
	return s.ReverseSort(g)
}
