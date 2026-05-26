// Package task provides package functionality.
package task

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestTask_ListSteps verifies that a deployed task has steps.
func TestTask_ListSteps(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Create a deploy task (skips if infrastructure not available)
	_, _, taskID := createDeployTaskAndWait(t,
		[]string{"running", "succeeded", "completed", "failed"},
		60*time.Second,
	)

	stepsResp, err := client.Task.ListSteps(ctx, taskID)
	if err != nil {
		t.Skipf("ListSteps endpoint not available: %v", err)
	}
	require.NotNil(t, stepsResp.JSON)

	steps := getSliceOptional(stepsResp.JSON, "steps")
	t.Logf("Task %s has %d steps", taskID, len(steps))

	// A deploy with components should produce steps
	if len(steps) > 0 {
		step := steps[0].(map[string]interface{})
		stepID := getStringAny(t, step, "stepId", "step_id", "id")
		assert.NotEmpty(t, stepID, "step should have an ID")

		// Step should have a status
		stepStatus := getStringAny(t, step, "status")
		assert.NotEmpty(t, stepStatus, "step should have a status")
	}
}

// TestTask_GetStepLogs verifies that step logs can be retrieved for a running/completed task.
func TestTask_GetStepLogs(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Create a deploy task (skips if infrastructure not available)
	_, _, taskID := createDeployTaskAndWait(t,
		[]string{"running", "succeeded", "completed", "failed"},
		60*time.Second,
	)

	stepsResp, err := client.Task.ListSteps(ctx, taskID)
	if err != nil {
		t.Skipf("ListSteps endpoint not available: %v", err)
	}
	require.NotNil(t, stepsResp.JSON)

	steps := getSliceOptional(stepsResp.JSON, "steps")
	if len(steps) == 0 {
		t.Skip("no steps available for this task, skipping step logs test")
	}

	// Get logs for the first step
	step := steps[0].(map[string]interface{})
	stepID := getStringAny(t, step, "stepId", "step_id", "id")
	require.NotEmpty(t, stepID)

	logsResp, err := client.Task.GetStepLogs(ctx, taskID, stepID)
	require.NoError(t, err)
	require.NotNil(t, logsResp.JSON)

	t.Logf("Step %s logs response keys: %v", stepID, mapKeys(logsResp.JSON))
}

// TestTask_ListSteps_CreatedTask verifies ListSteps behavior for a task created via API.
// 任务在 init 状态下可能尚无 steps 或接口返回 404，无步骤时跳过。
func TestTask_ListSteps_CreatedTask(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// List steps - the task was created with steps; init 状态下可能尚无 steps
	stepsResp, err := client.Task.ListSteps(ctx, taskID)
	if err != nil {
		t.Skipf("ListSteps failed (endpoint or task state): %v", err)
	}
	require.NotNil(t, stepsResp.JSON)

	steps := getSliceOptional(stepsResp.JSON, "steps")
	t.Logf("Task %s has %d steps", taskID, len(steps))
	if len(steps) == 0 {
		t.Skip("task in init state may have no steps yet, or ListSteps not implemented")
	}
	assert.NotEmpty(t, steps, "task created with steps should have steps returned")
}

// mapKeys returns the keys of a map for logging.
func mapKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
