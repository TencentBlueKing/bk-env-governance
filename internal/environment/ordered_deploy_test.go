package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type orderedDeployAuthorizer struct {
	allowed bool
	check   *auth.CheckRequest
}

func (a *orderedDeployAuthorizer) CheckPermission(_ context.Context, req *auth.CheckRequest) (*auth.CheckResult, error) {
	a.check = req
	return &auth.CheckResult{Allowed: a.allowed}, nil
}

type orderedDeployTaskClient struct {
	*mockTaskClient
	createErr error
}

func (c *orderedDeployTaskClient) CreateTask(ctx context.Context, req *taskpb.CreateTaskRequest, opts ...grpc.CallOption) (
	*taskpb.CreateTaskResponse, error,
) {
	if c.createErr != nil {
		return nil, c.createErr
	}
	return c.mockTaskClient.CreateTask(ctx, req, opts...)
}

type orderedDeployFixture struct {
	svc        *Service
	env        *model.Environment
	components *mockComponentInstanceStore
	tasks      *orderedDeployTaskClient
	authorizer *orderedDeployAuthorizer
	ctx        context.Context
}

func newOrderedDeployFixture(t *testing.T) orderedDeployFixture {
	t.Helper()
	spaces := newMockSpaceStore()
	spaces.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envs := newMockEnvStore()
	env := &model.Environment{
		BaseModel: model.BaseModel{ID: 100}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "avatar-dev", Status: model.StatusRunning,
	}
	envs.envs[env.EnvironmentID] = env
	components := newMockComponentInstanceStore()
	for id, name := range map[string]string{"app": "game_app", "zone": "tcaplus_zone"} {
		components.instances[id] = &model.ComponentInstance{
			ComponentID: id, SpaceID: env.SpaceID, EnvironmentID: &env.ID, Name: name, Status: model.StatusRunning,
			HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate, SpecVersion: 5,
			InputConfig: model.JSON(`{"version":1}`), DesiredConfig: model.JSON(`{"version":2}`),
			OutputValues: model.JSON(`{"version":1}`),
		}
	}
	tasks := &orderedDeployTaskClient{mockTaskClient: newMockTaskClient()}
	authorizer := &orderedDeployAuthorizer{allowed: true}
	svc := NewService(
		WithEnvStore(envs), WithSpaceStore(spaces), WithComponentInstanceStore(components),
		WithTaskClient(tasks), WithAuthorizer(authorizer),
	)
	return orderedDeployFixture{svc, env, components, tasks, authorizer, testutil.MockContext("u1", "alice", "Alice")}
}

func (f orderedDeployFixture) request(steps ...*pb.OrderedDeployStep) *pb.DeployEnvironmentRequest {
	return &pb.DeployEnvironmentRequest{SpaceId: f.env.SpaceID, EnvironmentId: f.env.EnvironmentID, OrderedSteps: steps}
}

func orderedUpdate(id string) *pb.OrderedDeployStep {
	return &pb.OrderedDeployStep{ComponentId: id, Deploy: &pb.OrderedDeployOptions{}}
}

func TestDeployEnvironment_OrderedPlan(t *testing.T) {
	f := newOrderedDeployFixture(t)
	update := orderedUpdate("app")
	update.Deploy.ExpectedSpecVersion = 5
	resp, err := f.svc.DeployEnvironment(f.ctx, f.request(
		&pb.OrderedDeployStep{ComponentId: "app", Operation: "stop"},
		orderedUpdate("zone"), update,
		&pb.OrderedDeployStep{ComponentId: "app", Operation: "start"},
	))

	require.NoError(t, err)
	assert.Equal(t, "task-1", resp.TaskId)
	assert.Empty(t, resp.DeleteTaskId)
	require.Len(t, f.tasks.createCalls, 1)
	req := f.tasks.createCalls[0]
	assert.Equal(t, taskpb.TaskOrdering_TASK_ORDERING_SEQUENTIAL, req.Ordering)
	require.Len(t, req.Steps, 4)
	assert.Equal(t, "stop", req.Steps[0].Operation)
	assert.Equal(t, "zone", req.Steps[1].ResourceId)
	assert.Equal(t, "update", req.Steps[2].ExpectedAction)
	assert.EqualValues(t, 5, req.Steps[2].ExpectedSpecVersion)
	assert.Equal(t, "start", req.Steps[3].Operation)
	assert.Equal(t, model.TaskTypeSync, req.Variables.AsMap()[model.TaskVarEnvTaskType])
	assert.Len(t, req.Variables.AsMap()["ordered_steps_summary"], 4)
	assert.Equal(t, []string{resp.TaskId}, f.tasks.startCalls)
	require.NotNil(t, f.authorizer.check)
	assert.Equal(t, f.env.SpaceID, f.authorizer.check.SpaceID)
	assert.Equal(t, auth.PermComponentOperate, f.authorizer.check.Permission)
}

func TestDeployEnvironment_OrderedActionRequiresOperatePermission(t *testing.T) {
	f := newOrderedDeployFixture(t)
	f.authorizer.allowed = false
	_, err := f.svc.DeployEnvironment(f.ctx, f.request(
		&pb.OrderedDeployStep{ComponentId: "app", Operation: "stop"}, orderedUpdate("app"),
	))
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Empty(t, f.tasks.createCalls)
	assert.Empty(t, f.env.ActiveTasks)
}

func TestDeployEnvironment_OrderedRejectsUnsupportedPlans(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(orderedDeployFixture, *pb.DeployEnvironmentRequest)
		code   codes.Code
	}{
		{"未部署环境", func(f orderedDeployFixture, _ *pb.DeployEnvironmentRequest) {
			f.env.Status = model.StatusUndeployed
		}, codes.FailedPrecondition},
		{"没有更新", func(f orderedDeployFixture, _ *pb.DeployEnvironmentRequest) {
			f.components.instances["app"].HasPendingChanges = false
		}, codes.FailedPrecondition},
		{"待删除组件", func(f orderedDeployFixture, _ *pb.DeployEnvironmentRequest) {
			f.components.instances["app"].PendingChangeType = model.PendingChangeTypeRemove
		}, codes.FailedPrecondition},
		{"其他环境", func(f orderedDeployFixture, _ *pb.DeployEnvironmentRequest) {
			another := f.env.ID + 1
			f.components.instances["app"].EnvironmentID = &another
		}, codes.InvalidArgument},
		{"空间级组件", func(f orderedDeployFixture, _ *pb.DeployEnvironmentRequest) {
			f.components.instances["app"].EnvironmentID = nil
		}, codes.InvalidArgument},
		{"重复部署", func(_ orderedDeployFixture, req *pb.DeployEnvironmentRequest) {
			req.OrderedSteps = append(req.OrderedSteps, orderedUpdate("app"))
		}, codes.InvalidArgument},
		{"混用动作与发布", func(_ orderedDeployFixture, req *pb.DeployEnvironmentRequest) {
			req.OrderedSteps[0].Operation = "stop"
		}, codes.InvalidArgument},
		{"混用旧式字段", func(_ orderedDeployFixture, req *pb.DeployEnvironmentRequest) {
			req.IncludeDependencies = true
		}, codes.InvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newOrderedDeployFixture(t)
			req := f.request(orderedUpdate("app"))
			tc.mutate(f, req)
			_, err := f.svc.DeployEnvironment(f.ctx, req)
			assert.Equal(t, tc.code, status.Code(err), "%v", err)
			assert.Empty(t, f.tasks.createCalls)
			assert.Empty(t, f.tasks.startCalls)
		})
	}
}

func TestDeployEnvironment_OrderedDerivedUpstream(t *testing.T) {
	t.Run("已选上游必须排在前面", func(t *testing.T) {
		f := newOrderedDeployFixture(t)
		f.components.instances["app"].DesiredConfig = model.JSON(`{"target":"{{ .tcaplus_zone.version }}"}`)
		_, err := f.svc.DeployEnvironment(f.ctx, f.request(orderedUpdate("app"), orderedUpdate("zone")))
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.ErrorContains(t, err, "顺序与组件依赖冲突")
		assert.Empty(t, f.tasks.createCalls)

		_, err = f.svc.DeployEnvironment(f.ctx, f.request(orderedUpdate("zone"), orderedUpdate("app")))
		require.NoError(t, err)
	})
	t.Run("未选上游允许有待发布草稿", func(t *testing.T) {
		f := newOrderedDeployFixture(t)
		f.components.instances["app"].DesiredConfig = model.JSON(`{"target":"{{ .tcaplus_zone.version }}"}`)
		f.components.instances["zone"].DesiredConfig = model.JSON(`{"target":"{{ .game_app.version }}"}`)
		_, err := f.svc.DeployEnvironment(f.ctx, f.request(orderedUpdate("app")))
		require.NoError(t, err)
		require.Len(t, f.tasks.createCalls, 1)
		assert.Len(t, f.tasks.createCalls[0].Steps, 1)
	})
	t.Run("待删除上游仍可识别但不就绪", func(t *testing.T) {
		f := newOrderedDeployFixture(t)
		f.components.instances["app"].DesiredConfig = model.JSON(`{"target":"{{ .tcaplus_zone.version }}"}`)
		f.components.instances["zone"].PendingChangeType = model.PendingChangeTypeRemove
		_, err := f.svc.DeployEnvironment(f.ctx, f.request(orderedUpdate("app")))
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.ErrorContains(t, err, "需要先发布上游组件 [tcaplus_zone]")
		assert.Empty(t, f.tasks.createCalls)
	})
}

func TestDeployEnvironment_OrderedBuildErrorLeavesEnvironmentUntouched(t *testing.T) {
	f := newOrderedDeployFixture(t)
	f.tasks.createErr = status.Error(codes.Unknown, "rpc error: code = FailedPrecondition desc = 草稿版本不匹配")
	_, err := f.svc.DeployEnvironment(f.ctx, f.request(orderedUpdate("app")))
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	assert.ErrorContains(t, err, "草稿版本不匹配")
	assert.Equal(t, model.StatusRunning, f.env.Status)
	assert.Empty(t, f.env.ActiveTasks)
	assert.Empty(t, f.tasks.startCalls)
}
