// Package member provides package functionality.
package member

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	authpkg "github.com/Tencent/bk-env-governance/pkg/auth"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/grpc/metadata"
)

func ctxWithUser(userID string) context.Context {
	md := metadata.Pairs("x-user-id", userID, "x-user-name", userID)
	return metadata.NewIncomingContext(context.Background(), md)
}

func TestAddMemberSuccess(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 0)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:   "space-test-1",
		UserId:    "user-1",
		UserName:  "张三",
		UserEmail: "zhangsan@example.com",
		Role:      RoleDeveloper,
		Scope: &pb.MemberScope{
			Type:           model.ScopeTypeEnvironment,
			EnvironmentIds: []string{"env-1"},
		},
	})
	// Assert
	if err != nil {
		t.Fatalf("AddMember 返回错误: %v", err)
	}
	if resp.Member == nil || resp.Member.UserId != "user-1" {
		t.Fatalf("AddMember 返回成员信息异常")
	}
}

func TestAddMemberExists(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 0)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	_, _ = svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  "space-test-1",
		UserId:   "user-1",
		UserName: "张三",
		Role:     RoleViewer,
		Scope: &pb.MemberScope{
			Type: model.ScopeTypeSpace,
		},
	})
	_, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  "space-test-1",
		UserId:   "user-1",
		UserName: "张三",
		Role:     RoleViewer,
		Scope: &pb.MemberScope{
			Type: model.ScopeTypeSpace,
		},
	})
	// Assert
	if err == nil || !errors.Is(err, ErrMemberExists) {
		t.Fatalf("期望成员已存在错误, 实际: %v", err)
	}
}

func TestRemoveMemberLastAdmin(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 1)

	memberStore.seed(newTestMember(spaceID, "admin", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act — operator is the admin themselves (self-removal)
	err := svc.RemoveMember(ctxWithUser("admin"), &pb.RemoveMemberRequest{
		SpaceId: "space-test-1",
		UserId:  "admin",
	})
	// Assert
	if err == nil || !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("期望无法移除唯一管理员错误, 实际: %v", err)
	}
}

func TestUpdateMemberDowngradeLastAdmin(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 1)

	memberStore.seed(newTestMember(spaceID, "admin", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act — operator is the admin themselves (self-downgrade)
	_, err := svc.UpdateMember(ctxWithUser("admin"), &pb.UpdateMemberRequest{
		SpaceId: "space-test-1",
		UserId:  "admin",
		Role:    RoleViewer,
	})
	// Assert
	if err == nil || !errors.Is(err, ErrLastAdminDowngrade) {
		t.Fatalf("期望无法降级唯一管理员错误, 实际: %v", err)
	}
}

func TestCheckPermission(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 0)

	memberStore.seed(newTestMember(spaceID, "dev", RoleDeveloper, model.ScopeTypeEnvironment, []string{"env-1"}, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      "space-test-1",
		UserId:       "dev",
		Permission:   PermEnvDeploy,
		ResourceType: model.ScopeTypeEnvironment,
		ResourceId:   "env-1",
	})
	// Assert
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	if !resp.Allowed {
		t.Fatalf("期望允许部署权限")
	}

	// Act
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      "space-test-1",
		UserId:       "dev",
		Permission:   PermEnvDelete,
		ResourceType: model.ScopeTypeEnvironment,
		ResourceId:   "env-1",
	})
	// Assert
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	if resp.Allowed {
		t.Fatalf("期望拒绝删除权限")
	}

	// Act
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      "space-test-1",
		UserId:       "dev",
		Permission:   PermEnvRead,
		ResourceType: model.ScopeTypeEnvironment,
		ResourceId:   "env-2",
	})
	// Assert
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	if resp.Allowed {
		t.Fatalf("期望环境不在范围内被拒绝")
	}
}

func TestCheckPermissionExpired(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 0)

	expiredAt := time.Now().Add(-time.Hour)
	memberStore.seed(newTestMember(spaceID, "viewer", RoleViewer, model.ScopeTypeSpace, nil, &expiredAt))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:    "space-test-1",
		UserId:     "viewer",
		Permission: PermSpaceRead,
	})
	// Assert
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	if resp.Allowed {
		t.Fatalf("期望过期权限被拒绝")
	}
}

func TestAddMemberQuotaExceeded(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 1, 1)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	_, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  "space-test-1",
		UserId:   "user-2",
		UserName: "李四",
		Role:     RoleViewer,
		Scope: &pb.MemberScope{
			Type: model.ScopeTypeSpace,
		},
	})

	// Assert
	if err == nil || !errors.Is(err, ErrMemberQuotaExceeded) {
		t.Fatalf("期望成员配额超限错误, 实际: %v", err)
	}
}

func TestAddMemberEnvScopeEmptyEnvironmentIDsAllowed(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  "space-test-1",
		UserId:   "user-3",
		UserName: "王五",
		Role:     RoleDeveloper,
		Scope: &pb.MemberScope{
			Type: model.ScopeTypeEnvironment,
		},
	})

	// Assert
	if err != nil {
		t.Fatalf("环境级角色且 environment_ids 为空应添加成功, 实际: %v", err)
	}
	if resp == nil || resp.Member == nil || resp.Member.Scope == nil {
		t.Fatal("期望返回成员信息")
	}
	if resp.Member.Scope.Type != model.ScopeTypeEnvironment {
		t.Fatalf("期望 scope 为 environment, 实际: %s", resp.Member.Scope.Type)
	}
	if len(resp.Member.Scope.EnvironmentIds) != 0 {
		t.Fatalf("期望 environment_ids 为空, 实际: %v", resp.Member.Scope.EnvironmentIds)
	}
}

func TestUpdateMemberInvalidRole(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 2, 1)
	memberStore.seed(newTestMember(spaceID, "user-4", RoleViewer, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	_, err := svc.UpdateMember(context.Background(), &pb.UpdateMemberRequest{
		SpaceId: "space-test-1",
		UserId:  "user-4",
		Role:    "invalid_role",
	})

	// Assert
	if err == nil || !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("期望无效角色错误, 实际: %v", err)
	}
}

func TestListMembersFilters(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	memberStore.seed(newTestMember(spaceID, "alice", RoleDeveloper, model.ScopeTypeEnvironment, []string{"env-1"}, nil))
	memberStore.seed(newTestMember(spaceID, "bob", RoleDeveloper, model.ScopeTypeEnvironment, []string{"env-2"}, nil))
	memberStore.seed(newTestMember(spaceID, "charlie", RoleViewer, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.ListMembers(context.Background(), &pb.ListMembersRequest{
		SpaceId:       "space-test-1",
		EnvironmentId: "env-1",
		Keyword:       "alice",
		Page:          1,
		PageSize:      10,
	})

	// Assert
	if err != nil {
		t.Fatalf("ListMembers 返回错误: %v", err)
	}
	if resp.Total != 1 || len(resp.Members) != 1 {
		t.Fatalf("期望过滤后只有 1 条记录, 实际: %d", resp.Total)
	}
}

func TestGetUserPermissions(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)
	memberStore.seed(newTestMember(spaceID, "viewer", RoleViewer, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.GetUserPermissions(context.Background(), &pb.GetUserPermissionsRequest{
		SpaceId: "space-test-1",
		UserId:  "viewer",
	})

	// Assert
	if err != nil {
		t.Fatalf("GetUserPermissions 返回错误: %v", err)
	}
	if !containsPermission(resp.Permissions, PermSpaceRead) {
		t.Fatalf("期望包含空间读取权限")
	}
}

func TestListUserSpaces(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)
	spaceStore.spaces[1].Name = "demo-space"
	memberStore.seed(newTestMember(spaceID, "user-5", RoleViewer, model.ScopeTypeSpace, nil, nil))

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
	)

	// Act
	resp, err := svc.ListUserSpaces(context.Background(), &pb.ListUserSpacesRequest{
		UserId:   "user-5",
		Page:     1,
		PageSize: 10,
	})

	// Assert
	if err != nil {
		t.Fatalf("ListUserSpaces 返回错误: %v", err)
	}
	if len(resp.Spaces) != 1 {
		t.Fatalf("期望返回 1 个空间, 实际: %d", len(resp.Spaces))
	}
	if resp.Spaces[0].SpaceName != "demo-space" {
		t.Fatalf("期望空间名称为 demo-space")
	}
}

func TestListUserEnvironments(t *testing.T) {
	// Arrange
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	envStore := newFakeEnvironmentStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
		envStore.reset()
	})
	spaceID := "space-test-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)
	memberStore.seed(newTestMember(spaceID, "user-6", RoleViewer, model.ScopeTypeSpace, nil, nil))
	envStore.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 1},
		EnvironmentID: "env-1",
		SpaceID:       "space-test-1",
		Name:          "dev",
	})
	envStore.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 2},
		EnvironmentID: "env-2",
		SpaceID:       "space-test-1",
		Name:          "staging",
	})

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithEnvironmentStore(envStore),
	)

	// Act
	resp, err := svc.ListUserEnvironments(context.Background(), &pb.ListUserEnvironmentsRequest{
		SpaceId: "space-test-1",
		UserId:  "user-6",
	})

	// Assert
	if err != nil {
		t.Fatalf("ListUserEnvironments 返回错误: %v", err)
	}
	if len(resp.Environments) != 2 {
		t.Fatalf("期望返回 2 个环境, 实际: %d", len(resp.Environments))
	}
}

func TestGetUserPermissions_GlobalAdminVirtualRole(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-ga-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithGlobalAdminChecker(authpkg.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	resp, err := svc.GetUserPermissions(context.Background(), &pb.GetUserPermissionsRequest{
		SpaceId: spaceID,
		UserId:  "root",
	})
	if err != nil {
		t.Fatalf("GetUserPermissions 返回错误: %v", err)
	}
	if resp.Role != "global_admin" {
		t.Fatalf("期望角色为 global_admin, 实际: %s", resp.Role)
	}
	if resp.Scope == nil || resp.Scope.Type != model.ScopeTypeSpace {
		t.Fatalf("期望返回空间级 scope, 实际: %+v", resp.Scope)
	}
	if !containsPermission(resp.Permissions, PermComponentDelete) {
		t.Fatalf("期望包含全量权限")
	}
}

func TestCheckPermission_GlobalAdminAllowed(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-ga-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithGlobalAdminChecker(authpkg.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      spaceID,
		UserId:       "root",
		Permission:   PermComponentDelete,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "cmp-1",
	})
	if err != nil {
		t.Fatalf("CheckPermission 返回错误: %v", err)
	}
	if !resp.Allowed || resp.Role != "global_admin" {
		t.Fatalf("期望全局管理员放行, 实际: %+v", resp)
	}
}

func TestBatchCheckPermissions_GlobalAdminAllowed(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-ga-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithGlobalAdminChecker(authpkg.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	resp, err := svc.BatchCheckPermissions(context.Background(), &pb.BatchCheckPermissionsRequest{
		SpaceId: spaceID,
		UserId:  "root",
		Checks: []*pb.PermissionCheckItem{
			{Permission: PermSpaceRead, ResourceType: model.ScopeTypeSpace},
			{Permission: PermEnvDelete, ResourceType: model.ScopeTypeEnvironment, ResourceId: "env-1"},
		},
	})
	if err != nil {
		t.Fatalf("BatchCheckPermissions 返回错误: %v", err)
	}
	if len(resp.Results) != 2 || !resp.Results[0].Allowed || !resp.Results[1].Allowed {
		t.Fatalf("期望全局管理员批量放行, 实际: %+v", resp)
	}
}

func TestListUserSpaces_GlobalAdminReturnsAllSpaces(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceStore.spaces[1] = newTestSpace("space-ga-1", model.StatusActive, 10, 1)
	spaceStore.spaces[1].Name = "demo-space-1"
	spaceStore.spaces[2] = newTestSpace("space-ga-2", model.StatusActive, 10, 1)
	spaceStore.spaces[2].Name = "demo-space-2"

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithGlobalAdminChecker(authpkg.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	resp, err := svc.ListUserSpaces(context.Background(), &pb.ListUserSpacesRequest{
		UserId:   "root",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("ListUserSpaces 返回错误: %v", err)
	}
	if len(resp.Spaces) != 2 || resp.Total != 2 {
		t.Fatalf("期望返回全部空间, 实际: %+v", resp)
	}
}

func TestListUserEnvironments_GlobalAdminReturnsAllEnvironments(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	envStore := newFakeEnvironmentStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
		envStore.reset()
	})
	spaceID := "space-ga-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)
	envStore.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 1},
		EnvironmentID: "env-ga-1",
		SpaceID:       spaceID,
		Name:          "dev",
	})
	envStore.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 2},
		EnvironmentID: "env-ga-2",
		SpaceID:       spaceID,
		Name:          "prod",
	})

	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithEnvironmentStore(envStore),
		WithGlobalAdminChecker(authpkg.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	resp, err := svc.ListUserEnvironments(context.Background(), &pb.ListUserEnvironmentsRequest{
		SpaceId: spaceID,
		UserId:  "root",
	})
	if err != nil {
		t.Fatalf("ListUserEnvironments 返回错误: %v", err)
	}
	if len(resp.Environments) != 2 {
		t.Fatalf("期望返回全部环境, 实际: %d", len(resp.Environments))
	}
	if !containsPermission(resp.Environments[0].Permissions, PermComponentOperate) {
		t.Fatalf("期望环境权限包含全量权限")
	}
}

// ==================== 测试辅助实现 ====================

type fakeMemberStore struct {
	nextID  uint64
	members map[uint64]*model.Member
}

func newFakeMemberStore() *fakeMemberStore {
	return &fakeMemberStore{
		nextID:  0,
		members: make(map[uint64]*model.Member),
	}
}

func (s *fakeMemberStore) reset() {
	s.nextID = 0
	s.members = make(map[uint64]*model.Member)
}

func (s *fakeMemberStore) seed(member *model.Member) {
	_ = s.Create(context.Background(), member)
}

func (s *fakeMemberStore) Create(ctx context.Context, member *model.Member) error {
	s.nextID++
	clone := *member
	clone.ID = s.nextID
	s.members[clone.ID] = &clone
	return nil
}

func (s *fakeMemberStore) Get(ctx context.Context, id uint64) (*model.Member, error) {
	return s.members[id], nil
}

func (s *fakeMemberStore) GetBySpaceAndUser(ctx context.Context, spaceID string, userID string) (*model.Member, error) {
	for _, member := range s.members {
		if member.SpaceID == spaceID && member.UserID == userID {
			return member, nil
		}
	}
	return nil, nil
}

func (s *fakeMemberStore) Update(ctx context.Context, member *model.Member) error {
	if member == nil {
		return nil
	}
	s.members[member.ID] = member
	return nil
}

func (s *fakeMemberStore) Delete(ctx context.Context, id uint64) error {
	delete(s.members, id)
	return nil
}

func (s *fakeMemberStore) DeleteBySpaceAndUser(ctx context.Context, spaceID string, userID string) error {
	for id, member := range s.members {
		if member.SpaceID == spaceID && member.UserID == userID {
			delete(s.members, id)
			return nil
		}
	}
	return nil
}

func (s *fakeMemberStore) List(ctx context.Context, opts *memberstore.ListOptions) ([]*model.Member, int64, error) {
	filtered := make([]*model.Member, 0)
	for _, member := range s.members {
		if matchMemberFilters(member, opts.Filters) {
			filtered = append(filtered, member)
		}
	}
	total := int64(len(filtered))
	offset := opts.GetOffset()
	if offset >= len(filtered) {
		return []*model.Member{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], total, nil
}

func (s *fakeMemberStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

func (s *fakeMemberStore) ListByUser(
	ctx context.Context,
	userID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["user_id"] = userID
	return s.List(ctx, opts)
}

func (s *fakeMemberStore) UpdateRole(ctx context.Context, id uint64, roleCode string) error {
	member := s.members[id]
	if member != nil {
		member.RoleCode = roleCode
	}
	return nil
}

func (s *fakeMemberStore) UpdateScope(ctx context.Context, id uint64, scopeType string, envIDs []string) error {
	member := s.members[id]
	if member != nil {
		member.Scope.Type = scopeType
		member.Scope.EnvironmentIDs = envIDs
	}
	return nil
}

func (s *fakeMemberStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	member := s.members[id]
	if member != nil {
		member.Status = status
	}
	return nil
}

func (s *fakeMemberStore) Exists(ctx context.Context, spaceID string, userID string) (bool, error) {
	member, _ := s.GetBySpaceAndUser(ctx, spaceID, userID)
	return member != nil, nil
}

func (s *fakeMemberStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	count := int64(0)
	for _, member := range s.members {
		if member.SpaceID == spaceID {
			count++
		}
	}
	return count, nil
}

func (s *fakeMemberStore) BatchCreate(ctx context.Context, members []*model.Member) error {
	for _, member := range members {
		if err := s.Create(ctx, member); err != nil {
			return err
		}
	}
	return nil
}

func (s *fakeMemberStore) BatchDelete(ctx context.Context, ids []uint64) error {
	for _, id := range ids {
		delete(s.members, id)
	}
	return nil
}

type fakeSpaceStore struct {
	spaces map[uint64]*model.Space
}

func newFakeSpaceStore() *fakeSpaceStore {
	return &fakeSpaceStore{spaces: make(map[uint64]*model.Space)}
}

func (s *fakeSpaceStore) reset() {
	s.spaces = make(map[uint64]*model.Space)
}

type fakeEnvironmentStore struct {
	environmentstore.EnvironmentStore
	environments map[uint64]*model.Environment
}

func newFakeEnvironmentStore() *fakeEnvironmentStore {
	return &fakeEnvironmentStore{environments: make(map[uint64]*model.Environment)}
}

func (s *fakeEnvironmentStore) reset() {
	s.environments = make(map[uint64]*model.Environment)
}

func (s *fakeEnvironmentStore) seed(env *model.Environment) {
	s.environments[env.ID] = env
}

func (s *fakeEnvironmentStore) Create(ctx context.Context, env *model.Environment) error {
	s.environments[env.ID] = env
	return nil
}

func (s *fakeEnvironmentStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	return s.environments[id], nil
}

func (s *fakeEnvironmentStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	for _, env := range s.environments {
		if env.EnvironmentID == envID {
			return env, nil
		}
	}
	return nil, nil
}

func (s *fakeEnvironmentStore) GetBySpaceAndName(
	ctx context.Context,
	spaceID string,
	name string,
) (*model.Environment, error) {
	for _, env := range s.environments {
		if env.SpaceID == spaceID && env.Name == name {
			return env, nil
		}
	}
	return nil, nil
}

func (s *fakeEnvironmentStore) Update(ctx context.Context, env *model.Environment) error {
	s.environments[env.ID] = env
	return nil
}

func (s *fakeEnvironmentStore) Delete(ctx context.Context, id uint64) error {
	delete(s.environments, id)
	return nil
}

func (s *fakeEnvironmentStore) List(
	ctx context.Context,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	list := make([]*model.Environment, 0, len(s.environments))
	for _, env := range s.environments {
		list = append(list, env)
	}
	total := int64(len(list))
	offset := opts.GetOffset()
	if offset >= len(list) {
		return []*model.Environment{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end], total, nil
}

func (s *fakeEnvironmentStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	filtered := make([]*model.Environment, 0)
	for _, env := range s.environments {
		if env.SpaceID == spaceID {
			filtered = append(filtered, env)
		}
	}
	total := int64(len(filtered))
	offset := opts.GetOffset()
	if offset >= len(filtered) {
		return []*model.Environment{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], total, nil
}

func (s *fakeEnvironmentStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	if env := s.environments[id]; env != nil {
		env.Status = status
	}
	return nil
}

func (s *fakeEnvironmentStore) UpdateDeployInfo(ctx context.Context, id uint64) error {
	return nil
}

func (s *fakeEnvironmentStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	if env := s.environments[id]; env != nil {
		env.ComponentCount += delta
	}
	return nil
}

func (s *fakeEnvironmentStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	env, _ := s.GetBySpaceAndName(ctx, spaceID, name)
	return env != nil, nil
}

func (s *fakeEnvironmentStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	env, _ := s.GetByEnvironmentID(ctx, envID)
	return env != nil, nil
}

func (s *fakeEnvironmentStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	count := int64(0)
	for _, env := range s.environments {
		if env.SpaceID == spaceID {
			count++
		}
	}
	return count, nil
}

func (s *fakeEnvironmentStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	return 0, nil
}

func (s *fakeEnvironmentStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	list := make([]*model.Environment, 0)
	for _, env := range s.environments {
		if env.Status == status {
			list = append(list, env)
		}
	}
	total := int64(len(list))
	offset := opts.GetOffset()
	if offset >= len(list) {
		return []*model.Environment{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end], total, nil
}

func (s *fakeEnvironmentStore) UpdateStatistics(
	ctx context.Context,
	id uint64,
	total, running, failed, healthScore int,
) error {
	return nil
}

func (s *fakeEnvironmentStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	return nil
}

func (s *fakeEnvironmentStore) AcquireActiveTask(
	ctx context.Context,
	envID, expectedStatus, runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	return true, nil
}

func (s *fakeEnvironmentStore) ReleaseActiveTask(
	ctx context.Context,
	envID, taskID, fallbackStatus string,
) error {
	return nil
}

func (s *fakeSpaceStore) Create(ctx context.Context, space *model.Space) error {
	s.spaces[space.ID] = space
	return nil
}

func (s *fakeSpaceStore) Get(ctx context.Context, id uint64) (*model.Space, error) {
	return s.spaces[id], nil
}

func (s *fakeSpaceStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			return space, nil
		}
	}
	return nil, nil
}

func (s *fakeSpaceStore) GetByName(ctx context.Context, name string) (*model.Space, error) {
	for _, space := range s.spaces {
		if space.Name == name {
			return space, nil
		}
	}
	return nil, nil
}

func (s *fakeSpaceStore) Update(ctx context.Context, space *model.Space) error {
	s.spaces[space.ID] = space
	return nil
}

func (s *fakeSpaceStore) Delete(ctx context.Context, id uint64) error {
	delete(s.spaces, id)
	return nil
}

func (s *fakeSpaceStore) DeleteBySpaceID(ctx context.Context, spaceID string) error {
	for id, space := range s.spaces {
		if space.SpaceID == spaceID {
			delete(s.spaces, id)
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) List(ctx context.Context, opts *spacestore.ListOptions) ([]*model.Space, int64, error) {
	list := make([]*model.Space, 0, len(s.spaces))
	for _, space := range s.spaces {
		list = append(list, space)
	}
	total := int64(len(list))
	offset := opts.GetOffset()
	if offset >= len(list) {
		return []*model.Space{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end], total, nil
}

func (s *fakeSpaceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	if space := s.spaces[id]; space != nil {
		space.Status = status
	}
	return nil
}

func (s *fakeSpaceStore) UpdateStatusBySpaceID(ctx context.Context, spaceID string, status string) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Status = status
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error {
	if space := s.spaces[id]; space != nil {
		space.Quota.MaxEnvironments = maxEnvs
		space.Quota.MaxComponents = maxComps
		space.Quota.MaxMembers = maxMembers
	}
	return nil
}

func (s *fakeSpaceStore) UpdateQuotaBySpaceID(
	ctx context.Context,
	spaceID string,
	maxEnvs, maxComps, maxMembers int,
) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Quota.MaxEnvironments = maxEnvs
			space.Quota.MaxComponents = maxComps
			space.Quota.MaxMembers = maxMembers
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) UpdateStatistics(ctx context.Context, id uint64, envCount, compCount, memberCount int) error {
	if space := s.spaces[id]; space != nil {
		space.Statistics.EnvironmentCount = envCount
		space.Statistics.ComponentCount = compCount
		space.Statistics.MemberCount = memberCount
	}
	return nil
}

func (s *fakeSpaceStore) UpdateStatisticsBySpaceID(
	ctx context.Context,
	spaceID string,
	envCount, compCount, memberCount int,
) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Statistics.EnvironmentCount = envCount
			space.Statistics.ComponentCount = compCount
			space.Statistics.MemberCount = memberCount
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error {
	if space := s.spaces[id]; space != nil {
		space.Statistics.EnvironmentCount += delta
	}
	return nil
}

func (s *fakeSpaceStore) IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Statistics.EnvironmentCount += delta
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) IncrementComponentCount(ctx context.Context, id uint64, delta int) error {
	if space := s.spaces[id]; space != nil {
		space.Statistics.ComponentCount += delta
	}
	return nil
}

func (s *fakeSpaceStore) IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Statistics.ComponentCount += delta
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) IncrementMemberCount(ctx context.Context, id uint64, delta int) error {
	if space := s.spaces[id]; space != nil {
		space.Statistics.MemberCount += delta
	}
	return nil
}

func (s *fakeSpaceStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	for _, space := range s.spaces {
		if space.SpaceID == spaceID {
			space.Statistics.MemberCount += delta
			return nil
		}
	}
	return nil
}

func (s *fakeSpaceStore) GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error) {
	for _, space := range s.spaces {
		if space.BkBizID != nil && *space.BkBizID == bkBizID {
			return space, nil
		}
	}
	return nil, nil
}

func (s *fakeSpaceStore) Exists(ctx context.Context, name string) (bool, error) {
	space, _ := s.GetByName(ctx, name)
	return space != nil, nil
}

func (s *fakeSpaceStore) ListByOwner(
	ctx context.Context,
	owner string,
	opts *spacestore.ListOptions,
) ([]*model.Space, int64, error) {
	list := make([]*model.Space, 0)
	for _, space := range s.spaces {
		if space.Owner == owner {
			list = append(list, space)
		}
	}
	total := int64(len(list))
	offset := opts.GetOffset()
	if offset >= len(list) {
		return []*model.Space{}, total, nil
	}
	end := offset + opts.PageSize
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end], total, nil
}

// 测试数据工厂
func newTestSpace(spaceBusinessID string, status string, maxMembers int, memberCount int) *model.Space {
	return &model.Space{
		BaseModel: model.BaseModel{ID: 1}, // Use a fixed DB ID for testing
		SpaceID:   spaceBusinessID,
		Status:    status,
		Quota:     model.SpaceQuota{MaxMembers: maxMembers},
		Statistics: model.SpaceStatistics{
			MemberCount: memberCount,
		},
	}
}

func newTestMember(
	spaceID string,
	userID string,
	roleCode string,
	scopeType string,
	envIDs []string,
	expiresAt *time.Time,
) *model.Member {
	member := &model.Member{
		SpaceID:  spaceID,
		UserID:   userID,
		UserName: userID,
		RoleCode: roleCode,
		Status:   model.StatusActive,
		Scope: model.MemberScope{
			Type:           scopeType,
			EnvironmentIDs: envIDs,
		},
	}
	if expiresAt != nil {
		member.ExpiresAt = expiresAt
	}
	return member
}

func matchMemberFilters(member *model.Member, filters map[string]interface{}) bool {
	if member == nil {
		return false
	}
	for key, value := range filters {
		switch key {
		case "space_id":
			if v, ok := value.(string); ok && member.SpaceID != v {
				return false
			}
		case "user_id":
			if v, ok := value.(string); ok && member.UserID != v {
				return false
			}
		case "role_code":
			if v, ok := value.(string); ok && member.RoleCode != v {
				return false
			}
		case "status":
			if v, ok := value.(string); ok && member.Status != v {
				return false
			}
		}
	}
	return true
}

// --- Authorization scenario tests ---

func newServiceWithAuthorizer(t *testing.T) (*Service, *fakeMemberStore, *fakeSpaceStore) {
	t.Helper()
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })

	spaceID := "space-auth-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)

	ms.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "dev1", RoleDeveloper, model.ScopeTypeEnvironment, []string{"env-1"}, nil))
	ms.seed(newTestMember(spaceID, "viewer1", RoleViewer, model.ScopeTypeSpace, nil, nil))

	authorizer := newFakeAuthorizer(ms, ss)
	svc := NewService(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithServiceAuthorizer(authorizer),
		WithIAMSyncer(nopIAMSyncer{}),
	)
	return svc, ms, ss
}

func newFakeAuthorizer(ms *fakeMemberStore, ss *fakeSpaceStore) *fakeStoreAuthorizer {
	return &fakeStoreAuthorizer{memberStore: ms, spaceStore: ss}
}

type fakeStoreAuthorizer struct {
	memberStore *fakeMemberStore
	spaceStore  *fakeSpaceStore
}

func (a *fakeStoreAuthorizer) CheckPermission(
	ctx context.Context,
	req *authpkg.CheckRequest,
) (*authpkg.CheckResult, error) {
	sp, _ := a.spaceStore.GetBySpaceID(ctx, req.SpaceID)
	if sp == nil {
		return &authpkg.CheckResult{Allowed: false, Reason: "空间不存在"}, nil
	}
	m, _ := a.memberStore.GetBySpaceAndUser(ctx, req.SpaceID, req.UserID)
	if m == nil || !m.IsActive() || m.IsExpired() {
		return &authpkg.CheckResult{Allowed: false, Reason: "无权限"}, nil
	}
	perms, ok := GetRolePermissions(m.RoleCode)
	if !ok {
		return &authpkg.CheckResult{Allowed: false, Reason: "角色不存在"}, nil
	}
	for _, p := range perms {
		if p == req.Permission {
			if req.ResourceType == "" || req.ResourceType == model.ScopeTypeSpace {
				if m.Scope.Type == model.ScopeTypeSpace {
					return &authpkg.CheckResult{Allowed: true, Role: m.RoleCode}, nil
				}
				return &authpkg.CheckResult{Allowed: false, Role: m.RoleCode, Reason: "范围不足"}, nil
			}
			if req.ResourceType == model.ScopeTypeEnvironment {
				if m.HasEnvironmentAccess(req.ResourceID) {
					return &authpkg.CheckResult{Allowed: true, Role: m.RoleCode}, nil
				}
				return &authpkg.CheckResult{Allowed: false, Role: m.RoleCode, Reason: "环境不在授权范围"}, nil
			}
		}
	}
	return &authpkg.CheckResult{Allowed: false, Role: m.RoleCode, Reason: "无此权限"}, nil
}

func TestRemoveMember_NonAdminCannotRemoveAdmin(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	err := svc.RemoveMember(ctxWithUser("dev1"), &pb.RemoveMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "admin1",
	})
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("dev should not be able to remove admin, got: %v", err)
	}
}

func TestRemoveMember_AdminCanRemoveOtherAdmin(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	err := svc.RemoveMember(ctxWithUser("admin1"), &pb.RemoveMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "admin2",
	})
	if err != nil {
		t.Fatalf("admin should be able to remove other admin, got: %v", err)
	}
}

func TestRemoveMember_SelfRemoveAllowed(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	err := svc.RemoveMember(ctxWithUser("dev1"), &pb.RemoveMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "dev1",
	})
	if err != nil {
		t.Fatalf("self-removal should be allowed, got: %v", err)
	}
}

func TestUpdateMember_NonAdminCannotModifyAdmin(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	_, err := svc.UpdateMember(ctxWithUser("dev1"), &pb.UpdateMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "admin1",
		Role:    RoleViewer,
	})
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("dev should not be able to modify admin, got: %v", err)
	}
}

func TestUpdateMember_AdminCanModifyOtherAdmin(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	_, err := svc.UpdateMember(ctxWithUser("admin1"), &pb.UpdateMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "admin2",
		Role:    RoleViewer,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	if err != nil {
		t.Fatalf("admin should be able to modify other admin, got: %v", err)
	}
}

func TestUpdateMember_SelfDowngradeAllowed(t *testing.T) {
	svc, _, _ := newServiceWithAuthorizer(t)

	_, err := svc.UpdateMember(ctxWithUser("admin2"), &pb.UpdateMemberRequest{
		SpaceId: "space-auth-1",
		UserId:  "admin2",
		Role:    RoleViewer,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	if err != nil {
		t.Fatalf("self-downgrade should be allowed, got: %v", err)
	}
}
