// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestAdapter_RollbackTask_UnimplementedWithoutInit(t *testing.T) {
	a := NewAdapter()
	err := a.RollbackTask(context.Background(), "any-id")
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.Unimplemented, st.Code())
	assert.Contains(t, st.Message(), "回滚")
}

func TestAdapter_PauseTask_UnimplementedWithoutInit(t *testing.T) {
	a := NewAdapter()
	err := a.PauseTask(context.Background(), "any-id")
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.Unimplemented, st.Code())
	assert.Contains(t, st.Message(), "暂停")
}

func TestAdapter_StartTask_NonInitStatus_ShouldReturnFailedPrecondition(t *testing.T) {
	// 测试场景：重复启动已进入 running 状态的任务应返回前置条件错误
	// 前置条件：task_engine_metadata 中已有 running 状态记录
	// 输入数据：已启动任务 task-running-1
	// 预期结果：StartTask 返回 FailedPrecondition，而不是静默成功
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)
	require.NoError(t, store.Create(context.Background(), &model.TaskEngineMetadata{
		ProjectID: "default",
		TaskID:    "task-running-1",
		Status:    engine.TaskMetaStatusRunning,
	}))

	a := &Adapter{metadataStore: store}
	err := a.StartTask(context.Background(), "task-running-1")
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
	assert.Contains(t, st.Message(), "重复启动")
}

type startWinningInitCancelStore struct {
	taskengine.MetadataStore
}

func (s startWinningInitCancelStore) TryTransitionStatus(
	ctx context.Context, projectID, taskID, fromStatus, toStatus string,
) (bool, error) {
	if toStatus == engine.TaskMetaStatusCanceled {
		if _, err := s.MetadataStore.TryTransitionStatus(ctx, projectID, taskID,
			engine.TaskMetaStatusInit, engine.TaskMetaStatusStarting); err != nil {
			return false, err
		}
	}
	return s.MetadataStore.TryTransitionStatus(ctx, projectID, taskID, fromStatus, toStatus)
}

func TestAdapter_CancelInitTaskDoesNotOverwriteConcurrentStart(t *testing.T) {
	ctx := context.Background()
	store := taskengine.NewMySQLMetadataStore(testutil.SetupTestDB(t, &model.TaskEngineMetadata{}))
	const taskID = "task-start-wins"
	require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{
		ProjectID: "default", TaskID: taskID, Status: engine.TaskMetaStatusInit,
	}))
	a := &Adapter{metadataStore: startWinningInitCancelStore{MetadataStore: store}}
	require.Equal(t, codes.FailedPrecondition, status.Code(a.CancelInitTask(ctx, taskID)))
	row, err := store.GetByTaskID(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, engine.TaskMetaStatusStarting, row.Status)
}

func TestAdapter_RetryTask_ResetsMetadataBeforeRetryAndAllowsSecondCallback(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)

	dagInsID := "dag-ins-retry-ok"
	require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:        "default",
		TaskID:           "task-retry-ok",
		EngineDagInsID:   &dagInsID,
		Status:           engine.TaskMetaStatusFailed,
		Reason:           "check step failed",
		CallbackNotified: true,
		VarsJSON:         model.JSON(`{"task_type":"component_instance","environment_id":"env-1"}`),
	}))

	var callbackNotifiedDuringRetry bool
	var statusDuringRetry string
	var onEndCalls int
	a := &Adapter{
		metadataStore: store,
		cfg: engine.EngineConfig{
			OnWorkflowEnd: func(_, _, _, _ string, _ map[string]any) {
				onEndCalls++
			},
		},
		getDagInstanceFn: func(id string) (*entity.DagInstance, error) {
			require.Equal(t, dagInsID, id)
			return &entity.DagInstance{
				BaseInfo: entity.BaseInfo{ID: dagInsID},
				Status:   entity.DagInstanceStatusFailed,
			}, nil
		},
		retryDagInsFn: func(id string) error {
			require.Equal(t, dagInsID, id)
			row, err := store.GetByTaskID(ctx, "task-retry-ok")
			require.NoError(t, err)
			callbackNotifiedDuringRetry = row.CallbackNotified
			statusDuringRetry = row.Status
			return nil
		},
	}

	require.NoError(t, a.RetryTask(ctx, "task-retry-ok"))
	assert.False(t, callbackNotifiedDuringRetry, "RetryDagIns 执行前 callback_notified 必须已复位为 false")
	assert.Equal(t, engine.TaskMetaStatusStarting, statusDuringRetry, "RetryDagIns 执行前元数据状态必须处于 starting 保护窗口")

	afterRetry, err := store.GetByTaskID(ctx, "task-retry-ok")
	require.NoError(t, err)
	assert.Equal(t, engine.TaskMetaStatusRunning, afterRetry.Status, "RetryDagIns 完成后元数据状态应推进为 running")

	// 重试成功后，BeforeSuccess hook 可以重新抢占并触发 OnWorkflowEnd
	a.onHook(&entity.DagInstance{
		BaseInfo: entity.BaseInfo{ID: dagInsID},
		Status:   entity.DagInstanceStatusSuccess,
	}, hookBeforeSuccess)
	assert.Equal(t, 1, onEndCalls)

	got, err := store.GetByTaskID(ctx, "task-retry-ok")
	require.NoError(t, err)
	assert.Equal(t, engine.TaskMetaStatusSuccess, got.Status)
	assert.True(t, got.CallbackNotified)
}

func TestAdapter_GetWorkflow_HidesStaleFailedDuringRetryWindow(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)

	dagInsID := "dag-ins-retry-window"
	require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:        "default",
		TaskID:           "task-retry-window",
		EngineDagInsID:   &dagInsID,
		Status:           engine.TaskMetaStatusStarting,
		CallbackNotified: false,
	}))

	a := &Adapter{
		metadataStore: store,
		getDagInstanceFn: func(string) (*entity.DagInstance, error) {
			return &entity.DagInstance{
				BaseInfo: entity.BaseInfo{ID: dagInsID},
				Status:   entity.DagInstanceStatusFailed,
				Reason:   "old error",
			}, nil
		},
	}

	wf, err := a.GetWorkflow(ctx, "task-retry-window")
	require.NoError(t, err)
	assert.Equal(t, engine.TaskMetaStatusRunning, wf.Status)
	assert.Empty(t, wf.Reason)
	assert.Nil(t, wf.CompletedAt)

	// 即使 metadata 已推进为 running，只要 Cmd=retry 尚未被 parser 消费，仍应返回 running
	ok, err := store.TryTransitionStatus(ctx, "default", "task-retry-window", engine.TaskMetaStatusStarting, engine.TaskMetaStatusRunning)
	require.NoError(t, err)
	require.True(t, ok)

	a.getDagInstanceFn = func(string) (*entity.DagInstance, error) {
		return &entity.DagInstance{
			BaseInfo: entity.BaseInfo{ID: dagInsID},
			Status:   entity.DagInstanceStatusFailed,
			Reason:   "old error",
			Cmd:      &entity.Command{Name: entity.CommandNameRetry},
		}, nil
	}
	wf, err = a.GetWorkflow(ctx, "task-retry-window")
	require.NoError(t, err)
	assert.Equal(t, engine.TaskMetaStatusRunning, wf.Status)
	assert.Empty(t, wf.Reason)
	assert.Nil(t, wf.CompletedAt)
}

func TestAdapter_RetryTask_RestoresMetadataWhenEngineFails(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)

	finished := time.Now().UTC().Truncate(time.Second)
	dagInsID := "dag-ins-retry-fail"
	require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:        "default",
		TaskID:           "task-retry-fail",
		EngineDagInsID:   &dagInsID,
		Status:           engine.TaskMetaStatusFailed,
		FinishedAt:       &finished,
		Reason:           "original boom",
		CallbackNotified: true,
	}))

	a := &Adapter{
		metadataStore: store,
		getDagInstanceFn: func(string) (*entity.DagInstance, error) {
			return &entity.DagInstance{
				BaseInfo: entity.BaseInfo{ID: dagInsID},
				Status:   entity.DagInstanceStatusFailed,
			}, nil
		},
		retryDagInsFn: func(string) error {
			return errors.New("engine unavailable")
		},
	}

	err := a.RetryTask(ctx, "task-retry-fail")
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.Internal, st.Code())

	got, getErr := store.GetByTaskID(ctx, "task-retry-fail")
	require.NoError(t, getErr)
	assert.Equal(t, engine.TaskMetaStatusFailed, got.Status)
	require.NotNil(t, got.FinishedAt)
	assert.True(t, finished.Equal(*got.FinishedAt))
	assert.Equal(t, "original boom", got.Reason)
	assert.True(t, got.CallbackNotified)
}

func TestAdapter_CancelTask_CancelsInitTaskDirectly(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)

	require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:      "default",
		TaskID:         "task-init-cancel",
		EngineDagInsID: nil,
		Status:         engine.TaskMetaStatusInit,
	}))

	a := &Adapter{metadataStore: store}
	require.NoError(t, a.CancelTask(ctx, "task-init-cancel"))

	got, err := store.GetByTaskID(ctx, "task-init-cancel")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, engine.TaskMetaStatusCanceled, got.Status)
	assert.Nil(t, got.EngineDagInsID)
}
