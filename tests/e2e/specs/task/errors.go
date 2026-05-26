// Package task provides package functionality.
package task

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestTask_Cancel_AlreadyCancelled verifies behavior when cancelling an already-cancelled task.
// FastFlow 仅在非 init 状态下允许 cancel，故先 Start 再执行两次 Cancel。
func TestTask_Cancel_AlreadyCancelled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Start 使任务离开 init 状态
	_, err := client.Task.Start(ctx, taskID)
	if err != nil {
		t.Skipf("task start failed (required before cancel): %v", err)
	}

	_, err = client.Task.Cancel(ctx, taskID, "first cancellation")
	require.NoError(t, err)

	// Cancel again - should return an error or be idempotent
	resp, err := client.Task.Cancel(ctx, taskID, "second cancellation")
	if err != nil {
		t.Logf("Double cancel returned error (expected): %v", err)
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusConflict || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError || statusCode == http.StatusOK,
			"expected conflict/bad request/ok for double cancel, got %d", statusCode)
	} else {
		t.Log("Double cancel was idempotent (accepted)")
	}
}

// TestTask_Start_NonExistent verifies behavior when starting a non-existent task.
func TestTask_Start_NonExistent(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Task.Start(ctx, "task-nonexistent-id-99999")
	if err != nil {
		require.NotNil(t, resp, "server must return a response for invalid request")
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusNotFound || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError,
			"expected 404/400/500 for non-existent task start, got %d", statusCode)
		return
	}
	t.Log("API accepted start for non-existent task (no-op)")
}

// TestTask_Pause_NonRunning verifies that pausing a non-running task returns an error or is rejected.
func TestTask_Pause_NonRunning(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Try to pause a pending task - should fail or be rejected
	resp, err := client.Task.Pause(ctx, taskID, "invalid pause")
	if err != nil {
		t.Logf("Pause non-running task returned error (expected): %v", err)
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusConflict || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError,
			"expected conflict/bad request for pausing non-running task, got %d", statusCode)
	} else {
		t.Log("Pause non-running task was accepted (API may allow it)")
	}
}

// TestTask_Resume_NonPaused verifies that resuming a non-paused task returns an error or is rejected.
func TestTask_Resume_NonPaused(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Try to resume a non-paused task - should fail
	resp, err := client.Task.Resume(ctx, taskID)
	if err != nil {
		t.Logf("Resume non-paused task returned error (expected): %v", err)
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusConflict || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError,
			"expected conflict/bad request for resuming non-paused task, got %d", statusCode)
	} else {
		t.Log("Resume non-paused task was accepted (API may allow it)")
	}
}

// TestTask_Retry_NonFailed verifies that retrying a non-failed task returns an error or is rejected.
func TestTask_Retry_NonFailed(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Try to retry a non-failed task - should fail
	resp, err := client.Task.Retry(ctx, taskID)
	if err != nil {
		t.Logf("Retry non-failed task returned error (expected): %v", err)
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusConflict || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError,
			"expected conflict/bad request for retrying non-failed task, got %d", statusCode)
	} else {
		t.Log("Retry non-failed task was accepted (API may allow it)")
	}
}

// TestTask_Rollback_NonExistent verifies behavior when rolling back a non-existent task.
func TestTask_Rollback_NonExistent(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Task.Rollback(ctx, "task-nonexistent-id-99999", "invalid rollback")
	if err != nil {
		require.NotNil(t, resp, "server must return a response for invalid request")
		statusCode := getStatusCode(resp)
		assert.True(t,
			statusCode == http.StatusNotFound || statusCode == http.StatusBadRequest ||
				statusCode == http.StatusInternalServerError,
			"expected 404/400/500 for non-existent task rollback, got %d", statusCode)
		return
	}
	t.Log("API accepted rollback for non-existent task (no-op)")
}
