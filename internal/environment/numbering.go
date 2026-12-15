package environment

import (
	"context"
	"encoding/json"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// WithNumberingStore 设置环境编号存储。
func WithNumberingStore(store envStore.EnvironmentNumberingStore) ServiceOption {
	return func(s *Service) {
		s.numberingStore = store
	}
}

func mapEnvNumberingStoreError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, envStore.ErrNumberingResourceExhausted):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, envStore.ErrNumberingInvalidArgument),
		errors.Is(err, envStore.ErrNumberingCountExceedsLimit):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, envStore.ErrNumberingSpaceDisabled):
		return status.Error(codes.FailedPrecondition, "当前空间未开启环境编号分配开关，请联系平台管理员开通并登记号段")
	case errors.Is(err, envStore.ErrNumberingEnvironmentNotFound):
		return toGRPCError(ErrEnvironmentNotFound)
	case errors.Is(err, envStore.ErrNumberingSpaceMismatch):
		return toGRPCError(ErrSpaceMismatch)
	default:
		return status.Errorf(codes.Internal, "环境编号处理失败: %v", err)
	}
}

// resolveRequestedNumberCount 校验创建环境时声明的编号数量：
//   - spec == nil 表示普通环境，返回 nil, nil；
//   - count <= 0 或超过平台硬上限 32 返回 INVALID_ARGUMENT；
//   - 空间未开启编号开关返回 FAILED_PRECONDITION；
//   - count 超过空间 max_count 返回 INVALID_ARGUMENT。
func (s *Service) resolveRequestedNumberCount(
	ctx context.Context,
	spaceID string,
	spec *pb.EnvironmentNumberingSpec,
) (*int, error) {
	if spec == nil {
		return nil, nil
	}
	count := int(spec.GetCount())
	if count <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "metadata.numbering.count 必须为正整数（当前值：%d）", count)
	}
	if count > model.PlatformMaxNumberCount {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"metadata.numbering.count=%d 超过平台允许上限 %d",
			count,
			model.PlatformMaxNumberCount,
		)
	}
	if s.numberingStore == nil {
		return nil, status.Error(codes.FailedPrecondition, "当前环境服务未启用编号分配存储")
	}
	cfg, err := s.numberingStore.GetSpaceConfig(ctx, spaceID)
	if err != nil {
		return nil, mapEnvNumberingStoreError(err)
	}
	if cfg == nil || !cfg.Enabled {
		return nil, status.Error(codes.FailedPrecondition, "当前空间未开启环境编号分配开关，无法创建带编号声明的环境")
	}
	if count > cfg.MaxCount {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"metadata.numbering.count=%d 超过当前空间单环境最大可申请数量 %d",
			count,
			cfg.MaxCount,
		)
	}
	return &count, nil
}

// buildEnvironmentNumberingProto 将环境记录与活跃绑定组装为环境详情中的 numbering 结构。
// 普通环境（未声明申请数量且无活跃绑定）返回 nil。
func buildEnvironmentNumberingProto(
	env *model.Environment,
	binding *model.EnvironmentNumberBinding,
) *pb.EnvironmentNumbering {
	if binding != nil {
		primary := int32(binding.FirstNumber)
		return &pb.EnvironmentNumbering{
			Status:         model.NumberingStatusBound,
			RequestedCount: int32(binding.Count),
			Number:         &primary,
			Numbers:        binding.Numbers(),
		}
	}
	if env == nil || env.RequestedNumberCount == nil || *env.RequestedNumberCount <= 0 {
		return nil
	}
	return &pb.EnvironmentNumbering{
		Status:         model.NumberingStatusPending,
		RequestedCount: int32(*env.RequestedNumberCount),
		Numbers:        []int32{},
	}
}

func (s *Service) attachEnvironmentNumbering(
	ctx context.Context,
	env *model.Environment,
	pbEnv *pb.Environment,
) error {
	if env == nil || pbEnv == nil {
		return nil
	}
	if env.RequestedNumberCount == nil && s.numberingStore == nil {
		return nil
	}
	var binding *model.EnvironmentNumberBinding
	if s.numberingStore != nil && env.RequestedNumberCount != nil {
		var err error
		binding, err = s.numberingStore.GetBindingByEnvironmentID(ctx, env.EnvironmentID)
		if err != nil {
			return mapEnvNumberingStoreError(err)
		}
	}
	pbEnv.Numbering = buildEnvironmentNumberingProto(env, binding)
	return nil
}

func (s *Service) attachEnvironmentNumberingBatch(
	ctx context.Context,
	envs []*model.Environment,
	pbEnvs []*pb.Environment,
) error {
	if len(envs) == 0 || len(pbEnvs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(envs))
	for _, env := range envs {
		if env != nil && env.RequestedNumberCount != nil {
			ids = append(ids, env.EnvironmentID)
		}
	}
	var bindings map[string]*model.EnvironmentNumberBinding
	if len(ids) > 0 && s.numberingStore != nil {
		var err error
		bindings, err = s.numberingStore.BatchGetBindingsByEnvironmentIDs(ctx, ids)
		if err != nil {
			return mapEnvNumberingStoreError(err)
		}
	}
	for i, env := range envs {
		if i >= len(pbEnvs) || env == nil || pbEnvs[i] == nil {
			continue
		}
		var b *model.EnvironmentNumberBinding
		if bindings != nil {
			b = bindings[env.EnvironmentID]
		}
		pbEnvs[i].Numbering = buildEnvironmentNumberingProto(env, b)
	}
	return nil
}

// shouldAllocateNumberingForDeploy 判断本次环境发布是否触发首次编号分配。
// 仅当本次发布包含新增（add）或配置更新（config_update）组件时触发分配；
// 空画布或仅移除（pending_remove）组件时不触发。
func shouldAllocateNumberingForDeploy(groups *deployInstanceGroups) bool {
	if groups == nil || len(groups.dagInstances) == 0 {
		return false
	}
	for _, inst := range groups.dagInstances {
		if inst == nil {
			continue
		}
		if inst.HasPendingChanges &&
			(inst.PendingChangeType == model.PendingChangeTypeAdd ||
				inst.PendingChangeType == model.PendingChangeTypeConfigUpdate) {
			return true
		}
	}
	return false
}

// ensureEnvironmentNumberingAllocated 在环境首次有效发布创建任务前完成编号分配或复用。
func (s *Service) ensureEnvironmentNumberingAllocated(
	ctx context.Context,
	env *model.Environment,
	groups *deployInstanceGroups,
	operator string,
) (*model.EnvironmentNumberBinding, error) {
	if env == nil || env.RequestedNumberCount == nil || *env.RequestedNumberCount <= 0 {
		return nil, nil
	}
	if s.numberingStore == nil {
		return nil, status.Error(codes.FailedPrecondition, "当前环境服务未启用编号分配存储")
	}

	// 若已存在绑定（如更新、重试、或含 unchanged/delete 组件的后续发布），直接读取复用。
	existing, err := s.numberingStore.GetBindingByEnvironmentID(ctx, env.EnvironmentID)
	if err != nil {
		return nil, mapEnvNumberingStoreError(err)
	}
	if existing != nil {
		return existing, nil
	}

	// 尚未绑定且本次不包含 add / config_update 实际发布动作（例如仅清理草稿），保持 PENDING 不占号。
	if !shouldAllocateNumberingForDeploy(groups) {
		return nil, nil
	}

	res, err := s.numberingStore.AllocateForEnvironment(ctx, env.SpaceID, env.EnvironmentID, operator)
	if err != nil {
		return nil, mapEnvNumberingStoreError(err)
	}
	return res.Binding, nil
}

// releaseEnvironmentNumbering 在环境删除后幂等释放该环境的活跃编号绑定，并归档进入冷却期。
// 释放失败仅记告警日志，不阻塞删除收尾；必须在删除环境记录之后调用，防止活跃环境发生重号。
func (s *Service) releaseEnvironmentNumbering(
	ctx context.Context,
	spaceID, envID, operator, reason string,
) {
	if s.numberingStore == nil || spaceID == "" || envID == "" {
		return
	}
	if _, err := s.numberingStore.ReleaseForEnvironment(ctx, spaceID, envID, operator, reason); err != nil {
		applog.FromContext(ctx).Warn("failed to release environment numbering after delete",
			zap.String("space_id", spaceID),
			zap.String("environment_id", envID),
			zap.String("reason", reason),
			zap.String("error", redact.SafeErrorMessage(err)))
	}
}

// previewEnvironmentNumbering 为 PreviewDeploy / dry-run 执行只读容量预检并返回编号预览信息。
func (s *Service) previewEnvironmentNumbering(
	ctx context.Context,
	env *model.Environment,
	hasEffectiveDeployChanges bool,
) (*pb.EnvironmentNumbering, error) {
	if env == nil || env.RequestedNumberCount == nil || *env.RequestedNumberCount <= 0 {
		return nil, nil
	}
	if s.numberingStore == nil {
		return buildEnvironmentNumberingProto(env, nil), nil
	}
	binding, err := s.numberingStore.GetBindingByEnvironmentID(ctx, env.EnvironmentID)
	if err != nil {
		return nil, mapEnvNumberingStoreError(err)
	}
	if binding != nil {
		return buildEnvironmentNumberingProto(env, binding), nil
	}
	if hasEffectiveDeployChanges {
		if _, err := s.numberingStore.CheckCapacity(ctx, env.SpaceID, *env.RequestedNumberCount); err != nil {
			return nil, mapEnvNumberingStoreError(err)
		}
	}
	return buildEnvironmentNumberingProto(env, nil), nil
}

// validateCanvasEnvNumbering 校验画布组件（已展开 ConfigSet）与 Hook 中的 .__env 引用。
func validateCanvasEnvNumbering(
	specs []*pb.CanvasComponentSpec,
	envHasNumbering bool,
) error {
	for _, spec := range specs {
		if spec == nil {
			continue
		}
		if err := depgraph.RejectReservedEnvKey(spec.GetName()); err != nil {
			return status.Error(codes.InvalidArgument, err.Error())
		}
		if spec.InputConfig != nil {
			if err := depgraph.ValidateEnvBuiltinRefs(spec.InputConfig.AsMap(), envHasNumbering, false); err != nil {
				return status.Errorf(codes.InvalidArgument, "组件 [%s] %v", spec.GetName(), err)
			}
		}
		for _, h := range spec.Hooks {
			if h != nil && h.InputConfig != nil {
				if err := depgraph.ValidateEnvBuiltinRefs(h.InputConfig.AsMap(), envHasNumbering, false); err != nil {
					return status.Errorf(codes.InvalidArgument, "组件 [%s] Hook [%s] %v", spec.GetName(), h.GetName(), err)
				}
			}
		}
	}
	return nil
}

// validateInstancesEnvNumbering 校验已展开 ConfigSet 的组件实例列表中的 .__env 引用。
func validateInstancesEnvNumbering(
	instances []*model.ComponentInstance,
	envHasNumbering bool,
) error {
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		raw := inst.GetEffectiveConfig()
		if len(raw) == 0 {
			continue
		}
		var cfg map[string]any
		if err := json.Unmarshal(raw, &cfg); err != nil {
			continue
		}
		if err := depgraph.ValidateEnvBuiltinRefs(cfg, envHasNumbering, inst.IsSpaceScoped()); err != nil {
			return status.Errorf(codes.InvalidArgument, "组件 [%s] %v", inst.Name, err)
		}
	}
	return nil
}
