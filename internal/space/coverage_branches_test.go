// Package space provides package functionality.
package space

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	store "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"google.golang.org/protobuf/types/known/emptypb"
)

// MockAuthorizer mocks auth.Authorizer for DeleteSpace permission paths.
type MockAuthorizer struct {
	mock.Mock
}

// CheckPermission mocks an authorization decision.
func (m *MockAuthorizer) CheckPermission(
	ctx context.Context,
	req *auth.CheckRequest,
) (*auth.CheckResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*auth.CheckResult), args.Error(1)
}

func TestToGRPCError_NilAndUnknown(t *testing.T) {
	t.Parallel()
	assert.NoError(t, toGRPCError(nil))

	st, ok := status.FromError(toGRPCError(errors.New("boom")))
	assert.True(t, ok)
	assert.Equal(t, codes.Internal, st.Code())
}

func TestNewHandler_WithAuthorizer_PassesToService(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockAuth := new(MockAuthorizer)
	h := NewHandler(mockStore, WithHandlerAuthorizer(mockAuth))

	// Non-owner delete with authorizer allowing
	existing := &model.Space{
		SpaceID: "space-del-1",
		Name:    "n",
		Owner:   "owner-1",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0, ComponentCount: 0, MemberCount: 1,
		},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "space-del-1").Return(existing, nil)
	mockAuth.On("CheckPermission", mock.Anything, mock.MatchedBy(func(r *auth.CheckRequest) bool {
		return r.SpaceID == "space-del-1" && r.Permission == auth.PermSpaceDelete
	})).Return(&auth.CheckResult{Allowed: true}, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-del-1").Return(nil)

	ctx := testutil.MockContext("other-user", "u", "U")
	var empty emptypb.Empty
	err := h.DeleteSpace(ctx, &pb.DeleteSpaceRequest{SpaceId: "space-del-1", Force: true}, &empty)
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
	mockAuth.AssertExpectations(t)
}

func TestHandler_CreateSpace_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("Exists", mock.Anything, "bad").Return(false, errors.New("db down"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.CreateSpaceResponse
	err := h.CreateSpace(ctx, &pb.CreateSpaceRequest{Name: "bad", Owner: "o", BkBizId: 1, Managers: []string{"alice"}}, &rsp)
	assert.Error(t, err)
	mockStore.AssertExpectations(t)
}

func TestHandler_UpdateSpace_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.UpdateSpaceResponse
	err := h.UpdateSpace(ctx, &pb.UpdateSpaceRequest{SpaceId: "x"}, &rsp)
	assert.Error(t, err)
}

func TestHandler_ListSpaces_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("List", mock.Anything, mock.Anything).Return(nil, int64(0), errors.New("list fail"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.ListSpacesResponse
	err := h.ListSpaces(ctx, &pb.ListSpacesRequest{}, &rsp)
	assert.Error(t, err)
}

func TestHandler_EnableSpace_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.EnableSpaceResponse
	err := h.EnableSpace(ctx, &pb.EnableSpaceRequest{SpaceId: "x"}, &rsp)
	assert.Error(t, err)
}

func TestHandler_DisableSpace_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.DisableSpaceResponse
	err := h.DisableSpace(ctx, &pb.DisableSpaceRequest{SpaceId: "x"}, &rsp)
	assert.Error(t, err)
}

func TestHandler_UpdateSpaceQuota_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.UpdateSpaceQuotaResponse
	err := h.UpdateSpaceQuota(ctx, &pb.UpdateSpaceQuotaRequest{
		SpaceId: "x",
		Quota:   &pb.SpaceQuota{MaxEnvironments: 1, MaxComponents: 1, MaxMembers: 1},
	}, &rsp)
	assert.Error(t, err)
}

func TestHandler_GetSpaceStatistics_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.GetSpaceStatisticsResponse
	err := h.GetSpaceStatistics(ctx, &pb.GetSpaceStatisticsRequest{SpaceId: "x"}, &rsp)
	assert.Error(t, err)
}

func TestHandler_CheckSpaceQuota_ErrorPropagates(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	ctx := testutil.DefaultMockContext()
	var rsp pb.CheckSpaceQuotaResponse
	err := h.CheckSpaceQuota(ctx, &pb.CheckSpaceQuotaRequest{SpaceId: "x", ResourceType: "environment"}, &rsp)
	assert.Error(t, err)
}

// --- Service: CreateSpace validation & errors ---

func TestService_CreateSpace_EmptyName(t *testing.T) {
	t.Parallel()
	svc := NewService(WithStore(new(MockSpaceStore)))
	_, err := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{Owner: "o"})
	assert.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.InvalidArgument, st.Code())
}

func TestService_CreateSpace_OwnerDefaultsToSystemWithoutMetadata(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))
	mockStore.On("Exists", mock.Anything, "abc").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.Owner == "system"
	})).Return(nil)

	_, err := svc.CreateSpace(
		context.Background(),
		&pb.CreateSpaceRequest{Name: "abc", Owner: "", BkBizId: 1, Managers: []string{"alice"}},
	)
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_OwnerFromContext(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))
	ctx := testutil.MockContext("ctx-owner", "u", "U")
	mockStore.On("Exists", mock.Anything, "valid-name-aa").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		// GetOperator prefers Username over UserID when both are set.
		return s.Owner == "u"
	})).Return(nil)

	_, err := svc.CreateSpace(
		ctx,
		&pb.CreateSpaceRequest{
			Name:     "valid-name-aa",
			Owner:    "",
			BkBizId:  1,
			Managers: []string{"alice"},
		},
	)
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_DescriptionTooLong(t *testing.T) {
	t.Parallel()
	svc := NewService(WithStore(new(MockSpaceStore)))
	long := strings.Repeat("x", 1025)
	_, err := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{
		Name: "valid-name-bb", Owner: "o", Description: long,
	})
	assert.Error(t, err)
}

func TestService_CreateSpace_QuotaInvalid(t *testing.T) {
	t.Parallel()
	svc := NewService(WithStore(new(MockSpaceStore)))
	_, err := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{
		Name: "valid-name-cc", Owner: "o", BkBizId: 1,
		Quota: &pb.SpaceQuota{MaxEnvironments: 0, MaxComponents: 1, MaxMembers: 1},
	})
	assert.Error(t, err)
	_, err2 := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{
		Name: "valid-name-dd", Owner: "o", BkBizId: 1,
		Quota: &pb.SpaceQuota{MaxEnvironments: 1, MaxComponents: 0, MaxMembers: 1},
	})
	assert.Error(t, err2)
	_, err3 := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{
		Name: "valid-name-ee", Owner: "o", BkBizId: 1,
		Quota: &pb.SpaceQuota{MaxEnvironments: 1, MaxComponents: 1, MaxMembers: 0},
	})
	assert.Error(t, err3)
}

func TestService_CreateSpace_ExistsCheckError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("Exists", mock.Anything, "valid-name-ff").Return(false, errors.New("e"))

	_, err := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{Name: "valid-name-ff", Owner: "o", BkBizId: 1, Managers: []string{"alice"}})
	assert.Error(t, err)
}

func TestService_CreateSpace_GetBusinessError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockBizProvider := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizProvider))
	mockStore.On("Exists", mock.Anything, "valid-name-gg").Return(false, nil)
	mockBizProvider.On("GetBusiness", mock.Anything, int64(9)).Return(nil, errors.New("biz err"))
	ctx := testutil.MockContext("u1", "alice", "Alice")

	_, err := svc.CreateSpace(ctx, &pb.CreateSpaceRequest{
		Name: "valid-name-gg", Owner: "o", BkBizId: 9, Managers: []string{"alice"}, Labels: map[string]string{"type": "personal"},
	})
	assert.Error(t, err)
}

func TestService_CreateSpace_CreateError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("Exists", mock.Anything, "valid-name-hh").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.Anything).Return(errors.New("insert fail"))

	_, err := svc.CreateSpace(context.Background(), &pb.CreateSpaceRequest{Name: "valid-name-hh", Owner: "o", BkBizId: 1, Managers: []string{"alice"}})
	assert.Error(t, err)
}

// --- Service: GetSpace ---

func TestService_GetSpace_GetBySpaceIDError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "s1").Return(nil, errors.New("db"))

	_, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceId: "s1"})
	assert.Error(t, err)
}

func TestService_GetSpace_ByName_Success(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	sp := &model.Space{SpaceID: "sid", Name: "by-name", Status: model.StatusActive}
	mockStore.On("GetByName", mock.Anything, "by-name").Return(sp, nil)

	resp, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceName: "by-name"})
	assert.NoError(t, err)
	assert.Equal(t, "sid", resp.Space.SpaceId)
	mockStore.AssertNotCalled(t, "GetBySpaceID")
	mockStore.AssertExpectations(t)
}

func TestService_GetSpace_GetByNameError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetByName", mock.Anything, "nope").Return(nil, errors.New("db"))

	_, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceName: "nope"})
	assert.Error(t, err)
}

func TestToGRPCError_SentinelErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"not_found", ErrSpaceNotFound, codes.NotFound},
		{"already_exists", ErrSpaceAlreadyExists, codes.AlreadyExists},
		{"invalid_name", ErrInvalidSpaceName, codes.InvalidArgument},
		{"has_deps", ErrSpaceHasDependencies, codes.Aborted},
		{"disabled", ErrSpaceDisabled, codes.FailedPrecondition},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st, ok := status.FromError(toGRPCError(tc.err))
			assert.True(t, ok)
			assert.Equal(t, tc.want, st.Code())
		})
	}
}

func TestNewService_WithAuthorizer_DeleteNonOwnerAllowed(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockAuth := new(MockAuthorizer)
	svc := NewService(WithStore(mockStore), WithAuthorizer(mockAuth))

	existing := &model.Space{
		SpaceID: "s1", Owner: "owner-1",
		Statistics: model.SpaceStatistics{EnvironmentCount: 0, ComponentCount: 0, MemberCount: 1},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "s1").Return(existing, nil)
	mockAuth.On("CheckPermission", mock.Anything, mock.Anything).Return(&auth.CheckResult{Allowed: true}, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "s1").Return(nil)

	ctx := testutil.MockContext("other", "u", "U")
	err := svc.DeleteSpace(ctx, &pb.DeleteSpaceRequest{SpaceId: "s1", Force: true})
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
	mockAuth.AssertExpectations(t)
}

func TestService_DeleteSpace_GetBySpaceIDError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "s1").Return(nil, errors.New("db"))

	err := svc.DeleteSpace(testutil.DefaultMockContext(), &pb.DeleteSpaceRequest{SpaceId: "s1"})
	assert.Error(t, err)
}

func TestService_DeleteSpace_NonOwnerPermissionDenied(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockAuth := new(MockAuthorizer)
	svc := NewService(WithStore(mockStore), WithAuthorizer(mockAuth))

	existing := &model.Space{
		SpaceID: "s1", Owner: "owner-1",
		Statistics: model.SpaceStatistics{EnvironmentCount: 0, ComponentCount: 0, MemberCount: 1},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "s1").Return(existing, nil)
	mockAuth.On("CheckPermission", mock.Anything, mock.Anything).Return(&auth.CheckResult{Allowed: false}, nil)

	ctx := testutil.MockContext("intruder", "u", "U")
	err := svc.DeleteSpace(ctx, &pb.DeleteSpaceRequest{SpaceId: "s1", Force: true})
	assert.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.PermissionDenied, st.Code())
}

func TestService_DeleteSpace_DeleteBySpaceIDError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	existing := &model.Space{
		SpaceID: "s1", Owner: "u1",
		Statistics: model.SpaceStatistics{EnvironmentCount: 0, ComponentCount: 0, MemberCount: 1},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "s1").Return(existing, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "s1").Return(errors.New("db"))

	ctx := testutil.MockContext("u1", "u", "U")
	err := svc.DeleteSpace(ctx, &pb.DeleteSpaceRequest{SpaceId: "s1", Force: true})
	assert.Error(t, err)
}

func TestService_UpdateSpace_GetError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	_, err := svc.UpdateSpace(context.Background(), &pb.UpdateSpaceRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_UpdateSpace_NotFound(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, nil)

	_, err := svc.UpdateSpace(context.Background(), &pb.UpdateSpaceRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_UpdateSpace_UpdateError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Name: "n", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("Update", mock.Anything, mock.Anything).Return(errors.New("db"))

	_, err := svc.UpdateSpace(context.Background(), &pb.UpdateSpaceRequest{SpaceId: "x", DisplayName: "d"})
	assert.Error(t, err)
}

func TestService_UpdateSpace_BkBizID_NoLongerChecksUniqueness(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	sp := &model.Space{SpaceID: "x", Name: "n", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("Update", mock.Anything, mock.Anything).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), &pb.UpdateSpaceRequest{SpaceId: "x", BkBizId: 5})
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(5), resp.Space.BkBizId)
}

func TestService_ListSpaces_DefaultPaginationAndSortAsc(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	mockStore.On("List", mock.Anything, mock.MatchedBy(func(o *store.ListOptions) bool {
		return o.Page == 1 && o.PageSize == 20 && o.OrderBy == "name asc"
	})).Return([]*model.Space{}, int64(0), nil)

	_, err := svc.ListSpaces(context.Background(), &pb.ListSpacesRequest{SortBy: "name", SortOrder: "asc"})
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_ListSpaces_StatusOwnerFilters(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	mockStore.On("List", mock.Anything, mock.MatchedBy(func(o *store.ListOptions) bool {
		return o.Filters["status"] == "active" && o.Filters["owner"] == "alice"
	})).Return([]*model.Space{}, int64(0), nil)

	_, err := svc.ListSpaces(context.Background(), &pb.ListSpacesRequest{
		Status: "active", Owner: "alice", Page: 1, PageSize: 10,
	})
	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_ListSpaces_ListError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("List", mock.Anything, mock.Anything).Return(nil, int64(0), errors.New("db"))

	_, err := svc.ListSpaces(context.Background(), &pb.ListSpacesRequest{Page: 1, PageSize: 10})
	assert.Error(t, err)
}

func TestService_EnableSpace_GetError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	_, err := svc.EnableSpace(context.Background(), &pb.EnableSpaceRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_EnableSpace_UpdateStatusError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Status: model.StatusDisabled}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "x", model.StatusActive).Return(errors.New("db"))

	_, err := svc.EnableSpace(context.Background(), &pb.EnableSpaceRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_DisableSpace_CascadeWithoutEnvStore(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "x", model.StatusDisabled).Return(nil)

	resp, err := svc.DisableSpace(context.Background(), &pb.DisableSpaceRequest{SpaceId: "x", Cascade: true})
	assert.NoError(t, err)
	assert.Equal(t, int32(0), resp.AffectedEnvironments)
	mockStore.AssertExpectations(t)
}

func TestService_DisableSpace_NoCascade(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockEnv := new(MockEnvironmentStore)
	svc := NewService(WithStore(mockStore), WithEnvironmentStore(mockEnv), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "x", model.StatusDisabled).Return(nil)

	resp, err := svc.DisableSpace(context.Background(), &pb.DisableSpaceRequest{SpaceId: "x", Cascade: false})
	assert.NoError(t, err)
	assert.Equal(t, int32(0), resp.AffectedEnvironments)
	mockEnv.AssertNotCalled(t, "ListBySpace")
}

func TestService_DisableSpace_ListEnvironmentsError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockEnv := new(MockEnvironmentStore)
	svc := NewService(WithStore(mockStore), WithEnvironmentStore(mockEnv))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockEnv.On(
		"ListBySpace",
		mock.Anything,
		"x",
		(*environmentstore.ListOptions)(nil),
	).Return(nil, int64(0), errors.New("list"))

	_, err := svc.DisableSpace(context.Background(), &pb.DisableSpaceRequest{SpaceId: "x", Cascade: true})
	assert.Error(t, err)
}

func TestService_DisableSpace_UpdateEnvStatusError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	mockEnv := new(MockEnvironmentStore)
	svc := NewService(WithStore(mockStore), WithEnvironmentStore(mockEnv))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	envs := []*model.Environment{{BaseModel: model.BaseModel{ID: 1}, EnvironmentID: "e1"}}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockEnv.On("ListBySpace", mock.Anything, "x", (*environmentstore.ListOptions)(nil)).Return(envs, int64(1), nil)
	mockEnv.On("UpdateStatus", mock.Anything, uint64(1), model.StatusDisabled).Return(errors.New("db"))

	_, err := svc.DisableSpace(context.Background(), &pb.DisableSpaceRequest{SpaceId: "x", Cascade: true})
	assert.Error(t, err)
}

func TestService_DisableSpace_UpdateSpaceStatusError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "x", model.StatusDisabled).Return(errors.New("db"))

	_, err := svc.DisableSpace(context.Background(), &pb.DisableSpaceRequest{SpaceId: "x", Cascade: false})
	assert.Error(t, err)
}

func TestService_UpdateSpaceQuota_NotFound(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, nil)

	_, err := svc.UpdateSpaceQuota(context.Background(), &pb.UpdateSpaceQuotaRequest{
		SpaceId: "x",
		Quota:   &pb.SpaceQuota{MaxEnvironments: 1, MaxComponents: 1, MaxMembers: 1},
	})
	assert.Error(t, err)
}

func TestService_UpdateSpaceQuota_NilQuota(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Name: "n"}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)

	_, err := svc.UpdateSpaceQuota(context.Background(), &pb.UpdateSpaceQuotaRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_UpdateSpaceQuota_UpdateQuotaError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Name: "n"}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)
	mockStore.On("UpdateQuotaBySpaceID", mock.Anything, "x", 2, 3, 4).Return(errors.New("db"))

	_, err := svc.UpdateSpaceQuota(context.Background(), &pb.UpdateSpaceQuotaRequest{
		SpaceId: "x",
		Quota:   &pb.SpaceQuota{MaxEnvironments: 2, MaxComponents: 3, MaxMembers: 4},
	})
	assert.Error(t, err)
}

func TestService_GetSpaceStatistics_GetError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, errors.New("db"))

	_, err := svc.GetSpaceStatistics(context.Background(), &pb.GetSpaceStatisticsRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_GetSpaceStatistics_NotFound(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(nil, nil)

	_, err := svc.GetSpaceStatistics(context.Background(), &pb.GetSpaceStatisticsRequest{SpaceId: "x"})
	assert.Error(t, err)
}

func TestService_CheckSpaceQuota_DisabledSpace(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Status: model.StatusDisabled}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)

	_, err := svc.CheckSpaceQuota(context.Background(), &pb.CheckSpaceQuotaRequest{
		SpaceId: "x", ResourceType: "environment", Increment: 1,
	})
	assert.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
}

func TestService_CheckSpaceQuota_ComponentAndMember(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{
		SpaceID: "x", Status: model.StatusActive,
		Quota:      model.SpaceQuota{MaxComponents: 10, MaxMembers: 5},
		Statistics: model.SpaceStatistics{ComponentCount: 3, MemberCount: 2},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil).Times(2)

	r1, err := svc.CheckSpaceQuota(context.Background(), &pb.CheckSpaceQuotaRequest{
		SpaceId: "x", ResourceType: "component", Increment: 1,
	})
	assert.NoError(t, err)
	assert.Equal(t, int32(3), r1.Current)
	assert.Equal(t, int32(10), r1.Limit)

	r2, err := svc.CheckSpaceQuota(context.Background(), &pb.CheckSpaceQuotaRequest{
		SpaceId: "x", ResourceType: "member", Increment: 10,
	})
	assert.NoError(t, err)
	assert.False(t, r2.Allowed)
}

func TestService_CheckSpaceQuota_UnknownResourceType(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))
	sp := &model.Space{SpaceID: "x", Status: model.StatusActive}
	mockStore.On("GetBySpaceID", mock.Anything, "x").Return(sp, nil)

	_, err := svc.CheckSpaceQuota(context.Background(), &pb.CheckSpaceQuotaRequest{
		SpaceId: "x", ResourceType: "unknown", Increment: 1,
	})
	assert.Error(t, err)
}
