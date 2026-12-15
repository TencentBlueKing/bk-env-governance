package task

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/component"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const orderedDeployTimeout = 3 * time.Minute

type orderedDeployStep struct {
	id, operation, status string
	sequence              int
	started, finished     time.Time
}

func orderedOperation(componentID, operation string) map[string]interface{} {
	return map[string]interface{}{
		"componentId":    componentID,
		"operation":      operation,
		"actionParams":   map[string]interface{}{"timeout_seconds": 120},
		"timeoutSeconds": 150,
	}
}

func orderedDeploy(
	ctx context.Context, f component.OrderedDeployFixture, steps ...map[string]interface{},
) (*client.Response, error) {
	return f.Client.Environment.DeployWithOptions(ctx, f.SpaceID, f.EnvID, map[string]interface{}{
		"orderedSteps": steps,
	})
}

func requireDeployTaskID(t testctx.T, resp *client.Response, err error) string {
	t.Helper()
	require.NoError(t, err)
	require.NotNil(t, resp)
	taskID := getString(t, resp.JSON, "taskId")
	require.NotEmpty(t, taskID, "DeployEnvironment 应返回 taskId")
	return taskID
}

func orderedDeploySteps(t testctx.T, f component.OrderedDeployFixture, taskID string) []orderedDeployStep {
	t.Helper()
	resp, err := f.Client.Task.GetWithSteps(context.Background(), taskID)
	require.NoError(t, err)
	rawSteps := getSliceOptional(resp.JSON, "steps")
	steps := make([]orderedDeployStep, 0, len(rawSteps))
	for _, raw := range rawSteps {
		step, ok := raw.(map[string]interface{})
		require.True(t, ok)
		target := getMap(t, step, "target")
		require.Equal(t, f.ComponentID, getString(t, target, "id"))
		input := getMap(t, step, "inputParams")
		sequence, ok := step["sequence"].(float64)
		require.True(t, ok, "应返回有序发布的步骤顺序号")
		steps = append(steps, orderedDeployStep{
			id:        getString(t, step, "stepId"),
			operation: getStringOptional(input, "operation"),
			status:    strings.ToLower(getString(t, step, "status")),
			sequence:  int(sequence),
			started:   orderedTimestamp(t, step, "startedAt"),
			finished:  orderedTimestamp(t, step, "finishedAt"),
		})
	}
	sort.Slice(steps, func(i, j int) bool { return steps[i].sequence < steps[j].sequence })
	return steps
}

func orderedTimestamp(t testctx.T, step map[string]interface{}, key string) time.Time {
	t.Helper()
	if step[key] == nil || step[key] == "" {
		return time.Time{}
	}
	stamp, err := time.Parse(time.RFC3339Nano, getString(t, step, key))
	require.NoError(t, err, "步骤 %s 的 %s 非合法时间戳", step["stepId"], key)
	return stamp
}

func requireOrderedTimestamps(t testctx.T, steps []orderedDeployStep) {
	t.Helper()
	for i, step := range steps {
		require.False(t, step.started.IsZero() || step.finished.IsZero(), "步骤 %s 缺少开始或结束时间", step.id)
		require.False(t, step.finished.Before(step.started), "步骤 %s 在启动之前结束", step.id)
		if i > 0 {
			previous := steps[i-1]
			require.Less(t, previous.sequence, step.sequence, "步骤顺序号必须严格递增")
			require.False(t, step.started.Before(previous.finished),
				"步骤 %s 在前序 %s 完成前启动：%s < %s", step.id, previous.id, step.started, previous.finished)
		}
	}
}

func orderedJobs(f component.OrderedDeployFixture, taskID string) []setup.MockJOBInstance {
	return f.JOB.JOBInstancesByPrefix("bkenv-" + taskID + "-")
}

func requireOrderedJobs(t testctx.T, jobs []setup.MockJOBInstance, operations ...string) {
	t.Helper()
	require.Len(t, jobs, len(operations))
	for i, op := range operations {
		require.Contains(t, jobs[i].Script, "BKENV_ACTION='"+op+"'", "JOB 应按步骤顺序提交")
	}
}

func requireOrderedTaskSuccess(t testctx.T, c *client.Client, taskID string) {
	t.Helper()
	want := []string{"success", "succeeded", "completed"}
	terminal := append([]string{"failed", "error", "cancelled"}, want...)
	got := waitForTaskStatus(t, c, taskID, terminal, orderedDeployTimeout)
	require.Contains(t, want, got, "任务 %s 应成功", taskID)
}

func requireOrderedEnvironmentStatus(t testctx.T, f component.OrderedDeployFixture, want ...string) {
	t.Helper()
	resp, err := f.Client.Environment.Get(context.Background(), f.SpaceID, f.EnvID)
	require.NoError(t, err)
	env := getMap(t, resp.JSON, "environment")
	require.Contains(t, want, getString(t, env, "status"))
}

// TestOrderedDeploySerial 验证同一组件可以重复出现，且前一步结束后才会启动后一步。
func TestOrderedDeploySerial(t testctx.T) {
	ctx := context.Background()
	f := component.NewOrderedDeployFixture(t)
	f.JOB.JOBSetRunningPolls(2)
	t.Cleanup(func() { f.JOB.JOBSetRunningPolls(0) })

	resp, err := orderedDeploy(ctx, f, orderedOperation(f.ComponentID, "stop"), orderedOperation(f.ComponentID, "start"))
	taskID := requireDeployTaskID(t, resp, err)
	requireOrderedTaskSuccess(t, f.Client, taskID)
	requireOrderedEnvironmentStatus(t, f, "running", "out_of_sync")

	steps := orderedDeploySteps(t, f, taskID)
	require.Len(t, steps, 2)
	require.NotEmpty(t, steps[0].id)
	require.NotEmpty(t, steps[1].id)
	require.NotEqual(t, steps[0].id, steps[1].id)
	require.Equal(t, "stop", steps[0].operation)
	require.Equal(t, "start", steps[1].operation)
	require.Equal(t, "success", steps[0].status)
	require.Equal(t, "success", steps[1].status)
	requireOrderedJobs(t, orderedJobs(f, taskID), "stop", "start")
	requireOrderedTimestamps(t, steps)
}

// TestOrderedDeployFailureAndRetry 验证第二步失败时后续未提交，重试不重跑已成功的第一步。
func TestOrderedDeployFailureAndRetry(t testctx.T) {
	ctx := context.Background()
	f := component.NewOrderedDeployFixture(t)
	f.SaveUpdate(t)
	f.JOB.JOBAddRule(setup.MockJOBRule{
		Fragment: "echo " + f.ScriptMarker + "-start", ExitCode: 3, Log: "ordered deploy E2E failure", Times: 1,
	})

	resp, err := orderedDeploy(ctx, f, orderedOperation(f.ComponentID, "stop"),
		orderedOperation(f.ComponentID, "start"), orderedOperation(f.ComponentID, "stop"),
		map[string]interface{}{"componentId": f.ComponentID, "deploy": map[string]interface{}{}},
	)
	taskID := requireDeployTaskID(t, resp, err)
	got := waitForTaskStatus(t, f.Client, taskID,
		[]string{"failed", "error", "cancelled", "success", "succeeded", "completed"}, orderedDeployTimeout)
	require.Equal(t, "failed", got)
	requireOrderedEnvironmentStatus(t, f, "failed")

	beforeSteps := orderedDeploySteps(t, f, taskID)
	require.GreaterOrEqual(t, len(beforeSteps), 4, "任务应包含终止动作后的发布链")
	require.Equal(t, "success", beforeSteps[0].status)
	require.Equal(t, "failed", beforeSteps[1].status)
	beforeJobs := orderedJobs(f, taskID)
	requireOrderedJobs(t, beforeJobs, "stop", "start")

	retry, err := f.Client.Task.Retry(ctx, taskID)
	require.NoError(t, err, "重试原任务")
	require.Equal(t, taskID, getString(t, retry.JSON, "newTaskId"))
	// 重试发起后，查询可能短暂看到上一轮 failed；以同一任务收敛到成功为准。
	waitForTaskStatus(t, f.Client, taskID, []string{"success", "succeeded", "completed"}, orderedDeployTimeout)
	requireOrderedEnvironmentStatus(t, f, "running")
	afterSteps := orderedDeploySteps(t, f, taskID)
	require.Len(t, afterSteps, len(beforeSteps))
	for i, step := range afterSteps {
		require.Equal(t, beforeSteps[i].id, step.id)
		require.Equal(t, "success", step.status)
	}
	afterJobs := orderedJobs(f, taskID)
	require.GreaterOrEqual(t, len(afterJobs), 5, "所有动作完成后应继续提交发布作业")
	requireOrderedJobs(t, afterJobs[:4], "stop", "start", "start", "stop")
	require.Equal(t, beforeJobs[0].ID, afterJobs[0].ID, "已成功的步骤不再提交 JOB")
	require.Equal(t, beforeJobs[1].ID, afterJobs[1].ID)
	require.GreaterOrEqual(t, afterJobs[2].ID, beforeJobs[1].ID+1, "失败步骤重试应提交新的外部作业")
	require.NotEqual(t, afterJobs[0].Name, afterJobs[3].Name, "同任务的两次同名动作应使用不同外部作业标识")
	for _, step := range beforeSteps[2:] {
		require.True(t, step.started.IsZero(), "重试前，失败后的步骤 %s 不应有开始时间", step.id)
	}
	requireOrderedTimestamps(t, afterSteps)
}

// TestOrderedDeployMutualExclusion 验证普通发布、有序发布和旁路组件动作共享同一环境互斥。
func TestOrderedDeployMutualExclusion(t testctx.T) {
	ctx := context.Background()
	f := component.NewOrderedDeployFixture(t)
	f.SaveUpdate(t)
	stop := orderedOperation(f.ComponentID, "stop")
	f.JOB.JOBSetRunningPolls(8)
	t.Cleanup(func() { f.JOB.JOBSetRunningPolls(0) })

	resp, err := orderedDeploy(ctx, f, stop)
	orderedID := requireDeployTaskID(t, resp, err)
	requireDeployStillRunning(t, f, orderedID)
	resp, err = f.Client.Environment.Deploy(ctx, f.SpaceID, f.EnvID)
	requireBusyRejection(t, resp, err)
	resp, err = f.Client.Component.ExecuteAction(ctx, f.SpaceID, f.ComponentID, "start", nil)
	requireBusyRejection(t, resp, err)
	requireOrderedTaskSuccess(t, f.Client, orderedID)

	resp, err = f.Client.Environment.Deploy(ctx, f.SpaceID, f.EnvID)
	normalID := requireDeployTaskID(t, resp, err)
	require.NotEqual(t, orderedID, normalID)
	requireDeployStillRunning(t, f, normalID)
	resp, err = orderedDeploy(ctx, f, stop)
	requireBusyRejection(t, resp, err)
	requireOrderedTaskSuccess(t, f.Client, normalID)
}

func requireDeployStillRunning(t testctx.T, f component.OrderedDeployFixture, taskID string) {
	t.Helper()
	got := waitForTaskStatus(t, f.Client, taskID,
		[]string{"running", "failed", "error", "cancelled", "success", "succeeded", "completed"}, 30*time.Second)
	require.Equal(t, "running", got, "竞争请求必须在先发任务运行时提交")
}

func requireBusyRejection(t testctx.T, resp *client.Response, err error) {
	t.Helper()
	require.Error(t, err, "环境忙时竞争请求不得受理")
	require.NotNil(t, resp, "必须收到服务端的业务拒绝")
	require.Contains(t, []int{http.StatusBadRequest, http.StatusConflict, http.StatusPreconditionFailed}, resp.StatusCode)
	msg := strings.ToLower(string(resp.Body))
	require.True(t, strings.Contains(msg, "env-state-004") || strings.Contains(msg, "active task") ||
		strings.Contains(msg, "已有活跃任务") || strings.Contains(msg, "已有进行中的任务"),
		"拒绝原因应指向环境正在执行任务：%s", msg)
}
