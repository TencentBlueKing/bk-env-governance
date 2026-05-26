// Package service provides package functionality.
package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type notFoundWorkflowEngine struct{}

func (notFoundWorkflowEngine) Init(context.Context, engine.EngineConfig) error { return nil }
func (notFoundWorkflowEngine) Close(context.Context) error                     { return nil }
func (notFoundWorkflowEngine) SaveDAG(context.Context, *engine.WorkflowDAG) error {
	return nil
}
func (notFoundWorkflowEngine) CreateTask(
	context.Context,
	engine.CreateWorkflowRequest,
) (*engine.WorkflowInstance, error) {
	return nil, engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) StartTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) CancelTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) PauseTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) ResumeTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) RetryTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) RollbackTask(context.Context, string) error {
	return engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) GetWorkflow(context.Context, string) (*engine.WorkflowInstance, error) {
	return nil, engine.ErrGetTaskNotFound()
}
func (notFoundWorkflowEngine) ListSteps(context.Context, string) ([]*engine.WorkflowStep, error) {
	return nil, engine.ErrGetTaskNotFound()
}

func TestTaskService_GetTask_FallsBackToLegacyQueryReader(t *testing.T) {
	db := testutil.SetupTestDB(t, &legacyDagInstanceRow{}, &legacyTaskInstanceRow{})
	reader := NewLegacyQueryReader(db)

	createdAt := time.Unix(1710000000, 0)
	updatedAt := createdAt.Add(3 * time.Minute)
	endedAt := createdAt.Add(7 * time.Minute)

	require.NoError(t, db.Create(&legacyDagInstanceRow{
		ID:        "legacy-task-1",
		DagID:     "wf-legacy",
		Status:    "failed",
		VarsJSON:  storemodel.JSON(`{"task_type":"component_instance","environment_id":"env-1"}`),
		ShareData: storemodel.JSON(`{"mysql":"{\"host\":\"mysql-svc\"}"}`),
		Reason:    "legacy boom",
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
		EndTime:   &endedAt,
	}).Error)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine:    notFoundWorkflowEngine{},
		LegacyQueryReader: reader,
		PluginClient:      plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTask(context.Background(), &GetTaskRequest{TaskID: "legacy-task-1"})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "legacy-task-1", resp.TaskID)
	assert.Equal(t, "failed", resp.Status)
	assert.Equal(t, "component_instance", resp.Variables["task_type"])
	assert.Equal(t, "legacy boom", resp.Reason)
	assert.Equal(t, `{"host":"mysql-svc"}`, resp.Output["mysql"])
	require.NotNil(t, resp.CompletedAt)
	assert.True(t, endedAt.Equal(*resp.CompletedAt))
}

func TestTaskService_GetTaskSteps_FallsBackToLegacyQueryReader(t *testing.T) {
	db := testutil.SetupTestDB(t, &legacyDagInstanceRow{}, &legacyTaskInstanceRow{})
	reader := NewLegacyQueryReader(db)

	createdAt := time.Unix(1710001000, 0)
	updatedAt := createdAt.Add(90 * time.Second)

	require.NoError(t, db.Create(&legacyDagInstanceRow{
		ID:        "legacy-task-2",
		DagID:     "wf-legacy-2",
		Status:    "success",
		ShareData: storemodel.JSON(`{"redis":"{\"host\":\"redis-svc\",\"port\":6379}"}`),
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}).Error)
	require.NoError(t, db.Create(&legacyTaskInstanceRow{
		ID:         "legacy-step-1",
		WorkflowID: "legacy-task-2",
		TaskID:     "redis",
		Name:       "redis",
		Status:     "success",
		ParamsJSON: storemodel.JSON(`{"component_id":"cmp-1"}`),
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}).Error)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine:    notFoundWorkflowEngine{},
		LegacyQueryReader: reader,
		PluginClient:      plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTaskSteps(context.Background(), &GetTaskStepsRequest{TaskID: "legacy-task-2"})
	require.NoError(t, err)
	require.Len(t, resp.Steps, 1)
	assert.Equal(t, "redis", resp.Steps[0].StepID)
	assert.Equal(t, "legacy-step-1", resp.Steps[0].InstanceID)
	assert.Equal(t, map[string]any{"component_id": "cmp-1"}, resp.Steps[0].Input)
	assert.Equal(t, map[string]any{"host": "redis-svc", "port": float64(6379)}, resp.Steps[0].Output)
}

func TestTaskService_GetTask_FallsBackToWorkflowLegacyTables(t *testing.T) {
	// 测试场景：兼容层仅存在 t_workflow_instance 历史表时，查询旧 task 应成功返回
	// 前置条件：数据库不存在 t_dag_instance，但存在 t_workflow_instance 历史记录
	// 输入数据：历史 task ID legacy-workflow-task
	// 预期结果：GetTask 返回历史 task 详情而不是 NotFound
	db := testutil.SetupTestDB(t, &legacyWorkflowInstanceRow{}, &legacyWorkflowTaskInstanceRow{})
	reader := NewLegacyQueryReader(db)

	createdAt := time.Unix(1710010000, 0)
	updatedAt := createdAt.Add(5 * time.Minute)
	endedAt := createdAt.Add(9 * time.Minute)

	require.NoError(t, db.Create(&legacyWorkflowInstanceRow{
		ID:         "legacy-workflow-task",
		DagID:      "wf-legacy-3",
		Vars:       `{"task_type":"component_instance","environment_id":"env-2"}`,
		ShareData:  `{"namespace":"{\"name\":\"test-ns\"}"}`,
		Status:     "failed",
		Reason:     "workflow legacy boom",
		CreateTime: createdAt,
		UpdateTime: updatedAt,
		StartTime:  &createdAt,
		EndTime:    &endedAt,
	}).Error)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine:    notFoundWorkflowEngine{},
		LegacyQueryReader: reader,
		PluginClient:      plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTask(context.Background(), &GetTaskRequest{TaskID: "legacy-workflow-task"})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "legacy-workflow-task", resp.TaskID)
	assert.Equal(t, "wf-legacy-3", resp.WorkflowID)
	assert.Equal(t, "failed", resp.Status)
	assert.Equal(t, "component_instance", resp.Variables["task_type"])
	assert.Equal(t, "workflow legacy boom", resp.Reason)
	assert.Equal(t, `{"name":"test-ns"}`, resp.Output["namespace"])
	require.NotNil(t, resp.CompletedAt)
	assert.True(t, endedAt.Equal(*resp.CompletedAt))
}

func TestTaskService_GetTaskSteps_FallsBackToWorkflowLegacyTables(t *testing.T) {
	// 测试场景：兼容层仅存在 t_workflow_task_instance 历史步骤表时，查询旧 task 步骤应成功
	// 前置条件：数据库不存在 t_task_instance，但存在 t_workflow_task_instance 历史记录
	// 输入数据：历史 task ID legacy-workflow-task-steps
	// 预期结果：GetTaskSteps 返回按历史表解析出的步骤数据
	db := testutil.SetupTestDB(t, &legacyWorkflowInstanceRow{}, &legacyWorkflowTaskInstanceRow{})
	reader := NewLegacyQueryReader(db)

	createdAt := time.Unix(1710011000, 0)
	updatedAt := createdAt.Add(2 * time.Minute)
	endedAt := createdAt.Add(3 * time.Minute)

	require.NoError(t, db.Create(&legacyWorkflowInstanceRow{
		ID:         "legacy-workflow-task-steps",
		DagID:      "wf-legacy-4",
		ShareData:  `{"redis":"{\"host\":\"redis-legacy\",\"port\":6379}"}`,
		Status:     "success",
		CreateTime: createdAt,
		UpdateTime: updatedAt,
		StartTime:  &createdAt,
		EndTime:    &endedAt,
	}).Error)
	require.NoError(t, db.Create(&legacyWorkflowTaskInstanceRow{
		ID:            "legacy-workflow-step-1",
		TaskName:      "redis",
		TaskID:        "redis",
		DagInstanceID: "legacy-workflow-task-steps",
		Status:        "success",
		Params:        `{"component_id":"cmp-legacy-1"}`,
		CreateTime:    createdAt,
		UpdateTime:    updatedAt,
		StartTime:     &createdAt,
		EndTime:       &endedAt,
	}).Error)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine:    notFoundWorkflowEngine{},
		LegacyQueryReader: reader,
		PluginClient:      plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTaskSteps(context.Background(), &GetTaskStepsRequest{TaskID: "legacy-workflow-task-steps"})
	require.NoError(t, err)
	require.Len(t, resp.Steps, 1)
	assert.Equal(t, "redis", resp.Steps[0].StepID)
	assert.Equal(t, "legacy-workflow-step-1", resp.Steps[0].InstanceID)
	assert.Equal(t, map[string]any{"component_id": "cmp-legacy-1"}, resp.Steps[0].Input)
	assert.Equal(t, map[string]any{"host": "redis-legacy", "port": float64(6379)}, resp.Steps[0].Output)
}
