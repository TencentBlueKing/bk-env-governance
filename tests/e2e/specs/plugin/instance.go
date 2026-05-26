// Package plugin provides package functionality.
package plugin

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestPluginInstance_Lifecycle tests the full instance lifecycle:
// RegisterInstance -> ListInstances -> DeregisterInstance.
func TestPluginInstance_Lifecycle(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	pluginID, _ := createPluginWithCleanup(t)

	// --- Register Instance ---
	instPayload := fixtures.NewPluginInstancePayload("localhost:8081")
	regResp, err := client.Plugin.RegisterInstance(ctx, pluginID, instPayload)
	require.NoError(t, err)
	require.NotNil(t, regResp.JSON)

	instance := getMap(t, regResp.JSON, "instance")
	instanceID := getStringAny(t, instance, "instanceId", "instance_id")
	require.NotEmpty(t, instanceID)

	// --- List Instances ---
	listResp, err := client.Plugin.ListInstances(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	instances := getInstances(t, listResp.JSON)
	require.GreaterOrEqual(t, len(instances), 1)

	// --- Deregister Instance ---
	_, err = client.Plugin.DeregisterInstance(ctx, pluginID, instanceID)
	require.NoError(t, err)

	// Verify the instance is removed
	listResp2, err := client.Plugin.ListInstances(ctx, pluginID)
	require.NoError(t, err)
	instances2 := getInstances(t, listResp2.JSON)
	for _, inst := range instances2 {
		instMap, ok := inst.(map[string]interface{})
		if ok {
			id := getStringAny(t, instMap, "instanceId", "instance_id")
			require.NotEqual(t, instanceID, id, "instance should have been deregistered")
		}
	}
}

// TestPluginInstance_Register_MultipleInstances verifies multiple instances can be registered for one plugin.
func TestPluginInstance_Register_MultipleInstances(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	pluginID, _ := createPluginWithCleanup(t)

	inst1 := fixtures.NewPluginInstancePayload("localhost:8081")
	resp1, err := client.Plugin.RegisterInstance(ctx, pluginID, inst1)
	require.NoError(t, err)
	id1 := getStringAny(t, getMap(t, resp1.JSON, "instance"), "id", "instanceId")

	inst2 := fixtures.NewPluginInstancePayload("localhost:8082")
	resp2, err := client.Plugin.RegisterInstance(ctx, pluginID, inst2)
	require.NoError(t, err)
	id2 := getStringAny(t, getMap(t, resp2.JSON, "instance"), "id", "instanceId")

	require.NotEqual(t, id1, id2)

	listResp, err := client.Plugin.ListInstances(ctx, pluginID)
	require.NoError(t, err)
	instances := getInstances(t, listResp.JSON)
	require.GreaterOrEqual(t, len(instances), 2)
}

// TestPluginInstance_Register_PluginNotFound verifies that registering an instance
// for a non-existent plugin returns 404.
func TestPluginInstance_Register_PluginNotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act
	payload := fixtures.NewPluginInstancePayload("localhost:8081")
	resp, err := client.Plugin.RegisterInstance(ctx, "non-existent-plugin-id", payload)

	// Assert
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestPluginInstance_Deregister_NotFound verifies that deregistering a non-existent instance returns 404.
func TestPluginInstance_Deregister_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	pluginID, _ := createPluginWithCleanup(t)

	// Act
	resp, err := client.Plugin.DeregisterInstance(ctx, pluginID, "non-existent-instance-id")

	// Assert
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestPluginInstance_ListInstances_Empty verifies listing instances returns empty for a plugin with no instances.
func TestPluginInstance_ListInstances_Empty(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	pluginID, _ := createPluginWithCleanup(t)

	resp, err := client.Plugin.ListInstances(ctx, pluginID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	instances := getInstances(t, resp.JSON)
	require.Empty(t, instances)
}
