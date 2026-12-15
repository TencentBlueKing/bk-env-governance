// Package task provides package functionality.
package task

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type stubTaskAuthorizer struct {
	allowFunc func(req *auth.CheckRequest) (bool, error)
	lastReq   *auth.CheckRequest
}

func (s *stubTaskAuthorizer) CheckPermission(_ context.Context, req *auth.CheckRequest) (*auth.CheckResult, error) {
	s.lastReq = req
	if s.allowFunc == nil {
		return &auth.CheckResult{Allowed: true}, nil
	}
	ok, err := s.allowFunc(req)
	if err != nil {
		return nil, err
	}
	return &auth.CheckResult{Allowed: ok}, nil
}

func TestService_ListTasks_FiltersAndLegacyFallback(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{}, &model.Environment{})
	require.NoError(t, db.Create(&model.Environment{SpaceID: "space-1", EnvironmentID: "env-2"}).Error)
	metaStore := taskengine.NewMySQLMetadataStore(db)
	ctx := context.Background()

	started := time.Now().Add(-5 * time.Minute).UTC().Truncate(time.Second)
	finished := time.Now().Add(-2 * time.Minute).UTC().Truncate(time.Second)

	require.NoError(t, metaStore.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:     "default",
		TaskID:        "task-new-1",
		SpaceID:       "space-1",
		EnvironmentID: "env-1",
		Name:          "更新版本线",
		Description:   "发布 v2",
		TaskType:      "environment_deploy",
		Priority:      "high",
		TriggerType:   "manual",
		CreatedBy:     "alice",
		Status:        model.StatusFailed,
		Reason:        "binary_app deploy timeout",
		StartedAt:     &started,
		FinishedAt:    &finished,
	}))
	// 历史存量记录：仅 VarsJSON/DagJSON 有值，索引列中 Name/CreatedBy/TaskType 为空
	require.NoError(t, metaStore.Create(ctx, &model.TaskEngineMetadata{
		ProjectID: "default",
		TaskID:    "task-legacy-1",
		Status:    "success",
		DagJSON:   model.JSON([]byte(`{"id":"task-legacy-1","name":"历史部署任务","tasks":[]}`)),
		VarsJSON:  model.JSON([]byte(`{"space_id":"space-1","environment_id":"env-2","task_type":"environment_deploy","operator":"bob"}`)),
	}))
	require.NoError(t, metaStore.Create(ctx, &model.TaskEngineMetadata{
		ProjectID: "default",
		TaskID:    "task-other-space",
		SpaceID:   "space-2",
		Name:      "其他空间任务",
		Status:    "running",
	}))

	for range 2 {
		skipped, err := taskengine.BackfillListFields(ctx, db)
		require.NoError(t, err)
		require.Zero(t, skipped)
	}
	svc := NewService(WithTaskMetadataStore(metaStore))

	// 按 space_id 查询
	resp, err := svc.ListTasks(ctx, &pb.ListTasksRequest{
		SpaceId:  "space-1",
		Page:     1,
		PageSize: 10,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 2, resp.Total)
	require.Len(t, resp.Tasks, 2)

	// 验证新记录与历史兜底记录字段
	byID := make(map[string]*pb.Task, len(resp.Tasks))
	for _, tk := range resp.Tasks {
		byID[tk.TaskId] = tk
	}

	t1 := byID["task-new-1"]
	require.NotNil(t, t1)
	assert.Equal(t, "space-1", t1.SpaceId)
	assert.Equal(t, "更新版本线", t1.Name)
	assert.Equal(t, "environment_deploy", t1.Type)
	assert.Equal(t, "alice", t1.CreatedBy)
	assert.Equal(t, "env-1", t1.Labels["environment_id"])
	require.NotNil(t, t1.Error)
	assert.Equal(t, "binary_app deploy timeout", t1.Error.Message)
	require.NotNil(t, t1.StartedAt)
	require.NotNil(t, t1.FinishedAt)

	tLegacy := byID["task-legacy-1"]
	require.NotNil(t, tLegacy)
	assert.Equal(t, "历史部署任务", tLegacy.Name)
	assert.Equal(t, "environment_deploy", tLegacy.Type)
	assert.Equal(t, "bob", tLegacy.CreatedBy)
	assert.Equal(t, "env-2", tLegacy.Labels["environment_id"])
	legacy, err := svc.ListTasks(ctx, &pb.ListTasksRequest{SpaceId: "space-1", EnvironmentId: "env-2", Type: "environment_deploy", TriggeredBy: "bob", Keyword: "历史"})
	require.NoError(t, err)
	require.EqualValues(t, 1, legacy.Total)

	// 按 environment_id + status 筛选
	resp, err = svc.ListTasks(ctx, &pb.ListTasksRequest{
		SpaceId:       "space-1",
		EnvironmentId: "env-1",
		Status:        "failed",
	})
	require.NoError(t, err)
	assert.EqualValues(t, 1, resp.Total)
	require.Len(t, resp.Tasks, 1)
	assert.Equal(t, "task-new-1", resp.Tasks[0].TaskId)
}

func TestService_ListTasks_Authz(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{}, &model.Environment{})
	metaStore := taskengine.NewMySQLMetadataStore(db)
	envStore := environmentstore.NewMySQLEnvironmentStore(db)
	ctx := context.Background()

	require.NoError(t, envStore.Create(ctx, &model.Environment{
		EnvironmentID: "env-1",
		SpaceID:       "space-1",
		Name:          "dev",
	}))
	require.NoError(t, metaStore.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:     "default",
		TaskID:        "task-auth-1",
		SpaceID:       "space-1",
		EnvironmentID: "env-1",
		Name:          "测试任务",
		Status:        "success",
	}))

	authzStub := &stubTaskAuthorizer{
		allowFunc: func(req *auth.CheckRequest) (bool, error) {
			return req.UserID == "alice" && req.SpaceID == "space-1" && req.Permission == auth.PermTaskRead, nil
		},
	}
	svc := NewService(
		WithTaskMetadataStore(metaStore),
		WithEnvironmentStore(envStore),
		WithAuthorizer(authzStub),
	)

	aliceCtx := auth.WithUserInfo(ctx, auth.UserInfo{UserID: "alice", Username: "alice"})
	bobCtx := auth.WithUserInfo(ctx, auth.UserInfo{UserID: "bob", Username: "bob"})

	// 1. 缺少 space_id 和 environment_id -> InvalidArgument
	_, err := svc.ListTasks(aliceCtx, &pb.ListTasksRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// 2. 未授权用户 -> PermissionDenied
	_, err = svc.ListTasks(bobCtx, &pb.ListTasksRequest{SpaceId: "space-1"})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// 3. 跨空间 environment_id 与 space_id 不一致 -> PermissionDenied
	_, err = svc.ListTasks(aliceCtx, &pb.ListTasksRequest{SpaceId: "space-2", EnvironmentId: "env-1"})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// 4. 仅传 environment_id 自动反查 space_id 并校验 environment 级权限
	resp, err := svc.ListTasks(aliceCtx, &pb.ListTasksRequest{EnvironmentId: "env-1"})
	require.NoError(t, err)
	assert.EqualValues(t, 1, resp.Total)
	require.NotNil(t, authzStub.lastReq)
	assert.Equal(t, "space-1", authzStub.lastReq.SpaceID)
	assert.Equal(t, "environment", authzStub.lastReq.ResourceType)
	assert.Equal(t, "env-1", authzStub.lastReq.ResourceID)

	// 5. 传 space_id 正常返回
	resp, err = svc.ListTasks(aliceCtx, &pb.ListTasksRequest{SpaceId: "space-1"})
	require.NoError(t, err)
	assert.EqualValues(t, 1, resp.Total)
	assert.Equal(t, "space", authzStub.lastReq.ResourceType)
}

func taskTestEnvironment(t *testing.T, spaceID, envID string) (environmentstore.EnvironmentStore, *model.Environment) {
	t.Helper()
	store := environmentstore.NewMySQLEnvironmentStore(testutil.SetupTestDB(t, &model.Environment{}))
	env := &model.Environment{EnvironmentID: envID, SpaceID: spaceID, Name: "test"}
	require.NoError(t, store.Create(context.Background(), env))
	return store, env
}

func TestCreateTaskValidatesComponentScope(t *testing.T) {
	ctx := context.Background()
	envs, env := taskTestEnvironment(t, "space-test", "env-test")
	targets := newMockComponentStore()
	inst := newTestComponentInstance("cmp", "app", "App", "mysql", "mysql", nil, nil)
	inst.EnvironmentID = &env.ID
	targets.addInstance(inst)
	svc := NewService(WithEnvironmentStore(envs), WithComponentStore(targets))
	req := &pb.CreateTaskRequest{Name: "task", Steps: []*pb.TaskStepSpec{{ActionType: "component_instance", ResourceId: "cmp"}}}
	created, err := svc.CreateTask(ctx, req)
	require.NoError(t, err)
	require.Equal(t, env.SpaceID, created.Task.SpaceId)
	for _, vars := range []map[string]any{{"space_id": "other"}, {"environment_id": "other"}, {"space_id": []any{"bad"}}} {
		req.Variables, err = structpb.NewStruct(vars)
		require.NoError(t, err)
		_, err = svc.CreateTask(ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
	other := newTestComponentInstance("other", "other", "Other", "mysql", "mysql", nil, nil)
	other.SpaceID = "other-space"
	targets.addInstance(other)
	req.Variables = nil
	req.Steps = append(req.Steps, &pb.TaskStepSpec{ActionType: "component_instance", ResourceId: "other"})
	_, err = svc.CreateTask(ctx, req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
