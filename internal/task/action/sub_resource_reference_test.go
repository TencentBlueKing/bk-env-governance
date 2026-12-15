package action

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

const referenceSourceID = "cmp-shared"

// newReferenceFixture 在测试插件链路上构造环境引用实例 cmp-demo，绑定空间级公共组件 cmp-shared。
func newReferenceFixture(t *testing.T, desired map[string]any) *planFixture {
	t.Helper()
	f := newPlanFixture(t, desired, nil)
	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	inst.InstanceType = storemodel.InstanceTypeReference
	inst.SourceComponentID = referenceSourceID
	require.NoError(t, f.instStore.Update(context.Background(), inst))
	f.instStore.addInstance(&storemodel.ComponentInstance{
		ComponentID: referenceSourceID, Name: "shared_clb", ComponentType: inst.ComponentType,
		TemplateID: inst.TemplateID, InstanceType: storemodel.InstanceTypeManaged, Status: storemodel.StatusRunning,
		InputConfig: mustMarshal(t, map[string]any{
			"region": "ap-shanghai", "bk_biz_id": float64(100),
			"policies": map[string]any{"listeners": []any{}},
		}),
		OutputValues: mustMarshal(t, map[string]any{
			"load_balancer_id": "lb-shared", "status": map[string]any{"ready": true},
			"policies": map[string]any{"listener/HTTP-443": map[string]any{"status": "effective"}},
		}),
	})
	return f
}

func referenceDesired() map[string]any {
	cfg := dynamicListenerConfig(10000, 10010)
	delete(cfg, "region")
	cfg["source_component"] = "shared_clb"
	return cfg
}

func TestComponentInstanceAction_ReferenceUsesSourceAsHostAndMergesSourceConfig(t *testing.T) {
	cfg := referenceDesired()
	f := newReferenceFixture(t, cfg)
	locker := &recordingLocker{}
	f.action.WithHostLocker(locker)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := demoParams(ActionCreate, cfg)

	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	assert.Equal(t, []string{"sub-resource-host/" + referenceSourceID}, locker.keys,
		"与空间级公共组件共用同一把宿主锁")

	expandReq, err := plugin.ExpandRequestFromConfig(f.client.requests[0].Config.AsMap())
	require.NoError(t, err)
	assert.Equal(t, "ap-shanghai", expandReq.BaseSpec["region"], "策略展开读取源组件的基础配置")
	assert.Equal(t, "cmp-demo", expandReq.OwnerComponentID)

	createConfig := f.client.requests[1].Config.AsMap()
	assert.Equal(t, "lb-shared", createConfig["load_balancer_id"], "插件按源组件输出定位共享资源")
	assert.Equal(t, float64(100), createConfig["bk_biz_id"])
	assert.Equal(t, "shared_clb", createConfig["source_component"])
	assert.NotContains(t, createConfig, "status")

	row, err := f.subStore.GetBySlot(context.Background(), referenceSourceID, "listener", "dirsvr")
	require.NoError(t, err)
	require.NotNil(t, row, "子资源记录在源组件（物理宿主）名下")
	assert.Equal(t, "cmp-demo", row.OwnerComponentID)
	rows, err := f.subStore.ListByParent(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestComponentInstanceAction_ReferenceDeleteKeepsOtherOwnersRows(t *testing.T) {
	cfg := referenceDesired()
	f := newReferenceFixture(t, cfg)
	require.NoError(t, f.subStore.Create(context.Background(), &storemodel.ComponentSubResource{
		ParentComponentID: referenceSourceID, OwnerComponentID: referenceSourceID, SubType: "listener",
		SlotKey: referenceSourceID + "/HTTP-443", PolicyKey: "listener/HTTP-443",
		Spec: storemodel.JSON(`{"protocol":"HTTPS"}`), Status: storemodel.SubResourceStatusRunning,
	}))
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
	require.Len(t, plan, 1, "只回收本实例归属的子资源")
	assert.Equal(t, "dirsvr", plan[0].SlotKey)
	rows, err := f.subStore.ListByParent(context.Background(), referenceSourceID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, referenceSourceID, rows[0].OwnerComponentID, "空间级公共组件的子资源不受影响")
}

func TestComponentInstanceAction_ReferenceMissingSourceFails(t *testing.T) {
	cfg := referenceDesired()
	f := newReferenceFixture(t, cfg)
	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	inst.SourceComponentID = "cmp-gone"
	require.NoError(t, f.instStore.Update(context.Background(), inst))
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err = f.action.Run(ctx, demoParams(ActionCreate, cfg))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cmp-gone")
	assert.Empty(t, f.client.requests)
}
