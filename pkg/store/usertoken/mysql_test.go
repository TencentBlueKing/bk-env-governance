package usertoken

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

var t0 = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)

func newTestStore(t *testing.T) (Store, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.UserAccessToken{}))
	return NewMySQLStore(db), db
}

func tokenFields(at time.Time) TokenFields {
	return TokenFields{
		AccessTokenCipher: "c-at", RefreshTokenCipher: "c-rt", EncryptionKeyID: "k1",
		ExpiresAt: at.Add(180 * 24 * time.Hour), RefreshedAt: at,
	}
}

func TestStore_GetMissingReturnsNil(t *testing.T) {
	s, _ := newTestStore(t)
	got, err := s.Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestStore_InsertPlaceholder(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	ok, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = s.InsertPlaceholder(ctx, "alice", "r2", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, ok, "唯一索引冲突时应跳过")

	got, err := s.Get(ctx, "alice")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "r1", got.LockOwner)
	assert.False(t, got.HasToken())
	assert.True(t, got.LastSeenAt.Equal(t0))
}

func TestStore_AcquireLease(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	ok, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(2*time.Minute))
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = s.AcquireLease(ctx, "alice", "r2", t0.Add(time.Minute), t0.Add(3*time.Minute))
	require.NoError(t, err)
	assert.False(t, ok, "租约未过期时不应抢到")

	ok, err = s.AcquireLease(ctx, "alice", "r2", t0.Add(3*time.Minute), t0.Add(5*time.Minute))
	require.NoError(t, err)
	assert.True(t, ok, "租约过期后应可重新取得")

	ok, err = s.AcquireLease(ctx, "bob", "r2", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, ok, "没有记录时不应取得租约")
}

func TestStore_SaveTokenClearsLeaseAndFailCount(t *testing.T) {
	s, db := newTestStore(t)
	ctx := context.Background()
	_, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, db.Model(&model.UserAccessToken{}).Where("username = ?", "alice").
		Update("fail_count", 2).Error)

	require.NoError(t, s.SaveToken(ctx, "alice", "r1", tokenFields(t0)))

	got, err := s.Get(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, "c-at", got.AccessTokenCipher)
	assert.Equal(t, "c-rt", got.RefreshTokenCipher)
	assert.Equal(t, "k1", got.EncryptionKeyID)
	assert.True(t, got.ValidAt(t0))
	assert.Zero(t, got.FailCount)
	assert.Empty(t, got.LockOwner)
	assert.Nil(t, got.LockUntil)
}

func TestStore_SaveTokenRequiresLease(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	_, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)

	require.ErrorIs(t, s.SaveToken(ctx, "alice", "r2", tokenFields(t0)), ErrLeaseLost)
}

func TestStore_RecordFailureIncrementsAndKeepsLease(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	_, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)

	n, err := s.RecordFailure(ctx, "alice", "r1")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	n, err = s.RecordFailure(ctx, "alice", "r1")
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	got, err := s.Get(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, "r1", got.LockOwner, "由调用方决定释放或删除")

	_, err = s.RecordFailure(ctx, "alice", "r2")
	require.ErrorIs(t, err, ErrLeaseLost)
}

func TestStore_ReleaseAndDelete(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	_, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)

	require.NoError(t, s.ReleaseLease(ctx, "alice", "r2"), "非持有者释放无副作用")
	got, _ := s.Get(ctx, "alice")
	assert.Equal(t, "r1", got.LockOwner)

	require.NoError(t, s.ReleaseLease(ctx, "alice", "r1"))
	got, _ = s.Get(ctx, "alice")
	assert.Empty(t, got.LockOwner)

	_, err = s.InsertPlaceholder(ctx, "bob", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, s.DeleteOwned(ctx, "bob", "r2"))
	got, _ = s.Get(ctx, "bob")
	require.NotNil(t, got, "非持有者不能删除")
	require.NoError(t, s.DeleteOwned(ctx, "bob", "r1"))
	got, _ = s.Get(ctx, "bob")
	assert.Nil(t, got)

	require.NoError(t, s.Delete(ctx, "alice"))
	got, _ = s.Get(ctx, "alice")
	assert.Nil(t, got, "硬删除")
	require.NoError(t, s.Delete(ctx, "nobody"))
}

func TestStore_TouchLastSeen(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	_, err := s.InsertPlaceholder(ctx, "alice", "r1", t0, t0.Add(time.Minute))
	require.NoError(t, err)

	require.NoError(t, s.TouchLastSeen(ctx, "alice", t0.Add(time.Hour)))
	got, _ := s.Get(ctx, "alice")
	assert.True(t, got.LastSeenAt.Equal(t0.Add(time.Hour)))
}

func TestStore_ListDue(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	now := t0.Add(1000 * time.Hour)
	seed := func(name string, lastSeen time.Time, expiresAt time.Time) {
		ok, err := s.InsertPlaceholder(ctx, name, "seed", lastSeen, lastSeen)
		require.NoError(t, err)
		require.True(t, ok)
		f := tokenFields(lastSeen)
		f.ExpiresAt = expiresAt
		require.NoError(t, s.SaveToken(ctx, name, "seed", f))
	}
	seed("fresh", now, now.Add(100*24*time.Hour))
	seed("expiring", now, now.Add(24*time.Hour))
	seed("idle", now.Add(-100*24*time.Hour), now.Add(100*24*time.Hour))
	_, err := s.InsertPlaceholder(ctx, "placeholder", "r1", now, now.Add(time.Minute))
	require.NoError(t, err)

	refreshBefore := now.Add(7 * 24 * time.Hour)
	idleBefore := now.Add(-90 * 24 * time.Hour)

	var names []string
	var afterID uint64
	for {
		batch, err := s.ListDue(ctx, refreshBefore, idleBefore, afterID, 1)
		require.NoError(t, err)
		if len(batch) == 0 {
			break
		}
		require.Len(t, batch, 1)
		names = append(names, batch[0].Username)
		afterID = batch[0].ID
	}
	assert.ElementsMatch(t, []string{"expiring", "idle"}, names)
}
