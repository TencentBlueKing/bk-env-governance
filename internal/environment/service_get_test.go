// Package environment provides package functionality.
package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func createGetEnvTestService(
	spaceStore *mockSpaceStore,
	envStoreInst *mockEnvStore,
	compStore *mockComponentInstanceStore,
) *Service {
	return NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(compStore),
		WithDepValidator(depgraph.NewValidator()),
	)
}

func TestListEnvironments_RealtimeStatistics(t *testing.T) {
	// 测试场景：ListEnvironments 应从组件实例实时计算统计，覆盖库中过期计数。
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}

	envWithComponents := &model.Environment{
		BaseModel:     model.BaseModel{ID: 100},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "test-env",
		Status:        "running",
		Statistics: model.EnvironmentStatistics{
			TotalComponents:   0,
			RunningComponents: 0,
			HealthScore:       0,
		},
	}
	emptyEnv := &model.Environment{
		BaseModel:     model.BaseModel{ID: 200},
		EnvironmentID: "env-002",
		SpaceID:       "space-001",
		Name:          "empty-env",
		Status:        "undeployed",
		Statistics: model.EnvironmentStatistics{
			TotalComponents: 99,
		},
	}
	base := newMockEnvStore()
	envWrap := &envStoreListOverride{
		mockEnvStore: base,
		bySpace: map[string][]*model.Environment{
			"space-001": {envWithComponents, emptyEnv},
		},
	}

	compStore := newMockComponentInstanceStore()
	envID := uint64(100)
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		ComponentID:   "cmp-1",
		EnvironmentID: &envID,
		Name:          "mysql",
		Status:        model.StatusRunning,
	}
	compStore.instances["cmp-2"] = &model.ComponentInstance{
		ComponentID:   "cmp-2",
		EnvironmentID: &envID,
		Name:          "redis",
		Status:        model.StatusFailed,
	}

	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envWrap),
		WithComponentInstanceStore(compStore),
		WithDepValidator(depgraph.NewValidator()),
	)

	resp, err := svc.ListEnvironments(context.Background(), &pb.ListEnvironmentsRequest{
		SpaceId:  "space-001",
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	require.Len(t, resp.Environments, 2)

	byID := map[string]*pb.Environment{}
	for _, env := range resp.Environments {
		byID[env.EnvironmentId] = env
	}

	require.Contains(t, byID, "env-001")
	require.NotNil(t, byID["env-001"].Statistics)
	assert.Equal(t, int32(2), byID["env-001"].Statistics.TotalComponents)
	assert.Equal(t, int32(1), byID["env-001"].Statistics.RunningComponents)
	assert.Equal(t, int32(1), byID["env-001"].Statistics.FailedComponents)
	assert.Equal(t, int32(50), byID["env-001"].Statistics.HealthScore)

	require.Contains(t, byID, "env-002")
	require.NotNil(t, byID["env-002"].Statistics)
	assert.Equal(t, int32(0), byID["env-002"].Statistics.TotalComponents)
	assert.Equal(t, int32(0), byID["env-002"].Statistics.RunningComponents)
	assert.Equal(t, int32(0), byID["env-002"].Statistics.FailedComponents)
}

func TestGetEnvironment_RealtimeStatistics(t *testing.T) {
	// 测试场景：GetEnvironment 应从组件实例实时计算统计信息
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}

	envStoreInst := newMockEnvStore()
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: 100},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "test-env",
		Status:        "running",
		// 模型中的过期统计
		Statistics: model.EnvironmentStatistics{
			TotalComponents:   1,
			RunningComponents: 1,
			HealthScore:       100,
		},
	}

	compStore := newMockComponentInstanceStore()
	envID := uint64(100)
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		ComponentID:   "cmp-1",
		EnvironmentID: &envID,
		Name:          "mysql",
		Status:        model.StatusRunning,
		HealthStatus:  "healthy",
	}
	compStore.instances["cmp-2"] = &model.ComponentInstance{
		ComponentID:   "cmp-2",
		EnvironmentID: &envID,
		Name:          "redis",
		Status:        model.StatusFailed,
		HealthStatus:  "unhealthy",
	}
	compStore.instances["cmp-3"] = &model.ComponentInstance{
		ComponentID:   "cmp-3",
		EnvironmentID: &envID,
		Name:          "nginx",
		Status:        model.StatusRunning,
		HealthStatus:  "healthy",
	}

	svc := createGetEnvTestService(spaceStore, envStoreInst, compStore)

	resp, err := svc.GetEnvironment(context.Background(), &pb.GetEnvironmentRequest{
		SpaceId:       "space-001",
		EnvironmentId: "env-001",
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.Environment)
	require.NotNil(t, resp.Environment.Statistics)

	// 实时统计应覆盖模型中的过期数据
	stats := resp.Environment.Statistics
	assert.Equal(t, int32(3), stats.TotalComponents)
	assert.Equal(t, int32(2), stats.RunningComponents)
	assert.Equal(t, int32(1), stats.FailedComponents)
	assert.Equal(t, int32(66), stats.HealthScore)

	// 未请求组件快照时不应填充
	assert.Nil(t, resp.Environment.Components)
}

func TestGetEnvironment_IncludeComponents(t *testing.T) {
	// 测试场景：include_components=true 时应填充组件快照
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}

	envStoreInst := newMockEnvStore()
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: 100},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "test-env",
		Status:        "running",
	}

	compStore := newMockComponentInstanceStore()
	envID := uint64(100)
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		ComponentID:   "cmp-1",
		EnvironmentID: &envID,
		Name:          "mysql",
		DisplayName:   "MySQL Primary",
		TemplateID:    "tpl-mysql",
		Provider:      "helm",
		ComponentType: "mysql",
		Description:   "Primary database",
		Status:        model.StatusRunning,
		HealthStatus:  "healthy",
	}

	svc := createGetEnvTestService(spaceStore, envStoreInst, compStore)

	resp, err := svc.GetEnvironment(context.Background(), &pb.GetEnvironmentRequest{
		SpaceId:           "space-001",
		EnvironmentId:     "env-001",
		IncludeComponents: true,
	})

	require.NoError(t, err)
	require.NotNil(t, resp.Environment.Components)
	assert.Len(t, resp.Environment.Components, 1)

	comp := resp.Environment.Components[0]
	assert.Equal(t, "cmp-1", comp.ComponentId)
	assert.Equal(t, "mysql", comp.Name)
	assert.Equal(t, "MySQL Primary", comp.DisplayName)
	assert.Equal(t, "tpl-mysql", comp.TemplateId)
	assert.Equal(t, "helm", comp.Provider)
	assert.Equal(t, "mysql", comp.ComponentType)
	assert.Equal(t, "", comp.ComponentRef)
	assert.Equal(t, "Primary database", comp.Description)
}

func TestGetEnvironment_EmptyEnvironment(t *testing.T) {
	// 测试场景：无组件的环境应返回零值统计且不填充组件列表
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}

	envStoreInst := newMockEnvStore()
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: 100},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "empty-env",
		Status:        "undeployed",
	}

	compStore := newMockComponentInstanceStore()

	svc := createGetEnvTestService(spaceStore, envStoreInst, compStore)

	resp, err := svc.GetEnvironment(context.Background(), &pb.GetEnvironmentRequest{
		SpaceId:           "space-001",
		EnvironmentId:     "env-001",
		IncludeComponents: true,
	})

	require.NoError(t, err)
	require.NotNil(t, resp.Environment)
	require.NotNil(t, resp.Environment.Statistics)

	stats := resp.Environment.Statistics
	assert.Equal(t, int32(0), stats.TotalComponents)
	assert.Equal(t, int32(0), stats.RunningComponents)
	assert.Equal(t, int32(0), stats.FailedComponents)
	assert.Equal(t, int32(0), stats.HealthScore)

	// include_components=true 但环境为空，应返回空切片
	assert.NotNil(t, resp.Environment.Components)
	assert.Len(t, resp.Environment.Components, 0)
}

func TestGetEnvironment_MetadataPopulated(t *testing.T) {
	// 测试场景：GetEnvironment 应正确填充环境元数据
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}

	envStoreInst := newMockEnvStore()
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:      model.BaseModel{ID: 100},
		EnvironmentID:  "env-001",
		SpaceID:        "space-001",
		Name:           "deployed-env",
		Status:         "running",
		LastDeployedBy: "admin",
		DeployCount:    3,
	}

	compStore := newMockComponentInstanceStore()

	svc := createGetEnvTestService(spaceStore, envStoreInst, compStore)

	resp, err := svc.GetEnvironment(context.Background(), &pb.GetEnvironmentRequest{
		SpaceId:       "space-001",
		EnvironmentId: "env-001",
	})

	require.NoError(t, err)
	require.NotNil(t, resp.Environment.Metadata)

	meta := resp.Environment.Metadata
	assert.Equal(t, "admin", meta.LastDeployedBy)
	assert.Equal(t, int32(3), meta.DeployCount)
}
