// Package environment provides package functionality.
package environment

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestEnvironment_Deploy verifies a created environment can start deployment.
func TestEnvironment_Deploy(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	env := createResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Deploy the created environment
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
}

// TestEnvironment_Deploy_PruneFailedComponent tests the bug fix for initial deploy failure:
// When a component's first deploy fails (Status=failed, InputConfig=empty, OutputValues=empty),
// it should be pruned (DB-deleted) on the next deploy after being removed from canvas,
// rather than triggering a delete task with empty config that fails validation.
//
// TODO: This test requires a component type or plugin that can be reliably triggered to fail
// on first deploy without producing any OutputValues. Until that mechanism is available in
// the e2e infrastructure, the test is skipped.
func TestEnvironment_Deploy_PruneFailedComponent(t testctx.T) {
	t.Skip("TODO: requires a controllable-failure component/plugin in e2e infrastructure. " +
		"The unit tests in internal/environment/ cover this bug fix: " +
		"TestDeployEnvironment_PrunesFailedPendingRemove and TestDeployEnvironment_KeepsDeleteWhenOutputExists.")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Step 1: Add a component configured to fail on first deploy.
	// (Requires a template backed by a plugin that fails when given invalid config.)
	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpec(templateID, "will-fail"),
	}
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	// Step 2: Deploy → expect failure
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	waitForEnvironmentStatus(t, client, spaceID, envID, "failed", 60*time.Second)

	// Step 3: Remove the failed component from canvas (simulate user deleting it)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)

	// Step 4: Re-deploy → should succeed (failed component pruned, no delete task with empty config)
	deployResp, err := client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err, "re-deploy after removing failed component should not fail")

	// No delete task should be created (failed component was pruned, not sent to plugin)
	if deployResp.JSON != nil {
		deleteTaskID, _ := deployResp.JSON["deleteTaskId"].(string)
		require.Empty(t, deleteTaskID, "expected no delete task for pruned failed component")
	}
}
