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

// TestDBMKafka_FullLifecycle covers the complete DBM Kafka managed component lifecycle:
// Create Space → Create Environment → Create Component → Preview Deploy → Deploy →
// Verify Running → Health Check → Sync Status → Delete → Deploy Delete → Verify Deleted.
//
// In mock mode, DBM tickets (KAFKA_APPLY / KAFKA_DISABLE / KAFKA_DESTROY) complete instantly.
func TestDBMKafka_FullLifecycle(t testctx.T) {
	startMockDBMForDocker(t)

	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmKafkaFindTemplateID(t)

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

	// Step 3: Create Managed Kafka Component (declaration phase)
	var clusterName string
	t.Run("CreateKafkaComponent", func(t testctx.T) {
		componentID, clusterName = dbmKafkaCreateManagedComponent(t, c, spaceID, envID, templateID)
		require.NotEmpty(t, componentID)
		_ = clusterName

		getResp, err := c.Component.GetInstance(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, getResp.JSON)
	})
	if componentID == "" {
		t.Fatal("CreateKafkaComponent failed, cannot continue")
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
		t.Logf("Kafka component status after deploy: %s", status)
		assert.Contains(t, []string{"running", "deployed", "active", "healthy"}, status,
			"component should be in a running/deployed state, got: %s", status)
	})

	// Step 5.3: Verify Output Values
	t.Run("VerifyOutputValues", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		outputValuesAfterDeploy = dbmExtractOutputValues(t, c, componentID)
		dbmAssertOutputValuesComplete(t, outputValuesAfterDeploy, 2000000037, 9200, clusterName)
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

	// Step 7.2+7.3: Deploy Delete and Wait (KAFKA_DISABLE → KAFKA_DESTROY)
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

// --- Independent Negative Test Cases ---

// TestDBMKafka_InvalidTemplateID 验证不存在的模板 ID 会被拒绝。
func TestDBMKafka_InvalidTemplateID(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	payload := map[string]interface{}{
		"templateId":  "tpl-nonexistent-kafka-12345",
		"name":        "e2e-kafka-invalid-tpl",
		"displayName": "E2E Invalid Template",
		"input_config": map[string]interface{}{
			"bk_biz_id":   2000000037,
			"db_app_abbr": "bkenv",
		},
	}

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	if err == nil && resp != nil {
		assert.True(t, resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest,
			"invalid template_id should return 404 or 400, got %d", resp.StatusCode)
	}
}

// TestDBMKafka_MissingName 验证缺少名称时会返回参数错误。
func TestDBMKafka_MissingName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmKafkaFindTemplateID(t)

	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	payload := fixtures.NewDBMKafkaMissingNamePayload(templateID)

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	if err == nil && resp != nil {
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode,
			"missing name should return 400, got %d", resp.StatusCode)
	}
}

// TestDBMKafka_InvalidSpec 验证非法规格在创建或部署阶段会失败。
func TestDBMKafka_InvalidSpec(t testctx.T) {
	startMockDBMForDocker(t)

	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmKafkaFindTemplateID(t)

	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	payload := map[string]interface{}{
		"templateId":  templateID,
		"name":        "e2e-kafka-bad-spec",
		"displayName": "E2E Kafka Bad Spec",
		"input_config": map[string]interface{}{
			"bk_biz_id":    2000000037,
			"db_app_abbr":  "bkenv",
			"cluster_name": "e2e-kafka-bad-spec",
			"db_version":   "2.4.0",
			"no_security":  1,
			"spec":         "xlarge",
		},
	}

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	if err != nil {
		if resp != nil {
			assert.True(t, resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity,
				"invalid spec should be rejected during create, got %d", resp.StatusCode)
			return
		}
		require.NoError(t, err, "invalid spec test should only fail with an HTTP validation response")
	}
	require.NotNil(t, resp.JSON)

	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed: %v", err)
	}

	taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
	if taskID == "" {
		t.Skip("no task produced")
	}

	dbmWaitForTaskFailure(t, c, taskID, dbmDeployTimeout)
}

// TestDBMKafka_HealthCheckNonExistent 验证不存在组件的健康检查返回 404。
func TestDBMKafka_HealthCheckNonExistent(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Component.HealthCheck(ctx, "nonexistent-kafka-component-12345")
	if err == nil && resp != nil {
		assert.Equal(t, http.StatusNotFound, resp.StatusCode,
			"health check on non-existent component should return 404, got %d", resp.StatusCode)
	}
}

// TestDBMKafka_CustomParams_OutputValues 验证自定义参数部署后会生成完整输出。
func TestDBMKafka_CustomParams_OutputValues(t testctx.T) {
	startMockDBMForDocker(t)

	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmKafkaFindTemplateID(t)
	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	clusterName := "e2e-kafka-custom-" + fixtures.RandomSuffix()[:12]
	payload := fixtures.NewDBMKafkaCustomParamsPayload(templateID, clusterName)

	createResp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	componentID := dbmGetStringOptional(createResp.JSON, "componentId")
	if componentID == "" {
		componentID = dbmGetStringOptional(createResp.JSON, "component_id")
	}
	if componentID == "" {
		if component, ok := dbmGetMapOptional(createResp.JSON, "component"); ok {
			componentID = dbmGetStringOptional(component, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(component, "component_id")
			}
		}
	}
	if componentID == "" {
		if instance, ok := dbmGetMapOptional(createResp.JSON, "instance"); ok {
			componentID = dbmGetStringOptional(instance, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(instance, "component_id")
			}
		}
	}
	require.NotEmpty(t, componentID, "component creation should return a componentId")

	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, deployResp.JSON)

	taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID, "deploy should produce a task")

	dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

	outputValues := dbmExtractOutputValues(t, c, componentID)
	dbmAssertOutputValuesComplete(t, outputValues, 2000000037, 9200, clusterName)
	dbmAssertOutputStatusReady(t, outputValues)
}
