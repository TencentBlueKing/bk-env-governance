package environment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type referenceFixture struct {
	svc       *Service
	instances componentStore.ComponentInstanceStore
	subs      componentStore.ComponentSubResourceStore
}

func newReferenceFixture(t *testing.T) *referenceFixture {
	t.Helper()
	db := testutil.SetupTestDB(t, &model.ComponentInstance{}, &model.ComponentSubResource{})
	instances := componentStore.NewMySQLComponentInstanceStore(db)
	subs := componentStore.NewMySQLComponentSubResourceStore(db)
	svc := NewService(
		WithComponentInstanceStore(instances),
		WithSubResourcePlanner(&subresource.Planner{Store: subs}),
	)
	return &referenceFixture{svc: svc, instances: instances, subs: subs}
}

func (f *referenceFixture) seed(t *testing.T, inst *model.ComponentInstance) *model.ComponentInstance {
	t.Helper()
	if inst.SpaceID == "" {
		inst.SpaceID = "space-1"
	}
	if inst.Status == "" {
		inst.Status = model.StatusRunning
	}
	require.NoError(t, f.instances.Create(context.Background(), inst))
	return inst
}

func sharedCLB(name string) *model.ComponentInstance {
	return &model.ComponentInstance{
		ComponentID: "cmp-" + name, Name: name, ComponentType: "clb", InstanceType: model.InstanceTypeManaged,
		InputConfig:  model.JSON(`{"bk_biz_id":100,"default_port_range":{"min":10000,"max":10099}}`),
		OutputValues: model.JSON(`{"load_balancer_id":"lb-shared","public_ipv4_address":"1.1.1.1"}`),
	}
}

func TestResolveReferenceSource(t *testing.T) {
	f := newReferenceFixture(t)
	ctx := context.Background()
	envID := uint64(7)
	shared := f.seed(t, sharedCLB("shared_clb"))
	f.seed(t, &model.ComponentInstance{
		ComponentID: "cmp-shared-mysql", Name: "shared_mysql", ComponentType: "mysql",
	})
	f.seed(t, &model.ComponentInstance{
		ComponentID: "cmp-env-clb", Name: "env_clb", ComponentType: "clb", EnvironmentID: &envID,
	})
	f.seed(t, &model.ComponentInstance{
		ComponentID: "cmp-other-space", Name: "other_clb", ComponentType: "clb", SpaceID: "space-2",
	})
	removing := sharedCLB("removing_clb")
	removing.HasPendingChanges, removing.PendingChangeType = true, model.PendingChangeTypeRemove
	f.seed(t, removing)

	got, err := f.svc.resolveReferenceSource(ctx, "space-1", "clb", map[string]any{"source_component": "shared_clb"})
	require.NoError(t, err)
	assert.Equal(t, shared.ComponentID, got.ComponentID)

	for name, config := range map[string]map[string]any{
		"缺少 source_component":   {},
		"空间内不存在":                {"source_component": "missing"},
		"组件类型不一致":               {"source_component": "shared_mysql"},
		"环境级组件不能被引用":            {"source_component": "env_clb"},
		"其他空间的组件不能被引用":          {"source_component": "other_clb"},
		"正在删除的空间级组件不能被引用":       {"source_component": "removing_clb"},
		"source_component 非字符串": {"source_component": 1},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.resolveReferenceSource(ctx, "space-1", "clb", config)
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrReferenceSourceInvalid), "got %v", err)
		})
	}
}

func TestValidateReferenceSourcesReady(t *testing.T) {
	f := newReferenceFixture(t)
	ctx := context.Background()
	ready := f.seed(t, sharedCLB("ready_clb"))
	deploying := sharedCLB("deploying_clb")
	deploying.Status = model.StatusDeploying
	f.seed(t, deploying)
	undeployed := sharedCLB("undeployed_clb")
	undeployed.InputConfig, undeployed.OutputValues, undeployed.Status = nil, nil, model.StatusUndeployed
	f.seed(t, undeployed)
	removing := sharedCLB("removing_clb")
	removing.HasPendingChanges, removing.PendingChangeType = true, model.PendingChangeTypeRemove
	f.seed(t, removing)

	ref := func(sourceID string) *model.ComponentInstance {
		return &model.ComponentInstance{
			ComponentID: "cmp-ref-" + sourceID, Name: "clb_pub", InstanceType: model.InstanceTypeReference,
			SourceComponentID: sourceID,
		}
	}
	require.NoError(t, f.svc.validateReferenceSourcesReady(ctx, []*model.ComponentInstance{
		ref(ready.ComponentID), ref(deploying.ComponentID),
		{ComponentID: "cmp-managed", InstanceType: model.InstanceTypeManaged},
	}), "源组件部署中不阻断环境发布，两者通过宿主级锁串行")

	pendingRemoveRef := ref(undeployed.ComponentID)
	pendingRemoveRef.HasPendingChanges, pendingRemoveRef.PendingChangeType = true, model.PendingChangeTypeRemove
	require.NoError(t, f.svc.validateReferenceSourcesReady(ctx, []*model.ComponentInstance{pendingRemoveRef}),
		"待删除的引用实例不要求源组件就绪")

	for name, inst := range map[string]*model.ComponentInstance{
		"源组件从未部署成功": ref(undeployed.ComponentID),
		"源组件待删除":    ref(removing.ComponentID),
		"源组件不存在":    ref("cmp-gone"),
	} {
		t.Run(name, func(t *testing.T) {
			err := f.svc.validateReferenceSourcesReady(ctx, []*model.ComponentInstance{inst})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "ENV-DEP-003")
		})
	}
}

func TestShouldPrunePendingRemove_KeepsInstancesOwningSubResources(t *testing.T) {
	f := newReferenceFixture(t)
	ctx := context.Background()
	pendingRemove := func(id string, instanceType, sourceID string) *model.ComponentInstance {
		return &model.ComponentInstance{
			ComponentID: id, InstanceType: instanceType, SourceComponentID: sourceID,
			HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		}
	}
	require.NoError(t, f.subs.Create(ctx, &model.ComponentSubResource{
		ParentComponentID: "cmp-shared", OwnerComponentID: "cmp-ref-a", SubType: "listener",
		SlotKey: "cmp-ref-a/dirsvr", PolicyKey: "listener/dirsvr", Status: model.SubResourceStatusCreating,
	}))
	require.NoError(t, f.subs.Create(ctx, &model.ComponentSubResource{
		ParentComponentID: "cmp-env-clb", OwnerComponentID: "cmp-env-clb", SubType: "listener",
		SlotKey: "cmp-env-clb/web", PolicyKey: "listener/web", Status: model.SubResourceStatusCreating,
	}))

	assert.False(t, f.svc.shouldPrunePendingRemove(ctx,
		pendingRemove("cmp-ref-a", model.InstanceTypeReference, "cmp-shared")),
		"引用实例在公共组件上仍有子资源记录时须走删除任务回收")
	assert.False(t, f.svc.shouldPrunePendingRemove(ctx, pendingRemove("cmp-env-clb", model.InstanceTypeManaged, "")),
		"预占端口后部署失败的组件同样须回收子资源记录")
	assert.True(t, f.svc.shouldPrunePendingRemove(ctx,
		pendingRemove("cmp-ref-b", model.InstanceTypeReference, "cmp-shared")))
	assert.True(t, f.svc.shouldPrunePendingRemove(ctx, pendingRemove("cmp-plain", model.InstanceTypeManaged, "")))
}

func TestReferenceRenderData_IncludesSourceOutputs(t *testing.T) {
	f := newReferenceFixture(t)
	ctx := context.Background()
	shared := f.seed(t, sharedCLB("shared_clb"))
	ref := &model.ComponentInstance{
		ComponentID: "cmp-ref", Name: "clb_pub", InstanceType: model.InstanceTypeReference,
		SourceComponentID: shared.ComponentID,
		InputConfig:       model.JSON(`{"source_component":"shared_clb"}`),
		OutputValues:      model.JSON(`{"policies":{"listener/dirsvr":{"outputs":{"port":10000}}}}`),
	}
	data := persistedRenderData([]*model.ComponentInstance{ref})
	f.svc.mergeReferenceSourcesIntoRenderData(ctx, []*model.ComponentInstance{ref}, data)

	entry := data["clb_pub"].(map[string]any)
	assert.Equal(t, "1.1.1.1", entry["public_ipv4_address"], "引用实例继承公共组件的基础输出")
	assert.Equal(t, "shared_clb", entry["source_component"])
	ns := entry[subresource.NamespacePolicies].(map[string]any)
	assert.Equal(t, float64(10000), ns["listeners"].(map[string]any)["dirsvr"].(map[string]any)["port"])
}
