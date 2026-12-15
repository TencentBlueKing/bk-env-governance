package fastflowdev

import (
	"testing"
	"time"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/stretchr/testify/require"
)

func TestStepStartedAt(t *testing.T) {
	const created, firstStart, secondStart = 100, 110, 125
	step := &entity.TaskInstance{BaseInfo: entity.BaseInfo{CreatedAt: created}}
	step.Status = entity.TaskInstanceStatusInit
	require.Nil(t, stepStartedAt(step), "已建图、尚未执行的步骤没有开始时间")

	step.Status = entity.TaskInstanceStatusSuccess
	require.Equal(t, time.Unix(created, 0), *stepStartedAt(step), "兼容缺少 trace 的历史任务")

	step.Traces = []entity.TraceInfo{
		{Message: stepStartTrace, Time: firstStart},
		{Message: stepStartTrace, Time: secondStart},
		{Message: "其他事件", Time: secondStart + 1},
	}
	require.Equal(t, time.Unix(secondStart, 0), *stepStartedAt(step), "失败重试展示最近一次实际开始时间")
}
