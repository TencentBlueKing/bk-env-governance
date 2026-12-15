// Package task provides package functionality.
package task

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestNewService_AllOptions_Applies(t *testing.T) {
	ff, err := taskservice.NewFastFlowManager(&taskservice.FastFlowConfig{
		DatabaseDSN: "mock:mock@tcp(127.0.0.1:3306)/mock",
		DryRun:      true,
		Logger:      zap.NewNop(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ff.Close() })

	store := newMockComponentStore()
	client := plugin.NewMockClientBuilder().Build()
	svc := NewService(
		WithLogger(zap.NewNop()),
		WithFastFlowManager(ff),
		WithPluginClient(client),
		WithComponentStore(store),
		WithEnvironmentStore(nil),
		WithDatabaseDSN("ignored-when-manager-set"),
	)
	require.NotNil(t, svc)
	require.NotNil(t, svc.taskService)
}

func TestNewService_InvalidDatabaseDSN_ShouldExposeInitError(t *testing.T) {
	svc := NewService(
		WithDatabaseDSN("not-a-valid-mysql-dsn"),
		WithLogger(zap.NewNop()),
		WithComponentStore(newMockComponentStore()),
	)
	require.NotNil(t, svc)
	require.Error(t, svc.initErr)
	assert.Contains(t, svc.initErr.Error(), "task service init failed")
}

func TestService_CreateTask_WhenInitFailed_ShouldReturnInitError(t *testing.T) {
	// 测试场景：任务服务初始化失败后，CreateTask 应直接返回初始化错误
	// 前置条件：传入非法 MySQL DSN，develop adapter 初始化失败
	// 输入数据：最小有效 CreateTask 请求
	// 预期结果：返回初始化错误，不再进入任何执行兜底路径
	svc := NewService(
		WithDatabaseDSN("not-a-valid-mysql-dsn"),
		WithLogger(zap.NewNop()),
		WithComponentStore(newMockComponentStore()),
	)
	require.NotNil(t, svc)
	require.Error(t, svc.initErr)

	resp, err := svc.CreateTask(context.Background(), &pb.CreateTaskRequest{
		Name: "init-error-task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "missing-component"},
		},
	})
	assert.ErrorIs(t, err, svc.initErr)
	assert.Nil(t, resp)
}

func TestService_ListTasks_NilRequest(t *testing.T) {
	svc := NewService(WithComponentStore(newMockComponentStore()))
	resp, err := svc.ListTasks(context.Background(), nil)
	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_ListTasks_DefaultPagination(t *testing.T) {
	svc := NewService(WithLogger(zap.NewNop()), WithComponentStore(newMockComponentStore()))
	resp, err := svc.ListTasks(context.Background(), &pb.ListTasksRequest{})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp.Tasks)
	assert.EqualValues(t, 0, resp.Total)
	assert.EqualValues(t, 1, resp.Page)
	assert.EqualValues(t, 20, resp.PageSize)
}

func TestService_ListTasks_CustomPagination(t *testing.T) {
	svc := NewService(WithComponentStore(newMockComponentStore()))
	resp, err := svc.ListTasks(context.Background(), &pb.ListTasksRequest{
		Page: 3, PageSize: 10, EnvironmentId: "e1", Status: "running",
	})
	require.NoError(t, err)
	assert.EqualValues(t, 3, resp.Page)
	assert.EqualValues(t, 10, resp.PageSize)
}

func TestInferActionFromConfigState(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		a, ok := inferActionFromConfigState(nil, model.JSON(`{"x":1}`))
		assert.True(t, ok)
		assert.Equal(t, "create", a)
	})
	t.Run("delete", func(t *testing.T) {
		a, ok := inferActionFromConfigState(model.JSON(`{"x":1}`), nil)
		assert.True(t, ok)
		assert.Equal(t, "delete", a)
	})
	t.Run("update_both_nonempty", func(t *testing.T) {
		a, ok := inferActionFromConfigState(model.JSON(`{}`), model.JSON(`{}`))
		assert.True(t, ok)
		assert.Equal(t, "update", a)
	})
	t.Run("insufficient", func(t *testing.T) {
		_, ok := inferActionFromConfigState(nil, nil)
		assert.False(t, ok)
	})
}

func TestResolvePluginService(t *testing.T) {
	t.Run("metadata_source", func(t *testing.T) {
		meta, err := json.Marshal(map[string]any{"source": "custom-plugin"})
		require.NoError(t, err)
		got := (&model.ComponentInstance{Metadata: meta}).PluginService()
		assert.Equal(t, "custom-plugin", got)
	})
	t.Run("invalid_metadata_json", func(t *testing.T) {
		got := (&model.ComponentInstance{Metadata: model.JSON(`{`)}).PluginService()
		assert.Equal(t, "platform-plugin", got)
	})
	t.Run("default", func(t *testing.T) {
		assert.Equal(t, "platform-plugin", (&model.ComponentInstance{}).PluginService())
	})
}

func TestJsonToMap(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		m, err := jsonToMap(nil)
		require.NoError(t, err)
		assert.Empty(t, m)
	})
	t.Run("invalid", func(t *testing.T) {
		_, err := jsonToMap(model.JSON(`not-json`))
		assert.Error(t, err)
	})
}

func TestProtoStructToMap(t *testing.T) {
	assert.Nil(t, protoStructToMap(nil))
	s, err := structpb.NewStruct(map[string]any{"k": "v"})
	require.NoError(t, err)
	m := protoStructToMap(s)
	assert.Equal(t, "v", m["k"])
}

func TestService_CreateTask_InvalidDesiredConfigJSON(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-bad-json", "ref", "X", "mysql", "mysql-plugin",
		nil, nil,
	)
	inst.DesiredConfig = model.JSON(`not valid json`)
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))
	_, err := svc.CreateTask(context.Background(), &pb.CreateTaskRequest{
		Name: "x",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-bad-json"},
		},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse config")
}

func TestService_CreateTask_InvalidDependenciesJSON_LogsAndContinues(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-bad-deps", "ref", "X", "mysql", "mysql-plugin",
		map[string]any{"p": 1}, nil,
	)
	inst.Dependencies = model.JSON(`{`)
	store.addInstance(inst)
	svc := NewService(WithLogger(zap.NewNop()), WithComponentStore(store))
	resp, err := svc.CreateTask(WithUserID(context.Background(), "u"), &pb.CreateTaskRequest{
		Name: "x",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-bad-deps"},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Task)
}

func TestService_CreateTask_DefaultStepTimeout_ShouldUseTenMinutes(t *testing.T) {
	// 测试场景：未显式设置组件步骤超时时间时，应使用 10 分钟默认值
	// 前置条件：TaskStepSpec.TimeoutSeconds 为 0
	// 输入数据：单个待创建 cluster 组件
	// 预期结果：生成的 DAG 中 params.timeout 为 600 秒，避免 FastFlow 使用 30 秒默认超时
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-cluster-default-timeout", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing"}, nil,
	))
	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-cluster-default-timeout"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 600, steps[0].Timeout)
	assert.NotContains(t, steps[0].Params, "timeout")
}

func TestService_CreateTask_StepTimeout_ShouldUseTemplateActionTimeout(t *testing.T) {
	// 测试场景：部署步骤未传 TimeoutSeconds 时，应使用组件模板该动作的超时。
	// 前置条件：es 模板 managed.create.timeoutSeconds=1900
	// 预期结果：步骤 Timeout=1900，避免 DBM 审批工单在默认 600s 被 FastFlow 取消。
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-es-timeout", "es", "DBM ES", "es", "platform-plugin",
		map[string]any{"cluster_name": "test"}, nil,
	)
	inst.TemplateID = "tpl-es"
	inst.InstanceType = "managed"
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-es",
		InstanceTypes: model.JSON(`{
			"managed": {
				"lifecycle": {
					"create": {"action":"create","timeoutSeconds":1900}
				}
			}
		}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-es-timeout"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 1900, steps[0].Timeout)
	assert.EqualValues(t, 1900, steps[0].Params["timeout"])
	assert.NotContains(t, steps[0].Params, "poll_request_timeout")
}

func TestService_CreateTask_StepTimeout_ShouldNotShortenBelowDefault(t *testing.T) {
	// 测试场景：模板 create 超时小于平台默认 600s 时，步骤等待时长不得被缩短。
	// 前置条件：cluster 模板 managed.create.timeoutSeconds=60（单次插件调用超时）
	// 预期结果：FastFlow 步骤 Timeout 仍为 600；params.timeout 保留 60 给插件调用。
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-cluster-timeout", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing"}, nil,
	)
	inst.TemplateID = "tpl-cluster"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-cluster",
		InstanceTypes: model.JSON(`{
			"managed": {
				"lifecycle": {
					"create": {"action":"create","timeoutSeconds":60}
				}
			}
		}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-cluster-timeout"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 600, steps[0].Timeout)
	assert.EqualValues(t, 60, steps[0].Params["timeout"])
	assert.NotContains(t, steps[0].Params, "poll_request_timeout")
}

func TestService_CreateTask_PollRequestTimeout_ShouldUseTemplateGetTimeout(t *testing.T) {
	// 测试场景：异步组件轮询等就绪时，单次 Get 调用应受模板 get 动作超时约束，
	// 而不是沿用 create 的总时长预算。
	// 前置条件：es 模板 managed.create.timeoutSeconds=1900、get.timeoutSeconds=30
	// 预期结果：params.poll_request_timeout=30，单次 Get 挂起时可快速失败并重试，
	// 不会一次调用吃掉整步轮询预算。
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-es-poll-timeout", "es", "DBM ES", "es", "platform-plugin",
		map[string]any{"cluster_name": "test"}, nil,
	)
	inst.TemplateID = "tpl-es-poll"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-es-poll",
		InstanceTypes: model.JSON(`{
			"managed": {
				"lifecycle": {
					"create": {"action":"create","timeoutSeconds":1900},
					"get": {"action":"get","timeoutSeconds":30}
				}
			}
		}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-es-poll-timeout"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 1900, steps[0].Params["timeout"])
	assert.EqualValues(t, 30, steps[0].Params["poll_request_timeout"])
}

func TestService_CreateTask_PollRequestTimeout_ShouldBeAbsentWithoutTemplateGetAction(t *testing.T) {
	// 测试场景：模板未声明 get 动作时，不写入 poll_request_timeout，
	// 由执行侧回退到原动作超时，保持既有行为。
	// 前置条件：cluster 模板仅声明 create
	// 预期结果：params 不含 poll_request_timeout
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-cluster-no-get", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing"}, nil,
	)
	inst.TemplateID = "tpl-cluster-no-get"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-cluster-no-get",
		InstanceTypes: model.JSON(`{
			"managed": {"lifecycle": {"create": {"timeoutSeconds":60}}}
		}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-cluster-no-get"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.NotContains(t, steps[0].Params, "poll_request_timeout")
}

func TestService_CreateTask_TemplateTimeout_ShouldBatchQueryTemplates(t *testing.T) {
	// 测试场景：多个实例解析超时时，模板通过一次批量查询预取，避免 N+1。
	store := newMockComponentStore()
	for _, id := range []string{"cmp-es-a", "cmp-es-b"} {
		inst := newTestComponentInstance(id, "es", "DBM ES", "es", "platform-plugin",
			map[string]any{"cluster_name": id}, nil)
		inst.TemplateID = "tpl-es-shared"
		inst.InstanceType = model.InstanceTypeManaged
		store.addInstance(inst)
	}
	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-es-shared",
		InstanceTypes: model.JSON(`{
			"managed": {"lifecycle": {"create": {"timeoutSeconds":1900}}}
		}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-es-a"},
		{ActionType: "component_instance", ResourceId: "cmp-es-b"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 2)
	assert.Equal(t, 1, templates.listCalls)
	assert.Equal(t, 0, templates.getCalls)
}

func TestService_CreateTask_TemplateQueryFails_ShouldFallBackToDefaultTimeout(t *testing.T) {
	// 测试场景：模板批量预取失败（DB 不可用）。模板仅用于取动作超时，不应阻断建单。
	// 预期结果：解析步骤成功，步骤超时回退到默认 600s，且不写入 timeout/poll_request_timeout。
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-tpl-err", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing"}, nil,
	)
	inst.TemplateID = "tpl-es-shared"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.listErr = errors.New("db unavailable")
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-tpl-err"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 600, steps[0].Timeout)
	assert.NotContains(t, steps[0].Params, "timeout")
	assert.NotContains(t, steps[0].Params, "poll_request_timeout")
}

func TestActionTimeoutFromTemplate_UsesProtoJSONKeys(t *testing.T) {
	tmpl := &model.ComponentTemplate{
		InstanceTypes: model.JSON(`{
			"managed": {
				"lifecycle": {
					"create": {"timeoutSeconds":1900},
					"delete": {"timeoutSeconds":1200}
				}
			}
		}`),
	}
	assert.EqualValues(t, 1900, actionTimeoutFromTemplate(tmpl, "", pluginActionCreate))
	assert.EqualValues(t, 1200, actionTimeoutFromTemplate(tmpl, model.InstanceTypeManaged, pluginActionDelete))
	assert.EqualValues(t, 0, actionTimeoutFromTemplate(tmpl, model.InstanceTypeManaged, pluginActionUpdate))
}

func TestActionTimeoutFromTemplate_NilTemplate_ShouldReturnZero(t *testing.T) {
	// 测试场景：实例引用的模板记录不存在，预取结果中查不到该 TemplateID，取动作超时不得 panic。
	// 预期结果：返回 0，由调用方回退到默认步骤超时。
	assert.EqualValues(t, 0, actionTimeoutFromTemplate(nil, model.InstanceTypeManaged, pluginActionCreate))
}

func TestService_CreateTask_MissingTemplateRecord_ShouldFallBackToDefaultTimeout(t *testing.T) {
	// 测试场景：组件实例的 TemplateID 指向已不存在的模板记录（脏数据）。
	// 前置条件：模板库中查不到 tpl-missing，批量预取结果为空
	// 预期结果：解析步骤不 panic，步骤超时回退到默认 600s。
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"cmp-missing-tpl", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing"}, nil,
	)
	inst.TemplateID = "tpl-missing"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	svc := NewService(
		WithComponentStore(store),
		WithComponentTemplateStore(newMockTemplateStore()),
	)

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-missing-tpl"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.EqualValues(t, 600, steps[0].Timeout)
}

func TestService_CreateTask_RetryCreate_ShouldNotMergeStatusObjectIntoConfig(t *testing.T) {
	// 测试场景：组件创建失败后重试 create 时，不应把 OutputValues.status 对象合并进输入 config
	// 前置条件：组件状态为 failed，OutputValues 包含 cluster_id/task_id/status 对象
	// 输入数据：单个待创建 cluster 组件
	// 预期结果：生成的步骤 config 保留 cluster_id/task_id 用于恢复，但不包含 status 对象
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-cluster-retry", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"region": "ap-nanjing", "cluster_name": "retry-cluster"}, nil,
	)
	inst.Status = model.StatusFailed
	inst.OutputValues = model.JSON(`{
		"cluster_id":"BCS-K8S-16032",
		"task_id":"task-1",
		"status":{"phase":"CREATE-FAILURE","ready":false,"message":"failed"}
	}`)
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-cluster-retry"},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	config, ok := steps[0].Params["config"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-16032", config["cluster_id"])
	assert.Equal(t, "task-1", config["task_id"])
	assert.NotContains(t, config, "status")
}

func TestService_ResolveComponentInstanceSteps_UpdateShouldOnlyAttachOutputValuesContext(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-targetgroup-update", "targetgroup", "TargetGroup", "targetgroup", "platform-plugin",
		map[string]any{
			"bk_biz_id":     float64(1068),
			"name":          "tg-demo",
			"protocol":      "TCP",
			"port":          float64(8080),
			"region":        "ap-guangzhou",
			"cloud_vpc_id":  "vpc-001",
			"memo":          "latest-input",
			"output_values": map[string]any{},
		},
		nil,
	)
	inst.InputConfig = model.JSON(`{
		"bk_biz_id": 1068,
		"name": "tg-demo",
		"protocol": "TCP",
		"port": 8080,
		"region": "ap-guangzhou",
		"cloud_vpc_id": "vpc-001"
	}`)
	inst.OutputValues = model.JSON(`{
		"target_group_id":"tg-001",
		"memo":"stale-output",
		"status":{"phase":"running","ready":false}
	}`)
	inst.PendingChangeType = model.PendingChangeTypeConfigUpdate
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-targetgroup-update"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	config, ok := steps[0].Params["config"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "update", steps[0].Action)
	assert.NotContains(t, config, "target_group_id")
	assert.Equal(t, "latest-input", config["memo"])

	outputValues, ok := config["output_values"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "tg-001", outputValues["target_group_id"])
	assert.Equal(t, "stale-output", outputValues["memo"])
}

func TestMergeOutputIntoConfig_UpdateOutputValuesFallback(t *testing.T) {
	persistedOutput := map[string]any{"target_group_id": "persisted-tg"}
	tests := []struct {
		name     string
		config   map[string]any
		expected map[string]any
	}{
		{
			name:     "missing output values",
			config:   map[string]any{},
			expected: persistedOutput,
		},
		{
			name:     "nil output values",
			config:   map[string]any{"output_values": nil},
			expected: persistedOutput,
		},
		{
			name:     "empty output values",
			config:   map[string]any{"output_values": map[string]any{}},
			expected: persistedOutput,
		},
		{
			name: "non-empty output values",
			config: map[string]any{
				"output_values": map[string]any{"target_group_id": "explicit-tg"},
			},
			expected: map[string]any{"target_group_id": "explicit-tg"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mergeOutputIntoConfig(tt.config, persistedOutput, pluginActionUpdate)

			assert.Equal(t, tt.expected, tt.config["output_values"])
		})
	}
}

func TestService_ResolveComponentInstanceSteps_CreateRetryShouldMergeListenerIDsFromOutputValues(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-listener-create-retry", "listener", "Listener", "listener", "platform-plugin",
		map[string]any{
			"bk_biz_id":       float64(1068),
			"hcm_lb_id":       "lb-001",
			"name":            "listen1",
			"protocol":        "TCP",
			"port":            float64(8081),
			"target_group_id": "0005k31f",
		},
		nil,
	)
	inst.OutputValues = model.JSON(`{
		"listener_id":"0005jb72",
		"cloud_id":"lbl-9goivzlu",
		"binding_status":"success"
	}`)
	inst.Status = model.StatusFailed
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-listener-create-retry"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	config, ok := steps[0].Params["config"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "create", steps[0].Action)
	assert.Equal(t, "0005jb72", config["listener_id"])
	assert.Equal(t, "lbl-9goivzlu", config["cloud_id"])
	assert.NotContains(t, config, "binding_status")
}

func TestService_CreateTask_DependencyFallback_ComponentIDToRef(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"dep-a", "a", "A", "mysql", "mysql-plugin",
		map[string]any{"p": 1}, nil,
	))
	deps, _ := json.Marshal([]model.ComponentDependency{
		{ComponentID: "dep-a", ComponentRef: "", IsRequired: true},
	})
	inst := newTestComponentInstance(
		"dep-b", "b", "B", "redis", "redis-plugin",
		map[string]any{"p": 2}, nil,
	)
	inst.Dependencies = deps
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))
	resp, err := svc.CreateTask(context.Background(), &pb.CreateTaskRequest{
		Name: "deps",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "dep-a"},
			{ActionType: "component_instance", ResourceId: "dep-b"},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
}

func TestService_BuildTaskError_EarlyExit(t *testing.T) {
	svc := NewService(WithComponentStore(newMockComponentStore()))
	ctx := context.Background()
	assert.Nil(t, svc.buildTaskError(ctx, "tid", "running"))
	assert.Nil(t, svc.buildTaskError(ctx, "", "failed"))
}

func TestDeriveTaskStatus(t *testing.T) {
	svc := NewService(WithComponentStore(newMockComponentStore()))
	ctx := context.Background()
	assert.Equal(t, "", svc.deriveTaskStatus(ctx, nil))
	assert.Equal(t, "success", svc.deriveTaskStatus(ctx, &taskservice.GetTaskResponse{Status: "success", TaskID: "x"}))
	assert.Equal(t, "running", svc.deriveTaskStatus(ctx, &taskservice.GetTaskResponse{Status: "running", TaskID: ""}))
	// Dry-run GetTaskSteps returns no steps → stays running
	assert.Equal(
		t,
		"running",
		svc.deriveTaskStatus(
			ctx,
			&taskservice.GetTaskResponse{Status: "running", TaskID: "any-id"},
		),
	)
}

// 输出中的 policies 是策略生效状态（按策略键索引），不是声明；合并输出时不得覆盖配置中声明的 policies，
// 否则无变更重新部署时规划器读不到声明，会删除全部子资源。
func TestMergeOutputIntoConfig_GetKeepsDeclaredPolicies(t *testing.T) {
	declared := map[string]any{"listeners": []any{map[string]any{"name": "dirsvr", "protocol": "TCP"}}}
	config := map[string]any{"region": "ap-nanjing", "policies": declared}
	output := map[string]any{
		"load_balancer_id": "lb-1",
		"policies":         map[string]any{"listener/dirsvr": map[string]any{"status": "effective"}},
	}

	mergeOutputIntoConfig(config, output, pluginActionGet)

	assert.Equal(t, declared, config["policies"], "声明的 policies 保持不变")
	assert.Equal(t, "lb-1", config["load_balancer_id"], "其他输出照常合并")
}

func TestMergeOutputIntoConfig_DeleteKeepsDeclaredPolicies(t *testing.T) {
	declared := map[string]any{"rules": []any{}}
	config := map[string]any{"policies": declared}
	mergeOutputIntoConfig(config, map[string]any{"policies": map[string]any{"x/": map[string]any{}}}, pluginActionDelete)
	assert.Equal(t, declared, config["policies"])
}
