// Package environment provides environment management service.
package environment

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// CanvasDiff holds the result of canvas diff computation.
type CanvasDiff struct {
	Creates   []*pb.CanvasComponentSpec  // Components to create (no ID provided)
	Updates   []*pb.CanvasComponentSpec  // Components to update (ID exists and has changes)
	Deletes   []*model.ComponentInstance // Components to delete (in DB but not in canvas)
	Unchanged []*model.ComponentInstance // Components unchanged (in DB and canvas, no changes)
}

// Summary returns a summary of the diff.
func (d *CanvasDiff) Summary() *pb.CanvasSaveSummary {
	return &pb.CanvasSaveSummary{
		CreatedCount:   int32(len(d.Creates)),
		UpdatedCount:   int32(len(d.Updates)),
		DeletedCount:   int32(len(d.Deletes)),
		UnchangedCount: int32(len(d.Unchanged)),
		TotalCount:     int32(len(d.Creates) + len(d.Updates) + len(d.Unchanged)),
	}
}

// computeCanvasDiff computes the diff between existing components and submitted canvas specs.
func computeCanvasDiff(existing []*model.ComponentInstance, specs []*pb.CanvasComponentSpec) *CanvasDiff {
	diff := &CanvasDiff{}

	// Build a map of existing components by component_id
	existingMap := make(map[string]*model.ComponentInstance)
	for _, inst := range existing {
		existingMap[inst.ComponentID] = inst
	}

	// Track which IDs were submitted
	submittedIDs := make(map[string]bool)

	for _, spec := range specs {
		if spec.ComponentId == "" {
			// No ID means new component
			diff.Creates = append(diff.Creates, spec)
		} else if inst, ok := existingMap[spec.ComponentId]; ok {
			// ID exists in database
			submittedIDs[spec.ComponentId] = true
			if hasChanges(inst, spec) {
				diff.Updates = append(diff.Updates, spec)
			} else {
				diff.Unchanged = append(diff.Unchanged, inst)
			}
		}
		// Ignore submitted IDs that don't exist in DB (may have been deleted by another user)
	}

	// Components in DB but not submitted should be deleted
	for id, inst := range existingMap {
		if !submittedIDs[id] {
			diff.Deletes = append(diff.Deletes, inst)
		}
	}

	return diff
}

// hasChanges checks if a component instance has changes compared to the spec.
func hasChanges(inst *model.ComponentInstance, spec *pb.CanvasComponentSpec) bool {
	// Compare name
	if inst.Name != spec.Name {
		return true
	}

	// Compare display_name
	if inst.DisplayName != spec.DisplayName {
		return true
	}

	// Compare description
	if inst.Description != spec.Description {
		return true
	}

	// Compare provider (non-empty spec value overrides)
	if spec.Provider != "" && inst.Provider != spec.Provider {
		return true
	}

	// Compare instance_type (non-empty spec value overrides)
	if spec.InstanceType != "" && inst.InstanceType != spec.InstanceType {
		return true
	}

	// Compare input_config
	if spec.InputConfig != nil {
		specConfigBytes, err := json.Marshal(spec.InputConfig.AsMap())
		if err == nil && !jsonutil.SemanticEqual(inst.InputConfig, specConfigBytes) {
			return true
		}
	}

	// Compare dependencies
	if !dependenciesEqual(inst, spec) {
		return true
	}

	return false
}

func canvasNamespaceFromSpec(spec *pb.CanvasComponentSpec) string {
	if spec == nil {
		return ""
	}
	if name := strings.TrimSpace(spec.Name); name != "" {
		return name
	}
	return strings.TrimSpace(spec.ComponentRef)
}

func canvasNamespaceFromInstance(inst *model.ComponentInstance) string {
	if inst == nil {
		return ""
	}
	return strings.TrimSpace(inst.Name)
}

func canvasSpecNodeID(spec *pb.CanvasComponentSpec) string {
	if spec == nil {
		return ""
	}
	if spec.ComponentId != "" {
		return spec.ComponentId
	}
	return "temp:" + canvasNamespaceFromSpec(spec)
}

func buildCanvasAliasToIDMap(specs []*pb.CanvasComponentSpec) map[string]string {
	refToID := make(map[string]string)
	for _, spec := range specs {
		id := canvasSpecNodeID(spec)
		if id == "" {
			continue
		}
		if name := strings.TrimSpace(spec.Name); name != "" {
			refToID[name] = id
		}
		if ref := strings.TrimSpace(spec.ComponentRef); ref != "" {
			refToID[ref] = id
		}
	}
	return refToID
}

// dependenciesEqual compares dependencies between instance and spec.
func dependenciesEqual(inst *model.ComponentInstance, spec *pb.CanvasComponentSpec) bool {
	// Parse instance dependencies
	var instDeps []model.ComponentDependency
	if inst.Dependencies != nil {
		if err := json.Unmarshal(inst.Dependencies, &instDeps); err != nil {
			return false
		}
	}

	// Quick length check
	if len(instDeps) != len(spec.Dependencies) {
		return false
	}

	// Build map for comparison
	instDepMap := make(map[string]model.ComponentDependency)
	for _, dep := range instDeps {
		key := dep.ComponentID
		if key == "" {
			key = dep.ComponentRef
		}
		instDepMap[key] = dep
	}

	// Compare each spec dependency
	for _, specDep := range spec.Dependencies {
		key := specDep.ComponentId
		if key == "" {
			key = specDep.ComponentRef
		}
		instDep, ok := instDepMap[key]
		if !ok {
			return false
		}
		if instDep.IsRequired != specDep.IsRequired {
			return false
		}
	}

	return true
}

// CanvasNode implements depgraph.Node interface for canvas validation.
type CanvasNode struct {
	ID            string
	Type          string
	Ref           string
	ComponentDeps []CanvasDep
}

// GetID implements Node interface.
func (n *CanvasNode) GetID() string {
	return n.ID
}

// GetType implements Node interface.
func (n *CanvasNode) GetType() string {
	return n.Type
}

// GetRef implements Node interface.
func (n *CanvasNode) GetRef() string {
	return n.Ref
}

// GetDependencies implements Node interface.
func (n *CanvasNode) GetDependencies() []depgraph.Dependency {
	result := make([]depgraph.Dependency, len(n.ComponentDeps))
	for i := range n.ComponentDeps {
		result[i] = &n.ComponentDeps[i]
	}
	return result
}

// CanvasDep implements depgraph.Dependency interface.
type CanvasDep struct {
	ID       string
	Ref      string
	Required bool
}

// GetID implements Dependency interface.
func (d *CanvasDep) GetID() string {
	return d.ID
}

// GetRef implements Dependency interface.
func (d *CanvasDep) GetRef() string {
	return d.Ref
}

// IsRequired implements Dependency interface.
func (d *CanvasDep) IsRequired() bool {
	return d.Required
}

// Ensure interfaces are implemented.
var _ depgraph.Node = (*CanvasNode)(nil)
var _ depgraph.Dependency = (*CanvasDep)(nil)

// buildCanvasGraph builds a dependency graph from canvas specs.
// For new components (no ID), we use a temporary ID based on instance name.
func buildCanvasGraph(specs []*pb.CanvasComponentSpec, templateTypes map[string]string) *depgraph.Graph {
	graph := depgraph.NewGraph()

	// Build alias -> ID mapping for resolving dependencies
	refToID := buildCanvasAliasToIDMap(specs)

	// Add all nodes to the graph
	for _, spec := range specs {
		id := canvasSpecNodeID(spec)

		// Get component type from template
		componentType := ""
		if templateTypes != nil {
			componentType = templateTypes[spec.TemplateId]
		}

		// Build dependencies
		deps := make([]CanvasDep, 0, len(spec.Dependencies))
		for _, dep := range spec.Dependencies {
			depID := dep.ComponentId
			if depID == "" && dep.ComponentRef != "" {
				// Resolve ref to ID
				depID = refToID[dep.ComponentRef]
			}
			deps = append(deps, CanvasDep{
				ID:       depID,
				Ref:      dep.ComponentRef,
				Required: dep.IsRequired,
			})
		}

		node := &CanvasNode{
			ID:            id,
			Type:          componentType,
			Ref:           canvasNamespaceFromSpec(spec),
			ComponentDeps: deps,
		}
		graph.AddNode(node)
	}

	return graph
}

// validateCanvasDAG validates the canvas dependency graph for cycles.
func validateCanvasDAG(graph *depgraph.Graph, validator *depgraph.Validator) *depgraph.ValidationResult {
	return validator.ValidateGraphDAG(graph)
}

// validateCanvasReferences validates variable references in desired_config for all canvas components.
// It ensures that template variable references (e.g. {{ .mysql.host }}) in input_config
// are declared in the component's dependencies list.
func validateCanvasReferences(
	specs []*pb.CanvasComponentSpec,
	validator *depgraph.Validator,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	graph := buildCanvasGraph(specs, nil)
	refToID := buildCanvasAliasToIDMap(specs)

	for _, spec := range specs {
		if spec.InputConfig == nil {
			continue
		}
		config := spec.InputConfig.AsMap()
		deps := buildReferenceValidationDeps(spec, graph, refToID)
		refResult := validator.ValidateReferences(config, deps)
		result.Merge(refResult)
	}
	return result
}

// buildReferenceValidationDeps 收集当前组件可引用的上游依赖集合。
// 移除 componentTypeDependencies 约束后，变量引用校验需要显式放行
// 已声明直接依赖及其可达上游依赖，避免合法的传递性引用被误判。
func buildReferenceValidationDeps(
	spec *pb.CanvasComponentSpec,
	graph *depgraph.Graph,
	refToID map[string]string,
) []depgraph.Dependency {
	if spec == nil {
		return nil
	}

	refSet := make(map[string]struct{})
	queue := make([]string, 0, len(spec.Dependencies))
	visited := make(map[string]struct{})

	for _, dep := range spec.Dependencies {
		if dep == nil {
			continue
		}

		depID := dep.ComponentId
		if depID == "" && dep.ComponentRef != "" {
			depID = refToID[dep.ComponentRef]
		}
		if depID != "" {
			if ref := graphNodeRef(graph.GetNode(depID)); ref != "" {
				refSet[ref] = struct{}{}
			}
			// Also allow references by componentRef (e.g. {{ .mysql.host }})
			if dep.ComponentRef != "" {
				refSet[dep.ComponentRef] = struct{}{}
			}
			queue = append(queue, depID)
		} else if dep.ComponentRef != "" {
			refSet[dep.ComponentRef] = struct{}{}
		}
	}

	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]
		if _, ok := visited[currentID]; ok {
			continue
		}
		visited[currentID] = struct{}{}

		node := graph.GetNode(currentID)
		if ref := graphNodeRef(node); ref != "" {
			refSet[ref] = struct{}{}
		}

		for _, depID := range graph.GetDependencyIDs(currentID) {
			if depID == "" {
				continue
			}
			if _, ok := visited[depID]; ok {
				continue
			}
			queue = append(queue, depID)
		}
	}

	refs := make([]string, 0, len(refSet))
	for ref := range refSet {
		refs = append(refs, ref)
	}
	sort.Strings(refs)

	deps := make([]depgraph.Dependency, 0, len(refs))
	for _, ref := range refs {
		deps = append(deps, &CanvasDep{Ref: ref, Required: true})
	}
	return deps
}

func graphNodeRef(node depgraph.Node) string {
	if node == nil {
		return ""
	}
	refNode, ok := node.(interface{ GetRef() string })
	if !ok {
		return ""
	}
	return strings.TrimSpace(refNode.GetRef())
}

// CanvasSaveResultBuilder helps build save results.
type CanvasSaveResultBuilder struct {
	results []*pb.CanvasSaveResult
}

// NewCanvasSaveResultBuilder creates a new builder.
func NewCanvasSaveResultBuilder() *CanvasSaveResultBuilder {
	return &CanvasSaveResultBuilder{
		results: make([]*pb.CanvasSaveResult, 0),
	}
}

// AddCreate adds a create result.
func (b *CanvasSaveResultBuilder) AddCreate(componentID, componentRef, name string, success bool, err string) {
	b.results = append(b.results, &pb.CanvasSaveResult{
		ComponentId:  componentID,
		ComponentRef: componentRef,
		Name:         name,
		Operation:    pb.CanvasOperation_CANVAS_OPERATION_CREATE,
		Success:      success,
		Error:        err,
	})
}

// AddUpdate adds an update result.
func (b *CanvasSaveResultBuilder) AddUpdate(componentID, name string, success bool, err string) {
	b.results = append(b.results, &pb.CanvasSaveResult{
		ComponentId: componentID,
		Name:        name,
		Operation:   pb.CanvasOperation_CANVAS_OPERATION_UPDATE,
		Success:     success,
		Error:       err,
	})
}

// AddDelete adds a delete result.
func (b *CanvasSaveResultBuilder) AddDelete(componentID, componentRef, name string, success bool, err string) {
	b.results = append(b.results, &pb.CanvasSaveResult{
		ComponentId:  componentID,
		ComponentRef: componentRef,
		Name:         name,
		Operation:    pb.CanvasOperation_CANVAS_OPERATION_DELETE,
		Success:      success,
		Error:        err,
	})
}

// Build returns the results.
func (b *CanvasSaveResultBuilder) Build() []*pb.CanvasSaveResult {
	return b.results
}

// specToModelDeps converts proto dependencies to model dependencies.
func specToModelDeps(spec *pb.CanvasComponentSpec, refToID map[string]string) ([]byte, error) {
	if len(spec.Dependencies) == 0 {
		return nil, nil
	}

	deps := make([]model.ComponentDependency, 0, len(spec.Dependencies))
	for _, d := range spec.Dependencies {
		dep := model.ComponentDependency{
			ComponentID:  d.ComponentId,
			ComponentRef: d.ComponentRef,
			IsRequired:   d.IsRequired,
		}
		// If component_id is empty but ref is provided, resolve it
		if dep.ComponentID == "" && dep.ComponentRef != "" && refToID != nil {
			if id, ok := refToID[dep.ComponentRef]; ok {
				dep.ComponentID = id
			}
		}
		deps = append(deps, dep)
	}

	return json.Marshal(deps)
}

// specToInputConfig converts proto input_config to JSON bytes.
func specToInputConfig(spec *pb.CanvasComponentSpec) ([]byte, error) {
	if spec.InputConfig == nil {
		return nil, nil
	}
	return json.Marshal(spec.InputConfig.AsMap())
}

// validateCanvasComponentRefs 校验画布组件的 component_ref 唯一性。
// 时间复杂度 O(n)。
func validateCanvasComponentRefs(specs []*pb.CanvasComponentSpec) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	seenNames := make(map[string]bool)
	seenRefs := make(map[string]bool)
	for _, spec := range specs {
		ref := canvasNamespaceFromSpec(spec)
		if ref == "" {
			continue
		}
		if seenNames[ref] {
			result.AddError(&depgraph.ValidationError{
				Code:    "ENV-CVS-REF-DUP",
				Message: fmt.Sprintf("组件命名重复，组件名唯一: %s", ref),
				NodeID:  ref,
			})
		} else {
			seenNames[ref] = true
		}
		// Also validate componentRef uniqueness
		if compRef := strings.TrimSpace(spec.ComponentRef); compRef != "" {
			if seenRefs[compRef] {
				result.AddError(&depgraph.ValidationError{
					Code:    "ENV-CVS-REF-DUP",
					Message: fmt.Sprintf("组件引用重复，组件引用唯一: %s", compRef),
					NodeID:  compRef,
				})
			} else {
				seenRefs[compRef] = true
			}
		}
	}
	return result
}

// resolveInputSchema 从组件模板解析实例类型的 input JSON Schema（InstanceTypes JSON 为 camelCase 的 inputSchema）。
// committed=false 使用 lifecycle.create，committed=true 使用 lifecycle.update。
func resolveInputSchema(
	template *model.ComponentTemplate,
	instanceType string,
	committed bool,
) (map[string]any, error) {
	return componentconfig.ResolveInputSchema(template, instanceType, committed)
}

// validateCanvasInputConfigs 并发校验画布所有组件的 input_config 是否符合 JSON Schema。
func validateCanvasInputConfigs(
	specs []*pb.CanvasComponentSpec,
	templateCache map[string]*model.ComponentTemplate,
	existingByID map[string]*model.ComponentInstance,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, spec := range specs {
		spec := spec
		wg.Add(1)
		go func() {
			defer wg.Done()

			template, ok := templateCache[spec.TemplateId]
			if !ok {
				return
			}

			// 有 InstanceTypes 的模板：必须按层级校验 provider → instanceType → 字段
			if len(template.InstanceTypes) > 0 {
				// 第一层：provider 必填
				if spec.Provider == "" {
					mu.Lock()
					result.AddError(&depgraph.ValidationError{
						Code:    "ENV-CVS-CFG-INVALID",
						Message: fmt.Sprintf("组件 [%s](%s): provider 为必填项", spec.Name, canvasNamespaceFromSpec(spec)),
						NodeID:  canvasNamespaceFromSpec(spec),
					})
					mu.Unlock()
					return
				}

				// 第二层：instanceType 必填
				if spec.InstanceType == "" {
					mu.Lock()
					result.AddError(&depgraph.ValidationError{
						Code:    "ENV-CVS-CFG-INVALID",
						Message: fmt.Sprintf("组件 [%s](%s): instance_type 为必填项", spec.Name, canvasNamespaceFromSpec(spec)),
						NodeID:  canvasNamespaceFromSpec(spec),
					})
					mu.Unlock()
					return
				}
			}

			// 第三层：input_config 字段校验（通过 resolveInputSchema 解析对应 schema）
			committed := false
			if existing := existingByID[spec.ComponentId]; existing != nil {
				committed = existing.GetCreateCommitted()
			}
			schema, err := resolveInputSchema(template, spec.InstanceType, committed)
			if err != nil {
				mu.Lock()
				result.AddError(&depgraph.ValidationError{
					Code:    "ENV-CVS-SCHEMA-ERR",
					Message: fmt.Sprintf("组件 [%s](%s): input_schema 解析失败: %v", spec.Name, canvasNamespaceFromSpec(spec), err),
					NodeID:  canvasNamespaceFromSpec(spec),
				})
				mu.Unlock()
				return
			}
			if schema == nil {
				return
			}

			var data map[string]any
			if spec.InputConfig != nil {
				data = spec.InputConfig.AsMap()
			} else {
				data = make(map[string]any)
			}
			if committed {
				data = componentconfig.FilterSchemaFields(data, schema)
			}

			data = jsonschema.ApplyDefaults(schema, data)
			validateResult := jsonschema.ValidateData(schema, data)

			if !validateResult.Valid {
				mu.Lock()
				defer mu.Unlock()
				for _, fieldErr := range validateResult.Errors {
					result.AddError(&depgraph.ValidationError{
						Code:    "ENV-CVS-CFG-INVALID",
						Message: fmt.Sprintf("组件 [%s](%s): %s", spec.Name, canvasNamespaceFromSpec(spec), fieldErr.Error()),
						NodeID:  canvasNamespaceFromSpec(spec),
					})
				}
			}
		}()
	}

	wg.Wait()
	return result
}
