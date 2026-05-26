// Package depgraph provides package functionality.
package depgraph

// Cycle 表示一个循环路径
type Cycle struct {
	Path []string // 节点 ID 路径，形成循环
}

// CycleDetector 循环依赖检测器
type CycleDetector struct{}

// NewCycleDetector 创建循环检测器
func NewCycleDetector() *CycleDetector {
	return &CycleDetector{}
}

// DetectAll 检测图中所有循环 (DFS)
// 返回所有检测到的循环路径
func (d *CycleDetector) DetectAll(g *Graph) []Cycle {
	if g == nil {
		return nil
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	var cycles []Cycle
	visited := make(map[string]bool)
	recStack := make(map[string]bool)
	path := make([]string, 0)

	for id := range g.nodes {
		if !visited[id] {
			d.detectCyclesDFS(g, id, visited, recStack, path, &cycles)
		}
	}

	return cycles
}

// detectCyclesDFS 使用 DFS 检测循环
func (d *CycleDetector) detectCyclesDFS(
	g *Graph,
	nodeID string,
	visited, recStack map[string]bool,
	path []string,
	cycles *[]Cycle,
) {
	visited[nodeID] = true
	recStack[nodeID] = true
	path = append(path, nodeID)

	// 遍历该节点的所有依赖
	for _, depID := range g.adjacency[nodeID] {
		if !visited[depID] {
			d.detectCyclesDFS(g, depID, visited, recStack, path, cycles)
		} else if recStack[depID] {
			// 发现循环，提取循环路径
			cyclePath := d.extractCyclePath(path, depID)
			*cycles = append(*cycles, Cycle{Path: cyclePath})
		}
	}

	recStack[nodeID] = false
}

// extractCyclePath 从路径中提取循环部分
func (d *CycleDetector) extractCyclePath(path []string, cycleStart string) []string {
	for i, id := range path {
		if id == cycleStart {
			// 返回从 cycleStart 开始到路径末尾的部分，再加上 cycleStart 形成闭环
			cyclePath := make([]string, len(path)-i+1)
			copy(cyclePath, path[i:])
			cyclePath[len(cyclePath)-1] = cycleStart
			return cyclePath
		}
	}
	return nil
}

// DetectFromNode 从指定节点开始检测是否存在循环
// 用于验证添加新节点后是否会产生循环
func (d *CycleDetector) DetectFromNode(g *Graph, startID string) *Cycle {
	if g == nil || startID == "" {
		return nil
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	visited := make(map[string]bool)
	recStack := make(map[string]bool)
	path := make([]string, 0)

	cycle := d.detectSingleCycleDFS(g, startID, visited, recStack, path)
	return cycle
}

// detectSingleCycleDFS 检测单个循环
func (d *CycleDetector) detectSingleCycleDFS(
	g *Graph,
	nodeID string,
	visited, recStack map[string]bool,
	path []string,
) *Cycle {
	visited[nodeID] = true
	recStack[nodeID] = true
	path = append(path, nodeID)

	for _, depID := range g.adjacency[nodeID] {
		if !visited[depID] {
			if cycle := d.detectSingleCycleDFS(g, depID, visited, recStack, path); cycle != nil {
				return cycle
			}
		} else if recStack[depID] {
			cyclePath := d.extractCyclePath(path, depID)
			return &Cycle{Path: cyclePath}
		}
	}

	recStack[nodeID] = false
	return nil
}

// WouldCreateCycle 检测添加新的依赖边是否会产生循环
// from: 被依赖的节点 ID
// to: 依赖方的节点 ID（to 依赖 from）
// 返回：是否会产生循环，以及循环路径
func (d *CycleDetector) WouldCreateCycle(g *Graph, from, to string) (bool, *Cycle) {
	if g == nil || from == "" || to == "" {
		return false, nil
	}

	// 如果 from 节点不存在，不会产生循环
	if !g.HasNode(from) {
		return false, nil
	}

	// 如果 from == to，直接自循环
	if from == to {
		return true, &Cycle{Path: []string{from, to}}
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	// 检查从 from 出发是否能到达 to（如果能，添加 to -> from 的边会形成循环）
	// 注意：这里检查的是 from 的依赖链中是否包含 to
	visited := make(map[string]bool)
	path := make([]string, 0)

	if d.canReach(g, from, to, visited, path) {
		// 如果 from 能到达 to，那么添加 to -> from 的边会形成循环
		// 循环路径：to -> ... -> from -> to
		cyclePath := d.findPath(g, from, to)
		if cyclePath != nil {
			// 构建完整循环：to -> path -> from -> to
			fullCycle := append([]string{to}, cyclePath...)
			fullCycle = append(fullCycle, to)
			return true, &Cycle{Path: fullCycle}
		}
		return true, &Cycle{Path: []string{to, from, to}}
	}

	return false, nil
}

// canReach 检查从 start 出发是否能到达 target
func (d *CycleDetector) canReach(g *Graph, start, target string, visited map[string]bool, path []string) bool {
	if start == target {
		return true
	}

	visited[start] = true

	for _, depID := range g.adjacency[start] {
		if !visited[depID] {
			if d.canReach(g, depID, target, visited, path) {
				return true
			}
		}
	}

	return false
}

// findPath 查找从 start 到 target 的路径
func (d *CycleDetector) findPath(g *Graph, start, target string) []string {
	if start == target {
		return []string{start}
	}

	visited := make(map[string]bool)
	return d.findPathDFS(g, start, target, visited)
}

// findPathDFS 使用 DFS 查找路径
func (d *CycleDetector) findPathDFS(g *Graph, current, target string, visited map[string]bool) []string {
	if current == target {
		return []string{current}
	}

	visited[current] = true

	for _, depID := range g.adjacency[current] {
		if !visited[depID] {
			if path := d.findPathDFS(g, depID, target, visited); path != nil {
				return append([]string{current}, path...)
			}
		}
	}

	return nil
}

// ValidateDAG 校验图是否为 DAG（有向无环图）
func (d *CycleDetector) ValidateDAG(g *Graph) *ValidationResult {
	result := NewValidationResult()

	cycles := d.DetectAll(g)
	for _, cycle := range cycles {
		result.AddError(NewCyclicDependencyError(cycle.Path))
	}

	return result
}

// ValidateNodeAddition 校验添加节点后是否会产生循环
// newNode: 要添加的新节点
func (d *CycleDetector) ValidateNodeAddition(g *Graph, newNode Node) *ValidationResult {
	result := NewValidationResult()

	if newNode == nil {
		return result
	}

	newID := newNode.GetID()
	deps := newNode.GetDependencies()

	for _, dep := range deps {
		depID := dep.GetID()
		// 检查添加 newNode -> depID 的边是否会产生循环
		// 即 newNode 依赖 depID
		hasCycle, cycle := d.WouldCreateCycle(g, depID, newID)
		if hasCycle && cycle != nil {
			result.AddError(NewCyclicDependencyError(cycle.Path))
		}
	}

	return result
}
