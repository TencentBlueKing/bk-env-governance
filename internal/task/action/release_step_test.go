package action

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// appPluginClient 把 _release_step 路由到示例应用。
type appPluginClient struct {
	app *testapp.App
}

func (c *appPluginClient) ExecuteComponent(
	ctx context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	if req.Action != plugin.ActionReleaseStep {
		return &plugin.ExecuteComponentResponse{Success: false, ErrorMessage: "unexpected action " + req.Action}, nil
	}
	step, config, err := plugin.ReleaseStepFromConfig(req.Config.AsMap())
	if err != nil {
		return nil, err
	}
	out, err := c.app.ExecuteReleaseStep(ctx, step, config)
	if err != nil {
		return &plugin.ExecuteComponentResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	s, err := structpb.NewStruct(out)
	if err != nil {
		return nil, err
	}
	return &plugin.ExecuteComponentResponse{Success: true, Output: s}, nil
}

type appFixture struct {
	action    *ComponentInstanceAction
	instStore *mockActionComponentStore
	app       *testapp.App
}

func newAppFixture(t *testing.T) *appFixture {
	t.Helper()
	db := testutil.SetupTestDB(t, &storemodel.ComponentTemplate{})
	tplStore := componentstore.NewMySQLComponentTemplateStore(db)
	require.NoError(t, tplStore.Create(context.Background(), testapp.Template()))

	instStore := newMockActionComponentStore()
	instStore.addInstance(&storemodel.ComponentInstance{
		ComponentID: "cmp-app", Name: "app_svr", TemplateID: "tpl-demo-app", ComponentType: testapp.ComponentType,
		DesiredConfig:     storemodel.JSON(`{"carrier":{"type":"cvm","name":"cvm_group"},"version":"1.2.0"}`),
		HasPendingChanges: true, PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status: storemodel.StatusUndeployed,
	})
	app := &testapp.App{}
	action := &ComponentInstanceAction{pluginClient: &appPluginClient{app: app}, componentStore: instStore}
	action.WithTemplateStore(tplStore)
	return &appFixture{action: action, instStore: instStore, app: app}
}

var appStepKeys = []string{"app_svr#release#render", "app_svr#release#job_push", "app_svr#release#run_flow"}

func appConfig() map[string]any {
	return map[string]any{
		"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
		"version": "1.2.0",
		"hosts":   []any{map[string]any{"ip": "10.0.0.1", "cloud_id": "ins-a"}},
	}
}

func releaseParams(index int) *ComponentInstanceParams {
	return &ComponentInstanceParams{
		InstanceID: appStepKeys[index], ComponentRef: appStepKeys[index], ComponentID: "cmp-app",
		ComponentType: testapp.ComponentType, Action: ActionCreate, PluginService: "platform-plugin",
		Config: appConfig(), ReleaseStep: testapp.Steps[index], ReleaseSteps: appStepKeys,
	}
}

func hostParams() *ComponentInstanceParams {
	return &ComponentInstanceParams{
		InstanceID: "app_svr", ComponentRef: "app_svr", ComponentID: "cmp-app",
		ComponentType: testapp.ComponentType, Action: ActionCreate, PluginService: "platform-plugin",
		Config: appConfig(), ReleaseSteps: appStepKeys,
	}
}

func TestApplicationRelease_AllStepsExportEndpoints(t *testing.T) {
	// AC-003：示例应用发布成功后输出含约定结构的 instances[]
	f := newAppFixture(t)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	for i := range appStepKeys {
		p := releaseParams(i)
		require.NoError(t, f.action.Run(ctx, p))
		require.NoError(t, f.action.RunAfter(ctx, p))
	}
	host := hostParams()
	require.NoError(t, f.action.Run(ctx, host))
	require.NoError(t, f.action.RunAfter(ctx, host))

	assert.Equal(t, testapp.Steps, f.app.Executed)
	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-app")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
	assert.False(t, inst.HasPendingChanges)
	output := decodeJSONMap(t, inst.OutputValues)
	instances, ok := output["instances"].([]any)
	require.True(t, ok)
	require.Len(t, instances, 1)
	entry := instances[0].(map[string]any)
	assert.Equal(t, "10.0.0.1", entry["ip"])
	assert.Equal(t, "1.2.0", entry["version"])
	assert.Equal(t, "job-1", output["job_instance_id"])
	// 平台根据 instances[] 写入 instance_ids
	assert.Equal(t, entry["cloud_inst_id"], output["instance_ids"])
}

func TestApplicationRelease_StepFailureFailsApplication(t *testing.T) {
	// AC-004：第 2 步失败 → 第 1 步成功、第 2 步失败，应用失败；任务引擎按依赖不再调度第 3 步与宿主步骤
	f := newAppFixture(t)
	f.app.FailStep = "job_push"
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, f.action.Run(ctx, releaseParams(0)))
	err := f.action.Run(ctx, releaseParams(1))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "发布步骤 job_push 失败")

	assert.Equal(t, []string{"render", "job_push"}, f.app.Executed)
	inst, getErr := f.instStore.GetByComponentID(context.Background(), "cmp-app")
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.True(t, inst.HasPendingChanges)
	assert.Empty(t, inst.InputConfig)
}

func TestApplicationRelease_InvalidEndpointsFail(t *testing.T) {
	f := newAppFixture(t)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	for i := range appStepKeys {
		p := releaseParams(i)
		p.Config["hosts"] = []any{map[string]any{"cloud_id": "ins-a"}}
		require.NoError(t, f.action.Run(ctx, p))
	}
	err := f.action.Run(ctx, hostParams())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "运行端点校验失败")
	inst, getErr := f.instStore.GetByComponentID(context.Background(), "cmp-app")
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

func TestApplicationRelease_NoPendingChangesSkipsSteps(t *testing.T) {
	f := newAppFixture(t)
	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-app")
	require.NoError(t, err)
	inst.HasPendingChanges = false
	inst.Status = storemodel.StatusRunning
	inst.OutputValues = storemodel.JSON(`{"instances":[{"ip":"10.0.0.9"}],"instance_ids":""}`)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	for i := range appStepKeys {
		require.NoError(t, f.action.Run(ctx, releaseParams(i)))
	}
	require.NoError(t, f.action.Run(ctx, hostParams()))

	assert.Empty(t, f.app.Executed)
	inst, err = f.instStore.GetByComponentID(context.Background(), "cmp-app")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
}
