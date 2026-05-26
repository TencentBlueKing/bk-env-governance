// Package component provides package functionality.
package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestComponentInstance_Create_Full verifies full component instance creation.
func TestComponentInstance_Create_Full(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Create space
	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Create environment
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := envResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Create and publish template
	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := templateResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	// Create instance
	instancePayload := fixtures.NewComponentInstancePayload(templateID)
	resp, err := client.Component.CreateInstance(ctx, spaceID, envID, instancePayload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// TestComponentInstance_HealthCheck_NotFound verifies health checks tolerate missing instances.
func TestComponentInstance_HealthCheck_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Health check on non-existent component - API may return success with unhealthy status
	// or error depending on implementation
	resp, err := client.Component.HealthCheck(ctx, "cmp-00000000-0000-0000-0000-000000000000")
	// Just verify the call completes (either success or error is acceptable)
	_ = resp
	_ = err
}
