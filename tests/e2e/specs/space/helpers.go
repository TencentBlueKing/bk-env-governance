// Package space provides package functionality.
package space

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// createSpace 创建空间并返回 spaceID 和空间信息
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

// createSpaceWithCleanup 创建空间并注册清理函数
func createSpaceWithCleanup(t testctx.T) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
	return spaceID
}

// createEnvironment 在指定空间下创建环境并返回 envID
func createEnvironment(t testctx.T, spaceID string) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	env := getMap(t, resp.JSON, "environment")
	envID := getString(t, env, "environmentId") // grpc-gateway uses camelCase
	require.NotEmpty(t, envID)
	return envID
}

// createEnvironmentWithCleanup 创建环境并注册清理函数
func createEnvironmentWithCleanup(t testctx.T, spaceID string) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	envID := createEnvironment(t, spaceID)
	t.Cleanup(func() {
		_, _ = c.Environment.Delete(ctx, spaceID, envID)
	})
	return envID
}

// getMap 从 payload 中获取 map 类型值
func getMap(t testctx.T, payload map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "invalid map for %s", key)
	return typed
}

// getMapOptional 从 payload 中获取可选的 map 类型值
func getMapOptional(payload map[string]interface{}, key string) (map[string]interface{}, bool) {
	raw, ok := payload[key]
	if !ok {
		return nil, false
	}
	typed, ok := raw.(map[string]interface{})
	return typed, ok
}

// getString 从 payload 中获取 string 类型值
func getString(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.(string)
	require.True(t, ok, "invalid string for %s", key)
	return value
}

// getStringOptional 从 payload 中获取可选的 string 类型值
func getStringOptional(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return value
}

// getBool 从 payload 中获取 bool 类型值
func getBool(t testctx.T, payload map[string]interface{}, key string) bool {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.(bool)
	require.True(t, ok, "invalid bool for %s", key)
	return value
}

// getInt 从 payload 中获取 int 类型值（JSON 数字会被解析为 float64）
func getInt(t testctx.T, payload map[string]interface{}, key string) int {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	// JSON 数字默认解析为 float64
	value, ok := raw.(float64)
	require.True(t, ok, "invalid number for %s", key)
	return int(value)
}

// getIntOptional 从 payload 中获取可选的 int 类型值，默认返回 0
func getIntOptional(payload map[string]interface{}, key string) int {
	raw, ok := payload[key]
	if !ok {
		return 0
	}
	value, ok := raw.(float64)
	if !ok {
		return 0
	}
	return int(value)
}

// getSlice 从 payload 中获取 slice 类型值
func getSlice(t testctx.T, payload map[string]interface{}, key string) []interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing key %s", key)
	value, ok := raw.([]interface{})
	require.True(t, ok, "invalid slice for %s", key)
	return value
}

// getStatusCode 获取响应的 HTTP 状态码
func getStatusCode(resp *client.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}
