// Package service provides package functionality.
package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

func newTestTaskService(t *testing.T) *TaskService {
	t.Helper()
	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: NewLocalDryRunWorkflowEngine(),
		PluginClient:   plugin.NewMockClient(),
	})
	require.NoError(t, err)
	return svc
}

func TestNewTaskService(t *testing.T) {
	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: NewLocalDryRunWorkflowEngine(),
		PluginClient:   plugin.NewMockClient(),
	})
	require.NoError(t, err)
	assert.NotNil(t, svc)
}

func TestNewTaskService_MissingConfig(t *testing.T) {
	// 测试场景：缺少配置应返回错误
	svc, err := NewTaskService(nil)
	assert.Error(t, err)
	assert.Nil(t, svc)
}

func TestTaskService_CreateTask_Success(t *testing.T) {
	svc := newTestTaskService(t)

	req := &CreateTaskRequest{
		Name:        "test-task",
		Description: "Test task",
		Steps: []*StepSpec{
			{
				StepKey:    "mysql",
				Name:       "Create MySQL",
				ActionType: ActionTypeComponentInstance,
				Action:     "create",
				Target: &StepTarget{
					ResourceType:  "component",
					ResourceID:    "comp-1",
					ComponentType: "mysql",
					PluginService: "mysql-plugin",
				},
				Params: map[string]any{
					"config": map[string]any{"port": float64(3306)},
				},
				Timeout: 300,
			},
		},
		Variables: map[string]any{"env": "test"},
		Operator:  "user1",
	}

	resp, err := svc.CreateTask(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotEmpty(t, resp.TaskID)
	assert.Equal(t, "init", resp.Status, "CreateTask only creates; status is init until StartTask")
}

func TestTaskService_CreateTask_ValidationErrors(t *testing.T) {
	svc := newTestTaskService(t)

	testCases := []struct {
		name        string
		req         *CreateTaskRequest
		expectedErr string
	}{
		{
			name:        "nil request",
			req:         nil,
			expectedErr: "required",
		},
		{
			name: "missing name",
			req: &CreateTaskRequest{
				Steps: []*StepSpec{
					{StepKey: "step-1", ActionType: ActionTypeComponentInstance},
				},
			},
			expectedErr: "name is required",
		},
		{
			name: "empty steps",
			req: &CreateTaskRequest{
				Name:  "test",
				Steps: []*StepSpec{},
			},
			expectedErr: "at least one step",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := svc.CreateTask(context.Background(), tc.req)
			assert.Error(t, err)
			assert.Nil(t, resp)
			assert.Contains(t, err.Error(), tc.expectedErr)
		})
	}
}

func TestTaskService_CreateTask_WithDependencies(t *testing.T) {
	svc := newTestTaskService(t)

	req := &CreateTaskRequest{
		Name: "task-with-deps",
		Steps: []*StepSpec{
			{
				StepKey:    "mysql",
				Name:       "Create MySQL",
				ActionType: ActionTypeComponentInstance,
				Action:     "create",
				Target: &StepTarget{
					ResourceType:  "component",
					ResourceID:    "comp-1",
					ComponentType: "mysql",
					PluginService: "mysql-plugin",
				},
				Params: map[string]any{
					"config": map[string]any{"port": float64(3306)},
				},
			},
			{
				StepKey:      "app",
				Name:         "Create App",
				ActionType:   ActionTypeComponentInstance,
				Action:       "create",
				Dependencies: []string{"mysql"}, // Depends on mysql step
				Target: &StepTarget{
					ResourceType:  "component",
					ResourceID:    "comp-2",
					ComponentType: "app",
					PluginService: "app-plugin",
				},
				Params: map[string]any{
					"config": map[string]any{"db_host": "{{ .mysql.host }}"},
				},
			},
		},
	}

	resp, err := svc.CreateTask(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestTaskService_CreateTask_UnsupportedActionType(t *testing.T) {
	svc := newTestTaskService(t)

	req := &CreateTaskRequest{
		Name: "task-unknown-action",
		Steps: []*StepSpec{
			{
				StepKey:    "step-1",
				Name:       "Unknown Step",
				ActionType: "unknown_type",
				Action:     "execute",
				Target: &StepTarget{
					ResourceType: "script",
					ResourceID:   "script-1",
				},
			},
		},
	}

	resp, err := svc.CreateTask(context.Background(), req)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unsupported action_type")
}

func TestBuildDAGFromSteps(t *testing.T) {
	svc := newTestTaskService(t)

	steps := []*StepSpec{
		{
			StepKey:    "mysql",
			Name:       "Create MySQL",
			ActionType: ActionTypeComponentInstance,
			Action:     "create",
			Target: &StepTarget{
				ResourceType:  "component",
				ResourceID:    "comp-1",
				ComponentType: "mysql",
				PluginService: "mysql-plugin",
			},
			Params: map[string]any{
				"config": map[string]any{"port": float64(3306)},
			},
		},
		{
			StepKey:      "redis",
			Name:         "Create Redis",
			ActionType:   ActionTypeComponentInstance,
			Action:       "create",
			Dependencies: []string{"mysql"},
			Target: &StepTarget{
				ResourceType:  "component",
				ResourceID:    "comp-2",
				ComponentType: "redis",
				PluginService: "redis-plugin",
			},
			Params: map[string]any{
				"config": map[string]any{"port": float64(6379)},
			},
		},
	}

	dag, err := svc.buildDAGFromSteps("test-workflow", steps)
	require.NoError(t, err)
	assert.NotNil(t, dag)
	assert.Len(t, dag.Tasks, 2)

	// Verify dependencies
	assert.Empty(t, dag.Tasks[0].DependOn)
	assert.Equal(t, []string{"mysql"}, dag.Tasks[1].DependOn)
}

func TestBuildDAGFromSteps_WithTimeout_ShouldPreserveTimeoutForEngine(t *testing.T) {
	// 测试场景：组件步骤设置超时时间时，DAG DTO 必须保留该超时供 FastFlow 引擎使用
	// 前置条件：StepSpec.Timeout 设置为 600 秒
	// 输入数据：单个 component_instance 步骤
	// 预期结果：WorkflowTaskDef.TimeoutSecs 等于 600，避免 FastFlow 使用默认 30 秒
	svc := newTestTaskService(t)

	steps := []*StepSpec{
		{
			StepKey:    "cluster",
			Name:       "Create Cluster",
			ActionType: ActionTypeComponentInstance,
			Action:     "create",
			Target: &StepTarget{
				ResourceType:  "component",
				ResourceID:    "cmp-cluster",
				ComponentType: "cluster",
				PluginService: "platform-plugin",
			},
			Params:  map[string]any{"config": map[string]any{"region": "ap-nanjing"}},
			Timeout: 600,
		},
	}

	dag, err := svc.buildDAGFromSteps("test-timeout-workflow", steps)
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)
	assert.Equal(t, 600, dag.Tasks[0].TimeoutSecs)
}

func TestTaskService_GetTask_Success(t *testing.T) {
	svc := newTestTaskService(t)

	createResp, err := svc.CreateTask(context.Background(), &CreateTaskRequest{
		Name: "task-get",
		Steps: []*StepSpec{
			{
				StepKey:    "step-1",
				Name:       "Create Step",
				ActionType: ActionTypeComponentInstance,
				Action:     "create",
				Target: &StepTarget{
					ResourceType:  "component",
					ResourceID:    "comp-1",
					ComponentType: "mysql",
					PluginService: "mysql-plugin",
				},
				Params: map[string]any{"config": map[string]any{"port": float64(3306)}},
			},
		},
	})
	require.NoError(t, err)

	req := &GetTaskRequest{
		TaskID: createResp.TaskID,
	}

	resp, err := svc.GetTask(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, createResp.TaskID, resp.TaskID)
}

func TestTaskService_GetTask_ValidationErrors(t *testing.T) {
	svc := newTestTaskService(t)

	testCases := []struct {
		name        string
		req         *GetTaskRequest
		expectedErr string
	}{
		{
			name:        "nil request",
			req:         nil,
			expectedErr: "required",
		},
		{
			name:        "missing task ID",
			req:         &GetTaskRequest{},
			expectedErr: "TaskID is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := svc.GetTask(context.Background(), tc.req)
			assert.Error(t, err)
			assert.Nil(t, resp)
			assert.Contains(t, err.Error(), tc.expectedErr)
		})
	}
}

func TestTaskService_ListTasks(t *testing.T) {
	svc := newTestTaskService(t)

	req := &ListTasksRequest{
		Page:     1,
		PageSize: 20,
	}

	resp, err := svc.ListTasks(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 20, resp.PageSize)
}

func TestTaskService_ListTasks_Defaults(t *testing.T) {
	svc := newTestTaskService(t)

	req := &ListTasksRequest{} // Empty request, should use defaults

	resp, err := svc.ListTasks(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 20, resp.PageSize)
}

func TestTaskService_GetTaskSteps(t *testing.T) {
	svc := newTestTaskService(t)

	req := &GetTaskStepsRequest{
		TaskID: "task-123",
	}

	resp, err := svc.GetTaskSteps(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Steps)
}

func TestTaskService_GetTaskStep(t *testing.T) {
	svc := newTestTaskService(t)

	req := &GetTaskStepRequest{
		TaskID: "task-123",
		StepID: "step-456",
	}

	_, err := svc.GetTaskStep(context.Background(), req)
	assert.Error(t, err)
}
