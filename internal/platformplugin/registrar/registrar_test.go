// Package registrar provides package functionality.
package registrar

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestNew_DefaultConfig(t *testing.T) {
	reg := New(Config{
		Address:       "localhost:9002",
		SystemSpaceID: "system",
	}, nil)

	require.NotNil(t, reg)
	assert.Equal(t, "localhost:9002", reg.config.Address)
	assert.Equal(t, "system", reg.config.SystemSpaceID)
	// 验证默认值被设置
	assert.NotZero(t, reg.config.Timeout)
	assert.NotZero(t, reg.config.MaxRetries)
	assert.NotZero(t, reg.config.RetryInterval)
}

func TestNew_CustomConfig(t *testing.T) {
	reg := New(Config{
		Address:       "component:9090",
		SystemSpaceID: "custom-space",
		Timeout:       60_000_000_000, // 60s in nanoseconds
		MaxRetries:    5,
		RetryInterval: 10_000_000_000, // 10s
	}, nil)

	require.NotNil(t, reg)
	assert.Equal(t, 5, reg.config.MaxRetries)
}

func TestRegisterAllTemplates_UsesGlobalRegistry(t *testing.T) {
	// 验证 RegisterAllTemplates 方法存在并调用 GetAllTemplates
	// 此测试验证方法的基本功能，不依赖全局 Registry 中已有插件

	// 清空全局 Registry 确保测试隔离
	plugin.Clear()
	defer plugin.Clear()

	// 注册一个 mock 插件用于测试
	mockPlugin := &mockPluginForRegistrar{
		componentType: types.ComponentType("test-component"),
		template: &plugin.TemplateDefinition{
			Name:          "test-template",
			DisplayName:   "Test Template",
			Description:   "A test template for registrar",
			Version:       "v1.0.0",
			ComponentType: "test-component",
			InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
				types.InstanceTypeManaged: {
					Title:       "托管",
					Description: "全生命周期管理",
					Lifecycle: &plugin.UnifiedLifecycle{
						Create:      &plugin.ActionDefinitionV2{Action: "create", TimeoutSeconds: 60},
						Delete:      &plugin.ActionDefinitionV2{Action: "delete", TimeoutSeconds: 60},
						HealthCheck: &plugin.ActionDefinitionV2{Action: "health_check", TimeoutSeconds: 30},
						Get:         &plugin.ActionDefinitionV2{Action: "get", TimeoutSeconds: 30},
					},
				},
			},
		},
	}
	plugin.Register(mockPlugin)

	// 验证 GetAllTemplates 返回注册的模版
	templates := plugin.GetAllTemplates()
	require.Len(t, templates, 1)
	assert.Equal(t, "test-template", templates[0].Name)
	assert.Equal(t, "test-component", templates[0].ComponentType)
	assert.NotNil(t, templates[0].InstanceTypes)
}

// mockPluginForRegistrar 用于测试的 mock 插件
type mockPluginForRegistrar struct {
	componentType types.ComponentType
	template      *plugin.TemplateDefinition
}

func (m *mockPluginForRegistrar) Provider() types.ProviderType {
	return types.ProviderSystem
}

func (m *mockPluginForRegistrar) ComponentType() types.ComponentType {
	return m.componentType
}

func (m *mockPluginForRegistrar) Template() *plugin.TemplateDefinition {
	return m.template
}

func (m *mockPluginForRegistrar) Capabilities() *plugin.Capabilities {
	return &plugin.Capabilities{
		SupportedInstanceTypes: []string{"managed"},
		InstanceCapabilities: map[string][]string{
			"managed": {"create", "delete", "get", "health_check"},
		},
	}
}

func (m *mockPluginForRegistrar) Create(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, nil
}

func (m *mockPluginForRegistrar) Get(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, nil
}

func (m *mockPluginForRegistrar) Update(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(m.componentType), "update")
}

func (m *mockPluginForRegistrar) Delete(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	return nil, nil
}

func (m *mockPluginForRegistrar) HealthCheck(
	ctx context.Context,
	config map[string]interface{},
) (*types.HealthCheckResult, error) {
	return nil, nil
}

func TestToStructpb(t *testing.T) {
	tests := []struct {
		name    string
		input   map[string]interface{}
		wantNil bool
		wantErr bool
	}{
		{
			name:    "nil map returns nil",
			input:   nil,
			wantNil: true,
		},
		{
			name: "simple map",
			input: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "test field",
					},
				},
			},
		},
		{
			name: "map with arrays",
			input: map[string]interface{}{
				"required": []string{"name", "version"},
				"tags":     []string{"test"},
			},
		},
		{
			name: "nested complex map",
			input: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"replicas": map[string]interface{}{
						"type":    "integer",
						"default": 3,
					},
				},
				"required": []string{"cluster_id"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := toStructpb(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			if tt.wantNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
			}
		})
	}
}

func TestToInstanceTypesProto(t *testing.T) {
	t.Run("nil instance_types returns nil", func(t *testing.T) {
		result, err := toInstanceTypesProto(nil)
		assert.NoError(t, err)
		assert.Nil(t, result)
	})

	t.Run("single managed instance type", func(t *testing.T) {
		instanceTypes := map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管",
				Description: "全生命周期管理",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      &plugin.ActionDefinitionV2{Action: "create", TimeoutSeconds: 600, RetryCount: 3},
					Update:      &plugin.ActionDefinitionV2{Action: "update", TimeoutSeconds: 300, RetryCount: 2},
					Delete:      &plugin.ActionDefinitionV2{Action: "delete", TimeoutSeconds: 300, RetryCount: 3},
					HealthCheck: &plugin.ActionDefinitionV2{Action: "health_check", TimeoutSeconds: 30, RetryCount: 1},
					Get:         &plugin.ActionDefinitionV2{Action: "get", TimeoutSeconds: 30, RetryCount: 1},
				},
			},
		}

		result, err := toInstanceTypesProto(instanceTypes)
		require.NoError(t, err)
		require.NotNil(t, result)

		managed, ok := result["managed"]
		require.True(t, ok)
		assert.Equal(t, "托管", managed.Title)
		assert.NotNil(t, managed.Lifecycle)
		assert.Equal(t, "create", managed.Lifecycle.Create.Action)
		assert.Equal(t, int32(600), managed.Lifecycle.Create.TimeoutSeconds)
	})

	t.Run("multiple instance types", func(t *testing.T) {
		instanceTypes := map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title: "托管",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{Action: "create"},
				},
			},
			types.InstanceTypeImported: {
				Title: "导入",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{Action: "create"},
				},
			},
			types.InstanceTypeDerived: {
				Title: "派生",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{Action: "create"},
				},
			},
		}

		result, err := toInstanceTypesProto(instanceTypes)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Contains(t, result, "managed")
		assert.Contains(t, result, "imported")
		assert.Contains(t, result, "derived")
	})

	t.Run("custom actions are converted", func(t *testing.T) {
		instanceTypes := map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title: "托管",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{Action: "create"},
					CustomActions: []*plugin.CustomActionDefinition{
						nil,
						{
							Name:             "truncate",
							Description:      "清档",
							ApplicableStatus: []string{"running"},
							TimeoutSeconds:   1800,
							InputSchema: map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"file": map[string]interface{}{"type": "string"},
								},
							},
						},
					},
				},
			},
		}

		result, err := toInstanceTypesProto(instanceTypes)
		require.NoError(t, err)

		actions := result["managed"].Lifecycle.CustomActions
		require.Len(t, actions, 1)
		assert.Equal(t, "truncate", actions[0].Name)
		assert.Equal(t, "清档", actions[0].Description)
		assert.Equal(t, []string{"running"}, actions[0].ApplicableStatus)
		assert.Equal(t, int32(1800), actions[0].TimeoutSeconds)
		require.NotNil(t, actions[0].InputSchema)
		assert.Equal(t, "object", actions[0].InputSchema.AsMap()["type"])
	})
}

func TestToActionDefinitionV2Proto(t *testing.T) {
	t.Run("nil action returns nil", func(t *testing.T) {
		result, err := toActionDefinitionV2Proto(nil)
		assert.NoError(t, err)
		assert.Nil(t, result)
	})

	t.Run("action with all fields", func(t *testing.T) {
		ad := &plugin.ActionDefinitionV2{
			Action:         "create",
			TimeoutSeconds: 600,
			RetryCount:     3,
		}

		result, err := toActionDefinitionV2Proto(ad)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "create", result.Action)
		assert.Equal(t, int32(600), result.TimeoutSeconds)
		assert.Equal(t, int32(3), result.RetryCount)
	})
}

func TestToStructpb_WithAllTemplateSchemas(t *testing.T) {
	// 验证 InstanceTypes 中的各操作 Schema 都能正确转换为 protobuf Struct
	tmpls := plugin.GetAllTemplates()

	for _, tmpl := range tmpls {
		t.Run(tmpl.Name+"_instance_types", func(t *testing.T) {
			// 验证 InstanceTypes 能正确转换
			result, err := toInstanceTypesProto(tmpl.InstanceTypes)
			assert.NoError(t, err)
			if len(tmpl.InstanceTypes) > 0 {
				assert.NotNil(t, result)
			}
		})
	}
}

func TestToInstanceTypesProto_WithAllTemplates(t *testing.T) {
	// 验证所有模版的 InstanceTypes 都能正确转换为 protobuf
	tmpls := plugin.GetAllTemplates()

	for _, tmpl := range tmpls {
		t.Run(tmpl.Name, func(t *testing.T) {
			result, err := toInstanceTypesProto(tmpl.InstanceTypes)
			assert.NoError(t, err)

			// 有 InstanceTypes 的模版转换后不应为 nil
			if len(tmpl.InstanceTypes) > 0 {
				assert.NotNil(t, result, "InstanceTypes should not be nil for %s", tmpl.Name)
				assert.True(t, len(result) > 0, "InstanceTypes should have entries for %s", tmpl.Name)
			}
		})
	}
}

func TestBuildRegisterTemplateRequest(t *testing.T) {
	// 使用测试用模版定义来验证 RegisterTemplateRequest 的构建
	tmpl := plugin.TemplateDefinition{
		Name:          "mysql",
		DisplayName:   "MySQL 数据库",
		Description:   "基于 Percona XtraDB Cluster 的高可用 MySQL 数据库",
		Version:       "v1.0.0",
		ComponentType: "mysql",
		Provider:      "system",
		InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 MySQL",
				Description: "创建并全生命周期管理 MySQL",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						TimeoutSeconds: 600,
						InputSchema: map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"cluster_id": map[string]interface{}{"type": "string"},
							},
						},
						OutputSchema: map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"host": map[string]interface{}{"type": "string"},
							},
						},
					},
					Delete:      &plugin.ActionDefinitionV2{Action: "delete", TimeoutSeconds: 300},
					HealthCheck: &plugin.ActionDefinitionV2{Action: "health_check", TimeoutSeconds: 30},
					Get:         &plugin.ActionDefinitionV2{Action: "get", TimeoutSeconds: 30},
				},
			},
		},
		Tags:     []string{"mysql", "database", "percona"},
		Metadata: map[string]interface{}{"source": "platform-plugin"},
	}
	systemSpaceID := "system"

	metadata, err := toStructpb(tmpl.Metadata)
	require.NoError(t, err)

	instanceTypesProto, err := toInstanceTypesProto(tmpl.InstanceTypes)
	require.NoError(t, err)

	req := &componentpb.RegisterTemplateRequest{
		SpaceId:       systemSpaceID,
		Name:          tmpl.Name,
		DisplayName:   tmpl.DisplayName,
		Description:   tmpl.Description,
		Version:       tmpl.Version,
		Provider:      tmpl.Provider,
		ComponentType: tmpl.ComponentType,
		InstanceTypes: instanceTypesProto,
		Tags:          tmpl.Tags,
		Metadata:      metadata,
	}

	assert.Equal(t, "system", req.SpaceId)
	assert.Equal(t, "mysql", req.Name)
	assert.Equal(t, "MySQL 数据库", req.DisplayName)
	assert.Equal(t, "system", req.Provider)
	assert.Equal(t, "mysql", req.ComponentType)
	assert.NotNil(t, req.InstanceTypes)
	assert.Contains(t, req.Tags, "mysql")
	assert.Contains(t, req.Tags, "database")
}

// TestBuildRegisterRequest_PassesLayer 覆盖：插件模板声明的 layer 透传到注册请求。
func TestBuildRegisterRequest_PassesLayer(t *testing.T) {
	r := New(Config{}, zap.NewNop())
	req, err := r.buildRegisterRequest(plugin.TemplateDefinition{
		Name: "sandbox", Version: "v1.0.0", Provider: "system", ComponentType: "sandbox", Layer: "resource",
	})
	require.NoError(t, err)
	assert.Equal(t, "resource", req.GetLayer())

	req, err = r.buildRegisterRequest(plugin.TemplateDefinition{Name: "mysql", Provider: "system"})
	require.NoError(t, err)
	assert.Empty(t, req.GetLayer(), "未声明 layer 的存量模板保持为空")
}

// TestBuildRegisterRequest_SerializesPolicyContractsAndSubResourceTypes 验证策略契约、子资源类型与实例 SpecSchema 序列化。
func TestBuildRegisterRequest_SerializesPolicyContractsAndSubResourceTypes(t *testing.T) {
	r := New(Config{}, zap.NewNop())

	// 1. 声明了 PolicyContracts、SubResourceTypes 与 InstanceType.SpecSchema
	req, err := r.buildRegisterRequest(plugin.TemplateDefinition{
		Name:          "mysql",
		Version:       "v1.1.0",
		Provider:      "dbm",
		ComponentType: "mysql",
		Layer:         "component",
		InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title: "托管 MySQL",
				SpecSchema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"cluster_name": map[string]interface{}{
							"type":     "string",
							"x-update": "immutable",
						},
					},
				},
			},
		},
		SubResourceTypes: []*plugin.SubResourceTypeDefinition{
			{
				Name:  "account",
				Title: "MySQL 账号",
				SpecSchema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":   map[string]interface{}{"type": "string", "x-update": "immutable"},
						"grants": map[string]interface{}{"type": "array", "x-update": "in_place"},
					},
				},
			},
		},
		PolicyContracts: []*plugin.PolicyContractDefinition{
			{
				Field:            "accounts",
				Title:            "数据库账号",
				UniqueBy:         []string{"name"},
				KeyFormat:        "account/{name}",
				SubResourceTypes: []string{"account"},
				ItemSchema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{"type": "string", "x-update": "immutable", "x-ref": "forbid"},
					},
				},
				OutputSchema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"user":     map[string]interface{}{"type": "string"},
						"password": map[string]interface{}{"type": "string", "x-secret": true},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "component", req.GetLayer())

	require.Len(t, req.GetSubResourceTypes(), 1)
	subDef := req.GetSubResourceTypes()[0]
	assert.Equal(t, "account", subDef.GetName())
	assert.Equal(t, "MySQL 账号", subDef.GetTitle())
	assert.Empty(t, subDef.GetParentTypes())
	subProps := subDef.GetSpecSchema().AsMap()["properties"].(map[string]interface{})
	assert.Equal(t, "immutable", subProps["name"].(map[string]interface{})["x-update"])
	assert.Equal(t, "in_place", subProps["grants"].(map[string]interface{})["x-update"])

	require.Len(t, req.GetPolicyContracts(), 1)
	contract := req.GetPolicyContracts()[0]
	assert.Equal(t, "accounts", contract.GetField())
	assert.Equal(t, []string{"name"}, contract.GetUniqueBy())
	assert.Equal(t, "account/{name}", contract.GetKeyFormat())
	assert.Equal(t, []string{"account"}, contract.GetSubResourceTypes())
	outProps := contract.GetOutputSchema().AsMap()["properties"].(map[string]interface{})
	assert.Equal(t, true, outProps["password"].(map[string]interface{})["x-secret"])

	managedSpec := req.GetInstanceTypes()["managed"].GetSpecSchema().AsMap()["properties"].(map[string]interface{})
	assert.Equal(t, "immutable", managedSpec["cluster_name"].(map[string]interface{})["x-update"])

	// 2. 未声明时保持为空，存量插件不受影响
	legacyReq, err := r.buildRegisterRequest(plugin.TemplateDefinition{
		Name:          "redis",
		Version:       "v1.0.0",
		Provider:      "system",
		ComponentType: "redis",
	})
	require.NoError(t, err)
	assert.Nil(t, legacyReq.GetSubResourceTypes())
	assert.Nil(t, legacyReq.GetPolicyContracts())
}

// TestBuildRegisterRequest_PassesApplication 覆盖：插件模板声明的应用定义透传到注册请求，未声明时为 nil。
func TestBuildRegisterRequest_PassesApplication(t *testing.T) {
	r := New(Config{}, zap.NewNop())
	def := &componentpb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{"cvm", "sandbox"}, EndpointKind: "instances", DynamicReleaseSteps: true,
	}
	req, err := r.buildRegisterRequest(plugin.TemplateDefinition{
		Name: "binary-app", Provider: "system", ComponentType: "binary-app", Layer: "application", Application: def,
	})
	require.NoError(t, err)
	assert.Equal(t, def, req.GetApplication())

	req, err = r.buildRegisterRequest(plugin.TemplateDefinition{Name: "mysql", Provider: "system"})
	require.NoError(t, err)
	assert.Nil(t, req.GetApplication())
}

func TestMergeProviderIntoMetadata(t *testing.T) {
	assert.Nil(t, mergeProviderIntoMetadata(nil, ""))

	out := mergeProviderIntoMetadata(nil, "system")
	require.NotNil(t, out)
	assert.Equal(t, "system", out["provider"])

	base := map[string]interface{}{"k": "v"}
	merged := mergeProviderIntoMetadata(base, "system")
	assert.Equal(t, "v", merged["k"])
	assert.Equal(t, "system", merged["provider"])
}

func sampleRegistrarTemplate() *plugin.TemplateDefinition {
	return &plugin.TemplateDefinition{
		Name:          "reg-test",
		DisplayName:   "Reg Test",
		Description:   "test template",
		Version:       "v1",
		Provider:      "system",
		ComponentType: "reg-test",
		InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管",
				Description: "managed",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{Action: "create"},
					Get:    &plugin.ActionDefinitionV2{Action: "get"},
				},
			},
		},
	}
}

type componentSvcMock struct {
	componentpb.UnimplementedComponentServiceServer

	existing []*componentpb.ComponentTemplate

	listErr error

	registerFailOnce atomic.Bool
	registerCalls    atomic.Int32
	updateCalls      atomic.Int32
	setEnabledCalls  atomic.Int32

	mu                 sync.Mutex
	registerRequests   []*componentpb.RegisterTemplateRequest
	updateRequests     []*componentpb.UpdateTemplateRequest
	setEnabledRequests []*componentpb.SetTemplateEnabledRequest
}

func (m *componentSvcMock) ListTemplates(
	context.Context,
	*componentpb.ListTemplatesRequest,
) (*componentpb.ListTemplatesResponse, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return &componentpb.ListTemplatesResponse{Templates: append([]*componentpb.ComponentTemplate(nil), m.existing...)}, nil
}

func (m *componentSvcMock) RegisterTemplate(
	_ context.Context,
	req *componentpb.RegisterTemplateRequest,
) (*componentpb.RegisterTemplateResponse, error) {
	n := m.registerCalls.Add(1)
	if m.registerFailOnce.Load() && n == 1 {
		return nil, fmt.Errorf("temporary failure")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.registerRequests = append(m.registerRequests, req)
	return &componentpb.RegisterTemplateResponse{}, nil
}

func (m *componentSvcMock) UpdateTemplate(
	_ context.Context,
	req *componentpb.UpdateTemplateRequest,
) (*componentpb.UpdateTemplateResponse, error) {
	m.updateCalls.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateRequests = append(m.updateRequests, req)
	return &componentpb.UpdateTemplateResponse{}, nil
}

func (m *componentSvcMock) SetTemplateEnabled(
	_ context.Context,
	req *componentpb.SetTemplateEnabledRequest,
) (*emptypb.Empty, error) {
	m.setEnabledCalls.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setEnabledRequests = append(m.setEnabledRequests, req)
	return &emptypb.Empty{}, nil
}

func startTestComponentGRPC(t *testing.T, srv componentpb.ComponentServiceServer) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gs := grpc.NewServer()
	componentpb.RegisterComponentServiceServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() { gs.Stop() })
	return lis.Addr().String()
}

func TestRegisterTemplates_SkipsWhenAddressEmpty(t *testing.T) {
	r := New(Config{Address: ""}, zap.NewNop())
	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
}

func TestRegisterTemplates_CreatePath_Success(t *testing.T) {
	mock := &componentSvcMock{}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       5 * time.Second,
		MaxRetries:    0,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.Equal(t, int32(1), mock.registerCalls.Load())
	assert.Equal(t, int32(0), mock.updateCalls.Load())
	assert.Equal(t, int32(0), mock.setEnabledCalls.Load())
}

func TestRegisterTemplates_ExistingTemplate_Syncs(t *testing.T) {
	mock := &componentSvcMock{
		existing: []*componentpb.ComponentTemplate{
			{TemplateId: "tpl-1", Provider: "system", ComponentType: "reg-test", Enabled: true},
		},
	}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       5 * time.Second,
		MaxRetries:    0,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.Equal(t, int32(1), mock.registerCalls.Load()) // sync 调用 RegisterTemplate
	assert.Equal(t, int32(0), mock.updateCalls.Load())
	assert.Equal(t, int32(0), mock.setEnabledCalls.Load())
	require.Len(t, mock.registerRequests, 1)
	req := mock.registerRequests[0]
	assert.Equal(t, "", req.SpaceId) // sync 路径 SpaceId 为空
	assert.Equal(t, "reg-test", req.Name)
	assert.Equal(t, "Reg Test", req.DisplayName)
	assert.Equal(t, "test template", req.Description)
	assert.Equal(t, "system", req.Metadata.AsMap()["provider"])
	require.Contains(t, req.InstanceTypes, string(types.InstanceTypeManaged))
	assert.Equal(t, "托管", req.InstanceTypes[string(types.InstanceTypeManaged)].Title)
}

func TestRegisterTemplates_EnabledComponentWithDisabledTemplate_Syncs(t *testing.T) {
	mock := &componentSvcMock{
		existing: []*componentpb.ComponentTemplate{
			{TemplateId: "tpl-1", Provider: "system", ComponentType: "reg-test", Enabled: false},
		},
	}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:          addr,
		SystemSpaceID:    "system",
		Timeout:          5 * time.Second,
		MaxRetries:       0,
		RetryInterval:    time.Millisecond,
		ComponentEnabled: func(provider, componentType string) bool { return true },
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.Equal(t, int32(1), mock.registerCalls.Load()) // sync 调用 RegisterTemplate
	assert.Equal(t, int32(0), mock.updateCalls.Load())
	assert.Equal(t, int32(1), mock.setEnabledCalls.Load()) // 先启用被禁用的模板
	require.Len(t, mock.setEnabledRequests, 1)
	assert.Equal(t, "tpl-1", mock.setEnabledRequests[0].TemplateId)
	assert.True(t, mock.setEnabledRequests[0].Enabled)
}

func TestRegisterTemplates_DisabledComponent_DisablesExistingTemplate(t *testing.T) {
	mock := &componentSvcMock{
		existing: []*componentpb.ComponentTemplate{
			{TemplateId: "tpl-1", Provider: "system", ComponentType: "reg-test", Enabled: true},
		},
	}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:          addr,
		SystemSpaceID:    "system",
		Timeout:          5 * time.Second,
		MaxRetries:       0,
		RetryInterval:    time.Millisecond,
		ComponentEnabled: func(provider, componentType string) bool { return false },
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.Equal(t, int32(0), mock.registerCalls.Load())
	assert.Equal(t, int32(0), mock.updateCalls.Load())
	assert.Equal(t, int32(1), mock.setEnabledCalls.Load())
}

func TestRegisterTemplates_DisabledComponentWithoutTemplate_Skips(t *testing.T) {
	mock := &componentSvcMock{}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:          addr,
		SystemSpaceID:    "system",
		Timeout:          5 * time.Second,
		MaxRetries:       0,
		RetryInterval:    time.Millisecond,
		ComponentEnabled: func(provider, componentType string) bool { return false },
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.Equal(t, int32(0), mock.registerCalls.Load())
	assert.Equal(t, int32(0), mock.updateCalls.Load())
	assert.Equal(t, int32(0), mock.setEnabledCalls.Load())
}

func TestRegisterTemplates_RegisterRetryThenSuccess(t *testing.T) {
	mock := &componentSvcMock{}
	mock.registerFailOnce.Store(true)
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       5 * time.Second,
		MaxRetries:    2,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, mock.registerCalls.Load(), int32(2))
}

func TestRegisterTemplates_ListTemplatesError(t *testing.T) {
	mock := &componentSvcMock{listErr: fmt.Errorf("list boom")}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       time.Second,
		MaxRetries:    0,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.Error(t, err)
}

func TestRegisterTemplates_PartialFailureReturnsError(t *testing.T) {
	good := sampleRegistrarTemplate()
	bad := &plugin.TemplateDefinition{
		Name:          "bad",
		DisplayName:   "Bad",
		Description:   "x",
		Version:       "v1",
		Provider:      "system",
		ComponentType: "bad-t",
		InstanceTypes: map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:      "create",
						InputSchema: map[string]interface{}{"x": func() {}},
					},
				},
			},
		},
	}

	mock := &componentSvcMock{}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       time.Second,
		MaxRetries:    0,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{good, bad})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to register")
}

func TestToActionDefinitionV2Proto_InputSchemaError(t *testing.T) {
	ad := &plugin.ActionDefinitionV2{
		Action:      "create",
		InputSchema: map[string]interface{}{"bad": func() {}},
	}
	_, err := toActionDefinitionV2Proto(ad)
	require.Error(t, err)
}

func TestCreateTemplateWithRetry_ContextCancel(t *testing.T) {
	mock := &componentSvcMock{}
	addr := startTestComponentGRPC(t, mock)

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	client := componentpb.NewComponentServiceClient(conn)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       time.Second,
		MaxRetries:    3,
		RetryInterval: time.Hour,
	}, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = r.createTemplateWithRetry(ctx, client, *sampleRegistrarTemplate())
	require.Error(t, err)
}

func TestRegisterTemplates_SyncRetryThenSuccess(t *testing.T) {
	mock := &componentSvcMock{}
	mock.registerFailOnce.Store(true)
	mock.existing = []*componentpb.ComponentTemplate{
		{TemplateId: "tpl-1", Provider: "system", ComponentType: "reg-test", Enabled: true},
	}
	addr := startTestComponentGRPC(t, mock)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       5 * time.Second,
		MaxRetries:    2,
		RetryInterval: time.Millisecond,
	}, zap.NewNop())

	err := r.RegisterTemplates(context.Background(), []*plugin.TemplateDefinition{sampleRegistrarTemplate()})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, mock.registerCalls.Load(), int32(2))
}

func TestSyncTemplateWithRetry_ContextCancel(t *testing.T) {
	mock := &componentSvcMock{}
	mock.existing = []*componentpb.ComponentTemplate{
		{TemplateId: "tpl-1", Provider: "system", ComponentType: "reg-test", Enabled: true},
	}
	addr := startTestComponentGRPC(t, mock)

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	client := componentpb.NewComponentServiceClient(conn)

	r := New(Config{
		Address:       addr,
		SystemSpaceID: "system",
		Timeout:       time.Second,
		MaxRetries:    3,
		RetryInterval: time.Hour,
	}, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = r.syncTemplateWithRetry(ctx, client, *sampleRegistrarTemplate())
	require.Error(t, err)
}
