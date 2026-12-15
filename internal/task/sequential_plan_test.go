package task

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func sequentialStep(id, op string) *pb.TaskStepSpec {
	return &pb.TaskStepSpec{ActionType: taskservice.ActionTypeComponentInstance, ResourceId: id, Operation: op}
}

func sequentialInstance(id, ref string, env *uint64) *model.ComponentInstance {
	if env == nil {
		env = new(uint64)
	}
	inst := newTestComponentInstance(id, ref, ref, "app", "system", map[string]any{"version": "draft"}, nil)
	inst.SpaceID, inst.EnvironmentID = "s1", env
	inst.Status, inst.PendingChangeType = model.StatusRunning, model.PendingChangeTypeConfigUpdate
	inst.InputConfig = model.JSON(`{"version":"published"}`)
	inst.OutputValues = model.JSON(`{"status":{"ready":true}}`)
	inst.SpecVersion = 2
	return inst
}

func TestSequentialPlan_OperationDeployOperation(t *testing.T) {
	store := newMockComponentStore()
	env := uint64(1)
	inst := sequentialInstance("cmp-app", "app", &env)
	inst.DesiredConfig = buildHookConfig(map[string]any{"version": "draft"}, []model.ComponentHook{
		makeHook("prepare", model.HookEventBeforeUpdate, 0), makeHook("notify", model.HookEventAfterUpdate, 0),
	})
	inst.TemplateID = "tpl-app"
	store.addInstance(inst)
	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-app",
		Application: model.JSON(`{"flow":"binary","carrierTypes":["cvm"],"endpointKind":"instances",
			"releaseSteps":[{"name":"package"},{"name":"launch"}]}`),
		InstanceTypes: model.JSON(`{"managed":{"lifecycle":{"customActions":[
			{"name":"stop","timeoutSeconds":7200},{"name":"check"}]}}}`),
	})
	inst.InstanceType = model.InstanceTypeManaged
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))
	deploy := sequentialStep(inst.ComponentID, "")
	deploy.ExpectedSpecVersion = inst.SpecVersion

	steps, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep(inst.ComponentID, "stop"), deploy, sequentialStep(inst.ComponentID, "check"),
	}, nil)

	require.NoError(t, err)
	checkSequentialSteps(t, steps, []string{
		"app#op#01#stop", "update#before#prepare", "app#release#package", "app#release#launch",
		"app", "update#after#notify", "app#op#03#check",
	})
	assert.Equal(t, "published", steps[0].Params["config"].(map[string]any)["version"])
	assert.Equal(t, "draft", steps[6].Params["config"].(map[string]any)["version"])
	assert.Equal(t, []string{}, steps[1].Params["render_dependencies"])
	assert.Equal(t, []string{"app"}, steps[5].Params["render_dependencies"])
	assert.Equal(t, []string{"app"}, steps[6].Params["render_dependencies"])
	assert.Equal(t, int32(7200), steps[0].Timeout)
	assert.JSONEq(t, `{"version":"published"}`, string(inst.InputConfig))
}

func checkSequentialSteps(t *testing.T, steps []*taskservice.StepSpec, keys []string) {
	t.Helper()
	require.Len(t, steps, len(keys))
	for i, step := range steps {
		assert.Equal(t, keys[i], step.StepKey)
		if i == 0 {
			assert.Empty(t, step.Dependencies)
		} else {
			assert.Equal(t, []string{keys[i-1]}, step.Dependencies)
		}
	}
	_, err := taskservice.BuildDAGFromStepSpecs("seq", steps)
	require.NoError(t, err)
}

func TestSequentialPlan_RetryWithNoDraftUsesPublishedConfig(t *testing.T) {
	store := newMockComponentStore()
	inst := sequentialInstance("cmp-app", "app", nil)
	inst.SetAfterHookPendingEvent(model.HookEventAfterUpdate)
	inst.DesiredConfig = model.JSON(`{"version":"next-draft"}`)
	inst.InputConfig = buildHookConfig(map[string]any{"version": "already-published"},
		[]model.ComponentHook{makeHook("before", model.HookEventBeforeUpdate, 0), makeHook("notify", model.HookEventAfterUpdate, 0)})
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep(inst.ComponentID, ""), sequentialStep(inst.ComponentID, "check"),
	}, nil)

	require.NoError(t, err)
	checkSequentialSteps(t, steps, []string{"app", "update#after#notify", "app#op#02#check"})
	assert.Equal(t, true, steps[0].Params["noop"])
	assert.Equal(t, "already-published", steps[2].Params["config"].(map[string]any)["version"])
}

func TestSequentialPlan_FailedComponentAllowsOperationAfterDeploy(t *testing.T) {
	store := newMockComponentStore()
	env := uint64(1)
	inst := sequentialInstance("cmp-tcaplus", "tcaplus", &env)
	inst.Status = model.StatusFailed
	inst.TemplateID = "tpl-tcaplus"
	inst.InstanceType = model.InstanceTypeManaged
	store.addInstance(inst)

	templates := newMockTemplateStore()
	templates.add(&model.ComponentTemplate{
		TemplateID: "tpl-tcaplus",
		InstanceTypes: model.JSON(`{"managed":{"lifecycle":{"customActions":[
			{"name":"truncate","applicableStatus":["running"],"timeoutSeconds":1800}]}}}`),
	})
	svc := NewService(WithComponentStore(store), WithComponentTemplateStore(templates))

	steps, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep(inst.ComponentID, ""),
		sequentialStep(inst.ComponentID, "truncate"),
	}, nil)

	require.NoError(t, err)
	checkSequentialSteps(t, steps, []string{"tcaplus", "tcaplus#op#02#truncate"})
	assert.Equal(t, "draft", steps[1].Params["config"].(map[string]any)["version"])
	assert.Equal(t, model.StatusFailed, inst.Status, "建单推演不得修改原始实例状态")
}

func TestSequentialPlan_ValidatesRequest(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*model.ComponentInstance, *model.ComponentInstance, []*pb.TaskStepSpec)
		code codes.Code
		msg  string
	}{
		{"重复部署", func(_, _ *model.ComponentInstance, steps []*pb.TaskStepSpec) { steps[1].ResourceId = "a" }, codes.InvalidArgument, "最多部署一次"},
		{"跨环境", func(_, b *model.ComponentInstance, _ []*pb.TaskStepSpec) { b.EnvironmentID = new(uint64) }, codes.InvalidArgument, "跨环境"},
		{"空间级", func(_, b *model.ComponentInstance, _ []*pb.TaskStepSpec) { b.EnvironmentID = nil }, codes.InvalidArgument, "空间级"},
		{"重复步骤 ID", func(_, b *model.ComponentInstance, _ []*pb.TaskStepSpec) { b.Name = "a" }, codes.InvalidArgument, "重复"},
		{"跨组件同名 Hook", func(a, b *model.ComponentInstance, _ []*pb.TaskStepSpec) {
			config := buildHookConfig(map[string]any{}, []model.ComponentHook{
				makeHook("shared", model.HookEventAfterUpdate, 0),
			})
			a.DesiredConfig, b.DesiredConfig = config, config
		}, codes.InvalidArgument, "update#after#shared"},
		{"非 update", func(a, _ *model.ComponentInstance, _ []*pb.TaskStepSpec) { a.HasPendingChanges = false }, codes.FailedPrecondition, "update"},
		{"草稿版本冲突", func(_, _ *model.ComponentInstance, steps []*pb.TaskStepSpec) { steps[0].ExpectedSpecVersion = 3 }, codes.Aborted, "草稿版本"},
		{"负版本", func(_, _ *model.ComponentInstance, steps []*pb.TaskStepSpec) { steps[0].ExpectedSpecVersion = -1 }, codes.InvalidArgument, "不能为负数"},
		{"下游先于上游", func(a, _ *model.ComponentInstance, _ []*pb.TaskStepSpec) {
			a.Dependencies = model.JSON(`[{"component_id":"b"}]`)
		}, codes.FailedPrecondition, "先于"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newMockComponentStore()
			env := uint64(1)
			a, b := sequentialInstance("a", "a", &env), sequentialInstance("b", "b", &env)
			steps := []*pb.TaskStepSpec{sequentialStep("a", ""), sequentialStep("b", "")}
			tt.edit(a, b, steps)
			store.addInstance(a)
			store.addInstance(b)
			svc := NewService(WithComponentStore(store))

			_, err := svc.resolveSequentialPlan(context.Background(), steps, nil)

			require.ErrorContains(t, err, tt.msg)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}

func TestSequentialPlan_RejectsCollisionWithGeneratedActionID(t *testing.T) {
	store := newMockComponentStore()
	a, b := sequentialInstance("a", "a", nil), sequentialInstance("b", "a#op#01#check", nil)
	store.addInstance(a)
	store.addInstance(b)
	svc := NewService(WithComponentStore(store))

	_, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep("a", "check"), sequentialStep("b", ""),
	}, nil)

	require.ErrorContains(t, err, "重复的步骤 ID")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestSequentialPlan_RenderUsesOnlyPublishedDependencies(t *testing.T) {
	store := newMockComponentStore()
	a := sequentialInstance("a", "a", nil)
	b := sequentialInstance("b", "b", nil)
	external := sequentialInstance("ext", "ext", nil)
	external.OutputValues = model.JSON(`{"value":"external-output"}`)
	b.Dependencies = model.JSON(`[{"component_id":"a"},{"component_id":"ext"}]`)
	for _, inst := range []*model.ComponentInstance{a, b, external} {
		store.addInstance(inst)
	}
	svc := NewService(WithComponentStore(store))
	specs := []*pb.TaskStepSpec{sequentialStep("a", ""), sequentialStep("a", "check"), sequentialStep("b", "")}

	steps, err := svc.resolveSequentialPlan(context.Background(), specs, nil)

	require.NoError(t, err)
	checkSequentialSteps(t, steps, []string{"a", "a#op#02#check", "b"})
	assert.Equal(t, []string{"a"}, steps[2].Params["render_dependencies"])
	renderData := steps[2].Params["render_data"].(map[string]any)
	assert.Equal(t, "external-output", renderData["ext"].(map[string]any)["value"])
	assert.Equal(t, "draft", renderData["a"].(map[string]any)["version"])
}

type sequentialEnvironmentComponentStore struct {
	*mockComponentInstanceStore
	all []*model.ComponentInstance
}

func (s sequentialEnvironmentComponentStore) ListByEnvironment(
	_ context.Context, _ uint64, _ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return s.all, int64(len(s.all)), nil
}

func TestSequentialPlan_RenderUsesAppliedConfigForImplicitExternalUpstream(t *testing.T) {
	id := uint64(1)
	app := sequentialInstance("app", "app", &id)
	upstream := sequentialInstance("up", "up", &id)
	app.DesiredConfig = model.JSON(`{"target":"{{ .up.address }}"}`)
	upstream.InputConfig = model.JSON(`{"address":"applied"}`)
	upstream.DesiredConfig = model.JSON(`{"address":"{{ .app.address }}"}`)
	store := newMockComponentStore()
	store.addInstance(app)
	store.addInstance(upstream)
	svc := NewService(WithComponentStore(sequentialEnvironmentComponentStore{store, []*model.ComponentInstance{upstream, app}}))

	steps, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep(app.ComponentID, ""), sequentialStep(upstream.ComponentID, "check"),
	}, nil)

	require.NoError(t, err)
	render := steps[0].Params["render_data"].(map[string]any)
	assert.Equal(t, "applied", render["up"].(map[string]any)["address"])
	assert.Empty(t, steps[0].Params["render_dependencies"])
}

func TestSequentialPlan_ExpandsPinnedInputAndLatestDraftBeforeFreezing(t *testing.T) {
	svc, store := newConfigSetTaskService(t)
	inst := sequentialInstance("cmp-app", "app", nil)
	inst.SpaceID = "sp"
	inst.InputConfig = model.JSON(`{"script":"{{ configSetFile \"game/start.sh\" }}"}`)
	inst.DesiredConfig = model.JSON(`{"script":"{{ configSetFile \"game/start.sh\" }}"}`)
	inst.ConfigSetRefs = model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}}
	store.addInstance(inst)

	steps, err := svc.resolveSequentialPlan(context.Background(), []*pb.TaskStepSpec{
		sequentialStep(inst.ComponentID, "stop"), sequentialStep(inst.ComponentID, ""), sequentialStep(inst.ComponentID, "start"),
	}, nil)

	require.NoError(t, err)
	checkSequentialSteps(t, steps, []string{"app#op#01#stop", "app", "app#op#03#start"})
	assert.Equal(t, "echo v1", steps[0].Params["config"].(map[string]any)["script"])
	assert.Equal(t, "echo v2", steps[2].Params["config"].(map[string]any)["script"])
}

func TestCreateTask_OnlySequentialOrderingRestrictsPublishOrder(t *testing.T) {
	store := newMockComponentStore()
	envs, env := taskTestEnvironment(t, "s1", "env-ordered")
	a, b := sequentialInstance("a", "a", &env.ID), sequentialInstance("b", "b", &env.ID)
	b.Dependencies = model.JSON(`[{"component_id":"a"}]`)
	store.addInstance(a)
	store.addInstance(b)
	svc := NewService(WithComponentStore(store), WithEnvironmentStore(envs))
	req := &pb.CreateTaskRequest{Name: "deploy", Steps: []*pb.TaskStepSpec{sequentialStep("b", ""), sequentialStep("a", "")}}

	legacy, err := svc.CreateTask(context.Background(), req)
	require.NoError(t, err)
	require.NotEmpty(t, legacy.GetTask().GetTaskId())

	req.Ordering = pb.TaskOrdering_TASK_ORDERING_SEQUENTIAL
	_, err = svc.CreateTask(context.Background(), req)
	require.ErrorContains(t, err, "组件 a 必须先于依赖它的组件 b 部署")
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	req.Steps[0], req.Steps[1] = req.Steps[1], req.Steps[0]
	ordered, err := svc.CreateTask(context.Background(), req)
	require.NoError(t, err)
	require.NotEmpty(t, ordered.GetTask().GetTaskId())
}
