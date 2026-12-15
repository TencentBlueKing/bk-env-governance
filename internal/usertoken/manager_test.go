package usertoken

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
)

const ticket = "secret-ticket"

func TestObserve_FirstLoginExchangesAndStoresCipher(t *testing.T) {
	h := newHarness(t)
	m := h.manager("r1")

	require.NoError(t, m.Observe(context.Background(), "alice", ticket))

	require.Equal(t, []apiCall{{Op: "exchange", Username: "alice", Secret: ticket}}, h.api.Calls())
	row := h.row(t, "alice")
	require.NotNil(t, row)
	assert.NotEmpty(t, row.AccessTokenCipher)
	assert.NotContains(t, row.AccessTokenCipher, "secret-at")
	assert.NotContains(t, row.RefreshTokenCipher, "secret-rt")
	assert.True(t, row.ExpiresAt.Equal(t0.Add(180*24*time.Hour)))
	assert.True(t, row.RefreshedAt.Equal(t0))
	assert.True(t, row.LastSeenAt.Equal(t0))
	assert.Empty(t, row.LockOwner)

	tok, err := m.Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "secret-at-1", tok.Value)
	assert.True(t, tok.ExpiresAt.Equal(t0.Add(180*24*time.Hour)))
	h.assertNoSecretsLogged(t)
}

func TestObserve_ValidTokenOnlyTouchesLastSeen(t *testing.T) {
	h := newHarness(t)
	m := h.manager("r1")
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))

	h.clock.Advance(2 * time.Hour)
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))

	assert.Len(t, h.api.Calls(), 1)
	assert.True(t, h.row(t, "alice").LastSeenAt.Equal(t0.Add(2*time.Hour)))
}

func TestObserve_BusinessErrorDeletesPlaceholder(t *testing.T) {
	h := newHarness(t)
	h.api.SetErr(fmt.Errorf("%w: code=1308406", authapi.ErrBusiness))

	err := h.manager("r1").Observe(context.Background(), "alice", ticket)

	require.ErrorIs(t, err, authapi.ErrBusiness)
	assert.Nil(t, h.row(t, "alice"))
	h.assertNoSecretsLogged(t)
}

func TestObserve_UserMismatchDiscardsToken(t *testing.T) {
	h := newHarness(t)
	h.api.userID = "mallory"

	err := h.manager("r1").Observe(context.Background(), "alice", ticket)

	require.ErrorIs(t, err, ErrUserMismatch)
	assert.Nil(t, h.row(t, "alice"))
	assert.Nil(t, h.row(t, "mallory"))
}

func TestObserve_SkipsWhileAnotherReplicaHoldsLease(t *testing.T) {
	h := newHarness(t)
	ok, err := h.store.InsertPlaceholder(context.Background(), "alice", "other", t0, t0.Add(2*time.Minute))
	require.NoError(t, err)
	require.True(t, ok)
	m := h.manager("r1")

	require.NoError(t, m.Observe(context.Background(), "alice", ticket))
	assert.Empty(t, h.api.Calls(), "租约被其他副本持有时跳过")

	h.clock.Advance(3 * time.Minute)
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))
	assert.Len(t, h.api.Calls(), 1, "持有者崩溃、租约过期后可重新换取")
	assert.True(t, h.row(t, "alice").HasToken())
}

func TestObserve_ConcurrentPlaceholderInsertOnlyOneExchanges(t *testing.T) {
	h := newHarness(t)
	h.api.block = make(chan struct{})
	m1, m2 := h.manager("r1"), h.manager("r2")

	done := make(chan error, 1)
	go func() { done <- m1.Observe(context.Background(), "alice", ticket) }()
	require.Eventually(t, func() bool { return len(h.api.Calls()) == 1 }, time.Second, time.Millisecond)

	require.NoError(t, m2.Observe(context.Background(), "alice", ticket))
	close(h.api.block)
	require.NoError(t, <-done)
	assert.Len(t, h.api.Calls(), 1)
}

func TestObserve_ExpiredTokenReexchangesAndKeepsRowOnFailure(t *testing.T) {
	h := newHarness(t)
	h.api.expires = time.Hour
	m := h.manager("r1")
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))

	h.clock.Advance(2 * time.Hour)
	h.api.SetErr(fmt.Errorf("%w: down", authapi.ErrUnavailable))
	require.ErrorIs(t, m.Observe(context.Background(), "alice", ticket), authapi.ErrUnavailable)
	row := h.row(t, "alice")
	require.NotNil(t, row, "已有令牌的记录换取失败时保留")
	assert.Empty(t, row.LockOwner)
	assert.True(t, row.LastSeenAt.Equal(t0.Add(2*time.Hour)))

	h.api.SetErr(nil)
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))
	tok, err := m.Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "secret-at-2", tok.Value)
}

func TestGet_NotFoundCases(t *testing.T) {
	h := newHarness(t)
	h.api.expires = time.Hour
	m := h.manager("r1")
	ctx := context.Background()

	_, err := m.Get(ctx, "nobody")
	require.ErrorIs(t, err, ErrNotFound, "没有记录")

	_, err = h.store.InsertPlaceholder(ctx, "bob", "other", t0, t0.Add(time.Minute))
	require.NoError(t, err)
	_, err = m.Get(ctx, "bob")
	require.ErrorIs(t, err, ErrNotFound, "只有占位行")

	require.NoError(t, m.Observe(ctx, "alice", ticket))
	h.clock.Advance(time.Hour)
	_, err = m.Get(ctx, "alice")
	require.ErrorIs(t, err, ErrNotFound, "令牌已过期")
}

func TestGet_DecryptsAfterRestartWithSameConfig(t *testing.T) {
	h := newHarness(t)
	encCfg := config.EncryptConfig{Algorithm: "SM4", Key: "0123456789abcdef"}
	var err error
	h.enc, err = crypto.NewEncryptionFromConfig(encCfg)
	require.NoError(t, err)
	require.NoError(t, h.manager("r1").Observe(context.Background(), "alice", ticket))
	assert.NotContains(t, h.row(t, "alice").AccessTokenCipher, "secret-at")

	h.enc, err = crypto.NewEncryptionFromConfig(encCfg)
	require.NoError(t, err)
	tok, err := h.manager("r2").Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "secret-at-1", tok.Value)
}

func TestInvalidate_DeletesRecord(t *testing.T) {
	h := newHarness(t)
	m := h.manager("r1")
	require.NoError(t, m.Observe(context.Background(), "alice", ticket))

	require.NoError(t, m.Invalidate(context.Background(), "alice"))

	_, err := m.Get(context.Background(), "alice")
	require.ErrorIs(t, err, ErrNotFound)
	assert.Nil(t, h.row(t, "alice"))
}

func TestUndecryptableToken_TreatedAsMissingAndReexchanged(t *testing.T) {
	// 加密密钥变化（如 SimpleEncryption 每次启动随机密钥、副本间密钥不一致）后旧密文无法解密：
	// 取令牌按无令牌处理；下次网页登录重新换取，而不是因记录「看起来有效」被跳过
	h := newHarness(t)
	require.NoError(t, h.manager("r1").Observe(context.Background(), "alice", ticket))

	h.enc = crypto.NewSimpleEncryption()
	m := h.manager("r2")
	_, err := m.Get(context.Background(), "alice")
	require.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, m.Observe(context.Background(), "alice", ticket))
	assert.Len(t, h.api.Calls(), 2, "无法解密时重新换取")
	tok, err := m.Get(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "secret-at-2", tok.Value)
	h.assertNoSecretsLogged(t)
}
