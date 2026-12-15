// Package task provides package functionality.
package task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
)

func testHandlerComponentStore(t *testing.T) *mockComponentInstanceStore {
	t.Helper()
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-handler-001", "handler-ref", "Handler Test", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))
	return store
}

func TestNewHandler_DelegatesToService(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	require.NotNil(t, h)
	require.NotNil(t, h.svc)
}

func TestHandler_CreateTask_Success_MergesResponse(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	ctx := WithUserID(context.Background(), "handler-user")
	rsp := &pb.CreateTaskResponse{}

	err := h.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "h-create",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-handler-001"},
		},
	}, rsp)

	require.NoError(t, err)
	require.NotNil(t, rsp.Task)
	assert.Equal(t, "handler-user", rsp.Task.CreatedBy)
	assert.NotEmpty(t, rsp.Task.TaskId)
}

func TestHandler_CreateTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	rsp := &pb.CreateTaskResponse{}

	err := h.CreateTask(context.Background(), nil, rsp)
	assert.Error(t, err)
}

func TestHandler_GetTask_Success(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := WithUserID(context.Background(), "u1")
	createRsp, err := h.svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "g",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-handler-001"},
		},
	})
	require.NoError(t, err)
	taskID := createRsp.Task.TaskId

	rsp := &pb.GetTaskResponse{}
	err = h.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID}, rsp)
	require.NoError(t, err)
	assert.Equal(t, taskID, rsp.Task.TaskId)
}

func TestHandler_GetTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.GetTask(context.Background(), nil, &pb.GetTaskResponse{})
	assert.Error(t, err)
}

func TestHandler_ListTasks_Success_DefaultPagination(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	rsp := &pb.ListTasksResponse{}
	err := h.ListTasks(context.Background(), &pb.ListTasksRequest{}, rsp)
	require.NoError(t, err)
	assert.Empty(t, rsp.Tasks)
	assert.EqualValues(t, 1, rsp.Page)
	assert.EqualValues(t, 20, rsp.PageSize)
}

func TestHandler_ListTasks_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.ListTasks(context.Background(), nil, &pb.ListTasksResponse{})
	assert.Error(t, err)
}

func TestHandler_StartTask_Success(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	err := h.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID}, &emptypb.Empty{})
	assert.NoError(t, err)
}

func TestHandler_StartTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.StartTask(context.Background(), &pb.StartTaskRequest{}, &emptypb.Empty{})
	assert.Error(t, err)
}

func TestHandler_CancelTask_Success(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	require.NoError(t, h.svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID}))
	err := h.CancelTask(ctx, &pb.CancelTaskRequest{TaskId: taskID, Reason: "x"}, &emptypb.Empty{})
	assert.NoError(t, err)
}

func TestHandler_CancelTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.CancelTask(context.Background(), nil, &emptypb.Empty{})
	assert.Error(t, err)
}

func TestHandler_PauseTask_ShouldReturnUnimplemented(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	require.NoError(t, h.svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID}))
	err := h.PauseTask(ctx, &pb.PauseTaskRequest{TaskId: taskID}, &emptypb.Empty{})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestHandler_PauseTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.PauseTask(context.Background(), &pb.PauseTaskRequest{TaskId: ""}, &emptypb.Empty{})
	assert.Error(t, err)
}

func TestHandler_ResumeTask_WithoutBlockedState_ShouldReturnFailedPrecondition(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	require.NoError(t, h.svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID}))
	err := h.ResumeTask(ctx, &pb.ResumeTaskRequest{TaskId: taskID}, &emptypb.Empty{})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestHandler_ResumeTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.ResumeTask(context.Background(), nil, &emptypb.Empty{})
	assert.Error(t, err)
}

func TestHandler_RetryTask_NonFailedTask_ShouldReturnFailedPrecondition(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	rsp := &pb.RetryTaskResponse{}
	err := h.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: taskID}, rsp)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestHandler_RetryTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.RetryTask(context.Background(), &pb.RetryTaskRequest{TaskId: ""}, &pb.RetryTaskResponse{})
	assert.Error(t, err)
}

func TestHandler_RollbackTask_ShouldReturnUnimplemented(t *testing.T) {
	store := testHandlerComponentStore(t)
	h := NewHandler(WithComponentStore(store))
	ctx := context.Background()
	taskID := createTestTask(t, h.svc, store)
	rsp := &pb.RollbackTaskResponse{}
	err := h.RollbackTask(ctx, &pb.RollbackTaskRequest{TaskId: taskID, Reason: "r"}, rsp)
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestHandler_RollbackTask_ErrorPropagates(t *testing.T) {
	h := NewHandler(WithComponentStore(testHandlerComponentStore(t)))
	err := h.RollbackTask(context.Background(), nil, &pb.RollbackTaskResponse{})
	assert.Error(t, err)
}

func TestHandler_CreateTask_WithVariables(t *testing.T) {
	store := testHandlerComponentStore(t)
	envs, env := taskTestEnvironment(t, "space-test", "env-1")
	store.instances["comp-handler-001"].EnvironmentID = &env.ID
	h := NewHandler(WithComponentStore(store), WithEnvironmentStore(envs))
	vars, err := structpb.NewStruct(map[string]interface{}{"environment_id": "env-1"})
	require.NoError(t, err)
	rsp := &pb.CreateTaskResponse{}
	err = h.CreateTask(WithUserID(context.Background(), "u"), &pb.CreateTaskRequest{
		Name: "with-vars", Type: "deployment",
		Variables: vars,
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-handler-001"},
		},
	}, rsp)
	require.NoError(t, err)
	require.NotNil(t, rsp.Task)
}
