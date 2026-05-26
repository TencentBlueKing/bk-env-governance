// Package member provides package functionality.
package member

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	testSpaceID = "space-perm-test"
	testEnvID   = "env-1"
)

// setupPermissionTest creates memberStore, spaceStore, seeds space and member, returns Service.
func setupPermissionTest(t *testing.T, userID, roleCode, scopeType string, envIDs []string) *Service {
	t.Helper()
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceStore.spaces[1] = newTestSpace(testSpaceID, model.StatusActive, 10, 1)
	memberStore.seed(newTestMember(testSpaceID, userID, roleCode, scopeType, envIDs, nil))
	return NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)
}

// checkPerm calls CheckPermission and returns allowed.
func checkPerm(t *testing.T, svc *Service, userID, permission, resourceType, resourceID string) bool {
	t.Helper()
	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      testSpaceID,
		UserId:       userID,
		Permission:   permission,
		ResourceType: resourceType,
		ResourceId:   resourceID,
	})
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	return resp.Allowed
}

// TestRolePermissions 测试 5 种角色对各类权限的 Allow/Deny 边界。
func TestRolePermissions(t *testing.T) {
	t.Run("SpaceAdmin_所有权限允许", func(t *testing.T) {
		svc := setupPermissionTest(t, "admin", RoleSpaceAdmin, model.ScopeTypeSpace, nil)
		allowed := []string{
			PermSpaceRead, PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers,
			PermEnvCreate, PermEnvRead, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentDelete, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		}
		for _, perm := range allowed {
			if !checkPerm(t, svc, "admin", perm, model.ScopeTypeSpace, "") {
				t.Errorf("SpaceAdmin 应有 %s 权限", perm)
			}
		}
	})

	t.Run("EnvAdmin_环境管理允许_空间管理拒绝", func(t *testing.T) {
		svc := setupPermissionTest(t, "envadmin", RoleEnvAdmin, model.ScopeTypeEnvironment, []string{testEnvID})

		// 空间级权限：EnvAdmin 为环境范围，空间级检查会因 scope 不足而拒绝
		spaceDenied := []string{PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers}
		for _, perm := range spaceDenied {
			if checkPerm(t, svc, "envadmin", perm, model.ScopeTypeSpace, "") {
				t.Errorf("EnvAdmin 不应有空间级 %s 权限", perm)
			}
		}

		// 环境级权限：环境管理全部允许
		envAllowed := []string{
			PermEnvCreate, PermEnvRead, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentDelete, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		}
		for _, perm := range envAllowed {
			if !checkPerm(t, svc, "envadmin", perm, model.ScopeTypeEnvironment, testEnvID) {
				t.Errorf("EnvAdmin 应有环境级 %s 权限", perm)
			}
		}
	})

	t.Run("Developer_组件和变量操作允许_管理操作拒绝", func(t *testing.T) {
		svc := setupPermissionTest(t, "dev", RoleDeveloper, model.ScopeTypeEnvironment, []string{testEnvID})

		allowed := []string{
			PermEnvRead, PermEnvDeploy,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		}
		for _, perm := range allowed {
			if !checkPerm(t, svc, "dev", perm, model.ScopeTypeEnvironment, testEnvID) {
				t.Errorf("Developer 应有 %s 权限", perm)
			}
		}

		denied := []string{
			PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers,
			PermEnvCreate, PermEnvUpdate, PermEnvDelete, PermEnvManageMembers,
			PermComponentDelete,
		}
		for _, perm := range denied {
			if checkPerm(t, svc, "dev", perm, model.ScopeTypeEnvironment, testEnvID) {
				t.Errorf("Developer 不应有 %s 权限", perm)
			}
		}
	})

	t.Run("Operator_操作权限允许_管理和开发权限拒绝", func(t *testing.T) {
		svc := setupPermissionTest(t, "op", RoleOperator, model.ScopeTypeEnvironment, []string{testEnvID})

		allowed := []string{
			PermEnvRead,
			PermComponentRead, PermComponentOperate,
			PermAuditRead,
			PermTaskRead,
		}
		for _, perm := range allowed {
			if !checkPerm(t, svc, "op", perm, model.ScopeTypeEnvironment, testEnvID) {
				t.Errorf("Operator 应有 %s 权限", perm)
			}
		}

		denied := []string{
			PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers,
			PermEnvCreate, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentUpdate, PermComponentDelete,
			PermTaskCancel,
		}
		for _, perm := range denied {
			if checkPerm(t, svc, "op", perm, model.ScopeTypeEnvironment, testEnvID) {
				t.Errorf("Operator 不应有 %s 权限", perm)
			}
		}
	})

	t.Run("Viewer_只有读权限", func(t *testing.T) {
		svc := setupPermissionTest(t, "viewer", RoleViewer, model.ScopeTypeSpace, nil)

		allowed := []string{
			PermSpaceRead,
			PermEnvRead,
			PermComponentRead,
			PermAuditRead,
			PermTaskRead,
		}
		for _, perm := range allowed {
			if !checkPerm(t, svc, "viewer", perm, model.ScopeTypeSpace, "") {
				t.Errorf("Viewer 应有 %s 权限", perm)
			}
		}

		denied := []string{
			PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers,
			PermEnvCreate, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentUpdate, PermComponentDelete, PermComponentOperate,
			PermTaskCancel,
		}
		for _, perm := range denied {
			if checkPerm(t, svc, "viewer", perm, model.ScopeTypeSpace, "") {
				t.Errorf("Viewer 不应有 %s 权限", perm)
			}
		}
	})
}

// TestRolePermissions_EmptyEnvironmentIDsAllEnvs 环境级角色且 environment_ids 为空时，对该空间下任意环境均有权限。
func TestRolePermissions_EmptyEnvironmentIDsAllEnvs(t *testing.T) {
	svc := setupPermissionTest(t, "devall", RoleDeveloper, model.ScopeTypeEnvironment, nil)

	if !checkPerm(t, svc, "devall", PermEnvDeploy, model.ScopeTypeEnvironment, testEnvID) {
		t.Error("空 environment_ids 应在 env-1 有 PermEnvDeploy")
	}
	if !checkPerm(t, svc, "devall", PermEnvDeploy, model.ScopeTypeEnvironment, "env-other") {
		t.Error("空 environment_ids 应在其他环境 ID 上同样有 PermEnvDeploy")
	}
}

// TestRolePermissions_ScopeBoundary 测试权限范围边界：环境范围成员访问非授权环境应拒绝。
func TestRolePermissions_ScopeBoundary(t *testing.T) {
	svc := setupPermissionTest(t, "dev", RoleDeveloper, model.ScopeTypeEnvironment, []string{testEnvID})

	// 在 env-1 内应有 PermEnvDeploy
	if !checkPerm(t, svc, "dev", PermEnvDeploy, model.ScopeTypeEnvironment, testEnvID) {
		t.Error("Developer 在 env-1 应有 PermEnvDeploy")
	}

	// 在 env-2 内应拒绝（不在授权范围）
	if checkPerm(t, svc, "dev", PermEnvDeploy, model.ScopeTypeEnvironment, "env-2") {
		t.Error("Developer 在 env-2 应拒绝 PermEnvDeploy")
	}
}
