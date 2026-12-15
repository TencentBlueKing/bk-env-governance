package component

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestDBMES_FullLifecycle 覆盖 DBM ES managed 组件的完整生命周期。
func TestDBMES_FullLifecycle(t testctx.T) {
	startMockDBMForDocker(t)
	c := e2e.NewClient()
	ctx := context.Background()
	templateID := dbmESFindTemplateID(t)

	spaceResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space := dbmGetMap(t, spaceResp.JSON, "space")
	spaceID := dbmGetStringOptional(space, "spaceId")
	if spaceID == "" {
		spaceID = dbmGetStringOptional(space, "space_id")
	}
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	envResp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := dbmGetMap(t, envResp.JSON, "environment")
	envID := dbmGetStringOptional(env, "environmentId")
	if envID == "" {
		envID = dbmGetStringOptional(env, "environment_id")
	}
	require.NotEmpty(t, envID)
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true) })

	clusterName := fmt.Sprintf("e2e-es-%s", fixtures.RandomSuffix()[:12])
	createResp, err := c.Component.CreateInstance(
		ctx,
		spaceID,
		envID,
		fixtures.NewDBMESManagedPayload(templateID, clusterName),
	)
	require.NoError(t, err)
	require.True(t, createResp.StatusCode == http.StatusOK || createResp.StatusCode == http.StatusCreated)
	componentID := dbmExtractComponentID(createResp.JSON)
	require.NotEmpty(t, componentID, "component creation should return a componentId")

	previewResp, err := c.Environment.PreviewDeploy(ctx, spaceID, envID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, previewResp.StatusCode)

	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy failed (infrastructure may not be available): %v", err)
	}
	taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID)
	dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

	output := dbmExtractOutputValues(t, c, componentID)
	dbmAssertOutputValuesComplete(t, output, 2000000037, 9200, clusterName)
	dbmAssertOutputStatusReady(t, output)

	healthResp, err := c.Component.HealthCheck(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, healthResp.JSON)

	deleteResp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	assert.True(t, deleteResp.StatusCode == http.StatusOK || deleteResp.StatusCode == http.StatusNoContent)

	deleteDeployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy delete failed: %v", err)
	}
	deleteTaskID := dbmExtractTaskIDFromDeploy(t, c, deleteDeployResp.JSON, spaceID, envID)
	if deleteTaskID == "" {
		t.Log("delete deploy produced no task; component remains pending platform reconciliation")
		return
	}
	dbmWaitForTaskSuccess(t, c, deleteTaskID, dbmDeleteTimeout)

	listResp, err := c.Component.ListInstances(ctx, spaceID, envID, 1, 100)
	require.NoError(t, err)
	if total, ok := listResp.JSON["total"].(float64); ok {
		assert.Equal(t, float64(0), total)
	}
}

func dbmESFindTemplateID(t testctx.T) string {
	t.Helper()
	resp, err := e2e.NewClient().Component.ListTemplates(context.Background(), "-", 1, 100)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	for _, key := range []string{"templates", "items", "component_templates"} {
		for _, raw := range dbmGetSliceOptional(resp.JSON, key) {
			template, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			componentType := dbmGetStringOptional(template, "componentType")
			if componentType == "" {
				componentType = dbmGetStringOptional(template, "component_type")
			}
			if dbmGetStringOptional(template, "provider") != "dbm" || componentType != "es" {
				continue
			}
			for _, idKey := range []string{"templateId", "template_id", "id"} {
				if templateID := dbmGetStringOptional(template, idKey); templateID != "" {
					return templateID
				}
			}
		}
	}
	t.Skip("DBM ES template not found in system space")
	return ""
}
