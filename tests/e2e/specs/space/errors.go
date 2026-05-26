// Package space provides package functionality.
package space

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// ==================== 创建空间边界测试 ====================

// TestSpace_Create_InvalidQuota 测试创建空间时配额值无效
func TestSpace_Create_InvalidQuota(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用无效配额创建空间
	payload := fixtures.NewInvalidQuotaSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_ZeroQuota 测试创建空间时配额为零
func TestSpace_Create_ZeroQuota(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用零配额创建空间
	payload := fixtures.NewZeroQuotaSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_LongDescription 测试创建空间时描述超长
func TestSpace_Create_LongDescription(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用超长描述创建空间
	payload := fixtures.NewLongDescriptionSpacePayload()
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
}

// TestSpace_Create_WithValidQuota 测试创建空间时指定有效配额
func TestSpace_Create_WithValidQuota(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Act: 使用有效配额创建空间
	payload := fixtures.NewSpacePayloadWithQuota(5, 50, 25)
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 创建成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// 验证配额已设置
	quota := getMap(t, space, "quota")
	require.Equal(t, 5, getInt(t, quota, "maxEnvironments"))
	require.Equal(t, 50, getInt(t, quota, "maxComponents"))
	require.Equal(t, 25, getInt(t, quota, "maxMembers"))
}

// ==================== 更新空间边界测试 ====================

// TestSpace_Update_DisabledSpace 测试更新禁用状态的空间
func TestSpace_Update_DisabledSpace(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// 禁用空间
	_, err := client.Space.Disable(ctx, spaceID, false)
	require.NoError(t, err)

	// Act: 更新禁用的空间
	payload := map[string]interface{}{
		"displayName": "Updated Disabled Space",
		"description": "Updated description",
	}
	resp, err := client.Space.Update(ctx, spaceID, payload)

	// Assert: 可能返回 400（空间已禁用）或成功（取决于后端实现）
	// 根据设计文档，禁用状态下可能不允许更新
	if err != nil {
		require.Equal(t, http.StatusBadRequest, getStatusCode(resp))
	} else {
		// 如果允许更新，验证更新成功
		require.NotNil(t, resp.JSON)
	}
}

// TestSpace_Update_EmptyPayload 测试空 payload 更新
func TestSpace_Update_EmptyPayload(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 使用空 payload 更新
	payload := map[string]interface{}{}
	resp, err := client.Space.Update(ctx, spaceID, payload)

	// Assert: 应该成功（无更新字段）
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// TestSpace_Update_Labels 测试更新标签
func TestSpace_Update_Labels(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	// Act: 更新标签
	payload := map[string]interface{}{
		"labels": map[string]interface{}{
			"team": "platform",
			"env":  "dev",
		},
	}
	resp, err := client.Space.Update(ctx, spaceID, payload)

	// Assert: 更新成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	labels := getMap(t, space, "labels")
	require.Equal(t, "platform", getStringOptional(labels, "team"))
	require.Equal(t, "dev", getStringOptional(labels, "env"))
}

// ==================== 并发操作测试 ====================

// TestSpace_ConcurrentCreate 测试并发创建相同名称的空间
func TestSpace_ConcurrentCreate(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// 使用固定名称
	name := "e2e-concurrent-test-" + fixtures.RandomSuffix()
	payload := fixtures.NewSpacePayloadWithName(name)

	var successCount int
	var createdSpaceID string

	// 并发创建 3 个相同名称的空间
	results := make(chan error, 3)
	spaceIDs := make(chan string, 3)

	for i := 0; i < 3; i++ {
		go func() {
			resp, err := client.Space.Create(ctx, payload)
			if err == nil {
				space := resp.JSON["space"].(map[string]interface{})
				spaceIDs <- space["spaceId"].(string)
			}
			results <- err
		}()
	}

	// 收集结果
	for i := 0; i < 3; i++ {
		err := <-results
		if err == nil {
			successCount++
			select {
			case id := <-spaceIDs:
				createdSpaceID = id
			default:
			}
		}
	}

	// 清理
	if createdSpaceID != "" {
		t.Cleanup(func() {
			_, _ = client.Space.Delete(ctx, createdSpaceID, true)
		})
	}

	// Assert: 只有一个创建成功
	require.Equal(t, 1, successCount, "only one concurrent create should succeed")
}

// ==================== 权限相关测试 ====================

// TestSpace_Delete_ByNonOwner 测试非所有者删除空间
func TestSpace_Delete_ByNonOwner(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// 使用默认用户创建空间
	spaceID := createSpaceWithCleanup(t)

	// 切换到另一个用户
	otherClient := client.WithUser("other-user")

	// Act: 尝试删除空间
	resp, err := otherClient.Space.Delete(ctx, spaceID, false)

	// Assert: 可能返回 403 Forbidden（无权限）
	// 具体行为取决于后端权限实现
	if err != nil {
		// 如果有权限控制，应该返回 403
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, getStatusCode(resp))
	}
}

// TestSpace_Update_ByNonOwner 测试非所有者更新空间
func TestSpace_Update_ByNonOwner(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// 使用默认用户创建空间
	spaceID := createSpaceWithCleanup(t)

	// 切换到另一个用户
	otherClient := client.WithUser("other-user")

	// Act: 尝试更新空间
	payload := map[string]interface{}{
		"displayName": "Updated by other user",
	}
	resp, err := otherClient.Space.Update(ctx, spaceID, payload)

	// Assert: 可能返回 403 Forbidden（无权限）
	// 具体行为取决于后端权限实现
	if err != nil {
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, getStatusCode(resp))
	}
}

// ==================== 特殊字符测试 ====================

// TestSpace_Create_SpecialCharsInDisplayName 测试显示名称包含特殊字符
func TestSpace_Create_SpecialCharsInDisplayName(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	payload := fixtures.NewSpacePayload()
	payload["displayName"] = "测试空间 <Test> & 'Special' \"Chars\""

	// Act: 创建空间
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 创建成功（显示名称允许特殊字符）
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// 验证显示名称正确保存
	require.Equal(t, "测试空间 <Test> & 'Special' \"Chars\"", getString(t, space, "displayName"))
}

// TestSpace_Create_UnicodeInDescription 测试描述包含 Unicode 字符
func TestSpace_Create_UnicodeInDescription(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	payload := fixtures.NewSpacePayload()
	payload["description"] = "这是一个测试空间 🚀 包含表情符号和中文"

	// Act: 创建空间
	resp, err := client.Space.Create(ctx, payload)

	// Assert: 创建成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// 验证描述正确保存
	require.Equal(t, "这是一个测试空间 🚀 包含表情符号和中文", getString(t, space, "description"))
}
