// Package plugin contains E2E coverage for plugin APIs.
package plugin

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestPlugin_CRUD tests the full plugin lifecycle: Register -> Get -> Update -> List -> Disable -> Enable -> Delete.
func TestPlugin_CRUD(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// --- Register ---
	createPayload := fixtures.NewPluginPayload()
	regResp, err := client.Plugin.Register(ctx, createPayload)
	require.NoError(t, err)
	require.NotNil(t, regResp.JSON)

	plugin := getMap(t, regResp.JSON, "plugin")
	pluginID := getStringAny(t, plugin, "id", "pluginId")
	require.NotEmpty(t, pluginID)

	t.Cleanup(func() {
		_, _ = client.Plugin.Delete(ctx, pluginID)
	})

	// --- Get ---
	getResp, err := client.Plugin.Get(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)
	got := getMap(t, getResp.JSON, "plugin")
	require.Equal(t, pluginID, getStringAny(t, got, "id", "pluginId"))

	// --- Update ---
	updatePayload := fixtures.NewPluginUpdatePayload()
	upResp, err := client.Plugin.Update(ctx, pluginID, updatePayload)
	require.NoError(t, err)
	require.NotNil(t, upResp.JSON)
	updated := getMap(t, upResp.JSON, "plugin")
	require.Equal(t, "E2E Plugin Updated", getStringAny(t, updated, "displayName", "display_name"))

	// --- List ---
	listResp, err := client.Plugin.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	plugins := getPlugins(t, listResp.JSON)
	require.GreaterOrEqual(t, len(plugins), 1)

	// --- Disable ---
	disResp, err := client.Plugin.Disable(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, disResp.JSON)
	disabled := getMap(t, disResp.JSON, "plugin")
	require.Equal(t, "disabled", getStringAny(t, disabled, "status"))

	// --- Enable ---
	enResp, err := client.Plugin.Enable(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, enResp.JSON)
	enabled := getMap(t, enResp.JSON, "plugin")
	require.Equal(t, "active", getStringAny(t, enabled, "status"))

	// --- Delete ---
	_, err = client.Plugin.Delete(ctx, pluginID)
	require.NoError(t, err)
}

// TestPlugin_Register_DuplicateName verifies that registering a plugin with a duplicate name
// performs an upsert (the gateway uses name+type as the unique key).
func TestPlugin_Register_DuplicateName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	payload := fixtures.NewPluginPayload()

	resp1, err := client.Plugin.Register(ctx, payload)
	require.NoError(t, err)
	plugin1 := getMap(t, resp1.JSON, "plugin")
	pluginID := getStringAny(t, plugin1, "id", "pluginId")
	t.Cleanup(func() {
		_, _ = client.Plugin.Delete(ctx, pluginID)
	})

	resp2, err := client.Plugin.Register(ctx, payload)
	require.NoError(t, err)
	plugin2 := getMap(t, resp2.JSON, "plugin")
	require.Equal(t, pluginID, getStringAny(t, plugin2, "id", "pluginId"))
}

// TestPlugin_Register_MissingName verifies that registering without a name returns an error.
func TestPlugin_Register_MissingName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	payload := map[string]interface{}{
		"type":     "component",
		"version":  "1.0.0",
		"endpoint": "localhost:9090",
	}
	resp, err := client.Plugin.Register(ctx, payload)
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), http.StatusBadRequest)
}

// TestPlugin_Get_NotFound verifies that getting a non-existent plugin returns 404.
func TestPlugin_Get_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: use a valid numeric ID that doesn't exist
	resp, err := client.Plugin.Get(ctx, "999999")

	// Assert
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestPlugin_Delete_NotFound verifies that deleting a non-existent plugin returns 404.
func TestPlugin_Delete_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: use a valid numeric ID that doesn't exist
	resp, err := client.Plugin.Delete(ctx, "999999")

	// Assert
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestPlugin_Update_NotFound verifies that updating a non-existent plugin returns 404.
func TestPlugin_Update_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act
	resp, err := client.Plugin.Update(ctx, "non-existent-plugin-id-12345", fixtures.NewPluginUpdatePayload())

	// Assert
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestPlugin_GetCapabilities verifies fetching plugin capabilities after registration.
func TestPlugin_GetCapabilities(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	pluginID, _ := createPluginWithCleanup(t)

	resp, err := client.Plugin.GetCapabilities(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
