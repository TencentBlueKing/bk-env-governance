// Package space contains E2E coverage for space APIs.
package space

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// ==================== 创建空间异常测试 ====================

// TestSpace_Create_DuplicateName 测试创建重名空间（SPC-CONF-001）
func TestSpace_Create_DuplicateName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建第一个空间
	payload := fixtures.NewSpacePayload()
	resp1, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := getString(t, getMap(t, resp1.JSON, "space"), "spaceId")
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Act: 使用相同名称创建第二个空间
	resp2, err := client.Space.Create(ctx, payload)

	// Assert: 返回 409 Conflict
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, getStatusCode(resp2))
}

// TestSpace_Create_InvalidName 测试创建名称格式非法的空间（SPC-VAL-003）
func TestSpace_Create_InvalidName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用非法名称创建空间
	payload := fixtures.NewInvalidNameSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_TooShortName 测试创建名称过短的空间
func TestSpace_Create_TooShortName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用过短名称创建空间
	payload := fixtures.NewTooShortNameSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_MissingName 测试创建缺少名称的空间（SPC-VAL-001）
func TestSpace_Create_MissingName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 缺少 name 字段
	payload := fixtures.NewMissingNameSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_MissingOwner 测试创建缺少所有者的空间
func TestSpace_Create_MissingOwner(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: owner 字段由服务端从认证上下文自动填充，不需要客户端提供
	payload := fixtures.NewMissingOwnerSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 服务端自动补全 owner，创建成功
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Cleanup
	if resp != nil && resp.JSON != nil {
		if space, ok := resp.JSON["space"].(map[string]interface{}); ok {
			if spaceID, ok := space["spaceId"].(string); ok && spaceID != "" {
				t.Cleanup(func() {
					_, _ = client.Space.Delete(ctx, spaceID, true)
				})
			}
		}
	}
}

// ==================== 获取空间异常测试 ====================

// TestSpace_Get_NotFound 测试获取不存在的空间（SPC-NF-001）
func TestSpace_Get_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 获取不存在的空间
	resp, err := client.Space.Get(ctx, "space-nonexistent-12345")

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// ==================== 更新空间异常测试 ====================

// TestSpace_Update_NotFound 测试更新不存在的空间
func TestSpace_Update_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 更新不存在的空间
	payload := map[string]interface{}{
		"displayName": "Updated Name",
	}
	resp, err := client.Space.Update(ctx, "space-nonexistent-12345", payload)

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// ==================== 删除空间异常测试 ====================

// TestSpace_Delete_NotFound 测试删除不存在的空间
func TestSpace_Delete_NotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 删除不存在的空间
	resp, err := client.Space.Delete(ctx, "space-nonexistent-12345", false)

	// Assert: 返回 404 Not Found
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(resp))
}

// TestSpace_Delete_HasResources 测试删除有关联资源的空间（非强制，SPC-CONF-002）
func TestSpace_Delete_HasResources(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间和环境
	spaceID := createSpaceWithCleanup(t)
	_ = createEnvironmentWithCleanup(t, spaceID)

	// Act: 非强制删除有环境的空间
	resp, err := client.Space.Delete(ctx, spaceID, false)

	// Assert: 返回 409 Conflict（存在关联资源）
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, getStatusCode(resp))
}

// TestSpace_Delete_ForceWithResources 测试强制删除有关联资源的空间
func TestSpace_Delete_ForceWithResources(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间和环境
	spaceID, _ := createSpace(t)
	_ = createEnvironment(t, spaceID)

	// Act: 强制删除有环境的空间
	_, err := client.Space.Delete(ctx, spaceID, true)

	// Assert: 强制删除成功
	require.NoError(t, err)

	// 验证空间已被删除
	getResp, err := client.Space.Get(ctx, spaceID)
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getStatusCode(getResp))
}

// ==================== 列表查询测试 ====================

// TestSpace_List_Pagination 测试空间列表分页
func TestSpace_List_Pagination(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建多个空间
	var spaceIDs []string
	for i := 0; i < 3; i++ {
		spaceID, _ := createSpace(t)
		spaceIDs = append(spaceIDs, spaceID)
	}
	t.Cleanup(func() {
		for _, id := range spaceIDs {
			_, _ = client.Space.Delete(ctx, id, true)
		}
	})

	// Act: 分页查询
	resp, err := client.Space.List(ctx, 1, 2)

	// Assert: 返回分页数据
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	spaces := getSlice(t, resp.JSON, "spaces")
	require.LessOrEqual(t, len(spaces), 2) // 每页最多2条
}

// TestSpace_List_Empty 测试空列表
func TestSpace_List_Empty(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 查询一个不太可能有数据的大页码
	resp, err := client.Space.List(ctx, 9999, 10)

	// Assert: 返回空列表
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
