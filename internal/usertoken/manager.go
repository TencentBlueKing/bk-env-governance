// Package usertoken 由 environment-server 统一托管用户的蓝鲸 auth_api access_token：
// 网页登录时用 bk_ticket 换取、后台续期、经内部 gRPC 接口供其他服务以用户身份调用网关。
//
// auth_api 令牌按「应用 + 用户」唯一，刷新会作废旧令牌，因此同一用户的换取与刷新在所有副本间
// 用数据库租约互斥。令牌与 ticket 不入日志。
package usertoken

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	store "github.com/Tencent/bk-env-governance/pkg/store/usertoken"
)

var (
	// ErrNotFound 用户没有有效令牌（无记录、占位行或已过期）。
	ErrNotFound = errors.New("usertoken: no valid access token")
	// ErrUserMismatch auth_api 返回的 user_id 与请求用户不一致。
	ErrUserMismatch = errors.New("usertoken: auth_api user_id mismatch")
)

// API auth_api 换取与刷新。
type API interface {
	Exchange(ctx context.Context, username, ticket string) (*authapi.Token, error)
	Refresh(ctx context.Context, refreshToken string) (*authapi.Token, error)
}

// Config 令牌管理参数。
type Config struct {
	Lease              time.Duration
	RefreshBefore      time.Duration
	IdleTTL            time.Duration
	MaxRefreshFailures int
}

// AccessToken 解密后的用户令牌。
type AccessToken struct {
	Value     string
	ExpiresAt time.Time
}

// Manager 换取、查询、作废与续期。
type Manager struct {
	store  store.Store
	api    API
	enc    crypto.EncryptionService
	cfg    Config
	logger *zap.Logger
	owner  string
	batch  int
	now    func() time.Time
}

// ManagerOption 覆盖 Manager 默认值。
type ManagerOption func(*Manager)

// WithOwner 覆盖租约持有者标识（默认 hostname + 随机串）。
func WithOwner(owner string) ManagerOption {
	return func(m *Manager) { m.owner = owner }
}

// WithClock 覆盖时钟。
func WithClock(now func() time.Time) ManagerOption {
	return func(m *Manager) { m.now = now }
}

// NewManager 构造 Manager。
func NewManager(
	s store.Store, api API, enc crypto.EncryptionService, cfg Config, logger *zap.Logger, opts ...ManagerOption,
) *Manager {
	if logger == nil {
		logger = zap.NewNop()
	}
	m := &Manager{
		store: s, api: api, enc: enc, cfg: cfg, logger: logger,
		owner: defaultOwner(), batch: defaultBatchSize, now: time.Now,
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func defaultOwner() string {
	host, _ := os.Hostname()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return host + "-" + hex.EncodeToString(b)
}

// Observe 记录一次网页登录：更新 last_seen_at；没有有效令牌时取得租约并用 ticket 换取。
// 其他副本正在处理时直接返回 nil。
func (m *Manager) Observe(ctx context.Context, username, ticket string) error {
	now := m.now()
	row, err := m.store.Get(ctx, username)
	if err != nil {
		return err
	}
	placeholder := row == nil || !row.HasToken()
	switch {
	case row == nil:
		ok, err := m.store.InsertPlaceholder(ctx, username, m.owner, now, now.Add(m.cfg.Lease))
		if err != nil || !ok {
			return err
		}
	case row.ValidAt(now) && m.decryptable(row):
		return m.store.TouchLastSeen(ctx, username, now)
	default:
		if err := m.store.TouchLastSeen(ctx, username, now); err != nil {
			return err
		}
		ok, err := m.store.AcquireLease(ctx, username, m.owner, now, now.Add(m.cfg.Lease))
		if err != nil || !ok {
			return err
		}
	}

	tok, err := m.api.Exchange(ctx, username, ticket)
	if err == nil && tok.UserID != username {
		err = ErrUserMismatch
	}
	if err == nil {
		err = m.save(ctx, username, tok)
	}
	if err != nil {
		m.abandon(ctx, username, placeholder)
		m.logger.Warn("user token exchange failed", zap.String("username", username), zap.Error(err))
		return err
	}
	m.logger.Info("user token exchanged", zap.String("username", username))
	return nil
}

// Get 返回用户的有效令牌，没有时返回 ErrNotFound。
func (m *Manager) Get(ctx context.Context, username string) (AccessToken, error) {
	row, err := m.store.Get(ctx, username)
	if err != nil {
		return AccessToken{}, err
	}
	if row == nil || !row.ValidAt(m.now()) {
		return AccessToken{}, ErrNotFound
	}
	value, err := m.enc.Decrypt(row.AccessTokenCipher, row.EncryptionKeyID)
	if err != nil {
		// 加密密钥已变化（如 SimpleEncryption 每次启动随机密钥）：按无令牌处理，下次网页登录重新换取。
		m.logger.Warn("user token undecryptable, treated as missing",
			zap.String("username", username), zap.Error(err))
		return AccessToken{}, ErrNotFound
	}
	return AccessToken{Value: value, ExpiresAt: *row.ExpiresAt}, nil
}

// decryptable 令牌密文能否用当前加密配置解密。
func (m *Manager) decryptable(row *model.UserAccessToken) bool {
	_, err := m.enc.Decrypt(row.AccessTokenCipher, row.EncryptionKeyID)
	return err == nil
}

// Invalidate 删除用户的令牌记录，用户下次网页登录时重新换取。
func (m *Manager) Invalidate(ctx context.Context, username string) error {
	if err := m.store.Delete(ctx, username); err != nil {
		return err
	}
	m.logger.Info("user token invalidated", zap.String("username", username))
	return nil
}

// Process 后台续期处理单条记录：长期未登录则删除，临近过期则刷新。
// 刷新业务失败累计 fail_count，达到上限删除；网络错误只释放租约，等下一轮。
func (m *Manager) Process(ctx context.Context, listed *model.UserAccessToken) error {
	now := m.now()
	if idle, due := m.classify(listed, now); !idle && !due {
		return nil
	}
	ok, err := m.store.AcquireLease(ctx, listed.Username, m.owner, now, now.Add(m.cfg.Lease))
	if err != nil || !ok {
		return err
	}
	// 扫描结果是取得租约前的快照：其他副本可能已刷新（旧 refresh_token 已作废）或删除，须按最新记录处理。
	row, err := m.store.Get(ctx, listed.Username)
	if err != nil {
		return errors.Join(err, m.store.ReleaseLease(ctx, listed.Username, m.owner))
	}
	if row == nil {
		return nil
	}
	idle, due := m.classify(row, now)
	if !idle && !due {
		return m.store.ReleaseLease(ctx, row.Username, m.owner)
	}
	if idle {
		m.logger.Info("user token idle, deleted", zap.String("username", row.Username))
		return m.store.DeleteOwned(ctx, row.Username, m.owner)
	}

	tok, err := m.refresh(ctx, row)
	if err == nil {
		err = m.save(ctx, row.Username, tok)
	}
	if err == nil {
		m.logger.Info("user token refreshed", zap.String("username", row.Username))
		return nil
	}
	m.logger.Warn("user token refresh failed", zap.String("username", row.Username), zap.Error(err))
	if !errors.Is(err, authapi.ErrBusiness) && !errors.Is(err, ErrUserMismatch) {
		return errors.Join(err, m.store.ReleaseLease(ctx, row.Username, m.owner))
	}
	failures, ferr := m.store.RecordFailure(ctx, row.Username, m.owner)
	if ferr != nil {
		return errors.Join(err, ferr)
	}
	if failures >= m.cfg.MaxRefreshFailures {
		m.logger.Warn("user token refresh keeps failing, deleted",
			zap.String("username", row.Username), zap.Int("fail_count", failures))
		return errors.Join(err, m.store.DeleteOwned(ctx, row.Username, m.owner))
	}
	return errors.Join(err, m.store.ReleaseLease(ctx, row.Username, m.owner))
}

// classify 判断记录是否长期未登录（idle）或令牌临近过期需续期（due）。
func (m *Manager) classify(row *model.UserAccessToken, now time.Time) (idle, due bool) {
	idle = row.LastSeenAt.Before(now.Add(-m.cfg.IdleTTL))
	due = row.HasToken() && row.ExpiresAt.Before(now.Add(m.cfg.RefreshBefore))
	return idle, due
}

func (m *Manager) refresh(ctx context.Context, row *model.UserAccessToken) (*authapi.Token, error) {
	refreshToken, err := m.enc.Decrypt(row.RefreshTokenCipher, row.EncryptionKeyID)
	if err != nil {
		return nil, fmt.Errorf("%w: decrypt refresh token: %w", authapi.ErrBusiness, err)
	}
	tok, err := m.api.Refresh(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	if tok.UserID != "" && tok.UserID != row.Username {
		return nil, ErrUserMismatch
	}
	return tok, nil
}

// save 加密写入令牌并释放租约。
func (m *Manager) save(ctx context.Context, username string, tok *authapi.Token) error {
	now := m.now()
	at, keyID, err := m.enc.Encrypt(tok.AccessToken)
	if err != nil {
		return fmt.Errorf("usertoken: encrypt access token: %w", err)
	}
	rt, rtKeyID, err := m.enc.Encrypt(tok.RefreshToken)
	if err == nil && rtKeyID != keyID {
		err = errors.New("key rotated during encryption")
	}
	if err != nil {
		return fmt.Errorf("usertoken: encrypt refresh token: %w", err)
	}
	return m.store.SaveToken(ctx, username, m.owner, store.TokenFields{
		AccessTokenCipher: at, RefreshTokenCipher: rt, EncryptionKeyID: keyID,
		ExpiresAt: now.Add(tok.ExpiresIn), RefreshedAt: now,
	})
}

// abandon 换取失败后放弃执行权：占位行删除，已有令牌的记录只释放租约。
func (m *Manager) abandon(ctx context.Context, username string, placeholder bool) {
	var err error
	if placeholder {
		err = m.store.DeleteOwned(ctx, username, m.owner)
	} else {
		err = m.store.ReleaseLease(ctx, username, m.owner)
	}
	if err != nil {
		m.logger.Warn("user token release lease failed", zap.String("username", username), zap.Error(err))
	}
}
