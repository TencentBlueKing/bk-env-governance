package component

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

// TestRainbowApp_Create_Success deploys a rainbow_app component and verifies app_id output.
func TestRainbowApp_Create_Success(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := rainbowFindTemplateID(t)
	if templateID == "" {
		return
	}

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

	componentID := rainbowCreateManagedComponent(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_name": fmt.Sprintf("e2e-rainbow-%s", fixtures.RandomSuffix()[:8]),
	})
	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	outputValues := rainbowExtractOutputValues(t, c, componentID)
	appID := dbmGetStringOptional(outputValues, "app_id")
	require.NotEmpty(t, appID, "deployed rainbow_app should output app_id")
	_, hasWriteback := outputValues["_config_writeback"]
	require.False(t, hasWriteback, "output_values must not contain _config_writeback")

	mock := setup.CurrentMockRainbowServer()
	require.NotNil(t, mock, "rainbow mock server should be available")
	last := mock.LastRequest()
	require.NotNil(t, last)
	require.Equal(t, "e2e/dept/path", last["dept"], "CreateAppReq should carry dept from QueryDeptListReq")

	mergedManagers, _ := last["project_managers"].(string)
	require.NotEmpty(t, mergedManagers, "CreateAppReq should carry merged project_managers")
	inputConfig := rainbowExtractInputConfig(t, c, componentID)
	require.Equal(t, mergedManagers, dbmGetStringOptional(inputConfig, "project_managers"),
		"instance inputConfig.project_managers should match the value sent to Rainbow")
}

// TestRainbowApp_Create_DeptQueryFailure_Continues creates successfully when QueryDeptListReq fails.
func TestRainbowApp_Create_DeptQueryFailure_Continues(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	mock := setup.CurrentMockRainbowServer()
	require.NotNil(t, mock, "rainbow mock server should be available")
	mock.SetDeptResponse(301, "Error 1064 (42000): SQL syntax", []map[string]any{})
	t.Cleanup(func() { mock.ResetDeptResponse() })

	templateID := rainbowFindTemplateID(t)
	if templateID == "" {
		return
	}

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

	componentID := rainbowCreateManagedComponent(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_name": fmt.Sprintf("e2e-rainbow-deptfail-%s", fixtures.RandomSuffix()[:8]),
	})
	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	outputValues := rainbowExtractOutputValues(t, c, componentID)
	appID := dbmGetStringOptional(outputValues, "app_id")
	require.NotEmpty(t, appID, "create should succeed even when dept query fails")

	last := mock.LastRequest()
	require.NotNil(t, last)
	_, hasDept := last["dept"]
	require.False(t, hasDept, "CreateAppReq should omit dept when QueryDeptListReq fails")
}

// TestRainbowApp_Create_ValidationFailure rejects create when required app_name is empty.
func TestRainbowApp_Create_ValidationFailure(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := rainbowFindTemplateID(t)
	if templateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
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

	componentID := rainbowCreateManagedComponent(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_name": "",
	})
	rainbowWaitDeployFailed(t, c, spaceID, envID)

	instResp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	inst := dbmGetMap(t, instResp.JSON, "instance")
	status := dbmGetStringOptional(inst, "status")
	if status == "" {
		status = dbmGetStringOptional(inst, "phase")
	}
	require.Contains(t, []string{"failed", "Failed", "error", "Error"}, status,
		"empty app_name should fail validation and leave component failed")
}

// TestRainbowApp_UnsupportedActions returns backend-not-supported for update/delete/get/health_check.
//
// Assertions go through plugin execute (not environment redeploy): task-server treats
// OPERATION_NOT_SUPPORTED as a lifecycle skip for update, but delete is a hard failure.
func TestRainbowApp_UnsupportedActions(t testctx.T) {
	if rainbowFindTemplateID(t) == "" {
		return
	}

	config := map[string]interface{}{
		"component_type": "rainbow_app",
		"provider":       "system",
		"app_id":         "app-e2e-unsupported",
	}

	for _, action := range []string{"update", "delete", "get", "health_check"} {
		result := rainbowExecutePluginAction(t, action, "cmp-rainbow-unsupported", config)
		require.False(t, result.Success, "action %s should fail", action)
		require.Equal(t, "OPERATION_NOT_SUPPORTED", result.ErrorCode,
			"action %s errorCode", action)
		require.Contains(t, result.ErrorMessage, "后台暂未支持",
			"action %s errorMessage", action)
	}
}

// TestRainbowApp_Delete_PublishFails ensures canvas remove + deploy fails instead of
// silently dropping the platform instance while the Rainbow project remains.
func TestRainbowApp_Delete_PublishFails(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	templateID := rainbowFindTemplateID(t)
	if templateID == "" {
		return
	}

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

	componentID := rainbowCreateManagedComponent(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_name": fmt.Sprintf("e2e-rainbow-del-%s", fixtures.RandomSuffix()[:8]),
	})
	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	_, err = c.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	rainbowWaitDeployFailed(t, c, spaceID, envID)

	instResp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	inst := dbmGetMap(t, instResp.JSON, "instance")
	status := dbmGetStringOptional(inst, "status")
	if status == "" {
		status = dbmGetStringOptional(inst, "phase")
	}
	require.Contains(t, []string{"failed", "Failed", "error", "Error"}, status,
		"unsupported rainbow delete must fail the deploy and keep the instance")
}
