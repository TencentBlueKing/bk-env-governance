package environment

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestMySQLEnvironmentStore_AcquireAndReleaseActiveTask(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.Environment{})
	store := NewMySQLEnvironmentStore(db)

	env := &model.Environment{
		EnvironmentID: "env-lock-1",
		SpaceID:       "space-1",
		Name:          "lock-env",
		DisplayName:   "Lock Env",
		Status:        model.StatusOutOfSync,
	}
	require.NoError(t, store.Create(ctx, env))

	t.Run("期望状态不匹配时抢占失败", func(t *testing.T) {
		ok, err := store.AcquireActiveTask(ctx, "env-lock-1", model.StatusRunning, model.StatusDeploying, model.ActiveTask{
			TaskID: "task-wrong-status", TaskType: model.TaskTypeSync,
		})
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("并发抢占仅一方成功", func(t *testing.T) {
		const workers = 4
		var wg sync.WaitGroup
		results := make(chan bool, workers)
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				ok, err := store.AcquireActiveTask(ctx, "env-lock-1", model.StatusOutOfSync, model.StatusDeploying, model.ActiveTask{
					TaskID:   "task-winner",
					TaskType: model.TaskTypeSync,
				})
				if err == nil {
					results <- ok
				}
			}(i)
		}
		wg.Wait()
		close(results)

		wins := 0
		for ok := range results {
			if ok {
				wins++
			}
		}
		assert.Equal(t, 1, wins)

		got, err := store.GetByEnvironmentID(ctx, "env-lock-1")
		require.NoError(t, err)
		assert.Equal(t, model.StatusDeploying, got.Status)
		require.Len(t, got.ActiveTasks, 1)
		assert.Equal(t, "task-winner", got.ActiveTasks[0].TaskID)
	})

	t.Run("非持有 taskID 调用 ReleaseActiveTask 不误清锁", func(t *testing.T) {
		require.NoError(t, store.ReleaseActiveTask(ctx, "env-lock-1", "task-other", model.StatusOutOfSync))
		got, err := store.GetByEnvironmentID(ctx, "env-lock-1")
		require.NoError(t, err)
		assert.Equal(t, model.StatusDeploying, got.Status)
		require.Len(t, got.ActiveTasks, 1)
	})

	t.Run("持有 taskID 精确释放并恢复原状态，释放后可再次抢占", func(t *testing.T) {
		require.NoError(t, store.ReleaseActiveTask(ctx, "env-lock-1", "task-winner", model.StatusOutOfSync))
		got, err := store.GetByEnvironmentID(ctx, "env-lock-1")
		require.NoError(t, err)
		assert.Equal(t, model.StatusOutOfSync, got.Status)
		assert.Empty(t, got.ActiveTasks)

		ok, err := store.AcquireActiveTask(ctx, "env-lock-1", model.StatusOutOfSync, model.StatusDeploying, model.ActiveTask{
			TaskID: "task-next", TaskType: model.TaskTypeSync,
		})
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("active_tasks 为空数组 [] 时允许抢占", func(t *testing.T) {
		envEmptyArr := &model.Environment{
			EnvironmentID: "env-lock-empty-arr",
			SpaceID:       "space-1",
			Name:          "lock-env-arr",
			DisplayName:   "Lock Env Arr",
			Status:        model.StatusRunning,
			ActiveTasks:   model.ActiveTaskSlice{},
		}
		require.NoError(t, store.Create(ctx, envEmptyArr))

		ok, err := store.AcquireActiveTask(ctx, "env-lock-empty-arr", model.StatusRunning, model.StatusDeploying, model.ActiveTask{
			TaskID: "task-arr", TaskType: model.TaskTypeSync,
		})
		require.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestMySQLEnvironmentStore_StaleTaskCannotFinalizeRetryOrDelete(t *testing.T) {
	ctx := context.Background()
	store := NewMySQLEnvironmentStore(testutil.SetupTestDB(t, &model.Environment{}))
	env := &model.Environment{EnvironmentID: "env-retry-lock", SpaceID: "space", Name: "env", Status: model.StatusFailed}
	require.NoError(t, store.Create(ctx, env))
	firstTime := time.Now().UTC().Add(-time.Minute)
	first := model.ActiveTask{TaskID: "task-reused", TaskType: model.TaskTypeSync, AcquiredAt: &firstTime, CountDeployment: true}

	won, err := store.AcquireActiveTask(ctx, env.EnvironmentID, model.StatusFailed, model.StatusDeploying, first)
	require.NoError(t, err)
	require.True(t, won)
	won, err = store.AcquireActiveTask(ctx, env.EnvironmentID, model.StatusDeploying, model.StatusDeploying, first)
	require.NoError(t, err)
	require.False(t, won)
	won, err = store.TransitionActiveTask(ctx, env.EnvironmentID, model.StatusDeploying, &first, model.StatusFailed, nil)
	require.NoError(t, err)
	require.True(t, won)

	retryTime := time.Now().UTC()
	retry := model.ActiveTask{TaskID: first.TaskID, TaskType: first.TaskType, AcquiredAt: &retryTime, Retry: true}
	won, err = store.AcquireActiveTask(ctx, env.EnvironmentID, model.StatusFailed, model.StatusDeploying, retry)
	require.NoError(t, err)
	require.True(t, won)
	env.Description = "旧快照中的元数据更新"
	require.NoError(t, store.Update(ctx, env))
	require.NoError(t, store.UpdateStatus(ctx, env.ID, model.StatusOutOfSync))
	won, err = store.TransitionActiveTask(ctx, env.EnvironmentID, model.StatusDeploying, &first, model.StatusRunning, nil)
	require.NoError(t, err)
	require.False(t, won)
	won, err = store.DeleteWithActiveTask(ctx, env.EnvironmentID, model.StatusDeploying, &first)
	require.NoError(t, err)
	require.False(t, won)

	got, err := store.GetByEnvironmentID(ctx, env.EnvironmentID)
	require.NoError(t, err)
	require.Equal(t, model.StatusDeploying, got.Status)
	require.Equal(t, env.Description, got.Description)
	require.EqualValues(t, 1, got.DeployCount)
	require.Len(t, got.ActiveTasks, 1)
	require.True(t, got.ActiveTasks[0].AcquiredAt.Equal(retryTime))
}
