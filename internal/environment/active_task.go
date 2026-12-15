package environment

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	taskReconcileTimeout = 5 * time.Second
	environmentInitGrace = time.Minute
)

func (s *Service) acquireEnvironmentTask(
	ctx context.Context, env *model.Environment, targetStatus string, task model.ActiveTask,
) error {
	previousStatus := env.Status
	previousDeployCount := env.DeployCount
	now := time.Now().UTC()
	task.AcquiredAt = &now
	if task.FallbackStatus == "" {
		task.FallbackStatus = previousStatus
	}
	acquired, err := s.envStore.AcquireActiveTask(ctx, env.EnvironmentID, previousStatus, targetStatus, task)
	if !acquired || err != nil {
		if task.TaskID != "" {
			recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReconcileTimeout)
			defer cancel()
			if cancelErr := s.cancelInitEnvironmentTask(recoveryCtx, task.TaskID); cancelErr != nil {
				log.FromContext(ctx).Warn("failed to cancel unclaimed init task",
					log.String("task_id", task.TaskID), log.String("error", redact.SafeErrorMessage(cancelErr)))
			} else if err != nil {
				// 写入返回错误时提交结果可能未知；仅清理本次抢锁对应的记录。
				if _, releaseErr := s.envStore.TransitionActiveTask(recoveryCtx, env.EnvironmentID, targetStatus,
					&task, previousStatus, nil); releaseErr != nil {
					log.FromContext(ctx).Warn("failed to release ambiguously acquired task",
						log.String("task_id", task.TaskID), log.String("error", redact.SafeErrorMessage(releaseErr)))
				}
			}
		}
		if err != nil {
			return status.Errorf(codes.Unavailable, "无法确认环境 %s 的任务锁（taskId=%s）", env.EnvironmentID, task.TaskID)
		}
		return status.Errorf(codes.FailedPrecondition, "%v: 环境 %s 已有进行中的任务或状态已变化，请稍后重试",
			ErrCannotDeployState, env.EnvironmentID)
	}
	env.Status = targetStatus
	if task.TaskID != "" {
		env.ActiveTasks = model.ActiveTaskSlice{task}
	}
	if task.CountDeployment {
		env.DeployCount = previousDeployCount + 1
		env.LastDeployedAt = &now
	}
	return nil
}

func (s *Service) cancelInitEnvironmentTask(ctx context.Context, taskID string) error {
	if taskID == "" || s.taskClient == nil {
		return status.Error(codes.Unavailable, "任务服务不可用")
	}
	_, err := s.taskClient.CancelTask(ctx, &taskpb.CancelTaskRequest{
		TaskId: model.InitCancellationTaskIDPrefix + taskID,
		Reason: "环境任务启动补偿",
	})
	return err
}

func (s *Service) discardInitEnvironmentTask(ctx context.Context, taskID string) {
	if taskID == "" {
		return
	}
	recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReconcileTimeout)
	defer cancel()
	if err := s.cancelInitEnvironmentTask(recoveryCtx, taskID); err != nil {
		log.FromContext(ctx).Warn("failed to discard unstarted follow-up task",
			log.String("task_id", taskID), log.String("error", redact.SafeErrorMessage(err)))
	}
}

func (s *Service) startEnvironmentTask(
	ctx context.Context, env *model.Environment, taskID, fallbackStatus string,
) error {
	if err := startTaskViaClient(ctx, s.taskClient, taskID); err == nil {
		return nil
	} else {
		log.FromContext(ctx).Warn("reconciling failed StartTask response",
			log.String("task_id", taskID), log.String("error", redact.SafeErrorMessage(err)))
	}

	unavailable := status.Errorf(codes.Unavailable, "无法确认环境任务启动结果，请查询任务 %s", taskID)
	recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReconcileTimeout)
	defer cancel()
	outcome := environmentstore.ReconcileTaskStart(
		recoveryCtx, taskID, s.getEnvironmentTaskStatus, s.cancelInitEnvironmentTask,
	)
	switch outcome {
	case environmentstore.StartAccepted:
		return nil
	case environmentstore.StartInitCanceled:
		for _, owner := range env.ActiveTasks {
			if owner.TaskID == taskID {
				if _, err := s.envStore.TransitionActiveTask(recoveryCtx, env.EnvironmentID,
					env.Status, &owner, fallbackStatus, nil); err != nil {
					return unavailable
				}
				return status.Errorf(codes.Internal, "环境任务未启动并已取消（taskId=%s）", taskID)
			}
		}
	}
	return unavailable
}

func (s *Service) getEnvironmentTaskStatus(ctx context.Context, taskID string) (string, error) {
	if s.taskClient == nil {
		return "", status.Error(codes.Unavailable, "任务服务不可用")
	}
	resp, err := s.taskClient.GetTask(ctx, &taskpb.GetTaskRequest{TaskId: taskID})
	if err != nil {
		return "", err
	}
	if resp.GetTask() == nil {
		return "", status.Error(codes.Unavailable, "任务状态不可用")
	}
	return strings.ToLower(strings.TrimSpace(resp.GetTask().GetStatus())), nil
}

func (s *Service) reconcileDeployingStatus(ctx context.Context, env *model.Environment) (*model.Environment, error) {
	owner := env.ActiveTasks[0]
	// 存量记录可能同时登记 delete 与 sync；有删除阶段时优先检查它。
	for _, task := range env.ActiveTasks {
		if task.TaskType == model.TaskTypeDelete || task.TaskType == model.TaskTypeRebuildDelete {
			owner = task
			break
		}
	}
	resp, err := s.taskClient.GetTask(ctx, &taskpb.GetTaskRequest{TaskId: owner.TaskID})
	if err != nil || resp.GetTask() == nil {
		return env, nil
	}
	task := resp.GetTask()
	ownerState := strings.ToLower(strings.TrimSpace(task.GetStatus()))
	state := ownerState
	terminal, successful := environmentstore.TaskOutcome(state)
	if owner.Retry && owner.AcquiredAt != nil && terminal {
		// 抢锁先于重试提交，旧一轮的失败不是本轮终态。请求崩溃后允许超时对账。
		if updatedAt := task.GetUpdatedAt(); (updatedAt == nil || updatedAt.AsTime().Before(*owner.AcquiredAt)) &&
			time.Since(*owner.AcquiredAt) < environmentInitGrace {
			return env, nil
		}
	}

	var nextStatus string
	if state == "init" && !owner.Retry {
		for _, other := range env.ActiveTasks {
			if other.TaskID != owner.TaskID {
				otherState, err := s.getEnvironmentTaskStatus(ctx, other.TaskID)
				if err != nil || otherState != "init" {
					return s.reloadReconciledEnvironment(ctx, env)
				}
			}
		}
		acquiredAt := env.UpdatedAt
		if owner.AcquiredAt != nil {
			acquiredAt = *owner.AcquiredAt
		}
		if acquiredAt.IsZero() || time.Since(acquiredAt) < environmentInitGrace {
			return env, nil
		}
		recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReconcileTimeout)
		defer cancel()
		if err := s.cancelInitEnvironmentTask(recoveryCtx, owner.TaskID); err != nil {
			return s.reloadReconciledEnvironment(ctx, env)
		}
		nextStatus = owner.FallbackStatus
		if nextStatus == "" {
			nextStatus = model.StatusFailed
		}
		if nextID := task.GetInputParams().GetFields()["next_sync_task_id"].GetStringValue(); nextID != "" {
			s.discardInitEnvironmentTask(recoveryCtx, nextID)
		}
		ctx = recoveryCtx
	} else if terminal {
		var legacySyncTerminal bool
		if len(env.ActiveTasks) > 1 {
			// delete 失败时仅在其余任务未运行时收敛；若所有存量任务都结束，合并它们的终态。
			for _, other := range env.ActiveTasks {
				if other.TaskID == owner.TaskID {
					continue
				}
				otherState, err := s.getEnvironmentTaskStatus(ctx, other.TaskID)
				otherTerminal, otherSuccessful := environmentstore.TaskOutcome(otherState)
				if err != nil || (!otherTerminal && (successful || (otherState != "init" && otherState != ""))) {
					return s.reloadReconciledEnvironment(ctx, env)
				}
				if otherTerminal && !otherSuccessful {
					state, successful = otherState, false
				}
				legacySyncTerminal = legacySyncTerminal || other.TaskType == model.TaskTypeSync && otherTerminal
			}
		}
		if successful && owner.TaskType != model.TaskTypeSync {
			vars := task.GetInputParams().GetFields()
			teardown := vars["teardown_environment"].GetBoolValue() || vars["teardown_environment"].GetStringValue() == "true"
			chained := owner.TaskType == model.TaskTypeRebuildDelete || vars["next_sync_task_id"].GetStringValue() != ""
			if teardown || (!legacySyncTerminal && chained) {
				// 查询任务可能已补发回调；销毁及串联启动由回调处理，不能把它们误记为最终成功。
				return s.reloadReconciledEnvironment(ctx, env)
			}
		}
		if ownerState == "canceled" && owner.FallbackStatus != "" && !owner.Retry {
			recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReconcileTimeout)
			defer cancel()
			if s.cancelInitEnvironmentTask(recoveryCtx, owner.TaskID) == nil {
				nextStatus = owner.FallbackStatus
			}
		}
		if nextStatus == "" {
			var countPending func(context.Context, uint64) (int64, error)
			if s.componentInstanceStore != nil {
				countPending = s.componentInstanceStore.CountPendingChangesByEnvironment
			}
			nextStatus, err = environmentstore.TerminalStatus(ctx, env, state, countPending)
			if err != nil {
				log.FromContext(ctx).Warn("environment task reconciliation could not count drafts",
					log.String("environment_id", env.EnvironmentID), log.String("error", redact.SafeErrorMessage(err)))
				return s.reloadReconciledEnvironment(ctx, env)
			}
		}
	}
	if nextStatus == "" {
		return env, nil
	}
	won, err := s.envStore.TransitionActiveTask(ctx, env.EnvironmentID, env.Status, &owner, nextStatus, nil)
	if err != nil {
		log.FromContext(ctx).Warn("failed to persist environment task reconciliation",
			log.String("task_id", owner.TaskID), log.String("error", redact.SafeErrorMessage(err)))
	}
	if err == nil && won {
		updated := *env
		updated.Status, updated.ActiveTasks = nextStatus, nil
		return &updated, nil
	}
	return s.reloadReconciledEnvironment(ctx, env)
}

func (s *Service) reloadReconciledEnvironment(
	ctx context.Context, previous *model.Environment,
) (*model.Environment, error) {
	current, err := s.envStore.GetByEnvironmentID(ctx, previous.EnvironmentID)
	if err != nil {
		return nil, status.Error(codes.Internal, "无法读取最新环境任务状态")
	}
	return current, nil
}
