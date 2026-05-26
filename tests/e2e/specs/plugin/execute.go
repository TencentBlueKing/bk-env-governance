// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestPlugin_Execute verifies the generic plugin execution endpoint remains callable.
func TestPlugin_Execute(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	listResp, err := client.Plugin.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	plugins := getPlugins(t, listResp.JSON)
	if len(plugins) == 0 {
		t.Skip("plugin list is empty, skip execute test")
	}

	plugin, ok := plugins[0].(map[string]interface{})
	require.True(t, ok, "invalid plugin payload")
	pluginName := getStringAny(t, plugin, "name", "plugin_name", "pluginName")
	require.NotEmpty(t, pluginName)
	pluginID := getStringAny(t, plugin, "id", "plugin_id", "pluginId")

	// Log instance details for diagnostics
	if pluginID != "" {
		instResp, instErr := client.Plugin.ListInstances(ctx, pluginID)
		if instErr == nil && instResp != nil && instResp.JSON != nil {
			t.Logf("Plugin instances: %v", instResp.JSON)
		}
	}

	// Use health_check action: it doesn't require external BCS connections and is safe in e2e environments
	action := "health_check"

	resp, err := client.Plugin.Execute(ctx, map[string]interface{}{
		"pluginService": pluginName,
		"action":        action,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
