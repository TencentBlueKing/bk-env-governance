// Package space provides package functionality.
package space

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type listByUserMemberStore struct {
	memberIDs map[string][]string
}

func (s *listByUserMemberStore) Create(context.Context, *model.Member) error { return nil }
func (s *listByUserMemberStore) Get(context.Context, uint64) (*model.Member, error) {
	return nil, nil
}
func (s *listByUserMemberStore) GetBySpaceAndUser(context.Context, string, string) (*model.Member, error) {
	return nil, nil
}
func (s *listByUserMemberStore) Update(context.Context, *model.Member) error { return nil }
func (s *listByUserMemberStore) Delete(context.Context, uint64) error        { return nil }
func (s *listByUserMemberStore) DeleteBySpaceAndUser(context.Context, string, string) error {
	return nil
}
func (s *listByUserMemberStore) List(context.Context, *memberstore.ListOptions) ([]*model.Member, int64, error) {
	return nil, 0, nil
}
func (s *listByUserMemberStore) ListBySpace(
	context.Context,
	string,
	*memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	return nil, 0, nil
}
func (s *listByUserMemberStore) ListByUser(
	_ context.Context,
	userID string,
	_ *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	ids := s.memberIDs[userID]
	members := make([]*model.Member, 0, len(ids))
	for _, id := range ids {
		members = append(members, &model.Member{SpaceID: id, UserID: userID})
	}
	return members, int64(len(members)), nil
}
func (s *listByUserMemberStore) UpdateRole(context.Context, uint64, string) error { return nil }
func (s *listByUserMemberStore) UpdateScope(context.Context, uint64, string, []string) error {
	return nil
}
func (s *listByUserMemberStore) UpdateStatus(context.Context, uint64, string) error { return nil }
func (s *listByUserMemberStore) Exists(context.Context, string, string) (bool, error) {
	return false, nil
}
func (s *listByUserMemberStore) CountBySpace(context.Context, string) (int64, error) { return 0, nil }
func (s *listByUserMemberStore) BatchCreate(context.Context, []*model.Member) error  { return nil }
func (s *listByUserMemberStore) BatchDelete(context.Context, []uint64) error         { return nil }

func TestService_ListSpaces_GlobalAdminBypassesMembershipFilter(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	memberStore := &listByUserMemberStore{memberIDs: map[string][]string{
		"normal": {"space-1"},
	}}
	svc := NewService(
		WithStore(mockStore),
		WithMemberStore(memberStore),
		WithGlobalAdminChecker(auth.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	space1 := &model.Space{SpaceID: "space-1", Name: "space-1", Status: model.StatusActive}
	space2 := &model.Space{SpaceID: "space-2", Name: "space-2", Status: model.StatusActive}
	mockStore.On(
		"List",
		mock.Anything,
		mock.AnythingOfType("*space.ListOptions"),
	).Return([]*model.Space{space1, space2}, int64(2), nil)

	resp, err := svc.ListSpaces(
		testutil.MockContext("root", "root", "Root"),
		&pb.ListSpacesRequest{Page: 1, PageSize: 20},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Spaces) != 2 || resp.Total != 2 {
		t.Fatalf("expected global admin to see all spaces, got %+v", resp)
	}
}

func TestService_ListSpaces_NormalUserStillFilteredByMembership(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	memberStore := &listByUserMemberStore{memberIDs: map[string][]string{
		"normal": {"space-1"},
	}}
	svc := NewService(
		WithStore(mockStore),
		WithMemberStore(memberStore),
		WithGlobalAdminChecker(auth.NewStaticGlobalAdminChecker([]string{"root"})),
	)

	space1 := &model.Space{SpaceID: "space-1", Name: "space-1", Status: model.StatusActive}
	space2 := &model.Space{SpaceID: "space-2", Name: "space-2", Status: model.StatusActive}
	mockStore.On(
		"List",
		mock.Anything,
		mock.AnythingOfType("*space.ListOptions"),
	).Return([]*model.Space{space1, space2}, int64(2), nil)

	resp, err := svc.ListSpaces(
		testutil.MockContext("normal", "normal", "Normal"),
		&pb.ListSpacesRequest{Page: 1, PageSize: 20},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Spaces) != 1 || resp.Total != 1 || resp.Spaces[0].SpaceId != "space-1" {
		t.Fatalf("expected normal user to see only joined space, got %+v", resp)
	}
}
