package component

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

const (
	lifecycleSpaceID     = "s-life"
	lifecycleComponentID = "cmp-life"
	lifecycleBizID       = 5017143
)

func lifecycleSpace() *model.Space {
	biz := lifecycleBizID
	return &model.Space{SpaceID: lifecycleSpaceID, BkBizID: &biz}
}

// spaceScopedInstance 构造一个空间级组件实例；status 为空时视为 undeployed。
func spaceScopedInstance(status string) *model.ComponentInstance {
	if status == "" {
		status = model.StatusUndeployed
	}
	return &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 77},
		ComponentID: lifecycleComponentID,
		SpaceID:     lifecycleSpaceID,
		Name:        "shared_clb",
		Status:      status,
	}
}

type spaceScopedLifecycleFixture struct {
	svc   *Service
	inst  *mockInstanceStore
	space *mockSpaceStore
	task  *fakeTaskClient
}

func newSpaceScopedLifecycleFixture(t *testing.T, instance *model.ComponentInstance) *spaceScopedLifecycleFixture {
	t.Helper()
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	task := &fakeTaskClient{}
	inst.On("GetByComponentID", mock.Anything, instance.ComponentID).Return(instance, nil).Maybe()
	inst.On("CountDerivedInstances", mock.Anything, instance.ComponentID).Return(int64(0), nil).Maybe()
	inst.On("List", mock.Anything, referenceFilter(instance.ComponentID)).Return(nil, int64(0), nil).Maybe()
	sp.On("GetBySpaceID", mock.Anything, lifecycleSpaceID).Return(lifecycleSpace(), nil).Maybe()
	return &spaceScopedLifecycleFixture{
		svc:   NewService(WithInstanceStore(inst), WithSpaceStore(sp), WithTaskClient(task)),
		inst:  inst,
		space: sp,
		task:  task,
	}
}

func (f *spaceScopedLifecycleFixture) delete(t *testing.T, req *pb.DeleteSpaceScopedComponentRequest) error {
	t.Helper()
	req.SpaceId = lifecycleSpaceID
	req.ComponentId = lifecycleComponentID
	return f.svc.DeleteSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"), req)
}

// ==================== 创建 / 更新透传策略与自定义属性 ====================

func TestSpaceScopedComponent_Create_PassesPoliciesAndCustomAttributes(t *testing.T) {
	s, inst := newPolicyService(t)
	policies := listeners([2]any{"HTTPS", float64(443)})

	resp, err := s.CreateSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.CreateSpaceScopedComponentRequest{
			SpaceId: "s", TemplateId: "tpl-policy-demo", Name: "shared_clb",
			InputConfig:      mustPB(t, map[string]any{"region": "ap-guangzhou"}),
			Policies:         mustPB(t, policies),
			CustomAttributes: mustPB(t, map[string]any{"owner": "ops"}),
		})

	require.NoError(t, err)
	assert.Equal(t, policies, resp.Instance.Policies.AsMap())
	assert.Equal(t, map[string]any{"owner": "ops"}, resp.Instance.CustomAttributes.AsMap())
	inst.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(i *model.ComponentInstance) bool {
		return i.EnvironmentID == nil && len(i.CustomAttributes) > 0
	}))
}

func ruleWithBackends(backends string) map[string]any {
	return map[string]any{
		"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}},
		"rules":     []any{map[string]any{"listener": "HTTP-80", "backends": backends, "backend_port": float64(8080)}},
	}
}

func TestSpaceScopedComponent_Create_RejectsEnvironmentComponentReference(t *testing.T) {
	s, inst := newPolicyService(t)

	_, err := s.CreateSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.CreateSpaceScopedComponentRequest{
			SpaceId: "s", TemplateId: "tpl-policy-demo", Name: "shared_clb",
			InputConfig: mustPB(t, map[string]any{"region": "ap-guangzhou"}),
			Policies:    mustPB(t, ruleWithBackends(`{{ join "," .web_svr.instance_ids }}`)),
		})

	require.ErrorIs(t, err, ErrSpaceScopedConfigReference)
	assert.Contains(t, err.Error(), "web_svr")
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestValidateSpaceScopedConfig(t *testing.T) {
	envID := uint64(1)
	cases := []struct {
		name    string
		envID   *uint64
		config  map[string]any
		wantErr bool
	}{
		{name: "inputConfig 引用环境内组件", config: map[string]any{"vpc": "{{ .sbx_game.vpc_id }}"}, wantErr: true},
		{name: "policies 引用环境内组件", config: map[string]any{
			"policies": map[string]any{"rules": []any{map[string]any{"backends": "{{ .web.ip }}"}}},
		}, wantErr: true},
		{name: "内置变量 env/space 允许", config: map[string]any{"name": "{{ .space.name }}-{{ .env.name }}"}},
		{name: "hooks 不参与检查", config: map[string]any{"hooks": []any{map[string]any{"body": "{{ .web.ip }}"}}}},
		{name: "环境级组件不检查", envID: &envID, config: map[string]any{"vpc": "{{ .sbx_game.vpc_id }}"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.config)
			require.NoError(t, err)
			instance := &model.ComponentInstance{EnvironmentID: tc.envID, InputConfig: raw}

			err = validateSpaceScopedConfig(instance)

			if tc.wantErr {
				require.ErrorIs(t, err, ErrSpaceScopedConfigReference)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestSpaceScopedComponent_Update_PassesPoliciesAndCustomAttributes(t *testing.T) {
	s, inst := newPolicyService(t)
	existing := deployedPolicyInstance(t, inst)
	existing.ID = 31
	newPolicies := listeners([2]any{"HTTP", float64(80)}, [2]any{"HTTPS", float64(443)})

	resp, err := s.UpdateSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.UpdateSpaceScopedComponentRequest{
			SpaceId: "s", ComponentId: "cmp-1",
			Policies:         mustPB(t, newPolicies),
			CustomAttributes: mustPB(t, map[string]any{"owner": "ops"}),
			SpecVersion:      3,
		})

	require.NoError(t, err)
	assert.Equal(t, newPolicies, resp.Instance.Policies.AsMap())
	assert.Equal(t, map[string]any{"owner": "ops"}, resp.Instance.CustomAttributes.AsMap())
}

func TestSpaceScopedComponent_Update_SpecVersionMismatchRejected(t *testing.T) {
	s, inst := newPolicyService(t)
	existing := deployedPolicyInstance(t, inst)
	existing.ID = 31

	_, err := s.UpdateSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.UpdateSpaceScopedComponentRequest{
			SpaceId: "s", ComponentId: "cmp-1",
			Policies:    mustPB(t, listeners([2]any{"HTTP", float64(80)})),
			SpecVersion: 2,
		})

	require.Error(t, err)
	assert.Equal(t, codes.Aborted, status.Code(err))
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestSpaceScopedComponent_Update_RejectsEnvironmentComponentReference(t *testing.T) {
	s, inst := newPolicyService(t)
	existing := deployedPolicyInstance(t, inst)
	existing.ID = 31

	_, err := s.UpdateSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.UpdateSpaceScopedComponentRequest{
			SpaceId: "s", ComponentId: "cmp-1",
			Policies: mustPB(t, ruleWithBackends("{{ .game_svr.instance_id }}")),
		})

	require.ErrorIs(t, err, ErrSpaceScopedConfigReference)
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// ==================== 部署任务上下文 ====================

func TestSpaceScopedComponent_Deploy_InjectsSpaceAndBizIntoTaskVariables(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(""))

	_, err := f.svc.DeploySpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.DeploySpaceScopedComponentRequest{SpaceId: lifecycleSpaceID, ComponentId: lifecycleComponentID})

	require.NoError(t, err)
	require.Len(t, f.task.createCalls, 1)
	vars := f.task.createCalls[0].GetVariables().AsMap()
	assert.Equal(t, lifecycleSpaceID, vars["space_id"])
	assert.Equal(t, "5017143", vars["bk_biz_id"])
	assert.Equal(t, lifecycleComponentID, vars[model.TaskVarSpaceScopedComponentID])
}

func TestSpaceScopedComponent_Deploy_SpaceWithoutBizOmitsBizVariable(t *testing.T) {
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	task := &fakeTaskClient{}
	inst.On("GetByComponentID", mock.Anything, lifecycleComponentID).Return(spaceScopedInstance(""), nil)
	sp.On("GetBySpaceID", mock.Anything, lifecycleSpaceID).Return(&model.Space{SpaceID: lifecycleSpaceID}, nil)
	svc := NewService(WithInstanceStore(inst), WithSpaceStore(sp), WithTaskClient(task))

	_, err := svc.DeploySpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.DeploySpaceScopedComponentRequest{SpaceId: lifecycleSpaceID, ComponentId: lifecycleComponentID})

	require.NoError(t, err)
	vars := task.createCalls[0].GetVariables().AsMap()
	assert.Equal(t, lifecycleSpaceID, vars["space_id"])
	assert.NotContains(t, vars, "bk_biz_id")
}

// ==================== 删除闭环 ====================

func TestSpaceScopedComponent_Delete_UndeployedRemovesRecordWithoutTask(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(model.StatusUndeployed))
	f.inst.On("Delete", mock.Anything, uint64(77)).Return(nil).Once()
	f.space.On("IncrementComponentCountBySpaceID", mock.Anything, lifecycleSpaceID, -1).Return(nil).Once()

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.NoError(t, err)
	f.inst.AssertExpectations(t)
	f.space.AssertExpectations(t)
	f.inst.AssertNotCalled(t, "MarkForRemoval", mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, f.task.createCalls)
}

func TestSpaceScopedComponent_Delete_DeployedCreatesDestroyTask(t *testing.T) {
	cfg, _ := json.Marshal(map[string]any{"region": "ap-guangzhou"})
	instance := spaceScopedInstance(model.StatusRunning)
	instance.InputConfig = cfg
	f := newSpaceScopedLifecycleFixture(t, instance)
	f.inst.On("MarkForRemoval", mock.Anything, uint64(77), "a").Return(nil).Once()

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.NoError(t, err)
	f.inst.AssertExpectations(t)
	f.inst.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	require.Len(t, f.task.createCalls, 1)
	call := f.task.createCalls[0]
	assert.Equal(t, model.TaskTypeSpaceScopedDestroy, call.Type)
	require.Len(t, call.Steps, 1)
	assert.Equal(t, "component_instance", call.Steps[0].ActionType)
	assert.Equal(t, lifecycleComponentID, call.Steps[0].ResourceId)
	vars := call.GetVariables().AsMap()
	assert.Equal(t, lifecycleSpaceID, vars["space_id"])
	assert.Equal(t, "5017143", vars["bk_biz_id"])
	assert.Equal(t, lifecycleComponentID, vars[model.TaskVarSpaceScopedComponentID])
	assert.Equal(t, []string{"task-1"}, f.task.startCalls)
}

func TestSpaceScopedComponent_Delete_FailedCreateStillDestroysCloudResource(t *testing.T) {
	instance := spaceScopedInstance(model.StatusFailed)
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeAdd
	f := newSpaceScopedLifecycleFixture(t, instance)
	f.inst.On("MarkForRemoval", mock.Anything, uint64(77), "a").Return(nil).Once()

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.NoError(t, err)
	require.Len(t, f.task.createCalls, 1)
	assert.Equal(t, model.TaskTypeSpaceScopedDestroy, f.task.createCalls[0].Type)
}

func TestSpaceScopedComponent_Delete_SkipCleanupRemovesRecordOnly(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(model.StatusRunning))
	f.inst.On("Delete", mock.Anything, uint64(77)).Return(nil).Once()
	f.space.On("IncrementComponentCountBySpaceID", mock.Anything, lifecycleSpaceID, -1).Return(nil).Once()

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{SkipCleanup: true})

	require.NoError(t, err)
	f.inst.AssertExpectations(t)
	assert.Empty(t, f.task.createCalls)
}

func TestSpaceScopedComponent_Delete_DestroyInProgressIsIdempotent(t *testing.T) {
	instance := spaceScopedInstance(model.StatusDeploying)
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeRemove
	f := newSpaceScopedLifecycleFixture(t, instance)

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.NoError(t, err)
	assert.Empty(t, f.task.createCalls)
	f.inst.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}

func TestSpaceScopedComponent_Delete_DeployInProgressRejected(t *testing.T) {
	instance := spaceScopedInstance(model.StatusDeploying)
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
	f := newSpaceScopedLifecycleFixture(t, instance)

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.ErrorIs(t, err, ErrComponentBusy)
	assert.Empty(t, f.task.createCalls)
}

func TestSpaceScopedComponent_Delete_RetriesAfterFailedDestroy(t *testing.T) {
	instance := spaceScopedInstance(model.StatusFailed)
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeRemove
	f := newSpaceScopedLifecycleFixture(t, instance)

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})

	require.NoError(t, err)
	f.inst.AssertNotCalled(t, "MarkForRemoval", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, f.task.createCalls, 1)
	assert.Equal(t, model.TaskTypeSpaceScopedDestroy, f.task.createCalls[0].Type)
}

func TestSpaceScopedComponent_Delete_TaskClientMissingRejectedBeforeMarking(t *testing.T) {
	instance := spaceScopedInstance(model.StatusRunning)
	inst := new(mockInstanceStore)
	inst.On("GetByComponentID", mock.Anything, lifecycleComponentID).Return(instance, nil)
	inst.On("CountDerivedInstances", mock.Anything, lifecycleComponentID).Return(int64(0), nil)
	inst.On("List", mock.Anything, referenceFilter(lifecycleComponentID)).Return(nil, int64(0), nil)
	svc := NewService(WithInstanceStore(inst))

	err := svc.DeleteSpaceScopedComponent(testutil.MockContext("admin", "a", "Admin"),
		&pb.DeleteSpaceScopedComponentRequest{SpaceId: lifecycleSpaceID, ComponentId: lifecycleComponentID})

	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
	inst.AssertNotCalled(t, "MarkForRemoval", mock.Anything, mock.Anything, mock.Anything)
}

func TestDeleteInstance_RejectsSpaceScopedComponent(t *testing.T) {
	inst := new(mockInstanceStore)
	inst.On("GetByComponentID", mock.Anything, lifecycleComponentID).Return(spaceScopedInstance(""), nil)
	svc := NewService(WithInstanceStore(inst))

	err := svc.DeleteInstance(testutil.MockContext("admin", "a", "Admin"),
		&pb.DeleteInstanceRequest{ComponentId: lifecycleComponentID})

	require.ErrorIs(t, err, ErrSpaceScopedDeleteRequiresDedicatedAPI)
	assert.Equal(t, codes.FailedPrecondition, status.Code(toGRPCError(err)))
	inst.AssertNotCalled(t, "MarkForRemoval", mock.Anything, mock.Anything, mock.Anything)
}
