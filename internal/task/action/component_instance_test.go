// Package action provides package functionality.
package action

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestComponentInstanceAction_ParameterNew(t *testing.T) {
	// 测试场景：ParameterNew 应返回正确的参数结构体类型
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	params := action.ParameterNew()
	assert.NotNil(t, params)

	_, ok := params.(*ComponentInstanceParams)
	assert.True(t, ok, "ParameterNew should return *ComponentInstanceParams")
}

func TestComponentInstanceAction_Name(t *testing.T) {
	// 测试场景：Name 方法应返回正确的 action 名称
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	name := action.Name()
	assert.Equal(t, "ComponentInstance", name)
}

func TestComponentInstanceParams_Validation(t *testing.T) {
	// 测试场景：ComponentInstanceParams 参数验证
	testCases := []struct {
		name        string
		params      *ComponentInstanceParams
		shouldValid bool
		errorMsg    string
	}{
		{
			name: "valid params",
			params: &ComponentInstanceParams{
				InstanceID:    "inst-123",
				ComponentID:   "comp-456",
				ComponentType: "mysql",
				Action:        "create",
				PluginService: "mysql-plugin",
				Config:        map[string]any{"port": 3306},
			},
			shouldValid: true,
		},
		{
			name: "missing instance ID",
			params: &ComponentInstanceParams{
				ComponentID:   "comp-456",
				ComponentType: "mysql",
				Action:        "create",
			},
			shouldValid: false,
			errorMsg:    "InstanceID",
		},
		{
			name: "missing component ID",
			params: &ComponentInstanceParams{
				InstanceID:    "inst-123",
				ComponentType: "mysql",
				Action:        "create",
			},
			shouldValid: false,
			errorMsg:    "ComponentID",
		},
		{
			name: "missing action",
			params: &ComponentInstanceParams{
				InstanceID:    "inst-123",
				ComponentID:   "comp-456",
				ComponentType: "mysql",
			},
			shouldValid: false,
			errorMsg:    "action",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.params.Validate()
			if tc.shouldValid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
				if tc.errorMsg != "" {
					assert.Contains(t, err.Error(), tc.errorMsg)
				}
			}
		})
	}
}

func TestComponentInstanceAction_Run_Success(t *testing.T) {
	// 测试场景：组件实例执行成功应返回正确的结果
	mockClient := plugin.NewMockClientBuilder().Build()

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config: map[string]any{
			"host": "localhost",
			"port": 3306,
		},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.NoError(t, err)

	// Verify output was stored in ShareData using InstanceID as key (ComponentRef not set)
	output, exists := ctx.ShareData().Get("inst-123")
	assert.True(t, exists)
	assert.NotEmpty(t, output)
}

func TestComponentInstanceAction_Run_PluginAPIError(t *testing.T) {
	// 测试场景：Plugin API 调用本身失败（Success=false），
	// 应立即返回错误而不轮询
	mockClient := plugin.NewMockClientBuilder().
		WithExecuteError(
			"mysql-plugin", "create", "mysql", "EXECUTION_FAILED", "Database creation failed",
		).
		Build()

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": 3306},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "plugin API call failed")
	assert.Contains(t, err.Error(), "EXECUTION_FAILED")
}

func TestComponentInstanceAction_MarkFailed_PersistsWhenContextCanceled(t *testing.T) {
	// 测试场景：轮询被 FastFlow 步骤超时取消后，组件失败态仍必须落库。
	// 真实 MySQL store 会拒绝已取消的 ctx；此处模拟同样行为。
	store := newMockActionComponentStore()
	store.failOnCanceled = true
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID: "cmp-es-pending",
		Status:      storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		componentStore: store,
		logger:         zap.NewNop(),
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	ctx := createMockExecuteContextWithCtx(t, canceled, "wf-es", "task-es")

	action.markFailed(ctx, nil, "cmp-es-pending", "context cancelled while polling component cmp-es-pending")

	inst, err := store.GetByComponentID(context.Background(), "cmp-es-pending")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.Contains(t, inst.StatusMessage, "cancelled")
}

func TestResolvePollTimeout_UsesContextDeadlineMargin(t *testing.T) {
	// 测试场景：轮询总时长取 FastFlow 步骤剩余 deadline 的 90%，
	// 使业务侧先超时并返回稳定错误，避免与步骤 ctx 取消抢跑。
	deadline := time.Now().Add(100 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	t.Cleanup(cancel)

	got := resolvePollTimeout(ctx, &ComponentInstanceParams{Timeout: 60})
	assert.InDelta(t, float64(90*time.Second), float64(got), float64(time.Second))
}

func TestResolvePollTimeout_FallsBackWithoutDeadline(t *testing.T) {
	assert.Equal(t, defaultPollTimeout, resolvePollTimeout(context.Background(), nil))
	assert.Equal(t, defaultPollTimeout, resolvePollTimeout(context.Background(), &ComponentInstanceParams{}))
	assert.Equal(t, 1900*time.Second, resolvePollTimeout(
		context.Background(), &ComponentInstanceParams{Timeout: 1900},
	))
}

func TestComponentInstanceAction_MarkAfterHookFailed_PersistsWhenContextCanceled(t *testing.T) {
	// 测试场景：afterCreate hook 失败时 FastFlow 已取消 ctx，组件失败态仍必须落库。
	store := newMockActionComponentStore()
	store.failOnCanceled = true
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID: "cmp-hook",
		Status:      storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		componentStore: store,
		logger:         zap.NewNop(),
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	ctx := createMockExecuteContextWithCtx(t, canceled, "wf-hook", "task-hook")

	action.markAfterHookFailed(ctx, &ComponentInstanceParams{
		ComponentID: "cmp-hook",
		Required:    true,
		HookEvent:   storemodel.HookEventAfterCreate,
	})

	inst, err := store.GetByComponentID(context.Background(), "cmp-hook")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

func TestComponentInstanceAction_Run_PluginAPIError_ShouldMarkFailed(t *testing.T) {
	// 测试场景：Plugin API 返回失败时，组件状态应标记为 failed
	mockClient := plugin.NewMockClientBuilder().
		WithExecuteError(
			"mysql-plugin", "create", "mysql", "EXECUTION_FAILED", "Database creation failed",
		).
		Build()
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-456",
		Name:              "mysql",
		DisplayName:       "MySQL",
		ComponentType:     "mysql",
		Provider:          "mysql-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": 3306},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	assert.Error(t, err)
	inst, getErr := store.GetByComponentID(context.Background(), "comp-456")
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.NotEmpty(t, inst.StatusMessage, "失败时 StatusMessage 应记录错误原因")
}

func TestComponentInstanceAction_Run_OperationNotSupported_Skips(t *testing.T) {
	// 测试场景：插件生命周期不支持某操作
	// （如 cluster 不支持 update）时跳过该步骤，不视为失败。
	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", "update", "cluster", &plugin.ExecuteComponentResponse{
			Success:      false,
			ErrorCode:    "OPERATION_NOT_SUPPORTED",
			ErrorMessage: "operation 'update' is not supported for component type 'cluster'",
		},
	)

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-qgg3qt8v",
		Name:              "cluster",
		DisplayName:       "Cluster",
		ComponentType:     "cluster",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "cluster",
		ComponentID:   "cmp-qgg3qt8v",
		ComponentRef:  "cluster",
		ComponentType: "cluster",
		Action:        "update",
		PluginService: "platform-plugin",
		Config:        map[string]any{},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.NoError(t, err)
	inst, getErr := store.GetByComponentID(context.Background(), "cmp-qgg3qt8v")
	require.NoError(t, getErr)
	// 跳过时不应标记为失败，保持原状态
	assert.NotEqual(t, storemodel.StatusFailed, inst.Status)
}

func TestComponentInstanceAction_Run_DeleteOperationNotSupported_Fails(t *testing.T) {
	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", ActionDelete, "rainbow_app", &plugin.ExecuteComponentResponse{
			Success:      false,
			ErrorCode:    errorCodeOperationNotSupported,
			ErrorMessage: "[OPERATION_NOT_SUPPORTED] 后台暂未支持",
		},
	)

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-rainbow-app",
		Name:              "rainbow-app",
		ComponentType:     "rainbow_app",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeRemove,
		Status:            storemodel.ComponentStatusDeleting,
	})

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}
	params := &ComponentInstanceParams{
		InstanceID:    "rainbow-app",
		ComponentID:   "cmp-rainbow-app",
		ComponentRef:  "rainbow-app",
		ComponentType: "rainbow_app",
		Action:        ActionDelete,
		PluginService: "platform-plugin",
		Config:        map[string]any{},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.Error(t, err)
	assert.Contains(t, err.Error(), errorCodeOperationNotSupported)
	inst, getErr := store.GetByComponentID(context.Background(), "cmp-rainbow-app")
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.Equal(t, "[OPERATION_NOT_SUPPORTED] 后台暂未支持", inst.StatusMessage)
}

func TestComponentInstanceAction_Run_OperationNotSupported_FallbackGetMergesPersistedOutput(
	t *testing.T,
) {
	// 测试场景：update 不支持时回退到 get，
	// 应将组件已持久化的 OutputValues 合并进 get 的 config。
	// 前置条件：组件是 update 场景，DB 中已有 OutputValues.private_ipv4_address。
	// 预期结果：fallback get 请求携带 private_ipv4_address，供下游模板继续引用。
	getOutput, err := structpb.NewStruct(map[string]any{
		"private_ipv4_address": "127.0.0.8",
	})
	require.NoError(t, err)

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:      false,
				ErrorCode:    errorCodeOperationNotSupported,
				ErrorMessage: "operation 'update' is not supported for component type 'clb'",
			},
			{
				Success: true,
				Output:  getOutput,
			},
		},
	}

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-clb-001",
		Name:              "bkenv_test_clb",
		DisplayName:       "负载均衡 CLB",
		ComponentType:     "clb",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		Status:            storemodel.StatusDeploying,
		OutputValues: storemodel.JSON(
			"{\"application_id\":\"app-123\",\"private_ipv4_address\":\"127.0.0.8\"}",
		),
	})

	action := &ComponentInstanceAction{
		pluginClient:   spyClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "bkenv_test_clb",
		ComponentID:   "cmp-clb-001",
		ComponentRef:  "bkenv_test_clb",
		ComponentType: "clb",
		Action:        "update",
		PluginService: "platform-plugin",
		Config: map[string]any{
			"name": "demo-clb",
		},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err = action.Run(ctx, params)

	require.NoError(t, err)
	require.Len(t, spyClient.requests, 2)
	assert.Equal(t, ActionGet, spyClient.requests[1].Action)
	require.NotNil(t, spyClient.requests[1].Config)
	assert.Equal(t, "127.0.0.8", spyClient.requests[1].Config.AsMap()["private_ipv4_address"])

	raw, ok := ctx.ShareData().GetString("bkenv_test_clb")
	require.True(t, ok)
	assert.Contains(t, raw, "private_ipv4_address")
}

func TestComponentInstanceAction_Run_CreateMergesPersistedOutputIntoConfig(t *testing.T) {
	// 测试场景：重新发布 create 动作时，
	// 组件已持久化的 cluster_id 应合并进插件请求配置。
	// 前置条件：上次创建集群失败后 DB 中已有 OutputValues.cluster_id，
	// 组件仍有待部署变更。
	// 输入数据：本次 create 配置不包含 cluster_id，仅包含创建表单字段。
	// 预期结果：插件 create 请求携带 cluster_id，
	// cluster 插件可据此跳过 BCS create_cluster。
	createOutput, err := structpb.NewStruct(map[string]any{
		"cluster_id": "BCS-K8S-16026",
		"status": map[string]any{
			"ready": true,
			"phase": "RUNNING",
		},
	})
	require.NoError(t, err)

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				Output:         createOutput,
			},
		},
	}

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-cluster-001",
		Name:              "bkenv_test_cluster",
		DisplayName:       "BCS 集群",
		ComponentType:     "cluster",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusFailed,
		OutputValues:      storemodel.JSON(`{"cluster_id":"BCS-K8S-16026","task_id":"task-1"}`),
	})

	action := &ComponentInstanceAction{
		pluginClient:   spyClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "bkenv_test_cluster",
		ComponentID:   "cmp-cluster-001",
		ComponentRef:  "cluster",
		ComponentType: "cluster",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"instance_type": "managed",
			"project_id":    "project-1",
			"business_id":   "100148",
			"cluster_name":  "joeecai-test",
		},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err = action.Run(ctx, params)

	require.NoError(t, err)
	require.Len(t, spyClient.requests, 1)
	require.NotNil(t, spyClient.requests[0].Config)
	config := spyClient.requests[0].Config.AsMap()
	assert.Equal(t, "BCS-K8S-16026", config["cluster_id"])
	assert.NotContains(t, config, "status")
}

func TestComponentInstanceAction_Run_MergesPersistedOutputIntoShareData(t *testing.T) {
	// 测试场景：create/update/get 成功后写入 ShareData 时，
	// 应以历史 OutputValues 为基底并覆盖本次输出。
	// 前置条件：DB 中已有 private_ipv4_address，本次 update 仅返回 application_status。
	// 预期结果：下游拿到的 ShareData 同时包含 private_ipv4_address
	// 和 application_status。
	partialOutput, err := structpb.NewStruct(map[string]any{
		"application_status": "completed",
	})
	require.NoError(t, err)

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				Output:         partialOutput,
			},
		},
	}

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-clb-002",
		Name:              "bkenv_test_clb",
		DisplayName:       "负载均衡 CLB",
		ComponentType:     "clb",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		Status:            storemodel.StatusDeploying,
		OutputValues: storemodel.JSON(
			"{\"private_ipv4_address\":\"127.0.0.9\",\"load_balancer_id\":\"lb-123\"}",
		),
	})

	action := &ComponentInstanceAction{
		pluginClient:   spyClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "bkenv_test_clb",
		ComponentID:   "cmp-clb-002",
		ComponentRef:  "bkenv_test_clb",
		ComponentType: "clb",
		Action:        "update",
		PluginService: "platform-plugin",
		Config:        map[string]any{"name": "demo-clb"},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err = action.Run(ctx, params)

	require.NoError(t, err)
	raw, ok := ctx.ShareData().GetString("bkenv_test_clb")
	require.True(t, ok)

	var output map[string]any
	err = json.Unmarshal([]byte(raw), &output)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.9", output["private_ipv4_address"])
	assert.Equal(t, "lb-123", output["load_balancer_id"])
	assert.Equal(t, "completed", output["application_status"])
}

func TestComponentInstanceAction_Run_GetWithoutOutput_PublishesPersistedOutput(t *testing.T) {
	// 测试场景：create/update/get 成功但本次无 output 时，
	// 也应将历史 OutputValues 写入 ShareData。
	// 前置条件：get 动作成功返回，但 Output 为空；DB 中已有持久化输出。
	// 预期结果：下游仍可读取 private_ipv4_address。
	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
			},
		},
	}

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-clb-003",
		Name:              "bkenv_test_clb",
		DisplayName:       "负载均衡 CLB",
		ComponentType:     "clb",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		Status:            storemodel.StatusDeploying,
		OutputValues:      storemodel.JSON(`{"private_ipv4_address":"127.0.0.10"}`),
	})

	action := &ComponentInstanceAction{
		pluginClient:   spyClient,
		componentStore: store,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "bkenv_test_clb",
		ComponentID:   "cmp-clb-003",
		ComponentRef:  "bkenv_test_clb",
		ComponentType: "clb",
		Action:        "get",
		PluginService: "platform-plugin",
		Config:        map[string]any{"name": "demo-clb"},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.NoError(t, err)
	raw, ok := ctx.ShareData().GetString("bkenv_test_clb")
	require.True(t, ok)
	assert.Contains(t, raw, "127.0.0.10")
}

func TestComponentInstanceAction_PersistPartialOutput_MergesApplyOrderIDAndStatus(t *testing.T) {
	// 测试场景：异步轮询只返回最新工单状态时，
	// 持久化 OutputValues 不能丢失已记录的申领工单 ID。
	// 前置条件：Create 已写入 order_id，后续 Get 仅返回 order_status。
	// 预期结果：OutputValues 同时保留 order_id 并更新 order_status。
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-cvm-001",
		Name:              "bkenv_test_cvm",
		DisplayName:       "腾讯云 CVM",
		ComponentType:     "cvm",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
		OutputValues:      storemodel.JSON(`{"order_id":12345,"order_status":"pending"}`),
	})

	statusOutput, err := structpb.NewStruct(map[string]any{
		"order_status": "RUNNING",
	})
	require.NoError(t, err)

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}
	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-cvm-001",
		ComponentID:   "cmp-cvm-001",
		ComponentRef:  "cvm",
		ComponentType: "cvm",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
	}

	action.persistPartialOutput(ctx, nil, params, &plugin.ExecuteComponentResponse{
		Success: true,
		Output:  statusOutput,
	})

	inst, err := store.GetByComponentID(context.Background(), "cmp-cvm-001")
	require.NoError(t, err)
	var output map[string]any
	err = json.Unmarshal(inst.OutputValues, &output)
	require.NoError(t, err)
	assert.Equal(t, float64(12345), output["order_id"])
	assert.Equal(t, "RUNNING", output["order_status"])
}

func TestComponentInstanceAction_Rollback_OperationNotSupported_Skips(t *testing.T) {
	// 测试场景：回滚时插件返回 OPERATION_NOT_SUPPORTED 则跳过回滚，不视为失败
	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", "delete", "cluster", &plugin.ExecuteComponentResponse{
			Success:      false,
			ErrorCode:    "OPERATION_NOT_SUPPORTED",
			ErrorMessage: "rollback/delete not supported for component type 'cluster'",
		},
	)

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "cluster",
		ComponentID:   "cmp-qgg3qt8v",
		ComponentType: "cluster",
		Action:        "create",
		PluginService: "platform-plugin",
		Config:        map[string]any{},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Rollback(ctx, params)

	require.NoError(t, err)
}

func TestComponentInstanceAction_Run_ComponentNeverReady(t *testing.T) {
	// 测试场景：API 调用成功（Success=true）但组件始终未就绪
	// （ComponentReady=false），应在 context 超时后返回错误。
	mockClient := plugin.NewMockClient()
	// create returns Success=true but ComponentReady=false
	mockClient.SetExecuteResponse("mysql-plugin", "create", "mysql", &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: "Provisioning",
	})
	// get also returns Success=true but ComponentReady=false
	mockClient.SetExecuteResponse("mysql-plugin", "get", "mysql", &plugin.ExecuteComponentResponse{
		Success:          true,
		ComponentReady:   false,
		ComponentPhase:   "Provisioning",
		ComponentMessage: "Still provisioning",
	})

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": 3306},
	}

	// Use a short-lived context so the poll exits quickly
	shortCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ctx := createMockExecuteContextWithCtx(t, shortCtx, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cancelled")
}

func TestComponentInstanceAction_Run_PollStopsOnFailedPhase(t *testing.T) {
	// 测试场景：插件 Get 返回 ComponentReady=false 但 Phase=failed 时，
	// 轮询应立即结束并向上返回失败，而不是继续卡在部署中。
	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse("clb-plugin", "create", "clb", &plugin.ExecuteComponentResponse{
		Success:          true,
		ComponentReady:   false,
		ComponentPhase:   "pending",
		ComponentMessage: "CLB application pending approval",
	})
	mockClient.SetExecuteResponse("clb-plugin", "get", "clb", &plugin.ExecuteComponentResponse{
		Success:          true,
		ComponentReady:   false,
		ComponentPhase:   "failed",
		ComponentMessage: "CLB delivery error: deliver_error",
	})

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-clb-001",
		ComponentID:   "comp-clb-001",
		ComponentType: "clb",
		Action:        "create",
		PluginService: "clb-plugin",
		Config:        map[string]any{"application_id": "000004ky"},
	}

	shortCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	ctx := createMockExecuteContextWithCtx(t, shortCtx, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed")
	assert.Contains(t, err.Error(), "deliver_error")
}

func TestClassifyPollResponse(t *testing.T) {
	testCases := []struct {
		name             string
		resp             *plugin.ExecuteComponentResponse
		execErr          error
		expectedDecision pollDecision
		expectedErr      string
	}{
		{
			name:             "exec error should retry",
			execErr:          errors.New("temporary network error"),
			expectedDecision: pollDecisionRetry,
		},
		{
			name:             "nil response should retry",
			expectedDecision: pollDecisionRetry,
		},
		{
			name: "unsuccessful response should retry",
			resp: &plugin.ExecuteComponentResponse{
				Success:      false,
				ErrorCode:    "TEMPORARY",
				ErrorMessage: "temporary backend issue",
			},
			expectedDecision: pollDecisionRetry,
		},
		{
			name: "unsuccessful failed phase should stop polling",
			resp: &plugin.ExecuteComponentResponse{
				Success:          false,
				ComponentReady:   false,
				ComponentPhase:   "Failed",
				ComponentMessage: "备货异常",
			},
			expectedDecision: pollDecisionFailed,
			expectedErr:      "备货异常",
		},
		{
			name: "ready response should succeed",
			resp: &plugin.ExecuteComponentResponse{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "ready",
			},
			expectedDecision: pollDecisionSuccess,
		},
		{
			name: "failed phase should stop polling",
			resp: &plugin.ExecuteComponentResponse{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "failed",
				ComponentMessage: "CLB delivery error: deliver_error",
			},
			expectedDecision: pollDecisionFailed,
			expectedErr:      "deliver_error",
		},
		{
			name: "pending phase should keep waiting",
			resp: &plugin.ExecuteComponentResponse{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "pending",
				ComponentMessage: "still provisioning",
			},
			expectedDecision: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := classifyPollResponse("comp-123", tc.resp, tc.execErr)
			assert.Equal(t, tc.expectedDecision, decision)
			if tc.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr)
			}
		})
	}
}

func TestIsFailedComponentPhase(t *testing.T) {
	testCases := []struct {
		phase    string
		expected bool
	}{
		{phase: "failed", expected: true},
		{phase: " Error ", expected: true},
		{phase: "canceled", expected: true},
		{phase: "rejected", expected: true},
		{phase: "pending", expected: false},
		{phase: "running", expected: false},
		{phase: "", expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.phase, func(t *testing.T) {
			assert.Equal(t, tc.expected, isFailedComponentPhase(tc.phase))
		})
	}
}

func TestComponentInstanceAction_Run_PollSucceedsAfterRetry(t *testing.T) {
	// 测试场景：初始执行 API 成功但组件未就绪，
	// 轮询第 3 次 get 返回 ComponentReady=true。
	// 前置条件：create 返回 Success=true, ComponentReady=false，
	// get 前 2 次返回 ComponentReady=false，第 3 次返回 ComponentReady=true。
	// 预期结果：Run 成功完成并将 output 写入 ShareData

	successOutput, _ := structpb.NewStruct(map[string]any{
		"host":   "mysql-svc.default",
		"port":   float64(3306),
		"status": "ready",
	})

	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse("mysql-plugin", "create", "mysql", &plugin.ExecuteComponentResponse{
		Success:          true,
		ComponentReady:   false,
		ComponentPhase:   "Provisioning",
		ComponentMessage: "Provisioning in progress",
	})
	mockClient.SetExecuteResponseSeq(
		"mysql-plugin", "get", "mysql", []*plugin.ExecuteComponentResponse{
			{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "Provisioning",
				ComponentMessage: "Still provisioning",
			},
			{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "Provisioning",
				ComponentMessage: "Almost done",
			},
			{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "ready",
				Output:         successOutput,
				DurationMS:     500,
				InstanceID:     "inst-001",
			},
		},
	)

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": float64(3306)},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Run(ctx, params)

	require.NoError(t, err)

	// Verify output was stored in ShareData
	raw, ok := ctx.ShareData().GetString("mysql")
	require.True(t, ok)
	var output map[string]any
	err = json.Unmarshal([]byte(raw), &output)
	require.NoError(t, err)
	assert.Equal(t, "mysql-svc.default", output["host"])
	assert.Equal(t, float64(3306), output["port"])
}

func TestComponentInstanceAction_pollForCompletion_ReadyBeforeFirstInterval_ShouldSucceed(
	t *testing.T,
) {
	// 测试场景：组件在首次 Get 时已就绪，
	// pollForCompletion 应立即探测并成功返回
	// 前置条件：轮询上下文短于默认 10s 轮询间隔，插件首次 Get 返回 Ready=true
	// 输入数据：创建后的组件轮询请求
	// 预期结果：无需等待第一个 ticker 周期，立即返回成功响应

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "RUNNING",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"component_type": "cluster",
		"cluster_id":     "BCS-K8S-00001",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-cluster",
		ComponentType: "cluster",
		Config:        configStruct,
		TaskID:        "workflow-1",
		InstanceType:  "managed",
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-cluster",
		ComponentID: "comp-cluster",
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	resp, err := action.pollForCompletion(ctx, nil, origReq, params)

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Len(t, spyClient.requests, 1)
	assert.Equal(t, ActionGet, spyClient.requests[0].Action)
	assert.Equal(t, "RUNNING", resp.ComponentPhase)
}

func TestComponentInstanceAction_pollForCompletion_PreservesInstanceTypeInGetRequest(t *testing.T) {
	// 测试场景：pollForCompletion 发起 ActionGet 请求时，
	// 应保留原始请求中的 InstanceType
	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "ready",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"component_type": "mysql",
		"name":           "imported-mysql",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "mysql-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Config:        configStruct,
		TaskID:        "workflow-1",
		Timeout:       30,
		InstanceType:  "imported",
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-123",
		ComponentID: "comp-456",
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	resp, err := action.pollForCompletion(ctx, nil, origReq, params)

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Len(t, spyClient.requests, 1)
	assert.Equal(t, ActionGet, spyClient.requests[0].Action)
	assert.Equal(t, "imported", spyClient.requests[0].InstanceType)
}

func TestComponentInstanceAction_pollForCompletion_ShouldBoundGetRequestByPollRequestTimeout(
	t *testing.T,
) {
	// 测试场景：轮询发起的 Get 请求应使用 get 动作自身的超时，
	// 而不是沿用异步 create 的总时长预算（DBM 工单类模板配到 1900s）。
	// 前置条件：原始 create 请求 Timeout=1900，参数携带 PollRequestTimeout=30
	// 预期结果：Get 请求 Timeout=30；单次 Get 挂起时可快速失败并进入下一轮重试，
	// 而不是一次调用吃掉整轮轮询预算。
	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "ready",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"cluster_name": "dbm-es",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-es",
		ComponentType: "es",
		Config:        configStruct,
		TaskID:        "workflow-1",
		Timeout:       1900,
		InstanceType:  "managed",
	}

	params := &ComponentInstanceParams{
		InstanceID:         "inst-es",
		ComponentID:        "comp-es",
		Timeout:            1900,
		PollRequestTimeout: 30,
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	_, err = action.pollForCompletion(ctx, nil, origReq, params)

	require.NoError(t, err)
	require.Len(t, spyClient.requests, 1)
	assert.Equal(t, ActionGet, spyClient.requests[0].Action)
	assert.EqualValues(t, 30, spyClient.requests[0].Timeout)
}

func TestComponentInstanceAction_pollForCompletion_ShouldFallBackToActionTimeoutForGetRequest(
	t *testing.T,
) {
	// 测试场景：模板未声明 get 动作超时时，轮询请求沿用原动作超时，保持既有行为。
	// 前置条件：原始 create 请求 Timeout=120，参数未设置 PollRequestTimeout
	// 预期结果：Get 请求 Timeout=120
	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:        true,
				ComponentReady: true,
				ComponentPhase: "ready",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"name": "demo-target-group",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ComponentID:   "comp-tg",
		ComponentType: "target_group",
		Config:        configStruct,
		TaskID:        "workflow-1",
		Timeout:       120,
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-tg",
		ComponentID: "comp-tg",
		Timeout:     120,
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	_, err = action.pollForCompletion(ctx, nil, origReq, params)

	require.NoError(t, err)
	require.Len(t, spyClient.requests, 1)
	assert.EqualValues(t, 120, spyClient.requests[0].Timeout)
}

func TestComponentInstanceAction_pollForCompletion_TerminalPhaseFailed_ShouldStopPolling(
	t *testing.T,
) {
	// 测试场景：轮询时组件返回 failed 终态，应立即停止轮询并返回错误
	// 前置条件：组件 Create 返回 Ready=false，轮询 Get 返回 Phase=failed
	// 预期结果：不再继续轮询，返回包含 failed 信息的错误

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "failed",
				ComponentMessage: "install failed: timed out",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"component_type": "helm_release",
		"release_name":   "my-app",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-789",
		ComponentType: "helm_release",
		Config:        configStruct,
		TaskID:        "workflow-1",
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-123",
		ComponentID: "comp-789",
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	resp, err := action.pollForCompletion(ctx, nil, origReq, params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "entered failed phase")
	assert.Contains(t, err.Error(), "failed")
	assert.NotNil(t, resp)
	assert.Equal(t, "failed", resp.ComponentPhase)
	// 只应调用一次 Get，不应继续轮询
	assert.Len(t, spyClient.requests, 1)
}

func TestComponentInstanceAction_pollForCompletion_TerminalPhaseSuperseded_ShouldStopPolling(
	t *testing.T,
) {
	// 测试场景：轮询时组件返回 superseded 终态，应立即停止轮询并返回错误
	// 前置条件：组件 Get 返回 Phase=superseded
	// 预期结果：不再继续轮询，返回包含 superseded 信息的错误

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "superseded",
				ComponentMessage: "Release has been superseded",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"component_type": "helm_release",
		"release_name":   "my-app",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-789",
		ComponentType: "helm_release",
		Config:        configStruct,
		TaskID:        "workflow-1",
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-123",
		ComponentID: "comp-789",
	}

	pollCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	resp, err := action.pollForCompletion(ctx, nil, origReq, params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "superseded")
	assert.Nil(t, resp)
	assert.Len(t, spyClient.requests, 1)
}

func TestComponentInstanceAction_pollForCompletion_ProgressingPhase_ShouldContinuePolling(
	t *testing.T,
) {
	// 测试场景：轮询时组件返回 progressing 非终态，
	// 应继续轮询而不是立即报错
	// 前置条件：Get 返回 Phase=progressing, Ready=false
	// 预期结果：不应返回 "terminal failure phase" 错误，
	// 而是继续轮询（最终超时）
	// 注意：由于轮询间隔 10s，测试仅验证 progressing 不触发终态中断

	spyClient := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success:          true,
				ComponentReady:   false,
				ComponentPhase:   "progressing",
				ComponentMessage: "waiting for resources",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: spyClient,
	}

	configStruct, err := structpb.NewStruct(map[string]any{
		"component_type": "helm_release",
		"release_name":   "my-app",
	})
	require.NoError(t, err)

	origReq := &plugin.ExecuteComponentRequest{
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		ProviderType:  "system",
		ComponentID:   "comp-789",
		ComponentType: "helm_release",
		Config:        configStruct,
		TaskID:        "workflow-1",
	}

	params := &ComponentInstanceParams{
		InstanceID:  "inst-123",
		ComponentID: "comp-789",
	}

	// 短超时：只要 progressing 不触发终态中断即可。
	// 该上下文短于默认轮询间隔，确保只验证首次立即探测的 progressing 响应。
	pollCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ctx := createMockExecuteContextWithCtx(t, pollCtx, "workflow-1", "task-1")
	_, err = action.pollForCompletion(ctx, nil, origReq, params)

	// 应该超时，而不是 "terminal failure phase" 错误
	assert.Error(t, err)
	assert.NotContains(t, err.Error(), "terminal failure phase")
	// 第一次 Get 应被调用
	assert.GreaterOrEqual(t, len(spyClient.requests), 1)
}

func TestIsTerminalPhase(t *testing.T) {
	tests := []struct {
		phase string
		want  bool
	}{
		{"failed", true},
		{"superseded", true},
		{"progressing", false},
		{"deployed", false},
		{"pending", false},
		{"terminating", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.phase, func(t *testing.T) {
			assert.Equal(t, tt.want, isTerminalPhase(tt.phase))
		})
	}
}

func TestComponentInstanceAction_Run_InvalidParams(t *testing.T) {
	// 测试场景：无效参数应返回错误
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	testCases := []struct {
		name   string
		params any
	}{
		{
			name:   "nil params",
			params: nil,
		},
		{
			name:   "wrong type params",
			params: &struct{ Name string }{Name: "test"},
		},
		{
			name: "invalid params",
			params: &ComponentInstanceParams{
				InstanceID: "inst-123",
				// Missing required fields
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := createMockExecuteContext(t, "workflow-1", "task-1")
			err := action.Run(ctx, tc.params)
			assert.Error(t, err)
		})
	}
}

func TestComponentInstanceAction_Rollback_Success(t *testing.T) {
	// 测试场景：组件实例回滚成功
	mockClient := plugin.NewMockClient()

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": 3306},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Rollback(ctx, params)

	require.NoError(t, err)
}

func TestComponentInstanceAction_Rollback_PluginError(t *testing.T) {
	// 测试场景：Plugin 回滚失败应返回错误
	mockClient := plugin.NewMockClientBuilder().
		Build()

	// Configure rollback error (rollback uses ExecuteComponent with action "delete")
	mockClient.SetExecuteResponse("mysql-plugin", "delete", "mysql", &plugin.ExecuteComponentResponse{
		Success:      false,
		ErrorCode:    "ROLLBACK_FAILED",
		ErrorMessage: "Resource in use",
	})

	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": 3306},
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	err := action.Rollback(ctx, params)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ROLLBACK_FAILED")
}

func TestComponentInstanceAction_Run_NoPendingChanges_SkipExecution(t *testing.T) {
	// 测试场景：组件 HasPendingChanges=false 时跳过 plugin 执行，
	// 但将 DB 中已有的 OutputValues 写入 ShareData。
	// 前置条件：componentStore 中存在已部署的组件实例，
	// HasPendingChanges=false，OutputValues 非空
	// 预期结果：不调用 plugin，ShareData 中包含已有的 OutputValues

	store := newMockActionComponentStore()
	existingOutput := map[string]any{"host": "mysql-svc.default", "port": float64(3306)}
	outputJSON, _ := json.Marshal(existingOutput)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-mysql-001",
		Name:              "mysql",
		HasPendingChanges: false, // No pending changes
		OutputValues:      storemodel.JSON(outputJSON),
	})

	// Use a mock client that would fail if called — verifying plugin is NOT invoked
	mockClient := plugin.NewMockClientBuilder().
		WithExecuteError(
			"mysql-plugin", "create", "mysql", "SHOULD_NOT_BE_CALLED", "Plugin should not be called",
		).
		Build()

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-mysql-001",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": float64(3306)},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)

	// Verify existing OutputValues were published to ShareData
	raw, ok := ctx.ShareData().GetString("mysql")
	require.True(t, ok, "ShareData should contain mysql key")

	var output map[string]any
	err = json.Unmarshal([]byte(raw), &output)
	require.NoError(t, err)
	assert.Equal(t, "mysql-svc.default", output["host"])
	assert.Equal(t, float64(3306), output["port"])
}

func TestComponentInstanceAction_Run_NoPendingChanges_EmptyOutput(t *testing.T) {
	// 测试场景：组件 HasPendingChanges=false 且 OutputValues 为空时，
	// 跳过执行且不写 ShareData
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-empty-001",
		Name:              "empty",
		HasPendingChanges: false,
		OutputValues:      nil, // No existing output
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-empty",
		ComponentID:   "comp-empty-001",
		ComponentRef:  "empty",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{},
	}

	err := action.Run(ctx, params)
	assert.NoError(t, err)

	// ShareData should NOT contain the key
	_, ok := ctx.ShareData().GetString("empty")
	assert.False(t, ok, "ShareData should not contain key for component with no output")
}

func TestComponentInstanceAction_Run_HasPendingChanges_ExecutesPlugin(t *testing.T) {
	// 测试场景：组件 HasPendingChanges=true 时正常执行 plugin
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-pending-001",
		Name:              "pending",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
	})

	mockClient := plugin.NewMockClient()
	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-pending",
		ComponentID:   "comp-pending-001",
		ComponentRef:  "pending",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": float64(3306)},
	}

	err := action.Run(ctx, params)
	// Plugin mock returns success by default
	assert.NoError(t, err)
}

func TestComponentInstanceAction_Run_NoComponentStore_ExecutesPlugin(t *testing.T) {
	// 测试场景：没有 componentStore 时应正常执行 plugin（向后兼容）
	mockClient := plugin.NewMockClient()
	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: nil, // No store
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-no-store",
		ComponentID:   "comp-no-store",
		ComponentRef:  "no-store",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": float64(3306)},
	}

	err := action.Run(ctx, params)
	assert.NoError(t, err)
}

// ==================== Variable Rendering (RunBefore) Tests ====================

func TestComponentInstanceAction_RunBefore_RenderUpstreamOutput(t *testing.T) {
	// 测试场景：RunBefore 应将上游组件的输出渲染到当前组件的 Config 中
	// 前置条件：ShareData 中存在上游组件 "mysql" 的输出
	// {"host":"mysql-svc","port":"3306"}
	// 输入数据：当前组件 Config 包含转义后的模板 \{\{ .mysql.host \}\}
	// 预期结果：Config 中的模板被渲染为实际值 "mysql-svc"

	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-redis")

	// Simulate upstream mysql component output in ShareData
	mysqlOutput := map[string]any{"host": "mysql-svc", "port": "3306", "database": "mydb"}
	mysqlJSON, _ := json.Marshal(mysqlOutput)
	_ = ctx.ShareData().Set(ctx.Context(), "mysql", string(mysqlJSON))

	// Config uses escaped template delimiters
	// (as produced by EscapeTemplateDelimiters in buildDAGFromSteps)
	params := &ComponentInstanceParams{
		InstanceID:    "inst-redis",
		ComponentID:   "comp-redis-001",
		ComponentRef:  "redis",
		ComponentType: "redis",
		Action:        "create",
		PluginService: "redis-plugin",
		Dependencies:  []string{"mysql"},
		Config: map[string]any{
			"master_host": `\{\{ .mysql.host \}\}`,
			"master_port": `\{\{ .mysql.port \}\}`,
			"db_name":     `\{\{ .mysql.database \}\}`,
			"local_port":  float64(6379), // Non-template value should remain unchanged
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	// Verify templates were rendered with upstream values
	assert.Equal(t, "mysql-svc", params.Config["master_host"])
	assert.Equal(t, "3306", params.Config["master_port"])
	assert.Equal(t, "mydb", params.Config["db_name"])
	assert.Equal(t, float64(6379), params.Config["local_port"])
}

// TestComponentInstanceAction_RunBefore_RendersNestedTemplateFromDependency 覆盖 AC-005：
// 嵌套在数组元素字段 / 对象套对象里的平台模板，在组件动作执行前必须被平台模板引擎
// 渲染成依赖输出的业务值，插件收到的是解析后的 VIP 而不是模板或 \{\{ 残留。
func TestComponentInstanceAction_RunBefore_RendersNestedTemplateFromDependency(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-udns")

	clbOutput, _ := json.Marshal(map[string]any{"private_ipv4_address": "10.10.0.88"})
	_ = ctx.ShareData().Set(ctx.Context(), "bkenv_test_clb", string(clbOutput))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-udns",
		ComponentID:   "comp-udns-001",
		ComponentRef:  "udns",
		ComponentType: "udns",
		Action:        "create",
		PluginService: "platform-plugin",
		Dependencies:  []string{"bkenv_test_clb"},
		Config: map[string]any{
			"sub_domain": "hello",
			"config": []any{
				map[string]any{
					"content": `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`,
					"route":   "0-0-0",
				},
			},
			"meta": map[string]any{
				"extra": map[string]any{
					"url": `http://\{\{ .bkenv_test_clb.private_ipv4_address \}\}:8080`,
				},
			},
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	records, ok := params.Config["config"].([]any)
	require.True(t, ok)
	record, ok := records[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "10.10.0.88", record["content"])
	assert.Equal(t, "0-0-0", record["route"])

	meta, ok := params.Config["meta"].(map[string]any)
	require.True(t, ok)
	extra, ok := meta["extra"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "http://10.10.0.88:8080", extra["url"])
}

// TestComponentInstanceAction_RunBefore_UnescapesWhenRenderingSkipped 覆盖 F-003：
// 无依赖、无渲染上下文的步骤会跳过渲染，但仍必须完成反转义，
// 不得把编排引擎转义后的 \{\{ 残留透传给插件；context 亦须同步还原。
func TestComponentInstanceAction_RunBefore_UnescapesWhenRenderingSkipped(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-standalone")

	params := &ComponentInstanceParams{
		InstanceID:    "inst-standalone",
		ComponentID:   "comp-standalone-001",
		ComponentRef:  "standalone",
		ComponentType: "namespace",
		Action:        "create",
		PluginService: "platform-plugin",
		Config: map[string]any{
			"literal": `\{\{ not_a_reference \}\}`,
			"config": []any{
				map[string]any{"content": `\{\{ literal_nested \}\}`},
			},
		},
		Context: map[string]string{"tpl_field": `\{\{ .mysql.host \}\}`},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	assert.Equal(t, "{{ not_a_reference }}", params.Config["literal"])
	records, ok := params.Config["config"].([]any)
	require.True(t, ok)
	record, ok := records[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "{{ literal_nested }}", record["content"])
	assert.Equal(t, "{{ .mysql.host }}", params.Context["tpl_field"])
}

func TestComponentInstanceAction_RunBefore_UsesInstanceNameDependencies(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-app")

	udnsOutput, _ := json.Marshal(map[string]any{"full_domain": "api.example.com"})
	_ = ctx.ShareData().Set(ctx.Context(), "udns_api", string(udnsOutput))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-app",
		ComponentID:   "comp-app-001",
		ComponentRef:  "app_name",
		ComponentType: "app",
		Action:        "create",
		PluginService: "app-plugin",
		Dependencies:  []string{"udns_api"},
		Config: map[string]any{
			"host": `\{\{ .udns_api.full_domain \}\}`,
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)
	assert.Equal(t, "api.example.com", params.Config["host"])
}

func TestComponentInstanceAction_RunBefore_MultipleUpstreams(t *testing.T) {
	// 测试场景：RunBefore 应支持引用多个上游组件的输出
	// 前置条件：ShareData 中存在 "mysql" 和 "redis" 两个上游组件的输出
	// 预期结果：Config 中同时引用 mysql 和 redis 的模板值被正确渲染

	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-app")

	// Upstream mysql output
	mysqlOutput, _ := json.Marshal(map[string]any{"host": "mysql-svc", "port": "3306"})
	_ = ctx.ShareData().Set(ctx.Context(), "mysql", string(mysqlOutput))

	// Upstream redis output
	redisOutput, _ := json.Marshal(map[string]any{"host": "redis-svc", "port": "6379"})
	_ = ctx.ShareData().Set(ctx.Context(), "redis", string(redisOutput))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-app",
		ComponentID:   "comp-app-001",
		ComponentRef:  "app",
		ComponentType: "app",
		Action:        "create",
		PluginService: "app-plugin",
		Dependencies:  []string{"mysql", "redis"},
		Config: map[string]any{
			"db_url":    `\{\{ .mysql.host \}\}:\{\{ .mysql.port \}\}`,
			"cache_url": `\{\{ .redis.host \}\}:\{\{ .redis.port \}\}`,
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	assert.Equal(t, "mysql-svc:3306", params.Config["db_url"])
	assert.Equal(t, "redis-svc:6379", params.Config["cache_url"])
}

func TestComponentInstanceAction_RunBefore_TransitiveDependencies(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-deployment")

	clusterOutput, _ := json.Marshal(map[string]any{"cluster_id": "BCS-K8S-00001"})
	_ = ctx.ShareData().Set(ctx.Context(), "cluster", string(clusterOutput))

	namespaceOutput, _ := json.Marshal(map[string]any{"name": "default"})
	_ = ctx.ShareData().Set(ctx.Context(), "namespace", string(namespaceOutput))

	params := &ComponentInstanceParams{
		InstanceID:         "inst-deployment",
		ComponentID:        "comp-deployment-001",
		ComponentRef:       "deployment",
		ComponentType:      "deployment",
		Action:             "create",
		PluginService:      "platform-plugin",
		Dependencies:       []string{"namespace"},
		RenderDependencies: []string{"namespace", "cluster"},
		Config: map[string]any{
			"cluster_id": `\{\{ .cluster.cluster_id \}\}`,
			"namespace":  `\{\{ .namespace.name \}\}`,
			"name":       "nginx-default",
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	assert.Equal(t, "BCS-K8S-00001", params.Config["cluster_id"])
	assert.Equal(t, "default", params.Config["namespace"])
}

func TestComponentInstanceAction_RunBefore_UsesPersistedRenderDataWithoutShareData(t *testing.T) {
	// 测试场景：当前任务未执行依赖步骤时，
	// 应回退使用持久化 render_data 渲染模板
	// 前置条件：ShareData 中没有 cluster / bkenv_test_ns，但 params 已携带 render_data
	// 预期结果：cluster_id 和 namespace 仍能被正确渲染

	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-helm")

	params := &ComponentInstanceParams{
		InstanceID:         "inst-helm",
		ComponentID:        "comp-helm-001",
		ComponentRef:       "my_release",
		ComponentType:      "helm_release",
		Action:             "update",
		PluginService:      "platform-plugin",
		RenderDependencies: []string{"bkenv_test_ns", "cluster"},
		RenderData: map[string]any{
			"cluster": map[string]any{
				"cluster_id": "BCS-K8S-00001",
			},
			"bkenv_test_ns": map[string]any{
				"name": "bkenv-test-ns",
			},
		},
		Config: map[string]any{
			"cluster_id": `\{\{ .cluster.cluster_id \}\}`,
			"namespace":  `\{\{ .bkenv_test_ns.name \}\}`,
			"chart":      "demo-chart",
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	assert.Equal(t, "BCS-K8S-00001", params.Config["cluster_id"])
	assert.Equal(t, "bkenv-test-ns", params.Config["namespace"])
	assert.Equal(t, "demo-chart", params.Config["chart"])
}

func TestComponentInstanceAction_RunBefore_ExplicitEmptyRenderDepsDoesNotUseSchedulingPredecessor(t *testing.T) {
	action := &ComponentInstanceAction{pluginClient: plugin.NewMockClient()}
	ctx := createMockExecuteContext(t, "workflow-1", "task-deployment")
	require.NoError(t, ctx.ShareData().Set(ctx.Context(), "upstream", `{"value":"workflow"}`))

	for _, tt := range []struct {
		name string
		deps []string
		want string
	}{
		{"未设置时回退到调度前驱", nil, "workflow"},
		{"显式为空时用已冻结的渲染数据", []string{}, "snapshot"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			params := &ComponentInstanceParams{
				Dependencies:       []string{"upstream"},
				RenderDependencies: tt.deps,
				RenderData:         map[string]any{"upstream": map[string]any{"value": "snapshot"}},
				Config:             map[string]any{"value": "{{ .upstream.value }}"},
			}
			require.NoError(t, action.RunBefore(ctx, params))
			assert.Equal(t, tt.want, params.Config["value"])
		})
	}
}

func TestComponentInstanceAction_RunBefore_NoDependencies_Skip(t *testing.T) {
	// 测试场景：没有依赖时 RunBefore 应跳过渲染，Config 保持不变
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	originalConfig := map[string]any{"port": float64(3306)}
	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-456",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Dependencies:  nil, // No dependencies
		Config:        originalConfig,
	}

	err := action.RunBefore(ctx, params)
	assert.NoError(t, err)
	assert.Equal(t, float64(3306), params.Config["port"])
}

func TestComponentInstanceAction_RunBefore_UpstreamNotReady(t *testing.T) {
	// 测试场景：上游组件输出尚未写入 ShareData 时，
	// RunBefore 应报错，避免把空值传给插件
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-redis")
	// ShareData is empty — upstream mysql hasn't run yet

	params := &ComponentInstanceParams{
		InstanceID:    "inst-redis",
		ComponentID:   "comp-redis-001",
		ComponentRef:  "redis",
		ComponentType: "redis",
		Action:        "create",
		PluginService: "redis-plugin",
		Dependencies:  []string{"mysql"},
		Config: map[string]any{
			"master_host": `\{\{ .mysql.host \}\}`,
		},
	}

	err := action.RunBefore(ctx, params)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "master_host")
	assert.Contains(t, err.Error(), "mysql")
}

func TestComponentInstanceAction_RunBefore_MissingReferencedFieldMarksComponentFailed(
	t *testing.T,
) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-redis-001",
		Name:              "redis",
		DisplayName:       "Redis",
		ComponentType:     "redis",
		Provider:          "redis-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-redis")
	mysqlOutput, _ := json.Marshal(map[string]any{"host": "mysql-svc"})
	_ = ctx.ShareData().Set(ctx.Context(), "mysql", string(mysqlOutput))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-redis",
		ComponentID:   "comp-redis-001",
		ComponentRef:  "redis",
		ComponentType: "redis",
		Action:        "create",
		PluginService: "redis-plugin",
		Dependencies:  []string{"mysql"},
		Config: map[string]any{
			"master_port": `\{\{ .mysql.port \}\}`,
		},
	}

	err := action.RunBefore(ctx, params)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "master_port")
	assert.Contains(t, err.Error(), "port")

	inst, getErr := store.GetByComponentID(context.Background(), "comp-redis-001")
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.Contains(t, inst.StatusMessage, "master_port")
}

func TestComponentInstanceAction_RunBefore_SkipsLifecycleHooksWhenRenderingHostConfig(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-mysql")
	params := &ComponentInstanceParams{
		InstanceID:         "inst-mysql",
		ComponentID:        "comp-mysql-001",
		ComponentRef:       "mysql",
		ComponentType:      "mysql",
		Action:             ActionCreate,
		PluginService:      "mysql-plugin",
		RenderDependencies: []string{"cluster"},
		RenderData: map[string]any{
			"cluster": map[string]any{"cluster_id": "BCS-K8S-00001"},
		},
		Config: map[string]any{
			"cluster_id": `\{\{ .cluster.cluster_id \}\}`,
			"hooks": []any{
				map[string]any{
					"name": "hk-notify",
					"inputConfig": map[string]any{
						"headers": map[string]any{
							"test": `\{\{ .self.cluster \}\}`,
						},
					},
				},
			},
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)
	assert.Equal(t, "BCS-K8S-00001", params.Config["cluster_id"])

	hooks, ok := params.Config["hooks"].([]any)
	require.True(t, ok)
	hook, ok := hooks[0].(map[string]any)
	require.True(t, ok)
	inputConfig, ok := hook["inputConfig"].(map[string]any)
	require.True(t, ok)
	headers, ok := inputConfig["headers"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, `{{ .self.cluster }}`, headers["test"])
}

func TestComponentInstanceAction_RunBefore_LifecycleHookRenderErrorUsesHookContext(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-hook")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-mysql",
		ComponentID:   "comp-mysql-001",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        ActionCreate,
		PluginService: "lifecycle-hook",
		HookName:      "hk-notify",
		HookEvent:     storemodel.HookEventAfterCreate,
		TemplateRef:   "http-hook",
		Required:      true,
		Config: map[string]any{
			"headers": map[string]any{
				"test": `\{\{ .missing.value \}\}`,
			},
		},
	}

	err := action.RunBefore(ctx, params)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Hook hk-notify")
	assert.Contains(t, err.Error(), "输入配置渲染失败")
	assert.NotContains(t, err.Error(), `渲染字段 "hooks"`)
}

func TestComponentInstanceAction_RunBefore_LifecycleHookRendersWithComponentTemplateContext(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-hook")
	params := &ComponentInstanceParams{
		InstanceID:         "inst-mysql",
		ComponentID:        "comp-mysql-001",
		ComponentRef:       "mysql",
		ComponentType:      "mysql",
		Action:             ActionCreate,
		PluginService:      "lifecycle-hook",
		HookName:           "hk-notify",
		HookEvent:          storemodel.HookEventAfterCreate,
		TemplateRef:        "http-hook",
		Required:           true,
		RenderDependencies: []string{"cluster"},
		RenderData: map[string]any{
			"cluster": map[string]any{"cluster_id": "BCS-K8S-00001"},
		},
		Config: map[string]any{
			"headers": map[string]any{
				"cluster": `\{\{ .cluster.cluster_id \}\}`,
			},
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)
	headers, ok := params.Config["headers"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-00001", headers["cluster"])
}

func TestComponentInstanceAction_RunBefore_LifecycleHookMergesThinnerShareDataOverRenderData(t *testing.T) {
	// 场景：ShareData 中 cluster 仅为本次执行输出（无 cluster_id），render_data 快照含 desired 中的 cluster_id。
	// 整键覆盖会丢失 cluster_id 并导致模板失败；应深合并保留快照字段并叠加运行时字段。
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-cluster-hooks")
	thinCluster := `{"message":"请求已接收","method":"GET","path":"/api/data"}`
	require.NoError(t, ctx.ShareData().Set(ctx.Context(), "cluster", thinCluster))

	params := &ComponentInstanceParams{
		InstanceID:         "inst-cluster",
		ComponentID:        "comp-cluster-001",
		ComponentRef:       "cluster",
		ComponentType:      "cluster",
		Action:             ActionUpdate,
		PluginService:      "lifecycle-hook",
		HookName:           "hook-after-cluster",
		HookEvent:          storemodel.HookEventAfterUpdate,
		TemplateRef:        "http-hook",
		RenderDependencies: []string{"cluster"},
		RenderData: map[string]any{
			"cluster": map[string]any{
				"cluster_id": "BCS-K8S-15965",
				"provider":   "system",
			},
		},
		Config: map[string]any{
			"headers": map[string]any{
				"test": `\{\{ .cluster.cluster_id \}\}`,
			},
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)
	headers, ok := params.Config["headers"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-15965", headers["test"])
}

func TestComponentInstanceAction_RunBefore_DeleteIgnoresUnresolvedOptionalField(t *testing.T) {
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-delete", "task-helm-delete")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-helm-001",
		ComponentID:   "comp-helm-001",
		ComponentRef:  "helm_release",
		ComponentType: "helm_release",
		Action:        ActionDelete,
		PluginService: "platform-plugin",
		RenderData: map[string]any{
			"cluster": map[string]any{"cluster_id": "BCS-K8S-00001"},
		},
		Config: map[string]any{
			"project_code": "bkenv",
			"cluster_id":   "BCS-K8S-00001",
			"namespace":    "demo",
			"release_name": "demo-release",
			"values":       `service:\n  host: {{ .udns.domain }}`,
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)
	assert.Equal(t, "BCS-K8S-00001", params.Config["cluster_id"])
	assert.Equal(t, "demo", params.Config["namespace"])
	assert.Equal(t, "demo-release", params.Config["release_name"])
	assert.Equal(t, `service:\n  host: {{ .udns.domain }}`, params.Config["values"])
}

func TestComponentInstanceAction_RunBefore_NestedConfig(t *testing.T) {
	// 测试场景：嵌套 Config 中的模板变量也应被正确渲染
	action := &ComponentInstanceAction{
		pluginClient: plugin.NewMockClient(),
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-app")

	mysqlOutput, _ := json.Marshal(map[string]any{
		"host":     "mysql-svc",
		"port":     "3306",
		"password": "secret123",
	})
	_ = ctx.ShareData().Set(ctx.Context(), "mysql", string(mysqlOutput))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-app",
		ComponentID:   "comp-app-001",
		ComponentRef:  "app",
		ComponentType: "app",
		Action:        "create",
		PluginService: "app-plugin",
		Dependencies:  []string{"mysql"},
		Config: map[string]any{
			"database": map[string]any{
				"host":     `\{\{ .mysql.host \}\}`,
				"port":     `\{\{ .mysql.port \}\}`,
				"password": `\{\{ .mysql.password \}\}`,
			},
			"app_name": "my-app", // Plain string, no template
		},
	}

	err := action.RunBefore(ctx, params)
	require.NoError(t, err)

	dbConfig, ok := params.Config["database"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "mysql-svc", dbConfig["host"])
	assert.Equal(t, "3306", dbConfig["port"])
	assert.Equal(t, "secret123", dbConfig["password"])
	assert.Equal(t, "my-app", params.Config["app_name"])
}

func TestComponentInstanceAction_FullPipeline_UpstreamOutputAsDownstreamInput(t *testing.T) {
	// 测试场景：完整管道测试 — mysql(Run) → redis(RunBefore+Run)
	// 模拟 mysql 组件执行完成后输出写入 ShareData，
	// 然后 redis 组件的 RunBefore 读取 mysql 输出渲染 Config，再 Run 执行
	// 前置条件：mock plugin 对 mysql 返回 output {host, port}
	// 预期结果：redis 的 Config 中 {{ .mysql.host }} 被渲染为 "mysql-svc.default"

	mockClient := plugin.NewMockClient()
	action := &ComponentInstanceAction{
		pluginClient: mockClient,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "pipeline-test")

	// === Step 1: Execute mysql component ===
	mysqlParams := &ComponentInstanceParams{
		InstanceID:    "inst-mysql",
		ComponentID:   "comp-mysql-001",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config:        map[string]any{"port": float64(3306), "database": "testdb"},
	}

	err := action.Run(ctx, mysqlParams)
	require.NoError(t, err)

	// Verify mysql output is in ShareData
	mysqlRaw, ok := ctx.ShareData().GetString("mysql")
	require.True(t, ok, "mysql output should be in ShareData after Run")
	t.Logf("mysql ShareData output: %s", mysqlRaw)

	// === Step 2: RunBefore redis — render Config using mysql output ===
	redisParams := &ComponentInstanceParams{
		InstanceID:    "inst-redis",
		ComponentID:   "comp-redis-001",
		ComponentRef:  "redis",
		ComponentType: "redis",
		Action:        "create",
		PluginService: "redis-plugin",
		Dependencies:  []string{"mysql"},
		Config: map[string]any{
			"master_host": `\{\{ .mysql.host \}\}`,
			"master_port": `\{\{ .mysql.port \}\}`,
			"local_port":  float64(6379),
		},
	}

	err = action.RunBefore(ctx, redisParams)
	require.NoError(t, err)

	// Verify mysql values were rendered into redis config
	// MockClient default output has "host" and "port" fields
	var mysqlOutput map[string]any
	_ = json.Unmarshal([]byte(mysqlRaw), &mysqlOutput)
	t.Logf("redis config after RunBefore: %+v", redisParams.Config)

	if host, ok := mysqlOutput["host"]; ok {
		assert.Equal(t, host, redisParams.Config["master_host"],
			"master_host should be rendered from mysql output")
	}
	assert.Equal(t, float64(6379), redisParams.Config["local_port"],
		"local_port should remain unchanged")

	// === Step 3: Run redis with rendered config ===
	err = action.Run(ctx, redisParams)
	require.NoError(t, err)

	// Verify redis output is also in ShareData
	_, ok = ctx.ShareData().GetString("redis")
	assert.True(t, ok, "redis output should be in ShareData after Run")
}

// createMockExecuteContext creates a mock ExecuteContext for testing
func createMockExecuteContext(t *testing.T, workflowID, taskID string) actionctx.ExecuteContext {
	t.Helper()
	return createMockExecuteContextWithCtx(t, context.Background(), workflowID, taskID)
}

// createMockExecuteContextWithCtx creates a mock ExecuteContext with a custom context.
func createMockExecuteContextWithCtx(
	t *testing.T,
	ctx context.Context,
	workflowID, taskID string,
) actionctx.ExecuteContext {
	t.Helper()

	// Create a mock ShareDataOperator
	shareData := &mockShareDataOperator{
		data: make(map[string]string),
	}

	// Mock base params
	baseParam := &actionctx.WorkflowBaseParam{
		WorkflowID:     workflowID,
		WorkflowTaskID: taskID,
	}

	// Return a mock context implementation
	return &mockExecuteContext{
		ctx:       ctx,
		shareData: shareData,
		baseParam: baseParam,
	}
}

// mockShareDataOperator is a mock implementation of actionctx.ShareDataOperator.
type mockShareDataOperator struct {
	data map[string]string
}

func (m *mockShareDataOperator) Get(key string) (string, bool) {
	val, ok := m.data[key]
	return val, ok
}

func (m *mockShareDataOperator) GetString(key string) (string, bool) {
	return m.Get(key)
}

func (m *mockShareDataOperator) GetInt(key string) (int, bool) {
	// Simplified mock implementation
	return 0, false
}

func (m *mockShareDataOperator) Set(ctx context.Context, key string, val any) error {
	if strVal, ok := val.(string); ok {
		m.data[key] = strVal
	} else {
		m.data[key] = fmt.Sprintf("%v", val)
	}
	return nil
}

func (m *mockShareDataOperator) BatchSet(ctx context.Context, kv map[string]any) error {
	for k, v := range kv {
		m.Set(ctx, k, v)
	}
	return nil
}

// mockExecuteContext is a mock implementation of actionctx.ExecuteContext for testing.
type mockExecuteContext struct {
	ctx       context.Context
	shareData actionctx.ShareDataOperator
	baseParam *actionctx.WorkflowBaseParam
}

func (m *mockExecuteContext) Context() context.Context {
	return m.ctx
}

func (m *mockExecuteContext) ShareData() actionctx.ShareDataOperator {
	return m.shareData
}

func (m *mockExecuteContext) BaseParam() actionctx.WorkflowBaseParam {
	return *m.baseParam
}

func (m *mockExecuteContext) WithValue(key, value any) {
	m.ctx = context.WithValue(m.ctx, key, value)
}

func (m *mockExecuteContext) GetVar(varName string) (any, bool) {
	return nil, false
}

func (m *mockExecuteContext) IterateVars(iterateFunc actionctx.KeyValueIterateFunc) {
	// Mock implementation
}

type spyPluginClient struct {
	requests  []*plugin.ExecuteComponentRequest
	responses []*plugin.ExecuteComponentResponse
}

func (s *spyPluginClient) ExecuteComponent(
	_ context.Context,
	req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	reqCopy := *req
	s.requests = append(s.requests, &reqCopy)

	if len(s.responses) == 0 {
		return &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: true,
		}, nil
	}

	resp := s.responses[0]
	s.responses = s.responses[1:]
	return resp, nil
}

// mockActionComponentStore is a minimal mock of
// componentstore.ComponentInstanceStore for action tests.
type mockActionComponentStore struct {
	instances      map[string]*storemodel.ComponentInstance
	deleted        map[uint64]bool
	failOnCanceled bool
}

func newMockActionComponentStore() *mockActionComponentStore {
	return &mockActionComponentStore{
		instances: make(map[string]*storemodel.ComponentInstance),
		deleted:   make(map[uint64]bool),
	}
}

func (m *mockActionComponentStore) addInstance(inst *storemodel.ComponentInstance) {
	m.instances[inst.ComponentID] = inst
}

func (m *mockActionComponentStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*storemodel.ComponentInstance, error) {
	if m.failOnCanceled && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	inst, ok := m.instances[componentID]
	if !ok {
		return nil, fmt.Errorf("component instance not found: %s", componentID)
	}
	return inst, nil
}

func (m *mockActionComponentStore) Update(
	ctx context.Context,
	inst *storemodel.ComponentInstance,
) error {
	if m.failOnCanceled && ctx.Err() != nil {
		return ctx.Err()
	}
	m.instances[inst.ComponentID] = inst
	return nil
}

func (m *mockActionComponentStore) UpdateMetadata(
	_ context.Context,
	id uint64,
	metadata storemodel.JSON,
) error {
	for _, inst := range m.instances {
		if inst.ID == id {
			inst.Metadata = metadata
			return nil
		}
	}
	return fmt.Errorf("component instance not found: %d", id)
}

// Stub remaining interface methods.
func (m *mockActionComponentStore) Create(
	_ context.Context,
	_ *storemodel.ComponentInstance,
) error {
	return nil
}
func (m *mockActionComponentStore) Get(
	_ context.Context,
	_ uint64,
) (*storemodel.ComponentInstance, error) {
	return nil, nil
}
func (m *mockActionComponentStore) Delete(_ context.Context, id uint64) error {
	m.deleted[id] = true
	return nil
}
func (m *mockActionComponentStore) RestoreDeleted(
	_ context.Context,
	instance *storemodel.ComponentInstance,
) error {
	if instance != nil {
		m.deleted[instance.ID] = false
	}
	return nil
}
func (m *mockActionComponentStore) List(
	_ context.Context,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) ListBySpace(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) ListByEnvironment(
	_ context.Context,
	envID uint64,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	var result []*storemodel.ComponentInstance
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && !m.deleted[inst.ID] {
			result = append(result, inst)
		}
	}
	return result, int64(len(result)), nil
}
func (m *mockActionComponentStore) ListSpaceScoped(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) ListByComponentIDs(
	_ context.Context,
	componentIDs []string,
) ([]*storemodel.ComponentInstance, error) {
	idSet := make(map[string]bool, len(componentIDs))
	for _, id := range componentIDs {
		idSet[id] = true
	}
	var result []*storemodel.ComponentInstance
	for _, inst := range m.instances {
		if idSet[inst.ComponentID] {
			result = append(result, inst)
		}
	}
	return result, nil
}
func (m *mockActionComponentStore) UpdateStatus(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *mockActionComponentStore) UpdateHealthStatus(
	_ context.Context,
	_ uint64,
	_,
	_ string,
) error {
	return nil
}
func (m *mockActionComponentStore) UpdateOutputValues(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
) error {
	return nil
}
func (m *mockActionComponentStore) UpdateDependencies(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
) error {
	return nil
}
func (m *mockActionComponentStore) AddSharedRef(_ context.Context, _ uint64, _ uint64) error {
	return nil
}
func (m *mockActionComponentStore) RemoveSharedRef(_ context.Context, _ uint64, _ uint64) error {
	return nil
}
func (m *mockActionComponentStore) Exists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (m *mockActionComponentStore) ExistsSpaceScopedName(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *mockActionComponentStore) CountBySpace(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *mockActionComponentStore) CountByEnvironment(_ context.Context, _ uint64) (int64, error) {
	return 0, nil
}
func (m *mockActionComponentStore) CountByTemplate(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *mockActionComponentStore) ListByStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) ListByHealthStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) BatchUpdateStatus(
	_ context.Context,
	_ []uint64,
	_ string,
) error {
	return nil
}
func (m *mockActionComponentStore) ListDerivedInstances(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) ListDerivableComponents(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*storemodel.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockActionComponentStore) UpdateDerivation(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
) error {
	return nil
}
func (m *mockActionComponentStore) AddDerivedInstance(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
) error {
	return nil
}
func (m *mockActionComponentStore) RemoveDerivedInstance(
	_ context.Context,
	_ uint64,
	_ string,
) error {
	return nil
}
func (m *mockActionComponentStore) CountDerivedInstances(
	_ context.Context,
	_ string,
) (int64, error) {
	return 0, nil
}
func (m *mockActionComponentStore) GetByComponentRef(
	_ context.Context,
	_ uint64,
	_ string,
) (*storemodel.ComponentInstance, error) {
	return nil, nil
}
func (m *mockActionComponentStore) UpdateExternalInfo(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
) error {
	return nil
}
func (m *mockActionComponentStore) ListPendingChangesByEnvironment(
	_ context.Context,
	_ uint64,
) ([]*storemodel.ComponentInstance, error) {
	return nil, nil
}
func (m *mockActionComponentStore) ListPendingChangesBySpace(
	_ context.Context,
	_ string,
) ([]*storemodel.ComponentInstance, error) {
	return nil, nil
}
func (m *mockActionComponentStore) CountPendingChangesByEnvironment(
	_ context.Context,
	_ uint64,
) (int64, error) {
	return 0, nil
}
func (m *mockActionComponentStore) ClearPendingChanges(
	_ context.Context,
	_ uint64,
	_ []string,
) error {
	return nil
}
func (m *mockActionComponentStore) MarkForRemoval(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *mockActionComponentStore) UpdateDesiredConfig(
	_ context.Context,
	_ uint64,
	_ storemodel.JSON,
	_, _ string,
) error {
	return nil
}
func (m *mockActionComponentStore) DeletePendingAddComponents(
	_ context.Context,
	_ uint64,
	_ []string,
) error {
	return nil
}
func (m *mockActionComponentStore) ListComponentRefsByEnvironment(
	_ context.Context,
	_ uint64,
) ([]string, error) {
	return nil, nil
}

func TestComponentInstanceAction_RunAfter_FlushSuccess(t *testing.T) {
	// 测试场景：RunAfter 成功刷新组件状态
	// 前置条件：组件有 DesiredConfig 和 pending changes，
	// ShareData 中有 plugin 输出，StatusMessage 有旧值。
	// 预期结果：DesiredConfig → InputConfig, OutputValues 写入,
	// pending changes 清除, StatusMessage 清空

	store := newMockActionComponentStore()
	desiredConfig := map[string]any{"port": float64(3306), "database": "mydb"}
	desiredJSON, _ := json.Marshal(desiredConfig)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-mysql-001",
		Name:              "mysql",
		DisplayName:       "MySQL",
		ComponentType:     "mysql",
		Provider:          "mysql-plugin",
		DesiredConfig:     storemodel.JSON(desiredJSON),
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
		StatusMessage:     "previous failure reason",
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	// Prepare context with ShareData containing plugin output
	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	outputData := map[string]any{"host": "mysql-svc", "port": float64(3306)}
	outputJSON, _ := json.Marshal(outputData)
	_ = ctx.ShareData().Set(ctx.Context(), "mysql", string(outputJSON))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-mysql-001",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
		PluginService: "mysql-plugin",
		Config: map[string]any{
			"port":     float64(3306),
			"database": "mydb",
			"host":     "mysql-svc",
		},
	}

	err := action.RunAfter(ctx, params)

	require.NoError(t, err)

	// Verify the instance was flushed
	inst, err := store.GetByComponentID(context.Background(), "comp-mysql-001")
	require.NoError(t, err)

	// InputConfig 应只落声明态配置，不应从执行配置回刷运行态字段
	assert.Equal(t, storemodel.JSON(desiredJSON), inst.InputConfig)

	// OutputValues should be set from ShareData
	assert.NotEmpty(t, inst.OutputValues)
	var storedOutput map[string]any
	err = json.Unmarshal(inst.OutputValues, &storedOutput)
	require.NoError(t, err)
	assert.Equal(t, "mysql-svc", storedOutput["host"])
	assert.False(t, inst.HasPendingChanges)
	assert.Empty(t, inst.PendingChangeType)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
	assert.Empty(t, inst.StatusMessage, "成功后 StatusMessage 应被清空")
}

// TestComponentInstanceAction_RunAfter_AppliesConfigWriteback 验证插件输出中的
// _config_writeback 保留字段被合并回 InputConfig，且不落 OutputValues。
func TestComponentInstanceAction_RunAfter_AppliesConfigWriteback(t *testing.T) {
	store := newMockActionComponentStore()
	desiredJSON := []byte(`{"app_name":"demo","project_managers":""}`)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-rainbow-001",
		Name:              "rainbow_app",
		ComponentType:     "rainbow_app",
		DesiredConfig:     storemodel.JSON(desiredJSON),
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}
	ctx := createMockExecuteContext(t, "workflow-rainbow", "task-rainbow")
	outputJSON, err := json.Marshal(map[string]any{
		"app_id": "app-100",
		plugin.OutputKeyConfigWriteback: map[string]string{
			"project_managers": "alice;rb_user;bob",
		},
	})
	require.NoError(t, err)
	require.NoError(t, ctx.ShareData().Set(ctx.Context(), "rainbow_app", string(outputJSON)))

	require.NoError(t, action.RunAfter(ctx, &ComponentInstanceParams{
		InstanceID:    "rainbow_app",
		ComponentID:   "comp-rainbow-001",
		ComponentRef:  "rainbow_app",
		ComponentType: "rainbow_app",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
	}))

	inst, err := store.GetByComponentID(context.Background(), "comp-rainbow-001")
	require.NoError(t, err)
	assert.JSONEq(t, `{"app_name":"demo","project_managers":"alice;rb_user;bob"}`, string(inst.InputConfig))

	var storedOutput map[string]any
	require.NoError(t, json.Unmarshal(inst.OutputValues, &storedOutput))
	assert.Equal(t, "app-100", storedOutput["app_id"])
	assert.NotContains(t, storedOutput, plugin.OutputKeyConfigWriteback)
}

func TestMergeJSONFields_InvalidJSONKeepsOriginal(t *testing.T) {
	raw := storemodel.JSON(`not-json`)

	got, applied := mergeJSONFields(raw, map[string]any{"project_managers": "alice"})

	assert.False(t, applied)
	assert.Equal(t, raw, got)
}

func TestComponentInstanceAction_RunAfter_OrderedDeployCommitsSnapshotAndKeepsNewDraft(t *testing.T) {
	store := newMockActionComponentStore()
	const id = "component-ordered"
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID: id, Name: "app", Status: storemodel.StatusDeploying, SpecVersion: 3,
		InputConfig: storemodel.JSON(`{"version":1}`), DesiredConfig: storemodel.JSON(`{"version":3}`),
		HasPendingChanges: true, PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
	})
	action := &ComponentInstanceAction{componentStore: store}
	ctx := createMockExecuteContext(t, "workflow-ordered", "task-ordered")

	require.NoError(t, action.RunAfter(ctx, &ComponentInstanceParams{
		ComponentID: id, ComponentRef: "app", Action: ActionUpdate,
		OrderedDeploySnapshot: &orderedDeploySnapshot{
			SpecVersion: "2", Draft: base64.StdEncoding.EncodeToString([]byte(`{"version":2}`)),
		},
	}))

	inst, err := store.GetByComponentID(context.Background(), id)
	require.NoError(t, err)
	assert.JSONEq(t, `{"version":2}`, string(inst.InputConfig))
	assert.JSONEq(t, `{"version":3}`, string(inst.DesiredConfig))
	assert.True(t, inst.IsPendingConfigUpdate())
	assert.EqualValues(t, 3, inst.SpecVersion)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
}

// TestComponentInstanceAction_RunAfter_InvalidInputConfigSkipsWriteback 验证
// InputConfig 不是合法 JSON 时不覆盖为仅含 writeback 字段的对象。
func TestComponentInstanceAction_RunAfter_InvalidInputConfigSkipsWriteback(t *testing.T) {
	store := newMockActionComponentStore()
	invalid := storemodel.JSON(`not-json`)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-rainbow-invalid",
		Name:              "rainbow_app",
		ComponentType:     "rainbow_app",
		InputConfig:       invalid,
		HasPendingChanges: false,
		Status:            storemodel.StatusRunning,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}
	ctx := createMockExecuteContext(t, "workflow-rainbow-invalid", "task-rainbow-invalid")
	outputJSON, err := json.Marshal(map[string]any{
		"app_id": "app-100",
		plugin.OutputKeyConfigWriteback: map[string]string{
			"project_managers": "alice;rb_user",
		},
	})
	require.NoError(t, err)
	require.NoError(t, ctx.ShareData().Set(ctx.Context(), "rainbow_app", string(outputJSON)))

	require.NoError(t, action.RunAfter(ctx, &ComponentInstanceParams{
		InstanceID:    "rainbow_app",
		ComponentID:   "comp-rainbow-invalid",
		ComponentRef:  "rainbow_app",
		ComponentType: "rainbow_app",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
	}))

	inst, err := store.GetByComponentID(context.Background(), "comp-rainbow-invalid")
	require.NoError(t, err)
	assert.Equal(t, invalid, inst.InputConfig)
}

// TestComponentInstanceAction_RunAfter_EmptyDesiredCreateCommitsEmptyInputConfig
// 验证空 DesiredConfig 的 create（含 hooks-only/noop 宿主）成功后仍落盘 InputConfig={}，
// 避免后续仅改 hooks 被误判为 PendingChangeTypeAdd 而展开 afterCreate 而非 afterUpdate。
func TestComponentInstanceAction_RunAfter_EmptyDesiredCreateCommitsEmptyInputConfig(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-empty-create",
		Name:              "mysql",
		ComponentType:     "mysql",
		DesiredConfig:     nil,
		InputConfig:       nil,
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}
	ctx := createMockExecuteContext(t, "workflow-empty-create", "task-empty-create")
	params := &ComponentInstanceParams{
		InstanceID:    "mysql",
		ComponentID:   "comp-empty-create",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		Noop:          true,
	}

	require.NoError(t, action.RunAfter(ctx, params))

	inst, err := store.GetByComponentID(context.Background(), "comp-empty-create")
	require.NoError(t, err)
	require.NotEmpty(t, inst.InputConfig, "空 DesiredConfig create 成功后必须提交 InputConfig")
	assert.JSONEq(t, `{}`, string(inst.InputConfig))
	assert.False(t, inst.HasPendingChanges)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
}

func TestComponentInstanceAction_RunAfter_AwaitRowCleanup_KeepsPendingRemoveAndDeletingStatus(t *testing.T) {
	store := newMockActionComponentStore()
	desiredJSON := []byte(`{"name":"default"}`)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-ns-await",
		Name:              "namespace",
		ComponentType:     "namespace",
		DesiredConfig:     storemodel.JSON(desiredJSON),
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeRemove,
		Status:            storemodel.StatusRunning,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-await", "task-await")
	params := &ComponentInstanceParams{
		InstanceID:      "namespace",
		ComponentID:     "comp-ns-await",
		ComponentRef:    "namespace",
		ComponentType:   "namespace",
		Action:          ActionDelete,
		AwaitRowCleanup: true,
	}

	err := action.RunAfter(ctx, params)
	require.NoError(t, err)

	inst, getErr := store.GetByComponentID(context.Background(), "comp-ns-await")
	require.NoError(t, getErr)
	assert.True(t, inst.HasPendingChanges, "pending remove 应保留到 row_cleanup")
	assert.Equal(t, storemodel.PendingChangeTypeRemove, inst.PendingChangeType)
	assert.Equal(t, storemodel.ComponentStatusDeleting, inst.Status)
}

func TestComponentInstanceAction_RunAfter_GetWithoutPendingChangesDoesNotOverwriteInputConfig(
	t *testing.T,
) {
	store := newMockActionComponentStore()
	originalInput := map[string]any{
		"cluster_id": "BCS-K8S-15993",
		"name":       "bkenv-test",
	}
	originalInputJSON, _ := json.Marshal(originalInput)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:   "comp-namespace-001",
		Name:          "bkenv_test_ns",
		ComponentType: "namespace",
		Provider:      "system",
		InputConfig:   storemodel.JSON(originalInputJSON),
		OutputValues: storemodel.JSON(
			"{\"creation_timestamp\":\"2026-04-14T12:49:08Z\",\"name\":\"bkenv-test\"}",
		),
		HasPendingChanges: false,
		Status:            storemodel.StatusRunning,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-namespace-001",
		ComponentID:   "comp-namespace-001",
		ComponentRef:  "bkenv_test_ns",
		ComponentType: "namespace",
		Action:        ActionGet,
		PluginService: "system",
		Config: map[string]any{
			"creation_timestamp": "2026-04-14T12:49:08Z",
			"name":               "bkenv-test",
		},
	}

	err := action.RunAfter(ctx, params)
	require.NoError(t, err)

	inst, err := store.GetByComponentID(context.Background(), "comp-namespace-001")
	require.NoError(t, err)
	assert.Equal(t, storemodel.JSON(originalInputJSON), inst.InputConfig)
}

func TestComponentInstanceAction_RunAfter_ExecutionConfigWithOutputFieldsDoesNotOverwriteDesiredConfig(
	t *testing.T,
) {
	store := newMockActionComponentStore()
	desiredJSON := storemodel.JSON(`{"region":"ap-guangzhou","name":"demo-clb"}`)
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-clb-001",
		Name:              "bkenv_test_clb",
		ComponentType:     "clb",
		Provider:          "platform-plugin",
		DesiredConfig:     desiredJSON,
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusDeploying,
	})

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	outputJSON, _ := json.Marshal(map[string]any{
		"application_status": "completed",
	})
	_ = ctx.ShareData().Set(ctx.Context(), "bkenv_test_clb", string(outputJSON))

	params := &ComponentInstanceParams{
		InstanceID:    "inst-clb-001",
		ComponentID:   "comp-clb-001",
		ComponentRef:  "bkenv_test_clb",
		ComponentType: "clb",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"region":         "ap-guangzhou",
			"name":           "demo-clb",
			"application_id": "app-123",
			"ticket_id":      "ticket-123",
		},
	}

	err := action.RunAfter(ctx, params)
	require.NoError(t, err)

	inst, err := store.GetByComponentID(context.Background(), "comp-clb-001")
	require.NoError(t, err)
	assert.Equal(t, desiredJSON, inst.InputConfig)
}

func TestComponentInstanceAction_Run_DeleteResponseOutputPersistsToOutputValues(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-kafka-001",
		Name:              "kafka",
		ComponentType:     "kafka",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeRemove,
		Status:            storemodel.StatusDeploying,
	})

	deleteOutput, err := structpb.NewStruct(map[string]any{
		"ticket_id":          "ticket-delete-1",
		"ticket_url":         "https://dbm.example.com/ticket/ticket-delete-1",
		"disable_ticket_id":  "ticket-disable-1",
		"disable_ticket_url": "https://dbm.example.com/ticket/ticket-disable-1",
		"delete_ticket_id":   "ticket-delete-1",
		"delete_ticket_url":  "https://dbm.example.com/ticket/ticket-delete-1",
		"status": map[string]any{
			"ready":   true,
			"phase":   "deleted",
			"message": "deleted",
		},
	})
	require.NoError(t, err)

	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", ActionDelete, "kafka", &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: true,
			ComponentPhase: "deleted",
			Output:         deleteOutput,
		},
	)

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-delete", "task-delete")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-kafka-001",
		ComponentID:   "comp-kafka-001",
		ComponentRef:  "kafka",
		ComponentType: "kafka",
		Action:        ActionDelete,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"component_type": "kafka",
			"cluster_id":     "kafka-cluster-001",
		},
	}

	err = action.Run(ctx, params)
	require.NoError(t, err)

	err = action.RunAfter(ctx, params)
	require.NoError(t, err)

	inst, err := store.GetByComponentID(context.Background(), "comp-kafka-001")
	require.NoError(t, err)
	require.NotEmpty(t, inst.OutputValues)

	var output map[string]any
	err = json.Unmarshal(inst.OutputValues, &output)
	require.NoError(t, err)
	assert.Equal(t, "ticket-disable-1", output["disable_ticket_id"])
	assert.Equal(t, "https://dbm.example.com/ticket/ticket-disable-1", output["disable_ticket_url"])
	assert.Equal(t, "ticket-delete-1", output["delete_ticket_id"])
	assert.Equal(t, "https://dbm.example.com/ticket/ticket-delete-1", output["delete_ticket_url"])
	assert.Equal(t, storemodel.StatusUndeployed, inst.Status)
}

func TestComponentInstanceAction_Run_DeleteWithoutRecycleOrderID_ShouldSkipGetPolling(
	t *testing.T,
) {
	// 测试场景：删除操作没有返回 recycle_order_id 时，不应继续调用 Get 轮询。
	// 前置条件：插件 Delete 响应 Success=true、ComponentReady=false，
	// Output 不包含 recycle_order_id。
	// 输入数据：CVM 删除请求。
	// 预期结果：Run 成功，且插件只收到一次 delete 调用，不触发 get。
	deleteOutput, err := structpb.NewStruct(map[string]any{
		"recycle_order_status": "completed",
	})
	require.NoError(t, err)

	client := &countingPluginClient{
		responses: map[string]*plugin.ExecuteComponentResponse{
			ActionDelete: {
				Success:        true,
				ComponentReady: false,
				ComponentPhase: "Deleting",
				Output:         deleteOutput,
			},
			ActionGet: {
				Success:      false,
				ErrorCode:    "INTERNAL_ERROR",
				ErrorMessage: "config missing order_id and recycle_order_id",
			},
		},
	}

	action := &ComponentInstanceAction{
		pluginClient: client,
	}
	ctx := createMockExecuteContext(t, "workflow-delete-cvm", "task-delete-cvm")
	params := &ComponentInstanceParams{
		InstanceID:    "cvm",
		ComponentID:   "comp-cvm-001",
		ComponentRef:  "cvm",
		ComponentType: "cvm",
		Action:        ActionDelete,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"component_type": "cvm",
		},
	}

	err = action.Run(ctx, params)
	require.NoError(t, err)
	assert.Equal(t, 1, client.callCount(ActionDelete))
	assert.Equal(t, 0, client.callCount(ActionGet))
}

func TestComponentInstanceAction_Run_DeleteFailurePersistsPartialOutputValues(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-kafka-fail",
		Name:              "kafka",
		ComponentType:     "kafka",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeRemove,
		Status:            storemodel.StatusDeploying,
	})

	deleteOutput, err := structpb.NewStruct(map[string]any{
		"disable_ticket_id":  "ticket-disable-fail",
		"disable_ticket_url": "https://dbm.example.com/ticket/ticket-disable-fail",
		"status": map[string]any{
			"ready":   false,
			"phase":   "disabling",
			"message": "pending",
		},
	})
	require.NoError(t, err)

	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", ActionDelete, "kafka", &plugin.ExecuteComponentResponse{
			Success:      false,
			ErrorCode:    "INTERNAL_ERROR",
			ErrorMessage: "delete pending",
			Output:       deleteOutput,
		},
	)

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-delete-fail", "task-delete-fail")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-kafka-fail",
		ComponentID:   "comp-kafka-fail",
		ComponentRef:  "kafka",
		ComponentType: "kafka",
		Action:        ActionDelete,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"component_type": "kafka",
			"cluster_id":     "kafka-cluster-fail",
		},
	}

	err = action.Run(ctx, params)
	require.Error(t, err)

	inst, err := store.GetByComponentID(context.Background(), "comp-kafka-fail")
	require.NoError(t, err)
	require.NotEmpty(t, inst.OutputValues)

	var output map[string]any
	err = json.Unmarshal(inst.OutputValues, &output)
	require.NoError(t, err)
	assert.Equal(t, "ticket-disable-fail", output["disable_ticket_id"])
	assert.Equal(t, "https://dbm.example.com/ticket/ticket-disable-fail", output["disable_ticket_url"])
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

func TestComponentInstanceAction_RunAfter_NoComponentStore(t *testing.T) {
	// 测试场景：没有 componentStore 时 RunAfter 应跳过不报错
	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: nil,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-mysql-001",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
	}

	err := action.RunAfter(ctx, params)
	assert.NoError(t, err)
}

func TestComponentInstanceAction_RunAfter_ComponentNotFound(t *testing.T) {
	// 测试场景：组件不存在时 RunAfter 应返回错误
	store := newMockActionComponentStore()

	action := &ComponentInstanceAction{
		pluginClient:   plugin.NewMockClient(),
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-1", "task-1")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-123",
		ComponentID:   "comp-nonexistent",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		Action:        "create",
	}

	err := action.RunAfter(ctx, params)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestComponentInstanceAction_Run_CreateResourceExistsWithCommittedRecoversViaGet(t *testing.T) {
	store := newMockActionComponentStore()
	inst := &storemodel.ComponentInstance{
		BaseModel:         storemodel.BaseModel{ID: 11},
		ComponentID:       "comp-gslb-001",
		ComponentType:     "gslb",
		Provider:          "platform-plugin",
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status:            storemodel.StatusUndeployed,
	}
	inst.SetCreateCommitted(true)
	store.addInstance(inst)

	output, err := structpb.NewStruct(map[string]any{
		"domain_name": "demo.example.com",
		"status": map[string]any{
			"ready":   true,
			"phase":   "running",
			"message": "ok",
		},
	})
	require.NoError(t, err)

	mockClient := plugin.NewMockClient()
	mockClient.SetExecuteResponse(
		"platform-plugin", ActionCreate, "gslb", &plugin.ExecuteComponentResponse{
			Success:      false,
			ErrorCode:    "RESOURCE_EXISTS",
			ErrorMessage: "domain exists",
		},
	)
	mockClient.SetExecuteResponse(
		"platform-plugin", ActionGet, "gslb", &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: true,
			ComponentPhase: "running",
			Output:         output,
		},
	)

	action := &ComponentInstanceAction{
		pluginClient:   mockClient,
		componentStore: store,
	}

	ctx := createMockExecuteContext(t, "workflow-recover", "task-recover")
	params := &ComponentInstanceParams{
		InstanceID:    "inst-gslb-001",
		ComponentID:   "comp-gslb-001",
		ComponentRef:  "gslb",
		ComponentType: "gslb",
		Action:        ActionCreate,
		PluginService: "platform-plugin",
		Config: map[string]any{
			"domain_name": "demo.example.com",
		},
	}

	err = action.Run(ctx, params)
	require.NoError(t, err)

	shared, ok := ctx.ShareData().Get("gslb")
	require.True(t, ok)
	assert.Contains(t, shared, "demo.example.com")

	gotInst, err := store.GetByComponentID(context.Background(), "comp-gslb-001")
	require.NoError(t, err)
	assert.NotEqual(t, storemodel.StatusFailed, gotInst.Status)
}

type countingPluginClient struct {
	responses map[string]*plugin.ExecuteComponentResponse
	calls     map[string]int
}

func (c *countingPluginClient) ExecuteComponent(
	_ context.Context,
	req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	if c.calls == nil {
		c.calls = make(map[string]int)
	}
	c.calls[req.Action]++
	if resp, ok := c.responses[req.Action]; ok {
		return resp, nil
	}
	return &plugin.ExecuteComponentResponse{Success: true, ComponentReady: true}, nil
}

func (c *countingPluginClient) callCount(action string) int {
	return c.calls[action]
}

// capturingPluginClient captures the last ExecuteComponentRequest for assertion.
type capturingPluginClient struct {
	lastReq *plugin.ExecuteComponentRequest
}

func (c *capturingPluginClient) ExecuteComponent(
	_ context.Context,
	req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	c.lastReq = req
	return &plugin.ExecuteComponentResponse{Success: true, ComponentReady: true}, nil
}

func TestComponentInstanceAction_Run_TimeoutParam_ShouldReachPluginRequest(t *testing.T) {
	// 测试场景：组件实例执行参数中的 timeout 应透传到插件请求
	// 前置条件：组件实例存在待部署变更，参数中包含长超时时间
	// 输入数据：Timeout=960 的 ComponentInstanceParams
	// 预期结果：ExecuteComponentRequest.Timeout=960，避免插件调用使用默认短超时

	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-timeout-test",
		HasPendingChanges: true,
	})

	client := &capturingPluginClient{}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	params := &ComponentInstanceParams{
		InstanceID:    "inst-timeout",
		ComponentID:   "cmp-timeout-test",
		ComponentType: "cluster",
		Action:        "create",
		PluginService: "platform-plugin",
		Config:        map[string]any{"instance_type": "managed"},
		Timeout:       960,
	}

	ctx := createMockExecuteContext(t, "wf-timeout", "task-timeout")
	err := action.Run(ctx, params)
	require.NoError(t, err)
	require.NotNil(t, client.lastReq)
	assert.Equal(t, int32(960), client.lastReq.Timeout)
}

func TestCreatedByInjectedIntoContext(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-ctx-test",
		HasPendingChanges: true,
		AuditFields:       storemodel.AuditFields{CreatedBy: "alice"},
	})

	client := &capturingPluginClient{}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	params := &ComponentInstanceParams{
		InstanceID:    "inst-1",
		ComponentID:   "cmp-ctx-test",
		ComponentType: "cos",
		Action:        "create",
		PluginService: "platform-plugin",
		Config:        map[string]any{"region": "ap-guangzhou"},
	}

	shareData := &mockShareDataOperator{data: make(map[string]string)}
	ctx := &mockExecuteContext{
		ctx:       context.Background(),
		shareData: shareData,
		baseParam: &actionctx.WorkflowBaseParam{WorkflowID: "wf-1", WorkflowTaskID: "t-1"},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
	require.NotNil(t, client.lastReq)
	assert.Equal(t, "alice", client.lastReq.Context["created_by"])
}

func TestSpaceIDInjectedIntoContext(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-space-test",
		SpaceID:           "space-abc",
		HasPendingChanges: true,
		AuditFields:       storemodel.AuditFields{CreatedBy: "alice"},
	})

	client := &capturingPluginClient{}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	params := &ComponentInstanceParams{
		InstanceID:    "inst-space",
		ComponentID:   "cmp-space-test",
		ComponentType: "rainbow_app",
		Action:        "create",
		PluginService: "platform-plugin",
		Config:        map[string]any{},
	}

	shareData := &mockShareDataOperator{data: make(map[string]string)}
	ctx := &mockExecuteContext{
		ctx:       context.Background(),
		shareData: shareData,
		baseParam: &actionctx.WorkflowBaseParam{WorkflowID: "wf-1", WorkflowTaskID: "t-1"},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
	require.NotNil(t, client.lastReq)
	assert.Equal(t, "space-abc", client.lastReq.Context["space_id"])
}

func TestCreatedByNotInjectedWhenEmpty(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-empty",
		HasPendingChanges: true,
		AuditFields:       storemodel.AuditFields{CreatedBy: ""},
	})

	client := &capturingPluginClient{}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	params := &ComponentInstanceParams{
		InstanceID:    "inst-2",
		ComponentID:   "cmp-empty",
		ComponentType: "cos",
		Action:        "create",
		PluginService: "platform-plugin",
		Config:        map[string]any{"region": "ap-guangzhou"},
	}

	shareData := &mockShareDataOperator{data: make(map[string]string)}
	ctx := &mockExecuteContext{
		ctx:       context.Background(),
		shareData: shareData,
		baseParam: &actionctx.WorkflowBaseParam{WorkflowID: "wf-1", WorkflowTaskID: "t-1"},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
	require.NotNil(t, client.lastReq)
	assert.Empty(t, client.lastReq.Context["created_by"])
}

func TestLastEditedByOverridesOperatorUsernameForDelete(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "cmp-delete",
		HasPendingChanges: true,
		LastEditedBy:      "bob",
		AuditFields:       storemodel.AuditFields{CreatedBy: "alice"},
	})

	client := &capturingPluginClient{}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	params := &ComponentInstanceParams{
		InstanceID:    "inst-delete",
		ComponentID:   "cmp-delete",
		ComponentType: "mysql",
		Action:        "delete",
		PluginService: "platform-plugin",
		Config:        map[string]any{"cluster_id": "c-1"},
		Context: map[string]string{
			"operator_username": "deploy-user",
		},
	}

	shareData := &mockShareDataOperator{data: make(map[string]string)}
	ctx := &mockExecuteContext{
		ctx:       context.Background(),
		shareData: shareData,
		baseParam: &actionctx.WorkflowBaseParam{WorkflowID: "wf-1", WorkflowTaskID: "t-1"},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
	require.NotNil(t, client.lastReq)
	assert.Equal(t, "alice", client.lastReq.Context["created_by"])
	assert.Equal(t, "bob", client.lastReq.Context["operator_username"])
	assert.Equal(t, "bob", client.lastReq.Context["last_edited_by"])
}

// ==================== Task 2.1: Delete 触发 Get 轮询 ====================

func TestClassifyPollResponse_DeletedPhase_ShouldReturnSuccess(t *testing.T) {
	decision, err := classifyPollResponse("comp-cvm-001", &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: "Deleted",
	}, nil)
	assert.Equal(t, pollDecisionSuccess, decision)
	assert.NoError(t, err)
}

func TestClassifyPollResponse_DeletedPhase_ShouldNotBeTreatedAsFailed(t *testing.T) {
	// Deleted 应该被识别为成功，而不是失败阶段
	decision, err := classifyPollResponse("comp-cvm-001", &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: "Deleted",
	}, nil)
	assert.NotEqual(t, pollDecisionFailed, decision)
	assert.NoError(t, err)
	// ---------------------------------------------------------------------------
	// Tests: noop / idempotent_skip / row_cleanup / lifecycle-hook routing
	// ---------------------------------------------------------------------------
}

func TestComponentInstanceAction_Noop_SucceedsAndPublishesOutput(t *testing.T) {
	store := newMockActionComponentStore()
	outputJSON, _ := json.Marshal(map[string]any{"host": "mysql-svc", "port": 3306})
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID:       "comp-noop",
		ComponentType:     "mysql",
		HasPendingChanges: false,
		OutputValues:      storemodel.JSON(outputJSON),
	})

	action := NewComponentInstanceActionWithLogger(plugin.NewMockClient(), store, zap.NewNop())
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	params := &ComponentInstanceParams{
		ComponentID:   "comp-noop",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		PluginService: "platform-plugin",
		Noop:          true,
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)

	shared, ok := ctx.ShareData().Get("mysql")
	require.True(t, ok)
	assert.Contains(t, shared, "mysql-svc")
}

func TestComponentInstanceAction_IdempotentSkip_Succeeds(t *testing.T) {
	store := newMockActionComponentStore()
	action := NewComponentInstanceActionWithLogger(plugin.NewMockClient(), store, zap.NewNop())
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	params := &ComponentInstanceParams{
		ComponentID:    "comp-skip",
		ComponentType:  "mysql",
		PluginService:  "platform-plugin",
		IdempotentSkip: true,
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
}

func TestComponentInstanceAction_RowCleanup_DeletesInstance(t *testing.T) {
	store := newMockActionComponentStore()
	store.addInstance(&storemodel.ComponentInstance{
		BaseModel:     storemodel.BaseModel{ID: 42},
		ComponentID:   "comp-del",
		ComponentType: "mysql",
	})

	action := NewComponentInstanceActionWithLogger(plugin.NewMockClient(), store, zap.NewNop())
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	params := &ComponentInstanceParams{
		ComponentID:   "comp-del",
		ComponentType: "mysql",
		PluginService: "lifecycle-hook",
		RowCleanup:    true,
	}

	err := action.Run(ctx, params)
	require.NoError(t, err)
	assert.True(t, store.deleted[42], "component instance should be deleted")
}

func TestComponentInstanceAction_LifecycleHook_Success(t *testing.T) {
	store := newMockActionComponentStore()
	output, err := structpb.NewStruct(map[string]any{"notified": true})
	require.NoError(t, err)
	client := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{{Success: true, Output: output}},
	}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := &ComponentInstanceParams{
		ComponentID:   "comp-hook",
		ComponentRef:  "mysql",
		ComponentType: "mysql",
		PluginService: "lifecycle-hook",
		HookName:      "hk-001",
		HookEvent:     storemodel.HookEventAfterCreate,
		TemplateRef:   "http-hook",
		Required:      true,
		Config:        map[string]any{"url": "http://example.com"},
	}

	err = action.Run(ctx, params)
	require.NoError(t, err)
	require.Len(t, client.requests, 1)
	assert.Equal(t, "lifecycle-hook", client.requests[0].PluginService)
	assert.Equal(t, "execute", client.requests[0].Action)
	shared, ok := ctx.ShareData().Get("hk-001")
	require.True(t, ok)
	assert.Contains(t, shared, "notified")
	stepOutput, ok := ctx.ShareData().Get("mysql")
	require.True(t, ok)
	assert.Contains(t, stepOutput, "notified")
}

func TestComponentInstanceAction_LifecycleHook_RequiredFalseDoesNotFail(t *testing.T) {
	store := newMockActionComponentStore()
	client := &spyPluginClient{
		responses: []*plugin.ExecuteComponentResponse{{
			Success:      false,
			ErrorMessage: "downstream unavailable",
		}},
	}
	action := NewComponentInstanceActionWithLogger(client, store, zap.NewNop())

	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := &ComponentInstanceParams{
		ComponentID:   "comp-hook",
		ComponentType: "mysql",
		PluginService: "lifecycle-hook",
		HookName:      "hk-002",
		HookEvent:     storemodel.HookEventAfterCreate,
		TemplateRef:   "http-hook",
		Required:      false,
		Config:        map[string]any{"url": "http://example.com"},
	}

	err := action.Run(ctx, params)
	require.NoError(t, err, "required=false should not propagate error")
	require.Len(t, client.requests, 1)

	raw, ok := ctx.ShareData().GetString("hk-002")
	require.True(t, ok, "ShareData should record optional hook failure")
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &parsed))
	assert.Equal(t, true, parsed["bk_hook_failed"])
	assert.Equal(t, false, parsed["bk_hook_required"])
	assert.Contains(t, fmt.Sprint(parsed["bk_hook_error"]), "downstream unavailable")
}

// 发布成功后把本次展开使用的配置集文件版本写入 configset_refs，插件回写跳过引用字段。
func TestComponentInstanceAction_RunAfter_RecordsConfigSetRefsAndPreservesRefs(t *testing.T) {
	store := newMockActionComponentStore()
	desired := `{"script":"{{ configSetFile \"game/start.sh\" }}","name":"x"}`
	store.addInstance(&storemodel.ComponentInstance{
		ComponentID: "comp-app", Name: "app", ComponentType: "binary-app",
		DesiredConfig: storemodel.JSON(desired), HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeAdd, Status: storemodel.StatusDeploying,
	})
	action := &ComponentInstanceAction{pluginClient: plugin.NewMockClient(), componentStore: store}
	ctx := createMockExecuteContext(t, "wf-configset", "task-configset")
	out, err := json.Marshal(map[string]any{
		"ok":                            true,
		plugin.OutputKeyConfigWriteback: map[string]any{"script": "echo expanded", "name": "y"},
	})
	require.NoError(t, err)
	require.NoError(t, ctx.ShareData().Set(ctx.Context(), "app", string(out)))

	refs := storemodel.ConfigSetRefs{{ConfigSet: "game", Version: 3, File: "start.sh", SHA256: "abc"}}
	require.NoError(t, action.RunAfter(ctx, &ComponentInstanceParams{
		InstanceID: "app", ComponentID: "comp-app", ComponentRef: "app", ComponentType: "binary-app",
		Action: ActionCreate, PluginService: "platform-plugin", ConfigSetRefs: refs,
	}))
	inst, err := store.GetByComponentID(context.Background(), "comp-app")
	require.NoError(t, err)
	assert.Equal(t, refs, inst.ConfigSetRefs)
	assert.JSONEq(t, `{"script":"{{ configSetFile \"game/start.sh\" }}","name":"y"}`, string(inst.InputConfig))
}

func TestPreserveConfigSetRefs_NoRefs(t *testing.T) {
	w := map[string]any{"a": "b"}
	assert.Equal(t, w, preserveConfigSetRefs(nil, w))
	assert.Equal(t, w, preserveConfigSetRefs(storemodel.JSON(`{"a":"c"}`), w))
	assert.Equal(t, w, preserveConfigSetRefs(storemodel.JSON(`bad`), w))
}
