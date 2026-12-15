// Package componentinstance provides workflow-end callbacks for component_instance type tasks.
package componentinstance

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// TaskStarter is the interface for starting a task instance (e.g. FastFlowManager).
type TaskStarter interface {
	StartTaskInstance(ctx context.Context, dagInsID string) error
}

type taskStartReconciler interface {
	GetTaskStatus(ctx context.Context, taskID string) (string, error)
	CancelInitTask(ctx context.Context, taskID string) error
}

// TestOnEndRecorder is set by tests to record OnWorkflowEnd invocations.
// It must not be set in production.
var TestOnEndRecorder func(taskID string, status string, reason string)

const (
	nextSyncTaskIDVar      = "next_sync_task_id"
	teardownEnvironmentVar = "teardown_environment"
)

func isUnsuccessfulWorkflowStatus(status string) bool {
	terminal, successful := environment.TaskOutcome(status)
	return terminal && !successful
}

func isSuccessfulWorkflowStatus(status string) bool {
	_, successful := environment.TaskOutcome(status)
	return successful
}

// SpaceEnvironmentCounter adjusts space.environment_count after teardown deletes an environment.
type SpaceEnvironmentCounter interface {
	IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error
}

// EnvironmentNumberingReleaser 在环境彻底销毁后释放并归档该环境的活跃编号绑定（进入冷却期）。
type EnvironmentNumberingReleaser interface {
	ReleaseForEnvironment(ctx context.Context, spaceID, envID, operator, reason string) (bool, error)
}

// OptionalSpaceCounter is set by task-server wiring for teardown environment count updates.
// Nil is safe (count adjustment is skipped with a warning).
var OptionalSpaceCounter SpaceEnvironmentCounter

// OptionalNumberingReleaser is set by task-server wiring for teardown environment numbering release.
// Nil is safe (numbering release is skipped).
var OptionalNumberingReleaser EnvironmentNumberingReleaser

// OnWorkflowEnd is called when a component_instance workflow reaches an end state (success, failed, or finished).
// taskID must match ActiveTasks[].TaskID (API task_id). For the develop engine this is the business task id
// stored in task_engine_metadata.task_id, not the engine dag instance id. Callers dedupe via
// task_engine_metadata.callback_notified (CAS) or legacy in-memory dedupe before invoking this function.
// status: "success"|"failed"|"finished"; reason: failure reason when status is "failed".
// vars: workflow instance Vars (e.g. task_type, environment_id). envStore:
// optional; when non-nil and vars contains environment_id, updates the
// environment table status.
// componentInstanceStore: optional; needed for rebuild_delete to reset component instances.
// taskStarter: optional TaskStarter for triggering subsequent tasks.
func OnWorkflowEnd(
	ctx context.Context,
	taskID string,
	status string,
	reason string,
	vars map[string]interface{},
	envStore environment.EnvironmentStore,
	componentInstanceStore componentstore.ComponentInstanceStore,
	taskStarter TaskStarter,
) {
	logger := log.FromContext(ctx)
	logger.Info("component_instance workflow ended",
		zap.String("taskID", taskID),
		zap.String("status", status),
		zap.String("environment_id", stringFromVar(vars, "environment_id")),
		zap.String("sync_task_id", stringFromVar(vars, nextSyncTaskIDVar)))
	if TestOnEndRecorder != nil {
		TestOnEndRecorder(taskID, status, reason)
	}

	terminal, successful := environment.TaskOutcome(status)
	if envStore == nil || vars == nil || !terminal {
		return
	}
	envIDStr := stringFromVar(vars, "environment_id")
	if envIDStr == "" {
		return
	}

	env, err := envStore.GetByEnvironmentID(ctx, envIDStr)
	if err != nil || env == nil {
		logger.Info("component_instance OnWorkflowEnd: environment not found, skip update",
			zap.String("environment_id", envIDStr),
			zap.Error(err))
		return
	}

	// Find current task type from ActiveTasks (do not modify ActiveTasks)
	var owner *model.ActiveTask
	for _, task := range env.ActiveTasks {
		if task.TaskID == taskID {
			owner = &task
			break
		}
	}
	if owner == nil {
		logger.Warn("task not found in ActiveTasks",
			zap.String("task_id", taskID),
			zap.String("environment_id", envIDStr))
		return
	}

	current := *env
	var nextTaskToStart string

	// Update environment status based on task type and status
	switch owner.TaskType {
	case model.TaskTypeDelete:
		nextTaskToStart = handleDeleteTaskComplete(ctx, logger, &current, status, vars, componentInstanceStore)
		if successful && boolFromVar(vars, teardownEnvironmentVar) {
			deleteEnvironmentAfterTeardown(ctx, logger, envStore, env, owner)
			return
		}
	case model.TaskTypeRebuildDelete:
		nextTaskToStart = handleRebuildDeleteTaskComplete(ctx, logger, &current, status, vars, componentInstanceStore)
	case model.TaskTypeSync:
		current.ActiveTasks = nil
	default:
		logger.Warn("unknown task type", zap.String("task_type", owner.TaskType))
		return
	}

	if nextTaskToStart != "" {
		now := time.Now().UTC()
		current.ActiveTasks[0].AcquiredAt = &now
		current.ActiveTasks[0].FallbackStatus = model.StatusFailed
	} else if owner.TaskType != model.TaskTypeRebuildDelete || !successful {
		var countPending func(context.Context, uint64) (int64, error)
		if componentInstanceStore != nil {
			countPending = componentInstanceStore.CountPendingChangesByEnvironment
		}
		nextStatus, err := environment.TerminalStatus(ctx, env, status, countPending)
		if err != nil {
			logger.Warn("failed to count pending changes after environment task",
				zap.String("environment_id", envIDStr), zap.Error(err))
			return
		}
		current.Status, current.ActiveTasks = nextStatus, nil
	} else {
		return
	}

	// Persist environment state before starting follow-up tasks so later callbacks observe
	// the new active task set instead of stale transitional metadata.
	won, err := envStore.TransitionActiveTask(ctx, envIDStr, env.Status, owner, current.Status, current.ActiveTasks)
	if err != nil {
		logger.Error("failed to update environment",
			zap.Error(err),
			zap.String("environment_id", envIDStr))
		return
	}

	if !won || nextTaskToStart == "" || taskStarter == nil {
		return
	}

	if err := taskStarter.StartTaskInstance(ctx, nextTaskToStart); err != nil {
		logger.Error("failed to start follow-up task",
			zap.String("task_id", nextTaskToStart),
			zap.String("environment_id", envIDStr),
			zap.String("error", redact.SafeErrorMessage(err)))
		reconciler, ok := taskStarter.(taskStartReconciler)
		if !ok {
			// 无法查证时保留后续任务锁，由读取对账处理。
			return
		}
		recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if environment.ReconcileTaskStart(recoveryCtx, nextTaskToStart,
			reconciler.GetTaskStatus, reconciler.CancelInitTask) == environment.StartInitCanceled {
			if _, err := envStore.TransitionActiveTask(recoveryCtx, envIDStr, current.Status,
				&current.ActiveTasks[0], model.StatusFailed, nil); err != nil {
				logger.Error("failed to release canceled follow-up task",
					zap.String("task_id", nextTaskToStart), zap.Error(err))
			}
		}
	}
}

// handleDeleteTaskComplete handles the completion of a delete task.
// If delete failed: always mark environment as failed regardless of sync task existence.
// If delete succeeded and there's a sync task in ActiveTasks: triggers the sync task.
// If delete succeeded with teardown_environment: cleanup all env component rows (caller deletes env).
// If delete succeeded, environment status is stopping and no sync task exists: updates status to undeployed.
func handleDeleteTaskComplete(
	ctx context.Context,
	logger log.Logger,
	env *model.Environment,
	status string,
	vars map[string]interface{},
	componentInstanceStore componentstore.ComponentInstanceStore,
) string {
	// If delete task failed or was canceled, mark environment as failed regardless of sync task existence.
	// Do not trigger sync task or teardown when delete did not succeed.
	if isUnsuccessfulWorkflowStatus(status) {
		// Deploy flow may partially succeed before one delete step fails.
		// Clean up instances already transitioned to undeployed so they do not linger forever.
		cleanupRemovedComponentsAfterDelete(ctx, logger, env, componentInstanceStore)
		logger.Info("delete task failed or canceled, updating environment status to failed",
			zap.String("task_status", status),
			zap.String("old_status", env.Status))
		env.Status = model.StatusFailed
		env.ActiveTasks = nil
		return ""
	}

	// DestroyEnvironment teardown: cleanup residual component rows; caller deletes the environment.
	if boolFromVar(vars, teardownEnvironmentVar) {
		cleanupAllEnvironmentComponentRows(ctx, logger, env, componentInstanceStore)
		env.ActiveTasks = nil
		logger.Info("delete task completed with teardown_environment, environment will be deleted",
			zap.String("environment_id", env.EnvironmentID))
		return ""
	}

	// 删除任务已完成，后续是否存在 sync 由任务变量决定；
	// 旧数据则回退到 ActiveTasks 中的 sync。
	nextSyncTaskID := stringFromVar(vars, nextSyncTaskIDVar)
	if nextSyncTaskID == "" {
		if syncTask := hasTaskType(env.ActiveTasks, model.TaskTypeSync); syncTask != nil {
			nextSyncTaskID = syncTask.TaskID
		}
	}

	// Deploy 场景下（running/out_of_sync -> deploying）删除成功后，
	// 将已彻底下线且无待部署变更的组件实例记录从 DB 清理掉，
	// 避免后续部署再次进入占位 DAG。
	cleanupRemovedComponentsAfterDelete(ctx, logger, env, componentInstanceStore)

	if nextSyncTaskID != "" {
		logger.Info("delete task completed, switching environment active task to sync",
			zap.String("sync_task_id", nextSyncTaskID))
		env.ActiveTasks = model.ActiveTaskSlice{
			{TaskID: nextSyncTaskID, TaskType: model.TaskTypeSync},
		}
		return nextSyncTaskID
	} else if env.Status == model.StatusStopping {
		// No sync task and environment is stopping, update to undeployed
		logger.Info("delete task completed, updating environment status to undeployed",
			zap.String("old_status", env.Status))
		env.Status = model.StatusUndeployed
		env.ActiveTasks = nil
	} else if env.Status == model.StatusDeploying {
		// Delete-only deployment (e.g. user removed component(s), no DAG to deploy). Treat as done.
		logger.Info("delete task completed with no sync task (delete-only deploy), updating environment status to running",
			zap.String("old_status", env.Status))
		env.Status = model.StatusRunning
		env.ActiveTasks = nil
	}
	return ""
}

func deleteEnvironmentAfterTeardown(
	ctx context.Context,
	logger log.Logger,
	envStore environment.EnvironmentStore,
	env *model.Environment,
	owner *model.ActiveTask,
) {
	if envStore == nil || env == nil {
		return
	}
	spaceID := env.SpaceID
	envID := env.EnvironmentID
	deleted, err := envStore.DeleteWithActiveTask(ctx, envID, env.Status, owner)
	if err != nil {
		logger.Error("failed to delete environment after teardown",
			zap.Error(err),
			zap.String("environment_id", envID))
		// Component rows may already be cleaned; clear ActiveTasks so Destroy can be retried.
		_, updateErr := envStore.TransitionActiveTask(ctx, envID, env.Status, owner, model.StatusFailed, nil)
		if updateErr != nil {
			logger.Error("failed to clear active tasks after teardown env delete failure",
				zap.Error(updateErr),
				zap.String("environment_id", envID))
		}
		return
	}
	if !deleted {
		return
	}
	logger.Info("environment deleted after teardown",
		zap.String("environment_id", envID),
		zap.String("space_id", spaceID))
	if OptionalNumberingReleaser != nil {
		if _, err := OptionalNumberingReleaser.ReleaseForEnvironment(
			ctx, spaceID, envID, "system", "destroy_teardown",
		); err != nil {
			logger.Warn("failed to release environment numbering after teardown",
				zap.String("space_id", spaceID),
				zap.String("environment_id", envID),
				zap.String("error", redact.SafeErrorMessage(err)))
		}
	}
	if OptionalSpaceCounter == nil {
		logger.Warn("space environment count not adjusted: OptionalSpaceCounter is nil",
			zap.String("space_id", spaceID),
			zap.String("environment_id", envID))
		return
	}
	if err := OptionalSpaceCounter.IncrementEnvironmentCountBySpaceID(ctx, spaceID, -1); err != nil {
		logger.Warn("failed to decrement space environment count after teardown",
			zap.String("space_id", spaceID),
			zap.String("environment_id", envID),
			zap.String("error", redact.SafeErrorMessage(err)))
	}
}

// cleanupAllEnvironmentComponentRows deletes all remaining environment-scoped component rows.
func cleanupAllEnvironmentComponentRows(
	ctx context.Context,
	logger log.Logger,
	env *model.Environment,
	componentInstanceStore componentstore.ComponentInstanceStore,
) {
	if componentInstanceStore == nil || env == nil {
		return
	}
	instances, _, err := componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentstore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		logger.Warn("failed to list component instances for teardown cleanup",
			zap.String("environment_id", env.EnvironmentID),
			zap.Error(err))
		return
	}
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		if err := componentInstanceStore.Delete(ctx, inst.ID); err != nil {
			logger.Warn("failed to cleanup component instance during teardown",
				zap.String("environment_id", env.EnvironmentID),
				zap.String("component_id", inst.ComponentID),
				zap.Error(err))
			continue
		}
		logger.Info("cleaned up component instance during teardown",
			zap.String("environment_id", env.EnvironmentID),
			zap.String("component_id", inst.ComponentID))
	}
}

// cleanupRemovedComponentsAfterDelete physically deletes component instance rows that are
// already undeployed and no longer have pending changes, but only in deploy flow.
// This avoids "removed component appears as undeployed forever" after delete succeeds.
func cleanupRemovedComponentsAfterDelete(
	ctx context.Context,
	logger log.Logger,
	env *model.Environment,
	componentInstanceStore componentstore.ComponentInstanceStore,
) {
	if componentInstanceStore == nil || env == nil {
		return
	}
	// Only cleanup in deploy flow; stop flow should keep component data for future start/rebuild.
	if env.Status != model.StatusDeploying {
		return
	}

	instances, _, err := componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentstore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		logger.Warn("failed to list component instances for delete cleanup",
			zap.String("environment_id", env.EnvironmentID),
			zap.Error(err))
		return
	}

	for _, inst := range instances {
		shouldDelete := inst.Status == model.StatusUndeployed &&
			!inst.HasPendingChanges &&
			len(inst.DesiredConfig) == 0
		if !shouldDelete {
			continue
		}
		if err := componentInstanceStore.Delete(ctx, inst.ID); err != nil {
			logger.Warn("failed to cleanup removed component instance",
				zap.String("environment_id", env.EnvironmentID),
				zap.String("component_id", inst.ComponentID),
				zap.Error(err))
			continue
		}
		logger.Info("cleaned up removed component instance",
			zap.String("environment_id", env.EnvironmentID),
			zap.String("component_id", inst.ComponentID),
			zap.String("component_ref", inst.Name))
	}
}

// handleRebuildDeleteTaskComplete handles the completion of a rebuild_delete task.
// On success: resets all component instances to HasPendingChanges=true,
// PendingChangeType="add", then triggers the sync task.
// On failure or cancellation: marks the environment as failed.
func handleRebuildDeleteTaskComplete(
	ctx context.Context,
	logger log.Logger,
	env *model.Environment,
	status string,
	vars map[string]interface{},
	componentInstanceStore componentstore.ComponentInstanceStore,
) string {
	if isUnsuccessfulWorkflowStatus(status) {
		logger.Info("rebuild_delete task failed or canceled, updating environment status to failed",
			zap.String("task_status", status),
			zap.String("environment_id", env.EnvironmentID))
		env.Status = model.StatusFailed
		env.ActiveTasks = nil
		return ""
	}

	nextSyncTaskID := stringFromVar(vars, nextSyncTaskIDVar)
	if nextSyncTaskID == "" {
		if syncTask := hasTaskType(env.ActiveTasks, model.TaskTypeSync); syncTask != nil {
			nextSyncTaskID = syncTask.TaskID
		}
	}
	if nextSyncTaskID == "" {
		logger.Warn("rebuild_delete completed but no sync task found in ActiveTasks",
			zap.String("environment_id", env.EnvironmentID))
		return ""
	}

	// Reset all component instances so sync task will re-deploy them
	if componentInstanceStore != nil {
		allInstances, _, err := componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentstore.ListOptions{
			Page:     1,
			PageSize: 10000,
		})
		if err != nil {
			logger.Error("failed to list component instances for rebuild reset",
				zap.Error(err),
				zap.String("environment_id", env.EnvironmentID))
		} else {
			for _, inst := range allInstances {
				inst.HasPendingChanges = true
				inst.PendingChangeType = model.PendingChangeTypeAdd
				if err := componentInstanceStore.Update(ctx, inst); err != nil {
					logger.Error("failed to reset component instance for rebuild",
						zap.Error(err),
						zap.String("component_id", inst.ComponentID))
				}
			}
		}
	}

	env.ActiveTasks = model.ActiveTaskSlice{
		{TaskID: nextSyncTaskID, TaskType: model.TaskTypeSync},
	}
	logger.Info("rebuild_delete task completed, switching environment active task to sync",
		zap.String("sync_task_id", nextSyncTaskID))
	return nextSyncTaskID
}

// findTaskType searches ActiveTasks for the specified taskID and returns its task type.
// Returns empty string if not found.
func findTaskType(tasks model.ActiveTaskSlice, taskID string) string {
	for _, task := range tasks {
		if task.TaskID == taskID {
			return task.TaskType
		}
	}
	return ""
}

// hasTaskType checks if ActiveTasks contains a task with the specified task type.
// Returns the task if found, nil otherwise.
func hasTaskType(tasks model.ActiveTaskSlice, taskType string) *model.ActiveTask {
	for _, task := range tasks {
		if task.TaskType == taskType {
			return &task
		}
	}
	return nil
}

func removeTaskType(tasks model.ActiveTaskSlice, taskType string) model.ActiveTaskSlice {
	if len(tasks) == 0 {
		return nil
	}
	filtered := make(model.ActiveTaskSlice, 0, len(tasks))
	for _, task := range tasks {
		if task.TaskType == taskType {
			continue
		}
		filtered = append(filtered, task)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

// stringFromVar extracts a string from vars[key]. Handles string and JSON-unmarshalled float64.
func stringFromVar(vars map[string]interface{}, key string) string {
	v, ok := vars[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return strconv.FormatFloat(s, 'f', 0, 64)
	case int:
		return strconv.Itoa(s)
	case int64:
		return strconv.FormatInt(s, 10)
	default:
		return fmt.Sprint(v)
	}
}

func boolFromVar(vars map[string]interface{}, key string) bool {
	if vars == nil {
		return false
	}
	v, ok := vars[key]
	if !ok || v == nil {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		parsed, err := strconv.ParseBool(b)
		return err == nil && parsed
	default:
		return false
	}
}
