// Package platformplugin provides package functionality.
package platformplugin

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
)

// mockPluginManager 保留旧的测试配置结构（用于简化测试用例定义）
type mockPluginManager struct {
	createOutput   interface{}
	createErr      error
	getOutput      interface{}
	getErr         error
	updateOutput   interface{}
	updateErr      error
	deleteOutput   interface{}
	healthResult   *types.HealthCheckResult
	healthErr      error
	deleteErr      error
	onCreate       func(map[string]interface{})
	onCreateCtx    func(context.Context, map[string]interface{})
	onDelete       func(map[string]interface{})
	onEnrichConfig func(types.ActionType, map[string]interface{}, plugin.ActionContext)

	lastGetRawConfig         map[string]interface{}
	lastUpdateRawConfig      map[string]interface{}
	lastHealthCheckRawConfig map[string]interface{}
}

// mockPlugin 实现 plugin.Plugin 接口用于测试
type mockPlugin struct {
	*plugin.BasePlugin
	mockPluginManager
}

func newMockPlugin(ct types.ComponentType) *mockPlugin {
	tmpl := &plugin.TemplateDefinition{
		Name:          string(ct),
		ComponentType: string(ct),
		InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管" + string(ct),
				Description: "全生命周期管理",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      &plugin.ActionDefinitionV2{Action: "create"},
					Update:      &plugin.ActionDefinitionV2{Action: "update"},
					Delete:      &plugin.ActionDefinitionV2{Action: "delete"},
					HealthCheck: &plugin.ActionDefinitionV2{Action: "health_check"},
					Get:         &plugin.ActionDefinitionV2{Action: "get"},
				},
			},
		},
	}
	return &mockPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, ct, tmpl),
	}
}

func cloneRawConfig(rawConfig map[string]interface{}) map[string]interface{} {
	if rawConfig == nil {
		return nil
	}

	cloned := make(map[string]interface{}, len(rawConfig))
	for key, value := range rawConfig {
		cloned[key] = value
	}
	return cloned
}

// newMockPluginFromManager 从 mockPluginManager 配置创建 mockPlugin
func newMockPluginFromManager(ct types.ComponentType, mgr *mockPluginManager) *mockPlugin {
	p := newMockPlugin(ct)
	if mgr != nil {
		p.mockPluginManager = *mgr
	}
	return p
}

func (m *mockPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if m.onCreate != nil {
		m.onCreate(rawConfig)
	}
	if m.onCreateCtx != nil {
		m.onCreateCtx(ctx, rawConfig)
	}
	return m.createOutput, m.createErr
}

func (m *mockPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	m.lastGetRawConfig = cloneRawConfig(rawConfig)
	return m.getOutput, m.getErr
}

func (m *mockPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	m.lastUpdateRawConfig = cloneRawConfig(rawConfig)
	return m.updateOutput, m.updateErr
}

func (m *mockPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	m.lastHealthCheckRawConfig = cloneRawConfig(rawConfig)
	return m.healthResult, m.healthErr
}

func (m *mockPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if m.onDelete != nil {
		m.onDelete(rawConfig)
	}
	return m.deleteOutput, m.deleteErr
}

func (m *mockPlugin) EnrichConfig(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	if m.onEnrichConfig != nil {
		m.onEnrichConfig(action, config, actx)
	}
}

// newTestHandler 创建包含所有默认 mock 的测试 handler
func newTestHandler() *Handler {
	// 清空并重新注册 mock 插件
	plugin.Clear()
	plugin.Register(newMockPlugin(types.ComponentTypeCluster))
	plugin.Register(newMockPlugin(types.ComponentTypeNamespace))
	plugin.Register(newMockPlugin(types.ComponentTypeEtcd))
	plugin.Register(newMockPlugin(types.ComponentTypeMySQL))

	logger, _ := zap.NewDevelopment()
	return NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{
			Name:    "test-plugin",
			Type:    "platform",
			Version: "v1.0.0",
		},
	}, logger)
}

// newTestHandlerWithPlugin 创建指定组件类型使用特定 mock 的测试 handler
func newTestHandlerWithPlugin(componentType types.ComponentType, mgr *mockPluginManager) *Handler {
	handler, _ := newTestHandlerWithMockPlugin(componentType, mgr)
	return handler
}

// newTestHandlerWithMockPlugin 创建指定组件类型使用特定 mock 的测试 handler，并返回 mockPlugin 以便断言内部调用参数
func newTestHandlerWithMockPlugin(componentType types.ComponentType, mgr *mockPluginManager) (*Handler, *mockPlugin) {
	// 清空并注册指定的 mock 插件
	plugin.Clear()
	mock := newMockPluginFromManager(componentType, mgr)
	plugin.Register(mock)

	logger, _ := zap.NewDevelopment()
	return NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{
			Name:    "test-plugin",
			Type:    "platform",
			Version: "v1.0.0",
		},
	}, logger), mock
}

// ==================== 插件元信息测试 ====================

func TestHandler_Ping(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.Ping(context.Background(), &emptypb.Empty{})

	require.NoError(t, err)
	assert.True(t, resp.Healthy)
	assert.Contains(t, resp.Message, "healthy")
	assert.NotNil(t, resp.Timestamp)
}

func TestHandler_GetPluginInfo(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.GetPluginInfo(context.Background(), &emptypb.Empty{})

	require.NoError(t, err)
	assert.Equal(t, "test-plugin", resp.Name)
	assert.Equal(t, "platform", resp.Type)
	assert.Equal(t, "v1.0.0", resp.Version)
	assert.NotNil(t, resp.Capabilities)

	// 验证支持的组件类型
	assert.Contains(t, resp.Capabilities.SupportedComponents, "cluster")
	assert.Contains(t, resp.Capabilities.SupportedComponents, "namespace")
	assert.Contains(t, resp.Capabilities.SupportedComponents, "etcd")
	assert.Contains(t, resp.Capabilities.SupportedComponents, "mysql")

	// 验证支持的操作
	assert.Contains(t, resp.Capabilities.StandardActions, "create")
	assert.Contains(t, resp.Capabilities.StandardActions, "update")
	assert.Contains(t, resp.Capabilities.StandardActions, "delete")
	assert.Contains(t, resp.Capabilities.StandardActions, "get")
	assert.Contains(t, resp.Capabilities.StandardActions, "health_check")
}

// ==================== Create 测试 ====================

func TestHandler_Create_Namespace_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: &types.NamespaceOutput{
			Name: "test-namespace",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
}

func TestHandler_Create_Etcd_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeEtcd, &mockPluginManager{
		createOutput: &types.EtcdOutput{
			Name:          "test-etcd",
			Namespace:     "default",
			ServiceName:   "test-etcd",
			ClientPort:    2379,
			ReadyReplicas: 3,
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "test-etcd",
		"image":          "quay.io/coreos/etcd:v3.6.0",
		"replicas":       3,
		"storage_size":   "1Gi",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-002",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

func TestHandler_Create_MySQL_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeMySQL, &mockPluginManager{
		createOutput: &types.MySQLOutput{
			Name:      "test-mysql",
			Namespace: "default",
			Status: types.UnifiedStatus{
				Ready: false,
				Phase: "initializing",
			},
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "test-mysql",
		"storage_size":   "10Gi",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-003",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

func TestHandler_Create_Cluster_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		createOutput: &types.ClusterOutput{
			ClusterID:   "BCS-K8S-12345",
			ClusterName: "test-cluster",
			Provider:    "tke",
			Region:      "ap-guangzhou",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "running",
			},
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-12345",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-cluster-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)

	output := resp.Output.AsMap()
	assert.Equal(t, "BCS-K8S-12345", output["cluster_id"])
	assert.Equal(t, "test-cluster", output["cluster_name"])
	// Status 现在是 UnifiedStatus 结构
	statusMap, ok := output["status"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "running", statusMap["phase"])
	assert.Equal(t, true, statusMap["ready"])
}

func TestHandler_Create_UnsupportedType(t *testing.T) {
	handler := newTestHandler()

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "unsupported",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-004",
		Config:      config,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
}

func TestHandler_Create_MissingConfig(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-005",
		Config:      nil,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
}

func TestHandler_Create_MissingComponentType(t *testing.T) {
	handler := newTestHandler()

	config, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-006",
		Config:      config,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
}

// ==================== Update 测试 ====================

func TestHandler_Update_Etcd_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeEtcd, &mockPluginManager{
		updateOutput: &types.EtcdOutput{
			Name:          "test-etcd",
			Namespace:     "default",
			ServiceName:   "test-etcd",
			ClientPort:    2379,
			ReadyReplicas: 5,
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "test-etcd",
		"replicas":       5,
		"storage_size":   "2Gi",
	})

	resp, err := handler.Update(context.Background(), &pb.UpdateComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

func TestHandler_Update_Namespace_NotSupported(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		updateErr: types.ErrOperationNotSupported("namespace", "update"),
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Update(context.Background(), &pb.UpdateComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeOperationNotSupported, resp.ErrorCode)
}

// ==================== Delete 测试 ====================

func TestHandler_Delete_Namespace_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		deleteErr: nil,
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Delete(context.Background(), &pb.DeleteComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

func TestHandler_Delete_WithError(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		deleteErr: types.ErrInternal(assert.AnError),
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Delete(context.Background(), &pb.DeleteComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeInternalError, resp.ErrorCode)
}

func TestHandler_ExecuteAction_Delete_WithErrorAndOutput(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		deleteOutput: map[string]interface{}{
			"delete_ticket_id": "ticket-delete-err",
		},
		deleteErr: types.ErrInternal(assert.AnError),
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "delete",
		ComponentId: "comp-001",
		InputParams: inputParams,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeInternalError, resp.ErrorCode)
	require.NotNil(t, resp.Output)
	assert.Equal(t, "ticket-delete-err", resp.Output.Fields["delete_ticket_id"].GetStringValue())
}

func TestHandler_Delete_Cluster_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		deleteErr: nil,
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-12345",
	})

	resp, err := handler.Delete(context.Background(), &pb.DeleteComponentRequest{
		ComponentId: "comp-cluster-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

func TestHandler_ExecuteAction_Delete_UsesLastEditedOperatorInsteadOfCreatedBy(t *testing.T) {
	var seenOperator string
	handler := newTestHandlerWithPlugin(types.ComponentTypeUDNS, &mockPluginManager{
		onEnrichConfig: func(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
			if action == types.ActionDelete {
				plugin.InjectStringIfEmpty(config, "operator", actx.Operator)
			}
		},
		onDelete: func(rawConfig map[string]interface{}) {
			operator, _ := rawConfig["operator"].(string)
			seenOperator = operator
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "udns",
		"base_domain":    "example.com",
		"sub_domain":     "api",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "delete",
		ComponentId: "comp-udns-001",
		InputParams: inputParams,
		Context: map[string]string{
			"created_by":        "creator",
			"last_edited_by":    "deleter",
			"operator_username": "deleter",
		},
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "deleter", seenOperator)
}

// ==================== HealthCheck 测试 ====================

func TestHandler_HealthCheck_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		healthResult: &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "Namespace is active",
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.HealthCheck(context.Background(), &pb.HealthCheckComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Healthy)
	assert.Equal(t, "healthy", resp.Status)
}

func TestHandler_HealthCheck_Cluster_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		healthResult: &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "cluster is reachable and healthy",
			Details: map[string]string{
				"cluster_id":  "BCS-K8S-12345",
				"k8s_version": "v1.26.0",
			},
		},
	})

	config, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-12345",
	})

	resp, err := handler.HealthCheck(context.Background(), &pb.HealthCheckComponentRequest{
		ComponentId: "comp-cluster-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Healthy)
	assert.Equal(t, "healthy", resp.Status)
	assert.Contains(t, resp.Message, "reachable")
	assert.NotNil(t, resp.Details)
}

// ==================== Get 测试 ====================

func TestHandler_Get_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		getOutput: &types.NamespaceOutput{
			Name: "test-namespace",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	creds, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Get(context.Background(), &pb.GetComponentRequest{
		ComponentId: "comp-001",
		Credentials: creds,
	})

	require.NoError(t, err)
	assert.True(t, resp.Found)
	assert.NotNil(t, resp.Component)
}

func TestHandler_Get_NotFound(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		getErr: types.ErrResourceNotFound("Namespace", "test-namespace", ""),
	})

	creds, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "test-namespace",
	})

	resp, err := handler.Get(context.Background(), &pb.GetComponentRequest{
		ComponentId: "comp-001",
		Credentials: creds,
	})

	require.NoError(t, err)
	assert.False(t, resp.Found)
}

func TestHandler_Get_Cluster_Success(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		getOutput: &types.ClusterOutput{
			ClusterID:   "BCS-K8S-12345",
			ClusterName: "test-cluster",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "running",
			},
		},
	})

	creds, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-12345",
	})

	resp, err := handler.Get(context.Background(), &pb.GetComponentRequest{
		ComponentId: "comp-cluster-001",
		Credentials: creds,
	})

	require.NoError(t, err)
	assert.True(t, resp.Found)
	assert.NotNil(t, resp.Component)
}

// ==================== ExecuteAction 测试 ====================

func TestHandler_ExecuteAction_NotSupported(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ComponentId: "comp-001",
		ActionName:  "custom-action",
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
	assert.Contains(t, resp.ErrorMessage, "unsupported action")
}

func TestHandler_ExecuteAction_Create_Success(t *testing.T) {
	// 测试场景：通过 ExecuteAction 路由到 Create 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: &types.NamespaceOutput{
			Name: "test-ns",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
	assert.Equal(t, "test-ns", resp.Output.Fields["name"].GetStringValue())
}

func TestHandler_ExecuteAction_Create_WithInstanceType_Imported(t *testing.T) {
	// 测试场景：通过 ExecuteAction 使用 imported instance_type 路由到 Create 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		createOutput: &types.ClusterOutput{
			ClusterID:   "BCS-K8S-12345",
			ClusterName: "test-cluster",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "RUNNING",
			},
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-12345",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-001",
		ComponentType: "cluster",
		InputParams:   inputParams,
		InstanceType:  "imported",
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
	assert.Equal(t, "BCS-K8S-12345", resp.Output.Fields["cluster_id"].GetStringValue())
}

func TestHandler_ExecuteAction_Create_ManagedClusterInjectsContextFields(t *testing.T) {
	// 测试场景：managed cluster Create 通过 ExecuteAction 执行时调用 ConfigEnricher 注入隐藏上下文字段
	var seenConfig map[string]interface{}
	var enriched bool
	handler := newTestHandlerWithPlugin(types.ComponentTypeCluster, &mockPluginManager{
		onEnrichConfig: func(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
			enriched = true
			if action == types.ActionCreate {
				plugin.EnrichManagedClusterCreateConfig(config, actx)
			}
		},
		onCreate: func(rawConfig map[string]interface{}) {
			seenConfig = cloneRawConfig(rawConfig)
		},
		createOutput: &types.ClusterOutput{
			ClusterID:   "BCS-K8S-16026",
			ClusterName: "joeecai-test",
			Status:      types.UnifiedStatus{Ready: false, Phase: "INITIALIZATION"},
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "cluster",
		"project_id":     "project-1",
		"cluster_name":   "joeecai-test",
		"region":         "ap-nanjing",
		"vpc_id":         "vpc-faovacc5",
		"nodes":          []interface{}{"198.51.100.23"},
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-001",
		ComponentType: "cluster",
		InputParams:   inputParams,
		InstanceType:  "managed",
		Context: map[string]string{
			"created_by":  "joeecai",
			"business_id": "100148",
		},
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	require.True(t, enriched)
	require.NotNil(t, seenConfig)
	assert.Equal(t, "managed", seenConfig["instance_type"])
	assert.Equal(t, "joeecai", seenConfig["creator"])
	assert.Equal(t, "100148", seenConfig["business_id"])
}

func TestHandler_ExecuteAction_Create_UnwrapsExecuteComponentResponseOutput(t *testing.T) {
	// 测试场景：插件 Create 已返回 ExecuteComponentResponse 时，Handler 应保留其 Output 顶层字段供轮询使用。
	// 前置条件：异步组件创建返回 Pending 状态和 order_id。
	// 输入数据：CVM 类插件返回包含 order_id 的 ExecuteComponentResponse。
	// 预期结果：ActionResponse.Output 顶层包含 order_id，ComponentReady/Phase 也被正确透传。
	createOutput, err := structpb.NewStruct(map[string]interface{}{
		"order_id":     12345,
		"order_status": "pending",
		"status": map[string]interface{}{
			"ready":   false,
			"phase":   "Pending",
			"message": "申领工单已提交，等待审批",
		},
	})
	require.NoError(t, err)

	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: false,
			ComponentPhase: "Pending",
			Output:         createOutput,
		},
	})

	inputParams, err := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"name":           "cvm",
	})
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-cvm-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	require.True(t, resp.Success)
	require.NotNil(t, resp.Output)
	assert.Equal(t, float64(12345), resp.Output.AsMap()["order_id"])
	assert.False(t, resp.ComponentReady)
	assert.Equal(t, "Pending", resp.ComponentPhase)
}

func TestHandler_ExecuteAction_Update_Success(t *testing.T) {
	// 测试场景：通过 ExecuteAction 路由到 Update 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeEtcd, &mockPluginManager{
		updateOutput: &types.EtcdOutput{
			Name:          "test-etcd",
			Namespace:     "default",
			ServiceName:   "test-etcd",
			ClientPort:    2379,
			ReadyReplicas: 3,
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-12345",
		"namespace":      "default",
		"name":           "test-etcd",
		"replicas":       3,
		"storage_size":   "1Gi",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "update",
		ComponentId:   "comp-001",
		ComponentType: "etcd",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
}

func TestHandler_ExecuteAction_Delete_Success(t *testing.T) {
	// 测试场景：通过 ExecuteAction 路由到 Delete 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		deleteOutput: map[string]interface{}{
			"delete_ticket_id":  "ticket-delete-123",
			"delete_ticket_url": "https://dbm.example.com/ticket/ticket-delete-123",
		},
		deleteErr: nil,
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "delete",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
	assert.Equal(t, "ticket-delete-123", resp.Output.Fields["delete_ticket_id"].GetStringValue())
	assert.Equal(
		t,
		"https://dbm.example.com/ticket/ticket-delete-123",
		resp.Output.Fields["delete_ticket_url"].GetStringValue(),
	)
}

func TestHandler_ExecuteAction_Get_Success(t *testing.T) {
	// 测试场景：通过 ExecuteAction 路由到 Get 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		getOutput: &types.NamespaceOutput{
			Name: "test-ns",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "get",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
	assert.Equal(t, "test-ns", resp.Output.Fields["name"].GetStringValue())
}

func TestHandler_ExecuteAction_Get_WithInstanceTypeImported_PassesInstanceTypeToPlugin(t *testing.T) {
	// 测试场景：ExecuteAction 执行 get 时应将 imported instance_type 注入传给插件的 rawConfig
	handler, mock := newTestHandlerWithMockPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		getOutput: &types.NamespaceOutput{
			Name: "test-ns",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "get",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
		InstanceType:  "imported",
	})

	require.NoError(t, err)
	require.True(t, resp.Success)
	require.NotNil(t, mock.lastGetRawConfig)
	assert.Equal(t, "imported", mock.lastGetRawConfig["instance_type"])
}

func TestHandler_ExecuteAction_Update_WithInstanceTypeImported_PassesInstanceTypeToPlugin(t *testing.T) {
	// 测试场景：导入实例只变更策略时走 update，插件需按 instance_type 区分导入与托管
	handler, mock := newTestHandlerWithMockPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		updateOutput: &types.NamespaceOutput{Name: "test-ns", Status: types.UnifiedStatus{Ready: true}},
	})
	inputParams, _ := structpb.NewStruct(map[string]interface{}{"component_type": "namespace", "name": "test-ns"})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "update",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
		InstanceType:  "imported",
	})

	require.NoError(t, err)
	require.True(t, resp.Success)
	assert.Equal(t, "imported", mock.lastUpdateRawConfig["instance_type"])
}

func TestHandler_ExecuteAction_HealthCheck_Success(t *testing.T) {
	// 测试场景：通过 ExecuteAction 路由到 HealthCheck 操作
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		healthResult: &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "Namespace is active",
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "health_check",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
}

func TestHandler_ExecuteAction_HealthCheck_WithInstanceTypeImported_PassesInstanceTypeToPlugin(t *testing.T) {
	// 测试场景：ExecuteAction 执行 health_check 时应将 imported instance_type 注入传给插件的 rawConfig
	handler, mock := newTestHandlerWithMockPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		healthResult: &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "Namespace is active",
		},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "health_check",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
		InstanceType:  "imported",
	})

	require.NoError(t, err)
	require.True(t, resp.Success)
	require.NotNil(t, mock.lastHealthCheckRawConfig)
	assert.Equal(t, "imported", mock.lastHealthCheckRawConfig["instance_type"])
}

func TestHandler_ExecuteAction_Create_WithError(t *testing.T) {
	// 测试场景：Create 操作返回错误
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createErr: types.ErrResourceExists("Namespace", "test-ns", ""),
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-12345",
		"name":           "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeResourceExists, resp.ErrorCode)
}

func TestHandler_ExecuteAction_MissingInputParams(t *testing.T) {
	// 测试场景：缺少 InputParams
	handler := newTestHandler()

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "create",
		ComponentId: "comp-001",
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
}

func TestHandler_ExecuteAction_MissingComponentType(t *testing.T) {
	// 测试场景：InputParams 中缺少 component_type
	handler := newTestHandler()

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "BCS-K8S-12345",
		"name":       "test-ns",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "create",
		ComponentId: "comp-001",
		InputParams: inputParams,
	})

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
}

// ==================== 向后兼容测试 ====================

// ==================== 向后兼容测试 ====================

func TestHandler_BackwardCompatibility_ResourceType(t *testing.T) {
	// 测试场景：向后兼容 resource_type 字段
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: &types.NamespaceOutput{
			Name: "test-namespace",
			Status: types.UnifiedStatus{
				Ready: true,
				Phase: "Active",
			},
		},
	})

	// 使用旧的 resource_type 字段
	config, _ := structpb.NewStruct(map[string]interface{}{
		"resource_type": "namespace",
		"cluster_id":    "BCS-K8S-00001",
		"name":          "test-namespace",
	})

	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
		ComponentId: "comp-001",
		Config:      config,
	})

	require.NoError(t, err)
	assert.True(t, resp.Success)
}

// ==================== QueryComponentStatus 测试 ====================

func TestHandler_QueryComponentStatus_WithoutMetadata(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.QueryComponentStatus(context.Background(), &pb.QueryComponentStatusRequest{
		ComponentIds: []string{"comp-001", "comp-002", "comp-003"},
	})

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Components, 3)

	for _, component := range resp.Components {
		assert.Equal(t, "unknown", component.Status)
		assert.Equal(t, "unknown", component.HealthStatus)
		assert.Contains(t, component.HealthMessage, "requires component configuration")
	}
}

func TestHandler_QueryComponentStatus_EmptyList(t *testing.T) {
	handler := newTestHandler()

	resp, err := handler.QueryComponentStatus(context.Background(), &pb.QueryComponentStatusRequest{
		ComponentIds: []string{},
	})

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Empty(t, resp.Components)
}

func TestHandler_QueryComponentStatus_BatchQuery(t *testing.T) {
	handler := newTestHandler()

	componentIDs := make([]string, 10)
	for i := 0; i < 10; i++ {
		componentIDs[i] = fmt.Sprintf("comp-%03d", i+1)
	}

	resp, err := handler.QueryComponentStatus(context.Background(), &pb.QueryComponentStatusRequest{
		ComponentIds: componentIDs,
	})

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Components, 10)

	for i, component := range resp.Components {
		assert.Equal(t, componentIDs[i], component.ComponentId)
	}
}

// ==================== 混合类型测试 ====================

func TestHandler_MixedComponentTypes_Operations(t *testing.T) {
	// 测试场景：所有组件类型的 Create 操作都能正确处理
	tests := []struct {
		name          string
		componentType types.ComponentType
		plugin        *mockPluginManager
		configData    map[string]interface{}
	}{
		{
			name:          "创建 Cluster",
			componentType: types.ComponentTypeCluster,
			plugin: &mockPluginManager{
				createOutput: &types.ClusterOutput{
					ClusterID:   "BCS-K8S-12345",
					ClusterName: "test-cluster",
				},
			},
			configData: map[string]interface{}{
				"component_type": "cluster",
				"cluster_id":     "BCS-K8S-12345",
			},
		},
		{
			name:          "创建 Namespace",
			componentType: types.ComponentTypeNamespace,
			plugin: &mockPluginManager{
				createOutput: &types.NamespaceOutput{
					Name: "test-ns",
					Status: types.UnifiedStatus{
						Ready: true,
						Phase: "Active",
					},
				},
			},
			configData: map[string]interface{}{
				"component_type": "namespace",
				"cluster_id":     "BCS-K8S-12345",
				"name":           "test-ns",
			},
		},
		{
			name:          "创建 Etcd",
			componentType: types.ComponentTypeEtcd,
			plugin: &mockPluginManager{
				createOutput: &types.EtcdOutput{
					Name:          "test-etcd",
					Namespace:     "default",
					ServiceName:   "test-etcd",
					ClientPort:    2379,
					ReadyReplicas: 3,
				},
			},
			configData: map[string]interface{}{
				"component_type": "etcd",
				"cluster_id":     "BCS-K8S-12345",
				"namespace":      "default",
				"name":           "test-etcd",
				"image":          "quay.io/coreos/etcd:v3.6.0",
				"replicas":       3,
				"storage_size":   "1Gi",
			},
		},
		{
			name:          "创建 MySQL",
			componentType: types.ComponentTypeMySQL,
			plugin: &mockPluginManager{
				createOutput: &types.MySQLOutput{
					Name:      "test-mysql",
					Namespace: "default",
					Status: types.UnifiedStatus{
						Ready: true,
						Phase: "ready",
					},
				},
			},
			configData: map[string]interface{}{
				"component_type": "mysql",
				"cluster_id":     "BCS-K8S-12345",
				"namespace":      "default",
				"name":           "test-mysql",
				"storage_size":   "10Gi",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newTestHandlerWithPlugin(tt.componentType, tt.plugin)

			config, _ := structpb.NewStruct(tt.configData)
			resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{
				ComponentId: fmt.Sprintf("comp-%s-001", tt.componentType),
				Config:      config,
			})

			require.NoError(t, err)
			assert.True(t, resp.Success, "component type: %s", tt.componentType)
			assert.NotNil(t, resp.Output)
		})
	}
}

// ==================== List / 注册端点 / 注入 / 错误分支 ====================

func TestHandler_List(t *testing.T) {
	handler := newTestHandler()
	resp, err := handler.List(context.Background(), &pb.ListComponentsRequest{})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp.Components)
	assert.Equal(t, int32(0), resp.Total)
}

func TestHandler_RegisterPlugin_EmptyAddress_NoError(t *testing.T) {
	h := NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "p"}}, zap.NewNop())
	require.NoError(t, h.RegisterPlugin(context.Background()))
}

func TestHandler_getRegisterEndpoint_And_getLocalEndpoint(t *testing.T) {
	h := NewHandler(&pluginconfig.Config{
		PluginManager: pluginconfig.PluginManagerConfig{EndpointOverride: "plugin-svc:8081"},
	}, zap.NewNop())
	assert.Equal(t, "plugin-svc:8081", h.getRegisterEndpoint())

	h2 := NewHandler(&pluginconfig.Config{
		Server: pkgconfig.ServerConfig{
			GRPC: pkgconfig.GRPCConfig{Address: "192.168.1.2", Port: 7777},
		},
	}, zap.NewNop())
	assert.Equal(t, "192.168.1.2:7777", h2.getLocalEndpoint())
	_ = h2.getLocalIP()
	_ = h2.getHostname()
}

type pluginMgrMock struct {
	pb.UnimplementedPluginManagerServiceServer
	registerPluginErr   error
	registerInstanceErr error
	heartbeatCalls      atomic.Int32
}

func (m *pluginMgrMock) RegisterPlugin(context.Context, *pb.RegisterPluginRequest) (*pb.RegisterPluginResponse, error) {
	if m.registerPluginErr != nil {
		return nil, m.registerPluginErr
	}
	return &pb.RegisterPluginResponse{Plugin: &pb.Plugin{Id: "plugin-id-1"}}, nil
}

func (m *pluginMgrMock) RegisterInstance(
	context.Context,
	*pb.RegisterInstanceRequest,
) (*pb.RegisterInstanceResponse, error) {
	if m.registerInstanceErr != nil {
		return nil, m.registerInstanceErr
	}
	return &pb.RegisterInstanceResponse{}, nil
}

func (m *pluginMgrMock) Heartbeat(context.Context, *pb.HeartbeatRequest) (*pb.HeartbeatResponse, error) {
	m.heartbeatCalls.Add(1)
	return &pb.HeartbeatResponse{}, nil
}

func startTestPluginManagerServer(t *testing.T, srv pb.PluginManagerServiceServer) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gs := grpc.NewServer()
	pb.RegisterPluginManagerServiceServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() { gs.Stop() })
	return lis.Addr().String()
}

func TestHandler_RegisterPlugin_And_sendHeartbeat_Success(t *testing.T) {
	addr := startTestPluginManagerServer(t, &pluginMgrMock{})

	plugin.Clear()
	plugin.Register(newMockPlugin(types.ComponentTypeNamespace))

	logger := zap.NewNop()
	h := NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{Name: "platform-plugin", Type: "custom", Version: "v1"},
		PluginManager: pluginconfig.PluginManagerConfig{
			Address: addr,
		},
		Server: pkgconfig.ServerConfig{
			GRPC: pkgconfig.GRPCConfig{Address: "127.0.0.1", Port: 9090},
		},
	}, logger)

	require.NoError(t, h.RegisterPlugin(context.Background()))
	assert.Equal(t, "plugin-id-1", h.pluginID)
	require.NoError(t, h.sendHeartbeat(context.Background()))
}

func TestHandler_RegisterPlugin_RegisterInstanceFails(t *testing.T) {
	addr := startTestPluginManagerServer(t, &pluginMgrMock{registerInstanceErr: assert.AnError})

	plugin.Clear()
	plugin.Register(newMockPlugin(types.ComponentTypeNamespace))

	h := NewHandler(&pluginconfig.Config{
		Plugin:        pluginconfig.PluginInfoConfig{Name: "platform-plugin", Type: "custom", Version: "v1"},
		PluginManager: pluginconfig.PluginManagerConfig{Address: addr},
		Server:        pkgconfig.ServerConfig{GRPC: pkgconfig.GRPCConfig{Address: "127.0.0.1", Port: 1}},
	}, zap.NewNop())

	require.Error(t, h.RegisterPlugin(context.Background()))
}

func TestHandler_executeCreate_invokesConfigEnricher(t *testing.T) {
	var enriched bool
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		onEnrichConfig: func(types.ActionType, map[string]interface{}, plugin.ActionContext) {
			enriched = true
		},
		createOutput: map[string]interface{}{"name": "ns1"},
	})

	inputParams, err := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"name":           "ns1",
	})
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.True(t, enriched)
}

// TestHandler_ExecuteAction_PassesComponentIDToEnricher 覆盖：create/delete 均把请求的 ComponentId 透传给插件。
func TestHandler_ExecuteAction_PassesComponentIDToEnricher(t *testing.T) {
	got := make(map[types.ActionType]string)
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		onEnrichConfig: func(action types.ActionType, _ map[string]interface{}, actx plugin.ActionContext) {
			got[action] = actx.ComponentID
		},
		createOutput: map[string]interface{}{"name": "ns1"},
	})
	inputParams, err := structpb.NewStruct(map[string]interface{}{"component_type": "namespace", "name": "ns1"})
	require.NoError(t, err)

	for _, action := range []string{"create", "delete"} {
		_, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
			ActionName: action, ComponentId: "cmp-j4w6r1cd", ComponentType: "namespace", InputParams: inputParams,
		})
		require.NoError(t, err)
	}
	assert.Equal(t, "cmp-j4w6r1cd", got[types.ActionCreate])
	assert.Equal(t, "cmp-j4w6r1cd", got[types.ActionDelete])
}

func TestHandler_executeGet_invokesConfigEnricher(t *testing.T) {
	var enriched bool
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		onEnrichConfig: func(types.ActionType, map[string]interface{}, plugin.ActionContext) {
			enriched = true
		},
		getOutput: map[string]interface{}{"name": "ns1"},
	})

	inputParams, err := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"name":           "ns1",
	})
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "get",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.True(t, enriched)
}

func TestHandler_executeHealthCheck_invokesConfigEnricher(t *testing.T) {
	var enriched bool
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		onEnrichConfig: func(types.ActionType, map[string]interface{}, plugin.ActionContext) {
			enriched = true
		},
		healthResult: &types.HealthCheckResult{Healthy: true, Status: "healthy"},
	})

	inputParams, err := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"name":           "ns1",
	})
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "health_check",
		ComponentId:   "comp-001",
		ComponentType: "namespace",
		InputParams:   inputParams,
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.True(t, enriched)
}

func TestHandler_ExecuteAction_Create_RainbowAppInjectsContext(t *testing.T) {
	var seenConfig map[string]interface{}
	handler := newTestHandlerWithPlugin(types.ComponentTypeRainbowApp, &mockPluginManager{
		onEnrichConfig: func(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
			if action != types.ActionCreate {
				return
			}
			if spaceID := actx.RequestContext["space_id"]; spaceID != "" {
				config["space_id"] = spaceID
			}
			if actx.Operator != "" {
				config["created_by"] = actx.Operator
			}
		},
		onCreate: func(m map[string]interface{}) {
			seenConfig = cloneRawConfig(m)
		},
		createOutput: &types.RainbowAppOutput{AppID: "app-1"},
	})

	inputParams, err := structpb.NewStruct(map[string]interface{}{
		"component_type": "rainbow_app",
		"app_name":       "demo-app",
	})
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:    "create",
		ComponentId:   "comp-rainbow-1",
		ComponentType: "rainbow_app",
		InputParams:   inputParams,
		InstanceType:  "managed",
		Context: map[string]string{
			"space_id":   "space-1",
			"created_by": "alice",
		},
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	require.NotNil(t, seenConfig)
	assert.Equal(t, "space-1", seenConfig["space_id"])
	assert.Equal(t, "alice", seenConfig["created_by"])
	_, hasDept := seenConfig["dept"]
	assert.False(t, hasDept)
}

func TestHandler_Create_CLB_InjectsApplicantFromMetadata(t *testing.T) {
	var seenApplicant string
	handler := newTestHandlerWithPlugin(types.ComponentTypeCLB, &mockPluginManager{
		onEnrichConfig: func(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
			if action == types.ActionCreate {
				plugin.InjectStringIfEmpty(config, "applicant", actx.Operator)
			}
		},
		onCreate: func(m map[string]interface{}) {
			if v, ok := m["applicant"].(string); ok {
				seenApplicant = v
			}
		},
		createOutput: map[string]interface{}{"application_id": "app-1"},
	})

	cfg, _ := structpb.NewStruct(map[string]interface{}{
		"component_type":  "clb",
		"bk_biz_id":       float64(1),
		"region":          "ap-guangzhou",
		"name":            "lb",
		"cloud_vpc_id":    "vpc-1",
		"cloud_subnet_id": "subnet-1",
	})

	md := metadata.Pairs("x-user-name", "alice")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	resp, err := handler.Create(ctx, &pb.CreateComponentRequest{Config: cfg})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "alice", seenApplicant)
}

func TestHandler_ExecuteAction_Create_RebuildsOperatorFromRequestContext(t *testing.T) {
	var seenOperator string
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		onCreateCtx: func(ctx context.Context, _ map[string]interface{}) {
			seenOperator = auth.GetOperator(ctx)
		},
		createOutput: map[string]interface{}{"name": "ns1"},
	})

	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-K8S-00001",
		"name":           "ns1",
	})

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "create",
		ComponentId: "comp-001",
		InputParams: inputParams,
		Context: map[string]string{
			"operator_user_id":      "uid-001",
			"operator_username":     "zhangsan",
			"operator_display_name": "张三",
		},
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "zhangsan", seenOperator)
}

func TestHandler_Create_ToStructError(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: map[string]interface{}{"bad": func() {}},
	})
	cfg, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-1",
		"name":           "ns1",
	})
	resp, err := handler.Create(context.Background(), &pb.CreateComponentRequest{Config: cfg})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeInternalError, resp.ErrorCode)
}

func TestHandler_ExecuteAction_Create_ExtractsComponentStatusFromOutput(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		createOutput: &types.NamespaceOutput{
			Name: "ns1",
			Status: types.UnifiedStatus{
				Ready:   true,
				Phase:   "Active",
				Message: "ok",
			},
		},
	})
	inputParams, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-1",
		"name":           "ns1",
	})
	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  "create",
		ComponentId: "c1",
		InputParams: inputParams,
	})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, "Active", resp.ComponentPhase)
	assert.Equal(t, "ok", resp.ComponentMessage)
}

func TestHandler_HealthCheck_ActionNotSuccessful(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		healthResult: &types.HealthCheckResult{Healthy: false, Status: "unhealthy", Message: "down"},
	})
	cfg, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-1",
		"name":           "ns1",
	})
	resp, err := handler.HealthCheck(context.Background(), &pb.HealthCheckComponentRequest{Config: cfg})
	require.NoError(t, err)
	assert.False(t, resp.Healthy)
	assert.Equal(t, "error", resp.Status)
	// executeHealthCheck 在 Healthy=false 时 Success=false，ErrorMessage 为空
	assert.Empty(t, resp.Message)
}

func TestHandler_HealthCheck_ParsesOutputFields(t *testing.T) {
	handler := newTestHandlerWithPlugin(types.ComponentTypeNamespace, &mockPluginManager{
		healthResult: &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "ok",
			Details: map[string]string{"k": "v"},
		},
	})
	cfg, _ := structpb.NewStruct(map[string]interface{}{
		"component_type": "namespace",
		"cluster_id":     "BCS-1",
		"name":           "ns1",
	})

	// ExecuteAction path builds Output via toStruct — exercise parsing branch on success
	resp, err := handler.HealthCheck(context.Background(), &pb.HealthCheckComponentRequest{Config: cfg})
	require.NoError(t, err)
	assert.True(t, resp.Healthy)
}

func TestHandler_sendHeartbeat_ConnectFails(t *testing.T) {
	h := NewHandler(&pluginconfig.Config{
		PluginManager: pluginconfig.PluginManagerConfig{Address: "127.0.0.1:1"},
	}, zap.NewNop())
	h.pluginID = "x"
	h.instanceID = "y"
	err := h.sendHeartbeat(context.Background())
	require.Error(t, err)
}

func TestHandler_StartHeartbeat_RegisterOnStartFalse(t *testing.T) {
	h := NewHandler(&pluginconfig.Config{
		PluginManager: pluginconfig.PluginManagerConfig{RegisterOnStart: false},
	}, zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.StartHeartbeat(ctx)
}

func TestHandler_StartHeartbeat_TimeoutStopsLoop(t *testing.T) {
	addr := startTestPluginManagerServer(t, &pluginMgrMock{})
	plugin.Clear()
	plugin.Register(newMockPlugin(types.ComponentTypeNamespace))

	h := NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{Name: "p", Type: "custom", Version: "v1"},
		PluginManager: pluginconfig.PluginManagerConfig{
			Address:           addr,
			RegisterOnStart:   true,
			HeartbeatInterval: 20 * time.Millisecond,
		},
	}, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	h.StartHeartbeat(ctx)
}

func TestHandler_StartHeartbeat_RegisterPluginFails_NoHeartbeatSent(t *testing.T) {
	mockServer := &pluginMgrMock{registerPluginErr: assert.AnError}
	addr := startTestPluginManagerServer(t, mockServer)

	plugin.Clear()
	plugin.Register(newMockPlugin(types.ComponentTypeNamespace))

	h := NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{Name: "p", Type: "custom", Version: "v1"},
		PluginManager: pluginconfig.PluginManagerConfig{
			Address:           addr,
			RegisterOnStart:   true,
			HeartbeatInterval: 20 * time.Millisecond,
		},
	}, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	h.StartHeartbeat(ctx)

	assert.Zero(t, mockServer.heartbeatCalls.Load())
}
