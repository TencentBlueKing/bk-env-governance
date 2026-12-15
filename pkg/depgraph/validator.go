// Package depgraph provides package functionality.
package depgraph

// ValidateInput 校验输入
type ValidateInput struct {
	Node        Node           // 新建/更新的节点
	InputConfig map[string]any // 输入配置（含变量引用）
}

// Validator 依赖关系校验器
type Validator struct {
	cycleDetector *CycleDetector
	refValidator  *ReferenceValidator
}

// NewValidator 创建校验器
func NewValidator() *Validator {
	return &Validator{
		cycleDetector: NewCycleDetector(),
		refValidator:  NewReferenceValidator(),
	}
}

// Validate 校验组件实例的依赖关系（核心方法）
// 执行两项校验：
// 1. DAG 校验 - 检测循环依赖
// 2. 变量引用校验 - 检查引用是否都在 dependencies 中声明
func (v *Validator) Validate(graph *Graph, input *ValidateInput) *ValidationResult {
	result := NewValidationResult()

	if input == nil || input.Node == nil {
		return result
	}

	// 1. DAG 校验（循环依赖检测）
	dagResult := v.ValidateDAG(graph, input.Node)
	result.Merge(dagResult)

	// 2. 变量引用校验
	if input.InputConfig != nil {
		refResult := v.refValidator.ValidateReferencesWithDeps(
			input.InputConfig, input.Node.GetDependencies(), input.Node.GetID(),
		)
		result.Merge(refResult)
	}

	return result
}

// ValidateDAG 校验 DAG（循环依赖检测）
// 检查将新节点加入图后是否会产生循环
func (v *Validator) ValidateDAG(graph *Graph, newNode Node) *ValidationResult {
	result := NewValidationResult()

	if graph == nil || newNode == nil {
		return result
	}

	newID := newNode.GetID()
	deps := newNode.GetDependencies()

	for _, dep := range deps {
		depID := dep.GetID()
		if depID == "" {
			continue
		}

		// 检查依赖的节点是否存在
		if !graph.HasNode(depID) {
			// 依赖的节点不存在，如果是必需依赖则报错
			if dep.IsRequired() {
				result.AddError(NewRequiredDepNotFoundError(newID, depID))
			}
			continue
		}

		// 检查添加这条边是否会产生循环
		// newNode 依赖 depID，即边的方向是 depID <- newNode
		hasCycle, cycle := v.cycleDetector.WouldCreateCycle(graph, depID, newID)
		if hasCycle && cycle != nil {
			result.AddError(NewCyclicDependencyError(cycle.Path))
		}
	}

	return result
}

// ValidateReferences 校验变量引用
// 检查 inputConfig 中的变量引用是否都在 dependencies 中声明
func (v *Validator) ValidateReferences(
	inputConfig map[string]any,
	dependencies []Dependency,
	nodeID ...string,
) *ValidationResult {
	return v.refValidator.ValidateReferencesWithDeps(inputConfig, dependencies, nodeID...)
}

// ValidateComponentDeletion 校验删除组件是否安全
// 检查是否有其他节点依赖此节点
func (v *Validator) ValidateComponentDeletion(graph *Graph, nodeID string, force bool) *ValidationResult {
	result := NewValidationResult()

	if graph == nil || nodeID == "" {
		return result
	}

	// 如果强制删除，跳过校验
	if force {
		return result
	}

	// 获取依赖此节点的节点列表
	dependentIDs := graph.GetDependentIDs(nodeID)
	if len(dependentIDs) > 0 {
		result.AddError(NewHasDependentsError(nodeID, dependentIDs))
	}

	return result
}

// ValidateGraphDAG 校验整个图是否为 DAG
func (v *Validator) ValidateGraphDAG(graph *Graph) *ValidationResult {
	return v.cycleDetector.ValidateDAG(graph)
}
