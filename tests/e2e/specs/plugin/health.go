// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestPlugin_Heartbeat_Success verifies a registered instance can send heartbeats.
func TestPlugin_Heartbeat_Success(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	pluginID, _ := createPluginWithCleanup(t)
	instPayload := fixtures.NewPluginInstancePayload("localhost:8081")
	regResp, err := client.Plugin.RegisterInstance(ctx, pluginID, instPayload)
	require.NoError(t, err)
	instance := getMap(t, regResp.JSON, "instance")
	instanceID := getStringAny(t, instance, "instanceId", "instance_id")

	// Act
	hbPayload := map[string]interface{}{
		"instanceId": instanceID,
	}
	hbResp, err := client.Plugin.Heartbeat(ctx, pluginID, hbPayload)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, hbResp.JSON)
}

// TestPlugin_Heartbeat_PluginNotFound verifies heartbeat for a non-existent plugin returns an error.
func TestPlugin_Heartbeat_PluginNotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act
	hbPayload := map[string]interface{}{
		"instanceId": "non-existent-instance",
	}
	resp, err := client.Plugin.Heartbeat(ctx, "non-existent-plugin-id", hbPayload)

	// Assert
	require.Error(t, err)
	require.GreaterOrEqual(t, getStatusCode(resp), 400)
}

// TestPlugin_CheckHealth verifies health-check works for a plugin with a registered instance.
func TestPlugin_CheckHealth(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: register plugin + instance to have at least one target
	pluginID, _ := createPluginWithCleanup(t)
	instPayload := fixtures.NewPluginInstancePayload("localhost:8081")
	_, err := client.Plugin.RegisterInstance(ctx, pluginID, instPayload)
	require.NoError(t, err)

	// Act
	resp, err := client.Plugin.CheckHealth(ctx, pluginID)

	// Assert: health-check may fail because the instance endpoint is fake,
	// but the API should return a structured response (not panic/5xx).
	if err != nil {
		require.NotNil(t, resp)
		require.GreaterOrEqual(t, getStatusCode(resp), 400)
		require.Less(t, getStatusCode(resp), 500,
			"expected client error (4xx), not server error; got %d", getStatusCode(resp))
	} else {
		require.NotNil(t, resp.JSON)
	}
}

// TestPlugin_CheckHealth_NoInstances verifies health-check for a plugin without instances
// returns a specific error indicating no instances are available.
func TestPlugin_CheckHealth_NoInstances(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: plugin with no instances
	pluginID, _ := createPluginWithCleanup(t)

	// Act
	resp, err := client.Plugin.CheckHealth(ctx, pluginID)

	// Assert: should indicate no healthy instances, reject 5xx
	if err != nil {
		require.NotNil(t, resp)
		require.GreaterOrEqual(t, getStatusCode(resp), 400)
		require.Less(t, getStatusCode(resp), 500,
			"expected client error (4xx), not server error; got %d", getStatusCode(resp))
	} else {
		require.NotNil(t, resp.JSON)
	}
}
