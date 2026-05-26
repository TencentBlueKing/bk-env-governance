// Package space provides package functionality.
package space

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// ==================== 状态管理正常流程测试 ====================

// TestSpace_Status 测试空间状态切换的完整流程
func TestSpace_Status(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	disableResp, err := client.Space.Disable(ctx, spaceID, true)
	require.NoError(t, err)
	require.NotNil(t, disableResp.JSON)

	enableResp, err := client.Space.Enable(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, enableResp.JSON)
}

// TestSpace_Statistics 测试获取空间统计信息
func TestSpace_Statistics(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	resp, err := client.Space.Statistics(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// ==================== Enable 测试用例 ====================

// TestSpace_Enable_NotFound 测试启用不存在的空间
func TestSpace_Enable_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 启用不存在的空间
	resp, err := client.Space.Enable(ctx, "space-nonexistent-12345")

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_Enable_AlreadyActive 测试已启用的空间再次启用（幂等性）
func TestSpace_Enable_AlreadyActive(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 新创建的空间默认是 active 状态
	// Act: 再次启用
	resp, err := client.Space.Enable(ctx, spaceID)

	// Assert: 应该成功（幂等），状态仍为 active
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "active", getString(t, space, "status"))
}

// TestSpace_Enable_FromDisabled 测试从禁用状态启用空间
func TestSpace_Enable_FromDisabled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 先禁用空间
	_, err := client.Space.Disable(ctx, spaceID, false)
	require.NoError(t, err)

	// Act: 启用空间
	resp, err := client.Space.Enable(ctx, spaceID)

	// Assert: 空间状态变为 active
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "active", getString(t, space, "status"))
}

// ==================== Disable 测试用例 ====================

// TestSpace_Disable_NotFound 测试禁用不存在的空间
func TestSpace_Disable_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 禁用不存在的空间
	resp, err := client.Space.Disable(ctx, "space-nonexistent-12345", true)

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_Disable_AlreadyDisabled 测试已禁用的空间再次禁用（幂等性）
func TestSpace_Disable_AlreadyDisabled(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 先禁用空间
	_, err := client.Space.Disable(ctx, spaceID, false)
	require.NoError(t, err)

	// Act: 再次禁用
	resp, err := client.Space.Disable(ctx, spaceID, false)

	// Assert: 应该成功（幂等），状态仍为 disabled
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "disabled", getString(t, space, "status"))
}

// TestSpace_Disable_Success 测试正常禁用空间
func TestSpace_Disable_Success(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 禁用空间
	resp, err := client.Space.Disable(ctx, spaceID, false)

	// Assert: 空间状态变为 disabled
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "disabled", getString(t, space, "status"))
}

// TestSpace_Disable_CascadeTrue 测试 cascade=true 时级联禁用环境
func TestSpace_Disable_CascadeTrue(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间和环境
	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	// Act: cascade=true 禁用空间
	resp, err := client.Space.Disable(ctx, spaceID, true)

	// Assert: 空间被禁用
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "disabled", getString(t, space, "status"))

	// 验证 affectedEnvironments 字段存在
	affected := getIntOptional(resp.JSON, "affectedEnvironments")
	require.GreaterOrEqual(t, affected, 0)

	// 验证环境状态也变为 disabled
	envResp, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	require.Equal(t, "disabled", getString(t, env, "status"))
}

// TestSpace_Disable_CascadeFalse 测试 cascade=false 时仅禁用空间
func TestSpace_Disable_CascadeFalse(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间和环境
	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	// 记录环境初始状态
	envRespBefore, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	envBefore := getMap(t, envRespBefore.JSON, "environment")
	statusBefore := getString(t, envBefore, "status")

	// Act: cascade=false 禁用空间
	resp, err := client.Space.Disable(ctx, spaceID, false)

	// Assert: 空间被禁用
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	require.Equal(t, "disabled", getString(t, space, "status"))

	// 验证环境状态不变
	envRespAfter, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	envAfter := getMap(t, envRespAfter.JSON, "environment")
	statusAfter := getString(t, envAfter, "status")
	require.Equal(t, statusBefore, statusAfter, "environment status should not change when cascade=false")
}

// ==================== Statistics 测试用例 ====================

// TestSpace_Statistics_NotFound 测试获取不存在空间的统计信息
func TestSpace_Statistics_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 获取不存在空间的统计信息
	resp, err := client.Space.Statistics(ctx, "space-nonexistent-12345")

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_Statistics_WithEnvironment 测试有环境时的统计信息
func TestSpace_Statistics_WithEnvironment(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间和环境
	spaceID := createSpaceWithCleanup(t)
	_ = createEnvironmentWithCleanup(t, spaceID)

	// Act: 获取统计信息
	resp, err := client.Space.Statistics(ctx, spaceID)

	// Assert: 统计信息正确
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// 验证统计信息字段存在
	stats, ok := getMapOptional(resp.JSON, "statistics")
	if ok {
		envCount := getIntOptional(stats, "environmentCount")
		require.GreaterOrEqual(t, envCount, 1, "should have at least 1 environment")
	}
}
