package componentinstance

import (
	"context"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/log"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// SpaceComponentCounter adjusts space.stats_component_count after a space-scoped component row is deleted.
type SpaceComponentCounter interface {
	IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error
}

// OptionalSpaceComponentCounter is set by task-server wiring. Nil is safe (count adjustment is skipped).
var OptionalSpaceComponentCounter SpaceComponentCounter

// OnSpaceScopedDestroyEnd 空间级组件销毁任务结束回调：任务成功且组件已回到 undeployed、无待部署变更时，
// 删除组件记录并扣减空间组件计数；任务失败时保留记录（failed + 待删除），由空间管理员再次删除重试。
func OnSpaceScopedDestroyEnd(
	ctx context.Context,
	taskID string,
	status string,
	vars map[string]interface{},
	componentInstanceStore componentstore.ComponentInstanceStore,
) {
	logger := log.FromContext(ctx)
	componentID := stringFromVar(vars, model.TaskVarSpaceScopedComponentID)
	if !isSuccessfulWorkflowStatus(status) || componentID == "" || componentInstanceStore == nil {
		return
	}
	inst, err := componentInstanceStore.GetByComponentID(ctx, componentID)
	if err != nil || inst == nil {
		logger.Info("space-scoped destroy callback: component not found, skip cleanup",
			zap.String("task_id", taskID), zap.String("component_id", componentID), zap.Error(err))
		return
	}
	if !inst.IsSpaceScoped() || inst.Status != model.StatusUndeployed || inst.HasPendingChanges {
		logger.Warn("space-scoped destroy callback: component not in destroyed state, keep record",
			zap.String("task_id", taskID), zap.String("component_id", componentID),
			zap.String("status", inst.Status), zap.Bool("has_pending_changes", inst.HasPendingChanges))
		return
	}
	if err := componentInstanceStore.Delete(ctx, inst.ID); err != nil {
		logger.Error("space-scoped destroy callback: failed to delete component record",
			zap.String("task_id", taskID), zap.String("component_id", componentID), zap.Error(err))
		return
	}
	if OptionalSpaceComponentCounter == nil {
		logger.Warn("space component count not adjusted: OptionalSpaceComponentCounter is nil",
			zap.String("space_id", inst.SpaceID))
		return
	}
	if err := OptionalSpaceComponentCounter.IncrementComponentCountBySpaceID(ctx, inst.SpaceID, -1); err != nil {
		logger.Warn("failed to decrement space component count",
			zap.String("space_id", inst.SpaceID), zap.Error(err))
	}
}
