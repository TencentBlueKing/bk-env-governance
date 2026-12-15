package usertoken

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	store "github.com/Tencent/bk-env-governance/pkg/store/usertoken"
)

var t0 = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type apiCall struct {
	Op, Username, Secret string
}

// fakeAPI 按用户名签发递增的令牌；可注入错误与 user_id。
type fakeAPI struct {
	mu      sync.Mutex
	calls   []apiCall
	seq     int
	err     error
	userID  string
	expires time.Duration
	block   chan struct{}
}

func (f *fakeAPI) issue(op, username, secret string) (*authapi.Token, error) {
	f.mu.Lock()
	block := f.block
	f.calls = append(f.calls, apiCall{Op: op, Username: username, Secret: secret})
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	f.seq++
	userID := username
	if f.userID != "" {
		userID = f.userID
	}
	expires := f.expires
	if expires == 0 {
		expires = 180 * 24 * time.Hour
	}
	return &authapi.Token{
		AccessToken:  "secret-at-" + string(rune('0'+f.seq)),
		RefreshToken: "secret-rt-" + string(rune('0'+f.seq)),
		ExpiresIn:    expires,
		UserID:       userID,
	}, nil
}

func (f *fakeAPI) Exchange(_ context.Context, username, ticket string) (*authapi.Token, error) {
	return f.issue("exchange", username, ticket)
}

func (f *fakeAPI) Refresh(_ context.Context, refreshToken string) (*authapi.Token, error) {
	return f.issue("refresh", "", refreshToken)
}

func (f *fakeAPI) Calls() []apiCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]apiCall(nil), f.calls...)
}

func (f *fakeAPI) SetErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

type harness struct {
	db    *gorm.DB
	store store.Store
	api   *fakeAPI
	clock *fakeClock
	enc   crypto.EncryptionService
	logs  *observer.ObservedLogs
	log   *zap.Logger
	cfg   Config
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.UserAccessToken{}))
	core, logs := observer.New(zapcore.DebugLevel)
	h := &harness{
		db: db, store: store.NewMySQLStore(db), api: &fakeAPI{}, clock: &fakeClock{now: t0},
		enc: crypto.NewSimpleEncryption(), logs: logs, log: zap.New(core),
		cfg: Config{
			Lease: 2 * time.Minute, RefreshBefore: 7 * 24 * time.Hour, IdleTTL: 90 * 24 * time.Hour,
			MaxRefreshFailures: 3,
		},
	}
	return h
}

func (h *harness) manager(owner string) *Manager {
	return NewManager(h.store, h.api, h.enc, h.cfg, h.log,
		WithOwner(owner), WithClock(h.clock.Now))
}

func (h *harness) row(t *testing.T, username string) *model.UserAccessToken {
	t.Helper()
	row, err := h.store.Get(context.Background(), username)
	require.NoError(t, err)
	return row
}

// assertNoSecretsLogged 日志中不得出现令牌与 ticket（均以 secret- 开头）。
func (h *harness) assertNoSecretsLogged(t *testing.T) {
	t.Helper()
	for _, e := range h.logs.All() {
		require.NotContains(t, e.Message, "secret-")
		for k, v := range e.ContextMap() {
			require.NotContains(t, k+"="+fmt.Sprint(v), "secret-", e.Message)
		}
	}
}
