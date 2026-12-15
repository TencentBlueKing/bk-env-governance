package task

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/internal/task/callback"
	"github.com/Tencent/bk-env-governance/internal/task/engine"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	retryVarNextSyncTaskID      = "next_sync_task_id"
	retryVarTeardownEnvironment = "teardown_environment"
)

type envRetryRollback struct {
	envID         string
	runningStatus string
	task          model.ActiveTask
}

// prepareEnvironmentForRetry 在重试关联环境的失败任务前，校验环境状态并将任务重新登记到 ActiveTasks，
// 同时把环境状态恢复为对应的过渡态（deploying/stopping），使重试结束后的回调能正常回写环境状态。
func (s *Service) prepareEnvironmentForRetry(ctx context.Context, taskID string) (*envRetryRollback, error) {
	if s.envStore == nil || s.taskService == nil {
		return nil, nil
	}

	taskResp, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: taskID})
	if err != nil || taskResp == nil {
		if status.Code(err) == codes.NotFound {
			return nil, err
		}
		return nil, status.Errorf(codes.Unavailable, "无法确认任务 %s 是否关联环境，未提交重试", taskID)
	}

	taskType := stringFromAny(taskResp.Variables["task_type"])
	envID := stringFromAny(taskResp.Variables["environment_id"])
	if taskType != callback.TaskTypeComponentInstance || envID == "" {
		return nil, nil
	}
	if !strings.EqualFold(strings.TrimSpace(taskResp.Status), model.StatusFailed) {
		return nil, engine.ErrRetryTaskNotFailed()
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, envID)
	if err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"查询关联环境失败: %s",
			redact.SafeErrorMessage(err),
		)
	}
	if env == nil {
		return nil, status.Errorf(
			codes.FailedPrecondition,
			"关联环境 %s 不存在，无法重试任务 %s",
			envID,
			taskID,
		)
	}

	if len(env.ActiveTasks) > 0 {
		return nil, status.Errorf(codes.FailedPrecondition,
			"环境 %s 的任务 %s 尚未对账，无法重试任务 %s", envID, env.ActiveTasks[0].TaskID, taskID)
	}

	if env.Status != model.StatusFailed {
		return nil, status.Errorf(
			codes.FailedPrecondition,
			"环境 %s 当前状态为 %s，仅失败状态的环境允许重试任务",
			env.EnvironmentID,
			env.Status,
		)
	}

	envTaskType, runningStatus := s.resolveEnvRetryMeta(ctx, taskID, taskResp.Variables, env)

	now := time.Now().UTC()
	task := model.ActiveTask{
		TaskID: taskID, TaskType: envTaskType, Retry: true, AcquiredAt: &now, FallbackStatus: env.Status,
	}
	acquired, err := s.envStore.AcquireActiveTask(ctx, envID, env.Status, runningStatus, task)
	if err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"更新环境重试状态失败: %s",
			redact.SafeErrorMessage(err),
		)
	}
	if !acquired {
		return nil, status.Errorf(codes.FailedPrecondition, "环境 %s 已有进行中的任务或状态已变化", envID)
	}
	return &envRetryRollback{envID: envID, runningStatus: runningStatus, task: task}, nil
}

// reconcileEnvironmentRetryError 不取消曾经启动过的任务；仅在引擎仍明确失败时释放本轮重试锁。
func (s *Service) reconcileEnvironmentRetryError(ctx context.Context, rb *envRetryRollback, retryErr error) error {
	if rb == nil || s.envStore == nil {
		return retryErr
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	unavailable := status.Errorf(codes.Unavailable, "无法确认环境任务重试结果，请查询任务 %s", rb.task.TaskID)
	task, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: rb.task.TaskID})
	if err != nil || task == nil || task.RetryPending {
		return unavailable
	}
	state := strings.ToLower(strings.TrimSpace(task.Status))
	if state == model.StatusFailed {
		if _, err := s.envStore.TransitionActiveTask(ctx, rb.envID, rb.runningStatus,
			&rb.task, rb.task.FallbackStatus, nil); err != nil {
			if s.logger != nil {
				s.logger.Error("failed to release environment after task retry error",
					zap.String("environment_id", rb.envID), zap.String("error", redact.SafeErrorMessage(err)))
			}
			return unavailable
		}
		return retryErr
	}
	if terminal, _ := environment.TaskOutcome(state); terminal {
		return nil
	}
	switch state {
	case "starting", "running", "blocked", "paused", "suspended":
		return nil
	default:
		return unavailable
	}
}

// resolveEnvRetryMeta 解析重试任务对应的环境任务类型和执行中过渡状态。
// 新任务直接读取持久化变量 env_task_type / env_running_status；存量旧任务走兼容推导逻辑。
func (s *Service) resolveEnvRetryMeta(
	ctx context.Context,
	taskID string,
	vars map[string]any,
	env *model.Environment,
) (string, string) {
	envTaskType := stringFromAny(vars[model.TaskVarEnvTaskType])
	runningStatus := stringFromAny(vars[model.TaskVarEnvRunningStatus])
	if isValidEnvTaskType(envTaskType) && isValidEnvRunningStatus(runningStatus) {
		return envTaskType, runningStatus
	}

	inferredType, inferredStatus := s.inferLegacyEnvRetryMeta(ctx, taskID, vars, env)
	if isValidEnvTaskType(envTaskType) {
		inferredType = envTaskType
	}
	if isValidEnvRunningStatus(runningStatus) {
		inferredStatus = runningStatus
	}
	return inferredType, inferredStatus
}

// inferLegacyEnvRetryMeta 为上线前已创建的存量失败任务推导环境任务类型与过渡状态。
func (s *Service) inferLegacyEnvRetryMeta(
	ctx context.Context,
	taskID string,
	vars map[string]any,
	env *model.Environment,
) (string, string) {
	if boolFromAny(vars[retryVarTeardownEnvironment]) {
		return model.TaskTypeDelete, model.StatusStopping
	}

	if !s.isDeleteOnlyTask(ctx, taskID) {
		return model.TaskTypeSync, model.StatusDeploying
	}

	hasNextSync := stringFromAny(vars[retryVarNextSyncTaskID]) != ""
	allRemoving := s.areAllComponentsRemovingOrUndeployed(ctx, env)
	if hasNextSync {
		if allRemoving {
			return model.TaskTypeRebuildDelete, model.StatusDeploying
		}
		return model.TaskTypeDelete, model.StatusDeploying
	}
	if allRemoving {
		return model.TaskTypeDelete, model.StatusStopping
	}
	return model.TaskTypeDelete, model.StatusDeploying
}

func (s *Service) isDeleteOnlyTask(ctx context.Context, taskID string) bool {
	if s.taskMetadataStore != nil {
		if row, err := s.taskMetadataStore.GetByTaskID(ctx, taskID); err == nil && row != nil && len(row.DagJSON) > 0 {
			if dag, unmarshalErr := engine.UnmarshalDAGJSON(row.DagJSON); unmarshalErr == nil && dag != nil {
				return dagTasksAreDeleteOnly(dag.Tasks)
			}
		}
	}
	if s.taskService != nil {
		if stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskID}); err == nil &&
			stepsResp != nil {
			return stepInfosAreDeleteOnly(stepsResp.Steps)
		}
	}
	return false
}

func dagTasksAreDeleteOnly(tasks []engine.WorkflowTaskDef) bool {
	hasDelete := false
	for _, t := range tasks {
		if isAuxiliaryStepParams(t.Params) {
			continue
		}
		action := strings.ToLower(strings.TrimSpace(stringFromAny(t.Params["action"])))
		if action == "" {
			continue
		}
		if action != "delete" {
			return false
		}
		hasDelete = true
	}
	return hasDelete
}

func stepInfosAreDeleteOnly(steps []*taskservice.TaskStepInfo) bool {
	hasDelete := false
	for _, st := range steps {
		if st == nil || isAuxiliaryStepParams(st.Input) {
			continue
		}
		action := strings.ToLower(strings.TrimSpace(stringFromAny(st.Input["action"])))
		if action == "" {
			continue
		}
		if action != "delete" {
			return false
		}
		hasDelete = true
	}
	return hasDelete
}

func isAuxiliaryStepParams(params map[string]any) bool {
	if len(params) == 0 {
		return false
	}
	if stringFromAny(params["hook_event"]) != "" {
		return true
	}
	return boolFromAny(params["row_cleanup"])
}

func (s *Service) areAllComponentsRemovingOrUndeployed(ctx context.Context, env *model.Environment) bool {
	if s.componentStore == nil || env == nil {
		return false
	}
	instances, _, err := s.componentStore.ListByEnvironment(ctx, env.ID, &componentstore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil || len(instances) == 0 {
		return false
	}
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		if !inst.IsPendingRemove() && inst.Status != model.StatusUndeployed {
			return false
		}
	}
	return true
}

func isValidEnvTaskType(v string) bool {
	switch v {
	case model.TaskTypeSync, model.TaskTypeDelete, model.TaskTypeRebuildDelete:
		return true
	default:
		return false
	}
}

func isValidEnvRunningStatus(v string) bool {
	switch v {
	case model.StatusDeploying, model.StatusStopping:
		return true
	default:
		return false
	}
}

func boolFromAny(v any) bool {
	if v == nil {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(b))
		return err == nil && parsed
	default:
		return false
	}
}
