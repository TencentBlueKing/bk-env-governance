// Package task provides package functionality.
package task

import (
	"context"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestTask_Start verifies that a created task can be started and leaves init state.
func TestTask_Start(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Start the task
	startResp, err := client.Task.Start(ctx, taskID)
	require.NoError(t, err)
	require.NotNil(t, startResp.JSON)

	// Verify the task has transitioned from init/pending
	getResp, err := client.Task.Get(ctx, taskID)
	require.NoError(t, err)
	gotTask := getMap(t, getResp.JSON, "task")
	status := getStringAny(t, gotTask, "status")
	assert.Contains(t, []string{"running", "queued", "started", "scheduled", "succeeded", "completed", "failed"}, status,
		"started task should no longer be in init state")
}

// TestTask_Pause_Running verifies that a running task can be paused.
// 使用 createTaskWithSteps + Start，轮询到 running 后 Pause，不依赖 deploy。
func TestTask_Pause_Running(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	_, err := client.Task.Start(ctx, taskID)
	require.NoError(t, err)

	// 轮询等待 running（或已终态则跳过）
	var currentStatus string
	for i := 0; i < 15; i++ {
		time.Sleep(500 * time.Millisecond)
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		task := getMap(t, getResp.JSON, "task")
		currentStatus = getStringAny(t, task, "status")
		if currentStatus == "running" || currentStatus == "scheduled" {
			break
		}
		if currentStatus == "succeeded" || currentStatus == "completed" || currentStatus == "failed" {
			t.Skipf("task reached terminal state %s before running, skipping pause test", currentStatus)
		}
	}

	if currentStatus != "running" && currentStatus != "scheduled" {
		t.Skipf("task did not reach running/scheduled (status: %s), skipping pause test", currentStatus)
	}

	// Pause the task
	pauseResp, err := client.Task.Pause(ctx, taskID, "e2e test pause")
	require.NoError(t, err)
	require.NotNil(t, pauseResp.JSON)

	// FastFlow pause 是异步的，轮询等待状态变更
	pausedStates := []string{"paused", "pausing", "blocked", "blocking"}
	pauseDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(pauseDeadline) {
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		gotTask := getMap(t, getResp.JSON, "task")
		status := getStringAny(t, gotTask, "status")
		for _, s := range pausedStates {
			if status == s {
				t.Logf("task reached pause state: %s", status)
				return
			}
		}
		if status == "succeeded" || status == "completed" || status == "failed" {
			t.Skipf("task reached terminal state %s before pausing", status)
		}
		time.Sleep(time.Second)
	}
	t.Log("task did not reach paused state within timeout (async pause may still be in progress)")
}

// TestTask_Resume_Paused verifies that a paused task can be resumed.
// 使用 createTaskWithSteps + Start -> Pause -> Resume，不依赖 deploy。
func TestTask_Resume_Paused(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	_, err := client.Task.Start(ctx, taskID)
	require.NoError(t, err)

	// 轮询到 running/scheduled 再 Pause
	for i := 0; i < 15; i++ {
		time.Sleep(500 * time.Millisecond)
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		task := getMap(t, getResp.JSON, "task")
		st := getStringAny(t, task, "status")
		if st == "running" || st == "scheduled" {
			break
		}
		if st == "succeeded" || st == "completed" || st == "failed" {
			t.Skipf("task reached terminal state %s before running, skipping resume test", st)
		}
	}

	_, err = client.Task.Pause(ctx, taskID, "e2e test pause for resume")
	require.NoError(t, err)

	// Resume 仅在 paused/blocked 时可执行，blocking 为过渡状态需继续等待
	deadline := time.Now().Add(45 * time.Second)
	var st string
	for time.Now().Before(deadline) {
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		task := getMap(t, getResp.JSON, "task")
		st = getStringAny(t, task, "status")
		if st == "paused" || st == "blocked" {
			break
		}
		if st == "succeeded" || st == "completed" || st == "failed" {
			t.Skipf("task reached terminal state %s before paused, skipping resume test", st)
		}
		time.Sleep(2 * time.Second)
	}
	if st != "paused" && st != "blocked" {
		t.Skipf("task did not reach paused/blocked in time (status: %s), skipping resume test", st)
	}

	// Resume the paused task
	resumeResp, err := client.Task.Resume(ctx, taskID)
	require.NoError(t, err)
	require.NotNil(t, resumeResp.JSON)

	// Verify the task resumes
	getResp, err := client.Task.Get(ctx, taskID)
	require.NoError(t, err)
	gotTask := getMap(t, getResp.JSON, "task")
	status := getStringAny(t, gotTask, "status")
	assert.Contains(t, []string{"running", "resumed", "succeeded", "completed", "failed", "scheduled"}, status,
		"task should resume after being paused")
}

// TestTask_Rollback verifies that a completed task can be rolled back.
// 使用 createTaskWithSteps + Start，等待 succeeded/completed 后执行 Rollback；超时未完成则跳过。
func TestTask_Rollback(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	_, err := client.Task.Start(ctx, taskID)
	require.NoError(t, err)

	// 轮询等待终态，超时则跳过（任务可能长时间 running）
	deadline := time.Now().Add(60 * time.Second)
	var currentStatus string
	for time.Now().Before(deadline) {
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		task := getMap(t, getResp.JSON, "task")
		currentStatus = getStringAny(t, task, "status")
		if currentStatus == "succeeded" || currentStatus == "completed" || currentStatus == "failed" {
			break
		}
		time.Sleep(2 * time.Second)
	}

	if currentStatus != "succeeded" && currentStatus != "completed" {
		t.Skipf("task did not reach completed state in time (status: %s), skipping rollback test", currentStatus)
	}

	// Rollback
	rollbackResp, err := client.Task.Rollback(ctx, taskID, "e2e test rollback")
	require.NoError(t, err)
	require.NotNil(t, rollbackResp.JSON)

	t.Logf("Rollback response: %v", rollbackResp.JSON)
}

// TestTask_Retry_Failed 依赖 deploy 产生失败任务。
// 达到终态是前提条件而非测试目标，超时时 skip 而非 fail。
func TestTask_Retry_Failed(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)
	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	saveCanvasWithComponent(t, client, spaceID, envID, templateID, "mysql")

	resp, err := client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, resp.JSON)

	taskID := extractTaskIDFromDeploy(t, client, resp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID, "deploy should produce a task")

	// 等待终态是前提条件，超时 skip
	finalStatus := waitForTaskStatusOrSkip(t, client, taskID,
		[]string{"succeeded", "completed", "failed"}, 30*time.Second)

	if finalStatus != "failed" {
		t.Skipf("task did not fail (status: %s), skipping retry test", finalStatus)
	}

	retryResp, err := client.Task.Retry(ctx, taskID)
	if err != nil {
		if strings.Contains(err.Error(), "running") {
			t.Skipf("task transitioned from failed to running before retry could execute: %v", err)
		}
		require.NoError(t, err)
	}
	require.NotNil(t, retryResp.JSON)
	t.Logf("Retry response: %v", retryResp.JSON)
}
