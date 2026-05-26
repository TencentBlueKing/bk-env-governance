// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestPlugin_Execute_PluginNotFound verifies that executing an action on a non-existent plugin returns an error.
func TestPlugin_Execute_PluginNotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act
	payload := fixtures.NewExecuteActionPayload("non-existent-plugin", "create")
	resp, err := client.Plugin.Execute(ctx, payload)

	// Assert
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), 400)
}

// TestPlugin_Execute_PluginDisabled verifies that executing an action on a disabled plugin returns an error.
func TestPlugin_Execute_PluginDisabled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	pluginID, pluginName := createPluginWithCleanup(t)
	_, err := client.Plugin.Disable(ctx, pluginID)
	require.NoError(t, err)

	// Act
	payload := fixtures.NewExecuteActionPayload(pluginName, "create")
	resp, err := client.Plugin.Execute(ctx, payload)

	// Assert
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), 400)
}

// TestPlugin_Execute_NoHealthyInstance verifies that executing an action when no healthy instance
// is available returns an error.
func TestPlugin_Execute_NoHealthyInstance(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: plugin with no instances
	_, pluginName := createPluginWithCleanup(t)

	// Act
	payload := fixtures.NewExecuteActionPayload(pluginName, "create")
	resp, err := client.Plugin.Execute(ctx, payload)

	// Assert
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), 400)
}

// TestPlugin_Execute_MissingAction verifies that executing without an action field returns an error.
func TestPlugin_Execute_MissingAction(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	_, pluginName := createPluginWithCleanup(t)

	// Act
	payload := map[string]interface{}{
		"pluginName": pluginName,
	}
	resp, err := client.Plugin.Execute(ctx, payload)

	// Assert
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), 400)
}

// TestPlugin_Enable_AlreadyEnabled verifies that enabling an already-active plugin succeeds idempotently.
func TestPlugin_Enable_AlreadyEnabled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	pluginID, _ := createPluginWithCleanup(t)

	// Act
	resp, err := client.Plugin.Enable(ctx, pluginID)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	plugin := getMap(t, resp.JSON, "plugin")
	require.Equal(t, "active", getStringAny(t, plugin, "status"))
}

// TestPlugin_Disable_AlreadyDisabled verifies that disabling an already-disabled plugin succeeds idempotently.
func TestPlugin_Disable_AlreadyDisabled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	pluginID, _ := createPluginWithCleanup(t)
	_, err := client.Plugin.Disable(ctx, pluginID)
	require.NoError(t, err)

	// Act
	resp, err := client.Plugin.Disable(ctx, pluginID)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	plugin := getMap(t, resp.JSON, "plugin")
	require.Equal(t, "disabled", getStringAny(t, plugin, "status"))
}
