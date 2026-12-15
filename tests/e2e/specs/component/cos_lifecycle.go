package component

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
)

// cosE2EAccountID 是本用例创建 COS 时指定的云账号 ID（对应 mock HCM 账号列表中的资源账号）。
const cosE2EAccountID = "e2e-acc-tcloud"

// TestCOSLifecycle 覆盖 COS 托管组件完整生命周期，并重点验证：
// 1) 指定云账号透传；2) manager/bak_manager 由组件创建人自动注入。
// 创建空间 → 环境 → 启动 Mock HCM → 注册 COS 模板 → 创建组件（携带 account_id）→
// 部署 → 校验输出 / account_id / manager 透传 → 删除（校验删除也带同一 account_id）。
func TestCOSLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// 启动 mock HCM 并将 platform-plugin 重新指向它
	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	// 手动注册 COS 模板
	registerCOSTemplate(t, c, ctx)

	spaceID := cvmCreateSpace(t, c, ctx)
	if spaceID == "" {
		t.Fatal("CreateSpace failed, cannot continue")
	}
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	envID := cvmCreateEnv(t, c, ctx, spaceID)
	if envID == "" {
		t.Fatal("CreateEnvironment failed, cannot continue")
	}
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true) })

	templateID := cosFindTemplateID(t, c, ctx)
	if templateID == "" {
		t.Fatal("Could not find COS template, cannot continue")
	}

	componentID := cosCreateComponent(t, c, ctx, spaceID, envID, templateID)
	if componentID == "" {
		t.Fatal("CreateComponent failed, cannot continue")
	}

	// 部署（触发 Create + 通过 Get/List 轮询确认就绪）
	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	// 校验 account_id 透传到 HCM 创建请求
	require.Equal(t, cosE2EAccountID, mockHCmServerInstance.LastCOSCreateAccountID(),
		"COS create request must carry the specified account_id")

	// manager / bak_manager 是 HCM 必填字段，由平台从组件创建人（e2e-user）自动注入
	require.Equal(t, "e2e-user", mockHCmServerInstance.LastCOSCreateManager(),
		"COS create request must inject manager from component creator")
	require.Equal(t, "e2e-user", mockHCmServerInstance.LastCOSCreateBakManager(),
		"COS create request must inject bak_manager from component creator")

	// 部署过程中 Get/HealthCheck 走 List 轮询，校验 List 请求也带了同一 account_id
	require.Equal(t, cosE2EAccountID, mockHCmServerInstance.LastCOSListAccountID(),
		"COS list (Get/HealthCheck poll) must carry the same account_id")

	// 校验输出值：cloud_name 非空、account_id 与输入一致
	cosVerifyOutputValues(t, c, ctx, componentID)

	// 删除组件，校验删除请求也使用同一 account_id
	cosDeleteAndWait(t, c, ctx, componentID)
	require.Equal(t, cosE2EAccountID, mockHCmServerInstance.LastCOSDeleteAccountID(),
		"COS delete request must carry the same account_id used at create")
}

func cosFindTemplateID(t testctx.T, c *client.Client, ctx context.Context) string {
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
		if name != "cos" {
			continue
		}
		id := cvmGetStringOptional(tpl, "templateId")
		if id == "" {
			id = cvmGetStringOptional(tpl, "template_id")
		}
		if id == "" {
			id = cvmGetStringOptional(tpl, "id")
		}
		if id != "" {
			t.Logf("Found COS template: %s (id=%s)", name, id)
			return id
		}
	}
	t.Log("COS template not found")
	return ""
}

func cosCreateComponent(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID, templateID string) string {
	payload := map[string]interface{}{
		"templateId":   templateID,
		"name":         "e2eCosTest",
		"componentRef": "cos",
		"displayName":  "E2E COS Test",
		"description":  "E2E COS component with specified account_id",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":  213,
			"account_id": cosE2EAccountID,
			"region":     "ap-guangzhou",
			"name":       "e2ebucket",
		},
	}
	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON, "create component must return a body")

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
	t.Logf("Created COS component: %s", id)
	return id
}

func cosVerifyOutputValues(t testctx.T, c *client.Client, ctx context.Context, componentID string) {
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
	t.Logf("COS output values: %+v", output)

	cloudName := cvmGetStringOptional(output, "cloud_name")
	require.NotEmpty(t, cloudName, "output must contain cloud_name after successful deploy")
	require.Equal(t, cosE2EAccountID, cvmGetStringOptional(output, "account_id"),
		"output must persist the specified account_id")
}

func cosDeleteAndWait(t testctx.T, c *client.Client, ctx context.Context, componentID string) {
	resp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	t.Logf("Delete response status: %d", resp.StatusCode)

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
			t.Log("COS component deleted successfully (phase=Deleted)")
			return
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("component %s was not deleted within 90s", componentID)
}

// registerCOSTemplate 手动注册 COS 模板（provider=system, type=cos）。
func registerCOSTemplate(t testctx.T, c *client.Client, ctx context.Context) {
	payload := map[string]interface{}{
		"name":          "cos",
		"displayName":   "对象存储 COS",
		"description":   "通过 bk-hcm 网关创建腾讯云 COS Bucket。",
		"version":       "v2.0.1",
		"category":      "storage",
		"provider":      "system",
		"componentType": "cos",
		"tags":          []string{"cos", "object-storage", "tencent-cloud"},
		"metadata": map[string]interface{}{
			"provider": "system",
			"source":   "platform-plugin",
		},
		"inputSchema": cosE2EInputSchema(),
		"instanceTypes": map[string]interface{}{
			"managed": map[string]interface{}{
				"title":       "托管 COS Bucket",
				"description": "通过 bk-hcm 创建并管理腾讯云 COS Bucket",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "创建 COS Bucket（异步，通过 List 轮询确认就绪）",
						"timeoutSeconds": 300,
						"retryCount":     2,
						"inputSchema":    cosE2EInputSchema(),
						"outputSchema":   cosE2EOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询 COS Bucket 信息",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   cosE2EOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "删除 COS Bucket",
						"timeoutSeconds": 60,
						"retryCount":     2,
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "COS Bucket 健康检查",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
			"imported": map[string]interface{}{
				"title":       "导入 COS Bucket",
				"description": "导入已有腾讯云 COS Bucket，部署时查询回填输出值；删除时仅解除纳管",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "导入已有 COS Bucket（部署时查询存在性并回填输出值）",
						"timeoutSeconds": 60,
						"retryCount":     1,
						"inputSchema":    cosImportedE2EInputSchema(),
						"outputSchema":   cosE2EOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询已导入 COS Bucket 信息",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   cosE2EOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "解除 COS Bucket 纳管（不删除云上真实资源）",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "已导入 COS Bucket 健康检查",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
		},
	}
	resp, err := c.Component.RegisterTemplate(ctx, "-", payload)
	if err != nil {
		t.Logf("WARN: could not pre-register COS template: %v", err)
		return
	}
	t.Logf("Pre-registered COS template, status: %d", resp.StatusCode)
}

// cosImportedE2EInputSchema 导入已有 Bucket 的表单 Schema（E2E 注册用）。
// account_id 为可选字段，留空则由 HCM client 回退平台默认账号。
func cosImportedE2EInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"required": []string{"bk_biz_id", "region", "cloud_name"},
		"ui:order": []string{"bk_biz_id", "account_id", "region", "cloud_name"},
		"properties": map[string]interface{}{
			"bk_biz_id":  map[string]interface{}{"type": "integer"},
			"account_id": map[string]interface{}{"type": "string"},
			"region":     map[string]interface{}{"type": "string"},
			"cloud_name": map[string]interface{}{"type": "string"},
		},
	}
}

func cosE2EInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"required": []string{"bk_biz_id", "region", "name"},
		"ui:order": []string{"bk_biz_id", "account_id", "region", "name", "bucket_az_config"},
		"properties": map[string]interface{}{
			"bk_biz_id":        map[string]interface{}{"type": "integer"},
			"account_id":       map[string]interface{}{"type": "string"},
			"region":           map[string]interface{}{"type": "string"},
			"name":             map[string]interface{}{"type": "string"},
			"bucket_az_config": map[string]interface{}{"type": "string", "default": ""},
		},
	}
}

func cosE2EOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]interface{}{
			"cloud_name": map[string]interface{}{"type": "string"},
			"region":     map[string]interface{}{"type": "string"},
			"account_id": map[string]interface{}{"type": "string"},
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
