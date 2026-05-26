// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// createPlugin registers a plugin and returns (pluginID, pluginName, pluginMap).
func createPlugin(t testctx.T) (string, string, map[string]interface{}) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	payload := fixtures.NewPluginPayload()
	resp, err := c.Plugin.Register(ctx, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	plugin := getMap(t, resp.JSON, "plugin")
	pluginID := getStringAny(t, plugin, "id", "pluginId")
	pluginName := getStringAny(t, plugin, "name", "pluginName")
	require.NotEmpty(t, pluginID)
	require.NotEmpty(t, pluginName)
	return pluginID, pluginName, plugin
}

// createPluginWithCleanup registers a plugin and schedules deletion on test cleanup.
func createPluginWithCleanup(t testctx.T) (string, string) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	pluginID, pluginName, _ := createPlugin(t)
	t.Cleanup(func() {
		_, _ = c.Plugin.Delete(ctx, pluginID)
	})
	return pluginID, pluginName
}

func getPlugins(t testctx.T, payload map[string]interface{}) []interface{} {
	t.Helper()
	if raw, ok := payload["plugins"]; ok {
		return getSliceFromRaw(t, raw, "plugins")
	}
	if raw, ok := payload["data"]; ok {
		data, ok := raw.(map[string]interface{})
		require.True(t, ok, "invalid data payload")
		if pluginsRaw, ok := data["plugins"]; ok {
			return getSliceFromRaw(t, pluginsRaw, "data.plugins")
		}
	}
	return nil
}

func getInstances(t testctx.T, payload map[string]interface{}) []interface{} {
	t.Helper()
	if raw, ok := payload["instances"]; ok {
		return getSliceFromRaw(t, raw, "instances")
	}
	return nil
}

func getSliceFromRaw(t testctx.T, raw interface{}, key string) []interface{} {
	t.Helper()
	value, ok := raw.([]interface{})
	require.True(t, ok, "invalid slice for %s", key)
	return value
}

func getStringAny(t testctx.T, payload map[string]interface{}, keys ...string) string {
	t.Helper()
	for _, key := range keys {
		if raw, ok := payload[key]; ok {
			value, ok := raw.(string)
			require.True(t, ok, "invalid string for %s", key)
			return value
		}
	}
	require.FailNowf(t, "missing key", "missing keys %v", keys)
	return ""
}

func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "invalid map for %s", key)
	return typed
}

func getStatusCode(resp *client.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}
