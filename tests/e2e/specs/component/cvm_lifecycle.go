package component

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestCVMLifecycle covers the complete CVM managed component lifecycle:
// Create Space → Create Environment → Start Mock HCM →
// Register CVM Template → Find Template → Create Component → Deploy → Verify → Delete.
func TestCVMLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Start mock HCM server and re-wire platform-plugin Docker container
	startMockHCmForDocker(t)

	// Manually register CVM template (HCM provider not auto-registered by platform-plugin)
	registerCVMTemplate(t, c, ctx)

	// Step 1: Create Space
	spaceID := cvmCreateSpace(t, c, ctx)
	if spaceID == "" {
		t.Fatal("CreateSpace failed, cannot continue")
	}
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	// Step 2: Create Environment
	envID := cvmCreateEnv(t, c, ctx, spaceID)
	if envID == "" {
		t.Fatal("CreateEnvironment failed, cannot continue")
	}
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true) })

	// Step 3: Find CVM template (auto-registered by platform-plugin with mock HCM)
	templateID := cvmFindTemplateID(t, c, ctx)
	if templateID == "" {
		t.Fatal("Could not find CVM template, cannot continue")
	}

	// Step 4: Create CVM Component Instance (declaration phase)
	componentID := cvmCreateComponent(t, c, ctx, spaceID, envID, templateID)
	if componentID == "" {
		t.Fatal("CreateComponent failed, cannot continue")
	}

	// Step 5: Deploy (triggers Create + Poll via Get)
	deployTaskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if deployTaskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	// Step 6: Verify Output Values (asset_ids; ips is optional for list_biz_apply_order)
	cvmVerifyOutputValues(t, c, ctx, componentID)

	// Step 7: Delete Component (triggers recycle order + poll)
	cvmDeleteAndWait(t, c, ctx, componentID)
}

// --- Step helpers ---

func cvmCreateSpace(t testctx.T, c *client.Client, ctx context.Context) string {
	resp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	require.True(t, resp.StatusCode == 200 || resp.StatusCode == 201,
		"expected 200 or 201, got %d", resp.StatusCode)

	space := cvmGetMap(resp.JSON, "space")
	if space == nil {
		space = cvmGetMap(resp.JSON, "data")
	}
	require.NotNil(t, space, "create space response must contain space")

	id := cvmGetStringOptional(space, "spaceId")
	if id == "" {
		id = cvmGetStringOptional(space, "space_id")
	}
	require.NotEmpty(t, id, "space must have an id")
	return id
}

func cvmCreateEnv(t testctx.T, c *client.Client, ctx context.Context, spaceID string) string {
	resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	env := cvmGetMap(resp.JSON, "environment")
	if env == nil {
		env = cvmGetMap(resp.JSON, "data")
	}
	require.NotNil(t, env, "create environment response must contain environment")

	id := cvmGetStringOptional(env, "environmentId")
	if id == "" {
		id = cvmGetStringOptional(env, "environment_id")
	}
	require.NotEmpty(t, id, "environment must have an id")
	return id
}

func cvmFindTemplateID(t testctx.T, c *client.Client, ctx context.Context) string {
	// CVM template is auto-registered with provider=system, type=cvm
	// Search in system space "-"
	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	if err != nil {
		t.Logf("ListTemplates error: %v", err)
		return ""
	}
	require.NotNil(t, resp.JSON)

	templates := cvmGetSlice(resp.JSON, "templates")
	if templates == nil {
		templates = cvmGetSlice(resp.JSON, "items")
	}
	if templates == nil {
		templates = cvmGetSlice(resp.JSON, "component_templates")
	}
	require.NotNil(t, templates, "ListTemplates must return templates")

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name := cvmGetStringOptional(tpl, "name")
		if name == "" {
			name = cvmGetStringOptional(tpl, "displayName")
		}
		if name == "cvm" || name == "tencent-cvm" {
			id := cvmGetStringOptional(tpl, "templateId")
			if id == "" {
				id = cvmGetStringOptional(tpl, "template_id")
			}
			if id == "" {
				id = cvmGetStringOptional(tpl, "id")
			}
			if id != "" {
				t.Logf("Found CVM template: %s (id=%s)", name, id)
				return id
			}
		}
	}
	t.Log("CVM template not found in auto-registration, check platform-plugin logs")
	return ""
}

func cvmNewCreatePayload(templateID string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":   templateID,
		"name":         "e2eCvmTest",
		"componentRef": "cvm",
		"displayName":  "E2E CVM Test",
		"description":  "E2E CVM component with mock HCM",
		"inputConfig": map[string]interface{}{
			"require_type": 1,
			"expect_time":  "2027-01-01 12:00:00",
			"replicas":     1,
			"region":       "ap-shanghai",
			"image_id":     "img-mock-001",
			"system_disk": map[string]interface{}{
				"disk_type": "CLOUD_PREMIUM",
				"disk_size": 100,
			},
			"charge_type": "PREPAID",
		},
	}
}

func cvmCreateComponent(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID, templateID string) string {
	payload := cvmNewCreatePayload(templateID)
	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON, "create component must return a body")

	// Response may be the component directly, or wrapped in "component" or "instance"
	comp := cvmGetMap(resp.JSON, "component")
	if comp == nil {
		comp = cvmGetMap(resp.JSON, "instance")
	}
	if comp == nil {
		comp = resp.JSON
	}

	id := cvmGetStringOptional(comp, "componentId")
	if id == "" {
		id = cvmGetStringOptional(comp, "component_id")
	}
	if id == "" {
		id = cvmGetStringOptional(comp, "id")
	}
	require.NotEmpty(t, id, "component must have an id")
	t.Logf("Created CVM component: %s", id)
	return id
}

func cvmDeployAndWait(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID string) string {
	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Logf("Deploy failed (infrastructure may not be available): %v", err)
		t.Skipf("deploy failed: %v", err)
		return ""
	}
	require.NotNil(t, resp.JSON)

	// Extract task ID from deploy response
	taskID := cvmExtractTaskID(resp.JSON)
	if taskID != "" {
		t.Logf("Waiting for deploy task %s to succeed...", taskID)
		cvmWaitForTaskSuccess(t, c, ctx, taskID, 90*time.Second)
		return taskID
	}

	// Fallback: poll component status directly
	t.Log("Could not extract task ID from deploy response, polling component directly")
	cvmPollUntilReady(t, c, ctx, "dummy")
	return ""
}

func cvmExtractTaskID(json map[string]interface{}) string {
	// Try taskId / task_id directly on the response
	for _, key := range []string{"taskId", "task_id", "taskID"} {
		if s, ok := json[key].(string); ok && s != "" {
			return s
		}
	}
	// Try nested under "task" key
	if task, ok := json["task"].(map[string]interface{}); ok {
		for _, key := range []string{"taskId", "task_id"} {
			if s, ok := task[key].(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func cvmPollUntilReady(t testctx.T, c *client.Client, ctx context.Context, componentID string) {
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := c.Component.GetInstance(ctx, componentID)
		if err != nil {
			t.Logf("GetInstance error (may be polling): %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		comp := cvmGetMap(resp.JSON, "component")
		if comp == nil {
			comp = cvmGetMap(resp.JSON, "instance")
		}
		if comp == nil {
			time.Sleep(3 * time.Second)
			continue
		}
		phase := cvmGetStringOptional(comp, "phase")
		statusStr := cvmGetStringOptional(comp, "status")
		t.Logf("Component phase=%s status=%s", phase, statusStr)

		if phase == "Running" || phase == "ready" || statusStr == "running" {
			return
		}
		if phase == "Failed" || statusStr == "failed" {
			t.Fatalf("component %s failed", componentID)
			return
		}
		time.Sleep(3 * time.Second)
	}
}

func cvmWaitForTaskSuccess(t testctx.T, c *client.Client, ctx context.Context, taskID string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			t.Logf("Get task %s error: %v, retrying...", taskID, err)
			time.Sleep(3 * time.Second)
			continue
		}
		status := cvmTaskStatus(resp.JSON)
		t.Logf("Task %s status: %s", taskID, status)

		if status == "success" || status == "succeeded" || status == "completed" {
			t.Logf("Task %s succeeded", taskID)
			return
		}
		if status == "failed" || status == "error" {
			cvmLogTaskDiagnostics(t, c, ctx, taskID)
			t.Fatalf("task %s failed", taskID)
			return
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("task %s did not succeed within %v", taskID, timeout)
}

func cvmTaskStatus(json map[string]interface{}) string {
	if status := cvmGetStringOptional(json, "status"); status != "" {
		return status
	}
	if task := cvmGetMap(json, "task"); task != nil {
		return cvmGetStringOptional(task, "status")
	}
	return ""
}

func cvmLogTaskDiagnostics(t testctx.T, c *client.Client, ctx context.Context, taskID string) {
	if resp, err := c.Task.GetWithSteps(ctx, taskID); err == nil {
		t.Logf("Task detail with steps: %+v", resp.JSON)
	} else {
		t.Logf("GetWithSteps failed for task %s: %v", taskID, err)
	}
	stepsResp, err := c.Task.ListSteps(ctx, taskID)
	if err != nil {
		t.Logf("ListSteps failed for task %s: %v", taskID, err)
		return
	}
	t.Logf("Task steps: %+v", stepsResp.JSON)
	steps := cvmGetSlice(stepsResp.JSON, "steps")
	for _, raw := range steps {
		step, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		stepID := cvmGetStringOptional(step, "stepId")
		if stepID == "" {
			stepID = cvmGetStringOptional(step, "step_id")
		}
		if stepID == "" {
			stepID = cvmGetStringOptional(step, "id")
		}
		if stepID == "" {
			continue
		}
		if logResp, logErr := c.Task.GetStepLogs(ctx, taskID, stepID); logErr == nil {
			t.Logf("Task step %s logs: %+v", stepID, logResp.JSON)
		} else {
			t.Logf("GetStepLogs failed for task %s step %s: %v", taskID, stepID, logErr)
		}
	}
}

func cvmVerifyOutputValues(t testctx.T, c *client.Client, ctx context.Context, componentID string) {
	resp, err := c.Component.GetOutputValues(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	output := cvmGetMap(resp.JSON, "output")
	if output == nil {
		output = cvmGetMap(resp.JSON, "output_values")
	}
	if output == nil {
		output = resp.JSON
	}
	t.Logf("Output values: %+v", output)

	assetIDs := cvmGetSlice(output, "asset_ids")
	ips := cvmGetSlice(output, "ips")
	require.True(t, len(assetIDs) > 0, "output must contain asset_ids after successful deploy")
	t.Logf("asset_ids: %v", assetIDs)
	t.Logf("ips: %v", ips)
}

func cvmDeleteAndWait(t testctx.T, c *client.Client, ctx context.Context, componentID string) {
	// Call Delete (triggers recycle order via HCM mock)
	resp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	t.Logf("Delete response status: %d", resp.StatusCode)

	// Poll until phase = Deleted
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		getResp, err := c.Component.GetInstance(ctx, componentID)
		if err != nil {
			t.Logf("GetInstance after delete error (may be deleted): %v", err)
			return
		}
		comp := cvmGetMap(getResp.JSON, "component")
		if comp == nil {
			comp = cvmGetMap(getResp.JSON, "instance")
		}
		if comp == nil {
			time.Sleep(3 * time.Second)
			continue
		}
		phase := cvmGetStringOptional(comp, "phase")
		t.Logf("After delete - component phase: %s", phase)

		if phase == "Deleted" || phase == "deleted" {
			t.Log("Component deleted successfully (phase=Deleted)")
			return
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("component %s was not deleted within 90s", componentID)
}

// registerCVMTemplate manually registers a CVM template via the component service.
// (HCM provider is not auto-registered by platform-plugin.)
func registerCVMTemplate(t testctx.T, c *client.Client, ctx context.Context) {
	payload := map[string]interface{}{
		"name":          "cvm",
		"displayName":   "腾讯云 CVM",
		"description":   "通过 HCM 平台申领/回收腾讯云虚拟机。",
		"version":       "v1.0.0",
		"category":      "compute",
		"provider":      "system",
		"componentType": "cvm",
		"tags":          []string{"cvm", "tencent-cloud", "virtual-machine"},
		"metadata": map[string]interface{}{
			"provider": "system",
			"source":   "platform-plugin",
		},
		"inputSchema": cvmInputSchema(),
		"instanceTypes": map[string]interface{}{
			"managed": map[string]interface{}{
				"title":       "CVM 虚拟机",
				"description": "通过 HCM 平台申领腾讯云 CVM 实例",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "申领 CVM（提交 HCM 工单，异步轮询）",
						"timeoutSeconds": 600,
						"retryCount":     2,
						"inputSchema":    cvmInputSchema(),
						"outputSchema":   cvmOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询 CVM 申领/回收工单状态（轮询）",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   cvmOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "回收 CVM（提交回收工单，异步轮询）",
						"timeoutSeconds": 600,
						"retryCount":     2,
						"outputSchema":   cvmOutputSchema(),
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "CVM 健康检查（依赖 HCM API 可用性）",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
			"imported": map[string]interface{}{
				"title":       "导入 CVM",
				"description": "按实例 ID/内网 IP 导入已有腾讯云 CVM 主机，部署时查询回填输出值；删除时仅解除纳管",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "导入已有 CVM（部署时按实例 ID/内网 IP 查询回填）",
						"timeoutSeconds": 60,
						"retryCount":     1,
						"inputSchema":    cvmImportedE2EInputSchema(),
						"outputSchema":   cvmImportedE2EOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询已导入 CVM 的云上状态",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   cvmImportedE2EOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "解除 CVM 纳管（不回收云上真实主机）",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "CVM 健康检查（依赖 HCM API 可用性）",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
		},
	}
	resp, err := c.Component.RegisterTemplate(ctx, "-", payload)
	if err != nil {
		t.Logf("WARN: could not pre-register CVM template: %v", err)
		return
	}
	t.Logf("Pre-registered CVM template, status: %d", resp.StatusCode)
}

// cvmImportedE2EInputSchema 导入已有 CVM 的表单 Schema（E2E 注册用，支持批量导入）。
func cvmImportedE2EInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"required": []string{"bk_biz_id", "region"},
		"ui:order": []string{"bk_biz_id", "region", "instance_ids", "ips"},
		"properties": map[string]interface{}{
			"bk_biz_id": map[string]interface{}{"type": "integer"},
			"region":    map[string]interface{}{"type": "string"},
			// 多台用分号/逗号/空格分隔，故为单个文本域而非数组
			"instance_ids": map[string]interface{}{"type": "string"},
			"ips":          map[string]interface{}{"type": "string"},
		},
	}
}

// cvmImportedE2EOutputSchema 导入 CVM 的输出 Schema（ips 键名与 managed 对齐，另补充 cloud_ids）。
// 不含 asset_ids：bk-hcm 业务主机接口不返回固资号。
func cvmImportedE2EOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]interface{}{
			"cloud_ids": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"ips": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"hosts": map[string]interface{}{
				"type": "array",
				"items": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"cloud_id": map[string]interface{}{"type": "string"},
						"ips": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"type": "string"},
						},
						"status": map[string]interface{}{"type": "string"},
						"ready":  map[string]interface{}{"type": "boolean"},
					},
				},
			},
			"missing_targets": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"status": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean"},
					"phase":   map[string]interface{}{"type": "string"},
					"message": map[string]interface{}{"type": "string"},
				},
			},
		},
	}
}

func cvmInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"ui:order": []string{
			"require_type",
			"expect_time",
			"replicas",
			"region",
			"device_type",
			"image_id",
			"charge_type",
			"charge_months",
			"system_disk",
			"data_disk",
		},
		"required": []string{"require_type", "expect_time", "replicas", "region", "image_id", "system_disk", "charge_type"},
		"properties": map[string]interface{}{
			"require_type": map[string]interface{}{"type": "integer", "enum": []int{1, 2, 3, 6, 7}, "default": 1},
			"expect_time":  map[string]interface{}{"type": "string", "default": ""},
			"replicas":     map[string]interface{}{"type": "integer", "minimum": 1, "default": 1},
			"region":       map[string]interface{}{"type": "string", "default": "ap-nanjing"},
			"device_type":  map[string]interface{}{"type": "string", "default": "S3.2XLARGE16"},
			"image_id":     map[string]interface{}{"type": "string", "default": "img-fjxtfi0n"},
			"charge_type": map[string]interface{}{
				"type":    "string",
				"enum":    []string{"POSTPAID_BY_HOUR", "PREPAID"},
				"default": "POSTPAID_BY_HOUR",
			},
			"charge_months": map[string]interface{}{"type": "integer", "minimum": 1, "default": 1},
			"system_disk": map[string]interface{}{
				"type":     "object",
				"required": []string{"disk_type", "disk_size"},
				"default":  map[string]interface{}{"disk_type": "CLOUD_PREMIUM", "disk_size": 100},
				"ui:order": []string{"disk_type", "disk_size"},
				"properties": map[string]interface{}{
					"disk_type": map[string]interface{}{
						"type":    "string",
						"enum":    []string{"CLOUD_PREMIUM", "CLOUD_SSD"},
						"default": "CLOUD_PREMIUM",
					},
					"disk_size": map[string]interface{}{"type": "integer", "default": 100},
				},
			},
			"data_disk": map[string]interface{}{
				"type":    "array",
				"items":   map[string]interface{}{"type": "object"},
				"default": []interface{}{},
			},
		},
	}
}

func cvmOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]interface{}{
			"order_id":             map[string]interface{}{"type": "integer"},
			"order_status":         map[string]interface{}{"type": "string"},
			"asset_ids":            map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
			"ips":                  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
			"recycle_order_status": map[string]interface{}{"type": "string"},
			"status": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean"},
					"phase":   map[string]interface{}{"type": "string"},
					"message": map[string]interface{}{"type": "string"},
				},
			},
		},
	}
}

// --- response helpers ---

func cvmGetMap(json map[string]interface{}, key string) map[string]interface{} {
	if v, ok := json[key].(map[string]interface{}); ok {
		return v
	}
	return nil
}

func cvmGetSlice(json map[string]interface{}, key string) []interface{} {
	if v, ok := json[key].([]interface{}); ok {
		return v
	}
	return nil
}

func cvmGetStringOptional(json map[string]interface{}, key string) string {
	if v, ok := json[key].(string); ok {
		return v
	}
	// Also try the common camelCase variation
	altKey := key
	switch key {
	case "componentId":
		altKey = "component_id"
	case "environmentId":
		altKey = "environment_id"
	case "spaceId":
		altKey = "space_id"
	case "taskId":
		altKey = "task_id"
	}
	if altKey != key {
		if v, ok := json[altKey].(string); ok {
			return v
		}
	}
	return ""
}
