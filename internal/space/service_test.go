// Package space provides package functionality.
package space

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	store "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// MockSpaceStore mocks the space store used by space service tests.
type MockSpaceStore struct {
	mock.Mock
}

// CreateIndexes mocks index initialization.
func (m *MockSpaceStore) CreateIndexes(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

// Create mocks creating a space record.
func (m *MockSpaceStore) Create(ctx context.Context, space *model.Space) error {
	args := m.Called(ctx, space)
	return args.Error(0)
}

// Get mocks loading a space by numeric ID.
func (m *MockSpaceStore) Get(ctx context.Context, id uint64) (*model.Space, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

// GetBySpaceID mocks loading a space by business ID.
func (m *MockSpaceStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	args := m.Called(ctx, spaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

// GetByName mocks loading a space by name.
func (m *MockSpaceStore) GetByName(ctx context.Context, name string) (*model.Space, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

// Update mocks updating a space record.
func (m *MockSpaceStore) Update(ctx context.Context, space *model.Space) error {
	args := m.Called(ctx, space)
	return args.Error(0)
}

// Delete mocks deleting a space by numeric ID.
func (m *MockSpaceStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// DeleteBySpaceID mocks deleting a space by business ID.
func (m *MockSpaceStore) DeleteBySpaceID(ctx context.Context, spaceID string) error {
	args := m.Called(ctx, spaceID)
	return args.Error(0)
}

// List mocks listing spaces with pagination options.
func (m *MockSpaceStore) List(ctx context.Context, opts *store.ListOptions) ([]*model.Space, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Space), args.Get(1).(int64), args.Error(2)
}

// UpdateStatus mocks updating a space status by numeric ID.
func (m *MockSpaceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// UpdateStatusBySpaceID mocks updating a space status by business ID.
func (m *MockSpaceStore) UpdateStatusBySpaceID(ctx context.Context, spaceID string, status string) error {
	args := m.Called(ctx, spaceID, status)
	return args.Error(0)
}

// UpdateQuota mocks updating a space quota by numeric ID.
func (m *MockSpaceStore) UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error {
	args := m.Called(ctx, id, maxEnvs, maxComps, maxMembers)
	return args.Error(0)
}

// UpdateQuotaBySpaceID mocks updating a space quota by business ID.
func (m *MockSpaceStore) UpdateQuotaBySpaceID(
	ctx context.Context,
	spaceID string,
	maxEnvs,
	maxComps,
	maxMembers int,
) error {
	args := m.Called(ctx, spaceID, maxEnvs, maxComps, maxMembers)
	return args.Error(0)
}

// UpdateStatistics mocks updating space statistics by numeric ID.
func (m *MockSpaceStore) UpdateStatistics(
	ctx context.Context,
	id uint64,
	envCount,
	compCount,
	memberCount int,
) error {
	args := m.Called(ctx, id, envCount, compCount, memberCount)
	return args.Error(0)
}

// UpdateStatisticsBySpaceID mocks updating space statistics by business ID.
func (m *MockSpaceStore) UpdateStatisticsBySpaceID(
	ctx context.Context,
	spaceID string,
	envCount,
	compCount,
	memberCount int,
) error {
	args := m.Called(ctx, spaceID, envCount, compCount, memberCount)
	return args.Error(0)
}

// IncrementEnvironmentCount mocks incrementing the environment count by numeric ID.
func (m *MockSpaceStore) IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

// IncrementEnvironmentCountBySpaceID mocks incrementing the environment count by business ID.
func (m *MockSpaceStore) IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

// IncrementComponentCount mocks incrementing the component count by numeric ID.
func (m *MockSpaceStore) IncrementComponentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

// IncrementComponentCountBySpaceID mocks incrementing the component count by business ID.
func (m *MockSpaceStore) IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

// IncrementMemberCount mocks incrementing the member count by numeric ID.
func (m *MockSpaceStore) IncrementMemberCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

// IncrementMemberCountBySpaceID mocks incrementing the member count by business ID.
func (m *MockSpaceStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

// GetByBkBizID mocks loading a space by bound BK business ID.
func (m *MockSpaceStore) GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error) {
	args := m.Called(ctx, bkBizID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

// Exists mocks checking whether a space name already exists.
func (m *MockSpaceStore) Exists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

// ListByOwner mocks listing spaces for an owner.
func (m *MockSpaceStore) ListByOwner(
	ctx context.Context,
	owner string,
	opts *store.ListOptions,
) ([]*model.Space, int64, error) {
	args := m.Called(ctx, owner, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Space), args.Get(1).(int64), args.Error(2)
}

// MockEnvironmentStore is a mock implementation of environmentstore.EnvironmentStore.
type MockEnvironmentStore struct {
	mock.Mock
	environmentstore.EnvironmentStore
}

// MockBusinessInfoProvider mocks CMDB business-role lookups.
type MockBusinessInfoProvider struct {
	mock.Mock
}

// GetBusiness mocks loading business role information.
func (m *MockBusinessInfoProvider) GetBusiness(ctx context.Context, bkBizID int64) (*BusinessInfo, error) {
	args := m.Called(ctx, bkBizID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*BusinessInfo), args.Error(1)
}

// Create mocks creating an environment record.
func (m *MockEnvironmentStore) Create(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

// Get mocks loading an environment by numeric ID.
func (m *MockEnvironmentStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

// GetByEnvironmentID mocks loading an environment by business ID.
func (m *MockEnvironmentStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	args := m.Called(ctx, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

// GetBySpaceAndName mocks loading an environment by space and name.
func (m *MockEnvironmentStore) GetBySpaceAndName(
	ctx context.Context,
	spaceID string,
	name string,
) (*model.Environment, error) {
	args := m.Called(ctx, spaceID, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

// Update mocks updating an environment record.
func (m *MockEnvironmentStore) Update(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

// Delete mocks deleting an environment by numeric ID.
func (m *MockEnvironmentStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// List mocks listing environments with pagination options.
func (m *MockEnvironmentStore) List(
	ctx context.Context,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

// ListBySpace mocks listing environments in a space.
func (m *MockEnvironmentStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

// UpdateStatus mocks updating an environment status.
func (m *MockEnvironmentStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// UpdateDeployInfo mocks updating environment deployment metadata.
func (m *MockEnvironmentStore) UpdateDeployInfo(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// UpdateComponentCount mocks updating an environment component count.
func (m *MockEnvironmentStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

// Exists mocks checking whether an environment exists by space and name.
func (m *MockEnvironmentStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

// ExistsByEnvID mocks checking whether an environment exists by ID.
func (m *MockEnvironmentStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	args := m.Called(ctx, envID)
	return args.Bool(0), args.Error(1)
}

// CountBySpace mocks counting environments in a space.
func (m *MockEnvironmentStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

// CountByTemplate mocks counting environments that use a template.
func (m *MockEnvironmentStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).(int64), args.Error(1)
}

// ListByStatus mocks listing environments by status.
func (m *MockEnvironmentStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, status, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

// UpdateStatistics mocks updating environment runtime statistics.
func (m *MockEnvironmentStore) UpdateStatistics(
	ctx context.Context,
	id uint64,
	total,
	running,
	failed,
	healthScore int,
) error {
	args := m.Called(ctx, id, total, running, failed, healthScore)
	return args.Error(0)
}

// UpdateDeployedBy mocks updating the environment deploy operator.
func (m *MockEnvironmentStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	args := m.Called(ctx, id, deployedBy)
	return args.Error(0)
}

func (m *MockEnvironmentStore) AcquireActiveTask(
	ctx context.Context,
	envID, expectedStatus, runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	args := m.Called(ctx, envID, expectedStatus, runningStatus, task)
	return args.Bool(0), args.Error(1)
}

func (m *MockEnvironmentStore) ReleaseActiveTask(
	ctx context.Context,
	envID, taskID, fallbackStatus string,
) error {
	args := m.Called(ctx, envID, taskID, fallbackStatus)
	return args.Error(0)
}

func TestService_CreateSpace_OverrideOwnerWithOperator(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space",
		DisplayName: "Test Space",
		Description: "Test description",
		Owner:       "current-user",
		BkBizId:     1,
		Managers:    []string{"alice"},
	}
	ctx := testutil.MockContext("uid-001", "alice", "Alice")

	mockStore.On("Exists", mock.Anything, "test-space").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Space)
	assert.Equal(t, "alice", resp.Space.Owner)
	assert.Equal(t, "alice", resp.Space.CreatedBy)
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_DefaultOwnerFromOperator(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space-default-owner",
		DisplayName: "Test Space Default Owner",
		Description: "Test description",
		BkBizId:     1,
		Managers:    []string{"bob"},
	}
	ctx := testutil.MockContext("uid-002", "bob", "Bob")

	mockStore.On("Exists", mock.Anything, "test-space-default-owner").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Space)
	assert.Equal(t, "bob", resp.Space.Owner)
	assert.Equal(t, "bob", resp.Space.CreatedBy)
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient), WithMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space",
		DisplayName: "Test Space",
		Description: "Test description",
		Owner:       "user-001",
		BkBizId:     1,
		Labels: map[string]string{
			"type": "personal",
		},
		Managers: []string{"alice"},
	}
	ctx := testutil.MockContext("uid-001", "alice", "Alice")

	// Mock expectations
	mockStore.On("Exists", mock.Anything, "test-space").Return(false, nil)
	mockBizClient.On("GetBusiness", mock.Anything, int64(1)).Return(&BusinessInfo{
		BkBizID:         1,
		BkBizMaintainer: "maintainer",
		BkBizProductor:  "alice",
	}, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Space)
	assert.Equal(t, "test-space", resp.Space.Name)
	assert.Equal(t, "Test Space", resp.Space.DisplayName)
	assert.Equal(t, "active", resp.Space.Status)
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_DuplicateName(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CreateSpaceRequest{
		Name:        "existing-space",
		DisplayName: "Existing Space",
		Owner:       "user-001",
		BkBizId:     1,
		Managers:    []string{"alice"},
	}

	mockStore.On("Exists", mock.Anything, "existing-space").Return(true, nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "already exists")
	mockStore.AssertExpectations(t)
}

func TestService_CreateSpace_InvalidName(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CreateSpaceRequest{
		Name:        "Invalid_Name",
		DisplayName: "Invalid Name",
		Owner:       "user-001",
	}

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "invalid")
	mockStore.AssertNotCalled(t, "Exists")
}

func TestService_GetSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.GetSpaceRequest{
		SpaceId: "space-test-123",
	}

	expectedSpace := &model.Space{}
	expectedSpace.ID = 123456789
	expectedSpace.SpaceID = "space-test-123"
	expectedSpace.Name = "test-space"
	expectedSpace.DisplayName = "Test Space"
	expectedSpace.Status = model.StatusActive
	expectedSpace.Owner = "user-001"

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(expectedSpace, nil)

	resp, err := svc.GetSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Space)
	assert.Equal(t, "test-space", resp.Space.Name)
	mockStore.AssertExpectations(t)
}

func TestService_GetSpace_NotFound(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.GetSpaceRequest{
		SpaceId: "space-not-exist",
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-not-exist").Return(nil, nil)

	resp, err := svc.GetSpace(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "not found")
	mockStore.AssertExpectations(t)
}

func TestService_UpdateSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId:     "space-test-123",
		DisplayName: "Updated Space",
		Description: "Updated description",
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.DisplayName = "Test Space"
	existingSpace.Status = model.StatusActive
	existingSpace.Owner = "user-001"

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Updated Space", resp.Space.DisplayName)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-test-123",
		Force:   false,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusActive
	existingSpace.Statistics = model.SpaceStatistics{
		EnvironmentCount: 0,
		ComponentCount:   0,
		MemberCount:      1,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-test-123").Return(nil)

	err := svc.DeleteSpace(context.Background(), req)

	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_WithDependencies(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-test-123",
		Force:   false,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusActive
	existingSpace.Statistics = model.SpaceStatistics{
		EnvironmentCount: 3,
		ComponentCount:   5,
		MemberCount:      2,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	err := svc.DeleteSpace(context.Background(), req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependencies")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
}

func TestService_ListSpaces_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.ListSpacesRequest{
		Page:     1,
		PageSize: 20,
	}

	space1 := &model.Space{}
	space1.ID = 1
	space1.Name = "space-1"
	space1.DisplayName = "Space 1"
	space1.Status = model.StatusActive

	space2 := &model.Space{}
	space2.ID = 2
	space2.Name = "space-2"
	space2.DisplayName = "Space 2"
	space2.Status = model.StatusDisabled

	spaces := []*model.Space{space1, space2}

	mockStore.On("List", mock.Anything, mock.AnythingOfType("*space.ListOptions")).Return(spaces, int64(2), nil)

	resp, err := svc.ListSpaces(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Spaces, 2)
	assert.Equal(t, int32(2), resp.Total)
	mockStore.AssertExpectations(t)
}

func TestService_EnableSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.EnableSpaceRequest{
		SpaceId: "space-test-123",
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusDisabled

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "space-test-123", model.StatusActive).Return(nil)

	resp, err := svc.EnableSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "active", resp.Space.Status)
	mockStore.AssertExpectations(t)
}

func TestService_DisableSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockEnvStore := new(MockEnvironmentStore)
	svc := NewService(WithStore(mockStore), WithEnvironmentStore(mockEnvStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.DisableSpaceRequest{
		SpaceId: "space-test-123",
		Cascade: true,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusActive
	existingSpace.Statistics = model.SpaceStatistics{
		EnvironmentCount: 3,
	}

	// Create 3 environments to match EnvironmentCount
	envs := []*model.Environment{
		{EnvironmentID: "env-1"},
		{EnvironmentID: "env-2"},
		{EnvironmentID: "env-3"},
	}
	envs[0].ID = 1
	envs[1].ID = 2
	envs[2].ID = 3

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("UpdateStatusBySpaceID", mock.Anything, "space-test-123", model.StatusDisabled).Return(nil)
	mockEnvStore.On(
		"ListBySpace",
		mock.Anything,
		"space-test-123",
		(*environmentstore.ListOptions)(nil),
	).Return(envs, int64(3), nil)
	mockEnvStore.On(
		"UpdateStatus",
		mock.Anything,
		mock.AnythingOfType("uint64"),
		model.StatusDisabled,
	).Return(nil)

	resp, err := svc.DisableSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "disabled", resp.Space.Status)
	assert.Equal(t, int32(3), resp.AffectedEnvironments)
	mockStore.AssertExpectations(t)
	mockEnvStore.AssertExpectations(t)
}

func TestService_CheckSpaceQuota_Allowed(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CheckSpaceQuotaRequest{
		SpaceId:      "space-test-123",
		ResourceType: "environment",
		Increment:    2,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusActive
	existingSpace.Quota = model.SpaceQuota{
		MaxEnvironments: 10,
	}
	existingSpace.Statistics = model.SpaceStatistics{
		EnvironmentCount: 5,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	resp, err := svc.CheckSpaceQuota(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Allowed)
	assert.Equal(t, int32(5), resp.Current)
	assert.Equal(t, int32(10), resp.Limit)
	assert.Equal(t, int32(5), resp.Remaining)
}

func TestService_CheckSpaceQuota_Exceeded(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CheckSpaceQuotaRequest{
		SpaceId:      "space-test-123",
		ResourceType: "environment",
		Increment:    5,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 123456789
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.Status = model.StatusActive
	existingSpace.Quota = model.SpaceQuota{
		MaxEnvironments: 10,
	}
	existingSpace.Statistics = model.SpaceStatistics{
		EnvironmentCount: 8,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)

	resp, err := svc.CheckSpaceQuota(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.False(t, resp.Allowed)
	assert.Equal(t, int32(8), resp.Current)
	assert.Equal(t, int32(10), resp.Limit)
	assert.Equal(t, int32(2), resp.Remaining)
}

// ==================== BkBizID Tests ====================

func TestCreateSpace_BkBizID_Required(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space-no-biz",
		DisplayName: "Test Space",
		Owner:       "user-001",
		BkBizId:     0,
	}

	mockStore.On("Exists", mock.Anything, "test-space-no-biz").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.Nil(t, resp)
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	mockStore.AssertNotCalled(t, "Exists")
	mockStore.AssertNotCalled(t, "Create")
}

func TestCreateSpace_BkBizID_NegativeInvalid(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space-negative-biz",
		DisplayName: "Test Space",
		Owner:       "user-001",
		BkBizId:     -1,
	}

	mockStore.On("Exists", mock.Anything, "test-space-negative-biz").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.Nil(t, resp)
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	mockStore.AssertNotCalled(t, "Exists")
	mockStore.AssertNotCalled(t, "Create")
}

func TestCreateSpace_BkBizID_ReusedAcrossSpaces(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space-dup-biz",
		DisplayName: "Test Space",
		Owner:       "user-001",
		BkBizId:     100,
		Managers:    []string{"alice"},
	}

	mockStore.On("Exists", mock.Anything, "test-space-dup-biz").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 100
	})).Return(nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(100), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
}

func TestCreateSpace_BkBizID_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}))

	req := &pb.CreateSpaceRequest{
		Name:        "test-space-with-biz",
		DisplayName: "Test Space",
		Owner:       "user-001",
		BkBizId:     200,
		Managers:    []string{"alice"},
	}

	mockStore.On("Exists", mock.Anything, "test-space-with-biz").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 200
	})).Return(nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(200), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
}

func TestUpdateSpace_BkBizID_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-test-123",
		BkBizId: 300,
	}

	oldBizID := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 300
	})).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(300), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
}

func TestUpdateSpace_BkBizID_ReusedAcrossSpaces(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-test-123",
		BkBizId: 300,
	}

	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-test-123"
	oldBizID2 := 100
	existingSpace.BkBizID = &oldBizID2

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 300
	})).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(300), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
}

func TestUpdateSpace_BkBizID_ZeroSkips(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId:     "space-test-123",
		DisplayName: "Updated",
	}

	oldBizID3 := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-test-123"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID3
	existingSpace.Status = model.StatusActive

	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(100), resp.Space.BkBizId)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
	mockStore.AssertExpectations(t)
}

func TestUpdateSpace_BkBizID_NegativeSkips(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-test-123",
		BkBizId: -1,
	}

	oldBizID := 100
	existingSpace := &model.Space{
		SpaceID: "space-test-123",
		Name:    "test-space",
		BkBizID: &oldBizID,
		Status:  model.StatusActive,
	}
	mockStore.On("GetBySpaceID", mock.Anything, "space-test-123").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(100), resp.Space.BkBizId)
	mockStore.AssertNotCalled(t, "GetByBkBizID")
	mockStore.AssertExpectations(t)
}

func TestListSpaces_BkBizID_Filter(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.ListSpacesRequest{
		BkBizId:  100,
		Page:     1,
		PageSize: 20,
	}

	listBizID := 100
	space1 := &model.Space{}
	space1.ID = 1
	space1.Name = "space-biz-100"
	space1.BkBizID = &listBizID
	space1.Status = model.StatusActive

	mockStore.On("List", mock.Anything, mock.MatchedBy(func(opts *store.ListOptions) bool {
		val, ok := opts.Filters["bk_biz_id"]
		return ok && val == int32(100)
	})).Return([]*model.Space{space1}, int64(1), nil)

	resp, err := svc.ListSpaces(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Spaces, 1)
	assert.Equal(t, int32(100), resp.Spaces[0].BkBizId)
	mockStore.AssertExpectations(t)
}

func TestListSpaces_Name_Filter(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	space1 := &model.Space{}
	space1.ID = 1
	space1.Name = "space-named"
	space1.SpaceID = "space-named-1"
	space1.Status = model.StatusActive

	mockStore.On("List", mock.Anything, mock.MatchedBy(func(opts *store.ListOptions) bool {
		val, ok := opts.Filters["name"]
		return ok && val == "space-named"
	})).Return([]*model.Space{space1}, int64(1), nil)

	resp, err := svc.ListSpaces(context.Background(), &pb.ListSpacesRequest{
		Name:     "space-named",
		Page:     1,
		PageSize: 20,
	})

	assert.NoError(t, err)
	assert.Len(t, resp.Spaces, 1)
	assert.Equal(t, "space-named", resp.Spaces[0].Name)
	mockStore.AssertExpectations(t)
}

func TestCreateSpace_MultipleWithoutBkBizID_Invalid(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req1 := &pb.CreateSpaceRequest{
		Name:        "space-no-biz-1",
		DisplayName: "Space Without Biz 1",
		Owner:       "user-001",
		BkBizId:     0,
	}
	mockStore.On("Exists", mock.Anything, "space-no-biz-1").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)
	resp1, err1 := svc.CreateSpace(context.Background(), req1)
	assert.Nil(t, resp1)
	require.Error(t, err1)
	assert.Equal(t, codes.InvalidArgument, status.Code(err1))

	req2 := &pb.CreateSpaceRequest{
		Name:        "space-no-biz-2",
		DisplayName: "Space Without Biz 2",
		Owner:       "user-002",
		BkBizId:     0,
	}
	mockStore.On("Exists", mock.Anything, "space-no-biz-2").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)
	resp2, err2 := svc.CreateSpace(context.Background(), req2)
	assert.Nil(t, resp2)
	require.Error(t, err2)
	assert.Equal(t, codes.InvalidArgument, status.Code(err2))
	mockStore.AssertNotCalled(t, "Exists")
	mockStore.AssertNotCalled(t, "Create")
}

func TestCreateSpace_BizRole_PersonalAllowsAllFourRoles(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		username string
		bizInfo  *BusinessInfo
	}{
		{
			name:     "maintainer",
			username: "maintainer",
			bizInfo: &BusinessInfo{
				BkBizID:         301,
				BkBizMaintainer: "maintainer",
			},
		},
		{
			name:     "productor",
			username: "productor",
			bizInfo: &BusinessInfo{
				BkBizID:        302,
				BkBizProductor: "productor",
			},
		},
		{
			name:     "developer",
			username: "developer",
			bizInfo: &BusinessInfo{
				BkBizID:        303,
				BkBizDeveloper: "developer",
			},
		},
		{
			name:     "tester",
			username: "tester",
			bizInfo: &BusinessInfo{
				BkBizID:     304,
				BkBizTester: "tester",
			},
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mockStore := new(MockSpaceStore)
			mockBizClient := new(MockBusinessInfoProvider)
			svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient), WithMemberStore(&listByUserMemberStore{}))
			ctx := testutil.MockContext("uid-"+tc.name, tc.username, tc.username)
			req := &pb.CreateSpaceRequest{
				Name:        "personal-space-" + tc.name,
				DisplayName: "Personal Space " + tc.name,
				BkBizId:     int32(tc.bizInfo.BkBizID),
				Managers:    []string{tc.username},
				Labels: map[string]string{
					"type": "personal",
				},
			}

			mockStore.On("Exists", mock.Anything, req.Name).Return(false, nil)
			mockBizClient.On("GetBusiness", mock.Anything, tc.bizInfo.BkBizID).Return(tc.bizInfo, nil)
			mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

			resp, err := svc.CreateSpace(ctx, req)

			assert.NoError(t, err)
			assert.NotNil(t, resp)
			mockStore.AssertExpectations(t)
			mockBizClient.AssertExpectations(t)
		})
	}
}

func TestCreateSpace_BizRole_TeamAllowsOnlyMaintainer(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient))
	ctx := testutil.MockContext("uid-dev", "developer", "Developer")
	req := &pb.CreateSpaceRequest{
		Name:        "team-space",
		DisplayName: "Team Space",
		BkBizId:     401,
		Managers:    []string{"developer"},
		Labels: map[string]string{
			"type": "team",
		},
	}

	mockStore.On("Exists", mock.Anything, "team-space").Return(false, nil)
	mockBizClient.On("GetBusiness", mock.Anything, int64(401)).Return(&BusinessInfo{
		BkBizID:         401,
		BkBizMaintainer: "maintainer",
		BkBizDeveloper:  "developer",
	}, nil)

	resp, err := svc.CreateSpace(ctx, req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Contains(t, err.Error(), "团队空间")
	mockStore.AssertExpectations(t)
	mockBizClient.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "Create")
}

func TestCreateSpace_BizRole_MissingUsernameDeniedWithoutBypass(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient))
	req := &pb.CreateSpaceRequest{
		Name:        "space-with-biz-auth",
		DisplayName: "Space With Biz Auth",
		BkBizId:     501,
		Managers:    []string{"alice"},
		Labels: map[string]string{
			"type": "personal",
		},
	}

	mockStore.On("Exists", mock.Anything, "space-with-biz-auth").Return(false, nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	mockStore.AssertExpectations(t)
	mockBizClient.AssertNotCalled(t, "GetBusiness")
	mockStore.AssertNotCalled(t, "Create")
}

func TestCreateSpace_BizRole_BypassSkipsAuthCheck(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(
		WithStore(mockStore),
		WithBusinessClient(mockBizClient),
		WithBusinessAuthBypass(true),
		WithMemberStore(&listByUserMemberStore{}),
	)
	req := &pb.CreateSpaceRequest{
		Name:        "space-bypass-auth",
		DisplayName: "Space Bypass Auth",
		BkBizId:     502,
		Managers:    []string{"alice"},
		Labels: map[string]string{
			"type": "team",
		},
	}

	mockStore.On("Exists", mock.Anything, "space-bypass-auth").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(context.Background(), req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	mockStore.AssertExpectations(t)
	mockBizClient.AssertNotCalled(t, "GetBusiness")
}

// UpdateSpace 业务权限校验测试

func TestUpdateSpace_BizRole_ChangeBizIDWithAuth_Success(t *testing.T) {
	// 测试场景：更新空间绑定的业务ID时，用户有权限应成功
	// 前置条件：空间已存在且绑定了不同的业务ID，用户是业务运维
	// 输入数据：新业务ID为600，用户为maintainer
	// 预期结果：更新成功
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	oldBizID := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-update-biz"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive
	existingSpace.Labels = map[string]string{"type": "personal"}

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-update-biz",
		BkBizId: 600,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-update-biz").Return(existingSpace, nil)
	mockBizClient.On("GetBusiness", mock.Anything, int64(600)).Return(&BusinessInfo{
		BkBizID:         600,
		BkBizMaintainer: "maintainer",
	}, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 600
	})).Return(nil)

	ctx := testutil.MockContext("uid-maintainer", "maintainer", "Maintainer")
	resp, err := svc.UpdateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(600), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockBizClient.AssertExpectations(t)
}

func TestUpdateSpace_BizRole_ChangeBizIDDenied_TeamOnlyMaintainer(t *testing.T) {
	// 测试场景：更新团队空间的业务ID时，非运维用户应被拒绝
	// 前置条件：空间为团队空间，用户为开发者
	// 输入数据：新业务ID为700，用户为developer
	// 预期结果：返回 PermissionDenied 错误
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient))

	oldBizID := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-team-biz"
	existingSpace.Name = "team-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive
	existingSpace.Labels = map[string]string{"type": "team"}

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-team-biz",
		BkBizId: 700,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-team-biz").Return(existingSpace, nil)
	mockBizClient.On("GetBusiness", mock.Anything, int64(700)).Return(&BusinessInfo{
		BkBizID:         700,
		BkBizMaintainer: "maintainer",
		BkBizDeveloper:  "developer",
	}, nil)

	ctx := testutil.MockContext("uid-dev", "developer", "Developer")
	resp, err := svc.UpdateSpace(ctx, req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Contains(t, err.Error(), "团队空间")
	mockStore.AssertExpectations(t)
	mockBizClient.AssertExpectations(t)
	mockStore.AssertNotCalled(t, "Update")
}

func TestUpdateSpace_BizRole_SameBizIDSkipsAuth(t *testing.T) {
	// 测试场景：更新的业务ID与现有相同时，跳过权限校验
	// 前置条件：空间已绑定业务ID为300，更新请求也是300
	// 输入数据：BkBizId=300（与现有相同）
	// 预期结果：直接更新成功，不调用 GetBusiness
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	oldBizID := 300
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-same-biz"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive

	req := &pb.UpdateSpaceRequest{
		SpaceId:     "space-same-biz",
		BkBizId:     300,
		DisplayName: "Updated Display",
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-same-biz").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	ctx := testutil.MockContext("uid-user", "anyuser", "Any User")
	resp, err := svc.UpdateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	mockStore.AssertExpectations(t)
	mockBizClient.AssertNotCalled(t, "GetBusiness")
}

func TestUpdateSpace_BizRole_MissingUsernameDenied(t *testing.T) {
	// 测试场景：更新业务ID时缺少用户名应返回认证错误
	// 前置条件：context中没有用户信息
	// 输入数据：新业务ID为800
	// 预期结果：返回 Unauthenticated 错误
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(WithStore(mockStore), WithBusinessClient(mockBizClient))

	oldBizID := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-no-user"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-no-user",
		BkBizId: 800,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-no-user").Return(existingSpace, nil)

	resp, err := svc.UpdateSpace(context.Background(), req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	mockStore.AssertExpectations(t)
	mockBizClient.AssertNotCalled(t, "GetBusiness")
	mockStore.AssertNotCalled(t, "Update")
}

func TestUpdateSpace_BizRole_BypassSkipsAuthCheck(t *testing.T) {
	// 测试场景：启用绕过开关时，更新业务ID不需要权限校验
	// 前置条件：WithBusinessAuthBypass(true)
	// 输入数据：新业务ID为900
	// 预期结果：直接更新成功，不调用 GetBusiness
	t.Parallel()

	mockStore := new(MockSpaceStore)
	mockBizClient := new(MockBusinessInfoProvider)
	svc := NewService(
		WithStore(mockStore),
		WithBusinessClient(mockBizClient),
		WithBusinessAuthBypass(true),
		WithSpaceBcsProjectStore(&stubSpaceBcsStore{}),
	)

	oldBizID := 100
	existingSpace := &model.Space{}
	existingSpace.ID = 1
	existingSpace.SpaceID = "space-bypass"
	existingSpace.Name = "test-space"
	existingSpace.BkBizID = &oldBizID
	existingSpace.Status = model.StatusActive

	req := &pb.UpdateSpaceRequest{
		SpaceId: "space-bypass",
		BkBizId: 900,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-bypass").Return(existingSpace, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.BkBizID != nil && *s.BkBizID == 900
	})).Return(nil)

	ctx := testutil.MockContext("uid-user", "anyuser", "Any User")
	resp, err := svc.UpdateSpace(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(900), resp.Space.BkBizId)
	mockStore.AssertExpectations(t)
	mockBizClient.AssertNotCalled(t, "GetBusiness")
}
