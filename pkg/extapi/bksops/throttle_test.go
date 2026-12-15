package bksops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestIsRateLimitMessage(t *testing.T) {
	cases := []struct {
		name string
		msg  string
		want bool
	}{
		{"网关资源策略", "API rate limit exceeded by resource strategy", true},
		{"大小写不敏感", "api Rate Limit exceeded", true},
		{"bksops 流控组件", "[3781000] velocitylimiter reject: cap_missions", true},
		{"普通业务失败", "template 77131 does not exist", false},
		{"空文案", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isRateLimitMessage(tc.msg))
		})
	}
}

// newTestThrottle 构造一个不排队、退避极短的限流器，避免拖慢单测。
func newTestThrottle() *throttle {
	return &throttle{
		limiter:     rate.NewLimiter(rate.Inf, 1),
		backoffBase: time.Millisecond,
	}
}

func TestThrottle_Do_NonRateLimitErrorNotRetried(t *testing.T) {
	var calls int32
	businessErr := errors.New("template does not exist")

	err := newTestThrottle().do(context.Background(), func() error {
		atomic.AddInt32(&calls, 1)
		return businessErr
	})

	require.ErrorIs(t, err, businessErr)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls), "非限流错误必须原样返回，不重试")
}

func TestThrottle_Do_RetriesUntilSuccess(t *testing.T) {
	var calls int32

	err := newTestThrottle().do(context.Background(), func() error {
		if atomic.AddInt32(&calls, 1) < 3 {
			return fmt.Errorf("%w: HTTP 429", ErrRateLimited)
		}
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls), "前两次限流后应退避重试并最终成功")
}

func TestThrottle_Do_GivesUpAtContextDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	err := newTestThrottle().do(ctx, func() error {
		return fmt.Errorf("%w: HTTP 429", ErrRateLimited)
	})

	require.ErrorIs(t, err, ErrRateLimited)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "attempts", "放弃时应带上已尝试次数便于定位")
}

func TestThrottle_Do_PreservesRateLimitErrorWhenRetryHitsContextError(t *testing.T) {
	t.Run("重试请求途中耗尽上下文预算仍保留限流语义", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		var calls int32
		err := newTestThrottle().do(ctx, func() error {
			if atomic.AddInt32(&calls, 1) == 1 {
				return fmt.Errorf("%w: HTTP 429", ErrRateLimited)
			}
			cancel()
			return fmt.Errorf("Post \"http://sops/create_task\": %w", context.DeadlineExceeded)
		})

		require.ErrorIs(t, err, ErrRateLimited)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Contains(t, err.Error(), "after 1 attempts")
	})

	t.Run("重试令牌排队阶段耗尽上下文预算仍保留限流语义", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		th := &throttle{
			// QPS=1，桶容量 1：首轮立即拿到令牌，次轮 Wait 需要 1s > 40ms，立即报错返回
			limiter:     rate.NewLimiter(1, 1),
			backoffBase: time.Millisecond,
		}
		err := th.do(ctx, func() error {
			return fmt.Errorf("%w: HTTP 429", ErrRateLimited)
		})

		require.ErrorIs(t, err, ErrRateLimited)
		assert.Contains(t, err.Error(), "after 1 attempts")
	})

	t.Run("首轮排队或首轮请求超时且从未被限流时不误标为限流错误", func(t *testing.T) {
		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		err := newTestThrottle().do(canceledCtx, func() error {
			return nil
		})
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrRateLimited)

		reqCtx, reqCancel := context.WithCancel(context.Background())
		defer reqCancel()
		err = newTestThrottle().do(reqCtx, func() error {
			reqCancel()
			return fmt.Errorf("Post \"http://sops/create_task\": %w", context.DeadlineExceeded)
		})
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrRateLimited)
	})
}

func TestThrottle_Backoff_GrowsAndCaps(t *testing.T) {
	th := newThrottle(1)

	// 抖动为 ±25%，用区间断言。
	assert.InDelta(t, float64(createTaskBackoffBase), float64(th.backoff(0)),
		float64(createTaskBackoffBase)*0.25)
	assert.InDelta(t, float64(createTaskBackoffBase*4), float64(th.backoff(2)),
		float64(createTaskBackoffBase*4)*0.25)
	assert.InDelta(t, float64(createTaskBackoffMax), float64(th.backoff(20)),
		float64(createTaskBackoffMax)*0.25)
}

func TestNewThrottle_NonPositiveQPSFallsBackToDefault(t *testing.T) {
	assert.Equal(t, rate.Limit(defaultCreateTaskQPS), newThrottle(0).limiter.Limit())
	assert.Equal(t, rate.Limit(defaultCreateTaskQPS), newThrottle(-1).limiter.Limit())
	assert.Equal(t, rate.Limit(5), newThrottle(5).limiter.Limit())
}

// ---------------------------------------------------------------------------
// client.CreateTask 与限流的联动
// ---------------------------------------------------------------------------

// newCreateTaskServer 启动一个只处理 create_task 的桩服务，按 handler 返回内容。
func newCreateTaskServer(t *testing.T, calls *int32, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestClient(t *testing.T, url string) *client {
	t.Helper()
	c, ok := NewClient(&Config{APIURL: url, AppCode: "app", AppSecret: "secret"}, nil).(*client)
	require.True(t, ok)
	c.createTask = newTestThrottle()
	return c
}

func TestClient_CreateTask_HTTP429IsRateLimited(t *testing.T) {
	var calls int32
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	srv := newCreateTaskServer(t, &calls, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"result":false,"message":"API rate limit exceeded by resource strategy"}`))
		if atomic.LoadInt32(&calls) >= 3 {
			cancel()
		}
	})

	_, err := newTestClient(t, srv.URL).CreateTask(ctx,
		&CreateTaskPathParas{BkBizID: "132", TemplateID: "77131", Operator: "alice"},
		&CreateTaskRequest{TaskName: "next3-init"},
	)

	require.ErrorIs(t, err, ErrRateLimited)
	assert.Greater(t, atomic.LoadInt32(&calls), int32(1), "429 应被持续重试直到预算耗尽")
}

func TestClient_CreateTask_ResourceStrategyMessageIsRateLimited(t *testing.T) {
	var calls int32
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	srv := newCreateTaskServer(t, &calls, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":false,"message":"API rate limit exceeded by resource strategy"}`))
		if atomic.LoadInt32(&calls) >= 3 {
			cancel()
		}
	})

	_, err := newTestClient(t, srv.URL).CreateTask(ctx,
		&CreateTaskPathParas{BkBizID: "132", TemplateID: "77131", Operator: "alice"},
		&CreateTaskRequest{},
	)

	require.ErrorIs(t, err, ErrRateLimited)
	assert.Greater(t, atomic.LoadInt32(&calls), int32(1))
}

func TestClient_CreateTask_BusinessFailureNotRetried(t *testing.T) {
	var calls int32
	srv := newCreateTaskServer(t, &calls, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":false,"message":"template 77131 does not exist"}`))
	})

	_, err := newTestClient(t, srv.URL).CreateTask(context.Background(),
		&CreateTaskPathParas{BkBizID: "132", TemplateID: "77131", Operator: "alice"},
		&CreateTaskRequest{},
	)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRateLimited)
	assert.Contains(t, err.Error(), "does not exist")
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls), "业务失败不应重试")
}

func TestClient_CreateTask_RecoversAfterRateLimit(t *testing.T) {
	var calls int32
	srv := newCreateTaskServer(t, &calls, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.LoadInt32(&calls) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"result":false,"message":"rate limit"}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":true,"data":{"task_id":154192222,"task_url":"http://sops/154192222"}}`))
	})

	resp, err := newTestClient(t, srv.URL).CreateTask(context.Background(),
		&CreateTaskPathParas{BkBizID: "132", TemplateID: "77131", Operator: "alice"},
		&CreateTaskRequest{},
	)

	require.NoError(t, err)
	require.NotNil(t, resp.Data)
	assert.Equal(t, 154192222, resp.Data.TaskID)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls))
}
