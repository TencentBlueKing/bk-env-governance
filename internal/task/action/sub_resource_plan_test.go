package action

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// testPluginClient 把展开请求与生命周期操作都路由到测试插件，验证「展开 → 比对 → 执行 → 写回」完整链路。
type testPluginClient struct {
	impl     *testplugin.Plugin
	requests []*plugin.ExecuteComponentRequest
}

func (c *testPluginClient) ExecuteComponent(
	ctx context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	c.requests = append(c.requests, req)
	config := req.Config.AsMap()
	if req.Action == plugin.ActionExpandSubResources {
		expandReq, err := plugin.ExpandRequestFromConfig(config)
		if err != nil {
			return nil, err
		}
		result, err := c.impl.ExpandSubResources(ctx, expandReq)
		if err != nil {
			return nil, err
		}
		output, err := plugin.ExpandResultToOutput(result)
		if err != nil {
			return nil, err
		}
		out, err := structpb.NewStruct(output)
		if err != nil {
			return nil, err
		}
		return &plugin.ExecuteComponentResponse{Success: true, Output: out}, nil
	}
	out, err := c.impl.Execute(config)
	if err != nil {
		return nil, err
	}
	return &plugin.ExecuteComponentResponse{Success: true, ComponentReady: true, Output: out}, nil
}

type planFixture struct {
	action    *ComponentInstanceAction
	instStore *mockActionComponentStore
	subStore  componentstore.ComponentSubResourceStore
	client    *testPluginClient
}

func newPlanFixture(t *testing.T, desired map[string]any, applied map[string]any) *planFixture {
	t.Helper()
	db := testutil.SetupTestDB(t, &storemodel.ComponentSubResource{}, &storemodel.ComponentTemplate{})
	tplStore := componentstore.NewMySQLComponentTemplateStore(db)
	tpl := testplugin.Template()
	require.NoError(t, tplStore.Create(context.Background(), tpl))

	inst := &storemodel.ComponentInstance{
		ComponentID: "cmp-demo", Name: "clb_main", ComponentType: testplugin.ComponentType,
		TemplateID: tpl.TemplateID, InstanceType: storemodel.InstanceTypeManaged,
		HasPendingChanges: true, PendingChangeType: storemodel.PendingChangeTypeAdd,
	}
	inst.DesiredConfig = mustMarshal(t, desired)
	if applied != nil {
		inst.InputConfig = mustMarshal(t, applied)
		inst.PendingChangeType = storemodel.PendingChangeTypeConfigUpdate
	}
	instStore := newMockActionComponentStore()
	instStore.addInstance(inst)

	client := &testPluginClient{impl: &testplugin.Plugin{}}
	subStore := componentstore.NewMySQLComponentSubResourceStore(db)
	action := &ComponentInstanceAction{
		pluginClient: client, componentStore: instStore,
		subPollInterval: time.Millisecond, subPollTimeout: 20 * time.Millisecond,
	}
	action.WithSubResourceStore(subStore).WithTemplateStore(tplStore)
	return &planFixture{action: action, instStore: instStore, subStore: subStore, client: client}
}

func mustMarshal(t *testing.T, v any) storemodel.JSON {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return data
}

func demoConfig(backends ...string) map[string]any {
	list := make([]any, 0, len(backends))
	for _, b := range backends {
		list = append(list, map[string]any{"cloud_inst_id": b})
	}
	return map[string]any{
		"region": "ap-guangzhou",
		"policies": map[string]any{
			"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}},
			"rules": []any{map[string]any{
				"listener": "HTTP-80", "backends": list, "backend_port": float64(8080),
			}},
		},
	}
}

func demoParams(action string, config map[string]any) *ComponentInstanceParams {
	cloned := make(map[string]any, len(config))
	for k, v := range config {
		cloned[k] = v
	}
	return &ComponentInstanceParams{
		InstanceID: "inst-demo", ComponentID: "cmp-demo", ComponentRef: "clb_main",
		ComponentType: testplugin.ComponentType, Action: action, PluginService: "platform-plugin",
		Config: cloned,
	}
}

func TestComponentInstanceAction_PlanSubResources_FullChain(t *testing.T) {
	cfg := demoConfig("ins-a", "ins-b")
	f := newPlanFixture(t, cfg, nil)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := demoParams(ActionCreate, cfg)

	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	// 第一次调用为展开，第二次为 create，且 create 收到 _platform 而非原始 policies
	require.Len(t, f.client.requests, 2)
	assert.Equal(t, plugin.ActionExpandSubResources, f.client.requests[0].Action)
	createConfig := f.client.requests[1].Config.AsMap()
	assert.NotContains(t, createConfig, "policies")
	pc, err := plugin.PlatformContextFromConfig(createConfig)
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpCreate, pc.BaseOp)
	require.Len(t, pc.SubPlan, 4)

	rows, err := f.subStore.ListByParent(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Len(t, rows, 4)

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.False(t, inst.HasPendingChanges)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)

	// 第二次发布：后端由 ins-a/ins-b 变为 ins-b/ins-c，计划仅删除 ins-a、创建 ins-c，本体无变化
	next := demoConfig("ins-b", "ins-c")
	inst.DesiredConfig = mustMarshal(t, next)
	inst.HasPendingChanges = true
	inst.PendingChangeType = storemodel.PendingChangeTypeConfigUpdate
	require.NoError(t, f.instStore.Update(context.Background(), inst))
	f.client.requests = nil

	params = demoParams(ActionUpdate, next)
	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	pc, err = plugin.PlatformContextFromConfig(f.client.requests[1].Config.AsMap())
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpNone, pc.BaseOp)
	require.Len(t, pc.SubPlan, 2)
	assert.Equal(t, plugin.SubOpDelete, pc.SubPlan[0].Op)
	assert.Equal(t, "HTTP-80/default/ins-a:8080", pc.SubPlan[0].SlotKey)
	assert.Equal(t, plugin.SubOpCreate, pc.SubPlan[1].Op)
	assert.Equal(t, "HTTP-80/default/ins-c:8080", pc.SubPlan[1].SlotKey)

	gone, err := f.subStore.GetBySlot(context.Background(), "cmp-demo", "rs", "HTTP-80/default/ins-a:8080")
	require.NoError(t, err)
	assert.Nil(t, gone)
}

func TestComponentInstanceAction_PlanSubResources_PartialFailureBlocks(t *testing.T) {
	cfg := demoConfig("ins-a")
	f := newPlanFixture(t, cfg, nil)
	f.client.impl.FailSlots = map[string]bool{"HTTP-80/default/ins-a:8080": true}
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, demoParams(ActionCreate, cfg))
	require.Error(t, err)

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.Empty(t, inst.InputConfig)
	row, err := f.subStore.GetBySlot(context.Background(), "cmp-demo", "listener", "HTTP-80")
	require.NoError(t, err)
	require.NotNil(t, row)
	assert.Equal(t, storemodel.SubResourceStatusRunning, row.Status)
}

func TestComponentInstanceAction_PlanSubResources_InvalidExpansionFails(t *testing.T) {
	cfg := demoConfig("ins-a", "ins-a")
	f := newPlanFixture(t, cfg, nil)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, demoParams(ActionCreate, cfg))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "子资源规划失败")
	// 规划失败时不调用生命周期操作
	require.Len(t, f.client.requests, 1)
}

// 上游应用换机后，无草稿变化的 CLB 以本次端点重新展开：有差异时执行 update（BaseOp=none），无差异时跳过插件调用。
func TestComponentInstanceAction_ReplanUnchangedComponent(t *testing.T) {
	cfg := demoConfig("ins-a")
	f := newPlanFixture(t, cfg, nil)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := demoParams(ActionCreate, cfg)
	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	require.False(t, inst.HasPendingChanges)

	// 端点未变：只调用展开，不调用生命周期操作
	f.client.requests = nil
	unchanged := demoParams(ActionGet, demoConfig("ins-a"))
	require.NoError(t, f.action.Run(ctx, unchanged))
	require.Len(t, f.client.requests, 1)
	assert.Equal(t, plugin.ActionExpandSubResources, f.client.requests[0].Action)

	// 端点变化：转为 update 执行子资源计划
	f.client.requests = nil
	refreshed := demoParams(ActionGet, demoConfig("ins-b"))
	require.NoError(t, f.action.Run(ctx, refreshed))
	require.NoError(t, f.action.RunAfter(ctx, refreshed))
	require.Len(t, f.client.requests, 2)
	assert.Equal(t, ActionUpdate, f.client.requests[1].Action)
	pc, err := plugin.PlatformContextFromConfig(f.client.requests[1].Config.AsMap())
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpNone, pc.BaseOp)
	require.Len(t, pc.SubPlan, 2)

	row, err := f.subStore.GetBySlot(context.Background(), "cmp-demo", "rs", "HTTP-80/default/ins-b:8080")
	require.NoError(t, err)
	require.NotNil(t, row)
	inst, err = f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
}
