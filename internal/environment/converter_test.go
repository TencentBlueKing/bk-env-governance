// Package environment provides package functionality.
package environment

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ==================== computeStatisticsFromInstances Tests ====================

func TestComputeStatisticsFromInstances_EmptyList(t *testing.T) {
	// 测试场景：空组件列表应返回全零统计
	stats := computeStatisticsFromInstances(nil)

	assert.Equal(t, int32(0), stats.TotalComponents)
	assert.Equal(t, int32(0), stats.RunningComponents)
	assert.Equal(t, int32(0), stats.FailedComponents)
	assert.Equal(t, int32(0), stats.HealthScore)
}

func TestComputeStatisticsFromInstances_AllRunning(t *testing.T) {
	// 测试场景：全部运行中应返回健康评分100
	instances := []*model.ComponentInstance{
		{Status: model.StatusRunning},
		{Status: model.StatusRunning},
		{Status: model.StatusRunning},
	}

	stats := computeStatisticsFromInstances(instances)

	assert.Equal(t, int32(3), stats.TotalComponents)
	assert.Equal(t, int32(3), stats.RunningComponents)
	assert.Equal(t, int32(0), stats.FailedComponents)
	assert.Equal(t, int32(100), stats.HealthScore)
}

func TestComputeStatisticsFromInstances_MixedStatus(t *testing.T) {
	// 测试场景：混合状态应正确计算各项统计
	instances := []*model.ComponentInstance{
		{Status: model.StatusRunning},
		{Status: model.StatusFailed},
		{Status: model.StatusRunning},
		{Status: "creating"},
	}

	stats := computeStatisticsFromInstances(instances)

	assert.Equal(t, int32(4), stats.TotalComponents)
	assert.Equal(t, int32(2), stats.RunningComponents)
	assert.Equal(t, int32(1), stats.FailedComponents)
	assert.Equal(t, int32(50), stats.HealthScore)
}

func TestComputeStatisticsFromInstances_AllFailed(t *testing.T) {
	// 测试场景：全部失败应返回健康评分0
	instances := []*model.ComponentInstance{
		{Status: model.StatusFailed},
		{Status: model.StatusFailed},
	}

	stats := computeStatisticsFromInstances(instances)

	assert.Equal(t, int32(2), stats.TotalComponents)
	assert.Equal(t, int32(0), stats.RunningComponents)
	assert.Equal(t, int32(2), stats.FailedComponents)
	assert.Equal(t, int32(0), stats.HealthScore)
}

// ==================== EnvironmentMetadataToProto Tests ====================

func TestEnvironmentMetadataToProto_NilEnvironment(t *testing.T) {
	// 测试场景：nil 输入应返回 nil
	meta := EnvironmentMetadataToProto(nil)
	assert.Nil(t, meta)
}

func TestEnvironmentMetadataToProto_WithDeploymentInfo(t *testing.T) {
	// 测试场景：有部署信息时应正确转换所有字段
	deployedAt := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	env := &model.Environment{
		LastDeployedAt: &deployedAt,
		LastDeployedBy: "admin",
		DeployCount:    5,
	}

	meta := EnvironmentMetadataToProto(env)

	assert.NotNil(t, meta)
	assert.Equal(t, "admin", meta.LastDeployedBy)
	assert.Equal(t, int32(5), meta.DeployCount)
	assert.NotNil(t, meta.LastDeployedAt)
	assert.Equal(t, deployedAt.Unix(), meta.LastDeployedAt.AsTime().Unix())
}

func TestEnvironmentMetadataToProto_NeverDeployed(t *testing.T) {
	// 测试场景：从未部署过的环境，LastDeployedAt 为 nil
	env := &model.Environment{
		LastDeployedBy: "",
		DeployCount:    0,
	}

	meta := EnvironmentMetadataToProto(env)

	assert.NotNil(t, meta)
	assert.Equal(t, "", meta.LastDeployedBy)
	assert.Equal(t, int32(0), meta.DeployCount)
	assert.Nil(t, meta.LastDeployedAt)
}

// ==================== componentInstanceToEnvironmentComponent Tests ====================

func TestComponentInstanceToEnvironmentComponent_NilInstance(t *testing.T) {
	// 测试场景：nil 输入应返回 nil
	comp := componentInstanceToEnvironmentComponent(nil)
	assert.Nil(t, comp)
}

func TestComponentInstanceToEnvironmentComponent_AllFields(t *testing.T) {
	// 测试场景：所有字段（包括新增字段）应正确映射
	editedAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	inst := &model.ComponentInstance{
		ComponentID:       "cmp-abc123",
		Name:              "my-mysql",
		Category:          "database",
		Status:            model.StatusRunning,
		HealthStatus:      "healthy",
		DisplayName:       "My MySQL Instance",
		TemplateID:        "tpl-mysql-v1",
		Provider:          "helm",
		ComponentType:     "mysql",
		Description:       "Main MySQL database",
		HasPendingChanges: true,
		PendingChangeType: "config_update",
		LastEditedAt:      &editedAt,
		LastEditedBy:      "developer",
	}

	comp := componentInstanceToEnvironmentComponent(inst)

	assert.NotNil(t, comp)
	assert.Equal(t, "cmp-abc123", comp.ComponentId)
	assert.Equal(t, "my-mysql", comp.Name)
	assert.Equal(t, "database", comp.Category)
	assert.Equal(t, model.StatusRunning, comp.Status)
	assert.Equal(t, "healthy", comp.HealthStatus)
	assert.Equal(t, "My MySQL Instance", comp.DisplayName)
	assert.Equal(t, "tpl-mysql-v1", comp.TemplateId)
	assert.Equal(t, "helm", comp.Provider)
	assert.Equal(t, "mysql", comp.ComponentType)
	assert.Equal(t, "", comp.ComponentRef)
	assert.Equal(t, "Main MySQL database", comp.Description)
	assert.True(t, comp.HasPendingChanges)
	assert.Equal(t, "config_update", comp.PendingChangeType)
	assert.Equal(t, "developer", comp.LastEditedBy)
	assert.NotNil(t, comp.LastEditedAt)
	assert.Equal(t, editedAt.Unix(), comp.LastEditedAt.AsTime().Unix())
}

func TestComponentInstanceToEnvironmentComponent_MinimalFields(t *testing.T) {
	// 测试场景：仅有必填字段时，可选字段应为空值
	inst := &model.ComponentInstance{
		ComponentID: "cmp-xyz",
		Name:        "redis",
		Status:      "creating",
	}

	comp := componentInstanceToEnvironmentComponent(inst)

	assert.NotNil(t, comp)
	assert.Equal(t, "cmp-xyz", comp.ComponentId)
	assert.Equal(t, "redis", comp.Name)
	assert.Equal(t, "creating", comp.Status)
	assert.Equal(t, "", comp.DisplayName)
	assert.Equal(t, "", comp.TemplateId)
	assert.Equal(t, "", comp.Provider)
	assert.Equal(t, "", comp.ComponentType)
	assert.Equal(t, "", comp.ComponentRef)
	assert.Equal(t, "", comp.Description)
	assert.False(t, comp.HasPendingChanges)
	assert.Nil(t, comp.LastEditedAt)
}
