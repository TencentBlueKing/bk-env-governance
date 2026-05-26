// Package plugin 提供插件存储层的单元测试。
package plugin

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// setupTestDB 创建测试数据库（SQLite in-memory）
func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// 自动迁移表结构
	err = db.AutoMigrate(&model.Plugin{}, &model.PluginInstance{}, &model.PluginCallLog{})
	require.NoError(t, err)

	return db
}

// createTestPlugin 创建测试插件
func createTestPlugin(name string) *model.Plugin {
	return &model.Plugin{
		Name:        name,
		DisplayName: "测试插件 " + name,
		Description: "测试用插件",
		Type:        "custom",
		Category:    "custom",
		Version:     "v1.0.0",
		Endpoint:    "localhost:50051",
		Protocol:    "grpc",
		Status:      model.StatusActive,
		Health: model.PluginHealth{
			Status: model.HealthStatusHealthy,
		},
		Capabilities: model.PluginCapabilities{
			StandardActions:     model.StringSlice{"create", "delete"},
			SupportedComponents: model.StringSlice{"deployment"},
		},
	}
}

// ==================== PluginStore 测试 ====================

func TestMySQLPluginStore_Create(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	plugin := createTestPlugin("test-plugin-1")
	err := store.Create(ctx, plugin)
	assert.NoError(t, err)
	assert.NotZero(t, plugin.ID)
}

func TestMySQLPluginStore_Get(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("test-plugin-2")
	err := store.Create(ctx, plugin)
	require.NoError(t, err)

	// 获取插件
	got, err := store.Get(ctx, plugin.ID)
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, plugin.Name, got.Name)

	// 获取不存在的插件
	got, err = store.Get(ctx, 99999)
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestMySQLPluginStore_GetByName(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("test-plugin-3")
	err := store.Create(ctx, plugin)
	require.NoError(t, err)

	// 按名称获取
	got, err := store.GetByName(ctx, "test-plugin-3")
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, plugin.ID, got.ID)

	// 获取不存在的插件
	got, err = store.GetByName(ctx, "not-exist")
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestMySQLPluginStore_Update(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("test-plugin-4")
	err := store.Create(ctx, plugin)
	require.NoError(t, err)

	// 更新插件
	plugin.DisplayName = "更新后的名称"
	err = store.Update(ctx, plugin)
	assert.NoError(t, err)

	// 验证更新
	got, err := store.Get(ctx, plugin.ID)
	assert.NoError(t, err)
	assert.Equal(t, "更新后的名称", got.DisplayName)
}

func TestMySQLPluginStore_Delete(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("test-plugin-5")
	err := store.Create(ctx, plugin)
	require.NoError(t, err)

	// 删除插件
	err = store.Delete(ctx, plugin.ID)
	assert.NoError(t, err)

	// 验证删除（软删除，应该找不到）
	got, err := store.Get(ctx, plugin.ID)
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestMySQLPluginStore_List(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建多个插件
	for i := 0; i < 5; i++ {
		plugin := createTestPlugin("list-plugin-" + string(rune('a'+i)))
		err := store.Create(ctx, plugin)
		require.NoError(t, err)
	}

	// 列出所有
	plugins, total, err := store.List(ctx, &ListOptions{Page: 1, PageSize: 10})
	assert.NoError(t, err)
	assert.Equal(t, int64(5), total)
	assert.Len(t, plugins, 5)

	// 分页
	plugins, total, err = store.List(ctx, &ListOptions{Page: 1, PageSize: 2})
	assert.NoError(t, err)
	assert.Equal(t, int64(5), total)
	assert.Len(t, plugins, 2)
}

func TestMySQLPluginStore_ListByType(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建不同类型的插件
	p1 := createTestPlugin("type-plugin-1")
	p1.Type = "custom"
	store.Create(ctx, p1)

	p2 := createTestPlugin("type-plugin-2")
	p2.Type = "aliyun"
	store.Create(ctx, p2)

	// 按类型列出
	plugins, _, err := store.ListByType(ctx, "custom", nil)
	assert.NoError(t, err)
	assert.Len(t, plugins, 1)
	assert.Equal(t, "custom", plugins[0].Type)
}

func TestMySQLPluginStore_Exists(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("exists-plugin")
	store.Create(ctx, plugin)

	// 检查存在
	exists, err := store.Exists(ctx, "exists-plugin")
	assert.NoError(t, err)
	assert.True(t, exists)

	// 检查不存在
	exists, err = store.Exists(ctx, "not-exists")
	assert.NoError(t, err)
	assert.False(t, exists)
}

func TestMySQLPluginStore_UpdateStatus(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("status-plugin")
	store.Create(ctx, plugin)

	// 更新状态
	err := store.UpdateStatus(ctx, plugin.ID, model.StatusDisabled)
	assert.NoError(t, err)

	// 验证
	got, _ := store.Get(ctx, plugin.ID)
	assert.Equal(t, model.StatusDisabled, got.Status)
}

func TestMySQLPluginStore_UpdateHeartbeat(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLPluginStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("heartbeat-plugin")
	plugin.Health.FailureCount = 3
	plugin.Health.Status = model.HealthStatusUnhealthy
	store.Create(ctx, plugin)

	// 更新心跳
	err := store.UpdateHeartbeat(ctx, plugin.ID)
	assert.NoError(t, err)

	// 验证
	got, _ := store.Get(ctx, plugin.ID)
	assert.Equal(t, model.HealthStatusHealthy, got.Health.Status)
	assert.Equal(t, 0, got.Health.FailureCount)
}

// ==================== PluginInstanceStore 测试 ====================

func TestMySQLPluginInstanceStore_Create(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	instanceStore := NewMySQLPluginInstanceStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("instance-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建实例
	instance := &model.PluginInstance{
		PluginID:   plugin.ID,
		InstanceID: "instance-001",
		Endpoint:   "localhost:50051",
		Weight:     100,
		Status:     model.StatusActive,
		Health: model.PluginInstanceHealth{
			Status: model.HealthStatusHealthy,
		},
	}
	err := instanceStore.Create(ctx, instance)
	assert.NoError(t, err)
	assert.NotZero(t, instance.ID)
}

func TestMySQLPluginInstanceStore_GetByInstanceID(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	instanceStore := NewMySQLPluginInstanceStore(db)
	ctx := context.Background()

	// 创建插件和实例
	plugin := createTestPlugin("instance-plugin-2")
	pluginStore.Create(ctx, plugin)

	instance := &model.PluginInstance{
		PluginID:   plugin.ID,
		InstanceID: "instance-002",
		Endpoint:   "localhost:50052",
		Weight:     100,
		Status:     model.StatusActive,
	}
	instanceStore.Create(ctx, instance)

	// 获取实例
	got, err := instanceStore.GetByInstanceID(ctx, "instance-002")
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, "instance-002", got.InstanceID)

	// 获取不存在的实例
	got, err = instanceStore.GetByInstanceID(ctx, "not-exist")
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestMySQLPluginInstanceStore_ListByPlugin(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	instanceStore := NewMySQLPluginInstanceStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("list-instance-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建多个实例
	for i := 0; i < 3; i++ {
		instance := &model.PluginInstance{
			PluginID:   plugin.ID,
			InstanceID: "list-instance-" + string(rune('a'+i)),
			Endpoint:   "localhost:5005" + string(rune('0'+i)),
			Weight:     100,
			Status:     model.StatusActive,
		}
		instanceStore.Create(ctx, instance)
	}

	// 列出实例
	instances, total, err := instanceStore.ListByPlugin(ctx, plugin.ID, nil)
	assert.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, instances, 3)
}

func TestMySQLPluginInstanceStore_ListAvailable(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	instanceStore := NewMySQLPluginInstanceStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("available-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建健康实例
	healthy := &model.PluginInstance{
		PluginID:   plugin.ID,
		InstanceID: "healthy-instance",
		Endpoint:   "localhost:50051",
		Weight:     100,
		Status:     model.StatusActive,
		Health:     model.PluginInstanceHealth{Status: model.HealthStatusHealthy},
	}
	instanceStore.Create(ctx, healthy)

	// 创建不健康实例
	unhealthy := &model.PluginInstance{
		PluginID:   plugin.ID,
		InstanceID: "unhealthy-instance",
		Endpoint:   "localhost:50052",
		Weight:     100,
		Status:     model.StatusActive,
		Health:     model.PluginInstanceHealth{Status: model.HealthStatusUnhealthy},
	}
	instanceStore.Create(ctx, unhealthy)

	// 只列出可用实例
	instances, err := instanceStore.ListAvailable(ctx, plugin.ID)
	assert.NoError(t, err)
	assert.Len(t, instances, 1)
	assert.Equal(t, "healthy-instance", instances[0].InstanceID)
}

func TestMySQLPluginInstanceStore_UpdateWeight(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	instanceStore := NewMySQLPluginInstanceStore(db)
	ctx := context.Background()

	// 创建插件和实例
	plugin := createTestPlugin("weight-plugin")
	pluginStore.Create(ctx, plugin)

	instance := &model.PluginInstance{
		PluginID:   plugin.ID,
		InstanceID: "weight-instance",
		Endpoint:   "localhost:50051",
		Weight:     100,
		Status:     model.StatusActive,
	}
	instanceStore.Create(ctx, instance)

	// 更新权重
	err := instanceStore.UpdateWeight(ctx, instance.ID, 200)
	assert.NoError(t, err)

	// 验证
	got, _ := instanceStore.Get(ctx, instance.ID)
	assert.Equal(t, 200, got.Weight)
}

// ==================== PluginCallLogStore 测试 ====================

func TestMySQLPluginCallLogStore_Create(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	callLogStore := NewMySQLPluginCallLogStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("calllog-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建调用日志
	log := &model.PluginCallLog{
		PluginID:      plugin.ID,
		PluginService: plugin.Name,
		InstanceID:    "instance-001",
		Action:        "create",
		ComponentID:   "comp-001",
		ComponentType: "deployment",
		Status:        "success",
		DurationMS:    100,
	}
	err := callLogStore.Create(ctx, log)
	assert.NoError(t, err)
	assert.NotZero(t, log.ID)
}

func TestMySQLPluginCallLogStore_List(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	callLogStore := NewMySQLPluginCallLogStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("calllog-list-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建多个调用日志
	for i := 0; i < 5; i++ {
		log := &model.PluginCallLog{
			PluginID:      plugin.ID,
			PluginService: plugin.Name,
			Action:        "create",
			Status:        "success",
			DurationMS:    int64(100 + i*10),
		}
		callLogStore.Create(ctx, log)
	}

	// 列出日志
	logs, total, err := callLogStore.List(ctx, &ListOptions{Page: 1, PageSize: 10})
	assert.NoError(t, err)
	assert.Equal(t, int64(5), total)
	assert.Len(t, logs, 5)
}

func TestMySQLPluginCallLogStore_GetStatistics(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	callLogStore := NewMySQLPluginCallLogStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("stats-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建调用日志
	statuses := []string{"success", "success", "success", "failed", "timeout"}
	for i, status := range statuses {
		log := &model.PluginCallLog{
			PluginID:      plugin.ID,
			PluginService: plugin.Name,
			Action:        "create",
			Status:        status,
			DurationMS:    int64(100 + i*10),
		}
		callLogStore.Create(ctx, log)
	}

	// 获取统计
	startTime := time.Now().Add(-time.Hour)
	endTime := time.Now().Add(time.Hour)
	stats, err := callLogStore.GetStatistics(ctx, plugin.ID, startTime, endTime)
	assert.NoError(t, err)
	assert.Equal(t, int64(5), stats.TotalCalls)
	assert.Equal(t, int64(3), stats.SuccessCalls)
	assert.Equal(t, int64(1), stats.FailedCalls)
	assert.Equal(t, int64(1), stats.TimeoutCalls)
}

func TestMySQLPluginCallLogStore_DeleteOlderThan(t *testing.T) {
	db := setupTestDB(t)
	pluginStore := NewMySQLPluginStore(db)
	callLogStore := NewMySQLPluginCallLogStore(db)
	ctx := context.Background()

	// 创建插件
	plugin := createTestPlugin("delete-log-plugin")
	pluginStore.Create(ctx, plugin)

	// 创建调用日志
	for i := 0; i < 3; i++ {
		log := &model.PluginCallLog{
			PluginID:      plugin.ID,
			PluginService: plugin.Name,
			Action:        "create",
			Status:        "success",
		}
		callLogStore.Create(ctx, log)
	}

	// 删除所有日志（设置未来时间点）
	deleted, err := callLogStore.DeleteOlderThan(ctx, time.Now().Add(time.Hour))
	assert.NoError(t, err)
	assert.Equal(t, int64(3), deleted)

	// 验证删除
	logs, total, _ := callLogStore.ListByPlugin(ctx, plugin.ID, nil)
	assert.Equal(t, int64(0), total)
	assert.Len(t, logs, 0)
}
