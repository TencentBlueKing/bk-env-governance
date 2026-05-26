// Package member contains E2E coverage for member APIs.
package member

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestMember_Add_List verifies members can be added and listed.
func TestMember_Add_List(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)

	// Act
	resp, err := client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// Assert
	resp, err = client.Member.List(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// TestMember_Add_Get_Update_Remove verifies the full member lifecycle.
func TestMember_Add_Get_Update_Remove(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)

	// Act
	addResp, err := client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	require.NotNil(t, addResp.JSON)
	userID := memberPayload["userId"].(string)

	// Assert
	getResp, err := client.Member.Get(ctx, spaceID, userID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)
	member := getMap(t, getResp.JSON, "member")
	require.Equal(t, userID, getStringAny(t, member, "user_id", "userId"))

	// Act: 更新成员（保持 viewer 角色，避免成为唯一管理员导致无法移除）
	updateResp, err := client.Member.Update(ctx, spaceID, userID, map[string]interface{}{
		"role": "viewer",
		"scope": map[string]interface{}{
			"type": "space",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, updateResp.JSON)

	// Assert
	updated := getMap(t, updateResp.JSON, "member")
	require.Equal(t, "viewer", getString(t, updated, "role"))

	// Act
	_, err = client.Member.Remove(ctx, spaceID, userID)
	// Assert
	require.NoError(t, err)
}

// TestMember_Batch_Add_Remove verifies batch member changes can be applied and rolled back.
func TestMember_Batch_Add_Remove(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	member1 := fixtures.NewMemberPayload("viewer", "space", nil)
	member2 := fixtures.NewMemberPayload("viewer", "space", nil)

	// Act
	addResp, err := client.Member.BatchAdd(ctx, spaceID, map[string]interface{}{
		"members": []map[string]interface{}{member1, member2},
	})
	require.NoError(t, err)
	require.NotNil(t, addResp.JSON)

	// Assert
	_, err = client.Member.BatchRemove(ctx, spaceID, map[string]interface{}{
		"userIds": []string{
			member1["userId"].(string),
			member2["userId"].(string),
		},
	})
	require.NoError(t, err)
}

// TestMember_CheckPermission verifies permission checks reflect member roles.
func TestMember_CheckPermission(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	_, err := client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	userID := memberPayload["userId"].(string)

	// Act
	resp, err := client.Member.CheckPermission(ctx, spaceID, map[string]interface{}{
		"userId":     userID,
		"permission": "env:deploy",
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// Assert
	allowed := getBool(t, resp.JSON, "allowed")
	require.False(t, allowed)
}

// TestMember_ListUserSpaces verifies a user can list accessible spaces.
func TestMember_ListUserSpaces(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	_, err := client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	userID := memberPayload["userId"].(string)

	// Act
	resp, err := client.Member.ListUserSpaces(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// Assert
	spaces := getSlice(t, resp.JSON, "spaces")
	require.GreaterOrEqual(t, len(spaces), 1)
}

// TestMember_GetUserPermissions verifies user permissions can be queried by space.
func TestMember_GetUserPermissions(t testctx.T) {
	// Arrange
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID, _ := createSpace(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	_, err := client.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	userID := memberPayload["userId"].(string)

	// Act
	resp, err := client.Member.GetUserPermissions(ctx, spaceID, userID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	// Assert
	perms := getSlice(t, resp.JSON, "permissions")
	require.NotEmpty(t, perms)
}
