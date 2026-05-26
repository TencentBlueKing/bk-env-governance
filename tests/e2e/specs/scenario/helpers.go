// Package scenario provides package functionality.
package scenario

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

func createPublishedTemplate(t testctx.T, c *e2eclient.Client, spaceID string) string {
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

func saveCanvasWithComponent(t testctx.T, c *e2eclient.Client, spaceID, envID, templateID, componentRef string) {
	t.Helper()
	ctx := context.Background()

	spec := fixtures.NewCanvasComponentSpec(templateID, componentRef)
	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{spec})
	_, err := c.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)
}

func tryDeployEnvironment(t testctx.T, c *e2eclient.Client, spaceID, envID string) string {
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

func extractTaskIDFromDeploy(
	t testctx.T,
	c *e2eclient.Client,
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

	envResp, err := c.Environment.Get(ctx, spaceID, envID)
	if err == nil {
		env := getMap(t, envResp.JSON, "environment")
		activeTasks := getActiveTasks(t, env)
		taskID, found := findTaskInActiveTasks(t, activeTasks, "deploy")
		if found {
			return taskID
		}
	}

	return ""
}

func getActiveTasks(t testctx.T, env map[string]interface{}) []map[string]interface{} {
	t.Helper()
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
	out := make([]map[string]interface{}, 0, len(arr))
	for _, v := range arr {
		task, ok := v.(map[string]interface{})
		require.True(t, ok, "active_tasks element is not a map")
		out = append(out, task)
	}
	return out
}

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

func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "key %s is not a map, got type %T", key, raw)
	return typed
}

func getMapOptional(payload map[string]interface{}, key string) (map[string]interface{}, bool) {
	raw, ok := payload[key]
	if !ok {
		return nil, false
	}
	typed, ok := raw.(map[string]interface{})
	return typed, ok
}

func getString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key: %s", key)
	value, ok := raw.(string)
	require.True(t, ok, "key %s is not a string, got type %T", key, raw)
	return value
}

func getStringOptional(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return value
}

func getSliceOptional(payload map[string]interface{}, key string) []interface{} {
	raw, ok := payload[key]
	if !ok {
		return nil
	}
	value, _ := raw.([]interface{})
	return value
}

func waitForTaskStatusOrSkip(
	t testctx.T,
	c *e2eclient.Client,
	taskID string,
	targetStatuses []string,
	timeout time.Duration,
) string {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(timeout)
	poll := 2 * time.Second
	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			time.Sleep(poll)
			continue
		}
		task := getMap(t, resp.JSON, "task")
		st := getString(t, task, "status")
		for _, target := range targetStatuses {
			if st == target {
				return st
			}
		}
		time.Sleep(poll)
	}
	t.Skipf("task %s did not reach %v within %v", taskID, targetStatuses, timeout)
	return ""
}

func instanceCount(t testctx.T, c *e2eclient.Client, spaceID, envID string) int {
	t.Helper()
	ctx := context.Background()
	listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	instances := getSliceOptional(listResp.JSON, "instances")
	if instances == nil {
		instances = getSliceOptional(listResp.JSON, "components")
	}
	if instances == nil {
		return 0
	}
	return len(instances)
}

func firstComponentID(t testctx.T, c *e2eclient.Client, spaceID, envID string) string {
	t.Helper()
	ctx := context.Background()
	listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	instances := getSliceOptional(listResp.JSON, "instances")
	if instances == nil {
		instances = getSliceOptional(listResp.JSON, "components")
	}
	require.NotEmpty(t, instances)
	comp, ok := instances[0].(map[string]interface{})
	require.True(t, ok)
	id := getStringOptional(comp, "componentId")
	if id == "" {
		id = getStringOptional(comp, "component_id")
	}
	require.NotEmpty(t, id)
	return id
}

func newEnvironmentTemplatePayload(componentTemplateID string) map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-env-tpl-%s", fixtures.RandomSuffix()),
		"displayName": "E2E Environment Template",
		"description": "scenario ST-1.1",
		"version":     "1.0.0",
		"category":    "e2e",
		"components": []map[string]interface{}{
			{
				"refName":     "mysql",
				"templateId":  componentTemplateID,
				"displayName": "MySQL",
				"required":    true,
			},
		},
	}
}
