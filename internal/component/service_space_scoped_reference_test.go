package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// referenceFilter 匹配按 source_component_id 统计环境引用实例的查询。
func referenceFilter(sourceID string) any {
	return mock.MatchedBy(func(opts *componentstore.ListOptions) bool {
		return opts != nil && opts.Filters["instance_type"] == model.InstanceTypeReference &&
			opts.Filters["source_component_id"] == sourceID
	})
}

func newSubStore(t *testing.T) componentstore.ComponentSubResourceStore {
	t.Helper()
	return componentstore.NewMySQLComponentSubResourceStore(testutil.SetupTestDB(t, &model.ComponentSubResource{}))
}

func seedSub(t *testing.T, store componentstore.ComponentSubResourceStore, owner, slot string) {
	t.Helper()
	require.NoError(t, store.Create(context.Background(), &model.ComponentSubResource{
		ParentComponentID: lifecycleComponentID, OwnerComponentID: owner, SubType: "listener", SlotKey: slot,
		PolicyKey: "listener/" + slot, Status: model.SubResourceStatusRunning,
	}))
}

func TestSpaceScopedComponent_Delete_BlockedByReferenceInstance(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(model.StatusRunning))
	f.inst.ExpectedCalls = removeCalls(f.inst.ExpectedCalls, "List")
	f.inst.On("List", mock.Anything, referenceFilter(lifecycleComponentID)).Return(nil, int64(2), nil)

	for _, force := range []bool{false, true} {
		err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{Force: force})
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrHasActiveReferences, "force 不能绕过存活的环境引用实例")
		assert.Contains(t, err.Error(), "2")
	}
	assert.Empty(t, f.task.createCalls)
}

func TestSpaceScopedComponent_Delete_OrphanSubResourcesRequireForce(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(model.StatusRunning))
	subs := newSubStore(t)
	f.svc.subResourceStore = subs
	seedSub(t, subs, lifecycleComponentID, lifecycleComponentID+"/HTTPS-443")
	seedSub(t, subs, "cmp-env-gone", "cmp-env-gone/dirsvr")
	f.inst.On("GetByComponentID", mock.Anything, "cmp-env-gone").Return(nil, ErrInstanceNotFound)

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHasActiveReferences)
	assert.Contains(t, err.Error(), "cmp-env-gone")
	assert.Empty(t, f.task.createCalls)

	f.inst.On("MarkForRemoval", mock.Anything, uint64(77), mock.Anything).Return(nil)
	require.NoError(t, f.delete(t, &pb.DeleteSpaceScopedComponentRequest{Force: true}))
	rows, err := subs.ListByParent(context.Background(), lifecycleComponentID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "force 清理孤儿记录，公共组件自有子资源留给销毁任务回收")
	assert.Equal(t, lifecycleComponentID, rows[0].OwnerComponentID)
	require.Len(t, f.task.createCalls, 1)
	assert.Equal(t, model.TaskTypeSpaceScopedDestroy, f.task.createCalls[0].Type)
}

func TestSpaceScopedComponent_Delete_ForceRejectsLiveOwner(t *testing.T) {
	f := newSpaceScopedLifecycleFixture(t, spaceScopedInstance(model.StatusRunning))
	subs := newSubStore(t)
	f.svc.subResourceStore = subs
	seedSub(t, subs, "cmp-env-alive", "cmp-env-alive/dirsvr")
	f.inst.On("GetByComponentID", mock.Anything, "cmp-env-alive").
		Return(&model.ComponentInstance{ComponentID: "cmp-env-alive"}, nil)

	err := f.delete(t, &pb.DeleteSpaceScopedComponentRequest{Force: true})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHasActiveReferences)
	rows, err := subs.ListByParent(context.Background(), lifecycleComponentID)
	require.NoError(t, err)
	assert.Len(t, rows, 1)
}

func removeCalls(calls []*mock.Call, method string) []*mock.Call {
	out := calls[:0]
	for _, c := range calls {
		if c.Method != method {
			out = append(out, c)
		}
	}
	return out
}
