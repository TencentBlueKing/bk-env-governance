// Package plugin provides package functionality.
package plugin

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
)

// ===============================
// Mock Store 实现
// ===============================

// MockPluginStore 是 PluginStore 的 Mock 实现
type MockPluginStore struct {
	mock.Mock
}

func (m *MockPluginStore) Create(ctx context.Context, plugin *model.Plugin) error {
	args := m.Called(ctx, plugin)
	return args.Error(0)
}

func (m *MockPluginStore) Get(ctx context.Context, id uint64) (*model.Plugin, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Plugin), args.Error(1)
}

func (m *MockPluginStore) GetByName(ctx context.Context, name string) (*model.Plugin, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Plugin), args.Error(1)
}

func (m *MockPluginStore) Update(ctx context.Context, plugin *model.Plugin) error {
	args := m.Called(ctx, plugin)
	return args.Error(0)
}

func (m *MockPluginStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginStore) List(ctx context.Context, opts *pluginstore.ListOptions) ([]*model.Plugin, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Plugin), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginStore) ListByType(
	ctx context.Context,
	pluginType string,
	opts *pluginstore.ListOptions,
) ([]*model.Plugin, int64, error) {
	args := m.Called(ctx, pluginType, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Plugin), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginStore) ListActive(
	ctx context.Context,
	opts *pluginstore.ListOptions,
) ([]*model.Plugin, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Plugin), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginStore) ListByComponentType(ctx context.Context, componentType string) ([]*model.Plugin, error) {
	args := m.Called(ctx, componentType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.Plugin), args.Error(1)
}

func (m *MockPluginStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockPluginStore) UpdateHealthStatus(ctx context.Context, id uint64, status string, message string) error {
	args := m.Called(ctx, id, status, message)
	return args.Error(0)
}

func (m *MockPluginStore) UpdateHeartbeat(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginStore) IncrementHealthFailure(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginStore) ResetHealthFailure(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginStore) Exists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockPluginStore) CountByStatus(ctx context.Context, status string) (int64, error) {
	args := m.Called(ctx, status)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPluginStore) CountByHealthStatus(ctx context.Context, status string) (int64, error) {
	args := m.Called(ctx, status)
	return args.Get(0).(int64), args.Error(1)
}

// MockPluginInstanceStore 是 PluginInstanceStore 的 Mock 实现
type MockPluginInstanceStore struct {
	mock.Mock
}

func (m *MockPluginInstanceStore) Create(ctx context.Context, instance *model.PluginInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) Get(ctx context.Context, id uint64) (*model.PluginInstance, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.PluginInstance), args.Error(1)
}

func (m *MockPluginInstanceStore) GetByInstanceID(
	ctx context.Context,
	instanceID string,
) (*model.PluginInstance, error) {
	args := m.Called(ctx, instanceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.PluginInstance), args.Error(1)
}

func (m *MockPluginInstanceStore) Update(ctx context.Context, instance *model.PluginInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) DeleteByInstanceID(ctx context.Context, instanceID string) error {
	args := m.Called(ctx, instanceID)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) List(
	ctx context.Context,
	opts *pluginstore.ListOptions,
) ([]*model.PluginInstance, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginInstanceStore) ListByPlugin(
	ctx context.Context,
	pluginID uint64,
	opts *pluginstore.ListOptions,
) ([]*model.PluginInstance, int64, error) {
	args := m.Called(ctx, pluginID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginInstanceStore) ListActive(ctx context.Context, pluginID uint64) ([]*model.PluginInstance, error) {
	args := m.Called(ctx, pluginID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.PluginInstance), args.Error(1)
}

func (m *MockPluginInstanceStore) ListAvailable(ctx context.Context, pluginID uint64) ([]*model.PluginInstance, error) {
	args := m.Called(ctx, pluginID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.PluginInstance), args.Error(1)
}

func (m *MockPluginInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) UpdateHealthStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) UpdateHeartbeat(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) UpdateWeight(ctx context.Context, id uint64, weight int) error {
	args := m.Called(ctx, id, weight)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) IncrementHealthFailure(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) ResetHealthFailure(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockPluginInstanceStore) Exists(ctx context.Context, instanceID string) (bool, error) {
	args := m.Called(ctx, instanceID)
	return args.Bool(0), args.Error(1)
}

func (m *MockPluginInstanceStore) CountByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	args := m.Called(ctx, pluginID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPluginInstanceStore) CountActiveByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	args := m.Called(ctx, pluginID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPluginInstanceStore) DeleteByPlugin(ctx context.Context, pluginID uint64) error {
	args := m.Called(ctx, pluginID)
	return args.Error(0)
}

// MockPluginCallLogStore 是 PluginCallLogStore 的 Mock 实现
type MockPluginCallLogStore struct {
	mock.Mock
}

func (m *MockPluginCallLogStore) Create(ctx context.Context, log *model.PluginCallLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}

func (m *MockPluginCallLogStore) Get(ctx context.Context, id uint64) (*model.PluginCallLog, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.PluginCallLog), args.Error(1)
}

func (m *MockPluginCallLogStore) List(
	ctx context.Context,
	opts *pluginstore.ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginCallLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginCallLogStore) ListByPlugin(
	ctx context.Context,
	pluginID uint64,
	opts *pluginstore.ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	args := m.Called(ctx, pluginID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginCallLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginCallLogStore) ListByTask(
	ctx context.Context,
	taskID string,
	opts *pluginstore.ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	args := m.Called(ctx, taskID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginCallLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginCallLogStore) ListByComponent(
	ctx context.Context,
	componentID string,
	opts *pluginstore.ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	args := m.Called(ctx, componentID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.PluginCallLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockPluginCallLogStore) GetStatistics(
	ctx context.Context,
	pluginID uint64,
	startTime, endTime time.Time,
) (*pluginstore.CallStatistics, error) {
	args := m.Called(ctx, pluginID, startTime, endTime)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*pluginstore.CallStatistics), args.Error(1)
}

func (m *MockPluginCallLogStore) CountByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	args := m.Called(ctx, pluginID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPluginCallLogStore) CountByStatus(ctx context.Context, pluginID uint64, status string) (int64, error) {
	args := m.Called(ctx, pluginID, status)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockPluginCallLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	args := m.Called(ctx, before)
	return args.Get(0).(int64), args.Error(1)
}

// ===============================
// 测试辅助函数
// ===============================

func setupTestHandler(t *testing.T) (*Handler, *MockPluginStore, *MockPluginInstanceStore, *MockPluginCallLogStore) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	handler := NewHandlerWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	return handler, pluginStore, instanceStore, callLogStore
}

func createTestPluginModel(id uint64, name string) *model.Plugin {
	p := &model.Plugin{
		Name:        name,
		DisplayName: name,
		Type:        PluginTypeCustom,
		Version:     "v1.0.0",
		Endpoint:    "localhost:9001",
		Protocol:    ProtocolGRPC,
		Status:      PluginStatusActive,
		Health: model.PluginHealth{
			Status: HealthStatusHealthy,
		},
		Capabilities: model.PluginCapabilities{
			StandardActions:     model.StringSlice{ActionCreate, ActionUpdate, ActionDelete},
			SupportedComponents: model.StringSlice{"mysql", "redis"},
		},
	}
	p.ID = id
	return p
}

func createTestInstanceModel(id uint64, pluginID uint64, instanceID string) *model.PluginInstance {
	inst := &model.PluginInstance{
		PluginID:   pluginID,
		InstanceID: instanceID,
		Endpoint:   "localhost:9001",
		Weight:     100,
		Status:     InstanceStatusActive,
		Health: model.PluginInstanceHealth{
			Status: HealthStatusHealthy,
		},
	}
	inst.ID = id
	return inst
}

// ===============================
// US1: 插件注册与发现测试
// ===============================

func TestHandler_RegisterPlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	// 设置 Mock 期望
	pluginStore.On("GetByName", ctx, "test-plugin").Return(nil, nil)
	pluginStore.On("Create", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	req := &pb.RegisterPluginRequest{
		Name:        "test-plugin",
		DisplayName: "Test Plugin",
		Type:        PluginTypeCustom,
		Version:     "v1.0.0",
		Endpoint:    "localhost:9001",
	}

	var rsp pb.RegisterPluginResponse
	err := handler.RegisterPlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Plugin)
	pluginStore.AssertExpectations(t)
}

func TestHandler_RegisterPlugin_AlreadyExists_Upsert(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	existingPlugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(existingPlugin, nil)
	pluginStore.On("Update", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	req := &pb.RegisterPluginRequest{
		Name:     "test-plugin",
		Type:     PluginTypeCustom,
		Version:  "v2.0.0",
		Endpoint: "localhost:9001",
	}

	var rsp pb.RegisterPluginResponse
	err := handler.RegisterPlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Plugin)
	pluginStore.AssertExpectations(t)
}

func TestHandler_RegisterPlugin_InvalidEndpoint(t *testing.T) {
	handler, _, _, _ := setupTestHandler(t)
	ctx := context.Background()

	req := &pb.RegisterPluginRequest{
		Name:     "test-plugin",
		Type:     PluginTypeCustom,
		Version:  "v1.0.0",
		Endpoint: "", // 空端点
	}

	var rsp pb.RegisterPluginResponse
	err := handler.RegisterPlugin(ctx, req, &rsp)

	assert.Error(t, err)
}

func TestHandler_GetPlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	req := &pb.GetPluginRequest{PluginId: "1"}
	var rsp pb.GetPluginResponse
	err := handler.GetPlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Plugin)
	assert.Equal(t, "test-plugin", rsp.Plugin.Name)
	pluginStore.AssertExpectations(t)
}

func TestHandler_GetPlugin_ByName(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	req := &pb.GetPluginRequest{PluginService: "test-plugin"}
	var rsp pb.GetPluginResponse
	err := handler.GetPlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Plugin)
	pluginStore.AssertExpectations(t)
}

func TestHandler_GetPlugin_NotFound(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	req := &pb.GetPluginRequest{PluginId: "999"}
	var rsp pb.GetPluginResponse
	err := handler.GetPlugin(ctx, req, &rsp)

	assert.Error(t, err)
	pluginStore.AssertExpectations(t)
}

func TestHandler_ListPlugins_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugins := []*model.Plugin{
		createTestPluginModel(1, "plugin-1"),
		createTestPluginModel(2, "plugin-2"),
	}
	pluginStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(plugins, int64(2), nil)

	req := &pb.ListPluginsRequest{Page: 1, PageSize: 10}
	var rsp pb.ListPluginsResponse
	err := handler.ListPlugins(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Plugins, 2)
	assert.Equal(t, int32(2), rsp.Total)
	pluginStore.AssertExpectations(t)
}

func TestHandler_DeregisterPlugin_Success(t *testing.T) {
	handler, pluginStore, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("DeleteByPlugin", ctx, uint64(1)).Return(nil)
	pluginStore.On("Delete", ctx, uint64(1)).Return(nil)

	req := &pb.DeregisterPluginRequest{PluginId: "1"}
	err := handler.DeregisterPlugin(ctx, req, nil)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestHandler_UpdatePlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("Update", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	req := &pb.UpdatePluginRequest{
		PluginId:    "1",
		DisplayName: "Updated Name",
		Description: "Updated Description",
	}
	var rsp pb.UpdatePluginResponse
	err := handler.UpdatePlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
}

// ===============================
// US6: 实例管理测试
// ===============================

func TestHandler_RegisterInstance_Success(t *testing.T) {
	handler, pluginStore, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(nil, nil)
	instanceStore.On("Create", ctx, mock.AnythingOfType("*model.PluginInstance")).Return(nil)

	req := &pb.RegisterInstanceRequest{
		PluginId:   "1",
		InstanceId: "inst-001",
		Endpoint:   "localhost:9002",
		Weight:     100,
	}
	var rsp pb.RegisterInstanceResponse
	err := handler.RegisterInstance(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.NotNil(t, rsp.Instance)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestHandler_DeregisterInstance_Success(t *testing.T) {
	handler, _, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("DeleteByInstanceID", ctx, "inst-001").Return(nil)

	req := &pb.DeregisterInstanceRequest{InstanceId: "inst-001"}
	err := handler.DeregisterInstance(ctx, req, nil)

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

func TestHandler_ListInstances_Success(t *testing.T) {
	handler, _, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	instances := []*model.PluginInstance{
		createTestInstanceModel(1, 1, "inst-001"),
		createTestInstanceModel(2, 1, "inst-002"),
	}
	instanceStore.On(
		"ListByPlugin",
		ctx,
		uint64(1),
		mock.AnythingOfType("*plugin.ListOptions"),
	).Return(instances, int64(2), nil)

	req := &pb.ListInstancesRequest{PluginId: "1"}
	var rsp pb.ListInstancesResponse
	err := handler.ListInstances(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Instances, 2)
	instanceStore.AssertExpectations(t)
}

func TestHandler_UpdateInstanceWeight_Success(t *testing.T) {
	handler, _, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateWeight", ctx, uint64(1), 200).Return(nil)

	req := &pb.UpdateInstanceWeightRequest{InstanceId: "inst-001", Weight: 200}
	var rsp pb.UpdateInstanceWeightResponse
	err := handler.UpdateInstanceWeight(ctx, req, &rsp)

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

func TestHandler_DrainInstance_Success(t *testing.T) {
	handler, _, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateStatus", ctx, uint64(1), InstanceStatusDraining).Return(nil)

	req := &pb.DrainInstanceRequest{InstanceId: "inst-001"}
	var rsp pb.DrainInstanceResponse
	err := handler.DrainInstance(ctx, req, &rsp)

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

// ===============================
// US7: 状态管理测试
// ===============================

func TestHandler_EnablePlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusDisabled
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusActive).Return(nil)

	req := &pb.EnablePluginRequest{PluginId: "1"}
	var rsp pb.EnablePluginResponse
	err := handler.EnablePlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
}

func TestHandler_DisablePlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusDisabled).Return(nil)

	req := &pb.DisablePluginRequest{PluginId: "1"}
	var rsp pb.DisablePluginResponse
	err := handler.DisablePlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
}

func TestHandler_DeprecatePlugin_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusDeprecated).Return(nil)

	req := &pb.DeprecatePluginRequest{PluginId: "1"}
	var rsp pb.DeprecatePluginResponse
	err := handler.DeprecatePlugin(ctx, req, &rsp)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
}

// ===============================
// US2: 心跳测试
// ===============================

func TestHandler_Heartbeat_Success(t *testing.T) {
	handler, _, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateHeartbeat", ctx, uint64(1)).Return(nil)

	req := &pb.HeartbeatRequest{InstanceId: "inst-001"}
	var rsp pb.HeartbeatResponse
	err := handler.Heartbeat(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.True(t, rsp.Accepted)
	instanceStore.AssertExpectations(t)
}

func TestHandler_CheckHealth_Success(t *testing.T) {
	handler, pluginStore, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	instances := []*model.PluginInstance{
		createTestInstanceModel(1, 1, "inst-001"),
		createTestInstanceModel(2, 1, "inst-002"),
	}
	instanceStore.On("ListActive", ctx, uint64(1)).Return(instances, nil)

	req := &pb.CheckHealthRequest{PluginId: "1"}
	var rsp pb.CheckHealthResponse
	err := handler.CheckHealth(ctx, req, &rsp)

	assert.NoError(t, err)
	// pluginStore.Get 可能不被调用，取决于实现
	instanceStore.AssertExpectations(t)
}

// ===============================
// US3: ExecuteAction 测试
// ===============================

func TestHandler_ExecuteAction_Success(t *testing.T) {
	// 由于 ExecuteAction 会尝试建立 gRPC 连接，跳过此测试
	// 实际场景需要使用 Mock gRPC 服务器
	t.Skip("需要 Mock gRPC 服务器")
}

func TestHandler_ExecuteAction_PluginDisabled(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusDisabled
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	req := &pb.ExecuteActionRequest{
		PluginService: "test-plugin",
		Action:        ActionCreate,
	}
	var rsp pb.ExecuteActionResponse
	err := handler.ExecuteAction(ctx, req, &rsp)

	assert.Error(t, err)
	pluginStore.AssertExpectations(t)
}

func TestHandler_ExecuteAction_NoHealthyInstance(t *testing.T) {
	handler, pluginStore, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{}, nil)

	req := &pb.ExecuteActionRequest{
		PluginService: "test-plugin",
		Action:        ActionCreate,
	}
	var rsp pb.ExecuteActionResponse
	err := handler.ExecuteAction(ctx, req, &rsp)

	assert.Error(t, err)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

// ===============================
// US8: 调用日志测试
// ===============================

func TestHandler_ListCallLogs_Success(t *testing.T) {
	handler, _, _, callLogStore := setupTestHandler(t)
	ctx := context.Background()

	logs := []*model.PluginCallLog{
		{PluginID: 1, PluginService: "test-plugin", Action: ActionCreate, Status: CallStatusSuccess},
		{PluginID: 1, PluginService: "test-plugin", Action: ActionUpdate, Status: CallStatusSuccess},
	}
	callLogStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(logs, int64(2), nil)

	req := &pb.ListCallLogsRequest{PluginId: "1", Page: 1, PageSize: 10}
	var rsp pb.ListCallLogsResponse
	err := handler.ListCallLogs(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Logs, 2)
	callLogStore.AssertExpectations(t)
}

func TestHandler_GetCallStatistics_Success(t *testing.T) {
	handler, _, _, callLogStore := setupTestHandler(t)
	ctx := context.Background()

	stats := &pluginstore.CallStatistics{
		TotalCalls:   100,
		SuccessCalls: 90,
		FailedCalls:  10,
		AvgDuration:  50,
		MaxDuration:  200,
		MinDuration:  10,
	}
	callLogStore.On(
		"GetStatistics",
		ctx,
		uint64(1),
		mock.AnythingOfType("time.Time"),
		mock.AnythingOfType("time.Time"),
	).Return(stats, nil)

	req := &pb.GetCallStatisticsRequest{PluginId: "1"}
	var rsp pb.GetCallStatisticsResponse
	err := handler.GetCallStatistics(ctx, req, &rsp)

	require.NoError(t, err)
	assert.Equal(t, int64(100), rsp.TotalCalls)
	assert.Equal(t, int64(90), rsp.SuccessCalls)
	assert.Equal(t, int64(10), rsp.FailedCalls)
	callLogStore.AssertExpectations(t)
}

// ===============================
// 更多 Handler 测试
// ===============================

func TestHandler_GetPluginCapabilities_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Capabilities.StandardActions = []string{"create", "update", "delete"}
	plugin.Capabilities.SupportedComponents = []string{"deployment", "service"}
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	req := &pb.GetPluginCapabilitiesRequest{PluginId: "1"}
	var rsp pb.GetPluginCapabilitiesResponse
	err := handler.GetPluginCapabilities(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Capabilities.StandardActions, 3)
	assert.Len(t, rsp.Capabilities.SupportedComponents, 2)
	pluginStore.AssertExpectations(t)
}

func TestHandler_FindPluginsForComponent_Success(t *testing.T) {
	handler, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()

	plugins := []*model.Plugin{
		createTestPluginModel(1, "plugin-1"),
	}
	pluginStore.On("ListByComponentType", ctx, "deployment").Return(plugins, nil)

	req := &pb.FindPluginsForComponentRequest{ComponentType: "deployment"}
	var rsp pb.FindPluginsForComponentResponse
	err := handler.FindPluginsForComponent(ctx, req, &rsp)

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
}

func TestHandler_BatchCheckHealth_Success(t *testing.T) {
	handler, pluginStore, instanceStore, _ := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("CountByPlugin", ctx, uint64(1)).Return(int64(3), nil)
	instanceStore.On("CountActiveByPlugin", ctx, uint64(1)).Return(int64(2), nil)

	req := &pb.BatchCheckHealthRequest{PluginIds: []string{"1"}}
	var rsp pb.BatchCheckHealthResponse
	err := handler.BatchCheckHealth(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Len(t, rsp.Results, 1)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestHandler_ExecuteCustomAction_Success(t *testing.T) {
	handler, pluginStore, instanceStore, callLogStore := setupTestHandler(t)
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	instance := createTestInstanceModel(1, 1, "inst-001")

	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{instance}, nil)
	callLogStore.On("Create", ctx, mock.AnythingOfType("*model.PluginCallLog")).Return(nil)

	req := &pb.ExecuteCustomActionRequest{
		PluginService: "test-plugin",
		ActionName:    "scale",
		ComponentId:   "comp-001",
		ComponentType: "deployment",
	}
	var rsp pb.ExecuteCustomActionResponse
	err := handler.ExecuteCustomAction(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.True(t, rsp.Success)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
	callLogStore.AssertExpectations(t)
}

func TestHandler_BatchExecuteAction_Success(t *testing.T) {
	handler, _, _, _ := setupTestHandler(t)
	ctx := context.Background()

	// 空列表执行
	req := &pb.BatchExecuteActionRequest{
		Action: "create",
		Items:  []*pb.ComponentActionItem{},
	}
	var rsp pb.BatchExecuteActionResponse
	err := handler.BatchExecuteAction(ctx, req, &rsp)

	assert.NoError(t, err)
	assert.Equal(t, int32(0), rsp.Total)
}

func TestNewHandler_Defaults(t *testing.T) {
	h := NewHandler()
	require.NotNil(t, h)
	require.NotNil(t, h.svc)
	require.NotNil(t, h.logger)
}

func TestNewHandler_WithLogger(t *testing.T) {
	log := zap.NewNop()
	h := NewHandler(WithLogger(log))
	require.True(t, h.logger == log)
}

func TestNewHandlerWithStores_NilLoggerUsesNop(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)
	h := NewHandlerWithStores(pluginStore, instanceStore, callLogStore, nil)
	require.NotNil(t, h.logger)
}

func TestHandler_SetMetrics(t *testing.T) {
	h, _, _, _ := setupTestHandler(t)
	m := newTestMetrics()
	h.SetMetrics(m)
	require.Equal(t, m, h.metrics)
	require.Equal(t, m, h.svc.metrics)
}

func TestHandler_UpdatePluginMetrics_NoMetrics(t *testing.T) {
	h, _, _, _ := setupTestHandler(t)
	err := h.UpdatePluginMetrics(context.Background())
	assert.NoError(t, err)
}

func TestHandler_UpdatePluginMetrics_WithStores(t *testing.T) {
	h, pluginStore, _, _ := setupTestHandler(t)
	ctx := context.Background()
	m := newTestMetrics()
	h.SetMetrics(m)

	pluginStore.On("CountByStatus", ctx, PluginStatusActive).Return(int64(2), nil)
	pluginStore.On("CountByStatus", ctx, PluginStatusDisabled).Return(int64(1), nil)
	pluginStore.On("CountByStatus", ctx, PluginStatusDeprecated).Return(int64(0), nil)
	pluginStore.On("CountByHealthStatus", ctx, HealthStatusHealthy).Return(int64(5), nil)
	pluginStore.On("CountByHealthStatus", ctx, HealthStatusUnhealthy).Return(int64(1), nil)

	err := h.UpdatePluginMetrics(ctx)
	require.NoError(t, err)
	pluginStore.AssertExpectations(t)
}
