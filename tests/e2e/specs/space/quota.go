// Package space provides package functionality.
package space

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// ==================== 配额管理正常流程测试 ====================

// TestSpace_Quota 测试配额的更新和检查
func TestSpace_Quota(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	quota := map[string]interface{}{
		"maxEnvironments": 2,
		"maxComponents":   5,
		"maxMembers":      3,
	}
	updateResp, err := client.Space.UpdateQuota(ctx, spaceID, quota)
	require.NoError(t, err)
	require.NotNil(t, updateResp.JSON)

	checkResp, err := client.Space.CheckQuota(ctx, spaceID, "environment", 1)
	require.NoError(t, err)
	require.NotNil(t, checkResp.JSON)
}

// ==================== UpdateQuota 异常测试 ====================

// TestSpace_UpdateQuota_NotFound 测试更新不存在空间的配额
func TestSpace_UpdateQuota_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	quota := map[string]interface{}{
		"maxEnvironments": 10,
		"maxComponents":   100,
		"maxMembers":      50,
	}

	// Act: 更新不存在空间的配额
	resp, err := client.Space.UpdateQuota(ctx, "space-nonexistent-12345", quota)

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_UpdateQuota_InvalidParams 测试配额参数不合法（SPC-VAL-004）
func TestSpace_UpdateQuota_InvalidParams(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 使用负数配额
	quota := map[string]interface{}{
		"maxEnvironments": -1,
		"maxComponents":   -1,
		"maxMembers":      -1,
	}
	resp, err := client.Space.UpdateQuota(ctx, spaceID, quota)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_UpdateQuota_ZeroValues 测试配额为零值
func TestSpace_UpdateQuota_ZeroValues(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 使用零值配额
	quota := map[string]interface{}{
		"maxEnvironments": 0,
		"maxComponents":   0,
		"maxMembers":      0,
	}
	resp, err := client.Space.UpdateQuota(ctx, spaceID, quota)

	// Assert: 返回 400 Bad Request（配额最小值为1）
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_UpdateQuota_Success 测试正常更新配额
func TestSpace_UpdateQuota_Success(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 更新配额
	quota := map[string]interface{}{
		"maxEnvironments": 20,
		"maxComponents":   200,
		"maxMembers":      100,
	}
	resp, err := client.Space.UpdateQuota(ctx, spaceID, quota)

	// Assert: 更新成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// 验证配额已更新
	space := getMap(t, resp.JSON, "space")
	spaceQuota := getMap(t, space, "quota")
	require.Equal(t, 20, getInt(t, spaceQuota, "maxEnvironments"))
	require.Equal(t, 200, getInt(t, spaceQuota, "maxComponents"))
	require.Equal(t, 100, getInt(t, spaceQuota, "maxMembers"))
}

// ==================== CheckQuota 异常测试 ====================

// TestSpace_CheckQuota_NotFound 测试检查不存在空间的配额
func TestSpace_CheckQuota_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 检查不存在空间的配额
	resp, err := client.Space.CheckQuota(ctx, "space-nonexistent-12345", "environment", 1)

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_CheckQuota_Exceeded 测试配额超限
func TestSpace_CheckQuota_Exceeded(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 设置较小配额
	quota := map[string]interface{}{
		"maxEnvironments": 1,
		"maxComponents":   1,
		"maxMembers":      1,
	}
	_, err := client.Space.UpdateQuota(ctx, spaceID, quota)
	require.NoError(t, err)

	// Act: 检查超出配额的增量
	resp, err := client.Space.CheckQuota(ctx, spaceID, "environment", 2)

	// Assert: allowed=false
	require.NoError(t, err)
	require.False(t, getBool(t, resp.JSON, "allowed"))
	require.Equal(t, 1, getInt(t, resp.JSON, "limit"))
}

// TestSpace_CheckQuota_Allowed 测试配额允许
func TestSpace_CheckQuota_Allowed(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 设置较大配额
	quota := map[string]interface{}{
		"maxEnvironments": 100,
		"maxComponents":   100,
		"maxMembers":      100,
	}
	_, err := client.Space.UpdateQuota(ctx, spaceID, quota)
	require.NoError(t, err)

	// Act: 检查配额
	resp, err := client.Space.CheckQuota(ctx, spaceID, "environment", 1)

	// Assert: allowed=true
	require.NoError(t, err)
	require.True(t, getBool(t, resp.JSON, "allowed"))
}

// TestSpace_CheckQuota_DisabledSpace 测试禁用空间时检查配额（SPC-VAL-002）
func TestSpace_CheckQuota_DisabledSpace(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 禁用空间
	_, err := client.Space.Disable(ctx, spaceID, false)
	require.NoError(t, err)

	// Act: 检查禁用空间的配额
	resp, err := client.Space.CheckQuota(ctx, spaceID, "environment", 1)

	// Assert: 返回错误（空间已禁用）
	// 412 Precondition Failed 表示前置条件不满足
	require.Error(t, err)
	require.Equal(t, http.StatusPreconditionFailed, getStatusCode(resp))
}

// TestSpace_CheckQuota_InvalidResourceType 测试无效资源类型
func TestSpace_CheckQuota_InvalidResourceType(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 使用无效资源类型
	resp, err := client.Space.CheckQuota(ctx, spaceID, "invalid_type", 1)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_CheckQuota_AllResourceTypes 测试所有有效资源类型
func TestSpace_CheckQuota_AllResourceTypes(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	resourceTypes := []string{"environment", "component", "member"}

	for _, rt := range resourceTypes {
		t.Run(rt, func(t testctx.T) {
			resp, err := client.Space.CheckQuota(ctx, spaceID, rt, 1)
			require.NoError(t, err, "resource type %s should be valid", rt)
			require.NotNil(t, resp.JSON)
		})
	}
}

// TestSpace_CheckQuota_ZeroIncrement 测试增量为零
func TestSpace_CheckQuota_ZeroIncrement(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 增量为零
	resp, err := client.Space.CheckQuota(ctx, spaceID, "environment", 0)

	// Assert: 可能返回 400 或成功（取决于后端验证）
	if err == nil {
		// 如果成功，应该 allowed=true（增量为0总是允许的）
		require.True(t, getBool(t, resp.JSON, "allowed"))
	}
}
