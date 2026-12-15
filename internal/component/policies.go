package component

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/envdag"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// policiesHiddenKeys 对外返回 inputConfig / desiredConfig 时隐藏的保留字段：策略以顶层 policies 返回。
var policiesHiddenKeys = map[string]struct{}{subresource.ConfigKeyPolicies: {}}

// policiesToProto 从有效配置中取出策略；未配置策略时返回 nil。
func policiesToProto(config model.JSON) *structpb.Struct {
	if len(config) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(config, &m); err != nil {
		return nil
	}
	policies, ok := m[subresource.ConfigKeyPolicies].(map[string]any)
	if !ok {
		return nil
	}
	return mapToStruct(policies)
}

// rejectReservedInputConfigKeys 拒绝把策略或平台执行上下文写在 inputConfig 内。
func rejectReservedInputConfigKeys(inputConfig *structpb.Struct) error {
	if err := subresource.RejectReservedKeys(inputConfig.AsMap()); err != nil {
		return fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
	}
	return nil
}

// mergePoliciesIntoConfig 将策略写入配置的保留字段；policies 为 nil 时保留 fallback 中已有的策略，
// 空对象表示清空全部策略。
func mergePoliciesIntoConfig(config, fallback model.JSON, policies *structpb.Struct) (model.JSON, error) {
	data := map[string]any{}
	if len(config) > 0 {
		if err := json.Unmarshal(config, &data); err != nil {
			return nil, fmt.Errorf("failed to parse desired_config: %w", err)
		}
	}
	var value any
	if policies != nil {
		if len(policies.GetFields()) > 0 {
			value = policies.AsMap()
		}
	} else if len(fallback) > 0 {
		var prev map[string]any
		if err := json.Unmarshal(fallback, &prev); err == nil {
			value = prev[subresource.ConfigKeyPolicies]
		}
	}
	_, had := data[subresource.ConfigKeyPolicies]
	if value == nil {
		if !had {
			return config, nil
		}
		delete(data, subresource.ConfigKeyPolicies)
	} else {
		data[subresource.ConfigKeyPolicies] = value
	}
	result, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal desired_config policies: %w", err)
	}
	return result, nil
}

// setConfigDraft 写入草稿配置并标记待部署；已有待部署类型（如新增）时保持不变。
func setConfigDraft(instance *model.ComponentInstance, desired model.JSON, userID string) {
	now := time.Now()
	instance.DesiredConfig = desired
	instance.HasPendingChanges = true
	if instance.PendingChangeType == "" {
		instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
	}
	instance.LastEditedAt = &now
	instance.LastEditedBy = userID
}

// validateDraftConfig 对草稿执行保存时的静态校验（策略唯一键、immutable、x-ref: forbid）。
func validateDraftConfig(tpl *model.ComponentTemplate, instanceType string, applied, desired model.JSON) error {
	err := subresource.ValidateDraftConfig(tpl, instanceType, desired, applied)
	if err == nil {
		return nil
	}
	var verr *subresource.ValidationError
	if errors.As(err, &verr) {
		return status.Errorf(codes.InvalidArgument, "草稿校验失败: %s", verr.Error())
	}
	return status.Errorf(codes.Internal, "草稿校验失败: %v", err)
}

// sealPolicySecrets 加密草稿策略条目中的 x-secret 字段；明文未变时沿用 previous 中的旧密文。
func (s *Service) sealPolicySecrets(
	tpl *model.ComponentTemplate,
	instanceType string,
	config, previous model.JSON,
) (model.JSON, error) {
	d, err := subresource.FromTemplate(tpl, instanceType)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "解析模板声明失败: %v", err)
	}
	configMap, err := subresource.DecodeConfig(config)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
	}
	previousMap, err := subresource.DecodeConfig(previous)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "解析已有配置失败: %v", err)
	}
	changed, err := subresource.SealPolicySecrets(d, configMap, previousMap, s.secretCipher)
	var verr *subresource.ValidationError
	switch {
	case errors.As(err, &verr):
		return nil, status.Errorf(codes.InvalidArgument, "草稿校验失败: %s", verr.Error())
	case err != nil:
		return nil, status.Errorf(codes.Internal, "加密策略敏感字段失败: %v", err)
	case !changed:
		return config, nil
	}
	sealed, err := json.Marshal(configMap)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal desired_config: %w", err)
	}
	return sealed, nil
}

// validateApplicationConfig 校验应用层组件：部署载体 carrier.type / carrier.name 必填、不可写引用、创建后不可修改，
// 且须指向同一环境内类型匹配的组件；动态应用再经插件保留动作 _validate_config 校验流程语义。非应用模板直接通过。
func (s *Service) validateApplicationConfig(
	ctx context.Context,
	tpl *model.ComponentTemplate,
	componentID, instanceType string,
	envID *uint64,
	applied, desired model.JSON,
) error {
	def, err := application.Definition(tpl)
	if err != nil {
		return status.Errorf(codes.Internal, "解析应用定义失败: %v", err)
	}
	if def == nil {
		return nil
	}
	if envID == nil {
		return status.Error(codes.InvalidArgument, "应用层组件必须属于环境")
	}
	desiredMap, err := subresource.DecodeConfig(desired)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
	}
	appliedMap, err := subresource.DecodeConfig(applied)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
	}
	instances, _, err := s.instanceStore.ListByEnvironment(
		ctx, *envID, &componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return fmt.Errorf("failed to list environment components: %w", err)
	}
	carriers := make(map[string]*model.ComponentInstance, len(instances))
	for _, inst := range instances {
		if inst != nil && !inst.IsPendingRemove() {
			carriers[inst.Name] = inst
		}
	}
	lookup := func(name string) (application.CarrierInfo, bool) {
		inst, ok := carriers[name]
		if !ok {
			return application.CarrierInfo{}, false
		}
		config, _ := subresource.DecodeConfig(inst.DesiredConfig)
		return application.CarrierInfo{ComponentType: inst.ComponentType, Config: config}, true
	}
	target := application.TargetFor(tpl, componentID, instanceType)
	err = application.ValidateConfig(ctx, s.appValidator, target, def, desiredMap, appliedMap, lookup)
	switch {
	case err == nil:
		return nil
	case plugin.IsConfigInvalid(err):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Errorf(codes.Unavailable, "应用配置校验暂不可用，请稍后重试: %v", err)
	}
}

// checkSpecVersion 校验乐观锁版本；expected 为 0 时跳过。
func checkSpecVersion(inst *model.ComponentInstance, expected int64) error {
	if expected != 0 && expected != inst.SpecVersion {
		return status.Errorf(codes.Aborted,
			"组件 [%s] 草稿已被修改（当前版本 %d，提交版本 %d），请刷新后重试",
			inst.Name, inst.SpecVersion, expected)
	}
	return nil
}

// DiscardDraft 放弃组件草稿：草稿配置恢复为当前生效配置并清除待部署标记，SpecVersion 加一。
// 从未部署过的组件没有生效配置可恢复，需改为删除组件。
func (s *Service) DiscardDraft(ctx context.Context, req *pb.DiscardDraftRequest) (*pb.DiscardDraftResponse, error) {
	if req.GetComponentId() == "" {
		return nil, ErrInvalidID
	}
	instance, err := s.resolveInstance(ctx, req.GetComponentId())
	if err != nil {
		return nil, err
	}
	if err := s.authorizeResource(ctx, instance.SpaceID, auth.PermComponentUpdate); err != nil {
		return nil, err
	}
	if err := checkSpecVersion(instance, req.GetSpecVersion()); err != nil {
		return nil, err
	}
	if !instance.HasPendingChanges {
		return &pb.DiscardDraftResponse{Instance: InstanceToProto(instance)}, nil
	}
	if instance.PendingChangeType == model.PendingChangeTypeAdd || len(instance.InputConfig) == 0 {
		return nil, status.Errorf(codes.FailedPrecondition,
			"组件 [%s] 尚未成功部署，没有可恢复的生效配置，请直接删除组件", instance.Name)
	}
	instance.ClearPendingChanges()
	instance.SpecVersion++
	instance.UpdatedBy = auth.GetOperator(ctx)
	if err := s.instanceStore.Update(ctx, instance); err != nil {
		return nil, fmt.Errorf("failed to discard draft: %w", err)
	}
	return &pb.DiscardDraftResponse{Instance: InstanceToProto(instance)}, nil
}

func (s *Service) templateForInstance(ctx context.Context, inst *model.ComponentInstance) *model.ComponentTemplate {
	if s.templateStore == nil || inst.TemplateID == "" {
		return nil
	}
	tpl, err := s.templateStore.GetByTemplateID(ctx, inst.TemplateID)
	if err != nil {
		return nil
	}
	return tpl
}

// validateSpaceScopedConfig 空间级组件没有环境上下文，inputConfig 与 policies 中只能使用
// env / space 内置变量，不能引用其他组件；hooks 由 Hook 链自行校验，不在此检查。
func validateSpaceScopedConfig(instance *model.ComponentInstance) error {
	if !instance.IsSpaceScoped() {
		return nil
	}
	config, err := subresource.DecodeConfig(instance.GetEffectiveConfig())
	if err != nil || len(config) == 0 {
		return nil
	}
	delete(config, "hooks")
	refs := slices.DeleteFunc(subresource.ReferencedComponents(config), func(name string) bool {
		return name == "env" || name == "space"
	})
	if len(refs) > 0 {
		return fmt.Errorf("%w: %v", ErrSpaceScopedConfigReference, refs)
	}
	return nil
}

// validateEnvironmentDAG 以待保存的实例（草稿配置与显式依赖）替换环境内的同一实例后构建组件级依赖图，
// 成环时拒绝保存并指出环上的组件。
// 配置集引用在构建依赖图前展开：文件正文中的 {{ .<组件名>.<字段> }} 与直接书写的引用同样产生依赖边。
func (s *Service) validateEnvironmentDAG(ctx context.Context, instance *model.ComponentInstance) error {
	if instance.EnvironmentID == nil {
		return nil
	}
	expanded, err := s.expandConfigSetRefs(ctx, instance)
	if err != nil {
		return err
	}
	if !envdag.HasUpstreams(expanded) {
		return nil
	}
	instances, _, err := s.instanceStore.ListByEnvironment(
		ctx, *instance.EnvironmentID, &componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return fmt.Errorf("failed to list environment components: %w", err)
	}
	instances = slices.DeleteFunc(slices.Clone(instances), func(inst *model.ComponentInstance) bool {
		return inst != nil && inst.ComponentID == instance.ComponentID
	})
	if instances, err = s.expandEnvironmentInstances(ctx, instances); err != nil {
		return err
	}
	if err := envdag.FromInstances(append(instances, expanded)).Validate(); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return nil
}
