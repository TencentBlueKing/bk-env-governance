package component

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type executeActionFixture struct {
	svc        *Service
	inst       *mockInstanceStore
	tpl        *mockTemplateStore
	taskClient *fakeTaskClient
	instance   *model.ComponentInstance
}

func newExecuteActionFixture(t *testing.T) *executeActionFixture {
	t.Helper()
	instanceTypes, err := InstanceTypesProtoToJSON(map[string]*pb.InstanceTypeDefinition{
		"managed": {Lifecycle: &pb.InstanceLifecycle{
			CustomActions: []*pb.CustomAction{
				{Name: "truncate", ApplicableStatus: []string{model.StatusRunning}, TimeoutSeconds: 1800},
			},
		}},
	})
	require.NoError(t, err)

	envID := uint64(7)
	f := &executeActionFixture{
		inst:       new(mockInstanceStore),
		tpl:        new(mockTemplateStore),
		taskClient: &fakeTaskClient{},
		instance: &model.ComponentInstance{
			BaseModel:     model.BaseModel{ID: 100},
			ComponentID:   "cmp-tcaplus",
			SpaceID:       "s1",
			EnvironmentID: &envID,
			TemplateID:    "tpl-tcaplus",
			InstanceType:  "managed",
			ComponentType: "tcaplus",
			Status:        model.StatusRunning,
			OutputValues:  model.JSON(`{"status":{"ready":true}}`),
		},
	}
	f.inst.On("GetByComponentID", mock.Anything, "cmp-tcaplus").Return(f.instance, nil)
	f.inst.On("UpdateOutputValues", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	f.tpl.On("GetByTemplateID", mock.Anything, "tpl-tcaplus").
		Return(&model.ComponentTemplate{TemplateID: "tpl-tcaplus", InstanceTypes: instanceTypes}, nil)
	f.svc = NewService(WithInstanceStore(f.inst), WithTemplateStore(f.tpl), WithTaskClient(f.taskClient))
	return f
}

func (f *executeActionFixture) execute(t *testing.T, req *pb.ExecuteActionRequest) (*pb.ExecuteActionResponse, error) {
	t.Helper()
	ctx := testutil.MockContext("u1", "alice", "Alice")
	return f.svc.ExecuteAction(ctx, req)
}

func assertGRPCCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(toGRPCError(err))
	require.True(t, ok)
	assert.Equal(t, want, st.Code(), err.Error())
}

func TestExecuteAction_CreatesOperationTask(t *testing.T) {
	f := newExecuteActionFixture(t)

	resp, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "task-1", resp.TaskId)

	require.Len(t, f.taskClient.createCalls, 1)
	req := f.taskClient.createCalls[0]
	assert.Equal(t, "component_action", req.Type)
	require.Len(t, req.Steps, 1)
	assert.Equal(t, "component_instance", req.Steps[0].ActionType)
	assert.Equal(t, "cmp-tcaplus", req.Steps[0].ResourceId)
	assert.Equal(t, "truncate", req.Steps[0].Operation)
	assert.Equal(t, int32(1800), req.Steps[0].TimeoutSeconds)
	assert.Equal(t, []string{"task-1"}, f.taskClient.startCalls)
}

func TestExecuteAction_TaskVariablesCarryExecutionContext(t *testing.T) {
	f := newExecuteActionFixture(t)
	bizID := 1001
	spaces := new(mockSpaceStore)
	spaces.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1", BkBizID: &bizID}, nil)
	envs := new(mockEnvStore)
	envs.On("Get", mock.Anything, uint64(7)).
		Return(&model.Environment{EnvironmentID: "env-abc", BcsProjectCode: "proj-x"}, nil)
	WithSpaceStore(spaces)(f.svc)
	WithEnvStore(envs)(f.svc)

	_, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.NoError(t, err)

	require.Len(t, f.taskClient.createCalls, 1)
	vars := f.taskClient.createCalls[0].Variables.AsMap()
	assert.Equal(t, "s1", vars["space_id"])
	assert.Equal(t, "1001", vars["bk_biz_id"])
	assert.Equal(t, "env-abc", vars["environment_id"])
	assert.Equal(t, "proj-x", vars["bcs_project_code"])
}

func TestExecuteAction_TaskVariablesWithoutStores(t *testing.T) {
	f := newExecuteActionFixture(t)

	_, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"space_id": "s1"}, f.taskClient.createCalls[0].Variables.AsMap())
}

func TestExecuteAction_RejectsActiveEnvironmentTask(t *testing.T) {
	f := newExecuteActionFixture(t)
	envs := new(mockEnvStore)
	envs.On("Get", mock.Anything, *f.instance.EnvironmentID).Return(&model.Environment{
		EnvironmentID: "env-abc",
		Status:        model.StatusDeploying,
		ActiveTasks:   model.ActiveTaskSlice{{TaskID: "task-env", TaskType: model.TaskTypeSync}},
	}, nil)
	WithEnvStore(envs)(f.svc)

	_, err := f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: f.instance.ComponentID, ActionName: "truncate",
	})
	assertGRPCCode(t, err, codes.FailedPrecondition)
	assert.Contains(t, err.Error(), "task-env")
	assert.Empty(t, f.taskClient.createCalls)
}

func TestExecuteAction_Rejections(t *testing.T) {
	cases := []struct {
		name   string
		req    *pb.ExecuteActionRequest
		mutate func(*model.ComponentInstance)
		code   codes.Code
	}{
		{
			name: "缺少 spaceId",
			req:  &pb.ExecuteActionRequest{ComponentId: "cmp-tcaplus", ActionName: "truncate"},
			code: codes.InvalidArgument,
		},
		{
			name: "缺少动作名",
			req:  &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus"},
			code: codes.InvalidArgument,
		},
		{
			name: "跨空间",
			req:  &pb.ExecuteActionRequest{SpaceId: "s-other", ComponentId: "cmp-tcaplus", ActionName: "truncate"},
			code: codes.NotFound,
		},
		{
			name: "动作未声明",
			req:  &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "import-user"},
			code: codes.InvalidArgument,
		},
		{
			name: "携带参数",
			req: &pb.ExecuteActionRequest{
				SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate",
				InputParams: mustStruct(t, map[string]any{"zone_ids": []any{1}}),
			},
			code: codes.InvalidArgument,
		},
		{
			name:   "状态不允许",
			req:    &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"},
			mutate: func(i *model.ComponentInstance) { i.Status = model.StatusDeploying },
			code:   codes.FailedPrecondition,
		},
		{
			name: "输出未就绪",
			req:  &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"},
			mutate: func(i *model.ComponentInstance) {
				i.OutputValues = model.JSON(`{"status":{"ready":false,"phase":"awaiting_transaction"}}`)
			},
			code: codes.FailedPrecondition,
		},
		{
			name:   "输出缺失",
			req:    &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"},
			mutate: func(i *model.ComponentInstance) { i.OutputValues = nil },
			code:   codes.FailedPrecondition,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newExecuteActionFixture(t)
			if tc.mutate != nil {
				tc.mutate(f.instance)
			}
			_, err := f.execute(t, tc.req)
			assertGRPCCode(t, err, tc.code)
			assert.Empty(t, f.taskClient.createCalls)
		})
	}
}

// recordingAuditClient 收集异步写入的审计日志。
type recordingAuditClient struct {
	records chan *auditpb.RecordAuditLogRequest
}

func (c *recordingAuditClient) RecordAuditLog(
	_ context.Context, in *auditpb.RecordAuditLogRequest, _ ...grpc.CallOption,
) (*auditpb.RecordAuditLogResponse, error) {
	c.records <- in
	return &auditpb.RecordAuditLogResponse{}, nil
}

func (c *recordingAuditClient) next(t *testing.T) *auditpb.RecordAuditLogRequest {
	t.Helper()
	select {
	case r := <-c.records:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("audit log not recorded")
		return nil
	}
}

func TestExecuteAction_RecordsAudit(t *testing.T) {
	f := newExecuteActionFixture(t)
	audit := &recordingAuditClient{records: make(chan *auditpb.RecordAuditLogRequest, 4)}
	WithAuditHelper(audithelper.NewHelper(audit, nil))(f.svc)

	_, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.NoError(t, err)
	rec := audit.next(t)
	assert.Equal(t, "s1", rec.SpaceId)
	assert.Equal(t, audithelper.CategoryComponent, rec.Category)
	assert.Equal(t, audithelper.ActionExecute, rec.Action)
	assert.Equal(t, "cmp-tcaplus", rec.ResourceId)
	assert.Equal(t, audithelper.ResultSuccess, rec.Result)
	assert.Equal(t, "task-1", rec.Labels[audithelper.LabelTaskID])
	assert.Equal(t, "truncate", rec.Metadata.AsMap()["action"])

	f.instance.Status = model.StatusDeploying
	_, err = f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.Error(t, err)
	rec = audit.next(t)
	assert.Equal(t, audithelper.ResultFailed, rec.Result)
	assert.Contains(t, rec.ErrorMessage, "CMP-PRE-002")
}

func TestExecuteAction_FailedPhaseAllowsRetry(t *testing.T) {
	f := newExecuteActionFixture(t)
	f.instance.OutputValues = model.JSON(`{"status":{"ready":false,"phase":"failed"}}`)

	_, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.NoError(t, err)
	assert.Len(t, f.taskClient.createCalls, 1)
}

func TestExecuteAction_EmptyInputParamsAccepted(t *testing.T) {
	f := newExecuteActionFixture(t)

	_, err := f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate",
		InputParams: mustStruct(t, map[string]any{}),
	})
	require.NoError(t, err)
	assert.Len(t, f.taskClient.createCalls, 1)
}

func TestExecuteAction_StartTaskFailurePropagates(t *testing.T) {
	f := newExecuteActionFixture(t)
	f.taskClient.startTaskErr = assert.AnError

	_, err := f.execute(t, &pb.ExecuteActionRequest{SpaceId: "s1", ComponentId: "cmp-tcaplus", ActionName: "truncate"})
	require.Error(t, err)
}

type fakeConfigSetSource struct {
	sets map[string]*model.ConfigSetVersion
}

func (f *fakeConfigSetSource) GetVersion(
	_ context.Context, spaceID, name string, _ int,
) (*model.ConfigSet, *model.ConfigSetVersion, error) {
	v, ok := f.sets[spaceID+"/"+name]
	if !ok {
		return nil, nil, nil
	}
	return &model.ConfigSet{SpaceID: spaceID, Name: name, LatestVersion: v.Version}, v, nil
}

func newBinaryAppActionFixture(t *testing.T) *executeActionFixture {
	t.Helper()
	inputSchema := mustStruct(t, map[string]any{
		"type":     "object",
		"required": []any{"configset", "file"},
		"properties": map[string]any{
			"configset":       map[string]any{"type": "string", "minLength": 1},
			"file":            map[string]any{"type": "string", "minLength": 1},
			"args":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"env":             map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
			"target_ips":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"timeout_seconds": map[string]any{"type": "integer", "minimum": 30, "maximum": 3600},
		},
	})
	instanceTypes, err := InstanceTypesProtoToJSON(map[string]*pb.InstanceTypeDefinition{
		"managed": {Lifecycle: &pb.InstanceLifecycle{
			CustomActions: []*pb.CustomAction{{
				Name:             "run_script",
				Description:      "执行配置集脚本",
				InputSchema:      inputSchema,
				ApplicableStatus: []string{model.StatusRunning},
				TimeoutSeconds:   3660,
			}},
		}},
	})
	require.NoError(t, err)

	envID := uint64(8)
	f := &executeActionFixture{
		inst:       new(mockInstanceStore),
		tpl:        new(mockTemplateStore),
		taskClient: &fakeTaskClient{},
		instance: &model.ComponentInstance{
			BaseModel:     model.BaseModel{ID: 200},
			ComponentID:   "cmp-app",
			SpaceID:       "s1",
			EnvironmentID: &envID,
			TemplateID:    "tpl-binaryapp",
			InstanceType:  "managed",
			ComponentType: "binary-app",
			Status:        model.StatusRunning,
			// binary-app 输出无 status 字段，只有运行端点与包信息
			OutputValues: model.JSON(`{"instances":[{"ip":"10.0.0.1"}],"package_version":"1.0.0"}`),
		},
	}
	csSource := &fakeConfigSetSource{
		sets: map[string]*model.ConfigSetVersion{
			"s1/ops-scripts": {
				Version: 3,
				Files: model.ConfigSetFiles{
					{Name: "reload.sh", Content: "echo ok", SHA256: configsetref.Digest("echo ok")},
				},
			},
			"s-other/secret": {
				Version: 1,
				Files:   model.ConfigSetFiles{{Name: "steal.sh", Content: "id"}},
			},
		},
	}
	f.inst.On("GetByComponentID", mock.Anything, "cmp-app").Return(f.instance, nil)
	f.inst.On("UpdateOutputValues", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	f.tpl.On("GetByTemplateID", mock.Anything, "tpl-binaryapp").
		Return(&model.ComponentTemplate{TemplateID: "tpl-binaryapp", InstanceTypes: instanceTypes}, nil)
	f.svc = NewService(
		WithInstanceStore(f.inst),
		WithTemplateStore(f.tpl),
		WithTaskClient(f.taskClient),
		WithConfigSetSource(csSource),
	)
	return f
}

func TestExecuteAction_BinaryAppWithParamsAndActiveActionLock(t *testing.T) {
	f := newBinaryAppActionFixture(t)
	params := mustStruct(t, map[string]any{
		"configset":       "ops-scripts",
		"file":            "reload.sh",
		"args":            []any{"--zone", "1001"},
		"env":             map[string]any{"DRY_RUN": "true"},
		"timeout_seconds": 300,
	})
	resp, err := f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script", InputParams: params,
	})
	require.NoError(t, err)
	assert.Equal(t, "task-1", resp.TaskId)
	require.Len(t, f.taskClient.createCalls, 1)
	step := f.taskClient.createCalls[0].Steps[0]
	assert.Equal(t, int32(360), step.TimeoutSeconds)
	assert.Equal(t, "ops-scripts", step.ActionParams.AsMap()["configset"])
	assert.Equal(t, "reload.sh", step.ActionParams.AsMap()["file"])

	// 进行中的 _active_action 应阻止并发触发
	f.instance.OutputValues = model.JSON(`{"instances":[{"ip":"10.0.0.1"}],"_active_action":{"task_id":"task-1","action":"run_script"}}`)
	f.taskClient.getTaskByID = map[string]*taskpb.Task{"task-1": {TaskId: "task-1", Status: "running"}}
	_, err = f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script", InputParams: params,
	})
	assertGRPCCode(t, err, codes.FailedPrecondition)

	// 已终态的 _active_action 视为过期标记，允许再次触发
	f.taskClient.getTaskByID["task-1"] = &taskpb.Task{TaskId: "task-1", Status: "success"}
	resp2, err := f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script", InputParams: params,
	})
	require.NoError(t, err)
	assert.Equal(t, "task-2", resp2.TaskId)
}

func TestExecuteAction_BinaryAppParamValidationAndIsolation(t *testing.T) {
	f := newBinaryAppActionFixture(t)

	// 缺少必填字段
	_, err := f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script",
		InputParams: mustStruct(t, map[string]any{"configset": "ops-scripts"}),
	})
	assertGRPCCode(t, err, codes.InvalidArgument)

	// 未知字段
	_, err = f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script",
		InputParams: mustStruct(t, map[string]any{"configset": "ops-scripts", "file": "reload.sh", "extra": "x"}),
	})
	assertGRPCCode(t, err, codes.InvalidArgument)

	// 跨空间配置集不可访问
	_, err = f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script",
		InputParams: mustStruct(t, map[string]any{"configset": "secret", "file": "steal.sh"}),
	})
	assertGRPCCode(t, err, codes.InvalidArgument)

	// 配置集中不存在目标文件
	_, err = f.execute(t, &pb.ExecuteActionRequest{
		SpaceId: "s1", ComponentId: "cmp-app", ActionName: "run_script",
		InputParams: mustStruct(t, map[string]any{"configset": "ops-scripts", "file": "missing.sh"}),
	})
	assertGRPCCode(t, err, codes.InvalidArgument)
}

func TestListAvailableActions(t *testing.T) {
	f := newBinaryAppActionFixture(t)
	ctx := testutil.MockContext("u1", "alice", "Alice")

	resp, err := f.svc.ListAvailableActions(ctx, &pb.ListAvailableActionsRequest{
		ComponentId: "cmp-app", SpaceId: "s1",
	})
	require.NoError(t, err)
	require.Len(t, resp.Actions, 1)
	assert.Equal(t, "run_script", resp.Actions[0].Name)
	require.NotNil(t, resp.Actions[0].InputSchema)

	_, err = f.svc.ListAvailableActions(ctx, &pb.ListAvailableActionsRequest{
		ComponentId: "cmp-app", SpaceId: "s-other",
	})
	assertGRPCCode(t, err, codes.NotFound)
}
