// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"testing"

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
