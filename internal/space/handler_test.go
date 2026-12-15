// Package space provides package functionality.
package space

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestHandler_CreateSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore, WithHandlerMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space",
		DisplayName: "Test Space",
		Description: "Test description",
		Owner:       "user-001",
		BkBizId:     1,
		Managers:    []string{"alice"},
	}

	mockStore.On("Exists", mock.Anything, "test-space").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	ctx := testutil.MockContext("user-001", "testuser", "Test User")
	var rsp pb.CreateSpaceResponse
	err := h.CreateSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Space)
	assert.Equal(t, "test-space", rsp.Space.Name)
	assert.Equal(t, "Test Space", rsp.Space.DisplayName)
	assert.Equal(t, "active", rsp.Space.Status)
	mockStore.AssertExpectations(t)
}

func TestHandler_GetSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore, WithHandlerSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.GetSpaceRequest{SpaceId: "space-test-123"}
	expectedSpace := &model.Space{
		SpaceID:     "space-test-123",
		Name:        "test-space",
		DisplayName: "Test Space",
		Status:      model.StatusActive,
		Owner:       "user-001",
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(expectedSpace, nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.GetSpaceResponse
	err := h.GetSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Space)
	assert.Equal(t, "test-space", rsp.Space.Name)
	mockStore.AssertExpectations(t)
}

func TestHandler_GetSpace_NotFound(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.GetSpaceRequest{SpaceId: "space-not-exist"}
	mockStore.On("GetBySpaceID", mock.Anything, "space-not-exist").Return(nil, nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.GetSpaceResponse
	err := h.GetSpace(ctx, req, &rsp)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	mockStore.AssertExpectations(t)
}

func TestHandler_UpdateSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore, WithHandlerSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId:     "space-test-123",
		DisplayName: "Updated Space",
		Description: "Updated description",
	}

	existingSpace := &model.Space{
		SpaceID:     "space-test-123",
		Name:        "test-space",
		DisplayName: "Test Space",
		Status:      model.StatusActive,
		Owner:       "user-001",
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.UpdateSpaceResponse
	err := h.UpdateSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, "Updated Space", rsp.Space.DisplayName)
	mockStore.AssertExpectations(t)
}

func TestHandler_DeleteSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-test-123",
		Force:   false,
	}

	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      1,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-test-123").Return(nil)

	ctx := testutil.MockContext("test-user-001", "testuser", "Test User")
	var rsp emptypb.Empty
	err := h.DeleteSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestHandler_DeleteSpace_WithDependencies(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-test-123",
		Force:   false,
	}

	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 3,
			ComponentCount:   5,
			MemberCount:      2,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	ctx := testutil.DefaultMockContext()
	var rsp emptypb.Empty
	err := h.DeleteSpace(ctx, req, &rsp)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependencies")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
	mockStore.AssertExpectations(t)
}

func TestHandler_ListSpaces_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.ListSpacesRequest{Page: 1, PageSize: 20}
	spaces := []*model.Space{
		{Name: "space-1", DisplayName: "Space 1", Status: model.StatusActive},
		{Name: "space-2", DisplayName: "Space 2", Status: model.StatusDisabled},
	}

	mockStore.On("List", mock.Anything, mock.Anything).Return(spaces, int64(2), nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.ListSpacesResponse
	err := h.ListSpaces(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Spaces, 2)
	assert.Equal(t, int32(2), rsp.Total)
	mockStore.AssertExpectations(t)
}

func TestHandler_EnableSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore, WithHandlerSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.EnableSpaceRequest{SpaceId: "space-test-123"}
	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusDisabled,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "space-test-123", model.StatusActive).Return(nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.EnableSpaceResponse
	err := h.EnableSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, "active", rsp.Space.Status)
	mockStore.AssertExpectations(t)
}

func TestHandler_DisableSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockEnvStore := new(MockEnvironmentStore)
	h := NewHandler(mockStore, WithHandlerEnvironmentStore(mockEnvStore), WithHandlerSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.DisableSpaceRequest{
		SpaceId: "space-test-123",
		Cascade: true,
	}

	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 2,
		},
	}

	envs := []*model.Environment{
		{BaseModel: model.BaseModel{ID: 1}, EnvironmentID: "env-1"},
		{BaseModel: model.BaseModel{ID: 2}, EnvironmentID: "env-2"},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "space-test-123", model.StatusDisabled).Return(nil)
	mockEnvStore.On(
		"ListBySpace",
		mock.Anything,
		"space-test-123",
		(*environmentstore.ListOptions)(nil),
	).Return(envs, int64(2), nil)
	mockEnvStore.On(
		"UpdateStatus",
		mock.Anything,
		mock.AnythingOfType("uint64"),
		model.StatusDisabled,
	).Return(nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.DisableSpaceResponse
	err := h.DisableSpace(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, "disabled", rsp.Space.Status)
	assert.Equal(t, int32(2), rsp.AffectedEnvironments)
	mockStore.AssertExpectations(t)
	mockEnvStore.AssertExpectations(t)
}

func TestHandler_UpdateSpaceQuota_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore, WithHandlerSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceQuotaRequest{
		SpaceId: "space-test-123",
		Quota: &pb.SpaceQuota{
			MaxEnvironments: 20,
			MaxComponents:   200,
			MaxMembers:      100,
		},
	}

	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Quota: model.SpaceQuota{
			MaxEnvironments: 10,
			MaxComponents:   100,
			MaxMembers:      50,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("UpdateQuotaBySpaceID", mock.Anything, "space-test-123", 20, 200, 100).Return(nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.UpdateSpaceQuotaResponse
	err := h.UpdateSpaceQuota(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, int32(20), rsp.Space.Quota.MaxEnvironments)
	mockStore.AssertExpectations(t)
}

func TestHandler_GetSpaceStatistics_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.GetSpaceStatisticsRequest{SpaceId: "space-test-123"}
	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 5,
			ComponentCount:   10,
			MemberCount:      3,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.GetSpaceStatisticsResponse
	err := h.GetSpaceStatistics(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, int32(5), rsp.Statistics.EnvironmentCount)
	assert.Equal(t, int32(10), rsp.Statistics.ComponentCount)
	assert.Equal(t, int32(3), rsp.Statistics.MemberCount)
	mockStore.AssertExpectations(t)
}

func TestHandler_CheckSpaceQuota_Allowed(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	h := NewHandler(mockStore)

	req := &pb.CheckSpaceQuotaRequest{
		SpaceId:      "space-test-123",
		ResourceType: "environment",
		Increment:    2,
	}

	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		Status:  model.StatusActive,
		Quota:   model.SpaceQuota{MaxEnvironments: 10},
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 5,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	ctx := testutil.DefaultMockContext()
	var rsp pb.CheckSpaceQuotaResponse
	err := h.CheckSpaceQuota(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.True(t, rsp.Allowed)
	assert.Equal(t, int32(5), rsp.Remaining)
	mockStore.AssertExpectations(t)
}
