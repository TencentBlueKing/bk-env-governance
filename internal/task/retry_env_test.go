package task

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/task/callback"
	"github.com/Tencent/bk-env-governance/internal/task/engine"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type retryFakeWorkflowEngine struct {
	workflows  map[string]*engine.WorkflowInstance
	steps      map[string][]*engine.WorkflowStep
	retryErr   error
	retryCalls int
	onRetry    func(taskID string)
}

func (e *retryFakeWorkflowEngine) Init(context.Context, engine.EngineConfig) error { return nil }
func (e *retryFakeWorkflowEngine) Close(context.Context) error                     { return nil }
func (e *retryFakeWorkflowEngine) SaveDAG(context.Context, *engine.WorkflowDAG) error {
	return nil
}

func (e *retryFakeWorkflowEngine) CreateTask(_ context.Context, req engine.CreateWorkflowRequest) (*engine.WorkflowInstance, error) {
	inst := &engine.WorkflowInstance{TaskID: req.TaskID, Status: engine.TaskMetaStatusInit, Vars: req.Vars}
	e.workflows[req.TaskID] = inst
	return inst, nil
}

func (e *retryFakeWorkflowEngine) StartTask(_ context.Context, taskID string) error {
	if wf := e.workflows[taskID]; wf != nil {
		wf.Status = engine.TaskMetaStatusRunning
	}
	return nil
}

func (e *retryFakeWorkflowEngine) CancelTask(context.Context, string) error   { return nil }
func (e *retryFakeWorkflowEngine) PauseTask(context.Context, string) error    { return nil }
func (e *retryFakeWorkflowEngine) ResumeTask(context.Context, string) error   { return nil }
func (e *retryFakeWorkflowEngine) RollbackTask(context.Context, string) error { return nil }

func (e *retryFakeWorkflowEngine) RetryTask(_ context.Context, taskID string) error {
	e.retryCalls++
	if e.onRetry != nil {
		e.onRetry(taskID)
	}
	if e.retryErr != nil {
		return e.retryErr
	}
	wf := e.workflows[taskID]
	if wf == nil {
		return engine.ErrGetTaskNotFound()
	}
	if wf.Status != engine.TaskMetaStatusFailed {
		return engine.ErrRetryTaskNotFailed()
	}
	wf.Status = engine.TaskMetaStatusRunning
	return nil
}

func (e *retryFakeWorkflowEngine) GetWorkflow(_ context.Context, taskID string) (*engine.WorkflowInstance, error) {
	wf := e.workflows[taskID]
	if wf == nil {
		return nil, engine.ErrGetTaskNotFound()
	}
	cp := *wf
	return &cp, nil
}

func (e *retryFakeWorkflowEngine) ListSteps(_ context.Context, taskID string) ([]*engine.WorkflowStep, error) {
	return e.steps[taskID], nil
}

type retryTestFixture struct {
	svc       *Service
	envStore  envstore.EnvironmentStore
	compStore componentstore.ComponentInstanceStore
	metaStore taskengine.MetadataStore
	wfEngine  *retryFakeWorkflowEngine
}

func newRetryTestFixture(t *testing.T) *retryTestFixture {
	t.Helper()
	db := testutil.SetupTestDB(
		t,
		&model.Environment{},
		&model.ComponentInstance{},
		&model.TaskEngineMetadata{},
	)
	es := envstore.NewMySQLEnvironmentStore(db)
	cs := componentstore.NewMySQLComponentInstanceStore(db)
	ms := taskengine.NewMySQLMetadataStore(db)

	wfEngine := &retryFakeWorkflowEngine{
		workflows: map[string]*engine.WorkflowInstance{},
		steps:     map[string][]*engine.WorkflowStep{},
	}
	ts, err := taskservice.NewTaskService(&taskservice.TaskServiceConfig{
		WorkflowEngine: wfEngine,
		PluginClient:   plugin.NewMockClient(),
		Logger:         zap.NewNop(),
	})
	require.NoError(t, err)

	svc := &Service{
		taskService:       ts,
		envStore:          es,
		componentStore:    cs,
		taskMetadataStore: ms,
		logger:            zap.NewNop(),
	}
	svc.onWorkflowEnd = callback.NewWorkflowEndDispatcher(
		zap.NewNop(),
		es,
		cs,
		nil,
		func() callback.TaskWorkflowStarter {
			return callback.FuncTaskStarter(func(ctx context.Context, taskID string) error {
				return ts.StartTask(ctx, &taskservice.StartTaskRequest{TaskID: taskID})
			})
		},
	)
	return &retryTestFixture{
		svc:       svc,
		envStore:  es,
		compStore: cs,
		metaStore: ms,
		wfEngine:  wfEngine,
	}
}

func TestRetryTask_SyncFailedThenRetrySuccess_UpdatesEnvironmentToRunning(t *testing.T) {
	ctx := context.Background()
	f := newRetryTestFixture(t)

	env := &model.Environment{
		EnvironmentID: "env-retry-sync",
		SpaceID:       "space-1",
		Name:          "retry-sync",
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: "task-sync-1", TaskType: model.TaskTypeSync},
		},
	}
	require.NoError(t, f.envStore.Create(ctx, env))

	vars := map[string]any{
		"task_type":                   callback.TaskTypeComponentInstance,
		"environment_id":              env.EnvironmentID,
		model.TaskVarEnvTaskType:      model.TaskTypeSync,
		model.TaskVarEnvRunningStatus: model.StatusDeploying,
	}
	varsBytes, err := json.Marshal(vars)
	require.NoError(t, err)
	require.NoError(t, f.metaStore.Create(ctx, &model.TaskEngineMetadata{
		ProjectID: "default",
		TaskID:    "task-sync-1",
		Status:    engine.TaskMetaStatusFailed,
		Reason:    "check step failed",
		VarsJSON:  model.JSON(varsBytes),
	}))
	f.wfEngine.workflows["task-sync-1"] = &engine.WorkflowInstance{
		ProjectID: "default",
		TaskID:    "task-sync-1",
		Status:    engine.TaskMetaStatusFailed,
		Vars:      vars,
	}

	// 1. 首次失败后回调执行：环境变为 failed、ActiveTasks 清空、callback_notified=true
	f.svc.dispatchWorkflowEndIfNeeded(ctx, &taskservice.GetTaskResponse{
		TaskID:    "task-sync-1",
		Status:    engine.TaskMetaStatusFailed,
		Variables: vars,
	})
	gotEnv, err := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
	require.NoError(t, err)
	require.Equal(t, model.StatusFailed, gotEnv.Status)
	require.Empty(t, gotEnv.ActiveTasks)

	metaRow, err := f.metaStore.GetByTaskID(ctx, "task-sync-1")
	require.NoError(t, err)
	require.True(t, metaRow.CallbackNotified)

	// 2. 重试任务：模拟引擎层先复位 callback_notified=false，Service 侧在重试前已写回 env.Status=deploying + ActiveTasks
	var envStatusBeforeEngineRetry string
	var activeTasksBeforeEngineRetry model.ActiveTaskSlice
	f.wfEngine.onRetry = func(taskID string) {
		e, getErr := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
		require.NoError(t, getErr)
		envStatusBeforeEngineRetry = e.Status
		activeTasksBeforeEngineRetry = e.ActiveTasks
		ok, resetErr := f.metaStore.TryResetForRetry(ctx, "default", taskID)
		require.NoError(t, resetErr)
		require.True(t, ok)
	}

	resp, err := f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-sync-1"})
	require.NoError(t, err)
	require.Equal(t, "task-sync-1", resp.NewTaskId)
	assert.Equal(t, model.StatusDeploying, envStatusBeforeEngineRetry)
	require.Len(t, activeTasksBeforeEngineRetry, 1)
	assert.Equal(t, "task-sync-1", activeTasksBeforeEngineRetry[0].TaskID)
	assert.Equal(t, model.TaskTypeSync, activeTasksBeforeEngineRetry[0].TaskType)

	// 3. 重试完成后终态回调再次触发：环境成功更新为 running，ActiveTasks 清空
	f.wfEngine.workflows["task-sync-1"].Status = engine.TaskMetaStatusSuccess
	transitioned, err := f.metaStore.TryTransitionStatus(ctx, "default", "task-sync-1",
		engine.TaskMetaStatusStarting, engine.TaskMetaStatusSuccess)
	require.NoError(t, err)
	require.True(t, transitioned)
	f.svc.dispatchWorkflowEndIfNeeded(ctx, &taskservice.GetTaskResponse{
		TaskID:    "task-sync-1",
		Status:    engine.TaskMetaStatusSuccess,
		Variables: vars,
	})

	gotEnv, err = f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusRunning, gotEnv.Status)
	assert.Empty(t, gotEnv.ActiveTasks)
}

func TestRetryTask_StopAndRebuildAndDestroyMetaRestoration(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name           string
		vars           map[string]any
		expectStatus   string
		expectTaskType string
	}{
		{
			name: "stop delete restores stopping",
			vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				model.TaskVarEnvTaskType:      model.TaskTypeDelete,
				model.TaskVarEnvRunningStatus: model.StatusStopping,
			},
			expectStatus:   model.StatusStopping,
			expectTaskType: model.TaskTypeDelete,
		},
		{
			name: "rebuild delete restores deploying and rebuild_delete",
			vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				"next_sync_task_id":           "sync-next-1",
				model.TaskVarEnvTaskType:      model.TaskTypeRebuildDelete,
				model.TaskVarEnvRunningStatus: model.StatusDeploying,
			},
			expectStatus:   model.StatusDeploying,
			expectTaskType: model.TaskTypeRebuildDelete,
		},
		{
			name: "destroy teardown restores stopping",
			vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				"teardown_environment":        true,
				model.TaskVarEnvTaskType:      model.TaskTypeDelete,
				model.TaskVarEnvRunningStatus: model.StatusStopping,
			},
			expectStatus:   model.StatusStopping,
			expectTaskType: model.TaskTypeDelete,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRetryTestFixture(t)
			env := &model.Environment{
				EnvironmentID: "env-meta",
				SpaceID:       "space-1",
				Name:          "env-meta",
				Status:        model.StatusFailed,
			}
			require.NoError(t, f.envStore.Create(ctx, env))

			tc.vars["environment_id"] = env.EnvironmentID
			f.wfEngine.workflows["task-meta"] = &engine.WorkflowInstance{
				ProjectID: "default",
				TaskID:    "task-meta",
				Status:    engine.TaskMetaStatusFailed,
				Vars:      tc.vars,
			}

			_, err := f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-meta"})
			require.NoError(t, err)

			gotEnv, err := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
			require.NoError(t, err)
			assert.Equal(t, tc.expectStatus, gotEnv.Status)
			require.Len(t, gotEnv.ActiveTasks, 1)
			assert.Equal(t, tc.expectTaskType, gotEnv.ActiveTasks[0].TaskType)
		})
	}
}

func TestRetryTask_LegacyTaskWithoutEnvMetaVars_InfersTaskTypeAndStatus(t *testing.T) {
	ctx := context.Background()

	t.Run("legacy sync task infers sync + deploying from dag_json", func(t *testing.T) {
		f := newRetryTestFixture(t)
		env := &model.Environment{
			EnvironmentID: "env-legacy-sync",
			SpaceID:       "space-1",
			Name:          "legacy-sync",
			Status:        model.StatusFailed,
		}
		require.NoError(t, f.envStore.Create(ctx, env))

		dagBytes, err := engine.MarshalDAGJSON(&engine.WorkflowDAG{
			ID: "task-legacy-sync",
			Tasks: []engine.WorkflowTaskDef{
				{Name: "app", Params: map[string]any{"action": "create"}},
			},
		})
		require.NoError(t, err)
		require.NoError(t, f.metaStore.Create(ctx, &model.TaskEngineMetadata{
			ProjectID: "default",
			TaskID:    "task-legacy-sync",
			Status:    engine.TaskMetaStatusFailed,
			DagJSON:   model.JSON(dagBytes),
		}))
		f.wfEngine.workflows["task-legacy-sync"] = &engine.WorkflowInstance{
			TaskID: "task-legacy-sync",
			Status: engine.TaskMetaStatusFailed,
			Vars: map[string]any{
				"task_type":      callback.TaskTypeComponentInstance,
				"environment_id": env.EnvironmentID,
			},
		}

		_, err = f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-legacy-sync"})
		require.NoError(t, err)

		gotEnv, err := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusDeploying, gotEnv.Status)
		require.Len(t, gotEnv.ActiveTasks, 1)
		assert.Equal(t, model.TaskTypeSync, gotEnv.ActiveTasks[0].TaskType)
	})

	t.Run("legacy stop delete task infers delete + stopping when all components removing", func(t *testing.T) {
		f := newRetryTestFixture(t)
		env := &model.Environment{
			EnvironmentID: "env-legacy-stop",
			SpaceID:       "space-1",
			Name:          "legacy-stop",
			Status:        model.StatusFailed,
		}
		require.NoError(t, f.envStore.Create(ctx, env))
		envDBID := env.ID
		require.NoError(t, f.compStore.Create(ctx, &model.ComponentInstance{
			ComponentID:       "cmp-stop-1",
			SpaceID:           "space-1",
			EnvironmentID:     &envDBID,
			Name:              "mysql",
			TemplateID:        "tpl-1",
			TemplateVersion:   "1.0.0",
			Status:            model.StatusFailed,
			HasPendingChanges: true,
			PendingChangeType: model.PendingChangeTypeRemove,
		}))

		dagBytes, err := engine.MarshalDAGJSON(&engine.WorkflowDAG{
			ID: "task-legacy-stop",
			Tasks: []engine.WorkflowTaskDef{
				{Name: "mysql", Params: map[string]any{"action": "delete"}},
			},
		})
		require.NoError(t, err)
		require.NoError(t, f.metaStore.Create(ctx, &model.TaskEngineMetadata{
			ProjectID: "default",
			TaskID:    "task-legacy-stop",
			Status:    engine.TaskMetaStatusFailed,
			DagJSON:   model.JSON(dagBytes),
		}))
		f.wfEngine.workflows["task-legacy-stop"] = &engine.WorkflowInstance{
			TaskID: "task-legacy-stop",
			Status: engine.TaskMetaStatusFailed,
			Vars: map[string]any{
				"task_type":      callback.TaskTypeComponentInstance,
				"environment_id": env.EnvironmentID,
			},
		}

		_, err = f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-legacy-stop"})
		require.NoError(t, err)

		gotEnv, err := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusStopping, gotEnv.Status)
		require.Len(t, gotEnv.ActiveTasks, 1)
		assert.Equal(t, model.TaskTypeDelete, gotEnv.ActiveTasks[0].TaskType)
	})
}

func TestRetryTask_GuardsAndRollback(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects retry when environment has another active task", func(t *testing.T) {
		f := newRetryTestFixture(t)
		env := &model.Environment{
			EnvironmentID: "env-guard-active",
			SpaceID:       "space-1",
			Name:          "guard-active",
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: "task-newer", TaskType: model.TaskTypeSync},
			},
		}
		require.NoError(t, f.envStore.Create(ctx, env))
		f.wfEngine.workflows["task-old"] = &engine.WorkflowInstance{
			TaskID: "task-old",
			Status: engine.TaskMetaStatusFailed,
			Vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				"environment_id":              env.EnvironmentID,
				model.TaskVarEnvTaskType:      model.TaskTypeSync,
				model.TaskVarEnvRunningStatus: model.StatusDeploying,
			},
		}

		_, err := f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-old"})
		require.Error(t, err)
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.Equal(t, 0, f.wfEngine.retryCalls)

		gotEnv, getErr := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
		require.NoError(t, getErr)
		require.Len(t, gotEnv.ActiveTasks, 1)
		assert.Equal(t, "task-newer", gotEnv.ActiveTasks[0].TaskID)
	})

	t.Run("rejects retry when environment is already running", func(t *testing.T) {
		f := newRetryTestFixture(t)
		env := &model.Environment{
			EnvironmentID: "env-guard-running",
			SpaceID:       "space-1",
			Name:          "guard-running",
			Status:        model.StatusRunning,
		}
		require.NoError(t, f.envStore.Create(ctx, env))
		f.wfEngine.workflows["task-stale"] = &engine.WorkflowInstance{
			TaskID: "task-stale",
			Status: engine.TaskMetaStatusFailed,
			Vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				"environment_id":              env.EnvironmentID,
				model.TaskVarEnvTaskType:      model.TaskTypeSync,
				model.TaskVarEnvRunningStatus: model.StatusDeploying,
			},
		}

		_, err := f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-stale"})
		require.Error(t, err)
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.Equal(t, 0, f.wfEngine.retryCalls)
	})

	t.Run("rolls back environment state when engine retry fails", func(t *testing.T) {
		f := newRetryTestFixture(t)
		env := &model.Environment{
			EnvironmentID: "env-rollback",
			SpaceID:       "space-1",
			Name:          "rollback",
			Status:        model.StatusFailed,
		}
		require.NoError(t, f.envStore.Create(ctx, env))
		f.wfEngine.workflows["task-err"] = &engine.WorkflowInstance{
			TaskID: "task-err",
			Status: engine.TaskMetaStatusFailed,
			Vars: map[string]any{
				"task_type":                   callback.TaskTypeComponentInstance,
				"environment_id":              env.EnvironmentID,
				model.TaskVarEnvTaskType:      model.TaskTypeSync,
				model.TaskVarEnvRunningStatus: model.StatusDeploying,
			},
		}
		f.wfEngine.retryErr = errors.New("engine down")

		_, err := f.svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: "task-err"})
		require.Error(t, err)

		gotEnv, getErr := f.envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
		require.NoError(t, getErr)
		assert.Equal(t, model.StatusFailed, gotEnv.Status)
		assert.Empty(t, gotEnv.ActiveTasks)
	})
}
