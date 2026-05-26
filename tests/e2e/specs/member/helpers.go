// Package member provides package functionality.
package member

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

func createSpace(t testctx.T) (string, map[string]interface{}) {
	t.Helper()
	client := e2e.NewClient()
	resp, err := client.Space.Create(context.Background(), fixtures.NewSpacePayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	require.NotEmpty(t, spaceID)
	return spaceID, space
}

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

func getBool(t testctx.T, payload map[string]interface{}, key string) bool {
	t.Helper()
	raw, ok := payload[key]
	if !ok {
		// Proto3 omits false boolean values, treat missing key as false
		return false
	}
	value, ok := raw.(bool)
	require.True(t, ok, "invalid bool for %s", key)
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
