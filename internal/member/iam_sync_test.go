package member

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type nopIAMSyncer struct{}

func (nopIAMSyncer) EnsureSpaceIAM(context.Context, *model.Space) {}

type countingSyncer struct {
	calls []string
}

func (c *countingSyncer) EnsureSpaceIAM(_ context.Context, space *model.Space) {
	c.calls = append(c.calls, space.SpaceID)
}

func TestAddMember_SpaceAdminTriggersIAM(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)
	syncer := &countingSyncer{}
	svc := NewService(WithMemberStore(memberStore), WithSpaceStore(spaceStore), WithIAMSyncer(syncer))

	_, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  spaceID,
		UserId:   "admin-2",
		UserName: "bob",
		Role:     RoleSpaceAdmin,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NoError(t, err)
	require.Equal(t, []string{spaceID}, syncer.calls)
}

func TestAddMember_DeveloperDoesNotTriggerIAM(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)
	syncer := &countingSyncer{}
	svc := NewService(WithMemberStore(memberStore), WithSpaceStore(spaceStore), WithIAMSyncer(syncer))

	_, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  spaceID,
		UserId:   "dev-1",
		UserName: "dev",
		Role:     RoleDeveloper,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeEnvironment},
	})
	require.NoError(t, err)
	require.Empty(t, syncer.calls)
}

func TestRemoveMember_SpaceAdminTriggersIAM(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	memberStore.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	memberStore.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	syncer := &countingSyncer{}
	svc := NewService(WithMemberStore(memberStore), WithSpaceStore(spaceStore), WithIAMSyncer(syncer))

	require.NoError(t, svc.RemoveMember(ctxWithUser("admin2"), &pb.RemoveMemberRequest{
		SpaceId: spaceID,
		UserId:  "admin2",
	}))
	require.Equal(t, []string{spaceID}, syncer.calls)
	got, err := memberStore.GetBySpaceAndUser(context.Background(), spaceID, "admin2")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestUpdateMember_RoleChangeTriggersIAM(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	memberStore.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	memberStore.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	syncer := &countingSyncer{}
	svc := NewService(WithMemberStore(memberStore), WithSpaceStore(spaceStore), WithIAMSyncer(syncer))

	_, err := svc.UpdateMember(ctxWithUser("admin2"), &pb.UpdateMemberRequest{
		SpaceId: spaceID,
		UserId:  "admin2",
		Role:    RoleViewer,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NoError(t, err)
	require.Equal(t, []string{spaceID}, syncer.calls)
}

func TestUpdateMember_DeveloperDoesNotTriggerIAM(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 1)
	memberStore.seed(newTestMember(spaceID, "dev1", RoleDeveloper, model.ScopeTypeEnvironment, nil, nil))
	syncer := &countingSyncer{}
	svc := NewService(WithMemberStore(memberStore), WithSpaceStore(spaceStore), WithIAMSyncer(syncer))

	_, err := svc.UpdateMember(ctxWithUser("dev1"), &pb.UpdateMemberRequest{
		SpaceId: spaceID,
		UserId:  "dev1",
		Role:    RoleViewer,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NoError(t, err)
	require.Empty(t, syncer.calls)
}

func TestAddMember_IAMDoesNotBlockMemberChange(t *testing.T) {
	memberStore := newFakeMemberStore()
	spaceStore := newFakeSpaceStore()
	t.Cleanup(func() {
		memberStore.reset()
		spaceStore.reset()
	})
	spaceID := "space-iam-1"
	spaceStore.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)
	svc := NewService(
		WithMemberStore(memberStore),
		WithSpaceStore(spaceStore),
		WithIAMSyncer(&countingSyncer{}),
	)

	resp, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  spaceID,
		UserId:   "admin-2",
		UserName: "bob",
		Role:     RoleSpaceAdmin,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.GetMember())
	exists, err := memberStore.Exists(context.Background(), spaceID, "admin-2")
	require.NoError(t, err)
	require.True(t, exists)
}
