// Package component contains E2E coverage for component APIs.
package component

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestClusterManaged_FullLifecycle documents the managed cluster scenario placeholder.
func TestClusterManaged_FullLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := clusterManagedFindTemplateID(t, c, ctx)
	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)
	componentID := clusterManagedCreateComponent(t, c, ctx, spaceID, envID, templateID)

	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	require.NotNil(t, resp.JSON)

	taskID := dbmExtractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID, "deploy should produce a task")
	clusterManagedWaitForTaskSuccess(t, c, taskID, clusterManagedDeployTimeout)

	outputValuesAfterDeploy := dbmExtractOutputValues(t, c, componentID)
	clusterManagedAssertRunningOutputValues(t, outputValuesAfterDeploy)

	resp, err = c.Component.SyncStatus(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	outputValuesAfterSync := dbmExtractOutputValues(t, c, componentID)
	clusterManagedAssertRunningOutputValues(t, outputValuesAfterSync)
}

const clusterManagedDeployTimeout = 35 * time.Second

func clusterManagedFindTemplateID(t testctx.T, c *client.Client, ctx context.Context) string {
	t.Helper()

	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	require.NotNil(t, resp.JSON)

	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates = dbmGetSliceOptional(resp.JSON, key)
		if templates != nil {
			break
		}
	}
	if templates == nil {
		t.Skip("no templates found in system space, cluster template may not be registered")
	}

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		componentType := dbmGetStringOptional(tpl, "componentType")
		if componentType == "" {
			componentType = dbmGetStringOptional(tpl, "component_type")
		}
		if provider == "system" && componentType == "cluster" {
			templateID := dbmGetStringOptional(tpl, "templateId")
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "template_id")
			}
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "id")
			}
			if templateID != "" {
				return templateID
			}
		}
	}

	t.Skip("system cluster template not found in system space")
	return ""
}

func clusterManagedCreateComponent(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	spaceID, envID, templateID string,
) string {
	t.Helper()

	suffix := fixtures.RandomSuffix()
	payload := map[string]interface{}{
		"name":         fmt.Sprintf("e2eCluster%s", suffix[:12]),
		"displayName":  "E2E Managed Cluster",
		"templateId":   templateID,
		"componentRef": fmt.Sprintf("cluster-%s", suffix[:8]),
		"description":  "E2E managed cluster component with mock BCS",
		"inputConfig": map[string]interface{}{
			"project_id":    "e2e-project",
			"business_id":   "100148",
			"creator":       "e2e-user",
			"cluster_name":  fmt.Sprintf("e2e-managed-%s", suffix[:12]),
			"environment":   "stag",
			"region":        "ap-nanjing",
			"vpc_id":        "vpc-e2e-mock",
			"version":       "1.30.0",
			"nodes":         []string{"10.0.0.11"},
			"instance_type": "managed",
		},
	}

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.True(t, resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated,
		"expected 200 or 201, got %d", resp.StatusCode)

	componentID := extractComponentID(resp.JSON)
	require.NotEmpty(t, componentID, "component creation should return a componentId")
	return componentID
}

func extractComponentID(payload map[string]interface{}) string {
	componentID := dbmGetStringOptional(payload, "componentId")
	if componentID == "" {
		componentID = dbmGetStringOptional(payload, "component_id")
	}
	for _, key := range []string{"component", "instance"} {
		if componentID != "" {
			break
		}
		if nested, ok := dbmGetMapOptional(payload, key); ok {
			componentID = dbmGetStringOptional(nested, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(nested, "component_id")
			}
			if componentID == "" {
				componentID = dbmGetStringOptional(nested, "id")
			}
		}
	}
	return componentID
}

func clusterManagedWaitForTaskSuccess(t testctx.T, c *client.Client, taskID string, timeout time.Duration) {
	t.Helper()

	ctx := context.Background()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := c.Task.Get(ctx, taskID)
		if err != nil {
			require.NoError(t, err)
			return
		}

		task := dbmGetMap(t, resp.JSON, "task")
		status := dbmGetString(t, task, "status")
		switch status {
		case "success", "succeeded":
			return
		case "failed", "error":
			clusterManagedFailTaskWithSteps(t, c, taskID, status)
			return
		default:
			t.Logf("Waiting for task %s, current status: %s", taskID, status)
		}
		time.Sleep(dbmPollInterval)
	}

	require.Failf(t, "task timeout", "task %s did not succeed after %v", taskID, timeout)
}

func clusterManagedFailTaskWithSteps(t testctx.T, c *client.Client, taskID, status string) {
	t.Helper()

	resp, err := c.Task.GetWithSteps(context.Background(), taskID)
	if err != nil || resp == nil || resp.JSON == nil {
		require.Failf(t, "task failed", "task %s status: %s", taskID, status)
		return
	}
	require.Failf(t, "task failed", "task %s status: %s, details: %v", taskID, status, resp.JSON)
}

func clusterManagedAssertRunningOutputValues(t testctx.T, outputValues map[string]interface{}) {
	t.Helper()

	clusterManagedAssertCommonOutputValues(t, outputValues)
	statusMap := clusterManagedStatusMap(t, outputValues)
	assert.True(t, dbmGetBoolOptional(statusMap, "ready"), "status.ready should be true after mock BCS reaches RUNNING")
	assert.Equal(t, "RUNNING", dbmGetStringOptional(statusMap, "phase"))
}

func clusterManagedAssertCommonOutputValues(t testctx.T, outputValues map[string]interface{}) {
	t.Helper()

	require.NotEmpty(t, dbmGetStringOptional(outputValues, "cluster_id"), "output should contain cluster_id")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "task_id"), "output should contain task_id")
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "task_status"), "output should contain task_status")
}

func clusterManagedStatusMap(t testctx.T, outputValues map[string]interface{}) map[string]interface{} {
	t.Helper()

	statusMap, ok := dbmGetMapOptional(outputValues, "status")
	require.True(t, ok, "output should contain status object")
	return statusMap
}
