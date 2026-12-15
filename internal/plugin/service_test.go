// Package plugin provides package functionality.
package plugin

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	hookexecutor "github.com/Tencent/bk-env-governance/internal/hook/executor"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
)

// ===============================
// Service 测试
// ===============================

func TestNewService(t *testing.T) {
	svc := NewService()
	assert.NotNil(t, svc)
	assert.False(t, svc.hasStores())
}

func TestNewServiceWithStores(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)
	logger := zap.NewNop()

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, logger)

	assert.NotNil(t, svc)
	assert.True(t, svc.hasStores())
}

func TestExecuteAction_LifecycleHook_RoutesToHookExecutor(t *testing.T) {
	tplRegistry := hooktemplate.NewRegistry()
	if err := hooktemplate.RegisterBuiltins(tplRegistry); err != nil {
		t.Fatal(err)
	}
	implRegistry := hookexecutor.NewRegistry()
	impl := &captureHookImplementation{name: "builtin-http", output: map[string]any{"ok": true}}
	implRegistry.Register(impl)
	logStore := &fakeHookExecutionStore{}

	svc := NewService()
	svc.SetHookRuntime(hookexecutor.New(tplRegistry, implRegistry), logStore)

	cfg, err := structpb.NewStruct(map[string]any{
		"input": map[string]any{
			"url":    "https://example.com/hook",
			"method": "POST",
			"body":   map[string]any{"hello": "world"},
		},
		"context": map[string]any{
			"componentName": "MySQL",
			"environmentId": float64(1001),
			"name":          "hk-http",
			"hookEvent":     model.HookEventAfterCreate,
			"templateRef":   "http-hook",
			"required":      true,
			"stepKey":       "create#after#hk-http",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := svc.ExecuteAction(context.Background(), &pb.ExecuteActionRequest{
		Action:        "execute",
		PluginService: "lifecycle-hook",
		ComponentId:   "comp-1",
		ComponentType: "mysql",
		Config:        cfg,
		TaskId:        "task-1",
	})

	assert.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, map[string]any{"hello": "world"}, impl.input["body"])
	assert.Equal(t, true, resp.Output.AsMap()["ok"])
	if assert.Len(t, logStore.logs, 1) {
		assert.Equal(t, model.HookStatusExecuted, logStore.logs[0].Status)
		assert.Equal(t, "comp-1", logStore.logs[0].ComponentID)
		assert.Equal(t, "hk-http", logStore.logs[0].HookName)
	}
}

type captureHookImplementation struct {
	name   string
	input  map[string]any
	output map[string]any
}

func (i *captureHookImplementation) Name() string          { return i.name }
func (i *captureHookImplementation) ComponentType() string { return "" }
func (i *captureHookImplementation) Execute(_ hookexecutor.HookCtx, input map[string]any) (map[string]any, error) {
	i.input = input
	return i.output, nil
}

type fakeHookExecutionStore struct {
	logs []*model.HookExecutionLog
}

func (s *fakeHookExecutionStore) Create(_ context.Context, log *model.HookExecutionLog) error {
	cp := *log
	cp.ID = uint64(len(s.logs) + 1)
	log.ID = cp.ID
	s.logs = append(s.logs, &cp)
	return nil
}

func (s *fakeHookExecutionStore) UpdateStatus(_ context.Context, id uint64, upd hookexecution.StatusUpdate) error {
	for _, log := range s.logs {
		if log.ID != id {
			continue
		}
		log.Status = upd.Status
		log.StatusMessage = upd.StatusMessage
		log.OutputValues = upd.OutputValues
		log.StartedAt = upd.StartedAt
		log.EndedAt = upd.EndedAt
		return nil
	}
	return nil
}

func (s *fakeHookExecutionStore) LatestByComponent(context.Context, string) (*model.HookExecutionLog, error) {
	return nil, nil
}

func (s *fakeHookExecutionStore) LatestByHookNames(context.Context, string, []string) (map[string]*model.HookExecutionLog, error) {
	return map[string]*model.HookExecutionLog{}, nil
}

func (s *fakeHookExecutionStore) ListByEnvironment(context.Context, uint64, *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	return nil, 0, nil
}

func (s *fakeHookExecutionStore) ListByComponent(context.Context, string, *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	return nil, 0, nil
}

func TestService_RegisterPlugin_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_RegisterPlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("GetByName", ctx, "test-plugin").Return(nil, nil)
	pluginStore.On("Create", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:        "test-plugin",
		DisplayName: "Test Plugin",
		Description: "A test plugin",
		Type:        "custom",
		Version:     "1.0.0",
		Endpoint:    "localhost:50051",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterPlugin_AlreadyExists_Upsert(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	existingPlugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(existingPlugin, nil)
	pluginStore.On("Update", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:        "test-plugin",
		DisplayName: "Updated Plugin",
		Description: "Updated description",
		Type:        "custom",
		Version:     "2.0.0",
		Endpoint:    "localhost:50051",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "1", resp.Plugin.Id)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterPlugin_InvalidEndpoint(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:     "test-plugin",
		Endpoint: "invalid-no-port",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_GetPlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	resp, err := svc.GetPlugin(ctx, &pb.GetPluginRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "test-plugin", resp.Plugin.Name)
	pluginStore.AssertExpectations(t)
}

func TestService_GetPlugin_ByName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.GetPlugin(ctx, &pb.GetPluginRequest{
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_GetPlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.GetPlugin(ctx, &pb.GetPluginRequest{
		PluginId: "999",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ListPlugins_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugins := []*model.Plugin{
		createTestPluginModel(1, "plugin-1"),
		createTestPluginModel(2, "plugin-2"),
	}
	pluginStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(plugins, int64(2), nil)

	resp, err := svc.ListPlugins(ctx, &pb.ListPluginsRequest{
		Page:     1,
		PageSize: 20,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Plugins, 2)
	pluginStore.AssertExpectations(t)
}

func TestService_DeregisterPlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("DeleteByPlugin", ctx, uint64(1)).Return(nil)
	pluginStore.On("Delete", ctx, uint64(1)).Return(nil)

	err := svc.DeregisterPlugin(ctx, &pb.DeregisterPluginRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_UpdatePlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("Update", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	resp, err := svc.UpdatePlugin(ctx, &pb.UpdatePluginRequest{
		PluginId:    "1",
		DisplayName: "Updated Name",
		Description: "Updated description",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_EnablePlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusDisabled
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusActive).Return(nil)

	resp, err := svc.EnablePlugin(ctx, &pb.EnablePluginRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, PluginStatusActive, resp.Plugin.Status)
	pluginStore.AssertExpectations(t)
}

func TestService_DisablePlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusDisabled).Return(nil)

	resp, err := svc.DisablePlugin(ctx, &pb.DisablePluginRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_DeprecatePlugin_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("UpdateStatus", ctx, uint64(1), PluginStatusDeprecated).Return(nil)

	resp, err := svc.DeprecatePlugin(ctx, &pb.DeprecatePluginRequest{
		PluginId:           "1",
		SuccessorPluginId:  "2",
		DeprecationMessage: "Use plugin-2 instead",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterInstance_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(nil, nil)
	instanceStore.On("Create", ctx, mock.AnythingOfType("*model.PluginInstance")).Return(nil)

	resp, err := svc.RegisterInstance(ctx, &pb.RegisterInstanceRequest{
		PluginId:   "1",
		InstanceId: "inst-001",
		Endpoint:   "localhost:50052",
		Weight:     100,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_DeregisterInstance_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("DeleteByInstanceID", ctx, "inst-001").Return(nil)

	err := svc.DeregisterInstance(ctx, &pb.DeregisterInstanceRequest{
		InstanceId: "inst-001",
	})

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

func TestService_ListInstances_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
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

	resp, err := svc.ListInstances(ctx, &pb.ListInstancesRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Instances, 2)
	instanceStore.AssertExpectations(t)
}

func TestService_Heartbeat_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateHeartbeat", ctx, uint64(1)).Return(nil)

	resp, err := svc.Heartbeat(ctx, &pb.HeartbeatRequest{
		InstanceId: "inst-001",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Accepted)
	instanceStore.AssertExpectations(t)
}

func TestService_CheckHealth_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instances := []*model.PluginInstance{
		createTestInstanceModel(1, 1, "inst-001"),
	}
	instanceStore.On("ListActive", ctx, uint64(1)).Return(instances, nil)

	resp, err := svc.CheckHealth(ctx, &pb.CheckHealthRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	instanceStore.AssertExpectations(t)
}

func TestService_ListCallLogs_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	logs := []*model.PluginCallLog{
		{
			BaseModel:     model.BaseModel{ID: 1},
			PluginID:      1,
			PluginService: "test-plugin",
			Action:        "create",
			Status:        CallStatusSuccess,
		},
	}
	callLogStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(logs, int64(1), nil)

	resp, err := svc.ListCallLogs(ctx, &pb.ListCallLogsRequest{
		Page:     1,
		PageSize: 20,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Logs, 1)
	callLogStore.AssertExpectations(t)
}

func TestService_GetCallStatistics_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	stats := &pluginstore.CallStatistics{
		TotalCalls:   100,
		SuccessCalls: 95,
		FailedCalls:  5,
		AvgDuration:  50.5,
	}
	callLogStore.On(
		"GetStatistics",
		ctx,
		uint64(1),
		mock.AnythingOfType("time.Time"),
		mock.AnythingOfType("time.Time"),
	).Return(stats, nil)

	resp, err := svc.GetCallStatistics(ctx, &pb.GetCallStatisticsRequest{
		PluginId:  "1",
		StartTime: timestamppb.New(time.Now().Add(-24 * time.Hour)),
		EndTime:   timestamppb.Now(),
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(100), resp.TotalCalls)
	assert.Equal(t, int64(95), resp.SuccessCalls)
	callLogStore.AssertExpectations(t)
}

func TestService_ExecuteAction_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "create",
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestService_ExecuteAction_PluginDisabled(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusDisabled
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "create",
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ExecuteAction_ActionNotSupported(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	plugin.Capabilities.StandardActions = []string{"create", "update"}
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "delete", // 不支持的 action
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ExecuteCustomAction_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName:    "custom-action",
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestService_BatchExecuteAction_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.BatchExecuteAction(ctx, &pb.BatchExecuteActionRequest{
		Action: "create",
		Items:  []*pb.ComponentActionItem{},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetPluginCapabilities_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Capabilities.StandardActions = []string{"create", "update", "delete"}
	plugin.Capabilities.SupportedComponents = []string{"deployment", "service"}
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	resp, err := svc.GetPluginCapabilities(ctx, &pb.GetPluginCapabilitiesRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Capabilities.StandardActions, 3)
	pluginStore.AssertExpectations(t)
}

func TestService_FindPluginsForComponent_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Capabilities.StandardActions = []string{"create"}
	plugins := []*model.Plugin{plugin}
	pluginStore.On("ListByComponentType", ctx, "deployment").Return(plugins, nil)

	resp, err := svc.FindPluginsForComponent(ctx, &pb.FindPluginsForComponentRequest{
		ComponentType: "deployment",
		Action:        "create",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

// ===============================
// 辅助函数测试
// ===============================

func TestIsValidEndpoint(t *testing.T) {
	tests := []struct {
		endpoint string
		valid    bool
	}{
		{"localhost:8080", true},
		{"192.168.1.1:50051", true},
		{"http://localhost:8080", true},
		{"https://api.example.com:443", true},
		{"grpc://service:9090", true},
		{"invalid", false},
		{"localhost", false},
		{"localhost:abc", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.endpoint, func(t *testing.T) {
			result := isValidEndpoint(tt.endpoint)
			assert.Equal(t, tt.valid, result, "endpoint: %s", tt.endpoint)
		})
	}
}

func TestPluginModelToPB(t *testing.T) {
	// nil 应该返回 nil
	assert.Nil(t, pluginModelToPB(nil))

	// 正常转换
	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Health.Status = HealthStatusHealthy
	now := time.Now()
	plugin.Health.LastCheckAt = &now
	plugin.Health.LastHeartbeatAt = &now

	pb := pluginModelToPB(plugin)
	assert.NotNil(t, pb)
	assert.Equal(t, "1", pb.Id)
	assert.Equal(t, "test-plugin", pb.Name)
}

func TestInstanceModelToPB(t *testing.T) {
	// nil 应该返回 nil
	assert.Nil(t, instanceModelToPB(nil))

	// 正常转换
	instance := createTestInstanceModel(1, 1, "inst-001")
	now := time.Now()
	instance.Health.LastHeartbeatAt = &now

	pb := instanceModelToPB(instance)
	assert.NotNil(t, pb)
	assert.Equal(t, "1", pb.Id)
	assert.Equal(t, "inst-001", pb.InstanceId)
}

func TestCallLogModelToPB(t *testing.T) {
	// nil 应该返回 nil
	assert.Nil(t, callLogModelToPB(nil))

	// 正常转换
	log := &model.PluginCallLog{
		BaseModel:     model.BaseModel{ID: 1},
		PluginID:      1,
		PluginService: "test-plugin",
		Action:        "create",
		Status:        CallStatusSuccess,
	}

	pb := callLogModelToPB(log)
	assert.NotNil(t, pb)
	assert.Equal(t, "1", pb.Id)
	assert.Equal(t, "create", pb.Action)
}

func TestService_GenerateRequestID(t *testing.T) {
	id1 := generateRequestID()
	id2 := generateRequestID()

	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	// 因为包含纳秒时间戳，两个 ID 应该不同
	// 但在极快的连续调用中可能相同，所以我们只检查非空
}

func TestSupportsAction(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())

	plugin := &model.Plugin{
		Capabilities: model.PluginCapabilities{
			StandardActions: []string{"create", "update", "delete"},
		},
	}

	assert.True(t, svc.supportsAction(plugin, "create"))
	assert.True(t, svc.supportsAction(plugin, "update"))
	assert.True(t, svc.supportsAction(plugin, "delete"))
	assert.False(t, svc.supportsAction(plugin, "scale"))
	assert.False(t, svc.supportsAction(plugin, ""))
}

func TestGetPluginCategoryByType(t *testing.T) {
	// 测试云平台类型
	assert.Equal(t, PluginCategoryCloud, GetPluginCategoryByType(PluginTypeAliyun))
	assert.Equal(t, PluginCategoryCloud, GetPluginCategoryByType(PluginTypeTencentCloud))
	assert.Equal(t, PluginCategoryCloud, GetPluginCategoryByType(PluginTypeAWS))
	assert.Equal(t, PluginCategoryCloud, GetPluginCategoryByType(PluginTypeHuawei))

	// 测试内部类型
	assert.Equal(t, PluginCategoryInternal, GetPluginCategoryByType(PluginTypeInternal))

	// 测试自定义类型
	assert.Equal(t, PluginCategoryCustom, GetPluginCategoryByType(PluginTypeCustom))

	// 测试未知类型（默认返回 custom）
	assert.Equal(t, PluginCategoryCustom, GetPluginCategoryByType("unknown"))
}

// ===============================
// 批量执行测试
// ===============================

func TestService_BatchExecuteAction_StopOnError(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	// 模拟第一个组件执行失败
	pluginStore.On("GetByName", ctx, "test-plugin").Return(nil, nil).Once()

	config, _ := structpb.NewStruct(map[string]interface{}{})
	resp, err := svc.BatchExecuteAction(ctx, &pb.BatchExecuteActionRequest{
		Action:      "create",
		StopOnError: true,
		Items: []*pb.ComponentActionItem{
			{
				PluginService: "test-plugin",
				ComponentId:   "comp-001",
				Config:        config,
			},
			{
				PluginService: "test-plugin",
				ComponentId:   "comp-002",
				Config:        config,
			},
		},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	// 因为 StopOnError=true，第一个失败后应该停止
	assert.Len(t, resp.Results, 1)
	assert.Equal(t, int32(1), resp.Failed)
}

// ===============================
// BatchCheckHealth 测试
// ===============================

func TestService_BatchCheckHealth_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.BatchCheckHealth(ctx, &pb.BatchCheckHealthRequest{
		PluginIds: []string{"1", "2"},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_BatchCheckHealth_ByPluginIds(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin1 := createTestPluginModel(1, "plugin-1")
	plugin2 := createTestPluginModel(2, "plugin-2")

	pluginStore.On("Get", ctx, uint64(1)).Return(plugin1, nil)
	pluginStore.On("Get", ctx, uint64(2)).Return(plugin2, nil)
	instanceStore.On("CountByPlugin", ctx, uint64(1)).Return(int64(3), nil)
	instanceStore.On("CountActiveByPlugin", ctx, uint64(1)).Return(int64(2), nil)
	instanceStore.On("CountByPlugin", ctx, uint64(2)).Return(int64(2), nil)
	instanceStore.On("CountActiveByPlugin", ctx, uint64(2)).Return(int64(2), nil)

	resp, err := svc.BatchCheckHealth(ctx, &pb.BatchCheckHealthRequest{
		PluginIds: []string{"1", "2"},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Results, 2)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_BatchCheckHealth_ByType(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugins := []*model.Plugin{
		createTestPluginModel(1, "plugin-1"),
		createTestPluginModel(2, "plugin-2"),
	}

	pluginStore.On("ListByType", ctx, "custom", mock.Anything).Return(plugins, int64(2), nil)
	instanceStore.On("CountByPlugin", ctx, uint64(1)).Return(int64(2), nil)
	instanceStore.On("CountActiveByPlugin", ctx, uint64(1)).Return(int64(1), nil)
	instanceStore.On("CountByPlugin", ctx, uint64(2)).Return(int64(1), nil)
	instanceStore.On("CountActiveByPlugin", ctx, uint64(2)).Return(int64(1), nil)

	resp, err := svc.BatchCheckHealth(ctx, &pb.BatchCheckHealthRequest{
		Type: "custom",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Results, 2)
	pluginStore.AssertExpectations(t)
}

// ===============================
// ExecuteCustomAction 更多测试
// ===============================

func TestService_ExecuteCustomAction_PluginNotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("GetByName", ctx, "not-exist").Return(nil, nil)

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName:    "custom-action",
		PluginService: "not-exist",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ExecuteCustomAction_PluginDisabled(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusDisabled
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName:    "custom-action",
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ExecuteCustomAction_NoHealthyInstance(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{}, nil)

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName:    "custom-action",
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_ExecuteCustomAction_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	instance := createTestInstanceModel(1, 1, "inst-001")

	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{instance}, nil)
	callLogStore.On("Create", ctx, mock.AnythingOfType("*model.PluginCallLog")).Return(nil)

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName:    "custom-action",
		PluginService: "test-plugin",
		ComponentId:   "comp-001",
		ComponentType: "deployment",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
	callLogStore.AssertExpectations(t)
}

// ===============================
// ExecuteAction 更多测试
// ===============================

func TestService_ExecuteAction_NoHealthyInstance(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	plugin.Capabilities.StandardActions = []string{"create"}
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{}, nil)

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "create",
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_ExecuteAction_CircuitOpen(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	// 创建带熔断管理器的服务
	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	// 触发熔断
	svc.circuitMgr = NewCircuitBreakerManager(&CircuitBreakerConfig{
		FailureThreshold: 1,
		SuccessThreshold: 1,
		OpenTimeout:      1 * time.Hour,
	})
	svc.circuitMgr.RecordFailure("test-plugin")

	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	plugin.Capabilities.StandardActions = []string{"create"}
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "create",
		PluginService: "test-plugin",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_ExecuteAction_WithConfigAndCredentials(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	// 禁用代理以测试主流程
	svc.proxy = nil

	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	plugin.Capabilities.StandardActions = []string{"create"}

	instance := createTestInstanceModel(1, 1, "inst-001")

	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{instance}, nil)
	callLogStore.On("Create", ctx, mock.AnythingOfType("*model.PluginCallLog")).Return(nil)

	config, _ := structpb.NewStruct(map[string]interface{}{
		"key1": "value1",
	})
	credentials, _ := structpb.NewStruct(map[string]interface{}{
		"access_key": "ak123",
		"secret_key": "sk456",
	})

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action:        "create",
		PluginService: "test-plugin",
		ComponentId:   "comp-001",
		Config:        config,
		Credentials:   credentials,
		Timeout:       30,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
	callLogStore.AssertExpectations(t)
}

// ===============================
// ListPlugins 更多测试
// ===============================

func TestService_ListPlugins_WithFilters(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugins := []*model.Plugin{
		createTestPluginModel(1, "plugin-1"),
	}
	pluginStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(plugins, int64(1), nil)

	resp, err := svc.ListPlugins(ctx, &pb.ListPluginsRequest{
		Page:         1,
		PageSize:     10,
		Type:         "custom",
		Status:       "active",
		HealthStatus: "healthy",
		SortBy:       "name",
		SortOrder:    "desc",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Plugins, 1)
	pluginStore.AssertExpectations(t)
}

// ===============================
// UpdatePlugin 更多测试
// ===============================

func TestService_UpdatePlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.UpdatePlugin(ctx, &pb.UpdatePluginRequest{
		PluginId:    "999",
		DisplayName: "Updated",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_UpdatePlugin_WithConfig(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	pluginStore.On("Update", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	resp, err := svc.UpdatePlugin(ctx, &pb.UpdatePluginRequest{
		PluginId:    "1",
		DisplayName: "Updated Name",
		Description: "Updated description",
		Endpoint:    "localhost:50052",
		Config: &pb.PluginConfig{
			Timeout:    60,
			RetryCount: 5,
			CircuitBreaker: &pb.CircuitBreakerConfig{
				Enabled:          true,
				FailureThreshold: 10,
				RecoveryTimeout:  120,
			},
		},
		Labels: map[string]string{
			"env": "prod",
		},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_UpdatePlugin_InvalidEndpoint(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	resp, err := svc.UpdatePlugin(ctx, &pb.UpdatePluginRequest{
		PluginId: "1",
		Endpoint: "invalid-endpoint",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

// ===============================
// CheckHealth 更多测试
// ===============================

func TestService_CheckHealth_ByPluginName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	instances := []*model.PluginInstance{
		createTestInstanceModel(1, 1, "inst-001"),
	}

	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("ListActive", ctx, uint64(1)).Return(instances, nil)

	resp, err := svc.CheckHealth(ctx, &pb.CheckHealthRequest{
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_CheckHealth_PluginNotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("GetByName", ctx, "not-exist").Return(nil, nil)

	resp, err := svc.CheckHealth(ctx, &pb.CheckHealthRequest{
		PluginService: "not-exist",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

// ===============================
// RegisterPlugin 更多测试
// ===============================

func TestService_RegisterPlugin_WithCapabilities(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("GetByName", ctx, "test-plugin").Return(nil, nil)
	pluginStore.On("Create", ctx, mock.AnythingOfType("*model.Plugin")).Return(nil)

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:        "test-plugin",
		DisplayName: "Test Plugin",
		Description: "A test plugin",
		Type:        PluginTypeCustom,
		Version:     "1.0.0",
		Endpoint:    "localhost:50051",
		Capabilities: &pb.PluginCapabilities{
			StandardActions:        []string{"create", "update", "delete"},
			SupportedComponents:    []string{"deployment", "service"},
			SupportedInstanceTypes: []string{"managed"},
		},
		Config: &pb.PluginConfig{
			Timeout:    60,
			RetryCount: 3,
			CircuitBreaker: &pb.CircuitBreakerConfig{
				Enabled:          true,
				FailureThreshold: 5,
				RecoveryTimeout:  60,
			},
		},
		Labels: map[string]string{
			"env":    "test",
			"region": "cn",
		},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Plugin)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterPlugin_EmptyName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:     "",
		Endpoint: "localhost:50051",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_RegisterPlugin_EmptyEndpoint(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:     "test-plugin",
		Endpoint: "",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

// ===============================
// 更多错误场景测试
// ===============================

func TestService_EnablePlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.EnablePlugin(ctx, &pb.EnablePluginRequest{
		PluginId: "999",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_DisablePlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.DisablePlugin(ctx, &pb.DisablePluginRequest{
		PluginId: "999",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_DeprecatePlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.DeprecatePlugin(ctx, &pb.DeprecatePluginRequest{
		PluginId: "999",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterInstance_PluginNotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.RegisterInstance(ctx, &pb.RegisterInstanceRequest{
		PluginId:   "999",
		InstanceId: "inst-001",
		Endpoint:   "localhost:50052",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterInstance_AlreadyExists_Upsert(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)

	existingInstance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(existingInstance, nil)
	instanceStore.On("Update", ctx, mock.AnythingOfType("*model.PluginInstance")).Return(nil)

	resp, err := svc.RegisterInstance(ctx, &pb.RegisterInstanceRequest{
		PluginId:   "1",
		InstanceId: "inst-001",
		Endpoint:   "localhost:50052",
		Weight:     200,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_DeregisterInstance_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instanceStore.On("GetByInstanceID", ctx, "not-exist").Return(nil, nil)

	err := svc.DeregisterInstance(ctx, &pb.DeregisterInstanceRequest{
		InstanceId: "not-exist",
	})

	assert.Error(t, err)
	instanceStore.AssertExpectations(t)
}

func TestService_UpdateInstanceWeight_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instanceStore.On("GetByInstanceID", ctx, "not-exist").Return(nil, nil)

	resp, err := svc.UpdateInstanceWeight(ctx, &pb.UpdateInstanceWeightRequest{
		InstanceId: "not-exist",
		Weight:     100,
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	instanceStore.AssertExpectations(t)
}

func TestService_DrainInstance_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instanceStore.On("GetByInstanceID", ctx, "not-exist").Return(nil, nil)

	resp, err := svc.DrainInstance(ctx, &pb.DrainInstanceRequest{
		InstanceId: "not-exist",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	instanceStore.AssertExpectations(t)
}

func TestService_Heartbeat_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	instanceStore.On("GetByInstanceID", ctx, "not-exist").Return(nil, nil)

	resp, err := svc.Heartbeat(ctx, &pb.HeartbeatRequest{
		InstanceId: "not-exist",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	instanceStore.AssertExpectations(t)
}

func TestService_GetPluginCapabilities_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("Get", ctx, uint64(999)).Return(nil, nil)

	resp, err := svc.GetPluginCapabilities(ctx, &pb.GetPluginCapabilitiesRequest{
		PluginId: "999",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_GetPluginCapabilities_NoIdOrName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.GetPluginCapabilities(ctx, &pb.GetPluginCapabilitiesRequest{})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_DeregisterPlugin_NoIdOrName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	err := svc.DeregisterPlugin(ctx, &pb.DeregisterPluginRequest{})

	assert.Error(t, err)
}

func TestService_GetPlugin_NoIdOrName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.GetPlugin(ctx, &pb.GetPluginRequest{})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_ExecuteAction_NoIdOrName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		Action: "create",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_ExecuteCustomAction_NoIdOrName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		ActionName: "custom",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_DeregisterPlugin_ByName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)
	instanceStore.On("DeleteByPlugin", ctx, uint64(1)).Return(nil)
	pluginStore.On("Delete", ctx, uint64(1)).Return(nil)

	err := svc.DeregisterPlugin(ctx, &pb.DeregisterPluginRequest{
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_DeregisterPlugin_NotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	pluginStore.On("GetByName", ctx, "not-exist").Return(nil, nil)

	err := svc.DeregisterPlugin(ctx, &pb.DeregisterPluginRequest{
		PluginService: "not-exist",
	})

	assert.Error(t, err)
	pluginStore.AssertExpectations(t)
}

func TestService_RegisterInstance_WithMetadata(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(nil, nil)
	instanceStore.On("Create", ctx, mock.AnythingOfType("*model.PluginInstance")).Return(nil)

	resp, err := svc.RegisterInstance(ctx, &pb.RegisterInstanceRequest{
		PluginId:   "1",
		InstanceId: "inst-001",
		Endpoint:   "localhost:50052",
		Weight:     0, // 测试默认权重
		Metadata: &pb.InstanceMetadata{
			Host: "host-01",
			Ip:   "10.0.0.1",
			Zone: "zone-a",
		},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_ExecuteAction_ById(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	svc.proxy = nil // 禁用代理

	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	plugin.Capabilities.StandardActions = []string{"create"}
	instance := createTestInstanceModel(1, 1, "inst-001")

	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{instance}, nil)
	callLogStore.On("Create", ctx, mock.AnythingOfType("*model.PluginCallLog")).Return(nil)

	resp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		PluginId: "1",
		Action:   "create",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestService_ExecuteCustomAction_ById(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	plugin.Status = PluginStatusActive
	instance := createTestInstanceModel(1, 1, "inst-001")

	pluginStore.On("Get", ctx, uint64(1)).Return(plugin, nil)
	instanceStore.On("ListAvailable", ctx, uint64(1)).Return([]*model.PluginInstance{instance}, nil)
	callLogStore.On("Create", ctx, mock.AnythingOfType("*model.PluginCallLog")).Return(nil)

	resp, err := svc.ExecuteCustomAction(ctx, &pb.ExecuteCustomActionRequest{
		PluginId:   "1",
		ActionName: "scale",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)
	pluginStore.AssertExpectations(t)
}

func TestService_GetPluginCapabilities_ByName(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	plugin := createTestPluginModel(1, "test-plugin")
	pluginStore.On("GetByName", ctx, "test-plugin").Return(plugin, nil)

	resp, err := svc.GetPluginCapabilities(ctx, &pb.GetPluginCapabilitiesRequest{
		PluginService: "test-plugin",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	pluginStore.AssertExpectations(t)
}

func TestService_FindPluginsForComponent_HealthyOnly(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	healthyPlugin := createTestPluginModel(1, "healthy-plugin")
	healthyPlugin.Health.Status = HealthStatusHealthy
	healthyPlugin.Capabilities.StandardActions = []string{"create"}

	unhealthyPlugin := createTestPluginModel(2, "unhealthy-plugin")
	unhealthyPlugin.Health.Status = HealthStatusUnhealthy

	plugins := []*model.Plugin{healthyPlugin, unhealthyPlugin}
	pluginStore.On("ListByComponentType", ctx, "deployment").Return(plugins, nil)

	resp, err := svc.FindPluginsForComponent(ctx, &pb.FindPluginsForComponentRequest{
		ComponentType: "deployment",
		Action:        "create",
		HealthyOnly:   true,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	// 只返回健康且支持 create action 的插件
	assert.Len(t, resp.Plugins, 1)
	assert.Equal(t, "healthy-plugin", resp.Plugins[0].Name)
	pluginStore.AssertExpectations(t)
}

func TestService_ListCallLogs_WithFilters(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)
	callLogStore := new(MockPluginCallLogStore)

	svc := NewServiceWithStores(pluginStore, instanceStore, callLogStore, zap.NewNop())
	ctx := context.Background()

	logs := []*model.PluginCallLog{
		{BaseModel: model.BaseModel{ID: 1}, PluginID: 1, Action: "create", Status: CallStatusSuccess},
	}
	callLogStore.On("List", ctx, mock.AnythingOfType("*plugin.ListOptions")).Return(logs, int64(1), nil)

	resp, err := svc.ListCallLogs(ctx, &pb.ListCallLogsRequest{
		PluginId:    "1",
		ComponentId: "comp-001",
		TaskId:      "task-001",
		Action:      "create",
		Status:      "success",
		Page:        0, // 测试默认值
		PageSize:    0, // 测试默认值
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Logs, 1)
	callLogStore.AssertExpectations(t)
}

func TestService_Heartbeat_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.Heartbeat(ctx, &pb.HeartbeatRequest{
		InstanceId: "inst-001",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Accepted)
}

func TestService_CheckHealth_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.CheckHealth(ctx, &pb.CheckHealthRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetPluginCapabilities_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.GetPluginCapabilities(ctx, &pb.GetPluginCapabilitiesRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_FindPluginsForComponent_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.FindPluginsForComponent(ctx, &pb.FindPluginsForComponentRequest{
		ComponentType: "deployment",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_ListCallLogs_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.ListCallLogs(ctx, &pb.ListCallLogsRequest{})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetCallStatistics_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	resp, err := svc.GetCallStatistics(ctx, &pb.GetCallStatisticsRequest{
		PluginId: "1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

// ===============================
// Schema 校验测试
// ===============================

func TestValidateInputSchema_EmptySchema(t *testing.T) {
	result := validateInputSchema(nil, map[string]interface{}{"foo": "bar"})
	assert.True(t, result.Valid)
	assert.Empty(t, result.Errors)
}

func TestValidateInputSchema_RequiredField_Missing(t *testing.T) {
	schema := map[string]interface{}{
		"required": []interface{}{"name", "value"},
		"properties": map[string]interface{}{
			"name":  map[string]interface{}{"type": "string"},
			"value": map[string]interface{}{"type": "number"},
		},
	}
	input := map[string]interface{}{
		"name": "test",
	}

	result := validateInputSchema(schema, input)
	assert.False(t, result.Valid)
	assert.Contains(t, result.Errors[0].Error(), "缺少必填字段")
}

func TestValidateInputSchema_RequiredField_Present(t *testing.T) {
	schema := map[string]interface{}{
		"required": []interface{}{"name"},
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
	}
	input := map[string]interface{}{
		"name": "test",
	}

	result := validateInputSchema(schema, input)
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_String(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
	}

	// 正确类型
	result := validateInputSchema(schema, map[string]interface{}{"name": "test"})
	assert.True(t, result.Valid)

	// 错误类型
	result = validateInputSchema(schema, map[string]interface{}{"name": 123})
	assert.False(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_Number(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"value": map[string]interface{}{"type": "number"},
		},
	}

	// float64
	result := validateInputSchema(schema, map[string]interface{}{"value": 3.14})
	assert.True(t, result.Valid)

	// int
	result = validateInputSchema(schema, map[string]interface{}{"value": 42})
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_Integer(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"count": map[string]interface{}{"type": "integer"},
		},
	}

	// 整数
	result := validateInputSchema(schema, map[string]interface{}{"count": 42})
	assert.True(t, result.Valid)

	// 浮点数整数值
	result = validateInputSchema(schema, map[string]interface{}{"count": 42.0})
	assert.True(t, result.Valid)

	// 浮点数非整数值
	result = validateInputSchema(schema, map[string]interface{}{"count": 3.14})
	assert.False(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_Boolean(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"enabled": map[string]interface{}{"type": "boolean"},
		},
	}

	result := validateInputSchema(schema, map[string]interface{}{"enabled": true})
	assert.True(t, result.Valid)

	result = validateInputSchema(schema, map[string]interface{}{"enabled": "true"})
	assert.False(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_Array(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"items": map[string]interface{}{"type": "array"},
		},
	}

	result := validateInputSchema(schema, map[string]interface{}{"items": []interface{}{"a", "b"}})
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_TypeValidation_Object(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"config": map[string]interface{}{"type": "object"},
		},
	}

	result := validateInputSchema(schema, map[string]interface{}{"config": map[string]interface{}{"key": "value"}})
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_UnknownField(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
		"additionalProperties": false,
	}

	result := validateInputSchema(schema, map[string]interface{}{"name": "test", "unknown": "field"})
	assert.False(t, result.Valid)
	assert.Contains(t, result.Errors[0].Error(), "未知字段")
}

func TestValidateFieldType_Null(t *testing.T) {
	assert.True(t, validateFieldType(nil, "null"))
	assert.False(t, validateFieldType("test", "null"))
}

func TestValidateFieldType_UnknownType(t *testing.T) {
	// 未知类型被拒绝（更安全的行为）
	assert.False(t, validateFieldType("anything", "unknown_type"))
}

// ===============================
// 调用日志清理测试
// ===============================

func TestDefaultCallLogCleanerConfig(t *testing.T) {
	config := DefaultCallLogCleanerConfig()
	assert.Equal(t, 7, config.RetentionDays)
	assert.Equal(t, 24*time.Hour, config.CleanInterval)
}

func TestNewCallLogCleaner(t *testing.T) {
	mockCallLogStore := &MockPluginCallLogStore{}
	cleaner := NewCallLogCleaner(nil, mockCallLogStore, nil)

	assert.NotNil(t, cleaner)
	assert.Equal(t, 7, cleaner.config.RetentionDays)
}

func TestCallLogCleaner_Stop(t *testing.T) {
	mockCallLogStore := &MockPluginCallLogStore{}
	cleaner := NewCallLogCleaner(nil, mockCallLogStore, nil)

	// 应该不会阻塞
	cleaner.Stop()
}

// ===============================
// 时间序列聚合测试
// ===============================

func TestTruncateTime_Minute(t *testing.T) {
	tm := time.Date(2024, 1, 15, 10, 30, 45, 123456789, time.UTC)
	result := truncateTime(tm, GranularityMinute)
	assert.Equal(t, time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC), result)
}

func TestTruncateTime_Hour(t *testing.T) {
	tm := time.Date(2024, 1, 15, 10, 30, 45, 123456789, time.UTC)
	result := truncateTime(tm, GranularityHour)
	assert.Equal(t, time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC), result)
}

func TestTruncateTime_Day(t *testing.T) {
	tm := time.Date(2024, 1, 15, 10, 30, 45, 123456789, time.UTC)
	result := truncateTime(tm, GranularityDay)
	assert.Equal(t, time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), result)
}

func TestTruncateTime_Unknown(t *testing.T) {
	tm := time.Date(2024, 1, 15, 10, 30, 45, 123456789, time.UTC)
	result := truncateTime(tm, "unknown")
	assert.Equal(t, tm, result)
}

func TestSortTimeSeriesPoints(t *testing.T) {
	points := []TimeSeriesPoint{
		{Timestamp: time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)},
		{Timestamp: time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)},
		{Timestamp: time.Date(2024, 1, 15, 11, 0, 0, 0, time.UTC)},
	}

	sortTimeSeriesPoints(points)

	assert.Equal(t, time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC), points[0].Timestamp)
	assert.Equal(t, time.Date(2024, 1, 15, 11, 0, 0, 0, time.UTC), points[1].Timestamp)
	assert.Equal(t, time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC), points[2].Timestamp)
}

func TestService_AggregateTimeSeries_NoStores(t *testing.T) {
	svc := NewService()
	ctx := context.Background()

	result, err := svc.AggregateTimeSeries(ctx, 1, time.Now(), time.Now(), GranularityHour)
	assert.NoError(t, err)
	assert.Nil(t, result)
}

// ===============================
// 更多字段类型校验测试
// ===============================

func TestValidateFieldType_Int32(t *testing.T) {
	assert.True(t, validateFieldType(int32(42), "number"))
	assert.True(t, validateFieldType(int64(42), "number"))
	assert.True(t, validateFieldType(float32(3.14), "number"))
}

func TestValidateFieldType_Int32Integer(t *testing.T) {
	assert.True(t, validateFieldType(int32(42), "integer"))
	assert.True(t, validateFieldType(int64(42), "integer"))
}

func TestValidateFieldType_StringArray(t *testing.T) {
	assert.True(t, validateFieldType([]string{"a", "b"}, "array"))
	assert.True(t, validateFieldType([]int{1, 2, 3}, "array"))
	assert.True(t, validateFieldType([]float64{1.1, 2.2}, "array"))
}

func TestValidateInputSchema_PropertyNotMap(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": "invalid_not_map", // 不是 map
		},
	}
	input := map[string]interface{}{
		"name": "test",
	}

	result := validateInputSchema(schema, input)
	// 应该跳过无效的属性定义
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_RequiredNotString(t *testing.T) {
	schema := map[string]interface{}{
		"required": []interface{}{123}, // 不是字符串
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
	}
	input := map[string]interface{}{
		"name": "test",
	}

	result := validateInputSchema(schema, input)
	// 应该跳过无效的 required 项
	assert.True(t, result.Valid)
}

func TestValidateInputSchema_AllowAdditionalProperties(t *testing.T) {
	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
		"additionalProperties": true, // 允许额外属性
	}

	result := validateInputSchema(schema, map[string]interface{}{"name": "test", "extra": "field"})
	assert.True(t, result.Valid)
}

// ===============================
// 时间序列粒度常量测试
// ===============================

func TestTimeSeriesGranularity_Constants(t *testing.T) {
	assert.Equal(t, TimeSeriesGranularity("minute"), GranularityMinute)
	assert.Equal(t, TimeSeriesGranularity("hour"), GranularityHour)
	assert.Equal(t, TimeSeriesGranularity("day"), GranularityDay)
}

// ===============================
// Schema 校验结果测试
// ===============================

func TestSchemaValidationResult_MultipleErrors(t *testing.T) {
	schema := map[string]interface{}{
		"required": []interface{}{"name", "value", "type"},
		"properties": map[string]interface{}{
			"name":  map[string]interface{}{"type": "string"},
			"value": map[string]interface{}{"type": "number"},
			"type":  map[string]interface{}{"type": "string"},
		},
	}
	input := map[string]interface{}{} // 缺少所有必填字段

	result := validateInputSchema(schema, input)
	assert.False(t, result.Valid)
	assert.Len(t, result.Errors, 3) // 应该有 3 个错误
}

func TestValidateInputSchema_ComplexScenario(t *testing.T) {
	schema := map[string]interface{}{
		"required": []interface{}{"name", "config"},
		"properties": map[string]interface{}{
			"name":   map[string]interface{}{"type": "string"},
			"config": map[string]interface{}{"type": "object"},
			"count":  map[string]interface{}{"type": "integer"},
			"tags":   map[string]interface{}{"type": "array"},
		},
		"additionalProperties": false,
	}

	// 完整有效输入
	input := map[string]interface{}{
		"name":   "test",
		"config": map[string]interface{}{"key": "value"},
		"count":  42,
		"tags":   []interface{}{"tag1", "tag2"},
	}

	result := validateInputSchema(schema, input)
	assert.True(t, result.Valid)
	assert.Empty(t, result.Errors)
}
