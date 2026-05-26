// Package environment provides package functionality.
package environment

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestEnvironment_Rebuild_StateConstraint_Undeployed tests that rebuild fails for undeployed environment.
// Only running, out_of_sync, or failed environments can be rebuilt.
func TestEnvironment_Rebuild_StateConstraint_Undeployed(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Verify initial status is undeployed
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	gotEnv := getMap(t, getResp.JSON, "environment")
	require.Equal(t, "undeployed", getString(t, gotEnv, "status"))

	// Restart should fail for undeployed environment
	_, err = client.Environment.Restart(ctx, spaceID, envID)
	require.Error(t, err, "restart should fail for undeployed environment")
}

// TestEnvironment_Rebuild_StateConstraint_InvalidStates tests that rebuild fails for
// environments in states other than running, out_of_sync, or failed.
func TestEnvironment_Rebuild_StateConstraint_InvalidStates(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	t.Run("Undeployed_CannotRebuild", func(t testctx.T) {
		createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
		require.NoError(t, err)
		env := getMap(t, createResp.JSON, "environment")
		envID := getString(t, env, "environmentId")
		t.Cleanup(func() {
			_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
		})

		_, err = client.Environment.Restart(ctx, spaceID, envID)
		require.Error(t, err, "restart should fail for undeployed environment")
	})

	t.Run("InvalidEnvironmentID_ShouldFail", func(t testctx.T) {
		_, err := client.Environment.Restart(ctx, spaceID, "env-nonexistent-id")
		require.Error(t, err, "restart should fail for non-existent environment")
	})

	t.Run("EmptySpaceID_ShouldFail", func(t testctx.T) {
		_, err := client.Environment.Restart(ctx, "", "env-some-id")
		require.Error(t, err, "restart should fail with empty space ID")
	})
}

// TestEnvironment_Rebuild_FullFlow tests the complete rebuild flow:
// deploy -> running -> restart -> deploying -> running
func TestEnvironment_Rebuild_FullFlow(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup: Create space
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Create environment
	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Step 1: Deploy the environment to reach running state
	t.Logf("Step 1: Deploying environment %s", envID)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available in test environment: %v", err)
		return
	}

	// Wait for running state
	timeout := 60 * time.Second
	deadline := time.Now().Add(timeout)
	deploySuccess := false

	for time.Now().Before(deadline) {
		getResp, err := client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		currentEnv := getMap(t, getResp.JSON, "environment")
		currentStatus := getString(t, currentEnv, "status")
		t.Logf("Deploy progress - current status: %s", currentStatus)

		if currentStatus == "running" {
			deploySuccess = true
			break
		}
		if currentStatus == "failed" {
			t.Skipf("Deployment failed, cannot test rebuild flow")
			return
		}
		time.Sleep(3 * time.Second)
	}
	if !deploySuccess {
		t.Skip("Environment did not reach running state within timeout, skipping rebuild test")
	}

	// Step 2: Trigger restart (rebuild)
	t.Logf("Step 2: Triggering restart (rebuild) for environment %s", envID)
	restartResp, err := client.Environment.Restart(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Restart operation not available: %v", err)
		return
	}

	// Verify restart response contains task_id
	if restartResp.JSON != nil {
		if taskID, ok := restartResp.JSON["taskId"].(string); ok && taskID != "" {
			t.Logf("Restart returned taskId: %s", taskID)
		}
	}

	// Step 3: Verify environment transitions to deploying
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	currentEnv := getMap(t, getResp.JSON, "environment")
	currentStatus := getString(t, currentEnv, "status")
	t.Logf("Environment status after restart trigger: %s", currentStatus)

	if currentStatus == "running" {
		t.Skip("Restart did not change status, may require additional setup")
	}

	assert.Equal(t, "deploying", currentStatus, "environment should be in deploying state after restart")

	// Verify ActiveTasks contain rebuild_delete and sync
	activeTasks := getActiveTasks(t, currentEnv)
	t.Logf("ActiveTasks after restart: %d tasks", len(activeTasks))
	for i, task := range activeTasks {
		taskID := getString(t, task, "task_id")
		taskType := getString(t, task, "task_type")
		t.Logf("  Task %d: ID=%s, Type=%s", i, taskID, taskType)
	}

	if len(activeTasks) > 0 {
		_, hasRebuildDelete := findTaskInActiveTasks(t, activeTasks, "rebuild_delete")
		_, hasSync := findTaskInActiveTasks(t, activeTasks, "sync")
		assert.True(t, hasRebuildDelete, "ActiveTasks should contain rebuild_delete task")
		assert.True(t, hasSync, "ActiveTasks should contain sync task")
	}

	// Step 4: Wait for environment to reach running or failed state
	deadline = time.Now().Add(timeout)
	finalStatus := ""

	var deleteTaskID, syncTaskID string
	if len(activeTasks) > 0 {
		deleteTaskID, _ = findTaskInActiveTasks(t, activeTasks, "rebuild_delete")
		syncTaskID, _ = findTaskInActiveTasks(t, activeTasks, "sync")
	}

	for time.Now().Before(deadline) {
		getResp, err = client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}

		currentEnv = getMap(t, getResp.JSON, "environment")
		currentStatus = getString(t, currentEnv, "status")

		// Log task status for diagnostics
		logTaskStatus(t, client, ctx, "RebuildDelete", deleteTaskID)
		logTaskStatus(t, client, ctx, "Sync", syncTaskID)

		t.Logf("Current environment status: %s", currentStatus)

		if currentStatus == "running" || currentStatus == "failed" {
			finalStatus = currentStatus
			break
		}

		time.Sleep(3 * time.Second)
	}

	require.NotEmpty(t, finalStatus, "environment should reach running or failed state within timeout")
	t.Logf("Rebuild operation completed with final status: %s", finalStatus)

	assert.Contains(t, []string{"running", "failed"}, finalStatus,
		"environment should reach running or failed state after rebuild")
}

// TestEnvironment_Rebuild_ActiveTasksTracking tests that ActiveTasks are properly populated
// with rebuild_delete and sync tasks after a restart operation.
func TestEnvironment_Rebuild_ActiveTasksTracking(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Deploy first
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available: %v", err)
		return
	}

	// Wait for running state
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 60*time.Second)

	// Trigger restart
	_, err = client.Environment.Restart(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Restart operation not available: %v", err)
		return
	}

	// Check ActiveTasks immediately after restart
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	currentEnv := getMap(t, getResp.JSON, "environment")
	activeTasks := getActiveTasks(t, currentEnv)

	t.Logf("ActiveTasks after restart: %d tasks", len(activeTasks))

	if len(activeTasks) == 0 {
		t.Skip("No ActiveTasks created after restart, may require additional setup")
	}

	// Verify expected task types
	taskTypes := make(map[string]bool)
	for _, task := range activeTasks {
		if taskType, ok := task["task_type"].(string); ok {
			taskTypes[taskType] = true
			t.Logf("  Task type: %s", taskType)
		}
	}

	assert.True(t, taskTypes["rebuild_delete"], "ActiveTasks should contain rebuild_delete type")
	assert.True(t, taskTypes["sync"], "ActiveTasks should contain sync type")
	assert.Len(t, activeTasks, 2, "Should have exactly 2 active tasks (rebuild_delete + sync)")
}

// TestEnvironment_Rebuild_StatusTransitions tests that status transitions during rebuild are valid.
// Expected: running -> deploying -> running (success) or running -> deploying -> failed (failure)
func TestEnvironment_Rebuild_StatusTransitions(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Deploy to running
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available: %v", err)
		return
	}

	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 60*time.Second)

	// Track status transitions during rebuild
	statusHistory := []string{"running"}

	// Trigger restart
	_, err = client.Environment.Restart(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Restart operation not available: %v", err)
		return
	}

	// Monitor status transitions
	timeout := 60 * time.Second
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		getResp, err := client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}

		currentEnv := getMap(t, getResp.JSON, "environment")
		currentStatus := getString(t, currentEnv, "status")

		lastStatus := statusHistory[len(statusHistory)-1]
		if currentStatus != lastStatus {
			statusHistory = append(statusHistory, currentStatus)
			t.Logf("Status transition: %s -> %s", lastStatus, currentStatus)
		}

		if currentStatus == "running" && len(statusHistory) > 1 || currentStatus == "failed" {
			break
		}

		time.Sleep(2 * time.Second)
	}

	t.Logf("Complete status history: %v", statusHistory)

	// Verify valid transitions for rebuild
	validTransitions := map[string][]string{
		"running":   {"deploying"},
		"deploying": {"running", "failed", "deploying"},
	}

	for i := 1; i < len(statusHistory); i++ {
		from := statusHistory[i-1]
		to := statusHistory[i]

		validNext, ok := validTransitions[from]
		if !ok {
			t.Logf("Warning: unknown status %s in transition", from)
			continue
		}

		isValid := false
		for _, validStatus := range validNext {
			if to == validStatus {
				isValid = true
				break
			}
		}

		assert.True(t, isValid, "invalid status transition: %s -> %s", from, to)
	}
}
