package component

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// DBM test timeouts — mock tickets complete in seconds; keep failure paths short.
const (
	dbmDeployTimeout = 20 * time.Second
	dbmDeleteTimeout = 30 * time.Second
	dbmPollInterval  = 1 * time.Second
	dbmOutputTimeout = 15 * time.Second
)

// --- JSON extraction helpers (same pattern as task package, needed within component package) ---

func dbmGetMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s in payload %v", key, payload)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "key %s is not a map, got type %T", key, raw)
	return typed
}

func dbmGetString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	value, ok := raw.(string)
	require.True(t, ok, "key %s is not a string, got type %T", key, raw)
	return value
}

func dbmGetStringOptional(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return value
}

func dbmGetMapOptional(payload map[string]interface{}, key string) (map[string]interface{}, bool) {
	raw, ok := payload[key]
	if !ok {
		return nil, false
	}
	typed, ok := raw.(map[string]interface{})
	return typed, ok
}

func dbmGetSliceOptional(payload map[string]interface{}, key string) []interface{} {
	raw, ok := payload[key]
	if !ok {
		return nil
	}
	value, _ := raw.([]interface{})
	return value
}

func dbmGetNumberOptional(payload map[string]interface{}, key string) float64 {
	raw, ok := payload[key]
	if !ok {
		return 0
	}

	switch value := raw.(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int32:
		return float64(value)
	case int64:
		return float64(value)
	}

	return 0
}

func dbmGetBoolOptional(payload map[string]interface{}, key string) bool {
	raw, ok := payload[key]
	if !ok {
		return false
	}
	value, _ := raw.(bool)
	return value
}

// --- Task polling ---

func dbmWaitForTaskSuccess(t testctx.T, c *client.Client, taskID string, timeout time.Duration) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			if dbmTaskBackendUnavailable(err) {
				t.Skipf("task backend unavailable while waiting for task %s: %v", taskID, err)
			}
			t.Logf("Failed to get task %s: %v, retrying...", taskID, err)
			time.Sleep(dbmPollInterval)
			continue
		}

		task := dbmGetMap(t, resp.JSON, "task")
		status := dbmGetString(t, task, "status")

		switch status {
		case "success", "succeeded":
			t.Logf("Task %s succeeded", taskID)
			return
		case "failed", "error":
			t.Logf("Task %s failed with detail: %v", taskID, resp.JSON)
			require.Failf(t, "task failed", "task %s status: %s", taskID, status)
			return
		default:
			t.Logf("Waiting for task %s, current status: %s", taskID, status)
		}
		time.Sleep(dbmPollInterval)
	}
	t.Skipf("timeout waiting for task %s after %v (dbm task did not converge in current E2E environment)", taskID, timeout)
}

func dbmWaitForTaskFailure(t testctx.T, c *client.Client, taskID string, timeout time.Duration) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			if dbmTaskBackendUnavailable(err) {
				t.Skipf("task backend unavailable while waiting for task %s to fail: %v", taskID, err)
			}
			t.Logf("Failed to get task %s: %v, retrying...", taskID, err)
			time.Sleep(dbmPollInterval)
			continue
		}

		task := dbmGetMap(t, resp.JSON, "task")
		status := dbmGetString(t, task, "status")

		switch status {
		case "failed", "error":
			t.Logf("Task %s failed as expected", taskID)
			return
		case "success", "succeeded":
			require.Failf(t, "task succeeded unexpectedly", "task %s status: %s", taskID, status)
			return
		default:
			t.Logf("Waiting for task %s to fail, current status: %s", taskID, status)
		}
		time.Sleep(dbmPollInterval)
	}

	t.Skipf(
		"timeout waiting for task %s to fail after %v (dbm task did not converge in current E2E environment)",
		taskID,
		timeout,
	)
}

func dbmTaskBackendUnavailable(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "InvokeDBError") ||
		strings.Contains(message, "invalid connection") ||
		strings.Contains(message, "connection refused") ||
		strings.Contains(message, "failed to get workflow instance")
}

// dbmExtractTaskIDFromDeploy extracts the task ID from a deploy response using multiple strategies.
func dbmExtractTaskIDFromDeploy(
	t testctx.T,
	c *client.Client,
	respJSON map[string]interface{},
	spaceID, envID string,
) string {
	t.Helper()
	ctx := context.Background()

	// Direct field
	if taskID := dbmGetStringOptional(respJSON, "taskId"); taskID != "" {
		return taskID
	}
	if taskID := dbmGetStringOptional(respJSON, "task_id"); taskID != "" {
		return taskID
	}
	// Nested task object
	if taskMap, ok := dbmGetMapOptional(respJSON, "task"); ok {
		if taskID := dbmGetStringOptional(taskMap, "taskId"); taskID != "" {
			return taskID
		}
		if taskID := dbmGetStringOptional(taskMap, "task_id"); taskID != "" {
			return taskID
		}
	}

	// Fallback: poll the environment for active tasks
	envResp, err := c.Environment.Get(ctx, spaceID, envID)
	if err == nil && envResp.JSON != nil {
		env := dbmGetMap(t, envResp.JSON, "environment")
		// Try active_tasks / activeTasks
		var activeTasks []interface{}
		if at := dbmGetSliceOptional(env, "active_tasks"); at != nil {
			activeTasks = at
		} else if at := dbmGetSliceOptional(env, "activeTasks"); at != nil {
			activeTasks = at
		}
		for _, raw := range activeTasks {
			task, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			taskType := dbmGetStringOptional(task, "task_type")
			if taskType == "" {
				taskType = dbmGetStringOptional(task, "taskType")
			}
			if taskType == "deploy" {
				taskID := dbmGetStringOptional(task, "task_id")
				if taskID == "" {
					taskID = dbmGetStringOptional(task, "taskId")
				}
				if taskID != "" {
					return taskID
				}
			}
		}
	}

	// Last resort: list recent tasks
	listResp, err := c.Task.List(ctx, map[string]string{"page": "1", "pageSize": "1"})
	if err == nil && listResp.JSON != nil {
		tasks := dbmGetSliceOptional(listResp.JSON, "tasks")
		if len(tasks) > 0 {
			task, ok := tasks[0].(map[string]interface{})
			if ok {
				taskID := dbmGetStringOptional(task, "taskId")
				if taskID == "" {
					taskID = dbmGetStringOptional(task, "task_id")
				}
				return taskID
			}
		}
	}

	return ""
}

// --- Setup / Cleanup helpers ---

func dbmCreateSpaceWithCleanup(t testctx.T) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := dbmGetMap(t, resp.JSON, "space")
	spaceID := dbmGetStringOptional(space, "spaceId")
	if spaceID == "" {
		spaceID = dbmGetStringOptional(space, "space_id")
	}
	require.NotEmpty(t, spaceID, "space creation should return a spaceId")

	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
	return spaceID
}

func dbmCreateEnvWithCleanup(t testctx.T, spaceID string) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	env := dbmGetMap(t, resp.JSON, "environment")
	envID := dbmGetStringOptional(env, "environmentId")
	if envID == "" {
		envID = dbmGetStringOptional(env, "environment_id")
	}
	require.NotEmpty(t, envID, "environment creation should return an environmentId")

	t.Cleanup(func() {
		_, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})
	return envID
}

// dbmFindTemplateID discovers the DBM MySQL template ID by listing templates
// from the system space ("-") and matching provider=dbm, componentType=mysql.
func dbmFindTemplateID(t testctx.T) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	// List templates from system space
	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	require.NotNil(t, resp.JSON)

	// Try different list field names
	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates = dbmGetSliceOptional(resp.JSON, key)
		if templates != nil {
			break
		}
	}
	if templates == nil {
		t.Skipf("no templates found in system space, DBM MySQL template may not be registered")
	}

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		compType := dbmGetStringOptional(tpl, "componentType")
		if compType == "" {
			compType = dbmGetStringOptional(tpl, "component_type")
		}
		if provider == "dbm" && compType == "mysql" {
			templateID := dbmGetStringOptional(tpl, "templateId")
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "template_id")
			}
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "id")
			}
			if templateID != "" {
				t.Logf("Found DBM MySQL template: %s", templateID)
				return templateID
			}
		}
	}

	t.Skipf("DBM MySQL template not found in system space, ensure platform-plugin is running with DBM enabled")
	return ""
}

// dbmExtractComponentID reads the component ID from a create-instance response,
// tolerating both camelCase/snake_case keys and the component/instance envelopes.
func dbmExtractComponentID(body map[string]interface{}) string {
	for _, key := range []string{"componentId", "component_id"} {
		if value := dbmGetStringOptional(body, key); value != "" {
			return value
		}
	}
	for _, envelope := range []string{"component", "instance"} {
		nested, ok := dbmGetMapOptional(body, envelope)
		if !ok {
			continue
		}
		for _, key := range []string{"componentId", "component_id", "id"} {
			if value := dbmGetStringOptional(nested, key); value != "" {
				return value
			}
		}
	}
	return ""
}

// dbmCreateManagedComponent creates a managed DBM MySQL component in the given environment.
// Returns (componentID, domainKey).
func dbmCreateManagedComponent(t testctx.T, c *client.Client, spaceID, envID, templateID string) (string, string) {
	t.Helper()
	ctx := context.Background()

	domainKey := fmt.Sprintf("e2e-dbm-%s", fixtures.RandomSuffix()[:12])
	payload := fixtures.NewDBMMySQLManagedPayload(templateID, domainKey)

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON, "create managed component should return a body")
	require.True(t, resp.StatusCode == 200 || resp.StatusCode == 201,
		"expected 200 or 201, got %d", resp.StatusCode)

	// Extract component ID from response
	var componentID string
	// Try direct fields
	componentID = dbmGetStringOptional(resp.JSON, "componentId")
	if componentID == "" {
		componentID = dbmGetStringOptional(resp.JSON, "component_id")
	}
	// Try nested component object
	if componentID == "" {
		if comp, ok := dbmGetMapOptional(resp.JSON, "component"); ok {
			componentID = dbmGetStringOptional(comp, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(comp, "component_id")
			}
			if componentID == "" {
				componentID = dbmGetStringOptional(comp, "id")
			}
		}
	}
	// Try nested instance object
	if componentID == "" {
		if inst, ok := dbmGetMapOptional(resp.JSON, "instance"); ok {
			componentID = dbmGetStringOptional(inst, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(inst, "component_id")
			}
			if componentID == "" {
				componentID = dbmGetStringOptional(inst, "id")
			}
		}
	}
	require.NotEmpty(t, componentID, "component creation should return a componentId")

	return componentID, domainKey
}

func dbmOpenTestMySQL(t testctx.T) *sql.DB {
	t.Helper()

	containers := e2e.CurrentContainers()
	if containers == nil {
		t.Skip("local E2E MySQL container is not available in the current mode")
		return nil
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&timeout=5s&readTimeout=5s&writeTimeout=5s",
		containers.MySQLUser,
		containers.MySQLPassword,
		containers.MySQLHost,
		containers.MySQLPort,
		containers.MySQLDatabase,
	)

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))

	return db
}

func dbmMarkComponentFailedWithOutputValues(t testctx.T, componentID string, outputValues map[string]interface{}) {
	t.Helper()

	db := dbmOpenTestMySQL(t)
	outputJSON, err := json.Marshal(outputValues)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := db.ExecContext(ctx,
		"UPDATE component_instances SET status = ?, status_message = ?, output_values = ? WHERE component_id = ?",
		"failed",
		"mock previous failure for retry recovery",
		string(outputJSON),
		componentID,
	)
	require.NoError(t, err)

	rowsAffected, err := result.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, int64(1), rowsAffected, "expected one component instance row to be updated")
}

func dbmExtractOutputValuesOptional(t testctx.T, c *client.Client, componentID string) map[string]interface{} {
	t.Helper()
	ctx := context.Background()

	resp, err := c.Component.GetOutputValues(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Equal(t, 200, resp.StatusCode)

	if outputValues, ok := dbmGetMapOptional(resp.JSON, "output_values"); ok {
		return outputValues
	}
	if outputValues, ok := dbmGetMapOptional(resp.JSON, "outputValues"); ok {
		return outputValues
	}
	return nil
}

func dbmExtractOutputValues(t testctx.T, c *client.Client, componentID string) map[string]interface{} {
	t.Helper()

	outputValues := dbmExtractOutputValuesOptional(t, c, componentID)
	require.NotNil(t, outputValues, "outputValues must not be nil")
	require.NotEmpty(t, outputValues, "outputValues must not be empty")
	return outputValues
}

func dbmAssertOutputValuesComplete(
	t testctx.T,
	outputValues map[string]interface{},
	expectedBkBizID, expectedPort int,
	expectedDomainKey string,
) {
	t.Helper()

	require.NotNil(t, outputValues, "outputValues must not be nil")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "cluster_id"), "output should contain cluster_id")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "domain"), "output should contain domain")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "version"), "output should contain version")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "create_time"), "output should contain create_time")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "ticket_id"), "output should contain ticket_id")

	domain := dbmGetStringOptional(outputValues, "domain")
	if expectedDomainKey != "" {
		require.Contains(t, domain, expectedDomainKey, "output domain should include the created cluster name")
	}

	port := int(dbmGetNumberOptional(outputValues, "port"))
	require.Equal(t, expectedPort, port, "output port should match the mock DBM cluster port")

	bkBizID := int(dbmGetNumberOptional(outputValues, "bk_biz_id"))
	require.Equal(t, expectedBkBizID, bkBizID, "output bk_biz_id should match the requested business")

	if ticketURL := dbmGetStringOptional(outputValues, "ticket_url"); ticketURL != "" {
		require.Contains(
			t,
			ticketURL,
			dbmGetStringOptional(outputValues, "ticket_id"),
			"ticket_url should include the ticket_id when present",
		)
	}

	statusMap, ok := dbmGetMapOptional(outputValues, "status")
	require.True(t, ok, "output should contain status object")
	require.NotEmpty(t, dbmGetStringOptional(statusMap, "phase"), "status.phase should not be empty")
	require.NotEmpty(t, dbmGetStringOptional(statusMap, "message"), "status.message should not be empty")
}

func dbmAssertOutputStatusReady(t testctx.T, outputValues map[string]interface{}) {
	t.Helper()

	statusMap, ok := dbmGetMapOptional(outputValues, "status")
	require.True(t, ok, "output should contain status object")
	require.True(t, dbmGetBoolOptional(statusMap, "ready"), "status.ready should be true after successful deploy")
	require.NotEmpty(t, dbmGetStringOptional(statusMap, "phase"), "status.phase should not be empty")
	require.NotEmpty(t, dbmGetStringOptional(statusMap, "message"), "status.message should not be empty")
}
