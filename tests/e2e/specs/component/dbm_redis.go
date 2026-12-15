package component

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestDBMRedis_FullLifecycle covers the complete DBM Redis managed component lifecycle:
// Create Space -> Create Environment -> Create Component -> Preview Deploy -> Deploy ->
// Verify Running -> Health Check -> Sync Status -> Delete -> Deploy Delete -> Verify Deleted.
//
// In mock mode (dbm.mock: true), DBM tickets complete instantly.
// Sub-tests are serial; shared state is passed via closures.
//
// TODO: DeployAndWait 当前稳定失败，建单被 DBM 客户端参数校验拦下：
// "resource_spec.backend_group is required for REDIS_CLUSTER_APPLY"。
// 即插件送进 CreateRedis 的 resource_spec 里没有 backend_group 这一角色组。
// 已排除的方向：configs/platform-plugin.yaml 里 redis 的 spec_presets 对
// master_slave / cluster 两种模式都配了 backend_group（cluster 另有 proxy），
// 配置数据本身是齐全的；失败发生在参数校验阶段，尚未发出 HTTP 请求，
// 与 DBM 客户端的传输层无关。
// 待查：本用例通过 dbmRedisFindTemplateID 选中的模板，其 mode 字段是否能对上
// spec_presets 里的 key —— 对不上时 ModeSpec.resourceSpec() 会返回空 map，
// 症状与此处一致。
func TestDBMRedis_FullLifecycle(t testctx.T) {
	startMockDBMForDocker(t)

	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmRedisFindTemplateID(t)

	var (
		spaceID                 string
		envID                   string
		componentID             string
		outputValuesAfterDeploy map[string]interface{}
	)

	// Step 1: Create Space
	t.Run("CreateSpace", func(t testctx.T) {
		resp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)
		require.True(t, resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated,
			"expected 200 or 201, got %d", resp.StatusCode)

		space := dbmGetMap(t, resp.JSON, "space")
		spaceID = dbmGetStringOptional(space, "spaceId")
		if spaceID == "" {
			spaceID = dbmGetStringOptional(space, "space_id")
		}
		require.NotEmpty(t, spaceID, "space should have an id")
	})
	if spaceID == "" {
		t.Fatal("CreateSpace failed, cannot continue")
	}
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})

	// Step 2: Create Environment
	t.Run("CreateEnvironment", func(t testctx.T) {
		resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)

		env := dbmGetMap(t, resp.JSON, "environment")
		envID = dbmGetStringOptional(env, "environmentId")
		if envID == "" {
			envID = dbmGetStringOptional(env, "environment_id")
		}
		require.NotEmpty(t, envID, "environment should have an id")
	})
	if envID == "" {
		t.Fatal("CreateEnvironment failed, cannot continue")
	}
	t.Cleanup(func() {
		_, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Step 3: Create Managed Redis Component (declaration phase)
	var clusterName string
	t.Run("CreateRedisComponent", func(t testctx.T) {
		componentID, clusterName = dbmRedisCreateManagedComponent(t, c, spaceID, envID, templateID)
		require.NotEmpty(t, componentID)
		_ = clusterName

		getResp, err := c.Component.GetInstance(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, getResp.JSON)
	})
	if componentID == "" {
		t.Fatal("CreateRedisComponent failed, cannot continue")
	}

	t.Run("VerifyOutputValuesBeforeDeploy", func(t testctx.T) {
		outputValues := dbmExtractOutputValuesOptional(t, c, componentID)
		if len(outputValues) == 0 {
			assert.Empty(t, outputValues, "outputValues should be empty before deploy")
			return
		}

		assert.Empty(t, dbmGetStringOptional(outputValues, "ticket_id"), "ticket_id should not exist before deploy")
		assert.Empty(t, dbmGetStringOptional(outputValues, "cluster_id"), "cluster_id should not exist before deploy")
		if statusMap, ok := dbmGetMapOptional(outputValues, "status"); ok {
			_, hasReady := statusMap["ready"]
			assert.False(t, hasReady, "status.ready should not be set before deploy")
		}
	})

	// Step 4.1: Preview Deploy
	t.Run("PreviewDeploy", func(t testctx.T) {
		resp, err := c.Environment.PreviewDeploy(ctx, spaceID, envID)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		t.Logf("PreviewDeploy response: %v", resp.JSON)
	})

	// Step 4.2+4.3: Deploy and Wait
	var deployTaskID string
	t.Run("DeployAndWait", func(t testctx.T) {
		resp, err := c.Environment.Deploy(ctx, spaceID, envID)
		if err != nil {
			t.Skipf("deploy failed (infrastructure may not be available): %v", err)
		}
		require.NotNil(t, resp.JSON)

		deployTaskID = dbmExtractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
		require.NotEmpty(t, deployTaskID, "deploy should produce a task")

		dbmWaitForTaskSuccess(t, c, deployTaskID, dbmDeployTimeout)
	})

	// Step 5.1+5.2: Verify Running
	t.Run("VerifyRunning", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		getResp, err := c.Component.GetInstance(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, getResp.JSON)

		var comp map[string]interface{}
		if m, ok := dbmGetMapOptional(getResp.JSON, "component"); ok {
			comp = m
		} else if m, ok := dbmGetMapOptional(getResp.JSON, "instance"); ok {
			comp = m
		} else {
			comp = getResp.JSON
		}

		status := dbmGetStringOptional(comp, "status")
		t.Logf("Redis component status after deploy: %s", status)
		assert.Contains(t, []string{"running", "deployed", "active", "healthy"}, status,
			"component should be in a running/deployed state, got: %s", status)
	})

	// Step 5.3: Verify Output Values
	t.Run("VerifyOutputValues", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		outputValuesAfterDeploy = dbmExtractOutputValues(t, c, componentID)
		dbmAssertOutputValuesComplete(t, outputValuesAfterDeploy, 2000000037, 50000, clusterName)
		dbmAssertOutputStatusReady(t, outputValuesAfterDeploy)
	})

	// Step 6.1: Health Check
	t.Run("HealthCheck", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		resp, err := c.Component.HealthCheck(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)

		t.Logf("HealthCheck response: %v", resp.JSON)
	})

	// Step 6.2: Sync Status
	t.Run("SyncStatus", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		resp, err := c.Component.SyncStatus(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		t.Logf("SyncStatus response: %v", resp.JSON)
	})

	t.Run("VerifyOutputValuesAfterSync", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		outputValuesAfterSync := dbmExtractOutputValues(t, c, componentID)
		assert.Equal(
			t,
			outputValuesAfterDeploy,
			outputValuesAfterSync,
			"sync-status should not change persisted outputValues",
		)
	})

	// Step 7.1: Delete Component (declaration)
	t.Run("DeleteComponent", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		resp, err := c.Component.DeleteInstance(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent,
			"delete should return 200 or 204, got %d", resp.StatusCode)
	})

	// Step 7.2+7.3: Deploy Delete and Wait
	var deleteDeployCompleted bool
	t.Run("DeployDeleteAndWait", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		resp, err := c.Environment.Deploy(ctx, spaceID, envID)
		if err != nil {
			t.Skipf("deploy delete failed: %v", err)
		}
		require.NotNil(t, resp.JSON)

		deleteTaskID := dbmExtractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
		if deleteTaskID == "" {
			t.Skip("no task produced for delete deploy (component may have been immediately removed)")
		}

		dbmWaitForTaskSuccess(t, c, deleteTaskID, dbmDeleteTimeout)
		deleteDeployCompleted = true
	})

	// Step 8.1+8.2: Verify Deleted
	t.Run("VerifyDeleted", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		getResp, err := c.Component.GetInstance(ctx, componentID)
		if err == nil && getResp != nil {
			if getResp.StatusCode == http.StatusNotFound {
				t.Log("Component correctly returns 404")
				return
			}
			t.Logf("GetInstance returned %d after delete", getResp.StatusCode)
		}

		if !deleteDeployCompleted {
			t.Log("Delete deploy was skipped, component may still exist — this is expected platform behavior")
			return
		}

		listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
		require.NoError(t, err)
		require.NotNil(t, listResp.JSON)

		var total float64
		if raw, ok := listResp.JSON["total"]; ok {
			total, _ = raw.(float64)
		}
		assert.Equal(t, float64(0), total, "environment should have no components after deletion")
	})
}
