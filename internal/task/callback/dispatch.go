// Package callback provides workflow-end callback dispatch by task type.
//
// Triggering model (component_instance):
//   - FastFlow develop engine: primary path is DagInstance lifecycle hooks in the adapter, all sharing
//     task_engine_metadata.callback_notified CAS with the GetTask polling fallback below.
//   - Legacy FastFlow v2: WorkflowEndCallback invokes this dispatcher; tasks without metadata rows rely on
//     in-process dedupe in the task Service.
package callback

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/task/callback/componentinstance"
	"github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// TaskTypeComponentInstance is the task_type value for component_instance workflows.
const TaskTypeComponentInstance = "component_instance"

// TaskWorkflowStarter matches componentinstance.TaskStarter for wiring without an import cycle.
type TaskWorkflowStarter interface {
	StartTaskInstance(ctx context.Context, taskID string) error
}

// FuncTaskStarter adapts a function to TaskWorkflowStarter.
// In the develop engine path it can delegate Start to TaskService.StartTask.
type FuncTaskStarter func(ctx context.Context, taskID string) error

// StartTaskInstance implements TaskWorkflowStarter.
func (f FuncTaskStarter) StartTaskInstance(ctx context.Context, taskID string) error {
	if f == nil {
		return nil
	}
	return f(ctx, taskID)
}

// NewWorkflowEndDispatcher returns a function suitable for FastFlowConfig.OnWorkflowEnd.
// It dispatches by taskType (extracted from DagInstance.Vars by the caller) and calls the corresponding callback.
// envStore may be nil; when nil, component_instance callback will not update the environment table.
// componentInstanceStore may be nil; when nil, rebuild_delete callback will not reset component instances.
// getFastflowMgr may be nil; when nil or returns nil, component_instance callback will not trigger subsequent tasks.
// resolvePreferStarter when non-nil and returns non-nil is used instead of
// getFastflowMgr, for example TaskService.StartTask in the develop engine.
// Logger may be nil; heavy work should be done asynchronously inside each callback.
func NewWorkflowEndDispatcher(
	logger *zap.Logger,
	envStore environment.EnvironmentStore,
	componentInstanceStore componentstore.ComponentInstanceStore,
	getFastflowMgr func() *service.FastFlowManager,
	resolvePreferStarter func() TaskWorkflowStarter,
) func(dagInsID, taskType, status, reason string, vars map[string]interface{}) {
	return func(taskID, taskType, status, reason string, vars map[string]interface{}) {
		if logger != nil {
			logger.Info("workflow end: dispatching callback",
				zap.String("task_id", taskID),
				zap.String("task_type", taskType),
				zap.String("status", status),
				zap.String("reason", redact.SafeErrorMessage(errors.New(reason))),
			)
		}

		var taskStarter componentinstance.TaskStarter
		if resolvePreferStarter != nil {
			if s := resolvePreferStarter(); s != nil {
				taskStarter = s
			}
		}
		if taskStarter == nil && getFastflowMgr != nil {
			if mgr := getFastflowMgr(); mgr != nil {
				taskStarter = mgr
			}
		}

		switch taskType {
		case TaskTypeComponentInstance:
			componentinstance.OnWorkflowEnd(
				context.Background(),
				taskID,
				status,
				reason,
				vars,
				envStore,
				componentInstanceStore,
				taskStarter,
			)
		case model.TaskTypeSpaceScopedDestroy:
			componentinstance.OnSpaceScopedDestroyEnd(context.Background(), taskID, status, vars, componentInstanceStore)
		default:
			if logger != nil && taskType != "" {
				logger.Debug("workflow end: no callback registered for task_type",
					zap.String("task_id", taskID),
					zap.String("task_type", taskType),
					zap.String("status", status),
				)
			}
		}
	}
}
