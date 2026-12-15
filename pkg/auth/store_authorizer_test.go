// Package auth provides package functionality.
package auth

import (
	"context"
	"testing"
	"time"

	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/stretchr/testify/require"
)

func TestDefaultPermissionsApplyEnvironmentUsesOnlySpaceEnvCreate(t *testing.T) {
	t.Parallel()
	permission, ok := DefaultPermissions()["EnvironmentService.ApplyEnvironment"]
	require.True(t, ok)
	require.Equal(t, PermEnvCreate, permission.Permission)
	require.Equal(t, "space", permission.ResourceType)
}

func TestDefaultPermissionsListBcsProjectsUsesSpaceEnvCreate(t *testing.T) {
	t.Parallel()
	permission, ok := DefaultPermissions()["EnvironmentService.ListBcsProjects"]
	require.True(t, ok)
	require.Equal(t, PermEnvCreate, permission.Permission)
	require.Equal(t, "space", permission.ResourceType)
}

func TestDefaultSkipMethodsIncludesListAuthorizedBcsProjects(t *testing.T) {
	t.Parallel()
	require.True(t, DefaultSkipMethods()["SpaceService.ListAuthorizedBcsProjects"])
}

func TestDefaultSkipMethodsIncludesSearchBkccBusinesses(t *testing.T) {
	t.Parallel()
	require.True(t, DefaultSkipMethods()["SpaceService.SearchBkccBusinesses"])
}

func TestDefaultPermissionsDestroyEnvironmentUsesSpaceEnvDelete(t *testing.T) {
	t.Parallel()
	permission, ok := DefaultPermissions()["EnvironmentService.DestroyEnvironment"]
	require.True(t, ok)
	require.Equal(t, PermEnvDelete, permission.Permission)
	require.Equal(t, "space", permission.ResourceType)
}

func TestDefaultPermissionsExecuteActionUsesSpaceComponentOperate(t *testing.T) {
	t.Parallel()
	permission, ok := DefaultPermissions()["ComponentService.ExecuteAction"]
	require.True(t, ok)
	require.Equal(t, PermComponentOperate, permission.Permission)
	require.Equal(t, "space", permission.ResourceType)
}

func TestDefaultPermissionsDeploySpaceScopedComponentUsesSpaceUpdate(t *testing.T) {
	t.Parallel()
	permission, ok := DefaultPermissions()["ComponentService.DeploySpaceScopedComponent"]
	require.True(t, ok)
	require.Equal(t, PermSpaceUpdate, permission.Permission)
	require.Equal(t, "space", permission.ResourceType)
}

type stubMemberStore struct {
	members map[string]*model.Member // key: "spaceID:userID"
}

func (s *stubMemberStore) key(spaceID, userID string) string { return spaceID + ":" + userID }

func (s *stubMemberStore) GetBySpaceAndUser(_ context.Context, spaceID, userID string) (*model.Member, error) {
	m := s.members[s.key(spaceID, userID)]
	return m, nil
}

func (s *stubMemberStore) Create(_ context.Context, _ *model.Member) error           { return nil }
func (s *stubMemberStore) Get(_ context.Context, _ uint64) (*model.Member, error)    { return nil, nil }
func (s *stubMemberStore) Update(_ context.Context, _ *model.Member) error           { return nil }
func (s *stubMemberStore) Delete(_ context.Context, _ uint64) error                  { return nil }
func (s *stubMemberStore) DeleteBySpaceAndUser(_ context.Context, _, _ string) error { return nil }
func (s *stubMemberStore) List(_ context.Context, _ *memberstore.ListOptions) ([]*model.Member, int64, error) {
	return nil, 0, nil
}
func (s *stubMemberStore) ListBySpace(
	_ context.Context,
	_ string,
	_ *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	return nil, 0, nil
}
func (s *stubMemberStore) ListByUser(
	_ context.Context,
	_ string,
	_ *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	return nil, 0, nil
}
func (s *stubMemberStore) UpdateRole(_ context.Context, _ uint64, _ string) error { return nil }
func (s *stubMemberStore) UpdateScope(_ context.Context, _ uint64, _ string, _ []string) error {
	return nil
}
func (s *stubMemberStore) UpdateStatus(_ context.Context, _ uint64, _ string) error { return nil }
func (s *stubMemberStore) Exists(_ context.Context, _, _ string) (bool, error)      { return false, nil }
func (s *stubMemberStore) CountBySpace(_ context.Context, _ string) (int64, error)  { return 0, nil }
func (s *stubMemberStore) BatchCreate(_ context.Context, _ []*model.Member) error   { return nil }
func (s *stubMemberStore) BatchDelete(_ context.Context, _ []uint64) error          { return nil }

type stubSpaceStore struct {
	spaces map[string]*model.Space // key: spaceID
}

func (s *stubSpaceStore) GetBySpaceID(_ context.Context, spaceID string) (*model.Space, error) {
	sp := s.spaces[spaceID]
	return sp, nil
}

func (s *stubSpaceStore) Create(_ context.Context, _ *model.Space) error        { return nil }
func (s *stubSpaceStore) Get(_ context.Context, _ uint64) (*model.Space, error) { return nil, nil }
func (s *stubSpaceStore) GetByName(_ context.Context, _ string) (*model.Space, error) {
	return nil, nil
}
func (s *stubSpaceStore) Update(_ context.Context, _ *model.Space) error { return nil }
func (s *stubSpaceStore) Delete(_ context.Context, _ uint64) error       { return nil }
func (s *stubSpaceStore) List(_ context.Context, _ *spacestore.ListOptions) ([]*model.Space, int64, error) {
	return nil, 0, nil
}
func (s *stubSpaceStore) UpdateStatus(_ context.Context, _ uint64, _ string) error { return nil }
func (s *stubSpaceStore) UpdateQuota(_ context.Context, _ uint64, _, _, _ int) error {
	return nil
}
func (s *stubSpaceStore) UpdateStatistics(_ context.Context, _ uint64, _, _, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementEnvironmentCount(_ context.Context, _ uint64, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementComponentCount(_ context.Context, _ uint64, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementMemberCount(_ context.Context, _ uint64, _ int) error {
	return nil
}
func (s *stubSpaceStore) Exists(_ context.Context, _ string) (bool, error) { return false, nil }
func (s *stubSpaceStore) ListByOwner(
	_ context.Context,
	_ string,
	_ *spacestore.ListOptions,
) ([]*model.Space, int64, error) {
	return nil, 0, nil
}
func (s *stubSpaceStore) DeleteBySpaceID(_ context.Context, _ string) error          { return nil }
func (s *stubSpaceStore) UpdateStatusBySpaceID(_ context.Context, _, _ string) error { return nil }
func (s *stubSpaceStore) UpdateQuotaBySpaceID(_ context.Context, _ string, _, _, _ int) error {
	return nil
}
func (s *stubSpaceStore) UpdateStatisticsBySpaceID(_ context.Context, _ string, _, _, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementEnvironmentCountBySpaceID(_ context.Context, _ string, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementComponentCountBySpaceID(_ context.Context, _ string, _ int) error {
	return nil
}
func (s *stubSpaceStore) IncrementMemberCountBySpaceID(_ context.Context, _ string, _ int) error {
	return nil
}
func (s *stubSpaceStore) GetByBkBizID(_ context.Context, _ int) (*model.Space, error) {
	return nil, nil
}

func newTestAuthorizer() *StoreAuthorizer {
	return newTestAuthorizerWithGlobalAdmins(nil)
}

func newTestAuthorizerWithGlobalAdmins(globalAdmins []string) *StoreAuthorizer {
	ms := &stubMemberStore{members: map[string]*model.Member{
		"s1:admin": {
			SpaceID: "s1", UserID: "admin", RoleCode: "space_admin",
			Status: model.StatusActive,
			Scope:  model.MemberScope{Type: model.ScopeTypeSpace},
		},
		"s1:dev": {
			SpaceID: "s1", UserID: "dev", RoleCode: "developer",
			Status: model.StatusActive,
			Scope:  model.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIDs: model.StringSlice{"env-1", "env-2"}},
		},
		"s1:expired": {
			SpaceID: "s1", UserID: "expired", RoleCode: "viewer",
			Status:    model.StatusActive,
			Scope:     model.MemberScope{Type: model.ScopeTypeSpace},
			ExpiresAt: timePtr(time.Now().Add(-time.Hour)),
		},
	}}

	ss := &stubSpaceStore{spaces: map[string]*model.Space{
		"s1": {SpaceID: "s1", Name: "test", Status: model.StatusActive},
	}}

	return NewStoreAuthorizer(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithGlobalAdminChecker(NewStaticGlobalAdminChecker(globalAdmins)),
		WithBuiltinRoles([]RoleDefinition{
			{Code: "space_admin", ScopeType: "space", Permissions: []string{
				PermSpaceRead, PermSpaceManageMembers, PermEnvCreate, PermEnvRead, PermEnvUpdate, PermEnvDelete,
			}},
			{Code: "developer", ScopeType: "environment", Permissions: []string{
				PermSpaceRead, PermEnvRead, PermEnvDeploy,
			}},
			{Code: "viewer", ScopeType: "space", Permissions: []string{
				PermSpaceRead, PermEnvRead,
			}},
		}),
	)
}

func timePtr(t time.Time) *time.Time { return &t }

func TestStoreAuthorizer_AdminSpaceLevel(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "admin", Permission: PermSpaceManageMembers, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed {
		t.Fatalf("expected allowed, got denied: %s", result.Reason)
	}
}

func TestStoreAuthorizer_DevLacksPermission(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "dev", Permission: PermSpaceManageMembers, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("expected denied for developer missing space:manage_members")
	}
}

func TestStoreAuthorizer_DevEnvironmentAccess(t *testing.T) {
	a := newTestAuthorizer()

	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "dev", Permission: PermEnvDeploy,
		ResourceType: "environment", ResourceID: "env-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed {
		t.Fatalf("expected allowed for env-1, got denied: %s", result.Reason)
	}

	result, err = a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "dev", Permission: PermEnvDeploy,
		ResourceType: "environment", ResourceID: "env-999",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("expected denied for env-999 outside scope")
	}
}

func TestStoreAuthorizer_AdminInheritsEnvironment(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "admin", Permission: PermEnvDelete,
		ResourceType: "environment", ResourceID: "env-any",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed {
		t.Fatalf("space_admin should inherit environment access, got denied: %s", result.Reason)
	}
}

func TestStoreAuthorizer_ExpiredMember(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "expired", Permission: PermSpaceRead, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("expired member should be denied")
	}
}

func TestStoreAuthorizer_NonMember(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "stranger", Permission: PermSpaceRead, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("non-member should be denied")
	}
}

func TestStoreAuthorizer_NonExistentSpace(t *testing.T) {
	a := newTestAuthorizer()
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "no-such-space", UserID: "admin", Permission: PermSpaceRead, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("non-existent space should be denied")
	}
}

func TestStoreAuthorizer_GlobalAdminAllowed(t *testing.T) {
	a := newTestAuthorizerWithGlobalAdmins([]string{"root"})
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "s1", UserID: "root", Permission: PermComponentDelete, ResourceType: "component", ResourceID: "cmp-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed {
		t.Fatalf("expected global admin allowed, got denied: %s", result.Reason)
	}
}

func TestStoreAuthorizer_GlobalAdminStillChecksSpaceExistence(t *testing.T) {
	a := newTestAuthorizerWithGlobalAdmins([]string{"root"})
	result, err := a.CheckPermission(context.Background(), &CheckRequest{
		SpaceID: "no-such-space", UserID: "root", Permission: PermSpaceRead, ResourceType: "space",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed {
		t.Fatal("expected missing space to be denied for global admin")
	}
	if result.Reason != "空间不存在" {
		t.Fatalf("expected space not found reason, got: %s", result.Reason)
	}
}
