package component

import (
	"context"
	"encoding/json"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// WithEnvironmentNumberingStore 注入环境编号绑定存储，用于拦截未完成首次发布绑定前的单组件运维操作。
func WithEnvironmentNumberingStore(store envStore.EnvironmentNumberingStore) ServiceOption {
	return func(s *Service) {
		s.numberingStore = store
	}
}

// validateComponentEnvNumbering 校验展开 ConfigSet 后的组件配置与 Hook 中的 .__env 引用。
func (s *Service) validateComponentEnvNumbering(
	ctx context.Context,
	env *model.Environment,
	envDBID *uint64,
	name string,
	effectiveConfig model.JSON,
) error {
	if err := depgraph.RejectReservedEnvKey(name); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if len(effectiveConfig) == 0 {
		return nil
	}
	var cfg map[string]any
	if err := json.Unmarshal(effectiveConfig, &cfg); err != nil {
		return nil
	}
	// 快速路径：配置与 Hook 均未引用 .__env 时跳过数据库查询，减少常规更新开销。
	if !depgraph.HasEnvBuiltinRef(cfg) {
		return nil
	}
	isSpaceScoped := env == nil && envDBID == nil
	envHasNumbering := false
	if !isSpaceScoped {
		resolvedEnv := env
		if resolvedEnv == nil && envDBID != nil && s.envStore != nil {
			var err error
			resolvedEnv, err = s.envStore.Get(ctx, *envDBID)
			if err != nil {
				return status.Errorf(codes.Internal, "failed to load environment for numbering validation: %v", err)
			}
		}
		if resolvedEnv != nil && resolvedEnv.RequestedNumberCount != nil && *resolvedEnv.RequestedNumberCount > 0 {
			envHasNumbering = true
		}
	}
	if err := depgraph.ValidateEnvBuiltinRefs(cfg, envHasNumbering, isSpaceScoped); err != nil {
		return status.Errorf(codes.InvalidArgument, "组件 [%s] %v", name, err)
	}
	return nil
}

// ensureEnvironmentReadyForOperation 拦截有活跃任务或尚未完成编号绑定的环境中的独立动作。
func (s *Service) ensureEnvironmentReadyForOperation(
	ctx context.Context,
	inst *model.ComponentInstance,
) error {
	if inst == nil || inst.EnvironmentID == nil || s.envStore == nil {
		return nil
	}
	env, err := s.envStore.Get(ctx, *inst.EnvironmentID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to load environment: %v", err)
	}
	if env == nil {
		return nil
	}
	if len(env.ActiveTasks) > 0 {
		return status.Errorf(codes.FailedPrecondition, "环境 [%s] 已有进行中的任务 %s，不能单独执行组件动作",
			env.EnvironmentID, env.ActiveTasks[0].TaskID)
	}
	if env.RequestedNumberCount == nil || *env.RequestedNumberCount <= 0 {
		return nil
	}
	if s.numberingStore == nil {
		return status.Error(codes.FailedPrecondition, "请先执行环境发布以完成编号分配")
	}
	binding, err := s.numberingStore.GetBindingByEnvironmentID(ctx, env.EnvironmentID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to query environment numbering binding: %v", err)
	}
	if binding == nil {
		return status.Errorf(
			codes.FailedPrecondition,
			"环境 [%s] 声明了环境编号但尚未完成首次发布绑定，请先执行环境发布以完成编号分配",
			env.Name,
		)
	}
	return nil
}
