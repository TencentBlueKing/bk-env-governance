// Package service provides package functionality.
package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

type stubWorkflowEngine struct {
	workflow *engine.WorkflowInstance
	steps    []*engine.WorkflowStep
	startErr error
}

func (s *stubWorkflowEngine) Init(context.Context, engine.EngineConfig) error { return nil }
func (s *stubWorkflowEngine) Close(context.Context) error                     { return nil }
func (s *stubWorkflowEngine) SaveDAG(context.Context, *engine.WorkflowDAG) error {
	return nil
}
func (s *stubWorkflowEngine) CreateTask(
	context.Context,
	engine.CreateWorkflowRequest,
) (*engine.WorkflowInstance, error) {
	return nil, nil
}
func (s *stubWorkflowEngine) StartTask(context.Context, string) error    { return s.startErr }
func (s *stubWorkflowEngine) CancelTask(context.Context, string) error   { return nil }
func (s *stubWorkflowEngine) PauseTask(context.Context, string) error    { return nil }
func (s *stubWorkflowEngine) ResumeTask(context.Context, string) error   { return nil }
func (s *stubWorkflowEngine) RetryTask(context.Context, string) error    { return nil }
func (s *stubWorkflowEngine) RollbackTask(context.Context, string) error { return nil }
func (s *stubWorkflowEngine) GetWorkflow(context.Context, string) (*engine.WorkflowInstance, error) {
	return s.workflow, nil
}
func (s *stubWorkflowEngine) ListSteps(context.Context, string) ([]*engine.WorkflowStep, error) {
	return s.steps, nil
}

func TestTaskService_GetTask_UsesEngineWorkflowFields(t *testing.T) {
	createdAt := time.Unix(1710000000, 0)
	updatedAt := createdAt.Add(2 * time.Minute)
	completedAt := createdAt.Add(5 * time.Minute)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: &stubWorkflowEngine{
			workflow: &engine.WorkflowInstance{
				TaskID:      "task-1",
				Status:      engine.TaskMetaStatusSuccess,
				Reason:      "done",
				Vars:        map[string]any{"env": "test"},
				Output:      map[string]any{"result": "ok"},
				CreatedAt:   &createdAt,
				UpdatedAt:   &updatedAt,
				CompletedAt: &completedAt,
			},
		},
		PluginClient: plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTask(context.Background(), &GetTaskRequest{TaskID: "task-1"})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "task-1", resp.TaskID)
	assert.Equal(t, engine.TaskMetaStatusSuccess, resp.Status)
	assert.Equal(t, map[string]any{"env": "test"}, resp.Variables)
	assert.Equal(t, map[string]any{"result": "ok"}, resp.Output)
	require.NotNil(t, resp.CompletedAt)
	assert.True(t, createdAt.Equal(resp.CreatedAt))
	assert.True(t, updatedAt.Equal(resp.UpdatedAt))
	assert.True(t, completedAt.Equal(*resp.CompletedAt))
}

func TestTaskServiceStartTaskRedactsEngineErrorInLogAndReturn(t *testing.T) {
	core, observed := observer.New(zap.ErrorLevel)
	engineErr := errors.New(
		"secret_id=start-kv-canary Bearer header.payload.start-jwt-canary " +
			`hook_input={"token":"start-hook-canary"}`,
	)
	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: &stubWorkflowEngine{startErr: engineErr},
		PluginClient:   plugin.NewMockClient(),
		Logger:         zap.New(core),
	})
	require.NoError(t, err)

	err = svc.StartTask(context.Background(), &StartTaskRequest{TaskID: "task-1"})

	require.Error(t, err)
	for _, canary := range []string{"start-kv-canary", "start-jwt-canary", "start-hook-canary"} {
		require.NotContains(t, err.Error(), canary)
	}
	entries := observed.All()
	require.Len(t, entries, 1)
	logged := entries[0].Message + " " + strings.TrimSpace(entries[0].ContextMap()["error"].(string))
	for _, canary := range []string{"start-kv-canary", "start-jwt-canary", "start-hook-canary"} {
		require.NotContains(t, logged, canary)
	}
	require.Contains(t, logged, "******")
}

func TestTaskService_GetTaskSteps_UsesEngineStepFields(t *testing.T) {
	startedAt := time.Unix(1710000100, 0)
	completedAt := startedAt.Add(3 * time.Minute)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: &stubWorkflowEngine{
			steps: []*engine.WorkflowStep{
				{
					ID:         "step-ins-1",
					Key:        "mysql",
					Status:     engine.TaskMetaStatusSuccess,
					Reason:     "",
					Input:      map[string]any{"config": map[string]any{"port": 3306}},
					Output:     map[string]any{"host": "mysql-svc"},
					StartedAt:  &startedAt,
					FinishedAt: &completedAt,
				},
			},
		},
		PluginClient: plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTaskSteps(context.Background(), &GetTaskStepsRequest{TaskID: "task-1"})
	require.NoError(t, err)
	require.Len(t, resp.Steps, 1)
	assert.Equal(t, "mysql", resp.Steps[0].StepID)
	assert.Equal(t, "step-ins-1", resp.Steps[0].InstanceID)
	assert.Equal(t, map[string]any{"config": map[string]any{"port": 3306}}, resp.Steps[0].Input)
	assert.Equal(t, map[string]any{"host": "mysql-svc"}, resp.Steps[0].Output)
	require.NotNil(t, resp.Steps[0].StartedAt)
	require.NotNil(t, resp.Steps[0].CompletedAt)
	assert.True(t, startedAt.Equal(*resp.Steps[0].StartedAt))
	assert.True(t, completedAt.Equal(*resp.Steps[0].CompletedAt))
}

func TestTaskService_GetTaskStep_UsesStepInputAndOutput(t *testing.T) {
	startedAt := time.Unix(1710000200, 0)
	completedAt := startedAt.Add(30 * time.Second)

	svc, err := NewTaskService(&TaskServiceConfig{
		WorkflowEngine: &stubWorkflowEngine{
			steps: []*engine.WorkflowStep{
				{
					ID:         "step-ins-2",
					Key:        "redis",
					Status:     engine.TaskMetaStatusFailed,
					Reason:     "boom",
					Input:      map[string]any{"size": "small"},
					Output:     map[string]any{"progress": "50%"},
					StartedAt:  &startedAt,
					FinishedAt: &completedAt,
				},
			},
		},
		PluginClient: plugin.NewMockClient(),
	})
	require.NoError(t, err)

	resp, err := svc.GetTaskStep(context.Background(), &GetTaskStepRequest{
		TaskID: "task-2",
		StepID: "redis",
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"size": "small"}, resp.Input)
	assert.Equal(t, map[string]any{"progress": "50%"}, resp.Output)
	require.NotNil(t, resp.StartedAt)
	require.NotNil(t, resp.CompletedAt)
	assert.True(t, startedAt.Equal(*resp.StartedAt))
	assert.True(t, completedAt.Equal(*resp.CompletedAt))
}
