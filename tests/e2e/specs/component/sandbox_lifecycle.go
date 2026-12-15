// Package component provides package functionality.
package component

import (
	"context"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

func stringField(t testctx.T, data map[string]any, keys ...string) string {
	t.Helper()
	for _, key := range keys {
		if value, ok := data[key].(string); ok && value != "" {
			return value
		}
	}
	require.Failf(t, "缺少字符串字段", "keys=%v data=%v", keys, data)
	return ""
}

func environmentTask(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID string) string {
	t.Helper()
	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	return stringField(t, resp.JSON, "taskId", "task_id", "deleteTaskId", "delete_task_id")
}

func waitTask(t testctx.T, c *client.Client, ctx context.Context, id, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(150 * time.Second)
	var last map[string]any
	for time.Now().Before(deadline) {
		resp, err := c.Task.GetWithSteps(ctx, id)
		require.NoError(t, err)
		last = nested(t, resp.JSON, "task")
		status := strings.ToLower(stringField(t, last, "status"))
		if status == want {
			return resp.JSON
		}
		switch status {
		case "failed", "success", "succeeded", "completed", "cancelled":
			require.Failf(t, "任务进入非预期终态", "want=%s task=%v", want, last)
		}
		time.Sleep(time.Second)
	}
	require.Failf(t, "任务等待超时", "want=%s task=%v", want, last)
	return nil
}

func assertTaskStep(t testctx.T, detail map[string]any, componentID, action, status string) {
	t.Helper()
	steps, ok := detail["steps"].([]any)
	require.True(t, ok, "任务详情必须包含真实步骤: %v", detail)
	require.Len(t, steps, 1, "本场景应执行一个实际沙箱组件步骤")
	step, ok := steps[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, action, step["action"])
	require.Equal(t, status, step["status"])
	require.Equal(t, componentID, nested(t, step, "target")["id"])
}

func waitEnvironment(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID, want string) {
	t.Helper()
	for i := 0; i < 30; i++ {
		resp, err := c.Environment.Get(ctx, spaceID, envID)
		require.NoError(t, err)
		env := nested(t, resp.JSON, "environment")
		if env["status"] == want {
			return
		}
		time.Sleep(time.Second)
	}
	require.Fail(t, "环境未收敛到 "+want)
}

// TestSandboxEnvironmentDeployFailureRetryDelete 完整经过 environment-server 与 task-server，
// 验证真实空间业务上下文、失败输出落库、重新部署续跑和删除 Get 轮询。
func TestSandboxEnvironmentDeployFailureRetryDelete(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	c, ctx := e2e.NewClient(), context.Background()
	spacePayload := fixtures.NewSpacePayload()
	spacePayload["bkBizId"] = 2001234
	spaceResp, err := c.Space.Create(ctx, spacePayload)
	require.NoError(t, err)
	spaceID := stringField(t, nested(t, spaceResp.JSON, "space"), "spaceId", "space_id")
	t.Cleanup(func() { _, _ = c.Space.Delete(context.Background(), spaceID, true) })
	envResp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	envID := stringField(t, nested(t, envResp.JSON, "environment"), "environmentId", "environment_id")
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(context.Background(), spaceID, envID, true) })
	templates, err := c.Component.ListTemplates(ctx, "-", 1, 200)
	require.NoError(t, err)
	var templateID string
	for _, raw := range templates.JSON["templates"].([]any) {
		tpl := raw.(map[string]any)
		if tpl["provider"] == "system" && tpl["componentType"] == "sandbox" {
			templateID = stringField(t, tpl, "templateId", "template_id", "id")
			break
		}
	}
	require.NotEmpty(t, templateID)
	// 只使用业务配置，刻意不传 bkenv_*、business_id、bk_biz_id 和 created_by。
	config := sandboxConfig(1)
	delete(config, "provider")
	delete(config, "component_type")
	delete(config, "instance_type")
	payload := fixtures.NewCanvasComponentSpecWithConfig(templateID, "sandbox_dag", config)
	payload["name"], payload["instanceType"], payload["provider"] = "sandbox_dag", "managed", "system"
	_, err = c.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload([]map[string]any{payload}))
	require.NoError(t, err)
	listed, err := c.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	components, ok := listed.JSON["instances"].([]any)
	require.True(t, ok, "环境组件列表应含 instances: %v", listed.JSON)
	require.Len(t, components, 1)
	componentID := stringField(t, components[0].(map[string]any), "componentId", "component_id", "id")

	m.SetSOPSFailure(true)
	failedTask := environmentTask(t, c, ctx, spaceID, envID)
	failedDetail := waitTask(t, c, ctx, failedTask, "failed")
	assertTaskStep(t, failedDetail, componentID, "create", "failed")
	waitEnvironment(t, c, ctx, spaceID, envID, "failed")
	failed, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	instance := nested(t, failed.JSON, "instance")
	require.Equal(t, "failed", instance["status"])
	output := nested(t, instance, "outputValues")
	hosts := output["hosts"].([]any)
	require.Len(t, hosts, 1)
	host := hosts[0].(map[string]any)
	require.Equal(t, "failed", host["agent_status"])
	require.True(t, strings.HasPrefix(stringField(t, host, "name"), "sbx-sandbox-dag-"), "实例名应包含组件可读名称前缀")
	knownTask := host["task_id"]
	require.NotEmpty(t, knownTask)
	ips := []string{stringField(t, host, "ip")}
	i, p, a, n := m.Counts()
	require.Equal(t, []int{1, 1, 1, 1}, []int{i, p, a, n}, "失败应保留外部资源")
	for _, call := range m.Calls()[start:] {
		if call.Action == "sops.create_task" {
			require.Equal(t, "2001234", call.Constants["${bk_biz_id}"])
			require.Equal(t, "2001234", call.Constants["${biz_cc_id}"])
			require.Equal(t, instance["createdBy"], call.Operator, "操作人必须来自真实组件创建上下文")
		}
	}

	m.SetSOPSFailure(false)
	retryTask := environmentTask(t, c, ctx, spaceID, envID)
	require.NotEqual(t, failedTask, retryTask, "重新部署生成新平台任务")
	recoveredDetail := waitTask(t, c, ctx, retryTask, "success")
	assertTaskStep(t, recoveredDetail, componentID, "create", "success")
	waitEnvironment(t, c, ctx, spaceID, envID, "running")
	recovered, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	recoveredOutput := nested(t, nested(t, recovered.JSON, "instance"), "outputValues")
	status := nested(t, recoveredOutput, "status")
	assertDelivered(t, map[string]any{"success": status["ready"], "componentReady": status["ready"],
		"componentPhase": status["phase"], "output": recoveredOutput}, 1)
	recoveredHost := recoveredOutput["hosts"].([]any)[0].(map[string]any)
	require.Equal(t, knownTask, recoveredHost["task_id"], "失败任务重新部署时在原标准运维任务上重试")
	require.Equal(t, 1, countCalls(m.Calls()[start:], "cmdb.add"))
	require.Equal(t, 1, countCalls(m.Calls()[start:], "sops.create_task"))
	require.Equal(t, 4, countCalls(m.Calls()[start:], "sops.operate_node"))

	_, err = c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	deleteTask := environmentTask(t, c, ctx, spaceID, envID)
	deletedDetail := waitTask(t, c, ctx, deleteTask, "success")
	assertTaskStep(t, deletedDetail, componentID, "delete", "success")
	waitEnvironment(t, c, ctx, spaceID, envID, "running")
	_, err = c.Component.GetInstance(ctx, componentID)
	require.Error(t, err, "外部回收完成后才删除组件行")
	for _, ip := range ips {
		assertRecycleOrder(t, m.Calls()[start:], ip)
	}
	i, p, a, n = m.Counts()
	require.Equal(t, []int{0, 0, 0, 0}, []int{i, p, a, n})
}
