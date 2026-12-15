package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/envdag"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/templateengine"
)

// WithSubResourcePlanner 注入子资源规划器，用于发布预览展示本体操作与子资源计划。
func WithSubResourcePlanner(planner *subresource.Planner) ServiceOption {
	return func(s *Service) {
		s.subResourcePlanner = planner
	}
}

// WithApplicationValidator 注入动态应用配置的插件校验方（plugin.ClientApplication）。
func WithApplicationValidator(validator application.ConfigValidator) ServiceOption {
	return func(s *Service) {
		s.appValidator = validator
	}
}

// WithSecretCipher 注入策略 x-secret 字段加密服务。
func WithSecretCipher(cipher subresource.SecretCipher) ServiceOption {
	return func(s *Service) {
		s.secretCipher = cipher
	}
}

// carryOverPolicies 画布当前不编辑策略：保存时沿用实例有效配置中的 policies，避免被画布提交覆盖清空。
func carryOverPolicies(desired, effective model.JSON) (model.JSON, error) {
	if len(desired) == 0 || len(effective) == 0 {
		return desired, nil
	}
	var prev map[string]any
	if err := json.Unmarshal(effective, &prev); err != nil {
		return desired, nil
	}
	policies, ok := prev[subresource.ConfigKeyPolicies]
	if !ok {
		return desired, nil
	}
	var next map[string]any
	if err := json.Unmarshal(desired, &next); err != nil {
		return nil, fmt.Errorf("invalid input_config: %w", err)
	}
	if next == nil {
		next = map[string]any{}
	}
	if _, exists := next[subresource.ConfigKeyPolicies]; exists {
		return desired, nil
	}
	next[subresource.ConfigKeyPolicies] = policies
	return json.Marshal(next)
}

// validateApplyDraft 对声明式导入的组件执行与保存草稿相同的静态校验（策略唯一键、immutable、x-ref: forbid）。
func validateApplyDraft(
	component *ApplyManifestComponent,
	template *model.ComponentTemplate,
	instance *model.ComponentInstance,
) error {
	desired, err := buildApplyDesiredConfig(*component)
	if err != nil {
		return err
	}
	var applied model.JSON
	if instance != nil {
		applied = instance.InputConfig
	}
	if err := subresource.ValidateDraftConfig(template, component.InstanceType, desired, applied); err != nil {
		return fmt.Errorf("component %q: %w", component.Name, err)
	}
	return nil
}

// sealApplyPolicySecrets 加密导入组件策略中的 x-secret 字段；明文未变时沿用旧密文。
func (s *Service) sealApplyPolicySecrets(
	component *ApplyManifestComponent,
	template *model.ComponentTemplate,
	instance *model.ComponentInstance,
) error {
	decls, err := subresource.FromTemplate(template, component.InstanceType)
	if err != nil {
		return fmt.Errorf("component %q template declarations: %w", component.Name, err)
	}
	var previous map[string]any
	if instance != nil {
		if previous, err = subresource.DecodeConfig(instance.GetEffectiveConfig()); err != nil {
			return fmt.Errorf("component %q input config: %w", component.Name, err)
		}
	}
	component.Policies = normalizeYAMLMap(component.Policies)
	config := map[string]any{subresource.ConfigKeyPolicies: component.Policies}
	if _, err := subresource.SealPolicySecrets(decls, config, previous, s.secretCipher); err != nil {
		return fmt.Errorf("component %q: %w", component.Name, err)
	}
	return nil
}

// persistedRenderData 以环境内各组件已持久化的生效配置与输出构造引用上下文（预览用）。
func persistedRenderData(instances []*model.ComponentInstance) map[string]any {
	data := make(map[string]any, len(instances))
	for _, inst := range instances {
		entry := map[string]any{}
		if cfg, err := subresource.DecodeConfig(inst.InputConfig); err == nil {
			base, _ := subresource.SplitConfig(cfg)
			for k, v := range base {
				entry[k] = v
			}
		}
		if out, err := subresource.DecodeConfig(inst.OutputValues); err == nil {
			for k, v := range out {
				entry[k] = v
			}
			subresource.InjectPolicyOutputsForRender(entry)
		}
		data[inst.Name] = entry
	}
	return data
}

// previewSubResourcePlan 为声明了策略契约的待部署组件生成本体操作与子资源计划。
// 引用的上游输出尚未产生时无法确定计划，记录为运行时待定，不按空后端计算删除。
func (s *Service) previewSubResourcePlan(
	ctx context.Context,
	inst *model.ComponentInstance,
	renderData map[string]any,
	change *pb.ComponentChangePreview,
) {
	if s.subResourcePlanner == nil || s.componentTemplateStore == nil || inst.TemplateID == "" {
		return
	}
	tpl, err := s.componentTemplateStore.GetByTemplateID(ctx, inst.TemplateID)
	if err != nil || !subresource.Applicable(tpl) {
		return
	}
	action := plugin.BaseOpUpdate
	switch {
	case inst.IsPendingRemove():
		action = plugin.BaseOpDelete
	case len(inst.InputConfig) == 0:
		action = plugin.BaseOpCreate
	}

	var resolved map[string]any
	if action != plugin.BaseOpDelete {
		desired, decodeErr := subresource.DecodeConfig(inst.DesiredConfig)
		if decodeErr != nil {
			change.PlanError = decodeErr.Error()
			return
		}
		delete(desired, "hooks")
		var renderErr error
		if resolved, renderErr = templateengine.New().RenderMapWithMissingKeyError(desired, renderData); renderErr != nil {
			change.PlanError = "运行时待定（以本次上游部署结果为准）：" + renderErr.Error()
			return
		}
	}

	input := subresource.Input{
		Instance: inst, Template: tpl, Action: action, Resolved: resolved,
		PluginService: inst.PluginService(),
	}
	if inst.IsReference() {
		input.HostComponentID = inst.SourceComponentID
		if resolved != nil {
			for k, v := range referenceSourceValues(ctx, s.componentInstanceStore, inst) {
				resolved[k] = v
			}
		}
	}
	result, err := s.subResourcePlanner.Plan(ctx, input)
	if err != nil {
		change.PlanError = err.Error()
		return
	}
	if result == nil {
		return
	}
	change.BaseOp = result.BaseOp
	for _, op := range result.SubPlan {
		change.SubPlan = append(change.SubPlan, &pb.SubResourceOperation{
			Op: op.Op, SubType: op.SubType, SlotKey: op.SlotKey,
			ParentType: op.ParentType, ParentKey: op.ParentKey, PolicyKey: op.PolicyKey,
		})
	}
}

// validateCanvasApplications 校验画布（或声明式导入）中应用层组件：部署载体须是本次提交中存在且类型匹配的组件，
// 已部署应用的 carrier 不可修改；动态应用再经插件保留动作 _validate_config 校验流程语义（平台不解析应用流程配置）。
// 画布为全量提交，按提交中的组件名解析载体。插件不可用时同样阻断保存，避免未经校验的配置落库。
func (s *Service) validateCanvasApplications(
	ctx context.Context,
	specs []*pb.CanvasComponentSpec,
	templateCache map[string]*model.ComponentTemplate,
	existingByID map[string]*model.ComponentInstance,
) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	carriers := make(map[string]application.CarrierInfo, len(specs))
	for _, spec := range specs {
		if tpl := templateCache[spec.GetTemplateId()]; tpl != nil {
			carriers[spec.GetName()] = application.CarrierInfo{
				ComponentType: tpl.ComponentType, Config: spec.GetInputConfig().AsMap(),
			}
		}
	}
	lookup := func(name string) (application.CarrierInfo, bool) {
		info, ok := carriers[name]
		return info, ok
	}
	for _, spec := range specs {
		tpl := templateCache[spec.GetTemplateId()]
		def, err := application.Definition(tpl)
		if err != nil || def == nil {
			continue
		}
		var applied map[string]any
		if inst := existingByID[spec.GetComponentId()]; inst != nil {
			applied, _ = subresource.DecodeConfig(inst.InputConfig)
		}
		desired := spec.GetInputConfig().AsMap()
		target := application.TargetFor(tpl, spec.GetComponentId(), spec.GetInstanceType())
		err = application.ValidateConfig(ctx, s.appValidator, target, def, desired, applied, lookup)
		switch {
		case err == nil:
		case plugin.IsConfigInvalid(err):
			result.AddError(&depgraph.ValidationError{
				Code:    "ENV-CVS-CFG-INVALID",
				Message: fmt.Sprintf("组件 [%s] %v", spec.GetName(), err),
				NodeID:  spec.GetName(),
			})
		default:
			result.AddError(&depgraph.ValidationError{
				Code:    "ENV-CVS-APP-CHECK-UNAVAILABLE",
				Message: fmt.Sprintf("组件 [%s] 应用配置校验暂不可用，请稍后重试: %v", spec.GetName(), err),
				NodeID:  spec.GetName(),
			})
		}
	}
	return result
}

// canvasPoliciesFunc 返回组件计入依赖图的策略，仅在提交的 inputConfig 未携带 policies 时调用。
type canvasPoliciesFunc func(spec *pb.CanvasComponentSpec) map[string]any

// existingPolicies 取实例当前生效配置中的策略：画布不编辑策略，保存时沿用已有策略。
func existingPolicies(existingByID map[string]*model.ComponentInstance) canvasPoliciesFunc {
	return func(spec *pb.CanvasComponentSpec) map[string]any {
		inst := existingByID[spec.GetComponentId()]
		if inst == nil {
			return nil
		}
		effective, err := subresource.DecodeConfig(inst.GetEffectiveConfig())
		if err != nil {
			return nil
		}
		_, policies := subresource.SplitConfig(effective)
		return policies
	}
}

// validateCanvasDAG 按提交的显式依赖与配置构建组件级依赖图，成环时拒绝保存；policiesOf 为 nil 时不计入策略。
func validateCanvasDAG(specs []*pb.CanvasComponentSpec, policiesOf canvasPoliciesFunc) *depgraph.ValidationResult {
	result := depgraph.NewValidationResult()
	nameByAlias := make(map[string]string, len(specs)*2)
	for _, spec := range specs {
		name := canvasNameFromSpec(spec)
		for _, alias := range []string{spec.GetComponentId(), spec.GetComponentRef(), name} {
			if alias != "" {
				nameByAlias[alias] = name
			}
		}
	}
	nodes := make([]envdag.Node, 0, len(specs))
	for _, spec := range specs {
		var deps []string
		for _, dep := range spec.GetDependencies() {
			name := nameByAlias[dep.GetComponentId()]
			if name == "" {
				name = nameByAlias[dep.GetComponentRef()]
			}
			if name != "" {
				deps = append(deps, name)
			}
		}
		config := spec.GetInputConfig().AsMap()
		if _, set := config[subresource.ConfigKeyPolicies]; !set && policiesOf != nil {
			if policies := policiesOf(spec); len(policies) > 0 {
				config[subresource.ConfigKeyPolicies] = policies
			}
		}
		nodes = append(nodes, envdag.Node{Name: canvasNameFromSpec(spec), Dependencies: deps, Config: config})
	}
	var cycle *envdag.CycleError
	if err := envdag.Build(nodes).Validate(); errors.As(err, &cycle) {
		result.AddError(&depgraph.ValidationError{
			Code:      depgraph.ErrCodeCyclicDependency,
			Message:   err.Error(),
			CyclePath: cycle.Path,
		})
	}
	return result
}

// previewDeployOrder 按组件级依赖图给出发布顺序（同层可并行）；成环时拒绝预览。
func (s *Service) previewDeployOrder(ctx context.Context, envID uint64) ([]*pb.DeployLevel, error) {
	instances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, envID, &componentStore.ListOptions{
		Page: 1, PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", err)
	}
	if instances, _, err = s.expandInstances(ctx, instances); err != nil {
		return nil, err
	}
	levels, err := envdag.FromInstances(instances).Levels()
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	idByName := make(map[string]string, len(instances))
	for _, inst := range instances {
		idByName[inst.Name] = inst.ComponentID
	}
	order := make([]*pb.DeployLevel, 0, len(levels))
	for i, names := range levels {
		level := &pb.DeployLevel{Level: int32(i + 1)}
		for _, name := range names {
			level.ComponentIds = append(level.ComponentIds, idByName[name])
		}
		order = append(order, level)
	}
	return order, nil
}
