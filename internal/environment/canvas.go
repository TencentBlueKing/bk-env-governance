// Package environment provides environment management service.
package environment

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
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
	refToID := buildCanvasAliasToIDMap(specs)

	// Track which IDs were submitted
	submittedIDs := make(map[string]bool)

	for _, spec := range specs {
		if spec.ComponentId == "" {
			// No ID means new component
			diff.Creates = append(diff.Creates, spec)
		} else if inst, ok := existingMap[spec.ComponentId]; ok {
			// ID exists in database
			submittedIDs[spec.ComponentId] = true
			if hasChangesWithRefMap(inst, spec, refToID) {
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
	return hasChangesWithRefMap(inst, spec, nil)
}

func hasChangesWithRefMap(
	inst *model.ComponentInstance,
	spec *pb.CanvasComponentSpec,
	refToID map[string]string,
) bool {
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

	// Compare input_config and lifecycle hooks.
	if spec.InputConfig != nil || len(spec.Hooks) > 0 {
		specConfigBytes, err := specToInputConfig(spec)
		if err == nil {
			specConfigBytes, err = carryOverPolicies(specConfigBytes, inst.InputConfig)
		}
		if err == nil && !jsonutil.SemanticEqual(inst.InputConfig, specConfigBytes) {
			return true
		}
	}

	// Compare dependencies（按外部依赖保真合并后再比对，与 carryOverPolicies 口径一致）
	if !dependenciesEqualWithCarryOver(inst, spec, refToID) {
		return true
	}

	if customAttributesChanged(inst.CustomAttributes, spec) {
		return true
	}

	return false
}

// customAttributesChanged 按 spec 字段三态判断自定义属性是否变更：
//
//	nil（字段缺失）→ 不参与比较，视为无变化（前端未编辑时省略该字段，避免把已有备注当变更丢掉）
//	空对象         → 与实例已有非空属性不等则有变化；实例本就 0 条（NULL / {}）则无变化
//	非空对象       → 与实例已有属性做语义比较（jsonutil.SemanticEqual），忽略键顺序
func customAttributesChanged(instAttrs model.JSON, spec *pb.CanvasComponentSpec) bool {
	if spec.CustomAttributes == nil {
		return false
	}
	if len(spec.CustomAttributes.Fields) == 0 {
		// 空对象：实例仍有属性则判为变更
		return !isEmptyCustomAttributes(instAttrs)
	}
	// 非空：使用语义比较（json.Marshal of AsMap 保留字段语义，不依赖字节顺序）
	specAttrsBytes, err := json.Marshal(spec.CustomAttributes.AsMap())
	if err != nil {
		return true
	}
	return !jsonutil.SemanticEqual(instAttrs, specAttrsBytes)
}

// isEmptyCustomAttributes 判断自定义属性是否为 0 条（nil、空字节、空 JSON 对象均视为 0 条）。
func isEmptyCustomAttributes(attrs model.JSON) bool {
	if len(attrs) == 0 {
		return true
	}
	var m map[string]interface{}
	if err := json.Unmarshal(attrs, &m); err != nil {
		return false
	}
	return len(m) == 0
}

func canvasNameFromSpec(spec *pb.CanvasComponentSpec) string {
	if spec == nil {
		return ""
	}
	if name := strings.TrimSpace(spec.Name); name != "" {
		return name
	}
	return strings.TrimSpace(spec.ComponentRef)
}

// backfillCanvasSpecComponentIDs 把未携带 component_id 的画布节点按组件名匹配到环境内的既有实例，
// 就地回填 spec.ComponentId。组件名在环境内唯一，是组件的稳定标识；客户端若未回填上一次保存分配的
// component_id（例如连续两次保存），缺了这一步就会把同一个组件当成新建，并把先前创建出来的实例
// 判定为「画布中已删除」，凭空多出一条待删除记录。CLI 声明式 apply 走的也是同一套按名匹配语义。
//
// claimedIDs 必须在扫描 existing 之前收集完整：若某个 spec 已显式带上 component_id（例如重命名场景，
// 旧实例被改名并显式提交了 ID），就不能让另一个恰好撞上旧名字、且未带 ID 的 spec 把这个已被认领的
// 实例错配过去，否则会把一次「重命名 + 新建同名组件」误判为「更新旧实例」。
func backfillCanvasSpecComponentIDs(existing []*model.ComponentInstance, specs []*pb.CanvasComponentSpec) {
	claimedIDs := make(map[string]bool, len(specs))
	for _, spec := range specs {
		if spec.ComponentId != "" {
			claimedIDs[spec.ComponentId] = true
		}
	}

	byName := make(map[string]*model.ComponentInstance, len(existing))
	for _, inst := range existing {
		name := canvasNameFromInstance(inst)
		if name == "" || claimedIDs[inst.ComponentID] {
			continue
		}
		byName[name] = inst
	}

	for _, spec := range specs {
		if spec.ComponentId != "" {
			continue
		}
		name := canvasNameFromSpec(spec)
		inst := byName[name]
		if inst == nil {
			continue
		}
		spec.ComponentId = inst.ComponentID
		// 同名实例只能被一个节点认领，重名节点留给 validateCanvasComponentRefs 报错。
		delete(byName, name)
	}
}

func canvasNameFromInstance(inst *model.ComponentInstance) string {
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
	return "temp:" + canvasNameFromSpec(spec)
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
	return dependenciesEqualWithCarryOver(inst, spec, nil)
}

func dependenciesEqualWithCarryOver(
	inst *model.ComponentInstance,
	spec *pb.CanvasComponentSpec,
	refToID map[string]string,
) bool {
	var instDeps []model.ComponentDependency
	if inst.Dependencies != nil {
		if err := json.Unmarshal(inst.Dependencies, &instDeps); err != nil {
			return false
		}
	}

	specDeps := resolveCanvasDependencies(spec.Dependencies, refToID)
	if refToID != nil {
		specDeps = carryOverExternalDeps(specDeps, instDeps, refToID)
	}

	if len(instDeps) != len(specDeps) {
		return false
	}

	instDepMap := make(map[string]model.ComponentDependency, len(instDeps))
	for _, dep := range instDeps {
		key := dep.ComponentID
		if key == "" {
			key = dep.ComponentRef
		}
		instDepMap[key] = dep
	}

	for _, specDep := range specDeps {
		key := specDep.ComponentID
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
			Ref:           canvasNameFromSpec(spec),
			ComponentDeps: deps,
		}
		graph.AddNode(node)
	}

	return graph
}

// validateCanvasReferences validates variable references in desired_config for all canvas components.
// It ensures that template variable references (e.g. {{ .mysql.host }}) in input_config
// are declared in the component's dependencies list.
// Note: the "hooks" key is excluded from reference scanning because hook inputConfig values
// are validated separately by validateCanvasHooks and may contain self-references to the
// host component (e.g. {{ .cluster.cluster_id }} inside a cluster component's own hook).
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
		config := inputConfigWithoutHooks(spec.InputConfig.AsMap())
		deps := buildReferenceValidationDeps(spec, graph, refToID)
		refResult := validator.ValidateReferences(config, deps, canvasNameFromSpec(spec))
		result.Merge(refResult)
	}
	return result
}

// validateManifestReferences 校验声明式导入中 inputConfig 的变量引用：被引用组件须在本次导入中存在，
// 不要求在 dependencies 中声明；执行顺序由 envdag 按引用推导。Hook 中的引用仍按 validateCanvasHookReferences 校验。
func validateManifestReferences(
	specs []*pb.CanvasComponentSpec,
	validator *depgraph.Validator,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	existing := make([]depgraph.Dependency, 0, len(specs))
	for _, spec := range specs {
		existing = append(existing, &CanvasDep{Ref: canvasNameFromSpec(spec)})
	}
	for _, spec := range specs {
		if spec.InputConfig == nil {
			continue
		}
		config := inputConfigWithoutHooks(spec.InputConfig.AsMap())
		result.Merge(validator.ValidateReferences(config, existing, canvasNameFromSpec(spec)))
	}
	return result
}

// inputConfigWithoutHooks returns a shallow copy of config with the "hooks" key removed.
// This prevents hook inputConfig template values from being scanned during cross-component
// reference validation, since hooks are validated separately and may self-reference the
// host component by its own ref name.
func inputConfigWithoutHooks(config map[string]any) map[string]any {
	if _, ok := config["hooks"]; !ok {
		return config
	}
	filtered := make(map[string]any, len(config)-1)
	for k, v := range config {
		if k != "hooks" {
			filtered[k] = v
		}
	}
	return filtered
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

func resolveCanvasDependencies(input []*pb.CanvasDependency, refToID map[string]string) []model.ComponentDependency {
	deps := make([]model.ComponentDependency, 0, len(input))
	for _, d := range input {
		id := d.ComponentId
		if id == "" && d.ComponentRef != "" {
			id = refToID[d.ComponentRef]
		}
		deps = append(deps, model.ComponentDependency{
			ComponentID:  id,
			ComponentRef: d.ComponentRef,
			IsRequired:   d.IsRequired,
		})
	}
	return deps
}

// carryOverExternalDeps 只补回画布外依赖；用户删掉的画布内连线不得恢复。
func carryOverExternalDeps(
	deps, existing []model.ComponentDependency,
	refToID map[string]string,
) []model.ComponentDependency {
	if len(existing) == 0 {
		return deps
	}
	seen := make(map[string]bool, len(deps))
	for _, dep := range deps {
		seen[dep.ComponentID+"|"+dep.ComponentRef] = true
	}
existingDeps:
	for _, dep := range existing {
		if dep.ComponentID != "" {
			for _, id := range refToID {
				if id == dep.ComponentID {
					continue existingDeps
				}
			}
		} else if dep.ComponentRef != "" {
			if _, ok := refToID[dep.ComponentRef]; ok {
				continue
			}
		}
		key := dep.ComponentID + "|" + dep.ComponentRef
		if seen[key] {
			continue
		}
		seen[key] = true
		deps = append(deps, dep)
	}
	return deps
}

func marshalCanvasDependencies(
	spec *pb.CanvasComponentSpec, stored model.JSON, refToID map[string]string,
) ([]byte, error) {
	deps := resolveCanvasDependencies(spec.Dependencies, refToID)
	if len(stored) > 0 {
		var existing []model.ComponentDependency
		if err := json.Unmarshal(stored, &existing); err != nil {
			return nil, err
		}
		deps = carryOverExternalDeps(deps, existing, refToID)
	}
	if len(deps) == 0 {
		return nil, nil
	}
	return json.Marshal(deps)
}

// specToInputConfig converts proto input_config to JSON bytes.
func specToInputConfig(spec *pb.CanvasComponentSpec) ([]byte, error) {
	if spec.InputConfig == nil && len(spec.Hooks) == 0 {
		return nil, nil
	}

	config := make(map[string]any)
	if spec.InputConfig != nil {
		for key, value := range spec.InputConfig.AsMap() {
			config[key] = value
		}
	}
	if len(spec.Hooks) > 0 {
		config["hooks"] = componentHooksFromSpec(spec.Hooks)
	}
	return json.Marshal(config)
}

func normalizeCanvasHooks(specs []*pb.CanvasComponentSpec) {
	// name 不得由后端自动生成；默认值与 Schema 规范化在 validateCanvasHooks 中经公共入口完成。
	_ = len(specs)
}

func validateCanvasHooks(
	specs []*pb.CanvasComponentSpec,
	templateTypes map[string]string,
	registry *hooktemplate.Registry,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	if registry == nil {
		registry = hooktemplate.DefaultRegistry()
	}

	for _, spec := range specs {
		if len(spec.GetHooks()) == 0 {
			continue
		}
		componentName := canvasNameFromSpec(spec)
		componentType := templateTypes[spec.GetTemplateId()]
		normalized, err := hooktemplate.Normalize(hooktemplate.ConfigInput{
			Hooks:         componentHooksFromSpec(spec.GetHooks()),
			ComponentType: componentType,
			Registry:      registry,
		})
		if err != nil {
			addHookValidationError(result, componentName, err.Error())
			continue
		}
		spec.Hooks = componentHooksToSpec(normalized.Hooks)
	}
	return result
}

func componentHooksToSpec(hooks []model.ComponentHook) []*pb.ComponentHookSpec {
	result := make([]*pb.ComponentHookSpec, 0, len(hooks))
	for _, hook := range hooks {
		spec := &pb.ComponentHookSpec{
			Name:            hook.Name,
			HookEvent:       hook.HookEvent,
			OrderIndex:      int32(hook.OrderIndex),
			TemplateRef:     hook.TemplateRef,
			TemplateVersion: hook.TemplateVersion,
			DisplayName:     hook.DisplayName,
			Required:        hook.Required,
			TimeoutSeconds:  int32(hook.TimeoutSeconds),
			RetryCount:      int32(hook.RetryCount),
		}
		if len(hook.InputConfig) > 0 {
			if input, err := structpb.NewStruct(hook.InputConfig); err == nil {
				spec.InputConfig = input
			}
		}
		result = append(result, spec)
	}
	return result
}

// validateCanvasHookReferences 校验画布中每个 Hook 的 inputConfig 里的模板变量引用。
//
// 设计文档（§3.2.2）规定：
//   - Hook inputConfig 与组件配置使用同一套 {{ .组件名.变量名 }} 语法，不引入 .self.* 语法。
//   - 非 beforeCreate 事件：可以引用宿主组件自身输出 {{ .宿主组件名.字段 }}，
//     也可以引用宿主组件已声明的上游依赖。
//   - beforeCreate 事件：宿主组件尚未创建，不允许引用宿主自身输出，只允许引用上游依赖。
//
// 该函数须在 validateCanvasHooks（结构校验）之后执行。
func validateCanvasHookReferences(
	specs []*pb.CanvasComponentSpec,
	validator *depgraph.Validator,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	graph := buildCanvasGraph(specs, nil)
	refToID := buildCanvasAliasToIDMap(specs)

	for _, spec := range specs {
		if len(spec.GetHooks()) == 0 {
			continue
		}
		componentRef := canvasNameFromSpec(spec)

		// 上游依赖允许的引用集（所有 hook 事件均可用）
		upstreamDeps := buildReferenceValidationDeps(spec, graph, refToID)

		// 非 beforeCreate 事件额外允许引用宿主自身
		depsWithSelf := make([]depgraph.Dependency, 0, len(upstreamDeps)+1)
		depsWithSelf = append(depsWithSelf, upstreamDeps...)
		depsWithSelf = append(depsWithSelf, &CanvasDep{Ref: componentRef, Required: false})

		for _, hook := range spec.GetHooks() {
			if hook == nil || hook.GetInputConfig() == nil {
				continue
			}
			hookInput := hook.GetInputConfig().AsMap()

			var deps []depgraph.Dependency
			if hook.GetHookEvent() == model.HookEventBeforeCreate {
				// beforeCreate：宿主尚未创建，禁止引用宿主自身输出
				deps = upstreamDeps
			} else {
				deps = depsWithSelf
			}

			refResult := validator.ValidateReferences(hookInput, deps, componentRef)
			result.Merge(refResult)
		}
	}
	return result
}

func addHookValidationError(result *depgraph.ValidationResult, nodeID, message string) {
	result.AddError(&depgraph.ValidationError{
		Code:    "HOOK-VAL-001",
		Message: message,
		NodeID:  nodeID,
	})
}

func componentHooksFromSpec(specs []*pb.ComponentHookSpec) []model.ComponentHook {
	hooks := make([]model.ComponentHook, 0, len(specs))
	for _, spec := range specs {
		if spec == nil {
			continue
		}
		hook := model.ComponentHook{
			Name:            spec.GetName(),
			HookEvent:       spec.GetHookEvent(),
			OrderIndex:      int(spec.GetOrderIndex()),
			TemplateRef:     spec.GetTemplateRef(),
			TemplateVersion: spec.GetTemplateVersion(),
			DisplayName:     spec.GetDisplayName(),
			Required:        spec.GetRequired(),
			TimeoutSeconds:  int(spec.GetTimeoutSeconds()),
			RetryCount:      int(spec.GetRetryCount()),
		}
		if spec.GetInputConfig() != nil {
			hook.InputConfig = spec.GetInputConfig().AsMap()
		}
		hooks = append(hooks, hook)
	}
	return hooks
}

// validateCanvasComponentRefs 校验画布组件的 component_ref 唯一性。
// 时间复杂度 O(n)。
func validateCanvasComponentRefs(specs []*pb.CanvasComponentSpec) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	seenNames := make(map[string]bool)
	seenRefs := make(map[string]bool)
	for _, spec := range specs {
		ref := canvasNameFromSpec(spec)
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
						Message: fmt.Sprintf("组件 [%s](%s): provider 为必填项", spec.Name, canvasNameFromSpec(spec)),
						NodeID:  canvasNameFromSpec(spec),
					})
					mu.Unlock()
					return
				}

				// 第二层：instanceType 必填
				if spec.InstanceType == "" {
					mu.Lock()
					result.AddError(&depgraph.ValidationError{
						Code:    "ENV-CVS-CFG-INVALID",
						Message: fmt.Sprintf("组件 [%s](%s): instance_type 为必填项", spec.Name, canvasNameFromSpec(spec)),
						NodeID:  canvasNameFromSpec(spec),
					})
					mu.Unlock()
					return
				}
			}

			// 第三层：input_config 字段校验（通过 resolveInputSchema 解析对应 schema）
			committed := false
			if existing := existingByID[spec.ComponentId]; existing != nil {
				committed = len(existing.InputConfig) > 0
			}
			schema, err := resolveInputSchema(template, spec.InstanceType, committed)
			if err != nil {
				mu.Lock()
				result.AddError(&depgraph.ValidationError{
					Code:    "ENV-CVS-SCHEMA-ERR",
					Message: fmt.Sprintf("组件 [%s](%s): input_schema 解析失败: %v", spec.Name, canvasNameFromSpec(spec), err),
					NodeID:  canvasNameFromSpec(spec),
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
				// 仅保留 update schema 声明字段；readOnly 提交值保留供 required 校验。
				// 若前端未回传锁定字段，从已有 InputConfig 回填，避免误报「缺少必填字段」。
				data = componentconfig.FilterSchemaFields(data, schema)
				if existing := existingByID[spec.ComponentId]; existing != nil {
					data = componentconfig.BackfillReadOnlyFields(data, existing.InputConfig, schema)
				}
			}

			data = jsonschema.ApplyDefaults(schema, data)
			validateResult := jsonschema.ValidateData(schema, data)

			if !validateResult.Valid {
				mu.Lock()
				defer mu.Unlock()
				for _, fieldErr := range validateResult.Errors {
					result.AddError(&depgraph.ValidationError{
						Code:    "ENV-CVS-CFG-INVALID",
						Message: fmt.Sprintf("组件 [%s](%s): %s", spec.Name, canvasNameFromSpec(spec), fieldErr.Error()),
						NodeID:  canvasNameFromSpec(spec),
					})
				}
			}
		}()
	}

	wg.Wait()
	return result
}
