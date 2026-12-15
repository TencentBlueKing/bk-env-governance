package fastflowdev

import (
	"time"

	"github.com/shiningrush/fastflow/pkg/entity"
)

// FastFlow 建图时就创建所有步骤记录。开始时间采用执行入口留下的 trace，而非记录创建时间。
const stepStartTrace = "bkenv.step.started"

func stepStartedAt(step *entity.TaskInstance) *time.Time {
	for i := len(step.Traces) - 1; i >= 0; i-- {
		if step.Traces[i].Message == stepStartTrace {
			return unixSecondsPtr(step.Traces[i].Time)
		}
	}
	switch step.Status {
	case entity.TaskInstanceStatusInit, entity.TaskInstanceStatusBlocked,
		entity.TaskInstanceStatusSkipped, entity.TaskInstanceStatusCanceled:
		return nil
	default:
		// 兼容部署前已经执行、没有开始事件的历史步骤。
		return unixSecondsPtr(step.CreatedAt)
	}
}
