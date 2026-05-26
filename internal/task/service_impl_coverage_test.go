// Package task provides package functionality.
package task

import (
	"context"
	"encoding/json"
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
		got := resolvePluginService(&model.ComponentInstance{Metadata: meta})
		assert.Equal(t, "custom-plugin", got)
	})
	t.Run("invalid_metadata_json", func(t *testing.T) {
		got := resolvePluginService(&model.ComponentInstance{Metadata: model.JSON(`{`)})
		assert.Equal(t, "platform-plugin", got)
	})
	t.Run("default", func(t *testing.T) {
		assert.Equal(t, "platform-plugin", resolvePluginService(&model.ComponentInstance{}))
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
