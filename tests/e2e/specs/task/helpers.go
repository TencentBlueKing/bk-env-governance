// Package task provides package functionality.
package task

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// createSpaceWithCleanup creates a space and registers cleanup to delete it.
func createSpaceWithCleanup(t testctx.T) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	require.NotEmpty(t, spaceID)

	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
	return spaceID
}

// createEnvironmentWithCleanup creates an environment in the given space and registers cleanup.
func createEnvironmentWithCleanup(t testctx.T, spaceID string) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	env := getMap(t, resp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	require.NotEmpty(t, envID)

	t.Cleanup(func() {
		_, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})
	return envID
}

// createPublishedTemplate creates a component template, publishes it, and returns the template ID.
func createPublishedTemplate(t testctx.T, c *client.Client, spaceID string) string {
	t.Helper()
	ctx := context.Background()

	templatePayload := fixtures.NewComponentTemplatePayload()
	createResp, err := c.Component.RegisterTemplate(ctx, spaceID, templatePayload)
	require.NoError(t, err)

	template := getMap(t, createResp.JSON, "template")
	templateID := getString(t, template, "templateId")

	_, err = c.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	return templateID
}

// saveCanvasWithComponent saves a canvas with a single component and returns the componentRef.
func saveCanvasWithComponent(t testctx.T, c *client.Client, spaceID, envID, templateID, componentRef string) string {
	t.Helper()
	ctx := context.Background()

	spec := fixtures.NewCanvasComponentSpec(templateID, componentRef)
	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{spec})
	resp, err := c.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	return componentRef
}

// tryDeployEnvironment triggers environment deployment, skipping the test if it fails due to
// infrastructure issues (e.g. task client not configured). Returns the task ID on success.
func tryDeployEnvironment(t testctx.T, c *client.Client, spaceID, envID string) string {
	t.Helper()
	ctx := context.Background()

	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, resp.JSON)

	taskID := extractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID, "deploy should produce a task")
	return taskID
}

// waitForTaskStatus polls the task status until it matches one of the target statuses or times out.
func waitForTaskStatus(
	t testctx.T,
	c *client.Client,
	taskID string,
	targetStatuses []string,
	timeout time.Duration,
) string {
	t.Helper()
	ctx := context.Background()

	deadline := time.Now().Add(timeout)
	pollInterval := 2 * time.Second

	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			t.Logf("Failed to get task %s: %v, retrying...", taskID, err)
			time.Sleep(pollInterval)
			continue
		}

		task := getMap(t, resp.JSON, "task")
		currentStatus := getString(t, task, "status")

		for _, target := range targetStatuses {
			if currentStatus == target {
				t.Logf("Task %s reached target status: %s", taskID, currentStatus)
				return currentStatus
			}
		}

		t.Logf("Waiting for task %s status %v, current: %s", taskID, targetStatuses, currentStatus)
		time.Sleep(pollInterval)
	}

	require.Fail(t, fmt.Sprintf("timeout waiting for task %s status %v after %v", taskID, targetStatuses, timeout))
	return ""
}

// waitForTaskStatusOrSkip is like waitForTaskStatus but skips (instead of failing)
// when the timeout is reached. Use this when reaching the target status is a
// precondition for the actual test, not the test objective itself.
func waitForTaskStatusOrSkip(
	t testctx.T,
	c *client.Client,
	taskID string,
	targetStatuses []string,
	timeout time.Duration,
) string {
	t.Helper()
	ctx := context.Background()

	deadline := time.Now().Add(timeout)
	pollInterval := 2 * time.Second

	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			t.Logf("Failed to get task %s: %v, retrying...", taskID, err)
			time.Sleep(pollInterval)
			continue
		}

		task := getMap(t, resp.JSON, "task")
		currentStatus := getString(t, task, "status")

		for _, target := range targetStatuses {
			if currentStatus == target {
				t.Logf("Task %s reached target status: %s", taskID, currentStatus)
				return currentStatus
			}
		}

		t.Logf("Waiting for task %s status %v, current: %s", taskID, targetStatuses, currentStatus)
		time.Sleep(pollInterval)
	}

	t.Skipf("timeout waiting for task %s status %v after %v (precondition not met)", taskID, targetStatuses, timeout)
	return ""
}

// getActiveTasks extracts the active_tasks field from an environment JSON object.
func getActiveTasks(t testctx.T, env map[string]interface{}) []map[string]interface{} {
	t.Helper()

	// Try both camelCase and snake_case
	var value interface{}
	var ok bool
	value, ok = env["active_tasks"]
	if !ok {
		value, ok = env["activeTasks"]
	}
	if !ok || value == nil {
		return []map[string]interface{}{}
	}

	arr, ok := value.([]interface{})
	if !ok {
		return []map[string]interface{}{}
	}

	result := make([]map[string]interface{}, 0, len(arr))
	for _, v := range arr {
		task, ok := v.(map[string]interface{})
		require.True(t, ok, "active_tasks element is not a map")
		result = append(result, task)
	}
	return result
}

// findTaskInActiveTasks searches for a task with the specified task type.
func findTaskInActiveTasks(t testctx.T, activeTasks []map[string]interface{}, taskType string) (string, bool) {
	t.Helper()
	for _, task := range activeTasks {
		tt, _ := task["task_type"].(string)
		if tt == "" {
			tt, _ = task["taskType"].(string)
		}
		if tt == taskType {
			taskID, _ := task["task_id"].(string)
			if taskID == "" {
				taskID, _ = task["taskId"].(string)
			}
			if taskID != "" {
				return taskID, true
			}
		}
	}
	return "", false
}

// getMap extracts a map[string]interface{} from a JSON payload by key.
func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "key %s is not a map, got type %T", key, raw)
	return typed
}

// getMapOptional extracts an optional map[string]interface{} from a JSON payload.
func getMapOptional(payload map[string]interface{}, key string) (map[string]interface{}, bool) {
	raw, ok := payload[key]
	if !ok {
		return nil, false
	}
	typed, ok := raw.(map[string]interface{})
	return typed, ok
}

// getString extracts a string from a JSON payload by key.
func getString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	value, ok := raw.(string)
	require.True(t, ok, "key %s is not a string, got type %T", key, raw)
	return value
}

// getStringOptional extracts an optional string from a JSON payload.
func getStringOptional(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return value
}

// getStringAny extracts a string from a JSON payload, trying multiple keys.
func getStringAny(t testctx.T, payload map[string]interface{}, keys ...string) string {
	t.Helper()
	for _, key := range keys {
		if raw, ok := payload[key]; ok {
			value, ok := raw.(string)
			require.True(t, ok, "invalid string for %s", key)
			return value
		}
	}
	require.FailNowf(t, "missing key", "missing keys %v", keys)
	return ""
}

// getSliceOptional extracts an optional []interface{} from a JSON payload.
func getSliceOptional(payload map[string]interface{}, key string) []interface{} {
	raw, ok := payload[key]
	if !ok {
		return nil
	}
	value, _ := raw.([]interface{})
	return value
}

// getStatusCode returns the HTTP status code from a response, or 0 if nil.
func getStatusCode(resp *client.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

// createDeployTaskAndWait creates a full deploy flow (Space -> Env -> Template -> Canvas -> Deploy)
// and waits for the task to reach one of targetStatuses. Returns (spaceID, envID, taskID).
// If the deploy fails due to infrastructure issues (e.g. task client not configured), the test is skipped.
func createDeployTaskAndWait(t testctx.T, targetStatuses []string, timeout time.Duration) (string, string, string) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, c, spaceID)
	t.Cleanup(func() {
		_, _ = c.Component.DeleteTemplate(ctx, templateID)
	})

	saveCanvasWithComponent(t, c, spaceID, envID, templateID, "mysql")

	// Try to deploy - skip if infrastructure is not available
	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, resp.JSON)

	// Extract task ID from deploy response
	taskID := extractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID, "deploy should produce a task")

	waitForTaskStatus(t, c, taskID, targetStatuses, timeout)
	return spaceID, envID, taskID
}

// extractTaskIDFromDeploy extracts the task ID from a deploy response using multiple strategies.
func extractTaskIDFromDeploy(
	t testctx.T,
	c *client.Client,
	respJSON map[string]interface{},
	spaceID, envID string,
) string {
	t.Helper()
	ctx := context.Background()

	if taskID := getStringOptional(respJSON, "taskId"); taskID != "" {
		return taskID
	}
	if taskID := getStringOptional(respJSON, "task_id"); taskID != "" {
		return taskID
	}
	if taskMap, ok := getMapOptional(respJSON, "task"); ok {
		if taskID := getStringOptional(taskMap, "taskId"); taskID != "" {
			return taskID
		}
		if taskID := getStringOptional(taskMap, "task_id"); taskID != "" {
			return taskID
		}
	}

	// Fallback: poll the environment to find the active deploy task.
	envResp, err := c.Environment.Get(ctx, spaceID, envID)
	if err == nil {
		env := getMap(t, envResp.JSON, "environment")
		activeTasks := getActiveTasks(t, env)
		taskID, found := findTaskInActiveTasks(t, activeTasks, "deploy")
		if found {
			return taskID
		}
	}

	// Last resort: list tasks and find the most recent one.
	listResp, err := c.Task.List(ctx, map[string]string{
		"page":     "1",
		"pageSize": "1",
	})
	if err == nil {
		tasks := getSliceOptional(listResp.JSON, "tasks")
		if len(tasks) > 0 {
			task := tasks[0].(map[string]interface{})
			return getStringAny(t, task, "taskId", "task_id")
		}
	}

	return ""
}

// setupSpaceEnvWithComponents creates a space, environment, published template,
// saves a canvas with one component, and returns the component instance IDs.
func setupSpaceEnvWithComponents(t testctx.T) (spaceID, envID string, componentIDs []string) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	spaceID = createSpaceWithCleanup(t)
	envID = createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, c, spaceID)
	t.Cleanup(func() {
		_, _ = c.Component.DeleteTemplate(ctx, templateID)
	})

	saveCanvasWithComponent(t, c, spaceID, envID, templateID, "mysql")

	// List component instances to get real IDs
	// Response shape: {"instances": [...], "total": N, "page": N, "pageSize": N}
	listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	instances := getSliceOptional(listResp.JSON, "instances")
	if instances == nil {
		instances = getSliceOptional(listResp.JSON, "components")
	}
	if instances == nil {
		instances = getSliceOptional(listResp.JSON, "items")
	}
	for _, raw := range instances {
		comp, ok := raw.(map[string]interface{})
		require.True(t, ok)
		id := getStringOptional(comp, "componentId")
		if id == "" {
			id = getStringOptional(comp, "component_id")
		}
		if id == "" {
			id = getStringOptional(comp, "id")
		}
		if id != "" {
			componentIDs = append(componentIDs, id)
		}
	}
	return spaceID, envID, componentIDs
}

// createTaskWithSteps creates a task using real component IDs as steps.
// Returns (spaceID, taskID). If task creation fails (e.g. fastflow not configured),
// it skips the test instead of failing.
func createTaskWithSteps(t testctx.T) (string, string) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	spaceID, _, componentIDs := setupSpaceEnvWithComponents(t)
	if len(componentIDs) == 0 {
		t.Skip("no component instances found after canvas save, skipping")
	}

	payload := fixtures.NewTaskPayloadWithSteps(componentIDs)
	resp, err := c.Task.Create(ctx, payload)
	if err != nil {
		t.Skipf("task creation failed (infrastructure may not support it): %v", err)
	}
	require.NotNil(t, resp.JSON)

	task := getMap(t, resp.JSON, "task")
	taskID := getStringAny(t, task, "taskId", "task_id")
	require.NotEmpty(t, taskID)

	return spaceID, taskID
}

// getPlugins extracts the plugins list from a response payload.
func getPlugins(t testctx.T, payload map[string]interface{}) []interface{} {
	t.Helper()
	if raw, ok := payload["plugins"]; ok {
		value, ok := raw.([]interface{})
		require.True(t, ok, "invalid slice for plugins")
		return value
	}
	// Proto3 omits empty repeated fields
	return nil
}
