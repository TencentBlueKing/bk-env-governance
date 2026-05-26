// Package service provides package functionality.
package service

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

// skipIfNoDatabase skips the test if DATABASE_DSN is not set.
func skipIfNoDatabase(t *testing.T) {
	t.Helper()
	if os.Getenv("DATABASE_DSN") == "" {
		t.Skip("DATABASE_DSN not set, skipping integration test")
	}
}

func TestNewDAGBuilder(t *testing.T) {
	// 测试场景：创建新的 DAG Builder 应返回正确初始化的实例
	builder := NewDAGBuilder("test-workflow")

	assert.NotNil(t, builder)
	assert.Equal(t, "test-workflow", builder.workflowID)
	assert.Empty(t, builder.tasks)
	assert.Empty(t, builder.taskIndex)
}

func TestDAGBuilder_AddTask(t *testing.T) {
	// 测试场景：添加任务应成功
	builder := NewDAGBuilder("test-workflow")

	task := &engine.WorkflowTaskDef{
		Name: "task1",
	}

	err := builder.AddTask(task)
	require.NoError(t, err)
	assert.Equal(t, 1, builder.GetTaskCount())
	assert.True(t, builder.HasTask("task1"))
}

func TestDAGBuilder_AddTask_Nil(t *testing.T) {
	// 测试场景：添加 nil 任务应返回错误
	builder := NewDAGBuilder("test-workflow")

	err := builder.AddTask(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

func TestDAGBuilder_AddTask_EmptyName(t *testing.T) {
	// 测试场景：添加空名称任务应返回错误
	builder := NewDAGBuilder("test-workflow")

	task := &engine.WorkflowTaskDef{}

	err := builder.AddTask(task)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "name is required")
}

func TestDAGBuilder_AddTask_Duplicate(t *testing.T) {
	// 测试场景：添加重复任务名称应返回错误
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task1"}

	err := builder.AddTask(task1)
	require.NoError(t, err)

	err = builder.AddTask(task2)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate task name")
}

func TestDAGBuilder_AddDependency(t *testing.T) {
	// 测试场景：添加任务依赖应成功
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}

	builder.AddTask(task1)
	builder.AddTask(task2)

	err := builder.AddDependency("task2", "task1")
	require.NoError(t, err)

	retrievedTask, _ := builder.GetTask("task2")
	assert.Contains(t, retrievedTask.DependOn, "task1")
}

func TestDAGBuilder_AddDependency_TaskNotFound(t *testing.T) {
	// 测试场景：依赖不存在的任务应返回错误
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	builder.AddTask(task1)

	err := builder.AddDependency("task1", "nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dependency task not found")
}

func TestDAGBuilder_AddDependency_SelfDependency(t *testing.T) {
	// 测试场景：任务不能依赖自己
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	builder.AddTask(task1)

	err := builder.AddDependency("task1", "task1")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot depend on itself")
}

func TestDAGBuilder_AddDependency_DuplicateDependency(t *testing.T) {
	// 测试场景：重复添加相同依赖应被忽略
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}

	builder.AddTask(task1)
	builder.AddTask(task2)

	err := builder.AddDependency("task2", "task1")
	require.NoError(t, err)

	err = builder.AddDependency("task2", "task1")
	require.NoError(t, err) // Should not error, just skip

	retrievedTask, _ := builder.GetTask("task2")
	assert.Len(t, retrievedTask.DependOn, 1)
}

func TestDAGBuilder_Build_EmptyDAG(t *testing.T) {
	// 测试场景：空 DAG 应返回错误
	builder := NewDAGBuilder("test-workflow")

	dag, err := builder.Build()
	assert.Error(t, err)
	assert.Nil(t, dag)
	assert.Contains(t, err.Error(), "at least one task")
}

func TestDAGBuilder_Build_LinearDAG(t *testing.T) {
	// 测试场景：构建线性 DAG 应成功
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}
	task3 := &engine.WorkflowTaskDef{Name: "task3"}

	builder.AddTask(task1)
	builder.AddTask(task2)
	builder.AddTask(task3)

	builder.AddDependency("task2", "task1")
	builder.AddDependency("task3", "task2")

	dag, err := builder.Build()
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Equal(t, "test-workflow", dag.ID)
	assert.Len(t, dag.Tasks, 3)
}

func TestDAGBuilder_Build_ParallelDAG(t *testing.T) {
	// 测试场景：构建并行 DAG 应成功
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}
	task3 := &engine.WorkflowTaskDef{Name: "task3"}

	builder.AddTask(task1)
	builder.AddTask(task2)
	builder.AddTask(task3)

	// No dependencies - all parallel
	dag, err := builder.Build()
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Len(t, dag.Tasks, 3)

	// Verify no dependencies
	for _, task := range dag.Tasks {
		assert.Empty(t, task.DependOn)
	}
}

func TestDAGBuilder_Build_DiamondDAG(t *testing.T) {
	// 测试场景：构建菱形 DAG 应成功
	// task1
	//  / \
	// task2 task3
	//  \ /
	// task4
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}
	task3 := &engine.WorkflowTaskDef{Name: "task3"}
	task4 := &engine.WorkflowTaskDef{Name: "task4"}

	builder.AddTask(task1)
	builder.AddTask(task2)
	builder.AddTask(task3)
	builder.AddTask(task4)

	builder.AddDependency("task2", "task1")
	builder.AddDependency("task3", "task1")
	builder.AddDependency("task4", "task2")
	builder.AddDependency("task4", "task3")

	dag, err := builder.Build()
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Len(t, dag.Tasks, 4)
}

func TestDAGBuilder_Build_CircularDependency(t *testing.T) {
	// 测试场景：循环依赖应返回错误
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	task2 := &engine.WorkflowTaskDef{Name: "task2"}
	task3 := &engine.WorkflowTaskDef{Name: "task3"}

	builder.AddTask(task1)
	builder.AddTask(task2)
	builder.AddTask(task3)

	// Create cycle: task1 -> task2 -> task3 -> task1
	builder.AddDependency("task2", "task1")
	builder.AddDependency("task3", "task2")
	builder.AddDependency("task1", "task3")

	dag, err := builder.Build()
	assert.Error(t, err)
	assert.Nil(t, dag)
	assert.Contains(t, err.Error(), "circular dependency")
}

func TestDAGBuilder_GetTask(t *testing.T) {
	// 测试场景：获取已存在的任务应成功
	builder := NewDAGBuilder("test-workflow")

	task1 := &engine.WorkflowTaskDef{Name: "task1"}
	builder.AddTask(task1)

	retrievedTask, err := builder.GetTask("task1")
	require.NoError(t, err)
	assert.Equal(t, "task1", retrievedTask.Name)
}

func TestDAGBuilder_GetTask_NotFound(t *testing.T) {
	// 测试场景：获取不存在的任务应返回错误
	builder := NewDAGBuilder("test-workflow")

	task, err := builder.GetTask("nonexistent")
	assert.Error(t, err)
	assert.Nil(t, task)
	assert.Contains(t, err.Error(), "not found")
}

func TestCreateLinearDAG(t *testing.T) {
	// 测试场景：创建线性 DAG 应成功
	taskNames := []string{"task1", "task2", "task3"}

	dag, err := CreateLinearDAG("test-workflow", taskNames)
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Len(t, dag.Tasks, 3)

	// Verify dependencies
	assert.Empty(t, dag.Tasks[0].DependOn)
	assert.Equal(t, []string{"task1"}, dag.Tasks[1].DependOn)
	assert.Equal(t, []string{"task2"}, dag.Tasks[2].DependOn)
}

func TestCreateLinearDAG_EmptyList(t *testing.T) {
	// 测试场景：空任务列表应返回错误
	dag, err := CreateLinearDAG("test-workflow", []string{})
	assert.Error(t, err)
	assert.Nil(t, dag)
	assert.Contains(t, err.Error(), "cannot be empty")
}

func TestCreateParallelDAG(t *testing.T) {
	// 测试场景：创建并行 DAG 应成功
	taskNames := []string{"task1", "task2", "task3"}

	dag, err := CreateParallelDAG("test-workflow", taskNames)
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Len(t, dag.Tasks, 3)

	// Verify no dependencies (all parallel)
	for _, task := range dag.Tasks {
		assert.Empty(t, task.DependOn)
	}
}

func TestCreateParallelDAG_EmptyList(t *testing.T) {
	// 测试场景：空任务列表应返回错误
	dag, err := CreateParallelDAG("test-workflow", []string{})
	assert.Error(t, err)
	assert.Nil(t, dag)
	assert.Contains(t, err.Error(), "cannot be empty")
}

func TestComponentTaskBuilder_Build(t *testing.T) {
	// 测试场景：构建组件任务应成功
	builder := NewComponentTaskBuilder("test-task")

	task, err := builder.
		WithComponent("comp-123", "mysql").
		WithAction("create").
		WithPlugin("mysql-plugin").
		WithConfig(map[string]any{"port": 3306}).
		WithCredentials(map[string]any{"password": "secret"}).
		DependsOn("task1").
		Build()

	require.NoError(t, err)
	assert.NotNil(t, task)
	assert.Equal(t, "test-task", task.Name)
	assert.Contains(t, task.DependOn, "task1")
}

func TestComponentTaskBuilder_Build_MissingRequired(t *testing.T) {
	// 测试场景：缺少必需字段应返回错误
	testCases := []struct {
		name        string
		builder     *ComponentTaskBuilder
		expectedErr string
	}{
		{
			name:        "missing task name",
			builder:     NewComponentTaskBuilder(""),
			expectedErr: "task name is required",
		},
		{
			name: "missing component ID",
			builder: NewComponentTaskBuilder("task1").
				WithAction("create"),
			expectedErr: "component ID is required",
		},
		{
			name: "missing action",
			builder: NewComponentTaskBuilder("task1").
				WithComponent("comp-123", "mysql"),
			expectedErr: "action is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			task, err := tc.builder.Build()
			assert.Error(t, err)
			assert.Nil(t, task)
			assert.Contains(t, err.Error(), tc.expectedErr)
		})
	}
}

func TestFastFlowManager_New(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：创建 FastFlowManager 应成功
	cfg := &FastFlowConfig{
		DatabaseDSN:    os.Getenv("DATABASE_DSN"),
		WorkerCount:    4,
		LeaderElection: true,
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)
	assert.NotNil(t, manager)
	assert.False(t, manager.initialized)
}

func TestFastFlowManager_New_MissingConfig(t *testing.T) {
	// 测试场景：缺少配置应返回错误
	manager, err := NewFastFlowManager(nil)
	assert.Error(t, err)
	assert.Nil(t, manager)
	assert.Contains(t, err.Error(), "required")
}

func TestFastFlowManager_New_MissingDSN(t *testing.T) {
	// 测试场景：缺少 DSN 应返回错误
	cfg := &FastFlowConfig{
		WorkerCount: 4,
	}

	manager, err := NewFastFlowManager(cfg)
	assert.Error(t, err)
	assert.Nil(t, manager)
	assert.Contains(t, err.Error(), "DatabaseDSN")
}

func TestFastFlowManager_RunDAG(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：运行 DAG 应返回实例 ID
	cfg := &FastFlowConfig{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)

	dag := &engine.WorkflowDAG{
		ID: "test-dag",
		Tasks: []engine.WorkflowTaskDef{
			{Name: "task1"},
		},
	}

	req := &RunDAGRequest{
		WorkflowID: "test-workflow",
		DAG:        dag,
		Variables:  map[string]any{"key": "value"},
		Context:    context.Background(),
	}

	resp, err := manager.RunDAG(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotEmpty(t, resp.DagInsID)
	assert.Equal(t, "running", resp.Status)
}

func TestFastFlowManager_RunDAG_ValidationErrors(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：运行 DAG 时的参数验证
	cfg := &FastFlowConfig{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)

	testCases := []struct {
		name        string
		req         *RunDAGRequest
		expectedErr string
	}{
		{
			name:        "nil request",
			req:         nil,
			expectedErr: "required",
		},
		{
			name:        "missing workflow ID",
			req:         &RunDAGRequest{},
			expectedErr: "WorkflowID is required",
		},
		{
			name: "missing DAG",
			req: &RunDAGRequest{
				WorkflowID: "test",
			},
			expectedErr: "DAG is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := manager.RunDAG(context.Background(), tc.req)
			assert.Error(t, err)
			assert.Nil(t, resp)
			assert.Contains(t, err.Error(), tc.expectedErr)
		})
	}
}

func TestFastFlowManager_GetWorkflowInstance(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：获取工作流实例应成功
	cfg := &FastFlowConfig{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)

	req := &GetWorkflowInstanceRequest{
		DagInsID: "dag-ins-123",
	}

	resp, err := manager.GetWorkflowInstance(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "dag-ins-123", resp.DagInsID)
}

func TestFastFlowManager_GetTaskInstances(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：获取任务实例列表应成功
	cfg := &FastFlowConfig{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)

	req := &GetTaskInstancesRequest{
		DagInsID: "dag-ins-123",
	}

	resp, err := manager.GetTaskInstances(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Tasks)
}

func TestFastFlowManager_Close(t *testing.T) {
	skipIfNoDatabase(t) // Requires real database connection
	// 测试场景：关闭 Manager 应成功
	cfg := &FastFlowConfig{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
	}

	manager, err := NewFastFlowManager(cfg)
	require.NoError(t, err)

	err = manager.Close()
	assert.NoError(t, err)
}
