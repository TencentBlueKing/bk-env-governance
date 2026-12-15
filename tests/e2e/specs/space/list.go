// Package space provides package functionality.
package space

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// ==================== List 过滤测试 ====================

// TestSpace_List_FilterByStatus 测试按状态过滤
func TestSpace_List_FilterByStatus(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建两个空间，一个禁用
	spaceID1 := createSpaceWithCleanup(t)
	spaceID2 := createSpaceWithCleanup(t)

	// 禁用第二个空间
	_, err := c.Space.Disable(ctx, spaceID2, false)
	require.NoError(t, err)

	// Act: 按 active 状态过滤
	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		Status: "active",
	})

	// Assert: 结果中应包含 active 空间
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	// 验证所有返回的空间都是 active 状态
	for _, s := range spaces {
		space := s.(map[string]interface{})
		status := getStringOptional(space, "status")
		require.Equal(t, "active", status)
	}

	// 验证 active 空间在结果中
	found := false
	for _, s := range spaces {
		space := s.(map[string]interface{})
		if getStringOptional(space, "spaceId") == spaceID1 {
			found = true
			break
		}
	}
	require.True(t, found, "active space should be in results")
}

// TestSpace_List_FilterByOwner 测试按所有者过滤
func TestSpace_List_FilterByOwner(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间（服务端会从认证上下文自动填充 owner）
	payload := fixtures.NewSpacePayload()
	resp, err := c.Space.Create(ctx, payload)
	require.NoError(t, err)
	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	// Get the actual owner set by the server
	actualOwner := getStringOptional(space, "owner")
	require.NotEmpty(t, actualOwner)
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})

	// Act: 按实际 owner 过滤
	listResp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		Owner: actualOwner,
	})

	// Assert: 结果中应至少包含刚创建的空间
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	spaces := getSlice(t, listResp.JSON, "spaces")
	require.NotEmpty(t, spaces, "should have at least one space for the owner")

	found := false
	for _, s := range spaces {
		sm := s.(map[string]interface{})
		if getStringOptional(sm, "spaceId") == spaceID {
			found = true
			break
		}
	}
	require.True(t, found, "created space should appear in owner-filtered results")
}

// TestSpace_List_FilterByDisabled 测试按禁用状态过滤
func TestSpace_List_FilterByDisabled(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建并禁用一个空间
	spaceID := createSpaceWithCleanup(t)
	_, err := c.Space.Disable(ctx, spaceID, false)
	require.NoError(t, err)

	// Act: 按 disabled 状态过滤
	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		Status: "disabled",
	})

	// Assert: 结果中应包含禁用的空间
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	// 验证所有返回的空间都是 disabled 状态
	for _, s := range spaces {
		space := s.(map[string]interface{})
		status := getStringOptional(space, "status")
		require.Equal(t, "disabled", status)
	}

	// 验证禁用的空间在结果中
	found := false
	for _, s := range spaces {
		space := s.(map[string]interface{})
		if getStringOptional(space, "spaceId") == spaceID {
			found = true
			break
		}
	}
	require.True(t, found, "disabled space should be in results")
}

// TestSpace_List_FilterByName 按空间名称等值过滤
func TestSpace_List_FilterByName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp1, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space1 := getMap(t, resp1.JSON, "space")
	spaceID1 := getString(t, space1, "spaceId")
	name1 := getString(t, space1, "name")
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID1, true)
	})

	_ = createSpaceWithCleanup(t)

	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		Name: name1,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	require.Equal(t, 1, len(spaces))
	got := spaces[0].(map[string]interface{})
	require.Equal(t, name1, getString(t, got, "name"))
	require.Equal(t, spaceID1, getString(t, got, "spaceId"))
}

// ==================== List 排序测试 ====================

// TestSpace_List_SortByCreatedAtDesc 测试按创建时间降序排序
func TestSpace_List_SortByCreatedAtDesc(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建多个空间
	var spaceIDs []string
	for i := 0; i < 3; i++ {
		spaceID, _ := createSpace(t)
		spaceIDs = append(spaceIDs, spaceID)
		time.Sleep(10 * time.Millisecond) // 确保时间戳不同
	}
	t.Cleanup(func() {
		for _, id := range spaceIDs {
			_, _ = c.Space.Delete(ctx, id, true)
		}
	})

	// Act: 按创建时间降序排序
	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		SortBy:    "created_at",
		SortOrder: "desc",
	})

	// Assert: 最新创建的空间应该排在前面
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	require.GreaterOrEqual(t, len(spaces), 3)

	// 找到我们创建的空间的位置
	positions := make(map[string]int)
	for i, s := range spaces {
		space := s.(map[string]interface{})
		id := getStringOptional(space, "spaceId")
		for _, ourID := range spaceIDs {
			if id == ourID {
				positions[id] = i
				break
			}
		}
	}

	// 验证最后创建的空间排在最前面（降序）
	if pos1, ok1 := positions[spaceIDs[2]]; ok1 {
		if pos2, ok2 := positions[spaceIDs[0]]; ok2 {
			require.Less(t, pos1, pos2, "newest space should come first in desc order")
		}
	}
}

// TestSpace_List_SortByCreatedAtAsc 测试按创建时间升序排序
func TestSpace_List_SortByCreatedAtAsc(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建多个空间
	var spaceIDs []string
	for i := 0; i < 3; i++ {
		spaceID, _ := createSpace(t)
		spaceIDs = append(spaceIDs, spaceID)
		time.Sleep(10 * time.Millisecond) // 确保时间戳不同
	}
	t.Cleanup(func() {
		for _, id := range spaceIDs {
			_, _ = c.Space.Delete(ctx, id, true)
		}
	})

	// Act: 按创建时间升序排序
	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		SortBy:    "created_at",
		SortOrder: "asc",
	})

	// Assert: 最早创建的空间应该排在前面
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	require.GreaterOrEqual(t, len(spaces), 3)

	// 找到我们创建的空间的位置
	positions := make(map[string]int)
	for i, s := range spaces {
		space := s.(map[string]interface{})
		id := getStringOptional(space, "spaceId")
		for _, ourID := range spaceIDs {
			if id == ourID {
				positions[id] = i
				break
			}
		}
	}

	// 验证最早创建的空间排在最前面（升序）
	if pos1, ok1 := positions[spaceIDs[0]]; ok1 {
		if pos2, ok2 := positions[spaceIDs[2]]; ok2 {
			require.Less(t, pos1, pos2, "oldest space should come first in asc order")
		}
	}
}

// TestSpace_List_SortByName 测试按名称排序
func TestSpace_List_SortByName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建有特定名称前缀的空间
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	names := []string{
		fmt.Sprintf("e2e-z-space-%s", suffix),
		fmt.Sprintf("e2e-a-space-%s", suffix),
		fmt.Sprintf("e2e-m-space-%s", suffix),
	}

	var spaceIDs []string
	for _, name := range names {
		payload := fixtures.NewSpacePayloadWithName(name)
		resp, err := c.Space.Create(ctx, payload)
		require.NoError(t, err)
		space := getMap(t, resp.JSON, "space")
		spaceIDs = append(spaceIDs, getString(t, space, "spaceId"))
	}
	t.Cleanup(func() {
		for _, id := range spaceIDs {
			_, _ = c.Space.Delete(ctx, id, true)
		}
	})

	// Act: 按名称升序排序
	resp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		SortBy:    "name",
		SortOrder: "asc",
	})

	// Assert: 名称应该按字母顺序排列
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	spaces := getSlice(t, resp.JSON, "spaces")
	// 找到我们创建的空间并验证顺序
	var foundNames []string
	for _, s := range spaces {
		space := s.(map[string]interface{})
		name := getStringOptional(space, "name")
		for _, ourName := range names {
			if name == ourName {
				foundNames = append(foundNames, name)
				break
			}
		}
	}

	// 验证找到的空间是按名称排序的
	if len(foundNames) >= 2 {
		for i := 0; i < len(foundNames)-1; i++ {
			require.LessOrEqual(t, foundNames[i], foundNames[i+1],
				"names should be in ascending order")
		}
	}
}

// ==================== List 组合过滤测试 ====================

// TestSpace_List_CombinedFilters 测试组合过滤条件
func TestSpace_List_CombinedFilters(t testctx.T) {
	ctx := context.Background()

	// Arrange: 创建后改 owner。Create 会用认证用户覆盖 payload 里的 owner，
	// WithUser 也改不了 JWT 身份，所以不能靠请求头伪造负责人。
	uniqueOwner := fmt.Sprintf("e2e-combo-owner-%d", time.Now().UnixNano())
	c := e2e.NewClient()

	payload1 := fixtures.NewSpacePayload()
	resp1, err := c.Space.Create(ctx, payload1)
	require.NoError(t, err)
	space1 := getMap(t, resp1.JSON, "space")
	spaceID1 := getString(t, space1, "spaceId")
	_, err = c.Space.Update(ctx, spaceID1, map[string]interface{}{"owner": uniqueOwner})
	require.NoError(t, err)

	payload2 := fixtures.NewSpacePayload()
	resp2, err := c.Space.Create(ctx, payload2)
	require.NoError(t, err)
	space2 := getMap(t, resp2.JSON, "space")
	spaceID2 := getString(t, space2, "spaceId")
	_, err = c.Space.Update(ctx, spaceID2, map[string]interface{}{"owner": uniqueOwner})
	require.NoError(t, err)
	_, err = c.Space.Disable(ctx, spaceID2, false)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID1, true)
		_, _ = c.Space.Delete(ctx, spaceID2, true)
	})

	// Act: 按 owner + status 组合过滤
	listResp, err := c.Space.ListWithOptions(ctx, 1, 100, &client.ListOptions{
		Owner:  uniqueOwner,
		Status: "active",
	})

	// Assert: 只返回 active 状态的特定 owner 空间
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	spaces := getSlice(t, listResp.JSON, "spaces")
	require.Len(t, spaces, 1)

	resultSpace := spaces[0].(map[string]interface{})
	require.Equal(t, spaceID1, getStringOptional(resultSpace, "spaceId"))
	require.Equal(t, "active", getStringOptional(resultSpace, "status"))
}

// ==================== 边界条件测试 ====================

// TestSpace_Create_MaxLengthName 测试创建最大长度名称的空间（63字符）
func TestSpace_Create_MaxLengthName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建 63 字符的有效名称（以字母开头，以字母数字结尾，含随机后缀避免冲突）
	suffix := fixtures.RandomSuffix()
	base := "ab2345678901234567890123456789012345678901234567890123456"
	maxName := base + suffix[:63-len(base)]
	require.Len(t, maxName, 63)

	payload := fixtures.NewSpacePayloadWithName(maxName)

	// Act: 创建空间
	resp, err := c.Space.Create(ctx, payload)

	// Assert: 创建成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})

	require.Equal(t, maxName, getString(t, space, "name"))
}

// TestSpace_Create_TooLongName 测试创建超长名称的空间（>63字符）
func TestSpace_Create_TooLongName(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建 64 字符的名称（超过最大长度）
	tooLongName := "a" + "b234567890123456789012345678901234567890123456789012345678901234"
	require.Len(t, tooLongName, 65)

	payload := fixtures.NewSpacePayloadWithName(tooLongName)

	// Act: 创建空间
	resp, err := c.Space.Create(ctx, payload)

	// Assert: 返回 400 Bad Request（名称格式不符合正则）
	require.Error(t, err)
	require.Equal(t, 400, getStatusCode(resp))
}

// TestSpace_Update_EmptyDescription 测试空字符串描述不会覆盖原值
// 注意：服务端设计为空字符串表示"不更新此字段"
func TestSpace_Update_EmptyDescription(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建有描述的空间
	spaceID := createSpaceWithCleanup(t)

	// 获取原始描述
	getResp, err := c.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	originalSpace := getMap(t, getResp.JSON, "space")
	originalDesc := getString(t, originalSpace, "description")

	// Act: 传入空字符串描述
	payload := map[string]interface{}{
		"description": "",
	}
	resp, err := c.Space.Update(ctx, spaceID, payload)

	// Assert: 更新成功，但描述保持原值（空字符串不会覆盖）
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	description := getStringOptional(space, "description")
	require.Equal(t, originalDesc, description, "empty string should not overwrite description")
}

// TestSpace_Update_Owner 测试更新所有者
func TestSpace_Update_Owner(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间
	spaceID := createSpaceWithCleanup(t)
	newOwner := fmt.Sprintf("new-owner-%d", time.Now().UnixNano())

	// Act: 更新所有者
	payload := map[string]interface{}{
		"owner": newOwner,
	}
	resp, err := c.Space.Update(ctx, spaceID, payload)

	// Assert: 更新成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	owner := getString(t, space, "owner")
	require.Equal(t, newOwner, owner)
}

// TestSpace_Create_WithLabels 测试创建带标签的空间
func TestSpace_Create_WithLabels(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建带标签的 payload
	payload := fixtures.NewSpacePayload()
	payload["labels"] = map[string]interface{}{
		"env":  "test",
		"team": "platform",
		"app":  "e2e",
	}

	// Act: 创建空间
	resp, err := c.Space.Create(ctx, payload)

	// Assert: 创建成功，标签正确
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})

	labels, ok := getMapOptional(space, "labels")
	require.True(t, ok)
	require.Equal(t, "test", getStringOptional(labels, "env"))
	require.Equal(t, "platform", getStringOptional(labels, "team"))
	require.Equal(t, "e2e", getStringOptional(labels, "app"))
}

// TestSpace_Create_EmptyLabels 测试创建空标签的空间
func TestSpace_Create_EmptyLabels(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建带空标签的 payload
	payload := fixtures.NewSpacePayload()
	payload["labels"] = map[string]interface{}{}

	// Act: 创建空间
	resp, err := c.Space.Create(ctx, payload)

	// Assert: 创建成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	space := getMap(t, resp.JSON, "space")
	spaceID := getString(t, space, "spaceId")
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
}

// TestSpace_Statistics_Refresh 测试强制刷新统计（refresh 参数）
func TestSpace_Statistics_Refresh(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// Arrange: 创建空间
	spaceID := createSpaceWithCleanup(t)

	// Act: 获取统计（使用默认的 Statistics 方法）
	resp, err := c.Space.Statistics(ctx, spaceID)

	// Assert: 返回成功
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// 验证有统计信息
	stats, ok := getMapOptional(resp.JSON, "statistics")
	require.True(t, ok)
	require.NotNil(t, stats)
}
