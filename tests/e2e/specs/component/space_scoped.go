package component

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestSpaceScoped_AC001_CreateAndList verifies space admin can create and list space-scoped components.
func TestSpaceScoped_AC001_CreateAndList(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	name := fmt.Sprintf("ssc_%s", fixtures.RandomSuffix())
	createResp, err := client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        name,
		"displayName": "E2E Space Scoped",
		"inputConfig": map[string]interface{}{},
	})
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")
	require.NotEmpty(t, componentID)
	envID, _ := instance["environmentId"].(string)
	require.Empty(t, envID)

	listResp, err := client.Component.ListSpaceScopedComponents(ctx, spaceID, 1, 20)
	require.NoError(t, err)
	instances, ok := listResp.JSON["instances"].([]interface{})
	require.True(t, ok)
	found := false
	for _, item := range instances {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if getString(t, m, "componentId") == componentID {
			found = true
			break
		}
	}
	require.True(t, found, "created space-scoped component should appear in list")

	getResp, err := client.Component.GetSpaceScopedComponent(ctx, spaceID, componentID)
	require.NoError(t, err)
	got := getMap(t, getResp.JSON, "instance")
	require.Equal(t, componentID, getString(t, got, "componentId"))
}

// TestSpaceScoped_AC002_DeleteBlockedByReference documents that delete protection
// for SharedRefs is covered by unit tests (no write API this release).
func TestSpaceScoped_AC002_DeleteBlockedByReference(t testctx.T) {
	t.Helper()
	// AC-002: Service-layer unit test TestSpaceScopedComponent_Delete_BlockedByReference.
}

// TestSpaceScoped_AC003_DeleteBlockedByDerived documents that delete protection
// for DerivedInstances is covered by unit tests (derivation API remains stub).
func TestSpaceScoped_AC003_DeleteBlockedByDerived(t testctx.T) {
	t.Helper()
	// AC-003: Service-layer unit test TestSpaceScopedComponent_Delete_BlockedByDerivedInstance.
}

// TestSpaceScoped_AC004_DeleteSuccess verifies delete succeeds when no blockers exist.
func TestSpaceScoped_AC004_DeleteSuccess(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	name := fmt.Sprintf("ssc_del_%s", fixtures.RandomSuffix())
	createResp, err := client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        name,
		"displayName": "E2E Space Scoped Delete",
		"inputConfig": map[string]interface{}{},
	})
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")

	_, err = client.Component.DeleteSpaceScopedComponent(ctx, spaceID, componentID)
	require.NoError(t, err)
}

// TestSpaceScoped_AC005_UpdateSuccess verifies space admin can update config.
func TestSpaceScoped_AC005_UpdateSuccess(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	name := fmt.Sprintf("ssc_upd_%s", fixtures.RandomSuffix())
	createResp, err := client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        name,
		"displayName": "before",
		"inputConfig": map[string]interface{}{},
	})
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")

	updateResp, err := client.Component.UpdateSpaceScopedComponent(ctx, spaceID, componentID, map[string]interface{}{
		"displayName": "after",
	})
	require.NoError(t, err)
	updated := getMap(t, updateResp.JSON, "instance")
	require.Equal(t, "after", getString(t, updated, "displayName"))
}

// TestSpaceScoped_ACS01_DerivationBoundary documents that derivation RPCs remain stub
// while delete protection already understands derived_instances.
func TestSpaceScoped_ACS01_DerivationBoundary(t testctx.T) {
	t.Helper()
	// AC-S01: covered by delete-protection unit tests + unchanged CreateDerivedInstance stub.
}
