package environment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type reconciledTaskClient struct {
	taskpb.TaskServiceClient
	state       string
	getErr      error
	states      []string
	cancelErr   error
	cancelCalls []string
	checkCtx    func(context.Context)
}

func (c *reconciledTaskClient) StartTask(context.Context, *taskpb.StartTaskRequest, ...grpc.CallOption) (*emptypb.Empty, error) {
	return nil, context.DeadlineExceeded
}

func (c *reconciledTaskClient) GetTask(
	ctx context.Context, req *taskpb.GetTaskRequest, _ ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	if c.checkCtx != nil {
		c.checkCtx(ctx)
	}
	if c.getErr != nil {
		return nil, c.getErr
	}
	state := c.state
	if len(c.states) > 0 {
		state, c.states = c.states[0], c.states[1:]
	}
	return &taskpb.GetTaskResponse{Task: &taskpb.Task{
		TaskId: req.GetTaskId(), Status: state, UpdatedAt: timestamppb.New(time.Now().Add(-time.Hour)),
	}}, nil
}

func (c *reconciledTaskClient) CancelTask(
	ctx context.Context, req *taskpb.CancelTaskRequest, _ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	if c.checkCtx != nil {
		c.checkCtx(ctx)
	}
	c.cancelCalls = append(c.cancelCalls, req.GetTaskId())
	return &emptypb.Empty{}, c.cancelErr
}

func TestStartEnvironmentTask_ReconcilesUncertainStart(t *testing.T) {
	tests := []struct {
		name        string
		client      reconciledTaskClient
		wantCode    codes.Code
		wantRelease bool
		wantCancel  bool
	}{
		{name: "init 可以取消", client: reconciledTaskClient{state: "init"},
			wantCode: codes.Internal, wantRelease: true, wantCancel: true},
		{name: "取消竞争输给启动", client: reconciledTaskClient{states: []string{"init", "starting"}, cancelErr: errors.New("CAS lost")},
			wantCode: codes.OK, wantCancel: true},
		{name: "已启动", client: reconciledTaskClient{state: "running"}, wantCode: codes.OK},
		{name: "已终止", client: reconciledTaskClient{state: "failed"}, wantCode: codes.OK},
		{name: "状态不可查询", client: reconciledTaskClient{getErr: errors.New("RPC unavailable")}, wantCode: codes.Unavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			store := environmentstore.NewMySQLEnvironmentStore(testutil.SetupTestDB(t, &model.Environment{}))
			env := &model.Environment{EnvironmentID: "env-start", SpaceID: "space", Name: "env", Status: model.StatusRunning}
			require.NoError(t, store.Create(ctx, env))
			client := tt.client
			client.checkCtx = func(ctx context.Context) {
				require.NoError(t, ctx.Err())
				_, bounded := ctx.Deadline()
				require.True(t, bounded)
			}
			svc := NewService(WithEnvStore(store), WithTaskClient(&client))
			const taskID = "task-start"
			require.NoError(t, svc.acquireEnvironmentTask(ctx, env, model.StatusDeploying, model.ActiveTask{
				TaskID: taskID, TaskType: model.TaskTypeSync, CountDeployment: true,
			}))

			requestCtx, cancel := context.WithCancel(ctx)
			cancel()
			err := svc.startEnvironmentTask(requestCtx, env, taskID, model.StatusRunning)
			require.Equal(t, tt.wantCode, status.Code(err))
			if err != nil {
				require.ErrorContains(t, err, taskID)
			}
			if tt.wantCancel {
				require.Equal(t, []string{model.InitCancellationTaskIDPrefix + taskID}, client.cancelCalls)
			} else {
				require.Empty(t, client.cancelCalls)
			}
			persisted, err := store.GetByEnvironmentID(ctx, env.EnvironmentID)
			require.NoError(t, err)
			require.EqualValues(t, 1, persisted.DeployCount)
			require.NotNil(t, persisted.LastDeployedAt)
			if tt.wantRelease {
				require.Empty(t, persisted.ActiveTasks)
				require.Equal(t, model.StatusRunning, persisted.Status)
			} else {
				require.Len(t, persisted.ActiveTasks, 1)
				require.Equal(t, taskID, persisted.ActiveTasks[0].TaskID)
			}
		})
	}
}

type pendingReconciliationStore struct {
	*mockComponentInstanceStore
	count int64
	err   error
}

func (s pendingReconciliationStore) CountPendingChangesByEnvironment(context.Context, uint64) (int64, error) {
	return s.count, s.err
}

func TestReconcileDeployingStatus_OnlyConvergesWithEvidence(t *testing.T) {
	twoMinutes := 2 * time.Minute
	for _, tt := range []struct {
		name       string
		taskStatus string
		age        time.Duration
		count      int64
		countErr   error
		retry      bool
		want       string
		wantCancel bool
	}{
		{name: "成功但有草稿", taskStatus: "success", count: 1, want: model.StatusOutOfSync},
		{name: "成功无草稿", taskStatus: "finished", want: model.StatusRunning},
		{name: "草稿统计失败", taskStatus: "success", countErr: errors.New("db down"), want: model.StatusDeploying},
		{name: "失败", taskStatus: "failed", want: model.StatusFailed},
		{name: "旧 init 启动回收", taskStatus: "init", age: twoMinutes, want: model.StatusRunning, wantCancel: true},
		{name: "新 init 保留", taskStatus: "init", want: model.StatusDeploying},
		{name: "重试 init 不应误取消", taskStatus: "init", age: twoMinutes, retry: true, want: model.StatusDeploying},
		{name: "重试早期旧失败不清锁", taskStatus: "failed", retry: true, want: model.StatusDeploying},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			store := environmentstore.NewMySQLEnvironmentStore(testutil.SetupTestDB(t, &model.Environment{}))
			at := time.Now().UTC().Add(-tt.age)
			old := &model.Environment{
				EnvironmentID: "env-reconcile", Name: "env", SpaceID: "space", Status: model.StatusDeploying,
				ActiveTasks: model.ActiveTaskSlice{{TaskID: "task-reconcile", TaskType: model.TaskTypeSync,
					AcquiredAt: &at, FallbackStatus: model.StatusRunning, Retry: tt.retry}},
			}
			require.NoError(t, store.Create(ctx, old))
			client := &reconciledTaskClient{state: tt.taskStatus}
			components := pendingReconciliationStore{newMockComponentInstanceStore(), tt.count, tt.countErr}
			svc := NewService(WithEnvStore(store), WithTaskClient(client), WithComponentInstanceStore(components))

			got, err := svc.reconcileDeployingStatus(ctx, old)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Status)
			persisted, err := store.GetByEnvironmentID(ctx, old.EnvironmentID)
			require.NoError(t, err)
			require.Equal(t, tt.want, persisted.Status)
			require.Equal(t, tt.want == model.StatusDeploying, len(persisted.ActiveTasks) == 1)
			require.Equal(t, tt.wantCancel, len(client.cancelCalls) == 1)
		})
	}
}
