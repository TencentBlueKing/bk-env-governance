package usertoken

import (
	"context"
	"sync"
	"time"

	"go-micro.dev/v5/server"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// 节流表超过该规模时清理过期条目。
const throttleSweepSize = 4096

// ObserverConfig 登录观察参数。
type ObserverConfig struct {
	Enabled bool
	// Throttle 同一用户在本副本内的处理间隔
	Throttle time.Duration
	// MaxConcurrent 同时进行的换取上限，满时丢弃
	MaxConcurrent int
	// Timeout 单次处理超时
	Timeout time.Duration
}

// ObserveFunc 处理一次网页登录观察，通常为 Manager.Observe。
type ObserveFunc func(ctx context.Context, username, ticket string) error

// Observer 从请求 metadata 中观察 bk_ticket 登录态，异步触发令牌换取，不影响原请求。
type Observer struct {
	cfg     ObserverConfig
	observe ObserveFunc
	logger  *zap.Logger
	now     func() time.Time
	sem     chan struct{}
	wg      sync.WaitGroup

	mu   sync.Mutex
	seen map[string]time.Time
}

// ObserverOption 覆盖 Observer 默认值。
type ObserverOption func(*Observer)

// WithObserverClock 覆盖时钟。
func WithObserverClock(now func() time.Time) ObserverOption {
	return func(o *Observer) { o.now = now }
}

// NewObserver 构造 Observer。
func NewObserver(cfg ObserverConfig, observe ObserveFunc, logger *zap.Logger, opts ...ObserverOption) *Observer {
	if logger == nil {
		logger = zap.NewNop()
	}
	if cfg.MaxConcurrent < 1 {
		cfg.MaxConcurrent = 1
	}
	o := &Observer{
		cfg: cfg, observe: observe, logger: logger, now: time.Now,
		sem: make(chan struct{}, cfg.MaxConcurrent), seen: map[string]time.Time{},
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// Wrapper 返回 go-micro HandlerWrapper，应挂在 AuthWrapper 之后。
func (o *Observer) Wrapper() server.HandlerWrapper {
	return func(next server.HandlerFunc) server.HandlerFunc {
		return func(ctx context.Context, req server.Request, rsp interface{}) error {
			if o.cfg.Enabled {
				o.maybeObserve(ctx)
			}
			return next(ctx, req, rsp)
		}
	}
}

// Wait 等待进行中的异步处理结束。
func (o *Observer) Wait() {
	o.wg.Wait()
}

func (o *Observer) maybeObserve(ctx context.Context) {
	userAuth := auth.UserAuthFromContext(ctx)
	if userAuth.Username == "" || userAuth.Cred.Type != auth.CredTypeBkTicket {
		return
	}
	username, ticket := userAuth.Username, userAuth.Cred.Value
	if !o.allow(username) {
		return
	}
	select {
	case o.sem <- struct{}{}:
	default:
		o.forget(username)
		o.logger.Debug("user token observe dropped: concurrency limit", zap.String("username", username))
		return
	}
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		defer func() { <-o.sem }()
		ctx, cancel := context.WithTimeout(context.Background(), o.cfg.Timeout)
		defer cancel()
		if err := o.observe(ctx, username, ticket); err != nil {
			o.logger.Warn("user token observe failed", zap.String("username", username), zap.Error(err))
		}
	}()
}

// allow 节流窗口内同一用户只放行一次。
func (o *Observer) allow(username string) bool {
	now := o.now()
	o.mu.Lock()
	defer o.mu.Unlock()
	if last, ok := o.seen[username]; ok && now.Sub(last) < o.cfg.Throttle {
		return false
	}
	if len(o.seen) >= throttleSweepSize {
		for name, last := range o.seen {
			if now.Sub(last) >= o.cfg.Throttle {
				delete(o.seen, name)
			}
		}
	}
	o.seen[username] = now
	return true
}

func (o *Observer) forget(username string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.seen, username)
}
