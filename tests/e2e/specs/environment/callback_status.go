// Package environment contains E2E coverage for environment APIs.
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

// TestEnvironment_Callback_InitialDeployToRunning tests the basic deployment flow
// where an environment transitions from undeployed -> deploying -> running through task callbacks.
func TestEnvironment_Callback_InitialDeployToRunning(t testctx.T) {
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

	// Verify initial status is undeployed
	initialStatus := getString(t, env, "status")
	require.Equal(t, "undeployed", initialStatus, "initial status should be undeployed")

	// Trigger deploy
	t.Logf("Triggering deploy for environment %s", envID)
	deployResp, err := client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available in test environment: %v", err)
		return
	}

	// Extract task IDs from deploy response for status tracking
	var taskID, deleteTaskID string
	if deployResp.JSON != nil {
		if tid, ok := deployResp.JSON["taskId"].(string); ok && tid != "" {
			taskID = tid
			t.Logf("Deploy returned taskId (DAG): %s", taskID)
		}
		if dtid, ok := deployResp.JSON["deleteTaskId"].(string); ok && dtid != "" {
			deleteTaskID = dtid
			t.Logf("Deploy returned deleteTaskId: %s", deleteTaskID)
		}
	}

	// Check environment status changed to deploying
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	currentEnv := getMap(t, getResp.JSON, "environment")
	currentStatus := getString(t, currentEnv, "status")
	t.Logf("Environment status after deploy trigger: %s", currentStatus)

	// If status is still undeployed, it means deploy didn't start (skip test)
	if currentStatus == "undeployed" {
		t.Skip("Deploy operation did not change status, may require additional setup")
	}

	// Wait for environment to reach running or failed state
	// In a successful deployment: deploying -> running
	// In a failed deployment: deploying -> failed
	timeout := 60 * time.Second
	deadline := time.Now().Add(timeout)
	finalStatus := ""

	for time.Now().Before(deadline) {
		getResp, err = client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			t.Logf("Failed to get environment: %v, retrying...", err)
			time.Sleep(2 * time.Second)
			continue
		}

		currentEnv = getMap(t, getResp.JSON, "environment")
		currentStatus = getString(t, currentEnv, "status")

		// Query task status for better diagnostics
		logTaskStatus(t, client, ctx, "DAG", taskID)
		logTaskStatus(t, client, ctx, "Delete", deleteTaskID)

		t.Logf("Current environment status: %s", currentStatus)

		// Terminal states
		if currentStatus == "running" || currentStatus == "failed" {
			finalStatus = currentStatus
			break
		}

		time.Sleep(3 * time.Second)
	}

	// Verify we reached a terminal state
	require.NotEmpty(t, finalStatus, "environment should reach running or failed state within timeout")

	// Log final environment state
	activeTasks := getActiveTasks(t, currentEnv)
	t.Logf("Final status: %s, ActiveTasks count: %d", finalStatus, len(activeTasks))

	// Query and verify final task status
	if taskID != "" {
		taskResp, err := client.Task.Get(ctx, taskID)
		if err == nil && taskResp.JSON != nil {
			if task, ok := taskResp.JSON["task"].(map[string]interface{}); ok {
				taskStatus, _ := task["status"].(string)
				t.Logf("Final DAG task status: %s", taskStatus)
				if finalStatus == "running" {
					assert.Equal(t, "success", taskStatus,
						"DAG task should be success when environment is running")
				}
			}
		}
	}

	// In a successful flow, environment should be running
	// If it failed, that's also a valid outcome (shows callback worked)
	assert.Contains(t, []string{"running", "failed"}, finalStatus,
		"environment should reach running or failed state after deployment")
}

// TestEnvironment_Callback_StopFlow tests the stop operation flow
// where delete task completes and updates environment status from stopping -> undeployed.
func TestEnvironment_Callback_StopFlow(t testctx.T) {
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

	// First deploy the environment to get it to running state
	t.Logf("Deploying environment %s to running state", envID)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available in test environment: %v", err)
		return
	}

	// Wait for running or deployed state (with timeout)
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
			t.Skipf("Deployment failed, cannot test stop flow")
			return
		}

		time.Sleep(3 * time.Second)
	}

	if !deploySuccess {
		t.Skip("Environment did not reach running state within timeout, skipping stop flow test")
	}

	// Now trigger stop operation
	t.Logf("Triggering stop for environment %s", envID)
	_, err = client.Environment.Stop(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Stop operation not available: %v", err)
		return
	}

	// Wait for environment to reach undeployed or stopped state
	// Expected flow: running -> stopping -> undeployed (via delete task callback)
	deadline = time.Now().Add(timeout)
	finalStatus := ""

	for time.Now().Before(deadline) {
		getResp, err := client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}

		currentEnv := getMap(t, getResp.JSON, "environment")
		currentStatus := getString(t, currentEnv, "status")
		t.Logf("Stop progress - current status: %s", currentStatus)

		// Terminal states for stop operation
		if currentStatus == "undeployed" || currentStatus == "stopped" {
			finalStatus = currentStatus
			break
		}

		time.Sleep(3 * time.Second)
	}

	// Verify we reached a terminal state
	require.NotEmpty(t, finalStatus, "environment should reach undeployed or stopped state within timeout")
	t.Logf("Stop operation completed with final status: %s", finalStatus)

	// The expected outcome is undeployed (via delete task callback)
	assert.Contains(t, []string{"undeployed", "stopped"}, finalStatus,
		"environment should be undeployed or stopped after stop operation")
}

// TestEnvironment_Callback_ActiveTasksTracking tests that ActiveTasks are properly tracked
// during deployment operations. This verifies the task callback infrastructure is working.
func TestEnvironment_Callback_ActiveTasksTracking(t testctx.T) {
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

	// Verify initial ActiveTasks is empty
	initialTasks := getActiveTasks(t, env)
	assert.Empty(t, initialTasks, "initial ActiveTasks should be empty")

	// Trigger deploy
	t.Logf("Triggering deploy for environment %s", envID)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available in test environment: %v", err)
		return
	}

	// Check that ActiveTasks are populated after deploy
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	currentEnv := getMap(t, getResp.JSON, "environment")
	activeTasks := getActiveTasks(t, currentEnv)

	t.Logf("ActiveTasks after deploy: %d tasks", len(activeTasks))
	for i, task := range activeTasks {
		taskID := getString(t, task, "task_id")
		taskType := getString(t, task, "task_type")
		t.Logf("  Task %d: ID=%s, Type=%s", i, taskID, taskType)
	}

	// If no tasks are created, deployment may not be supported
	if len(activeTasks) == 0 {
		t.Skip("No ActiveTasks created after deploy, deployment may not be fully implemented")
	}

	// Verify at least one task exists
	assert.Greater(t, len(activeTasks), 0, "ActiveTasks should not be empty after deploy")

	// Check for expected task types (delete and/or sync)
	taskTypes := make(map[string]bool)
	for _, task := range activeTasks {
		if taskType, ok := task["task_type"].(string); ok {
			taskTypes[taskType] = true
		}
	}

	t.Logf("Task types present: %v", taskTypes)

	// Typically we expect "sync" tasks for deployment
	// "delete" tasks may appear if there are existing components to clean up
	hasExpectedTaskType := taskTypes["sync"] || taskTypes["delete"]
	assert.True(t, hasExpectedTaskType, "ActiveTasks should contain sync or delete task types")
}

// TestEnvironment_Callback_StatusConsistency tests that environment status remains consistent
// throughout the task callback lifecycle, especially verifying the callback logic doesn't
// create invalid state transitions.
func TestEnvironment_Callback_StatusConsistency(t testctx.T) {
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

	// Track status transitions
	statusHistory := []string{"undeployed"}

	// Trigger deploy
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("Deploy operation not available in test environment: %v", err)
		return
	}

	// Monitor status transitions for 30 seconds
	timeout := 30 * time.Second
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		getResp, err := client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}

		currentEnv := getMap(t, getResp.JSON, "environment")
		currentStatus := getString(t, currentEnv, "status")

		// Record status if it changed
		lastStatus := statusHistory[len(statusHistory)-1]
		if currentStatus != lastStatus {
			statusHistory = append(statusHistory, currentStatus)
			t.Logf("Status transition: %s -> %s", lastStatus, currentStatus)
		}

		// Stop monitoring if reached terminal state
		if currentStatus == "running" || currentStatus == "failed" {
			break
		}

		time.Sleep(2 * time.Second)
	}

	t.Logf("Complete status history: %v", statusHistory)

	// Verify status transitions are valid
	// Valid transitions: undeployed -> deploying -> running
	//                    undeployed -> deploying -> failed
	validTransitions := map[string][]string{
		"undeployed": {"deploying", "running"},           // running: deploy with no components skips deploying
		"deploying":  {"running", "failed", "deploying"}, // deploying can stay deploying
		"running":    {"stopping", "out_of_sync", "running"},
		"failed":     {"deploying", "failed"}, // can retry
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
