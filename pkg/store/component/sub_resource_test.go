package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func newSubResourceStore(t *testing.T) ComponentSubResourceStore {
	t.Helper()
	db := testutil.SetupTestDB(t, &model.ComponentSubResource{})
	return NewMySQLComponentSubResourceStore(db)
}

func newRSSubResource(parentID, slotKey string) *model.ComponentSubResource {
	return &model.ComponentSubResource{
		ParentComponentID: parentID,
		SubType:           "rs",
		SlotKey:           slotKey,
		PolicyKey:         "HTTP-80/default",
		Spec:              model.JSON(`{"weight":10}`),
		Status:            model.SubResourceStatusRunning,
	}
}

func TestComponentSubResourceStore_Create_GeneratesIDAndPersists(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	sub := newRSSubResource("cmp-clb", "tg1/ins-a:8080")
	require.NoError(t, store.Create(ctx, sub))
	assert.NotEmpty(t, sub.ID)

	got, err := store.GetBySlot(ctx, "cmp-clb", "rs", "tg1/ins-a:8080")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, sub.ID, got.ID)
	assert.JSONEq(t, `{"weight":10}`, string(got.Spec))
	assert.Equal(t, model.SubResourceStatusRunning, got.Status)
}

// AC-002：同一父组件下 (sub_type, slot_key) 唯一，重复写入被数据库唯一约束拒绝。
func TestComponentSubResourceStore_Create_DuplicateSlotRejected(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))

	err := store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080"))
	require.Error(t, err)

	all, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

func TestComponentSubResourceStore_Create_SameSlotAllowedAcrossParentsAndTypes(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb-a", "tg1/ins-a:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb-b", "tg1/ins-a:8080")))

	other := newRSSubResource("cmp-clb-a", "tg1/ins-a:8080")
	other.SubType = "target_group"
	require.NoError(t, store.Create(ctx, other))
}

func TestComponentSubResourceStore_GetBySlot_NotFoundReturnsNil(t *testing.T) {
	store := newSubResourceStore(t)

	got, err := store.GetBySlot(context.Background(), "cmp-clb", "rs", "missing")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestComponentSubResourceStore_ListByParent_OnlyReturnsParentRows(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-b:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-other", "tg1/ins-a:8080")))

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "tg1/ins-a:8080", rows[0].SlotKey)
	assert.Equal(t, "tg1/ins-b:8080", rows[1].SlotKey)
}

func TestComponentSubResourceStore_UpdateAndDelete(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	sub := newRSSubResource("cmp-clb", "tg1/ins-a:8080")
	require.NoError(t, store.Create(ctx, sub))

	sub.Status = model.SubResourceStatusFailed
	sub.StatusMessage = "quota exceeded"
	require.NoError(t, store.Update(ctx, sub))

	got, err := store.GetBySlot(ctx, "cmp-clb", "rs", "tg1/ins-a:8080")
	require.NoError(t, err)
	assert.Equal(t, model.SubResourceStatusFailed, got.Status)
	assert.Equal(t, "quota exceeded", got.StatusMessage)
	assert.JSONEq(t, `{"weight":10}`, string(got.Spec))

	require.NoError(t, store.Delete(ctx, sub.ID))
	got, err = store.GetBySlot(ctx, "cmp-clb", "rs", "tg1/ins-a:8080")
	require.NoError(t, err)
	assert.Nil(t, got)

	// 删除后同一身份键可重新写入（物理删除，不受软删除残留行影响）
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))
}

func TestComponentSubResourceStore_DeleteByParent(t *testing.T) {
	store := newSubResourceStore(t)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-a:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-clb", "tg1/ins-b:8080")))
	require.NoError(t, store.Create(ctx, newRSSubResource("cmp-other", "tg1/ins-a:8080")))

	require.NoError(t, store.DeleteByParent(ctx, "cmp-clb"))

	rows, err := store.ListByParent(ctx, "cmp-clb")
	require.NoError(t, err)
	assert.Empty(t, rows)
	rows, err = store.ListByParent(ctx, "cmp-other")
	require.NoError(t, err)
	assert.Len(t, rows, 1)
}
