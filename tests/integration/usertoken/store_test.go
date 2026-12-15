//go:build integration

package usertoken_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	store "github.com/Tencent/bk-env-governance/pkg/store/usertoken"
	"github.com/Tencent/bk-env-governance/tests/integration/internal/testmysql"
)

// TestUserTokenStoreLeaseOnMySQL 在真实 MySQL 上验证租约语义：占位行唯一键冲突、并发抢租约只有一个成功、
// 持有者写入与失败计数的影响行数判断（MySQL UPDATE 默认按实际变更行计数）。
func TestUserTokenStoreLeaseOnMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(&model.UserAccessToken{}))
	s := store.NewMySQLStore(database.DB)
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)

	var inserted atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.InsertPlaceholder(ctx, "alice", "r"+string(rune('0'+i)), now, now.Add(time.Minute))
			require.NoError(t, err)
			if ok {
				inserted.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), inserted.Load(), "并发插入占位行只有一个成功")

	row, err := s.Get(ctx, "alice")
	require.NoError(t, err)
	owner := row.LockOwner
	require.NoError(t, s.SaveToken(ctx, "alice", owner, store.TokenFields{
		AccessTokenCipher: "c-at", RefreshTokenCipher: "c-rt", EncryptionKeyID: "k",
		ExpiresAt: now.Add(time.Hour), RefreshedAt: now,
	}))
	require.ErrorIs(t, s.SaveToken(ctx, "alice", owner, store.TokenFields{}), store.ErrLeaseLost,
		"租约已释放后写入应判为丢失")

	var acquired atomic.Int32
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.AcquireLease(ctx, "alice", "w"+string(rune('0'+i)), now, now.Add(time.Minute))
			require.NoError(t, err)
			if ok {
				acquired.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), acquired.Load(), "并发抢租约只有一个成功")

	row, err = s.Get(ctx, "alice")
	require.NoError(t, err)
	failures, err := s.RecordFailure(ctx, "alice", row.LockOwner)
	require.NoError(t, err)
	require.Equal(t, 1, failures)
	require.NoError(t, s.ReleaseLease(ctx, "alice", row.LockOwner))

	ok, err := s.AcquireLease(ctx, "alice", "late", now.Add(time.Second), now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, ok, "释放后可重新取得租约")
	require.NoError(t, s.DeleteOwned(ctx, "alice", "late"))
	row, err = s.Get(ctx, "alice")
	require.NoError(t, err)
	require.Nil(t, row)
}
