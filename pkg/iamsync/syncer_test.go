package iamsync

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/extapi/iam"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type fakeIAMClient struct {
	mu           sync.Mutex
	createGM     []iam.CreateGradeManagerRequest
	createNames  []string
	createGroups []iam.UserGroupParam
	grantCalls   int
	added        []string
	deleted      []string
	listed       []iam.UserMember
	createGMErr  error
	gmID         int
	groups       map[string]int
}

func (f *fakeIAMClient) CreateGradeManager(_ context.Context, req iam.CreateGradeManagerRequest) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createGM = append(f.createGM, req)
	if f.createGMErr != nil {
		return 0, f.createGMErr
	}
	if f.gmID == 0 {
		f.gmID = 1000
	}
	return f.gmID, nil
}

// CreateUserGroups 复刻权限中心同名用户组撞名回查：重复创建同名组返回已有组 ID，不新建。
func (f *fakeIAMClient) CreateUserGroups(
	_ context.Context,
	_ int,
	groups ...iam.UserGroupParam,
) ([]iam.UserGroup, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.groups == nil {
		f.groups = map[string]int{}
	}
	out := make([]iam.UserGroup, 0, len(groups))
	for _, g := range groups {
		id, ok := f.groups[g.Name]
		if !ok {
			id = 3 + len(f.groups)
			f.groups[g.Name] = id
			f.createNames = append(f.createNames, g.Name)
			f.createGroups = append(f.createGroups, g)
		}
		out = append(out, iam.UserGroup{ID: id, Name: g.Name, Description: g.Description, Readonly: g.Readonly})
	}
	return out, nil
}

func (f *fakeIAMClient) GrantUserGroupPolicies(_ context.Context, _ int, _ []iam.AuthorizationScope) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grantCalls++
	return nil
}

func (f *fakeIAMClient) AddUserGroupMembers(_ context.Context, _ int, members []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, members...)
	return nil
}

func (f *fakeIAMClient) DeleteUserGroupMembers(_ context.Context, _ int, members []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, members...)
	return nil
}

func (f *fakeIAMClient) ListUserGroupMembers(_ context.Context, _ int) ([]iam.UserMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listed, nil
}

type stubIAMStore struct {
	gms           map[string]*model.IAMGradeManager
	roles         []*model.IAMRole
	createGMErr   error
	createRoleErr error
}

func (s *stubIAMStore) GetGradeManagerBySpaceID(_ context.Context, spaceID string) (*model.IAMGradeManager, error) {
	gm := s.gms[spaceID]
	if gm == nil {
		return nil, nil
	}
	cp := *gm
	return &cp, nil
}

func (s *stubIAMStore) CreateGradeManager(_ context.Context, gm *model.IAMGradeManager) error {
	if s.createGMErr != nil {
		return s.createGMErr
	}
	if s.gms == nil {
		s.gms = map[string]*model.IAMGradeManager{}
	}
	if _, ok := s.gms[gm.SpaceID]; ok {
		return errors.New("duplicate grade manager")
	}
	cp := *gm
	s.gms[gm.SpaceID] = &cp
	return nil
}

func (s *stubIAMStore) GetAdminRoleBySpaceID(_ context.Context, spaceID string) (*model.IAMRole, error) {
	for _, r := range s.roles {
		if r.SpaceID == spaceID && r.RoleCode == model.IAMRoleCodeAdmin {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *stubIAMStore) CreateRole(_ context.Context, role *model.IAMRole) error {
	if s.createRoleErr != nil {
		return s.createRoleErr
	}
	for _, r := range s.roles {
		if r.UserGroupID == role.UserGroupID {
			return errors.New("duplicate user group")
		}
	}
	cp := *role
	s.roles = append(s.roles, &cp)
	return nil
}

type stubProjectStore struct {
	project *model.SpaceBcsProject
}

func (s *stubProjectStore) GetCreatedBySpaceID(_ context.Context, spaceID string) (*model.SpaceBcsProject, error) {
	if s.project == nil || s.project.SpaceID != spaceID {
		return nil, nil
	}
	if s.project.Origin != model.SpaceBcsProjectOriginCreated {
		return nil, nil
	}
	return s.project, nil
}

type stubMemberStore struct {
	members []*model.Member
}

func (s *stubMemberStore) ListBySpace(
	_ context.Context,
	spaceID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	out := make([]*model.Member, 0)
	for _, m := range s.members {
		if m.SpaceID != spaceID {
			continue
		}
		if opts != nil && opts.Filters != nil {
			if role, ok := opts.Filters["role_code"].(string); ok && m.RoleCode != role {
				continue
			}
			if st, ok := opts.Filters["status"].(string); ok && m.Status != st {
				continue
			}
		}
		out = append(out, m)
	}
	return out, int64(len(out)), nil
}

func createdProject() *stubProjectStore {
	return &stubProjectStore{project: &model.SpaceBcsProject{
		SpaceID:     "space-1",
		ProjectCode: "alpha",
		ProjectID:   "proj-id",
		ProjectName: "proj-name",
		Origin:      model.SpaceBcsProjectOriginCreated,
	}}
}

// spaceAdmins 的 UserName 故意与 UserID 不同，用于钉住"推给权限中心的是 UserID"。
func spaceAdmins() *stubMemberStore {
	return &stubMemberStore{members: []*model.Member{{
		SpaceID:  "space-1",
		UserID:   "u1",
		UserName: "alice",
		RoleCode: spaceAdminRoleCode,
		Status:   model.StatusActive,
	}}}
}

func demoSpace() *model.Space {
	return &model.Space{SpaceID: "space-1", Name: "demo"}
}

func newEnsureSyncer(client *fakeIAMClient, projects *stubProjectStore, members *stubMemberStore) (*Syncer, *stubIAMStore) {
	store := &stubIAMStore{}
	return NewSyncer(client, store, projects, members, "bk_bcs_app"), store
}

func TestEnsureSpaceIAM_EmptyBCSSystemIDReturnsError(t *testing.T) {
	t.Parallel()
	client := &fakeIAMClient{}
	h := NewSyncer(client, &stubIAMStore{}, createdProject(), spaceAdmins(), "")

	err := h.ensureSpaceIAM(context.Background(), demoSpace())
	require.Error(t, err)
	require.Contains(t, err.Error(), "system_id")
	require.Empty(t, client.createGM)
	require.Equal(t, 0, client.grantCalls)
}

func TestEnsureSpaceIAM_NoCreatedOriginMakesZeroIAMCalls(t *testing.T) {
	t.Parallel()
	client := &fakeIAMClient{}
	h, _ := newEnsureSyncer(client, &stubProjectStore{project: &model.SpaceBcsProject{
		SpaceID:     "space-1",
		ProjectCode: "alpha",
		ProjectID:   "p-1",
		Origin:      model.SpaceBcsProjectOriginExisting,
	}}, &stubMemberStore{})

	require.NoError(t, h.ensureSpaceIAM(context.Background(), demoSpace()))
	require.Empty(t, client.createGM)
	require.Empty(t, client.createNames)
	require.Equal(t, 0, client.grantCalls)
}

func TestEnsureSpaceIAM_FirstCreatesManagerGroupGrantAndMembers(t *testing.T) {
	t.Parallel()
	client := &fakeIAMClient{}
	h, store := newEnsureSyncer(client, createdProject(), spaceAdmins())

	require.NoError(t, h.ensureSpaceIAM(context.Background(), demoSpace()))

	require.Len(t, client.createGM, 1)
	require.Equal(t, "bkenv-demo", client.createGM[0].Name)
	require.Equal(t, []string{"u1"}, client.createGM[0].Members)
	require.NotEmpty(t, client.createGM[0].AuthorizationScopes)
	require.Equal(t, []string{"space(demo)-admin"}, client.createNames)
	require.Equal(t, "工作空间(demo)的管理员, 拥有该工作空间下的所有权限", client.createGroups[0].Description)
	require.Equal(t, 1, client.grantCalls)
	require.Equal(t, []string{"u1"}, client.added)

	gm, err := store.GetGradeManagerBySpaceID(context.Background(), "space-1")
	require.NoError(t, err)
	require.Equal(t, 1000, gm.GradeManagerID)

	admin, err := store.GetAdminRoleBySpaceID(context.Background(), "space-1")
	require.NoError(t, err)
	require.Equal(t, 3, admin.UserGroupID)
	require.Equal(t, model.IAMRoleCodeAdmin, admin.RoleCode)
	require.True(t, admin.IsGradeManager)
}

func TestEnsureSpaceIAM_ExistingSkipsCreateAndResyncs(t *testing.T) {
	t.Parallel()
	client := &fakeIAMClient{
		listed: []iam.UserMember{{Type: "user", ID: "bob"}},
	}
	h, store := newEnsureSyncer(client, createdProject(), spaceAdmins())
	require.NoError(t, store.CreateGradeManager(context.Background(), &model.IAMGradeManager{
		SpaceID:        "space-1",
		GradeManagerID: 1000,
	}))
	require.NoError(t, store.CreateRole(context.Background(), &model.IAMRole{
		Name:           "space(demo)-admin",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    3,
	}))

	require.NoError(t, h.ensureSpaceIAM(context.Background(), demoSpace()))

	require.Empty(t, client.createGM)
	require.Empty(t, client.createNames)
	require.Equal(t, 1, client.grantCalls)
	require.Equal(t, []string{"u1"}, client.added)
	require.Equal(t, []string{"bob"}, client.deleted)
}

func TestEnsureSpaceIAM_PersistRoleFailureRetryReusesManagerAndGroup(t *testing.T) {
	t.Parallel()
	client := &fakeIAMClient{}
	store := &stubIAMStore{createRoleErr: errors.New("db down")}
	h := NewSyncer(client, store, createdProject(), spaceAdmins(), "bk_bcs_app")

	require.Error(t, h.ensureSpaceIAM(context.Background(), demoSpace()))
	require.Len(t, client.createGM, 1)
	require.Len(t, client.createNames, 1)

	store.createRoleErr = nil
	require.NoError(t, h.ensureSpaceIAM(context.Background(), demoSpace()))
	require.Len(t, client.createGM, 1)
	require.Len(t, client.createNames, 1)

	admin, err := store.GetAdminRoleBySpaceID(context.Background(), "space-1")
	require.NoError(t, err)
	require.Equal(t, 3, admin.UserGroupID)
}

type panickingProjectStore struct {
	called chan struct{}
}

func (s *panickingProjectStore) GetCreatedBySpaceID(context.Context, string) (*model.SpaceBcsProject, error) {
	defer close(s.called)
	panic("iam boom")
}

func TestEnsureSpaceIAM_RecoversPanic(t *testing.T) {
	t.Parallel()
	called := make(chan struct{})
	h := NewSyncer(
		&fakeIAMClient{},
		&stubIAMStore{},
		&panickingProjectStore{called: called},
		spaceAdmins(),
		"bk_bcs_app",
	)

	h.EnsureSpaceIAM(context.Background(), demoSpace())

	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("ensure goroutine 未执行")
	}
}
