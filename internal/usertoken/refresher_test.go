package usertoken

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
)

// seedToken 以 30 天有效期为 alice 换取一次令牌。
func seedToken(t *testing.T, h *harness, username string) {
	t.Helper()
	h.api.expires = 30 * 24 * time.Hour
	require.NoError(t, h.manager("seed").Observe(context.Background(), username, ticket))
}

func TestRefreshDue_RefreshesTokenNearExpiry(t *testing.T) {
	h := newHarness(t)
	seedToken(t, h, "alice")
	m := h.manager("r1")

	h.clock.Advance(20 * 24 * time.Hour)
	require.NoError(t, m.RefreshDue(context.Background()))
	assert.Len(t, h.api.Calls(), 1, "距过期超过 refresh_before 不刷新")

	h.clock.Advance(4 * 24 * time.Hour)
	require.NoError(t, m.RefreshDue(context.Background()))
	calls := h.api.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, apiCall{Op: "refresh", Secret: "secret-rt-1"}, calls[1])

	row := h.row(t, "alice")
	assert.Zero(t, row.FailCount)
	assert.Empty(t, row.LockOwner)
	assert.True(t, row.ExpiresAt.Equal(h.clock.Now().Add(30*24*time.Hour)))
	tok, err := m.Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "secret-at-2", tok.Value)
	h.assertNoSecretsLogged(t)
}

func TestRefreshDue_BusinessFailuresDeleteAtLimit(t *testing.T) {
	h := newHarness(t)
	seedToken(t, h, "alice")
	m := h.manager("r1")
	h.clock.Advance(25 * 24 * time.Hour)
	h.api.SetErr(fmt.Errorf("%w: code=1308406", authapi.ErrBusiness))

	for i := 1; i < h.cfg.MaxRefreshFailures; i++ {
		require.Error(t, m.RefreshDue(context.Background()))
		row := h.row(t, "alice")
		require.NotNil(t, row)
		assert.Equal(t, i, row.FailCount)
		assert.Empty(t, row.LockOwner)
	}
	require.Error(t, m.RefreshDue(context.Background()))
	assert.Nil(t, h.row(t, "alice"), "连续业务失败达到上限后删除")
}

func TestRefreshDue_NetworkErrorDoesNotCountFailure(t *testing.T) {
	h := newHarness(t)
	seedToken(t, h, "alice")
	m := h.manager("r1")
	h.clock.Advance(25 * 24 * time.Hour)
	h.api.SetErr(fmt.Errorf("%w: timeout", authapi.ErrUnavailable))

	for range h.cfg.MaxRefreshFailures + 1 {
		require.Error(t, m.RefreshDue(context.Background()))
	}
	row := h.row(t, "alice")
	require.NotNil(t, row)
	assert.Zero(t, row.FailCount)
	assert.Empty(t, row.LockOwner)
}

func TestRefreshDue_DeletesIdleUsers(t *testing.T) {
	h := newHarness(t)
	h.api.expires = 180 * 24 * time.Hour
	require.NoError(t, h.manager("seed").Observe(context.Background(), "alice", ticket))
	m := h.manager("r1")

	h.clock.Advance(91 * 24 * time.Hour)
	require.NoError(t, m.RefreshDue(context.Background()))

	assert.Nil(t, h.row(t, "alice"))
	assert.Len(t, h.api.Calls(), 1, "删除长期未登录用户时不再续期")
}

func TestRefreshDue_SkipsRowsLeasedByOtherReplica(t *testing.T) {
	h := newHarness(t)
	seedToken(t, h, "alice")
	h.clock.Advance(25 * 24 * time.Hour)
	ok, err := h.store.AcquireLease(context.Background(), "alice", "other", h.clock.Now(),
		h.clock.Now().Add(time.Minute))
	require.NoError(t, err)
	require.True(t, ok)

	require.NoError(t, h.manager("r1").RefreshDue(context.Background()))
	assert.Len(t, h.api.Calls(), 1)
}

func TestRefreshDue_PagesThroughAllRows(t *testing.T) {
	h := newHarness(t)
	for i := range 5 {
		seedToken(t, h, fmt.Sprintf("user-%d", i))
	}
	m := NewManager(h.store, h.api, h.enc, h.cfg, h.log, WithOwner("r1"), WithClock(h.clock.Now),
		WithBatchSize(2))
	h.clock.Advance(25 * 24 * time.Hour)

	require.NoError(t, m.RefreshDue(context.Background()))
	assert.Len(t, h.api.Calls(), 10)
}

func TestRunRefresher_StopsOnContextCancel(t *testing.T) {
	var runs atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runRefresher(ctx, time.Millisecond, nil, func(context.Context) error {
			runs.Add(1)
			return nil
		})
	}()
	require.Eventually(t, func() bool { return runs.Load() >= 2 }, time.Second, time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("refresher did not stop after context cancel")
	}
}

func TestProcess_RereadsRowAfterLease(t *testing.T) {
	// 两个副本扫到同一条到期记录：r2 先刷新成功并释放租约，r1 随后抢到租约时必须重读，
	// 不能用作废的旧 refresh_token 再刷新、误计失败次数
	h := newHarness(t)
	seedToken(t, h, "alice")
	h.clock.Advance(25 * 24 * time.Hour)
	stale := h.row(t, "alice")

	require.NoError(t, h.manager("r2").Process(context.Background(), h.row(t, "alice")))
	require.Len(t, h.api.Calls(), 2)

	require.NoError(t, h.manager("r1").Process(context.Background(), stale))
	assert.Len(t, h.api.Calls(), 2, "记录已被刷新，不再到期")
	row := h.row(t, "alice")
	assert.Zero(t, row.FailCount)
	assert.Empty(t, row.LockOwner, "未处理时须释放租约")
}

func TestProcess_RowDeletedBeforeLease(t *testing.T) {
	h := newHarness(t)
	seedToken(t, h, "alice")
	h.clock.Advance(25 * 24 * time.Hour)
	stale := h.row(t, "alice")
	require.NoError(t, h.store.Delete(context.Background(), "alice"))

	require.NoError(t, h.manager("r1").Process(context.Background(), stale))
	assert.Len(t, h.api.Calls(), 1)
}
