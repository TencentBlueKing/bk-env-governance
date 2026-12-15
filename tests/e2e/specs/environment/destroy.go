package environment

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	componentspec "github.com/Tencent/bk-env-governance/tests/e2e/specs/component"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestEnvironment_Destroy_Story136926743 covers Gateway/CLI critical destroy paths.
func TestEnvironment_Destroy_Story136926743(t testctx.T) {
	t.Helper()
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// 1) Empty environment sync delete via Destroy
	emptyName := "destroy-empty-" + fixtures.RandomSuffix()
	emptyCreate, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        emptyName,
		"displayName": "Destroy Empty",
	})
	require.NoError(t, err)
	emptyID := getString(t, getMap(t, emptyCreate.JSON, "environment"), "environmentId")
	emptyDestroy, err := client.Environment.Destroy(ctx, spaceID, emptyID)
	require.NoError(t, err)
	require.Equal(t, true, emptyDestroy.JSON["deleted"])
	_, err = client.Environment.Get(ctx, spaceID, emptyID)
	require.Error(t, err)

	// 2) Dry-run has zero side effects
	dryName := "destroy-dry-" + fixtures.RandomSuffix()
	dryCreate, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        dryName,
		"displayName": "Destroy DryRun",
	})
	require.NoError(t, err)
	dryID := getString(t, getMap(t, dryCreate.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, dryID, true)
	})
	dryResp, err := client.Environment.DestroyWithOptions(ctx, spaceID, dryID, map[string]interface{}{
		"dryRun": true,
	})
	require.NoError(t, err)
	require.Equal(t, true, dryResp.JSON["dryRun"])
	require.Equal(t, false, dryResp.JSON["deleted"])
	_, err = client.Environment.Get(ctx, spaceID, dryID)
	require.NoError(t, err)

	// 3) Delete without force rejects when components exist; Destroy returns taskId
	compEnvName := "destroy-comp-" + fixtures.RandomSuffix()
	compEnvCreate, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        compEnvName,
		"displayName": "Destroy With Components",
	})
	require.NoError(t, err)
	compEnvID := getString(t, getMap(t, compEnvCreate.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Destroy(ctx, spaceID, compEnvID)
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, compEnvID, true)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpec(templateID, "mysql-main"),
	}
	_, err = client.Environment.SaveCanvas(ctx, spaceID, compEnvID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, delErr := client.Environment.Delete(ctx, spaceID, compEnvID)
	require.Error(t, delErr, "delete without force should reject when components exist")

	destroyResp, err := client.Environment.Destroy(ctx, spaceID, compEnvID)
	require.NoError(t, err)
	// Never-deployed canvas components may be pruned then sync-deleted (deleted=true);
	// deployed managed components return a non-empty delete taskId.
	deleted, _ := destroyResp.JSON["deleted"].(bool)
	taskID, _ := destroyResp.JSON["taskId"].(string)
	require.True(t, deleted || taskID != "", "destroy should sync-delete or return deleteTaskId")
	if !deleted {
		require.NotEmpty(t, taskID)
		deadline := time.Now().Add(2 * time.Minute)
		for time.Now().Before(deadline) {
			_, gErr := client.Environment.Get(ctx, spaceID, compEnvID)
			if gErr != nil {
				break
			}
			time.Sleep(2 * time.Second)
		}
	} else {
		_, gErr := client.Environment.Get(ctx, spaceID, compEnvID)
		require.Error(t, gErr, "sync-deleted environment should be gone")
	}

	// 4) Viewer without env:delete is rejected
	viewer := e2e.NewViewerClient()
	deniedEnvName := "destroy-denied-" + fixtures.RandomSuffix()
	deniedCreate, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        deniedEnvName,
		"displayName": "Destroy Denied",
	})
	require.NoError(t, err)
	deniedID := getString(t, getMap(t, deniedCreate.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, deniedID, true)
	})
	denied, err := viewer.Environment.Destroy(ctx, spaceID, deniedID)
	require.Error(t, err)
	require.NotNil(t, denied)
	require.Equal(t, 403, denied.StatusCode)

	// 5) CLI delete -f -y for empty environment
	cliEnvName := "destroy-cli-" + fixtures.RandomSuffix()
	cliCreate, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        cliEnvName,
		"displayName": "Destroy CLI",
	})
	require.NoError(t, err)
	cliEnvID := getString(t, getMap(t, cliCreate.JSON, "environment"), "environmentId")
	manifest := fmt.Sprintf("version: \"1\"\nkind: Environment\nmetadata:\n  name: %s\ncomponents: []\n", cliEnvName)
	cliResult, err := componentspec.RunCLI(ctx, componentspec.CLIRequest{
		Server: e2e.BaseURL(),
		Token:  e2e.AdminToken(),
		Space:  spaceID,
		Args:   []string{"delete", "-y"},
		YAML:   []byte(manifest),
	})
	require.NoError(t, err)
	require.Equal(t, 0, cliResult.ExitCode)
	require.Contains(t, cliResult.Stdout, "deleted")
	_, err = client.Environment.Get(ctx, spaceID, cliEnvID)
	require.Error(t, err)
}
