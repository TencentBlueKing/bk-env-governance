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

func TestBuildDAGFromSteps_ShouldKeepPluginTimeoutSeparateFromStepTimeout(t *testing.T) {
	// 测试场景：步骤超时给 FastFlow；插件调用超时与单次 Get 超时写入 params。
	// 轮询总时长由 Action 按步骤 ctx deadline 现算，不经 params 透传。
	svc := newTestTaskService(t)

	steps := []*StepSpec{
		{
			StepKey:    "cluster",
			ActionType: ActionTypeComponentInstance,
			Action:     "create",
			Target: &StepTarget{
				ResourceType:  "component",
				ResourceID:    "cmp-cluster",
				ComponentType: "cluster",
				PluginService: "platform-plugin",
			},
			Params: map[string]any{
				"config":               map[string]any{"region": "ap-nanjing"},
				"timeout":              int32(60),
				"poll_request_timeout": int32(30),
			},
			Timeout: 600,
		},
	}

	dag, err := svc.buildDAGFromSteps("test-split-timeout-workflow", steps)
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)
	assert.Equal(t, 600, dag.Tasks[0].TimeoutSecs)
	assert.EqualValues(t, 60, dag.Tasks[0].Params["timeout"])
	assert.NotContains(t, dag.Tasks[0].Params, "poll_timeout")
	assert.EqualValues(t, 30, dag.Tasks[0].Params["poll_request_timeout"])
}

func TestBuildDAGFromSteps_LifecycleHookSerializesNameOnly(t *testing.T) {
	svc := newTestTaskService(t)

	steps := []*StepSpec{
		{
			StepKey:    "update#after#hk-1",
			Name:       "Notify",
			ActionType: ActionTypeComponentInstance,
			Action:     "update",
			Target: &StepTarget{
				ResourceType:  "hook",
				ResourceID:    "comp-1",
				ResourceName:  "mysql",
				PluginService: "lifecycle-hook",
			},
			Params: map[string]any{
				"name":         "hk-1",
				"hook_event":   "afterUpdate",
				"template_ref": "http-hook",
				"required":     true,
				"config": map[string]any{
					"method": "POST",
					"url":    "http://127.0.0.1/callback",
				},
			},
			Dependencies: []string{"cluster"},
			Timeout:      30,
		},
	}

	dag, err := svc.buildDAGFromSteps("test-workflow", steps)
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)

	params := dag.Tasks[0].Params
	assert.Equal(t, "Notify", params["display_name"])
	assert.Equal(t, "mysql", params["target_name"])
	assert.Equal(t, "update#after#hk-1", params["component_ref"])
	assert.Equal(t, "hk-1", params["name"])
	assert.NotContains(t, params, "hook_id")
	assert.Equal(t, "afterUpdate", params["hook_event"])
	assert.Equal(t, "http-hook", params["template_ref"])
	assert.Equal(t, true, params["required"])
	assert.Equal(t, []string{"cluster"}, params["dependencies"])
}

func TestBuildDAGFromSteps_OperationPassesThrough(t *testing.T) {
	svc := newTestTaskService(t)
	steps := []*StepSpec{{
		StepKey:    "zone_a",
		ActionType: ActionTypeComponentInstance,
		Action:     "_custom_action",
		Target:     &StepTarget{ResourceType: "component", ResourceID: "comp-1", ComponentType: "tcaplus"},
		Params:     map[string]any{"config": map[string]any{}, "operation": "truncate"},
		Timeout:    1800,
	}}

	dag, err := svc.buildDAGFromSteps("test-workflow", steps)
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)
	assert.Equal(t, "truncate", dag.Tasks[0].Params["operation"])
	assert.Equal(t, "_custom_action", dag.Tasks[0].Params["action"])
}

func TestBuildDAGFromSteps_ComponentInstance_ParamsDependenciesMatchDependOn(t *testing.T) {
	svc := newTestTaskService(t)
	steps := []*StepSpec{
		{
			StepKey:      "namespace",
			Name:         "Namespace",
			ActionType:   ActionTypeComponentInstance,
			Action:       "update",
			Dependencies: []string{"update#after#hook-last"},
			Params: map[string]any{
				"display_dependencies": []string{"cluster"},
				"config":               map[string]any{"k": 1},
			},
			Target: &StepTarget{
				ResourceType:  "component",
				ResourceID:    "cmp-ns",
				ComponentType: "namespace",
				PluginService: "platform-plugin",
			},
		},
	}

	dag, err := svc.buildDAGFromSteps("wf-1", steps)
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)

	assert.Equal(t, []string{"update#after#hook-last"}, dag.Tasks[0].DependOn)
	p := dag.Tasks[0].Params
	assert.Equal(t, []string{"update#after#hook-last"}, p["dependencies"])
	dd, ok := p["display_dependencies"].([]string)
	require.True(t, ok, "display_dependencies should be []string")
	assert.Equal(t, []string{"cluster"}, dd)
}

// nestedTemplateStepSpec 构造含嵌套模板的步骤：config 的数组元素字段、render_data
// 的对象套对象、context 的强类型 map 都写入未解析的平台模板表达式。
func nestedTemplateStepSpec() *StepSpec {
	return &StepSpec{
		StepKey:    "udns",
		Name:       "UDNS",
		ActionType: ActionTypeComponentInstance,
		Action:     "create",
		Target: &StepTarget{
			ResourceType:  "component",
			ResourceID:    "comp-udns",
			ResourceName:  "udns",
			ComponentType: "udns",
			PluginService: "platform-plugin",
		},
		Params: map[string]any{
			"config": map[string]any{
				"host": "{{ .mysql.host }}",
				"config": []any{
					map[string]any{"content": "{{ .bkenv_test_clb.private_ipv4_address }}", "route": "0-0-0"},
				},
			},
			"render_data": map[string]any{
				"udns": map[string]any{
					"meta": map[string]any{"extra": map[string]any{"url": "{{ .cluster.endpoint }}"}},
				},
			},
			"context": map[string]string{"tpl_field": "{{ .mysql.host }}"},
		},
		Timeout: 30,
	}
}

// TestBuildDAGFromSteps_EscapesTemplatePayloadFieldsOnly 覆盖 AC-002 / AC-004 / AC-007：
// 只转义承载平台模板的 config、render_data、context，不改写步骤元数据。
func TestBuildDAGFromSteps_EscapesTemplatePayloadFieldsOnly(t *testing.T) {
	svc := newTestTaskService(t)
	spec := nestedTemplateStepSpec()
	spec.Name = "UDNS {{ literal }}"

	dag, err := svc.buildDAGFromSteps("wf-escape", []*StepSpec{spec})
	require.NoError(t, err)
	require.Len(t, dag.Tasks, 1)

	params := dag.Tasks[0].Params
	config := params["config"].(map[string]any)
	assert.Equal(t, `\{\{ .mysql.host \}\}`, config["host"])
	records := config["config"].([]any)
	assert.Equal(t, `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`,
		records[0].(map[string]any)["content"])

	renderData := params["render_data"].(map[string]any)
	udns := renderData["udns"].(map[string]any)
	meta := udns["meta"].(map[string]any)
	extra := meta["extra"].(map[string]any)
	assert.Equal(t, `\{\{ .cluster.endpoint \}\}`, extra["url"])

	// context 必须保持 map[string]string，否则 mapstructure 无法解码回 Context 字段
	ctxParam, ok := params["context"].(map[string]string)
	require.True(t, ok, "context should remain map[string]string")
	assert.Equal(t, `\{\{ .mysql.host \}\}`, ctxParam["tpl_field"])

	// 元数据不属于平台模板载荷，不应被边界防护改写。
	assert.Equal(t, "udns", params["component_ref"])
	assert.Equal(t, "UDNS {{ literal }}", params["display_name"])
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
