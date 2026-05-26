// Package component provides package functionality.
package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestComponentTemplate_CRUD tests the basic CRUD operations for Component Template.
func TestComponentTemplate_CRUD(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create a space first
	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Act: Create template (register)
	createPayload := fixtures.NewComponentTemplatePayload()
	createResp, err := client.Component.RegisterTemplate(ctx, spaceID, createPayload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	// Assert: Get template ID from response
	template := getMap(t, createResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	require.NotEmpty(t, templateID)
	require.Equal(t, createPayload["name"], getString(t, template, "name"))
	require.Equal(t, createPayload["displayName"], getString(t, template, "displayName"))

	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Get template
	getResp, err := client.Component.GetTemplate(ctx, templateID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)

	// Assert: Verify get response
	gotTemplate := getMap(t, getResp.JSON, "template")
	require.Equal(t, templateID, getString(t, gotTemplate, "templateId"))
	require.Equal(t, createPayload["name"], getString(t, gotTemplate, "name"))

	// Act: Update template
	updatePayload := fixtures.NewComponentTemplateUpdatePayload()
	updateResp, err := client.Component.UpdateTemplate(ctx, templateID, updatePayload)
	require.NoError(t, err)
	require.NotNil(t, updateResp.JSON)

	// Assert: Verify update response
	updatedTemplate := getMap(t, updateResp.JSON, "template")
	require.Equal(t, updatePayload["displayName"], getString(t, updatedTemplate, "displayName"))
	require.Equal(t, updatePayload["description"], getString(t, updatedTemplate, "description"))

	// Act: List templates
	listResp, err := client.Component.ListTemplates(ctx, spaceID, 1, 10)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	// Assert: Verify list contains the created template
	templateList := getSlice(t, listResp.JSON, "templates")
	require.GreaterOrEqual(t, len(templateList), 1)

	// Act: Delete template
	deleteResp, err := client.Component.DeleteTemplate(ctx, templateID)
	require.NoError(t, err)
	require.NotNil(t, deleteResp)

	// Assert: Verify template is deleted (Get should return 404)
	_, err = client.Component.GetTemplate(ctx, templateID)
	require.Error(t, err)
}

// TestComponentTemplate_StatusTransition tests template status transitions.
func TestComponentTemplate_StatusTransition(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Create a template
	createResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := getMap(t, createResp.JSON, "template")
	templateID := getString(t, template, "templateId")

	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	initialStatus := getString(t, template, "status")
	t.Logf("initial template status: %s", initialStatus)

	if initialStatus == "published" {
		t.Log("template auto-published on creation, transitioning to deprecated")
		setStatusResp, err := client.Component.SetTemplateStatus(ctx, templateID, "deprecated")
		require.NoError(t, err)
		require.NotNil(t, setStatusResp.JSON)

		getResp, err := client.Component.GetTemplate(ctx, templateID)
		require.NoError(t, err)
		gotTemplate := getMap(t, getResp.JSON, "template")
		require.Equal(t, "deprecated", getString(t, gotTemplate, "status"))
	} else {
		require.Equal(t, "draft", initialStatus)

		setStatusResp, err := client.Component.SetTemplateStatus(ctx, templateID, "published")
		require.NoError(t, err)
		require.NotNil(t, setStatusResp.JSON)

		getResp, err := client.Component.GetTemplate(ctx, templateID)
		require.NoError(t, err)
		gotTemplate := getMap(t, getResp.JSON, "template")
		require.Equal(t, "published", getString(t, gotTemplate, "status"))
	}
}

// TestComponentTemplate_Create_InvalidInput tests creating a template with invalid input.
func TestComponentTemplate_Create_InvalidInput(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	t.Run("EmptyName", func(t testctx.T) {
		payload := map[string]interface{}{
			"name":        "",
			"displayName": "E2E Template",
			"category":    "service",
		}
		_, err := client.Component.RegisterTemplate(ctx, spaceID, payload)
		require.Error(t, err)
	})

	t.Run("InvalidSpaceID", func(t testctx.T) {
		payload := fixtures.NewComponentTemplatePayload()
		_, err := client.Component.RegisterTemplate(ctx, "invalid-space-id", payload)
		require.Error(t, err)
	})
}

// TestComponentTemplate_Get_NotFound tests getting a non-existent template.
func TestComponentTemplate_Get_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, err := client.Component.GetTemplate(ctx, "tpl-00000000-0000-0000-0000-000000000000")
	require.Error(t, err)
}

// TestComponentInstance_CRUD tests the basic CRUD operations for Component Instance.
func TestComponentInstance_CRUD(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create a space
	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Arrange: Create an environment
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := envResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Arrange: Create and publish a template
	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := templateResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Publish the template (required for creating instances)
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	// Act: Create instance
	createPayload := fixtures.NewComponentInstancePayload(templateID)
	createResp, err := client.Component.CreateInstance(ctx, spaceID, envID, createPayload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	// Assert: Get instance ID from response
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")
	require.NotEmpty(t, componentID)
	require.Equal(t, createPayload["name"], getString(t, instance, "name"))

	t.Cleanup(func() {
		_, _ = client.Component.DeleteInstance(ctx, componentID)
	})

	// Act: Get instance
	getResp, err := client.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)

	// Assert: Verify get response
	gotInstance := getMap(t, getResp.JSON, "instance")
	require.Equal(t, componentID, getString(t, gotInstance, "componentId"))
	require.Equal(t, createPayload["name"], getString(t, gotInstance, "name"))

	// Act: Update instance
	updatePayload := fixtures.NewComponentInstanceUpdatePayload()
	updateResp, err := client.Component.UpdateInstance(ctx, componentID, updatePayload)
	require.NoError(t, err)
	require.NotNil(t, updateResp.JSON)

	// Assert: Verify update response
	updatedInstance := getMap(t, updateResp.JSON, "instance")
	require.Equal(t, updatePayload["displayName"], getString(t, updatedInstance, "displayName"))
	require.Equal(t, updatePayload["description"], getString(t, updatedInstance, "description"))

	// Act: List instances by environment
	listResp, err := client.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 10)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	// Assert: Verify list contains the created instance
	instanceList := getSlice(t, listResp.JSON, "instances")
	require.GreaterOrEqual(t, len(instanceList), 1)

	// Act: Delete instance (soft delete - marks as pending removal)
	deleteResp, err := client.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, deleteResp)

	// Assert: Verify instance is marked for removal (soft delete)
	// Instance should still be retrievable but marked as pending removal
	getAfterDeleteResp, err := client.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	deletedInstance := getMap(t, getAfterDeleteResp.JSON, "instance")
	require.Equal(t, true, deletedInstance["hasPendingChanges"])
	require.Equal(t, "remove", deletedInstance["pendingChangeType"])
}

// TestComponentInstance_CreateWithUnpublishedTemplate tests that creating an instance
// with an unpublished template fails.
func TestComponentInstance_CreateWithUnpublishedTemplate(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Create an environment
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := envResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Create a template — expect it to be in draft status
	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := templateResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// If the server auto-publishes templates, the precondition cannot be met
	if status, _ := template["status"].(string); status == "published" {
		t.Skip("server auto-publishes templates on creation; unpublished precondition cannot be met")
	}

	createPayload := fixtures.NewComponentInstancePayload(templateID)
	_, err = client.Component.CreateInstance(ctx, spaceID, envID, createPayload)
	require.Error(t, err, "creating an instance with an unpublished template should fail")
}

// TestComponentInstance_Get_NotFound tests getting a non-existent instance.
func TestComponentInstance_Get_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, err := client.Component.GetInstance(ctx, "cmp-00000000-0000-0000-0000-000000000000")
	require.Error(t, err)
}

// Helper functions (duplicated from other test files for package isolation)
func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "invalid map for %s", key)
	return typed
}

func getString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.(string)
	require.True(t, ok, "invalid string for %s", key)
	return value
}

func getSlice(t testctx.T, payload map[string]interface{}, key string) []interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.([]interface{})
	require.True(t, ok, "invalid slice for %s", key)
	return value
}
