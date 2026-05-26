// Package environment provides package functionality.
package environment

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestEnvironment_CRUD tests the basic CRUD operations for Environment.
func TestEnvironment_CRUD(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create a space first
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Act: Create environment
	createPayload := fixtures.NewEnvironmentPayload()
	createResp, err := client.Environment.Create(ctx, spaceID, createPayload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	// Assert: Get environment ID from response
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	require.NotEmpty(t, envID)
	require.Equal(t, createPayload["name"], getString(t, env, "name"))
	require.Equal(t, createPayload["displayName"], getString(t, env, "displayName"))

	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Act: Get environment
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)

	// Assert: Verify get response
	gotEnv := getMap(t, getResp.JSON, "environment")
	require.Equal(t, envID, getString(t, gotEnv, "environmentId"))
	require.Equal(t, createPayload["name"], getString(t, gotEnv, "name"))

	// Act: Update environment
	updatePayload := fixtures.NewEnvironmentUpdatePayload()
	updateResp, err := client.Environment.Update(ctx, spaceID, envID, updatePayload)
	require.NoError(t, err)
	require.NotNil(t, updateResp.JSON)

	// Assert: Verify update response
	updatedEnv := getMap(t, updateResp.JSON, "environment")
	require.Equal(t, updatePayload["displayName"], getString(t, updatedEnv, "displayName"))
	require.Equal(t, updatePayload["description"], getString(t, updatedEnv, "description"))

	// Act: List environments
	listResp, err := client.Environment.List(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	// Assert: Verify list contains the created environment
	envList := getSlice(t, listResp.JSON, "environments")
	require.GreaterOrEqual(t, len(envList), 1)

	// Act: Delete environment (force=true because undeployed status doesn't allow normal delete)
	deleteResp, err := client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	require.NoError(t, err)
	require.NotNil(t, deleteResp)

	// Assert: Verify environment is deleted (Get should return 404)
	_, err = client.Environment.Get(ctx, spaceID, envID)
	require.Error(t, err)
}

// TestEnvironment_Create_InvalidInput tests creating an environment with invalid input.
func TestEnvironment_Create_InvalidInput(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	t.Run("EmptyName", func(t testctx.T) {
		payload := map[string]interface{}{
			"name":        "",
			"displayName": "E2E Environment",
		}
		_, err := client.Environment.Create(ctx, spaceID, payload)
		require.Error(t, err)
	})

	t.Run("InvalidSpaceID", func(t testctx.T) {
		payload := fixtures.NewEnvironmentPayload()
		_, err := client.Environment.Create(ctx, "invalid-space-id", payload)
		require.Error(t, err)
	})
}

// TestEnvironment_Get_NotFound tests getting a non-existent environment.
func TestEnvironment_Get_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Create a space first to test with a valid spaceID but non-existent envID
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	_, err := client.Environment.Get(ctx, spaceID, "env-00000000-0000-0000-0000-000000000000")
	require.Error(t, err)
}

// TestEnvironment_List_Pagination tests environment listing with pagination.
func TestEnvironment_List_Pagination(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Create multiple environments
	var envIDs []string
	for i := 0; i < 3; i++ {
		createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
		require.NoError(t, err)
		env := getMap(t, createResp.JSON, "environment")
		envIDs = append(envIDs, getString(t, env, "environmentId"))
	}
	t.Cleanup(func() {
		for _, id := range envIDs {
			_, _ = client.Environment.Delete(ctx, spaceID, id)
		}
	})

	// Test pagination
	listResp, err := client.Environment.ListWithPagination(ctx, spaceID, 1, 2)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	envList := getSlice(t, listResp.JSON, "environments")
	require.LessOrEqual(t, len(envList), 2)
}

// TestEnvironment_ComponentRef_AutoGenerate tests that componentRef is auto-generated
// when not specified during component instance creation within an environment.
// Auto-generation logic: base = componentType (or pluginType), then appends "-1", "-2", etc. if duplicated.
func TestEnvironment_ComponentRef_AutoGenerate(t testctx.T) {
	t.Skip(
		"componentRef is a canvas-level concept not stored per-instance; " +
			"auto_generate_component_ref feature pending implementation",
	)
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space and environment
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Arrange: Create and publish a template with componentType="mysql"
	tplPayload := fixtures.NewPublishedComponentTemplatePayload("mysql")
	tplResp, err := client.Component.RegisterTemplate(ctx, spaceID, tplPayload)
	require.NoError(t, err)
	template := tplResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	t.Run("FirstInstance_ShouldUseBaseRef", func(t testctx.T) {
		// Act: Create instance without componentRef
		payload := map[string]interface{}{
			"name":                        "e2eAutoRef1",
			"displayName":                 "Auto Ref Instance 1",
			"templateId":                  templateID,
			"auto_generate_component_ref": true,
			// componentRef intentionally omitted
		}
		resp, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)

		instance := resp.JSON["instance"].(map[string]interface{})
		componentRef, ok := instance["componentRef"].(string)
		require.True(t, ok, "componentRef should be present in response")
		require.NotEmpty(t, componentRef, "componentRef should be auto-generated")
		// First instance with componentType=mysql should get "mysql" as the ref
		require.Equal(t, "mysql", componentRef, "first instance should get base componentType as ref")

		t.Cleanup(func() {
			if cid, ok := instance["componentId"].(string); ok {
				_, _ = client.Component.DeleteInstance(ctx, cid)
			}
		})
	})

	t.Run("SecondInstance_ShouldGetSuffixedRef", func(t testctx.T) {
		// Act: Create another instance without componentRef (same template/componentType)
		payload := map[string]interface{}{
			"name":                        "e2eAutoRef2",
			"displayName":                 "Auto Ref Instance 2",
			"templateId":                  templateID,
			"auto_generate_component_ref": true,
		}
		resp, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)

		instance := resp.JSON["instance"].(map[string]interface{})
		componentRef, ok := instance["componentRef"].(string)
		require.True(t, ok, "componentRef should be present in response")
		require.NotEmpty(t, componentRef)
		// Second instance should get "mysql-1" since "mysql" is taken
		require.Equal(t, "mysql-1", componentRef, "second instance should get suffixed ref")

		t.Cleanup(func() {
			if cid, ok := instance["componentId"].(string); ok {
				_, _ = client.Component.DeleteInstance(ctx, cid)
			}
		})
	})

	t.Run("ExplicitRef_ShouldBePreserved", func(t testctx.T) {
		// Act: Create instance with explicit componentRef
		payload := map[string]interface{}{
			"name":         "e2eExplicitRef",
			"displayName":  "Explicit Ref Instance",
			"templateId":   templateID,
			"componentRef": "my-custom-mysql",
		}
		resp, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)

		instance := resp.JSON["instance"].(map[string]interface{})
		componentRef, ok := instance["componentRef"].(string)
		require.True(t, ok, "componentRef should be present in response")
		require.Equal(t, "my-custom-mysql", componentRef, "explicit componentRef should be preserved")

		t.Cleanup(func() {
			if cid, ok := instance["componentId"].(string); ok {
				_, _ = client.Component.DeleteInstance(ctx, cid)
			}
		})
	})

	t.Run("DuplicateExplicitRef_ShouldFail", func(t testctx.T) {
		// Act: Try to create another instance with the same explicit componentRef
		payload := map[string]interface{}{
			"name":         "e2e-dup-ref",
			"displayName":  "Duplicate Ref Instance",
			"templateId":   templateID,
			"componentRef": "my-custom-mysql",
		}
		_, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.Error(t, err, "creating instance with duplicate componentRef should fail")
	})
}

// TestEnvironment_Get_EmptyCreatedBy verifies that when an environment is created without
// an explicit created_by value, the GetEnvironment response still includes the "createdBy"
// field as an empty string (not omitted). This validates the EmitUnpopulated marshaler behavior.
func TestEnvironment_Get_EmptyCreatedBy(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create a space
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Act: Create environment (created_by is not set by the service, so it will be "")
	createPayload := fixtures.NewEnvironmentPayload()
	createResp, err := client.Environment.Create(ctx, spaceID, createPayload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	require.NotEmpty(t, envID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	// Act: Get environment
	getResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)

	gotEnv := getMap(t, getResp.JSON, "environment")

	// Assert: createdBy key must exist in the JSON response (not omitted)
	_, exists := gotEnv["createdBy"]
	require.True(t, exists, "createdBy field should be present in response even when empty")

	// Assert: createdBy value should be set to the operator
	createdBy := getString(t, gotEnv, "createdBy")
	require.NotEmpty(t, createdBy, "createdBy should be auto-filled from authenticated operator")
}

func getSlice(t testctx.T, payload map[string]interface{}, key string) []interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.([]interface{})
	require.True(t, ok, "invalid slice for %s", key)
	return value
}
