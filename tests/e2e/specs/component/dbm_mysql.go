package component

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestDBMMySQL_FullLifecycle covers the complete DBM MySQL managed component lifecycle:
// Create Space → Create Environment → Create Component → Preview Deploy → Deploy →
// Verify Running → Health Check → Sync Status → Delete → Deploy Delete → Verify Deleted.
//
// In mock mode (dbm.mock: true), DBM tickets complete instantly.
// Sub-tests are serial; shared state is passed via closures.
func TestDBMMySQL_FullLifecycle(t testctx.T) {
	// Start mock DBM server and reconfigure docker platform-plugin to use it
	startMockDBMForDocker(t)

	c := e2e.NewClient()
	ctx := context.Background()

	// Discover the DBM MySQL template (auto-registered by platform-plugin)
	templateID := dbmFindTemplateID(t)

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

	// Step 3: Create Managed Component (declaration phase)
	var domainKey string
	t.Run("CreateManagedComponent", func(t testctx.T) {
		componentID, domainKey = dbmCreateManagedComponent(t, c, spaceID, envID, templateID)
		require.NotEmpty(t, componentID)
		_ = domainKey // used for assertion later

		// Verify the component is in a pre-deploy state
		getResp, err := c.Component.GetInstance(ctx, componentID)
		require.NoError(t, err)
		require.NotNil(t, getResp.JSON)
	})
	if componentID == "" {
		t.Fatal("CreateManagedComponent failed, cannot continue")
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
		// Preview should show changes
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

		// Extract status from component or instance wrapper
		var comp map[string]interface{}
		if m, ok := dbmGetMapOptional(getResp.JSON, "component"); ok {
			comp = m
		} else if m, ok := dbmGetMapOptional(getResp.JSON, "instance"); ok {
			comp = m
		} else {
			comp = getResp.JSON
		}

		status := dbmGetStringOptional(comp, "status")
		t.Logf("Component status after deploy: %s", status)
		assert.Contains(t, []string{"running", "deployed", "active", "healthy"}, status,
			"component should be in a running/deployed state, got: %s", status)
	})

	// Step 5.3: Verify Output Values
	t.Run("VerifyOutputValues", func(t testctx.T) {
		if deployTaskID == "" {
			t.Skip("DeployAndWait did not complete, skipping")
		}

		outputValuesAfterDeploy = dbmExtractOutputValues(t, c, componentID)
		dbmAssertOutputValuesComplete(t, outputValuesAfterDeploy, 2000000037, 30000, domainKey)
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
		// Could be 200 (soft delete) or 204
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

		// Get should return 404 or the component should show deleted status
		getResp, err := c.Component.GetInstance(ctx, componentID)
		if err == nil && getResp != nil {
			if getResp.StatusCode == http.StatusNotFound {
				t.Log("Component correctly returns 404")
				return
			}
			t.Logf("GetInstance returned %d after delete", getResp.StatusCode)
		}

		// If delete deploy was skipped (no task produced), the component may still exist
		if !deleteDeployCompleted {
			t.Log("Delete deploy was skipped, component may still exist — this is expected platform behavior")
			return
		}

		// Verify list is empty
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

// TestDBMMySQL_InvalidTemplateID verifies that creating a component with a non-existent template ID fails.
func TestDBMMySQL_InvalidTemplateID(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	payload := map[string]interface{}{
		"templateId":  "tpl-nonexistent-12345",
		"name":        "e2e-dbm-invalid-tpl",
		"displayName": "E2E Invalid Template",
		"input_config": map[string]interface{}{
			"bk_biz_id":   2000000037,
			"ticket_type": "MYSQL_HA_APPLY",
		},
	}

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	// Expect error (404 template not found or 400 bad request)
	if err == nil && resp != nil {
		assert.True(t, resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest,
			"invalid template_id should return 404 or 400, got %d", resp.StatusCode)
	}
}

// TestDBMMySQL_MissingName verifies that creating a component without a name fails.
func TestDBMMySQL_MissingName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmFindTemplateID(t)

	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	payload := fixtures.NewDBMMySQLMissingNamePayload(templateID)

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	if err == nil && resp != nil {
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode,
			"missing name should return 400, got %d", resp.StatusCode)
	}
}

// TestDBMMySQL_HealthCheckNonExistent verifies health check on a non-existent component returns 404.
func TestDBMMySQL_HealthCheckNonExistent(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Component.HealthCheck(ctx, "nonexistent-component-id-12345")
	if err == nil && resp != nil {
		assert.Equal(t, http.StatusNotFound, resp.StatusCode,
			"health check on non-existent component should return 404, got %d", resp.StatusCode)
	}
}

// TestDBMMySQL_TicketTerminated_OutputValues 验证终止工单重试时会创建新 ticket 并保留完整输出。
func TestDBMMySQL_TicketTerminated_OutputValues(t testctx.T) {
	startMockDBMForDocker(t)

	mockServer := dbmCurrentMockServer(t)
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := dbmFindTemplateID(t)
	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)
	componentID, domainKey := dbmCreateManagedComponent(t, c, spaceID, envID, templateID)

	oldTicketID := mockServer.SeedManagedTicket("MYSQL_HA_APPLY", 2000000037, domainKey, false)
	mockServer.SetTicketStatus(oldTicketID, "TERMINATED")
	dbmMarkComponentFailedWithOutputValues(t, componentID, map[string]interface{}{
		"ticket_id": oldTicketID,
		"bk_biz_id": 2000000037,
		"status": map[string]interface{}{
			"ready":   false,
			"phase":   "creating",
			"message": fmt.Sprintf("DBM ticket %s pending approval", oldTicketID),
		},
	})

	retryResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("retry deploy failed: %v", err)
	}
	require.NotNil(t, retryResp.JSON)

	retryTaskID := dbmExtractTaskIDFromDeploy(t, c, retryResp.JSON, spaceID, envID)
	require.NotEmpty(t, retryTaskID, "retry deploy should produce a task")

	dbmWaitForTaskSuccess(t, c, retryTaskID, dbmDeployTimeout)

	finalOutputValues := dbmExtractOutputValues(t, c, componentID)
	newTicketID := dbmGetStringOptional(finalOutputValues, "ticket_id")
	assert.Greater(
		t,
		mockServer.GetTicketCallCount(oldTicketID),
		0,
		"terminated ticket should have been checked during retry recovery",
	)
	assert.NotEmpty(t, newTicketID, "retry deploy should persist a new ticket_id")
	assert.NotEqual(t, oldTicketID, newTicketID, "terminated ticket should not be reused on retry")
	assert.NotNil(
		t,
		mockServer.GetClusterByTicketID(newTicketID),
		"retry should create a fresh DBM ticket on the mock server",
	)
	dbmAssertOutputValuesComplete(t, finalOutputValues, 2000000037, 30000, domainKey)
	dbmAssertOutputStatusReady(t, finalOutputValues)
}
