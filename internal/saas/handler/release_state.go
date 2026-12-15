package handler

import (
	"context"
	"fmt"
	"net/url"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
)

// prepareReleaseState 在修改任何草稿前对账，重复提交同一在途发布可复用任务。
func (m *WorkbenchModule) prepareReleaseState(ctx context.Context, space, env, branch, version string) (string, error) {
	e, err := m.repo.GetEnvExtension(ctx, space, env)
	if err != nil || e == nil {
		return "", err
	}
	e, err = m.reconcileReleaseState(ctx, e)
	if err != nil {
		return "", err
	}
	if e.ReleaseStatus != model.ReleaseRunning {
		return "", nil
	}
	if e.TargetBranch == branch && e.TargetVersion == version {
		return e.ReleaseTaskID, nil
	}
	return "", fmt.Errorf("%w: 发布任务 %s 正在执行，请刷新环境后重试", authz.ErrConflict, e.ReleaseTaskID)
}

func (m *WorkbenchModule) recordReleaseState(ctx context.Context, space, env, branch, version, taskID string) error {
	if taskID == "" {
		return fmt.Errorf("发布响应缺少任务 ID")
	}
	_, err := m.repo.ChangeEnvExtension(ctx, space, env, func(e *model.EnvExtension) error {
		if e.ReleaseTaskID == taskID {
			return nil
		}
		if e.ReleaseStatus == model.ReleaseRunning {
			return fmt.Errorf("%w: 环境仍有关联的发布任务 %s", authz.ErrConflict, e.ReleaseTaskID)
		}
		e.ReleaseTaskID, e.LastTaskID = taskID, taskID
		e.TargetBranch, e.TargetVersion, e.ReleaseStatus = branch, version, model.ReleaseRunning
		if user, ok := auth.UserFromContext(ctx); ok {
			e.UpdatedBy = user.Username
		}
		return nil
	})
	return err
}

// reconcileReleaseState 读取实际任务状态，仅接受匹配当前发布任务的终态。
func (m *WorkbenchModule) reconcileReleaseState(
	ctx context.Context, e *model.EnvExtension,
) (*model.EnvExtension, error) {
	// 平台重试失败任务时沿用原任务 ID，因此最后一次失败发布仍需对账。
	if e.ReleaseStatus != model.ReleaseRunning && e.ReleaseStatus != model.ReleaseFailed {
		return e, nil
	}
	if m.deps.Clients == nil || m.deps.Clients.Bkenv() == nil {
		return e, fmt.Errorf("无法查询发布任务状态")
	}
	var result struct {
		Task struct {
			TaskID string `json:"taskId"`
			Status string `json:"status"`
		} `json:"task"`
	}
	err := m.deps.Clients.Bkenv().GetJSON(ctx, "/api/v1/tasks/"+url.PathEscape(e.ReleaseTaskID), &result)
	if err != nil {
		return e, err
	}
	if result.Task.TaskID != e.ReleaseTaskID || result.Task.Status == "" {
		return e, fmt.Errorf("发布任务详情不完整，请刷新重试")
	}
	var status string
	switch result.Task.Status {
	case "success", "finished":
		status = model.ReleaseSucceeded
	case "failed", "rolledBack":
		status = model.ReleaseFailed
	case "canceled", "cancelled":
		status = model.ReleaseCancelled
	case "pending", "init", "starting", "running", "paused", "suspended":
		status = model.ReleaseRunning
	default:
		return e, fmt.Errorf("无法识别任务 %s 的发布状态 %q", e.ReleaseTaskID, result.Task.Status)
	}
	if status == e.ReleaseStatus {
		return e, nil
	}
	return m.repo.ChangeEnvExtension(ctx, e.SpaceID, e.EnvID, func(current *model.EnvExtension) error {
		if current.ReleaseTaskID != e.ReleaseTaskID || current.ReleaseStatus != e.ReleaseStatus {
			return nil
		}
		current.ReleaseStatus = status
		if status == model.ReleaseSucceeded {
			current.CurrentVerLine, current.CurrentBuild = current.TargetBranch, current.TargetVersion
		}
		return nil
	})
}
