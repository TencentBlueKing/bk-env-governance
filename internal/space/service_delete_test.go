// Package space provides package functionality.
package space

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// service_delete_test.go 专注 DeleteSpace 级联删除边界场景。
// TestService_DeleteSpace_WithDependencies 已在 service_test.go 中覆盖「有依赖时报错」，
// 本文件聚焦：空 space、有成员、已禁用、Force 删除、并发删除等边界。

func TestService_DeleteSpace_EmptySpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-empty-001",
		Force:   false,
	}

	// 无环境、无组件、仅 1 个成员（owner）
	emptySpace := &model.Space{
		SpaceID: "space-empty-001",
		Name:    "empty-space",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      1,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-empty-001").Return(emptySpace, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-empty-001").Return(nil)

	ctx := testutil.MockContext("test-user-001", "testuser", "Test User")
	err := svc.DeleteSpace(ctx, req)

	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_WithEnvironments_Rejects(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-with-envs",
		Force:   false,
	}

	spaceWithEnvs := &model.Space{
		SpaceID: "space-with-envs",
		Name:    "space-with-envs",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 2,
			ComponentCount:   0,
			MemberCount:      1,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-with-envs").Return(spaceWithEnvs, nil)

	ctx := testutil.DefaultMockContext()
	err := svc.DeleteSpace(ctx, req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependencies")
	assert.Contains(t, err.Error(), "2 个环境")
	assert.NotContains(t, err.Error(), "成员")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_WithMembers_Rejects(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-with-members",
		Force:   false,
	}

	// 无环境、无组件，但有 2 个成员（需清理成员关系）
	spaceWithMembers := &model.Space{
		SpaceID: "space-with-members",
		Name:    "space-with-members",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      2,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-with-members").Return(spaceWithMembers, nil)

	ctx := testutil.DefaultMockContext()
	err := svc.DeleteSpace(ctx, req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependencies")
	assert.Contains(t, err.Error(), "2 个成员")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_DisabledSpace_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-disabled-001",
		Force:   false,
	}

	// 已禁用的 space，无依赖时可删除
	disabledSpace := &model.Space{
		SpaceID: "space-disabled-001",
		Name:    "disabled-space",
		Status:  model.StatusDisabled,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      1,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-disabled-001").Return(disabledSpace, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-disabled-001").Return(nil)

	ctx := testutil.MockContext("test-user-001", "testuser", "Test User")
	err := svc.DeleteSpace(ctx, req)

	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_Force_WithDependencies_Success(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-force-delete",
		Force:   true,
	}

	spaceWithDeps := &model.Space{
		SpaceID: "space-force-delete",
		Name:    "space-with-deps",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 5,
			ComponentCount:   10,
			MemberCount:      3,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-force-delete").Return(spaceWithDeps, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "space-force-delete").Return(nil)

	ctx := testutil.MockContext("test-user-001", "testuser", "Test User")
	err := svc.DeleteSpace(ctx, req)

	assert.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_NotFound(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-not-exist",
		Force:   false,
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-not-exist").Return(nil, nil)

	ctx := testutil.DefaultMockContext()
	err := svc.DeleteSpace(ctx, req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
	mockStore.AssertExpectations(t)
}

func TestService_DeleteSpace_ConcurrentDelete(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	spaceID := "space-concurrent-001"
	req := &pb.DeleteSpaceRequest{
		SpaceId: spaceID,
		Force:   false,
	}

	emptySpace := &model.Space{
		SpaceID: spaceID,
		Name:    "concurrent-space",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      1,
		},
	}

	// GetBySpaceID 可能被多次调用，DeleteBySpaceID 可能被多次调用
	// 并发场景下：第一次成功删除，后续可能返回 NotFound 或删除已删除记录
	mockStore.On("GetBySpaceID", mock.Anything, spaceID).Return(emptySpace, nil).Maybe()
	mockStore.On("DeleteBySpaceID", mock.Anything, spaceID).Return(nil).Maybe()

	ctx := testutil.MockContext("test-user-001", "testuser", "Test User")

	var wg sync.WaitGroup
	results := make([]error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = svc.DeleteSpace(ctx, req)
		}(i)
	}
	wg.Wait()

	// 至少一个成功，其他可能成功或失败（取决于 mock 行为）
	// 主要验证：并发调用不会 panic，且能正确完成
	successCount := 0
	for _, err := range results {
		if err == nil {
			successCount++
		}
	}
	assert.GreaterOrEqual(t, successCount, 1, "at least one delete should succeed")
}

func TestService_DeleteSpace_WithComponentsOnly_Rejects(t *testing.T) {
	t.Parallel()

	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore))

	req := &pb.DeleteSpaceRequest{
		SpaceId: "space-with-comps",
		Force:   false,
	}

	// 无环境、有组件、1 成员
	spaceWithComps := &model.Space{
		SpaceID: "space-with-comps",
		Name:    "space-with-comps",
		Status:  model.StatusActive,
		Owner:   "test-user-001",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   3,
			MemberCount:      1,
		},
	}

	mockStore.On("GetBySpaceID", mock.Anything, "space-with-comps").Return(spaceWithComps, nil)

	ctx := testutil.DefaultMockContext()
	err := svc.DeleteSpace(ctx, req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependencies")
	assert.Contains(t, err.Error(), "3 个组件")
	mockStore.AssertNotCalled(t, "DeleteBySpaceID")
	mockStore.AssertExpectations(t)
}
