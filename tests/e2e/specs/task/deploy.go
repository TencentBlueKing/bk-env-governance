// Package task provides package functionality.
package task

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestTask_EnvironmentDeploy_SingleComponent tests the end-to-end flow:
// Space -> Environment -> SaveCanvas(component) -> Deploy -> Task created -> Task executes.
func TestTask_EnvironmentDeploy_SingleComponent(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup: Space -> Environment -> Published Template -> SaveCanvas
	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	saveCanvasWithComponent(t, client, spaceID, envID, templateID, "mysql")

	// Deploy the environment (skip if infrastructure not available)
	taskID := tryDeployEnvironment(t, client, spaceID, envID)

	t.Logf("Deploy triggered, task ID: %s", taskID)

	// Wait for the task to leave pending state (running, succeeded, or failed are all valid outcomes)
	finalStatus := waitForTaskStatus(t, client, taskID,
		[]string{"running", "succeeded", "completed", "failed"},
		60*time.Second,
	)
	t.Logf("Task %s reached status: %s", taskID, finalStatus)

	// Verify the task exists and has expected fields
	getResp, err := client.Task.Get(ctx, taskID)
	require.NoError(t, err)
	task := getMap(t, getResp.JSON, "task")
	gotTaskID := getStringAny(t, task, "taskId", "task_id")
	assert.Equal(t, taskID, gotTaskID)
}

// TestTask_EnvironmentDeploy_TaskSteps verifies that a deploy task contains component steps.
func TestTask_EnvironmentDeploy_TaskSteps(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup
	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Save canvas with two components
	spec1 := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	spec2 := fixtures.NewCanvasComponentSpec(templateID, "redis")
	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{spec1, spec2})
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)

	// Deploy (skip if infrastructure not available)
	taskID := tryDeployEnvironment(t, client, spaceID, envID)

	// Wait for the task to start executing
	waitForTaskStatus(t, client, taskID,
		[]string{"running", "succeeded", "completed", "failed"},
		60*time.Second,
	)

	// Check task steps
	stepsResp, err := client.Task.GetWithSteps(ctx, taskID)
	require.NoError(t, err)
	require.NotNil(t, stepsResp.JSON)

	task := getMap(t, stepsResp.JSON, "task")
	t.Logf("Task status: %s", getStringAny(t, task, "status"))

	steps := getSliceOptional(stepsResp.JSON, "steps")
	require.NotEmpty(t, steps, "GetTask(include_steps=true) should return steps at response top level for started tasks")
	firstStep, ok := steps[0].(map[string]interface{})
	require.True(t, ok, "invalid step payload")
	assert.NotEmpty(t, getStringAny(t, firstStep, "stepId", "step_id"))
	assert.Equal(t, taskID, getStringAny(t, firstStep, "taskId", "task_id"))
	assert.NotEmpty(t, getStringAny(t, firstStep, "status"))
	inputParams, hasInputParams := getMapOptional(firstStep, "inputParams")
	assert.True(t, hasInputParams, "started task step should expose inputParams")
	assert.NotEmpty(t, inputParams)
	_, hasError := getMapOptional(firstStep, "error")
	assert.False(t, hasError, "successful step should not expose error payload")
	t.Logf("Task has %d steps", len(steps))
}

// TestTask_Start_InvokesPlugin 验证：Task 执行时能成功调用 Plugin。
// 创建带组件步骤的任务并 Start，任务运行时 task-server 会通过 plugin client 调用 plugin-server 的 ExecuteAction。
// 若 Start 成功且任务离开 init 进入 running/scheduled 或终态，则说明 task -> plugin 调用链路已打通。
func TestTask_Start_InvokesPlugin(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, taskID := createTaskWithSteps(t)

	// Start 后 workflow 执行，每个 component_instance 步骤会调用 plugin.ExecuteComponent
	startResp, err := client.Task.Start(ctx, taskID)
	require.NoError(t, err, "task start 不应失败（若 plugin 不可用或连接失败会在此报错）")
	require.NotNil(t, startResp.JSON)

	// 轮询：任务应离开 init，进入 running/scheduled 或终态（说明已开始执行并调用 plugin）
	deadline := time.Now().Add(30 * time.Second)
	var status string
	for time.Now().Before(deadline) {
		getResp, err := client.Task.Get(ctx, taskID)
		require.NoError(t, err)
		task := getMap(t, getResp.JSON, "task")
		status = getStringAny(t, task, "status")
		if status != "init" {
			break
		}
		time.Sleep(1 * time.Second)
	}

	require.NotEqualf(t, "init", status,
		"Start 后任务应离开 init，进入执行中或终态，表示 task 已调用 plugin；当前仍为 init 可能 plugin 未就绪或调用失败")
	assert.Contains(
		t,
		[]string{"running", "scheduled", "succeeded", "completed", "failed", "blocking", "paused", "pausing"},
		status,
		"任务状态应在执行中或终态之一")
	t.Logf("Task %s status=%s（task->plugin 调用正常）", taskID, status)
}

// TestTask_PluginList verifies the plugin list API is accessible.
func TestTask_PluginList(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Plugin.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	plugins := getPlugins(t, resp.JSON)
	t.Logf("Available plugins: %d", len(plugins))
}

// TestTask_PluginExecute_HealthCheck verifies direct plugin execution with a health_check action.
func TestTask_PluginExecute_HealthCheck(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// First check if any plugins are available
	listResp, err := client.Plugin.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	plugins := getPlugins(t, listResp.JSON)
	if len(plugins) == 0 {
		t.Skip("no plugins available, skipping execute test")
	}

	// Get the first plugin's name
	plugin, ok := plugins[0].(map[string]interface{})
	require.True(t, ok, "invalid plugin payload")
	pluginName := getStringAny(t, plugin, "name", "plugin_name", "pluginName")
	require.NotEmpty(t, pluginName)
	pluginID := getStringAny(t, plugin, "id", "plugin_id", "pluginId")

	// Log instance details for diagnostics
	if pluginID != "" {
		instResp, instErr := client.Plugin.ListInstances(ctx, pluginID)
		if instErr == nil && instResp != nil && instResp.JSON != nil {
			t.Logf("Plugin instances: %v", instResp.JSON)
		}
	}

	// Use health_check action: it doesn't require external BCS connections and is safe in e2e environments
	action := "health_check"

	t.Logf("Executing plugin %s with action %s", pluginName, action)

	// Execute plugin
	resp, err := client.Plugin.Execute(ctx, map[string]interface{}{
		"pluginService": pluginName,
		"action":        action,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// TestTask_EnvironmentDeploy_EmptyCanvas tests deploying an environment with no components.
func TestTask_EnvironmentDeploy_EmptyCanvas(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	// Save empty canvas
	payload := fixtures.NewEmptyCanvasPayload()
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)

	// Deploy - may succeed with a no-op task or may return an error
	resp, err := client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Logf("Deploy with empty canvas returned error (expected): %v", err)
		return
	}

	require.NotNil(t, resp.JSON)
	t.Logf("Deploy with empty canvas succeeded, response: %v", resp.JSON)
}

// TestTask_EnvironmentDeploy_WithDependencies tests deployment of components with dependency relationships.
func TestTask_EnvironmentDeploy_WithDependencies(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Save canvas: mysql <- app (app depends on mysql)
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	appSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "app", []map[string]interface{}{
		fixtures.NewCanvasDependency("mysql", true),
	})
	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{mysqlSpec, appSpec})
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)

	// Deploy (skip if infrastructure not available)
	taskID := tryDeployEnvironment(t, client, spaceID, envID)

	t.Logf("Deploy with dependencies triggered, task ID: %s", taskID)

	// Wait for the task to progress
	finalStatus := waitForTaskStatus(t, client, taskID,
		[]string{"running", "succeeded", "completed", "failed"},
		60*time.Second,
	)
	t.Logf("Task %s reached status: %s", taskID, finalStatus)
}
