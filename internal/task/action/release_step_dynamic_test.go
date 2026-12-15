package action

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// recordingPluginClient 记录发布步骤收到的上下文与配置。
type recordingPluginClient struct {
	steps    []*plugin.ReleaseStepContext
	configs  []map[string]any
	contexts []map[string]string
	output   map[string]any
}

func (c *recordingPluginClient) ExecuteComponent(
	_ context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	step, config, err := plugin.ReleaseStepFromConfig(req.Config.AsMap())
	if err != nil {
		return nil, err
	}
	c.steps = append(c.steps, step)
	c.configs = append(c.configs, config)
	c.contexts = append(c.contexts, req.Context)
	out, _ := structpb.NewStruct(c.output)
	return &plugin.ExecuteComponentResponse{Success: true, Output: out}, nil
}

const binaryTemplateID = "tpl-binary-app"

type dynamicFixture struct {
	action    *ComponentInstanceAction
	instStore *mockActionComponentStore
	client    *recordingPluginClient
}

func newDynamicFixture(t *testing.T) *dynamicFixture {
	t.Helper()
	db := testutil.SetupTestDB(t, &storemodel.ComponentTemplate{})
	tplStore := componentstore.NewMySQLComponentTemplateStore(db)
	require.NoError(t, tplStore.Create(context.Background(), &storemodel.ComponentTemplate{
		TemplateID: binaryTemplateID, Name: "binary-app", Version: "v1", ComponentType: "binary-app",
		Layer: "application",
		Application: storemodel.JSON(`{"flow":"binary","carrierTypes":["cvm","sandbox"],` +
			`"endpointKind":"instances","dynamicReleaseSteps":true}`),
	}))
	envID := uint64(7)
	instStore := newMockActionComponentStore()
	instStore.addInstance(&storemodel.ComponentInstance{
		ComponentID: "cmp-game", Name: "game_svr", TemplateID: binaryTemplateID, ComponentType: "binary-app",
		EnvironmentID: &envID, HasPendingChanges: true, PendingChangeType: storemodel.PendingChangeTypeAdd,
		Status: storemodel.StatusUndeployed,
	})
	client := &recordingPluginClient{output: map[string]any{"ok": true}}
	action := &ComponentInstanceAction{pluginClient: client, componentStore: instStore}
	action.WithTemplateStore(tplStore)
	return &dynamicFixture{action: action, instStore: instStore, client: client}
}

var dynamicStepKeys = []string{"game_svr#release#prepare_package", "game_svr#release#push_config"}

func dynamicParams(action string, index int) *ComponentInstanceParams {
	return &ComponentInstanceParams{
		InstanceID: dynamicStepKeys[index], ComponentRef: dynamicStepKeys[index], ComponentID: "cmp-game",
		ComponentType: "binary-app", Action: action, PluginService: "platform-plugin",
		Config: map[string]any{
			"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
			"package": map[string]any{"source": "cfs", "version": "1.0.0"},
		},
		ReleaseStep: releaseStepName(dynamicStepKeys[index]), ReleaseSteps: dynamicStepKeys,
	}
}

func carrierOutput(ip string) map[string]any {
	return map[string]any{
		"bk_biz_id": float64(100148),
		"hosts": []any{map[string]any{
			"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": ip, "cloud_inst_id": "ins-a", "asset_id": "x",
		}},
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func carrierHostIP(t *testing.T, config map[string]any) string {
	t.Helper()
	carrier, ok := config[plugin.ConfigKeyCarrier].(map[string]any)
	require.True(t, ok, "缺少 _carrier")
	hosts := carrier["hosts"].([]any)
	require.Len(t, hosts, 1)
	return hosts[0].(map[string]any)["ip"].(string)
}

func TestDynamicReleaseStep_CarrierFromShareData(t *testing.T) {
	f := newDynamicFixture(t)
	ctx := createMockExecuteContext(t, "wf-9", "task-9")
	require.NoError(t, ctx.ShareData().Set(context.Background(), "cvm_group", mustJSON(t, carrierOutput("10.0.0.1"))))
	p := dynamicParams(ActionCreate, 0)
	p.RenderData = map[string]any{"cvm_group": carrierOutput("10.0.0.2")}

	require.NoError(t, f.action.Run(ctx, p))
	require.Len(t, f.client.configs, 1)
	assert.Equal(t, "10.0.0.1", carrierHostIP(t, f.client.configs[0]), "同任务上游产出优先")
	carrier := f.client.configs[0][plugin.ConfigKeyCarrier].(map[string]any)
	assert.Equal(t, "cvm", carrier["type"])
	assert.Equal(t, "cvm_group", carrier["name"])
	assert.Equal(t, float64(100148), carrier["bk_biz_id"])
	assert.NotContains(t, carrier["hosts"].([]any)[0], "asset_id")
	assert.Equal(t, "wf-9", f.client.steps[0].TaskID)
	assert.Equal(t, dynamicStepKeys[0], f.client.steps[0].StepKey)
	assert.True(t, f.client.steps[0].LegacyJobNames, "历史任务继续使用原作业名")
	assert.Equal(t, "game_svr", f.client.contexts[0][ContextKeyComponentName])

	inst, _ := f.instStore.GetByComponentID(context.Background(), "cmp-game")
	assert.Equal(t, storemodel.StatusDeploying, inst.Status)
}

func TestDynamicReleaseStep_CarrierFromRenderData(t *testing.T) {
	f := newDynamicFixture(t)
	ctx := createMockExecuteContext(t, "wf-9", "task-9")
	p := dynamicParams(ActionUpdate, 1)
	p.ScopedExternalJobs = true
	p.RenderData = map[string]any{"cvm_group": carrierOutput("10.0.0.2")}

	require.NoError(t, f.action.Run(ctx, p))
	assert.Equal(t, "10.0.0.2", carrierHostIP(t, f.client.configs[0]))
	assert.Equal(t, dynamicStepKeys[1], f.client.steps[0].StepKey)
	assert.False(t, f.client.steps[0].LegacyJobNames)
}

func TestDynamicReleaseStep_CarrierFromStoreIncludingPendingDelete(t *testing.T) {
	f := newDynamicFixture(t)
	envID := uint64(7)
	f.instStore.addInstance(&storemodel.ComponentInstance{
		ComponentID: "cmp-cvm", Name: "cvm_group", ComponentType: "cvm", EnvironmentID: &envID,
		HasPendingChanges: true, PendingChangeType: storemodel.PendingChangeTypeRemove,
		OutputValues: storemodel.JSON(mustJSON(t, carrierOutput("10.0.0.3"))),
	})
	game, _ := f.instStore.GetByComponentID(context.Background(), "cmp-game")
	game.PendingChangeType = storemodel.PendingChangeTypeRemove
	game.OutputValues = storemodel.JSON(`{"package_version":"0.9.0"}`)
	ctx := createMockExecuteContext(t, "wf-9", "task-9")

	require.NoError(t, f.action.Run(ctx, dynamicParams(ActionDelete, 0)))
	config := f.client.configs[0]
	assert.Equal(t, "10.0.0.3", carrierHostIP(t, config))
	assert.Equal(t, map[string]any{"package_version": "0.9.0"}, config[plugin.ConfigKeyAppliedOutput])
	assert.Equal(t, ActionDelete, f.client.steps[0].Action)
}

func TestDynamicReleaseStep_CarrierMissing(t *testing.T) {
	// create / update：载体查不到时步骤失败，应用标记失败
	f := newDynamicFixture(t)
	ctx := createMockExecuteContext(t, "wf-9", "task-9")
	err := f.action.Run(ctx, dynamicParams(ActionCreate, 0))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cvm_group")
	assert.Empty(t, f.client.configs)
	inst, _ := f.instStore.GetByComponentID(context.Background(), "cmp-game")
	assert.Equal(t, storemodel.StatusFailed, inst.Status)

	// delete：注入 missing 由插件跳过主机操作
	f = newDynamicFixture(t)
	require.NoError(t, f.action.Run(ctx, dynamicParams(ActionDelete, 0)))
	assert.Equal(t, map[string]any{
		"type": "cvm", "name": "cvm_group", "hosts": []any{}, "missing": true,
	}, f.client.configs[0][plugin.ConfigKeyCarrier])
}

func TestDynamicReleaseStep_DeleteIgnoresNoPendingChanges(t *testing.T) {
	f := newDynamicFixture(t)
	game, _ := f.instStore.GetByComponentID(context.Background(), "cmp-game")
	game.HasPendingChanges = false
	game.Status = storemodel.StatusRunning
	ctx := createMockExecuteContext(t, "wf-9", "task-9")

	require.NoError(t, f.action.Run(ctx, dynamicParams(ActionDelete, 0)))
	require.Len(t, f.client.configs, 1, "删除总要执行")
	assert.Equal(t, storemodel.StatusRunning, game.Status, "删除不置 deploying")

	// create / update 仍按无待部署变更跳过
	require.NoError(t, f.action.Run(ctx, dynamicParams(ActionUpdate, 0)))
	assert.Len(t, f.client.configs, 1)
}

// deletePluginClient 删除动作返回不含运行端点的输出。
type deletePluginClient struct{ actions []string }

func (c *deletePluginClient) ExecuteComponent(
	_ context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	c.actions = append(c.actions, req.Action)
	out, _ := structpb.NewStruct(map[string]any{"deleted": true})
	return &plugin.ExecuteComponentResponse{Success: true, Output: out}, nil
}

func TestApplicationDeleteHostStep_SkipsEndpointValidation(t *testing.T) {
	// 删除时宿主步骤调用插件 delete，输出不含运行端点也不应判失败
	f := newDynamicFixture(t)
	client := &deletePluginClient{}
	f.action.pluginClient = client
	game, _ := f.instStore.GetByComponentID(context.Background(), "cmp-game")
	game.PendingChangeType = storemodel.PendingChangeTypeRemove
	game.OutputValues = storemodel.JSON(`{"instances":[{"ip":"10.0.0.1"}]}`)
	ctx := createMockExecuteContext(t, "wf-9", "task-9")
	p := dynamicParams(ActionDelete, 0)
	p.InstanceID, p.ComponentRef, p.ReleaseStep, p.ReleaseSteps = "game_svr", "game_svr", "", nil

	require.NoError(t, f.action.Run(ctx, p))
	assert.Equal(t, []string{ActionDelete}, client.actions)
	assert.NotEqual(t, storemodel.StatusFailed, game.Status)
}

func TestStaticReleaseStep_NoCarrierInjected(t *testing.T) {
	f := newAppFixture(t)
	client := &recordingPluginClient{output: map[string]any{}}
	f.action.pluginClient = client
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	require.NoError(t, f.action.Run(ctx, releaseParams(0)))
	require.Len(t, client.configs, 1)
	assert.NotContains(t, client.configs[0], plugin.ConfigKeyCarrier)
	assert.NotContains(t, client.configs[0], plugin.ConfigKeyAppliedOutput)
	assert.Equal(t, "wf-1", client.steps[0].TaskID)
}
