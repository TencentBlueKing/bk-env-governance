package task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func appHostSpec() *taskservice.StepSpec {
	return &taskservice.StepSpec{
		StepKey: "app_svr", ActionType: taskservice.ActionTypeComponentInstance, Action: pluginActionCreate,
		Target:       &taskservice.StepTarget{ResourceID: "cmp-app", PluginService: "platform-plugin"},
		Params:       map[string]any{"config": map[string]any{"version": "1.0"}, "render_dependencies": []string{"cvm_group"}},
		Dependencies: []string{"cvm_group"},
	}
}

func TestExpandReleaseSteps_Chain(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-app", Name: "app_svr", ComponentType: testapp.ComponentType}
	host := appHostSpec()
	before := &taskservice.StepSpec{StepKey: "create#before#notify"}
	expanded, err := expandReleaseSteps(context.Background(), nil, inst, testapp.Template(), pluginActionCreate, host,
		[]*taskservice.StepSpec{before, host})
	require.NoError(t, err)

	var keys []string
	for _, s := range expanded {
		keys = append(keys, s.StepKey)
	}
	assert.Equal(t, []string{
		"create#before#notify",
		"app_svr#release#render", "app_svr#release#job_push", "app_svr#release#run_flow",
		"app_svr",
	}, keys)

	// 依次串行：第一个发布步骤沿用宿主原依赖，宿主等待最后一个发布步骤
	assert.Equal(t, []string{"cvm_group"}, expanded[1].Dependencies)
	assert.Equal(t, []string{"app_svr#release#render"}, expanded[2].Dependencies)
	assert.Equal(t, []string{"app_svr#release#job_push"}, expanded[3].Dependencies)
	assert.Equal(t, []string{"app_svr#release#run_flow"}, host.Dependencies)

	assert.Equal(t, "job_push", expanded[2].Params["release_step"])
	assert.Equal(t, []string{"cvm_group"}, expanded[2].Params["render_dependencies"])
	assert.Equal(t, resourceTypeReleaseStep, expanded[2].Target.ResourceType)
	assert.Len(t, host.Params["release_steps"], 3)
}

func TestExpandReleaseSteps_SkipCases(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-app", Name: "app_svr"}

	host := appHostSpec()
	out, err := expandReleaseSteps(context.Background(), nil, inst, testapp.Template(), pluginActionDelete, host, []*taskservice.StepSpec{host})
	require.NoError(t, err)
	assert.Len(t, out, 1)

	host = appHostSpec()
	host.Params["noop"] = true
	out, err = expandReleaseSteps(context.Background(), nil, inst, testapp.Template(), pluginActionUpdate, host, []*taskservice.StepSpec{host})
	require.NoError(t, err)
	assert.Len(t, out, 1)

	host = appHostSpec()
	out, err = expandReleaseSteps(context.Background(), nil, inst, &model.ComponentTemplate{}, pluginActionCreate, host, []*taskservice.StepSpec{host})
	require.NoError(t, err)
	assert.Len(t, out, 1)
	assert.Nil(t, host.Params["release_steps"])
}

// fakePlanner 按操作返回预置的发布步骤，并记录插件调用参数。
type fakePlanner struct {
	steps  map[string][]plugin.ReleaseStepPlan
	err    error
	target plugin.ApplicationTarget
	action string
	config map[string]any
}

func (f *fakePlanner) PlanReleaseSteps(
	_ context.Context, target plugin.ApplicationTarget, action string, config map[string]any,
) ([]plugin.ReleaseStepPlan, error) {
	f.target, f.action, f.config = target, action, config
	return f.steps[action], f.err
}

func dynamicAppTemplate() *model.ComponentTemplate {
	return &model.ComponentTemplate{
		TemplateID: "tpl-dyn-app", ComponentType: "dyn-app", Layer: "application",
		Application: model.JSON(`{"flow":"binary","carrierTypes":["cvm"],` +
			`"endpointKind":"instances","dynamicReleaseSteps":true}`),
	}
}

func dynamicHostSpec(action string) *taskservice.StepSpec {
	return &taskservice.StepSpec{
		StepKey: "game_svr", ActionType: taskservice.ActionTypeComponentInstance, Action: action,
		Target: &taskservice.StepTarget{
			ResourceID: "cmp-game", PluginService: "platform-plugin", ProviderType: "system", InstanceType: "managed",
		},
		Params: map[string]any{
			"config":              map[string]any{"package": map[string]any{"version": "{{ .vars.v }}"}},
			"render_dependencies": []string{"cvm_group"},
		},
		Dependencies: []string{"cvm_group"},
	}
}

func stepKeys(specs []*taskservice.StepSpec) []string {
	keys := make([]string, 0, len(specs))
	for _, s := range specs {
		keys = append(keys, s.StepKey)
	}
	return keys
}

func newFakePlanner() *fakePlanner {
	return &fakePlanner{steps: map[string][]plugin.ReleaseStepPlan{
		pluginActionCreate: {
			{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "push_config", TimeoutSeconds: 600},
			{Name: "deploy", TimeoutSeconds: 180}, {Name: "start"},
		},
		pluginActionDelete: {{Name: "stop", TimeoutSeconds: 660}, {Name: "cleanup", TimeoutSeconds: 600}},
	}}
}

// TestExpandReleaseSteps_DynamicCreate 动态应用的步骤由插件规划：平台按插件返回的顺序与超时展开，不解析应用配置。
func TestExpandReleaseSteps_DynamicCreate(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-game", Name: "game_svr", ComponentType: "dyn-app"}
	host := dynamicHostSpec(pluginActionCreate)
	before := &taskservice.StepSpec{StepKey: "create#before#notify"}
	after := &taskservice.StepSpec{StepKey: "create#after#notify", Dependencies: []string{"game_svr"}}
	planner := newFakePlanner()
	expanded, err := expandReleaseSteps(context.Background(), planner, inst, dynamicAppTemplate(), pluginActionCreate,
		host, []*taskservice.StepSpec{before, host, after})
	require.NoError(t, err)

	assert.Equal(t, plugin.ApplicationTarget{
		PluginService: "platform-plugin", Provider: "system", ComponentType: "dyn-app", ComponentID: "cmp-game",
		InstanceType: "managed", Timeout: releasePlanTimeoutSeconds,
	}, planner.target, "按宿主步骤的插件路由调用规划")
	assert.Equal(t, pluginActionCreate, planner.action)
	assert.Equal(t, host.Params["config"], planner.config, "规划使用本次部署配置原文")

	assert.Equal(t, []string{
		"create#before#notify",
		"game_svr#release#prepare_package", "game_svr#release#push_config",
		"game_svr#release#deploy", "game_svr#release#start",
		"game_svr", "create#after#notify",
	}, stepKeys(expanded))
	assert.Equal(t, []string{"cvm_group"}, expanded[1].Dependencies)
	assert.Equal(t, []string{"game_svr#release#prepare_package"}, expanded[2].Dependencies)
	assert.Equal(t, []string{"game_svr#release#start"}, host.Dependencies)

	timeouts := make([]int32, 0, 4)
	for _, s := range expanded[1:5] {
		timeouts = append(timeouts, s.Timeout)
		assert.Equal(t, pluginActionCreate, s.Action)
	}
	assert.Equal(t, []int32{1800, 600, 180, defaultReleaseStepTimeout}, timeouts, "插件未给超时时取默认值")
	assert.Equal(t, "game_svr-release-prepare_package", expanded[1].Name)
	assert.Len(t, host.Params["release_steps"], 4)
}

func TestExpandReleaseSteps_DynamicNoSteps(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-game", Name: "game_svr"}
	host := dynamicHostSpec(pluginActionUpdate)
	expanded, err := expandReleaseSteps(context.Background(), newFakePlanner(), inst, dynamicAppTemplate(),
		pluginActionUpdate, host, []*taskservice.StepSpec{host})
	require.NoError(t, err)
	assert.Equal(t, []string{"game_svr"}, stepKeys(expanded), "插件未规划步骤时不展开")
}

func TestExpandReleaseSteps_DynamicDelete(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-game", Name: "game_svr"}
	host := dynamicHostSpec(pluginActionDelete)
	host.Dependencies = []string{"delete#before#notify"}
	before := &taskservice.StepSpec{StepKey: "delete#before#notify"}
	after := &taskservice.StepSpec{StepKey: "delete#after#notify", Dependencies: []string{"game_svr"}}
	expanded, err := expandReleaseSteps(context.Background(), newFakePlanner(), inst, dynamicAppTemplate(),
		pluginActionDelete, host, []*taskservice.StepSpec{before, host, after})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"delete#before#notify", "game_svr#release#stop", "game_svr#release#cleanup", "game_svr", "delete#after#notify",
	}, stepKeys(expanded))
	assert.Equal(t, []string{"delete#before#notify"}, expanded[1].Dependencies)
	assert.Equal(t, []string{"game_svr#release#cleanup"}, host.Dependencies)
	assert.Equal(t, pluginActionDelete, expanded[1].Action)
	assert.Equal(t, int32(660), expanded[1].Timeout)

	// 宿主步骤继续走插件 Delete 与行清理，不汇总发布步骤产物
	assert.Nil(t, host.Params["release_steps"])
	assert.Len(t, expanded[1].Params["release_steps"], 2)
}

func TestExpandReleaseSteps_DynamicPlanFailure(t *testing.T) {
	inst := &model.ComponentInstance{ComponentID: "cmp-game", Name: "game_svr"}
	host := dynamicHostSpec(pluginActionCreate)
	planner := &fakePlanner{err: &plugin.ConfigInvalidError{Message: "deploy.sequences.create 引用的脚本 \"missing\" 未定义"}}
	_, err := expandReleaseSteps(context.Background(), planner, inst, dynamicAppTemplate(), pluginActionCreate,
		host, []*taskservice.StepSpec{host})
	assert.ErrorContains(t, err, "未定义")
	assert.ErrorContains(t, err, "cmp-game")

	_, err = expandReleaseSteps(context.Background(), nil, inst, dynamicAppTemplate(), pluginActionCreate,
		host, []*taskservice.StepSpec{host})
	assert.ErrorContains(t, err, "未配置插件客户端")
}
