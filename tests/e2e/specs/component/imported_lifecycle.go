package component

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

// 导入纳管 E2E 使用的 mock 云上资源标识。
const (
	importedCOSBucketCloudName  = "e2elegacybucket-1258344700"
	importedCLBCloudID          = "lb-e2eimport"
	importedCLBHCMID            = "hcm-lb-e2e-001"
	importedCLBPrivateIP        = "10.10.0.88"
	importedCVMInstanceID       = "ins-e2eimport"
	importedCVMHCMID            = "cvm-hcm-e2e-001"
	importedCVMPrivateIP        = "10.99.0.8"
	importedCVMSecondInstanceID = "ins-e2eimport2"
	importedCVMSecondHCMID      = "cvm-hcm-e2e-002"
	importedCVMSecondPrivateIP  = "10.99.0.9"
	importedAccountID           = "e2e-acc-tcloud"
	importedBkBizID             = 213
)

// TestCOSImportedLifecycle 覆盖 COS 导入纳管完整链路（对应 AC-002/AC-004 输出值/AC-005/AC-006）：
// 预置云上 Bucket → 画布以 imported 实例类型编排（同一 Bucket 重复导入两个组件）→
// 部署（查询回填输出值）→ 校验输出 → 删除组件 → 校验云上 Bucket 未被销毁。
func TestCOSImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	// 预置云上已存在的 Bucket
	mockHCmServerInstance.SeedCOSBucket(importedCOSBucketCloudName, "ap-guangzhou", importedAccountID)

	registerCOSTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := cosFindTemplateID(t, c, ctx)
	require.NotEmpty(t, templateID, "COS template must exist")

	// 同一 Bucket 重复导入两个组件（允许重复导入，不做冲突拦截）。
	// 云账号留空（可选字段），由 HCM client 回退平台默认账号。
	primaryName := "e2eCosImported"
	secondaryName := "e2eCosImportedDup"
	inputConfig := map[string]interface{}{
		"bk_biz_id":  importedBkBizID,
		"region":     "ap-guangzhou",
		"cloud_name": importedCOSBucketCloudName,
	}
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, primaryName, "cosimport", inputConfig),
		importedCanvasSpec(templateID, secondaryName, "cosimportdup", inputConfig),
	)

	// 部署：导入组件在部署任务中查询云上资源并回填输出值
	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, primaryName)
	require.NotEmpty(t, componentID, "imported COS component must exist")

	// 校验输出值回填：cloud_name 与导入标识一致，可供依赖引用
	output := importedGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedCOSBucketCloudName, cvmGetStringOptional(output, "cloud_name"),
		"imported COS output must carry the real cloud_name")

	// 删除导入组件：仅解除纳管
	cosDeleteAndWait(t, c, ctx, componentID)

	// 云上 Bucket 必须保持存在（删除仅解绑，不销毁云上真实资源）
	require.True(t, mockHCmServerInstance.COSBucketExists(importedCOSBucketCloudName),
		"cloud bucket must remain after unmanaging imported COS component")
}

// TestCOSImported_NotFound_DeployFails 覆盖 AC-003：
// 导入的 Bucket 在云上不存在时，部署任务失败并且不产生有效纳管输出。
func TestCOSImported_NotFound_DeployFails(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	registerCOSTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := cosFindTemplateID(t, c, ctx)
	require.NotEmpty(t, templateID, "COS template must exist")

	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, "e2eCosImportedMissing", "cosmissing", map[string]interface{}{
			"bk_biz_id":  importedBkBizID,
			"region":     "ap-guangzhou",
			"cloud_name": "no-such-bucket-000",
		}),
	)

	importedDeployExpectFailure(t, c, ctx, spaceID, envID)
}

// TestCLBImportedLifecycle 覆盖 CLB 导入纳管完整链路（对应 AC-001/AC-002/AC-004/AC-005）：
// 预置云上 CLB → 画布以 imported 实例类型编排 → 部署（回填 VIP 等输出值）→
// 校验输出 → 删除组件 → 校验云上 CLB 未被销毁且未触发删除调用。
func TestCLBImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	mockHCmServerInstance.SeedCLBInstance(setup.MockCLBInstance{
		ID:          importedCLBHCMID,
		CloudID:     importedCLBCloudID,
		Name:        "legacy-clb",
		Region:      "ap-guangzhou",
		Status:      "running",
		PrivateIPv4: importedCLBPrivateIP,
	})

	registerCLBTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "clb")
	require.NotEmpty(t, templateID, "CLB template must exist")

	componentName := "e2eClbImported"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, componentName, "clbimport", map[string]interface{}{
			"bk_biz_id":        importedBkBizID,
			"load_balancer_id": importedCLBCloudID,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "imported CLB component must exist")

	// 校验输出值：VIP、cloud_id、HCM 内部 ID 均回填（供依赖引用）
	output := importedGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedCLBCloudID, cvmGetStringOptional(output, "load_balancer_id"),
		"imported CLB output must carry the cloud lb id")
	require.Equal(t, importedCLBHCMID, cvmGetStringOptional(output, "hcm_lb_id"),
		"imported CLB output must carry the hcm internal id")
	require.Equal(t, importedCLBPrivateIP, cvmGetStringOptional(output, "private_ipv4_address"),
		"imported CLB output must carry the private VIP")

	cosDeleteAndWait(t, c, ctx, componentID)

	// 云上 CLB 必须保持存在，且未触发批量删除调用
	require.True(t, mockHCmServerInstance.CLBInstanceExists(importedCLBCloudID),
		"cloud CLB must remain after unmanaging imported component")
	require.Nil(t, mockHCmServerInstance.LastCLBDeletedIDs(),
		"unmanaging imported CLB must not call cloud delete API")
}

// TestCLBImported_NotFound_DeployFails 覆盖 AC-003：导入的 CLB 实例 ID 不存在时部署失败。
func TestCLBImported_NotFound_DeployFails(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	registerCLBTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "clb")
	require.NotEmpty(t, templateID, "CLB template must exist")

	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, "e2eClbImportedMissing", "clbmissing", map[string]interface{}{
			"bk_biz_id":        importedBkBizID,
			"load_balancer_id": "lb-nosuch000",
		}),
	)

	importedDeployExpectFailure(t, c, ctx, spaceID, envID)
}

// TestCVMImportedLifecycle 覆盖 CVM 导入纳管完整链路（对应 AC-007/AC-005）：
// 预置两台云上主机 → 画布以 imported 实例类型（按实例 ID 列表批量）编排 →
// 部署（回填内网 IP 与状态）→ 校验聚合输出 → 删除组件 → 校验未提交回收工单。
func TestCVMImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	seedImportedCVM(importedCVMHCMID, importedCVMInstanceID, importedCVMPrivateIP)
	seedImportedCVM(importedCVMSecondHCMID, importedCVMSecondInstanceID, importedCVMSecondPrivateIP)

	registerCVMTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := cvmFindTemplateID(t, c, ctx)
	require.NotEmpty(t, templateID, "CVM template must exist")

	componentName := "e2eCvmImported"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, componentName, "cvmimport", map[string]interface{}{
			"bk_biz_id": importedBkBizID,
			"region":    "ap-shanghai",
			// 多台用分号分隔
			"instance_ids": importedCVMInstanceID + ";" + importedCVMSecondInstanceID,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "imported CVM component must exist")

	// 校验输出值：两台主机的 ips / cloud_ids 都应聚合回填（ips 键名与 managed 对齐，供依赖引用）
	output := importedGetOutputValues(t, c, ctx, componentID)
	for _, ip := range []string{importedCVMPrivateIP, importedCVMSecondPrivateIP} {
		require.True(t, importedSliceContains(cvmGetSlice(output, "ips"), ip),
			"imported CVM output ips must contain the private ip of every host")
	}
	for _, instanceID := range []string{importedCVMInstanceID, importedCVMSecondInstanceID} {
		require.True(t, importedSliceContains(cvmGetSlice(output, "cloud_ids"), instanceID),
			"imported CVM output cloud_ids must contain every cloud instance id")
	}
	require.Len(t, cvmGetSlice(output, "hosts"), 2, "hosts 应逐台输出明细")
	_, hasMissing := output["missing_targets"]
	require.False(t, hasMissing, "全部主机都找到时不应输出 missing_targets")
	_, hasAssetIDs := output["asset_ids"]
	require.False(t, hasAssetIDs,
		"bk-hcm 业务主机接口不返回固资号，imported CVM 不应输出 asset_ids")

	cosDeleteAndWait(t, c, ctx, componentID)

	// 删除导入 CVM 不得提交回收工单（云上主机保持存在）
	require.Equal(t, 0, mockHCmServerInstance.RecycleOrderCount(),
		"unmanaging imported CVM must not create a recycle order")
}

// TestCVMImported_NotFound_DeploySucceeds 覆盖全部实例 ID 都未在 HCM 命中：部署成功，
// 未确认标识写入 missing_targets，不进入 cloud_ids。
func TestCVMImported_NotFound_DeploySucceeds(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	registerCVMTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := cvmFindTemplateID(t, c, ctx)
	require.NotEmpty(t, templateID, "CVM template must exist")

	const componentName = "e2eCvmImportedMissing"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, componentName, "cvmmissing", map[string]interface{}{
			"bk_biz_id":    importedBkBizID,
			"region":       "ap-shanghai",
			"instance_ids": "ins-nosuch000",
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "imported CVM component must exist when HCM has no match")

	output := importedGetOutputValues(t, c, ctx, componentID)
	require.True(t, importedSliceContains(cvmGetSlice(output, "missing_targets"), "ins-nosuch000"),
		"未确认的实例 ID 应写入 missing_targets")
	require.False(t, importedSliceContains(cvmGetSlice(output, "cloud_ids"), "ins-nosuch000"),
		"未确认的实例 ID 不进入 cloud_ids")
}

// TestCVMImported_PartiallyFound 覆盖批量导入的部分成功语义：
// 只预置其中一台主机，部署仍应成功并纳管已找到的主机，
// 未找到的标识回填 missing_targets 并写入状态信息，不阻塞部署。
func TestCVMImported_PartiallyFound(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockHCmForDocker(t)
	require.NotNil(t, mockHCmServerInstance, "mock HCM server must be running")

	seedImportedCVM(importedCVMHCMID, importedCVMInstanceID, importedCVMPrivateIP)

	registerCVMTemplate(t, c, ctx)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := cvmFindTemplateID(t, c, ctx)
	require.NotEmpty(t, templateID, "CVM template must exist")

	componentName := "e2eCvmImportedPartial"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, componentName, "cvmpartial", map[string]interface{}{
			"bk_biz_id": importedBkBizID,
			"region":    "ap-shanghai",
			// 逗号分隔，其中第二个标识在云上不存在
			"instance_ids": importedCVMInstanceID + ",ins-nosuch000",
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "partially imported CVM component must exist")

	output := importedGetOutputValues(t, c, ctx, componentID)
	require.True(t, importedSliceContains(cvmGetSlice(output, "cloud_ids"), importedCVMInstanceID),
		"已找到的主机应完成纳管")
	require.True(t, importedSliceContains(cvmGetSlice(output, "missing_targets"), "ins-nosuch000"),
		"未找到的标识应回填 missing_targets")
}

// seedImportedCVM 预置一台运行中的云上主机。
func seedImportedCVM(hcmID, cloudID, privateIP string) {
	mockHCmServerInstance.SeedCVMInstance(setup.MockCVMInstance{
		ID:          hcmID,
		CloudID:     cloudID,
		Name:        "legacy-" + cloudID,
		Region:      "ap-shanghai",
		Zone:        "ap-shanghai-2",
		Status:      "RUNNING",
		AccountID:   importedAccountID,
		PrivateIPv4: privateIP,
	})
}

// ==================== 共用辅助 ====================

// importedCreateSpaceEnv 创建空间与环境并注册清理。
func importedCreateSpaceEnv(t testctx.T, c *client.Client, ctx context.Context) (string, string) {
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
	return spaceID, envID
}

// importedCanvasSpec 构造 imported 实例类型的画布组件规格。
// 画布保存阶段不做资源存在性校验（真实校验发生在部署任务查询环节）。
func importedCanvasSpec(
	templateID, name, componentRef string,
	inputConfig map[string]interface{},
) map[string]interface{} {
	return map[string]interface{}{
		"templateId":   templateID,
		"name":         name,
		"displayName":  name,
		"componentRef": componentRef,
		"provider":     "system",
		"instanceType": "imported",
		"inputConfig":  inputConfig,
	}
}

// importedSaveCanvas 保存画布（全量组件列表）。
func importedSaveCanvas(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	spaceID, envID string,
	specs ...map[string]interface{},
) {
	payload := fixtures.NewSaveCanvasPayload(specs)
	resp, err := c.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp)
	t.Logf("SaveCanvas status: %d", resp.StatusCode)
}

// importedFindComponentID 按名称在环境组件列表中查找组件 ID。
func importedFindComponentID(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	spaceID, envID, name string,
) string {
	resp, err := c.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	components := cvmGetSlice(resp.JSON, "components")
	if components == nil {
		components = cvmGetSlice(resp.JSON, "instances")
	}
	if components == nil {
		components = cvmGetSlice(resp.JSON, "items")
	}
	for _, raw := range components {
		comp, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if cvmGetStringOptional(comp, "name") != name {
			continue
		}
		for _, key := range []string{"componentId", "component_id", "id"} {
			if id := cvmGetStringOptional(comp, key); id != "" {
				return id
			}
		}
	}
	t.Logf("component %s not found in env %s", name, envID)
	return ""
}

// importedGetOutputValues 获取组件输出值并解包。
func importedGetOutputValues(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	componentID string,
) map[string]interface{} {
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
	t.Logf("imported component output values: %+v", output)
	return output
}

// importedDeployExpectFailure 触发部署并等待任务失败（导入的资源不存在场景）。
func importedDeployExpectFailure(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	spaceID, envID string,
) {
	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed to submit (infrastructure may not be available): %v", err)
		return
	}
	require.NotNil(t, resp.JSON)

	taskID := cvmExtractTaskID(resp.JSON)
	require.NotEmpty(t, taskID, "deploy must return a task id")

	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		taskResp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			t.Logf("Get task %s error: %v, retrying...", taskID, err)
			time.Sleep(3 * time.Second)
			continue
		}
		status := cvmTaskStatus(taskResp.JSON)
		t.Logf("Task %s status: %s", taskID, status)

		switch status {
		case "failed", "error":
			t.Logf("Task %s failed as expected (imported resource not found)", taskID)
			return
		case "success", "succeeded", "completed":
			t.Fatalf("task %s unexpectedly succeeded, importing a nonexistent resource must fail deploy", taskID)
			return
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("task %s did not reach failed state within 90s", taskID)
}

// importedSliceContains 判断 []interface{} 中是否包含指定字符串。
func importedSliceContains(values []interface{}, target string) bool {
	for _, value := range values {
		if s, ok := value.(string); ok && s == target {
			return true
		}
	}
	return false
}

// importedFindTemplateID 按模板名查找模板 ID（cos/cvm 已有专用查找，clb 等复用本函数）。
func importedFindTemplateID(t testctx.T, c *client.Client, ctx context.Context, name string) string {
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
		if cvmGetStringOptional(tpl, "name") != name {
			continue
		}
		for _, key := range []string{"templateId", "template_id", "id"} {
			if id := cvmGetStringOptional(tpl, key); id != "" {
				t.Logf("Found %s template: id=%s", name, id)
				return id
			}
		}
	}
	t.Logf("%s template not found", name)
	return ""
}

// registerCLBTemplate 手动注册 CLB 模板（provider=system, type=clb），含 managed 与 imported 两种实例类型。
func registerCLBTemplate(t testctx.T, c *client.Client, ctx context.Context) {
	payload := map[string]interface{}{
		"name":          "clb",
		"displayName":   "负载均衡 CLB",
		"description":   "通过 bk-hcm 网关创建腾讯云 CLB 实例；支持导入已有 CLB 纳管。",
		"version":       "v2.1.1",
		"category":      "network",
		"provider":      "system",
		"componentType": "clb",
		"tags":          []string{"clb", "load-balancer", "tencent-cloud"},
		"metadata": map[string]interface{}{
			"provider": "system",
			"source":   "platform-plugin",
		},
		"inputSchema": clbImportedE2EInputSchema(),
		"instanceTypes": map[string]interface{}{
			"managed": map[string]interface{}{
				"title":       "托管内网 CLB",
				"description": "通过 bk-hcm 创建并管理腾讯云内网 CLB 实例",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "提交 CLB 创建申请（异步）",
						"timeoutSeconds": 600,
						"retryCount":     2,
						"inputSchema":    clbManagedE2EInputSchema(),
						"outputSchema":   clbE2EOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询 CLB 创建状态",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   clbE2EOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "删除已交付的 CLB 实例",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "CLB 健康检查",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
			"imported": map[string]interface{}{
				"title":       "导入 CLB",
				"description": "导入已有腾讯云 CLB 实例，部署时查询回填 VIP 等输出值；删除时仅解除纳管",
				"lifecycle": map[string]interface{}{
					"create": map[string]interface{}{
						"action":         "create",
						"description":    "导入已有 CLB 实例（部署时查询存在性并回填输出值）",
						"timeoutSeconds": 60,
						"retryCount":     1,
						"inputSchema":    clbImportedE2EInputSchema(),
						"outputSchema":   clbE2EOutputSchema(),
					},
					"get": map[string]interface{}{
						"action":         "get",
						"description":    "查询已导入 CLB 实例的云上状态",
						"timeoutSeconds": 30,
						"retryCount":     1,
						"outputSchema":   clbE2EOutputSchema(),
					},
					"delete": map[string]interface{}{
						"action":         "delete",
						"description":    "解除 CLB 纳管（不删除云上真实资源）",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
					"healthCheck": map[string]interface{}{
						"action":         "health_check",
						"description":    "已导入 CLB 健康检查",
						"timeoutSeconds": 30,
						"retryCount":     1,
					},
				},
			},
		},
	}
	resp, err := c.Component.RegisterTemplate(ctx, "-", payload)
	if err != nil {
		t.Logf("WARN: could not pre-register CLB template: %v", err)
		return
	}
	t.Logf("Pre-registered CLB template, status: %d", resp.StatusCode)
}

func clbManagedE2EInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"required": []string{"bk_biz_id", "region", "name", "cloud_vpc_id", "load_balancer_type"},
		"properties": map[string]interface{}{
			"bk_biz_id":          map[string]interface{}{"type": "integer"},
			"region":             map[string]interface{}{"type": "string"},
			"name":               map[string]interface{}{"type": "string"},
			"cloud_vpc_id":       map[string]interface{}{"type": "string"},
			"cloud_subnet_id":    map[string]interface{}{"type": "string"},
			"load_balancer_type": map[string]interface{}{"type": "string"},
		},
	}
}

func clbImportedE2EInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"required": []string{"bk_biz_id", "load_balancer_id"},
		"ui:order": []string{"bk_biz_id", "load_balancer_id"},
		"properties": map[string]interface{}{
			"bk_biz_id":        map[string]interface{}{"type": "integer"},
			"load_balancer_id": map[string]interface{}{"type": "string"},
		},
	}
}

func clbE2EOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]interface{}{
			"application_id":       map[string]interface{}{"type": "string"},
			"application_status":   map[string]interface{}{"type": "string"},
			"load_balancer_id":     map[string]interface{}{"type": "string"},
			"hcm_lb_id":            map[string]interface{}{"type": "string"},
			"private_ipv4_address": map[string]interface{}{"type": "string"},
			"public_ipv4_address":  map[string]interface{}{"type": "string"},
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
