package environment

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const teardownEnvironmentVar = "teardown_environment"

// destroyAllowedStatuses is the fixed allow-list for initiating DestroyEnvironment.
var destroyAllowedStatuses = map[string]struct{}{
	model.StatusUndeployed: {},
	model.StatusRunning:    {},
	model.StatusOutOfSync:  {},
	model.StatusStopped:    {},
	model.StatusFailed:     {},
	model.StatusArchived:   {},
}

// DestroyEnvironment fully tears down an environment: dry-run preview, empty-env
// sync delete, or async TaskTypeDelete with teardown_environment=true.
func (s *Service) DestroyEnvironment(
	ctx context.Context,
	req *pb.DestroyEnvironmentRequest,
) (_ *pb.DestroyEnvironmentResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap any
	var afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, afterSnap)
		}
	}()

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is nil")
	}
	if strings.TrimSpace(req.SpaceId) == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if strings.TrimSpace(req.EnvironmentId) == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %s", redact.SafeErrorMessage(err))
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	opts := makeEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionDelete, env)
	opts.Labels = environmentAuditLabels(env.EnvironmentID, "", "")
	auditOpts = &opts
	beforeSnap = environmentAuditMetadataSnapshot(env)

	if len(env.ActiveTasks) > 0 {
		active := env.ActiveTasks[0]
		return nil, status.Errorf(
			codes.FailedPrecondition,
			"environment has active task %s; query the task before retrying destroy",
			active.TaskID,
		)
	}
	if isDeployingStatus(env.Status) || len(env.ActiveTasks) > 0 {
		return nil, status.Errorf(
			codes.FailedPrecondition,
			"environment %s cannot be destroyed in status %s",
			env.EnvironmentID,
			env.Status,
		)
	}
	if _, ok := destroyAllowedStatuses[env.Status]; !ok {
		return nil, status.Errorf(
			codes.FailedPrecondition,
			"environment %s cannot be destroyed in status %s",
			env.EnvironmentID,
			env.Status,
		)
	}

	instances, err := s.listDestroyEnvironmentInstances(ctx, env)
	if err != nil {
		return nil, err
	}
	componentNames := destroyComponentNames(instances)

	preview := &pb.DestroyEnvironmentResponse{
		DryRun:          req.DryRun,
		EnvironmentId:   env.EnvironmentID,
		EnvironmentName: env.Name,
		ComponentNames:  componentNames,
		ComponentCount:  int32(len(componentNames)),
	}

	if req.DryRun {
		afterSnap = map[string]interface{}{
			"dry_run":         true,
			"environment_id":  env.EnvironmentID,
			"component_count": len(componentNames),
		}
		return preview, nil
	}

	if len(instances) == 0 {
		if err := s.deleteEnvironmentWithoutTask(ctx, env); err != nil {
			return nil, err
		}
		s.releaseEnvironmentNumbering(ctx, env.SpaceID, env.EnvironmentID, auth.GetOperator(ctx), "destroy_empty")
		if s.spaceStore != nil {
			if err := s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, req.SpaceId, -1); err != nil {
				applog.FromContext(ctx).Warn("failed to decrement space environment count after destroy",
					zap.String("space_id", req.SpaceId),
					zap.String("environment_id", env.EnvironmentID),
					zap.String("error", redact.SafeErrorMessage(err)))
			}
		}
		preview.Deleted = true
		preview.TaskId = ""
		afterSnap = map[string]interface{}{
			"deleted":        true,
			"environment_id": env.EnvironmentID,
		}
		return preview, nil
	}

	if s.componentInstanceStore == nil {
		return nil, status.Error(codes.Internal, "component instance store is not configured")
	}
	if s.taskClient == nil {
		return nil, status.Error(codes.Internal, "task client is not configured")
	}

	userID := auth.GetOperator(ctx)
	for _, inst := range instances {
		if inst.IsPendingRemove() {
			continue
		}
		if err := s.componentInstanceStore.MarkForRemoval(ctx, inst.ID, userID); err != nil {
			return nil, status.Errorf(
				codes.Internal,
				"failed to mark component %s for removal: %s",
				inst.ComponentID,
				redact.SafeErrorMessage(err),
			)
		}
	}

	// Re-list after MarkForRemoval so prune helpers see pending_remove.
	instances, err = s.listDestroyEnvironmentInstances(ctx, env)
	if err != nil {
		return nil, err
	}

	remaining := make([]*model.ComponentInstance, 0, len(instances))
	for _, inst := range instances {
		if s.shouldPrunePendingRemove(ctx, inst) {
			if err := s.componentInstanceStore.Delete(ctx, inst.ID); err != nil {
				return nil, status.Errorf(
					codes.Internal,
					"failed to prune component %s: %s",
					inst.ComponentID,
					redact.SafeErrorMessage(err),
				)
			}
			if err := s.adjustSpaceComponentCountBySpaceID(ctx, env.SpaceID, -1); err != nil {
				return nil, status.Errorf(
					codes.Internal,
					"failed to update space component count after pruning %s: %s",
					inst.ComponentID,
					redact.SafeErrorMessage(err),
				)
			}
			continue
		}
		remaining = append(remaining, inst)
	}

	if len(remaining) == 0 {
		if err := s.deleteEnvironmentWithoutTask(ctx, env); err != nil {
			return nil, err
		}
		s.releaseEnvironmentNumbering(ctx, env.SpaceID, env.EnvironmentID, userID, "destroy_pruned")
		if s.spaceStore != nil {
			if err := s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, req.SpaceId, -1); err != nil {
				applog.FromContext(ctx).Warn("failed to decrement space environment count after destroy",
					zap.String("space_id", req.SpaceId),
					zap.String("environment_id", env.EnvironmentID),
					zap.String("error", redact.SafeErrorMessage(err)))
			}
		}
		preview.Deleted = true
		preview.ComponentNames = nil
		preview.ComponentCount = 0
		afterSnap = map[string]interface{}{
			"deleted":        true,
			"environment_id": env.EnvironmentID,
			"pruned_only":    true,
		}
		return preview, nil
	}

	deleteSteps := buildDeleteTaskSteps(remaining, remaining)
	taskVars := withEnvironmentTaskMeta(
		s.environmentTaskVars(ctx, env),
		model.TaskTypeDelete,
		model.StatusStopping,
	)
	taskVars[teardownEnvironmentVar] = true

	taskName := fmt.Sprintf("destroy-%s-delete", env.EnvironmentID)
	deleteTaskID, err := createTaskViaClient(
		ctx,
		s.taskClient,
		taskName,
		fmt.Sprintf("Destroy environment %s: delete %d component(s)", env.Name, len(remaining)),
		"component_instance",
		deleteSteps,
		taskVars,
	)
	if err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"failed to create destroy delete task: %s",
			redact.SafeErrorMessage(err),
		)
	}

	previousStatus := env.Status
	if err := s.acquireEnvironmentTask(ctx, env, model.StatusStopping, model.ActiveTask{
		TaskID: deleteTaskID, TaskType: model.TaskTypeDelete,
	}); err != nil {
		return nil, err
	}
	if err := s.startEnvironmentTask(ctx, env, deleteTaskID, previousStatus); err != nil {
		return nil, err
	}

	opts.Labels = environmentAuditLabels(env.EnvironmentID, "", deleteTaskID)
	auditOpts = &opts
	afterSnap = map[string]interface{}{
		"deleted":        false,
		"environment_id": env.EnvironmentID,
		"task_id":        deleteTaskID,
		"status":         env.Status,
	}

	preview.TaskId = deleteTaskID
	preview.Deleted = false
	preview.ComponentNames = destroyComponentNames(remaining)
	preview.ComponentCount = int32(len(preview.ComponentNames))
	return preview, nil
}

func (s *Service) deleteEnvironmentWithoutTask(ctx context.Context, env *model.Environment) error {
	deleted, err := s.envStore.DeleteWithActiveTask(ctx, env.EnvironmentID, env.Status, nil)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to delete environment: %s", redact.SafeErrorMessage(err))
	}
	if !deleted {
		return status.Error(codes.FailedPrecondition, "环境已有进行中的任务或状态已变化")
	}
	return nil
}

func (s *Service) listDestroyEnvironmentInstances(
	ctx context.Context,
	env *model.Environment,
) ([]*model.ComponentInstance, error) {
	if s.componentInstanceStore == nil || env == nil {
		return nil, nil
	}
	instances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"failed to list component instances: %s",
			redact.SafeErrorMessage(err),
		)
	}
	return instances, nil
}

func destroyComponentNames(instances []*model.ComponentInstance) []string {
	names := make([]string, 0, len(instances))
	for _, inst := range instances {
		if inst == nil || inst.IsSpaceScoped() {
			continue
		}
		name := inst.Name
		if name == "" {
			name = inst.ComponentID
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
