package bksops

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const (
	// defaultCreateTaskQPS CreateTask 默认令牌桶速率。一次环境发布可能并行展开数十个
	// bksops Hook，全部直冲 CreateTask 会触发 bksops 侧资源策略限流。
	defaultCreateTaskQPS = 2

	// createTaskBackoffBase 限流重试的首次退避时长。
	createTaskBackoffBase = 2 * time.Second
	// createTaskBackoffMax 限流重试的退避上限。
	createTaskBackoffMax = 30 * time.Second
)

// ErrRateLimited 表示请求被 bksops 侧资源策略限流。此类失败基本未建出任务，
// 调用方退避后重试是安全的。
var ErrRateLimited = errors.New("bksops: rate limited")

// isRateLimitMessage 判断 bksops 返回的错误文案是否为资源策略限流。
// 覆盖网关文案 "API rate limit exceeded by resource strategy" 与 bksops 自身的
// velocitylimiter 流控；未命中的错误按原样返回，不做重试。
func isRateLimitMessage(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "rate limit") || strings.Contains(lower, "velocitylimiter")
}

// throttle 对 CreateTask 做令牌桶排队，并对限流错误退避重试。
// 重试预算由调用方 ctx 的截止时间界定（Hook 场景为 input.timeout，默认 30 分钟）。
type throttle struct {
	limiter *rate.Limiter
	// backoffBase 首次重试的退避时长，后续按指数增长。
	backoffBase time.Duration
}

func newThrottle(qps float64) *throttle {
	if qps <= 0 {
		qps = defaultCreateTaskQPS
	}
	return &throttle{
		limiter:     rate.NewLimiter(rate.Limit(qps), 1),
		backoffBase: createTaskBackoffBase,
	}
}

// do 取到令牌后执行 fn；fn 返回限流错误时退避后重试，其余错误直接返回。
// 若此前已因限流进入重试，后续在排队或请求途中耗尽 ctx 预算时仍保留 ErrRateLimited 语义。
func (t *throttle) do(ctx context.Context, fn func() error) error {
	for attempt := 0; ; attempt++ {
		if err := t.limiter.Wait(ctx); err != nil {
			if attempt > 0 {
				return fmt.Errorf("%w after %d attempts: %w", ErrRateLimited, attempt, err)
			}
			return err
		}
		err := fn()
		if !errors.Is(err, ErrRateLimited) {
			if attempt > 0 && ctx.Err() != nil &&
				(errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
				return fmt.Errorf("%w after %d attempts: %w", ErrRateLimited, attempt, err)
			}
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w after %d attempts: %w", ErrRateLimited, attempt+1, ctx.Err())
		case <-time.After(t.backoff(attempt)):
		}
	}
}

// backoff 返回第 attempt 次重试的退避时长：指数增长并封顶，
// 叠加 ±25% 抖动避免多个 Hook 同步重试再次撞限流。
func (t *throttle) backoff(attempt int) time.Duration {
	base := t.backoffBase
	if base <= 0 {
		base = createTaskBackoffBase
	}
	delay := createTaskBackoffMax
	if attempt < 16 {
		if shifted := base << attempt; shifted > 0 && shifted < createTaskBackoffMax {
			delay = shifted
		}
	}
	jitter := 1 + (rand.Float64()-0.5)/2 //nolint:gosec // 退避抖动无需密码学随机
	return time.Duration(float64(delay) * jitter)
}
