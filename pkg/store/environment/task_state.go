package environment

import (
	"context"
	"errors"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// StartOutcome 表示一次启动异常对账的结论。
type StartOutcome uint8

// StartUnknown 保留环境锁；StartAccepted 表示已启动；StartInitCanceled 表示可回滚环境。
const (
	StartUnknown StartOutcome = iota
	StartAccepted
	StartInitCanceled
)

// ReconcileTaskStart 在启动回包失败后，以实际任务状态及 init CAS 为准。
func ReconcileTaskStart(
	ctx context.Context,
	taskID string,
	getStatus func(context.Context, string) (string, error),
	cancelInit func(context.Context, string) error,
) StartOutcome {
	state, err := getStatus(ctx, taskID)
	if err != nil {
		return StartUnknown
	}
	state = strings.ToLower(strings.TrimSpace(state))
	if state == "init" {
		if err := cancelInit(ctx, taskID); err == nil {
			return StartInitCanceled
		}
		// 取消 CAS 可能输给另一个启动请求；重读而不是清锁。
		state, err = getStatus(ctx, taskID)
		if err != nil {
			return StartUnknown
		}
	}
	if terminal, _ := TaskOutcome(state); terminal {
		return StartAccepted
	}
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "starting", "running", "blocked", "paused", "suspended":
		return StartAccepted
	default:
		return StartUnknown
	}
}

// TaskOutcome 归一化任务引擎的终态，读对账和回调使用相同定义。
func TaskOutcome(status string) (terminal, successful bool) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success", "finished":
		return true, true
	case "failed", "canceled", "cancelled", "rolledback":
		return true, false
	default:
		return false, false
	}
}

// TerminalStatus 使用部署结束时的草稿数量推导环境终态。
// 统计不可用时不推断 running，由后续读取重试对账。
func TerminalStatus(
	ctx context.Context,
	env *model.Environment,
	taskStatus string,
	countPending func(context.Context, uint64) (int64, error),
) (string, error) {
	terminal, successful := TaskOutcome(taskStatus)
	if !terminal {
		return "", nil
	}
	if !successful {
		return model.StatusFailed, nil
	}
	if env.Status == model.StatusStopping {
		return model.StatusUndeployed, nil
	}
	if countPending == nil {
		return "", errors.New("组件草稿统计不可用")
	}
	count, err := countPending(ctx, env.ID)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return model.StatusOutOfSync, nil
	}
	return model.StatusRunning, nil
}
