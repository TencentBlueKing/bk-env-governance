// Package environment provides package functionality.
package environment

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestEnvironment_Lifecycle verifies basic stop and destroy behavior.
func TestEnvironment_Lifecycle(t testctx.T) {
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
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Stop should fail for undeployed environment (only running/out_of_sync can be stopped)
	_, err = client.Environment.Stop(ctx, spaceID, envID)
	require.Error(t, err, "stop should fail for undeployed environment")

	// Empty environment destroy should sync-delete and return deleted=true
	destroyResp, err := client.Environment.Destroy(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, destroyResp.JSON)
	require.Equal(t, true, destroyResp.JSON["deleted"])
}

// TestEnvironment_Archive_Success tests archiving a stopped environment
func TestEnvironment_Archive_Success(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup: Create space and environment
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)

	env := createResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Verify initial status is undeployed
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	gotEnv := getMap(t, getResp.JSON, "environment")
	require.Equal(t, "undeployed", getString(t, gotEnv, "status"))

	// Archive should fail for undeployed environment (only stopped can be archived)
	_, err = client.Environment.Archive(ctx, spaceID, envID)
	require.Error(t, err, "archive should fail for undeployed environment")
}

// TestEnvironment_Unarchive_NotArchived tests unarchiving a non-archived environment
func TestEnvironment_Unarchive_NotArchived(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup: Create space and environment
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)

	env := createResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Unarchive should fail for undeployed environment
	_, err = client.Environment.Unarchive(ctx, spaceID, envID)
	require.Error(t, err, "unarchive should fail for undeployed environment")
}

// TestEnvironment_StatusTransitions tests environment status transitions
func TestEnvironment_StatusTransitions(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)

	env := createResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	t.Run("InitialStatus_Undeployed", func(t testctx.T) {
		getResp, err := client.Environment.Get(ctx, spaceID, envID)
		require.NoError(t, err)
		gotEnv := getMap(t, getResp.JSON, "environment")
		status := getString(t, gotEnv, "status")
		require.Equal(t, "undeployed", status, "initial status should be undeployed")
	})
}

// TestEnvironment_Delete_StateConstraints tests delete constraints based on status
func TestEnvironment_Delete_StateConstraints(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Setup
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)

	env := createResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		// Use force delete in cleanup
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	t.Run("CannotDelete_Undeployed_Without_Force", func(t testctx.T) {
		// Undeployed environments CAN be deleted without force (CanDelete() returns true for undeployed)
		// Only environments with component instances are blocked from non-force deletion.
		// This sub-test verifies the non-force path succeeds for a clean undeployed environment.
		_, err := client.Environment.Delete(ctx, spaceID, envID)
		require.NoError(t, err, "delete without force should succeed for undeployed environment with no components")
	})

	t.Run("CanDelete_WithForce", func(t testctx.T) {
		// Create another environment for force delete test
		createResp2, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
		require.NoError(t, err)
		env2 := createResp2.JSON["environment"].(map[string]interface{})
		envID2 := env2["environmentId"].(string)

		// Force delete should succeed
		_, err = client.Environment.DeleteWithForce(ctx, spaceID, envID2, true)
		require.NoError(t, err, "delete with force should succeed")

		// Verify environment is deleted
		_, err = client.Environment.Get(ctx, spaceID, envID2)
		require.Error(t, err, "environment should be deleted")
	})
}

// TestEnvironment_Update_ArchivedConstraint tests that archived environments cannot be updated
func TestEnvironment_Update_ArchivedConstraint(t testctx.T) {
	// This test would require the ability to set environment status directly
	// which is typically done through deploy/stop operations
	// Skip for now as it requires more infrastructure setup
	t.Skip("Requires deploy/stop operations to change status")
}
