// Package environment provides package functionality.
package environment

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	e2eclient "github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

func createSpaceForEnv(t testctx.T) string {
	t.Helper()
	client := e2e.NewClient()
	resp, err := client.Space.Create(context.Background(), fixtures.NewSpacePayload())
	require.NoError(t, err)
	space := resp.JSON["space"].(map[string]interface{})
	return space["spaceId"].(string)
}

// toFloat64 converts a JSON number to float64, treating nil as 0.
// Proto3 omits zero-value fields, so missing numeric keys should be treated as 0.
func toFloat64(v interface{}) float64 {
	if v == nil {
		return 0
	}
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

// getMap extracts a map[string]interface{} from a JSON payload by key.
// It requires the value to exist and be a map, otherwise fails the test.
func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	value, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	result, ok := value.(map[string]interface{})
	require.True(t, ok, "key %s is not a map, got type %T", key, value)
	return result
}

// getString extracts a string from a JSON payload by key.
// It requires the value to exist and be a string, otherwise fails the test.
func getString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	value, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	result, ok := value.(string)
	require.True(t, ok, "key %s is not a string, got type %T", key, value)
	return result
}

// waitForEnvironmentStatus polls the environment status until it matches expectedStatus or times out.
// Returns immediately on success, fails the test on timeout.
func waitForEnvironmentStatus(
	t testctx.T,
	client *e2eclient.Client,
	spaceID, envID, expectedStatus string,
	timeout time.Duration,
) {
	t.Helper()
	ctx := context.Background()

	deadline := time.Now().Add(timeout)
	pollInterval := 1 * time.Second

	for time.Now().Before(deadline) {
		resp, err := client.Environment.Get(ctx, spaceID, envID)
		if err != nil {
			t.Logf("Failed to get environment: %v, retrying...", err)
			time.Sleep(pollInterval)
			continue
		}

		env := getMap(t, resp.JSON, "environment")
		currentStatus := getString(t, env, "status")

		if currentStatus == expectedStatus {
			t.Logf("Environment reached expected status: %s", expectedStatus)
			return
		}

		t.Logf("Waiting for status %s, current: %s", expectedStatus, currentStatus)
		time.Sleep(pollInterval)
	}

	require.Fail(t, fmt.Sprintf("timeout waiting for environment status %s after %v", expectedStatus, timeout))
}

// getActiveTasks extracts the active_tasks field from an environment JSON object.
// Returns empty slice if the field doesn't exist or is nil.
func getActiveTasks(t testctx.T, env map[string]interface{}) []map[string]interface{} {
	t.Helper()

	value, ok := env["active_tasks"]
	if !ok || value == nil {
		return []map[string]interface{}{}
	}

	// Handle []interface{} from JSON unmarshaling
	if arr, ok := value.([]interface{}); ok {
		result := make([]map[string]interface{}, 0, len(arr))
		for i, v := range arr {
			task, ok := v.(map[string]interface{})
			require.True(t, ok, "active_tasks[%d] is not a map, got type %T", i, v)
			result = append(result, task)
		}
		return result
	}

	require.Fail(t, fmt.Sprintf("active_tasks is not an array, got type %T", value))
	return nil
}

// findTaskInActiveTasks searches for a task with the specified task type in the active tasks list.
// Returns the task_id if found, empty string otherwise.
func findTaskInActiveTasks(
	t testctx.T,
	activeTasks []map[string]interface{},
	taskType string,
) (taskID string, found bool) {
	t.Helper()

	for _, task := range activeTasks {
		if tt, ok := task["task_type"].(string); ok && tt == taskType {
			if tid, ok := task["task_id"].(string); ok {
				return tid, true
			}
		}
	}

	return "", false
}

// logTaskStatus queries and logs the current status of a task. Errors are logged but do not fail the test.
func logTaskStatus(t testctx.T, client *e2eclient.Client, ctx context.Context, label, taskID string) {
	t.Helper()
	if taskID == "" {
		return
	}
	taskResp, err := client.Task.Get(ctx, taskID)
	if err != nil {
		t.Logf("  %s task %s: failed to get status: %v", label, taskID, err)
		return
	}
	if taskResp.JSON == nil {
		t.Logf("  %s task %s: empty response", label, taskID)
		return
	}
	task, ok := taskResp.JSON["task"].(map[string]interface{})
	if !ok {
		t.Logf("  %s task %s: unexpected response format", label, taskID)
		return
	}
	taskStatus, _ := task["status"].(string)
	t.Logf("  %s task %s status: %s", label, taskID, taskStatus)
}
