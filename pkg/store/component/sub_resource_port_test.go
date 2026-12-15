package component

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func newListenerSubResource(parentID, ownerID, slotKey, family string) *model.ComponentSubResource {
	return &model.ComponentSubResource{
		ParentComponentID: parentID,
		OwnerComponentID:  ownerID,
		SubType:           "listener",
		SlotKey:           slotKey,
		PolicyKey:         "listener/" + slotKey,
		AllocPool:         family,
		Status:            model.SubResourceStatusCreating,
	}
}

func TestComponentSubResourceStore_Reserve_AllocatesLowestFreeValuePerPool(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	first := newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/dirsvr", "port/tcp")
	require.NoError(t, store.Reserve(ctx, first, 10000, 10010))
	require.NotNil(t, first.AllocValue)
	assert.Equal(t, 10000, *first.AllocValue)
	assert.NotEmpty(t, first.ID)

	second := newListenerSubResource("cmp-clb", "cmp-env-b", "cmp-env-b/dirsvr", "port/tcp")
	require.NoError(t, store.Reserve(ctx, second, 10000, 10010))
	assert.Equal(t, 10001, *second.AllocValue)

	// UDP 与 TCP 端口互不占用
	udp := newListenerSubResource("cmp-clb", "cmp-env-b", "cmp-env-b/voice", "port/udp")
	require.NoError(t, store.Reserve(ctx, udp, 10000, 10010))
	assert.Equal(t, 10000, *udp.AllocValue)

	// 释放后回收的端口优先被再次分配
	require.NoError(t, store.Delete(ctx, first.ID))
	third := newListenerSubResource("cmp-clb", "cmp-env-c", "cmp-env-c/dirsvr", "port/tcp")
	require.NoError(t, store.Reserve(ctx, third, 10000, 10010))
	assert.Equal(t, 10000, *third.AllocValue)

	got, err := store.GetBySlot(ctx, "cmp-clb", "listener", "cmp-env-c/dirsvr")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "cmp-env-c", got.OwnerComponentID)
	assert.Equal(t, 10000, *got.AllocValue)
}

func TestComponentSubResourceStore_Reserve_SameSlotAcrossHostsIndependent(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	a := newListenerSubResource("cmp-clb-a", "cmp-clb-a", "cmp-clb-a/HTTP-80", "port/tcp")
	require.NoError(t, store.ReserveFixed(ctx, a, 80))
	b := newListenerSubResource("cmp-clb-b", "cmp-clb-b", "cmp-clb-b/HTTP-80", "port/tcp")
	require.NoError(t, store.ReserveFixed(ctx, b, 80))
	assert.Equal(t, 80, *b.AllocValue)
}

func TestComponentSubResourceStore_Reserve_RangeExhausted(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/l1", "port/tcp"), 20000, 20001))
	require.NoError(t, store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/l2", "port/tcp"), 20000, 20001))

	err := store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-b", "cmp-env-b/l1", "port/tcp"), 20000, 20001)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrAllocRangeExhausted), "got %v", err)

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	assert.Len(t, rows, 2)

	// 单端口区间同样按区间耗尽处理
	err = store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-b", "cmp-env-b/l2", "port/tcp"), 20000, 20000)
	assert.True(t, errors.Is(err, ErrAllocRangeExhausted), "got %v", err)
}

func TestComponentSubResourceStore_Reserve_FixedPortConflictReportsHolder(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.ReserveFixed(ctx,
		newListenerSubResource("cmp-clb", "cmp-clb", "cmp-clb/HTTPS-443", "port/tcp"), 443))

	err := store.ReserveFixed(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/web", "port/tcp"), 443)
	var conflict *AllocConflictError
	require.True(t, errors.As(err, &conflict), "got %v", err)
	assert.Equal(t, 443, conflict.Value)
	require.NotNil(t, conflict.Holder)
	assert.Equal(t, "cmp-clb", conflict.Holder.OwnerComponentID)
	assert.Equal(t, "cmp-clb/HTTPS-443", conflict.Holder.SlotKey)
}

func TestComponentSubResourceStore_Reserve_ExistingSlotRejected(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/dirsvr", "port/tcp"), 10000, 10010))
	err := store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/dirsvr", "port/tcp"), 10000, 10010)
	require.Error(t, err)
	assert.False(t, errors.Is(err, ErrAllocRangeExhausted))

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	assert.Len(t, rows, 1)
}

func TestComponentSubResourceStore_RowsWithoutPortNotConstrained(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-b:8080")))
}

func TestComponentSubResourceStore_DeleteByOwner(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.ReserveFixed(ctx,
		newListenerSubResource("cmp-clb", "cmp-clb", "cmp-clb/HTTPS-443", "port/tcp"), 443))
	require.NoError(t, store.Reserve(ctx,
		newListenerSubResource("cmp-clb", "cmp-env-a", "cmp-env-a/dirsvr", "port/tcp"), 10000, 10010))
	rs := newRSSubResource("cmp-clb", "cmp-env-a/dirsvr/default/10.0.0.1:8201")
	rs.OwnerComponentID = "cmp-env-a"
	require.NoError(t, store.Create(ctx, rs))

	require.NoError(t, store.DeleteByOwner(ctx, "cmp-clb", "cmp-env-a"))

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "cmp-clb/HTTPS-443", rows[0].SlotKey)
}

func TestComponentSubResourceStore_DeleteByOwner_HostIncludesRowsWithoutOwner(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))
	env := newRSSubResource("cmp-clb", "tg1/ins-b:8080")
	env.OwnerComponentID = "cmp-env-a"
	require.NoError(t, store.Create(ctx, env))

	require.NoError(t, store.DeleteByOwner(ctx, "cmp-clb", "cmp-clb"))

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "cmp-env-a", rows[0].OwnerComponentID)
}

func TestComponentSubResource_Owner_FallsBackToParent(t *testing.T) {
	row := &model.ComponentSubResource{ParentComponentID: "cmp-clb"}
	assert.Equal(t, "cmp-clb", row.Owner())
	row.OwnerComponentID = "cmp-env-a"
	assert.Equal(t, "cmp-env-a", row.Owner())
}
