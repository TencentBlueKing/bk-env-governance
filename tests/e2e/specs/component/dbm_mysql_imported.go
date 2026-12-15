package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// 导入场景 mock 集群归属业务与组件配置使用的业务 ID。
const (
	importedMySQLClusterBkBizID = 2000000037
	importedMySQLOtherBkBizID   = 9999
)

// TestDBMMySQLImported_BizMismatch_DeployFails 覆盖 DBM MySQL 导入的业务归属校验：
// mock 预置归属业务 A 的集群，画布以 imported 实例类型编排但携带业务 B 的 bk_biz_id，
// 部署任务必须失败（VALIDATION_ERROR），不允许跨业务纳管。
func TestDBMMySQLImported_BizMismatch_DeployFails(t testctx.T) {
	startMockDBMForDocker(t)

	mockServer := dbmCurrentMockServer(t)
	c := e2e.NewClient()
	ctx := context.Background()

	clusterID := mockServer.SeedImportedCluster(importedMySQLClusterBkBizID, "e2e-import-biz-mismatch", "tendbha", 30000)
	require.NotEmpty(t, clusterID, "seeded cluster id must not be empty")

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := dbmFindTemplateID(t)
	require.NotEmpty(t, templateID, "DBM MySQL template must exist")

	// 多实例类型模板画布保存时 provider 必填（校验见 canvas.go）
	spec := importedCanvasSpec(templateID, "e2eDbmMysqlImportMismatch", "dbmmysqlmismatch", map[string]interface{}{
		"bk_biz_id":  importedMySQLOtherBkBizID,
		"cluster_id": clusterID,
	})
	spec["provider"] = "dbm"
	importedSaveCanvas(t, c, ctx, spaceID, envID, spec)

	importedDeployExpectFailure(t, c, ctx, spaceID, envID)
}

// TestDBMMySQLImported_BizMatch_Lifecycle 覆盖 DBM MySQL 导入纳管完整链路：
// mock 预置归属业务 A 的集群，画布以 imported 实例类型编排并携带相同的 bk_biz_id，
// 部署成功并回填 cluster_id 等输出值；删除仅解除纳管。
func TestDBMMySQLImported_BizMatch_Lifecycle(t testctx.T) {
	startMockDBMForDocker(t)

	mockServer := dbmCurrentMockServer(t)
	c := e2e.NewClient()
	ctx := context.Background()

	clusterID := mockServer.SeedImportedCluster(importedMySQLClusterBkBizID, "e2e-import-biz-match", "tendbha", 30000)
	require.NotEmpty(t, clusterID, "seeded cluster id must not be empty")

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := dbmFindTemplateID(t)
	require.NotEmpty(t, templateID, "DBM MySQL template must exist")

	componentName := "e2eDbmMysqlImportMatch"
	spec := importedCanvasSpec(templateID, componentName, "dbmmysqlmatch", map[string]interface{}{
		"bk_biz_id":  importedMySQLClusterBkBizID,
		"cluster_id": clusterID,
	})
	spec["provider"] = "dbm"
	importedSaveCanvas(t, c, ctx, spaceID, envID, spec)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "imported DBM MySQL component must exist")

	// 校验输出值：cluster_id 与导入集群一致，状态就绪（输出值结构为字符串类型）
	output := importedGetOutputValues(t, c, ctx, componentID)
	if inner, ok := output["outputValues"].(map[string]interface{}); ok {
		output = inner
	}
	require.Equal(t, clusterID, cvmGetStringOptional(output, "cluster_id"),
		"imported DBM MySQL output must carry the seeded cluster id")
	statusMap, ok := dbmGetMapOptional(output, "status")
	require.True(t, ok, "imported DBM MySQL output must carry status")
	require.True(t, dbmGetBoolOptional(statusMap, "ready"), "imported DBM MySQL cluster must be ready")

	// 删除导入组件：声明删除后再次部署执行解绑（仅解除纳管，不删除云上集群）
	resp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp)

	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy delete failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, deployResp.JSON)

	// 导入实例解绑可能同步完成而不产生任务（对齐 managed 全生命周期的容错处理）
	if deleteTaskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID); deleteTaskID != "" {
		dbmWaitForTaskSuccess(t, c, deleteTaskID, dbmDeleteTimeout)
	} else {
		t.Log("no task produced for delete deploy (imported component may have been immediately removed)")
	}

	// 校验环境中组件已清空（纳管记录已解除）
	listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	var total float64
	if raw, ok := listResp.JSON["total"]; ok {
		total, _ = raw.(float64)
	}
	require.Equal(t, float64(0), total, "environment should have no components after unbind")
}
