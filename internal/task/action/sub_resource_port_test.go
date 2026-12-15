package action

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

func dynamicListenerConfig(minPort, maxPort int) map[string]any {
	return map[string]any{
		"region": "ap-guangzhou",
		"policies": map[string]any{
			"listeners": []any{map[string]any{
				"name": "dirsvr", "protocol": "TCP",
				"port_range": map[string]any{"min": float64(minPort), "max": float64(maxPort)},
			}},
		},
	}
}

func intRef(v int) *int { return &v }

func (f *planFixture) seedOtherOwnerPort(t *testing.T, slot string, port int) {
	t.Helper()
	require.NoError(t, f.subStore.Create(context.Background(), &storemodel.ComponentSubResource{
		ParentComponentID: "cmp-demo", OwnerComponentID: "cmp-other", SubType: "listener", SlotKey: slot,
		PolicyKey: slot, Spec: storemodel.JSON(`{"protocol":"TCP"}`), Status: storemodel.SubResourceStatusRunning,
		AllocValue: intRef(port), AllocPool: "port/tcp",
	}))
}

func lifecyclePlan(t *testing.T, client *testPluginClient) []plugin.SubOp {
	t.Helper()
	require.NotEmpty(t, client.requests)
	pc, err := plugin.PlatformContextFromConfig(client.requests[len(client.requests)-1].Config.AsMap())
	require.NoError(t, err)
	require.NotNil(t, pc)
	return pc.SubPlan
}

func TestComponentInstanceAction_ReservesDynamicPortBeforePlugin(t *testing.T) {
	cfg := dynamicListenerConfig(10000, 10010)
	f := newPlanFixture(t, cfg, nil)
	f.seedOtherOwnerPort(t, "cmp-other/dirsvr", 10000)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := demoParams(ActionCreate, cfg)

	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	plan := lifecyclePlan(t, f.client)
	require.Len(t, plan, 1)
	assert.Equal(t, 10001, plan[0].AllocValue, "插件收到平台预占的端口，避开其他归属组件已占用的端口")

	row, err := f.subStore.GetBySlot(context.Background(), "cmp-demo", "listener", "dirsvr")
	require.NoError(t, err)
	require.NotNil(t, row)
	assert.Equal(t, "cmp-demo", row.OwnerComponentID)
	assert.Equal(t, "port/tcp", row.AllocPool)
	require.NotNil(t, row.AllocValue)
	assert.Equal(t, 10001, *row.AllocValue)
	assert.Equal(t, storemodel.SubResourceStatusRunning, row.Status)

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	output := decodeJSONMap(t, inst.OutputValues)
	policies, _ := output["policies"].(map[string]any)
	state, _ := policies["dirsvr"].(map[string]any)
	outputs, _ := state["outputs"].(map[string]any)
	assert.Equal(t, float64(10001), outputs["port"], "分配的端口作为策略输出供下游引用")
}

func TestComponentInstanceAction_AllocRangeExhaustedSkipsPlugin(t *testing.T) {
	cfg := dynamicListenerConfig(10000, 10000)
	f := newPlanFixture(t, cfg, nil)
	f.seedOtherOwnerPort(t, "cmp-other/dirsvr", 10000)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, demoParams(ActionCreate, cfg))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ALLOC_RANGE_EXHAUSTED")
	require.Len(t, f.client.requests, 1, "端口预占失败时不调用生命周期操作")

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

func TestComponentInstanceAction_FailedCreateReleasesReservedPort(t *testing.T) {
	cfg := dynamicListenerConfig(10000, 10010)
	f := newPlanFixture(t, cfg, nil)
	f.client.impl.FailSlots = map[string]bool{"dirsvr": true}
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.Error(t, f.action.Run(ctx, demoParams(ActionCreate, cfg)))

	row, err := f.subStore.GetBySlot(context.Background(), "cmp-demo", "listener", "dirsvr")
	require.NoError(t, err)
	assert.Nil(t, row, "云端明确失败时删除预占记录、释放端口")
}

func TestComponentInstanceAction_DeleteClearsOnlyOwnRows(t *testing.T) {
	cfg := dynamicListenerConfig(10000, 10010)
	f := newPlanFixture(t, cfg, nil)
	f.seedOtherOwnerPort(t, "cmp-other/dirsvr", 10005)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := demoParams(ActionCreate, cfg)
	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	inst.HasPendingChanges, inst.PendingChangeType = true, storemodel.PendingChangeTypeRemove
	require.NoError(t, f.instStore.Update(context.Background(), inst))
	f.client.requests = nil
	require.NoError(t, f.action.Run(ctx, demoParams(ActionDelete, cfg)))

	plan := lifecyclePlan(t, f.client)
	require.Len(t, plan, 1)
	assert.Equal(t, plugin.SubOpDelete, plan[0].Op)
	assert.Equal(t, 10000, plan[0].AllocValue, "删除时沿用已记录的端口定位云上资源")

	rows, err := f.subStore.ListByParent(context.Background(), "cmp-demo")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "cmp-other", rows[0].OwnerComponentID)
}
