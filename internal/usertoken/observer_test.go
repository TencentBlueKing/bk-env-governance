package usertoken

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go-micro.dev/v5/codec"
	"go-micro.dev/v5/server"
	"google.golang.org/grpc/metadata"
)

type fakeRequest struct{}

func (fakeRequest) Service() string           { return "EnvironmentService" }
func (fakeRequest) Method() string            { return "EnvironmentService.ListEnvironments" }
func (fakeRequest) Endpoint() string          { return "EnvironmentService.ListEnvironments" }
func (fakeRequest) ContentType() string       { return "application/grpc" }
func (fakeRequest) Header() map[string]string { return nil }
func (fakeRequest) Body() interface{}         { return nil }
func (fakeRequest) Read() ([]byte, error)     { return nil, nil }
func (fakeRequest) Codec() codec.Reader       { return nil }
func (fakeRequest) Stream() bool              { return false }

var _ server.Request = fakeRequest{}

type observed struct {
	Username, Ticket string
}

type recorder struct {
	mu    sync.Mutex
	calls []observed
	block chan struct{}
	err   error
	ctxOK []bool
}

func (r *recorder) observe(ctx context.Context, username, ticket string) error {
	if r.block != nil {
		<-r.block
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, observed{username, ticket})
	_, hasDeadline := ctx.Deadline()
	r.ctxOK = append(r.ctxOK, ctx.Err() == nil && hasDeadline)
	return r.err
}

func (r *recorder) Calls() []observed {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]observed(nil), r.calls...)
}

func reqCtx(username, credType, credValue string) context.Context {
	md := metadata.Pairs("x-user-name", username)
	if credType != "" {
		md.Append("x-user-credential-type", credType)
		md.Append("x-user-credential-value", credValue)
	}
	return metadata.NewIncomingContext(context.Background(), md)
}

func newTestObserver(rec *recorder, clock *fakeClock, mutate ...func(*ObserverConfig)) *Observer {
	cfg := ObserverConfig{Enabled: true, Throttle: time.Hour, MaxConcurrent: 4, Timeout: time.Second}
	for _, m := range mutate {
		m(&cfg)
	}
	return NewObserver(cfg, rec.observe, nil, WithObserverClock(clock.Now))
}

func call(t *testing.T, o *Observer, ctx context.Context, handlerErr error) error {
	t.Helper()
	h := o.Wrapper()(func(context.Context, server.Request, interface{}) error { return handlerErr })
	return h(ctx, fakeRequest{}, nil)
}

func TestObserver_OnlyBkTicketTriggers(t *testing.T) {
	rec := &recorder{}
	o := newTestObserver(rec, &fakeClock{now: t0})

	require.NoError(t, call(t, o, reqCtx("alice", "bk_token", "secret-x"), nil))
	require.NoError(t, call(t, o, reqCtx("alice", "access_token", "secret-x"), nil))
	require.NoError(t, call(t, o, reqCtx("alice", "", ""), nil))
	require.NoError(t, call(t, o, reqCtx("", "bk_ticket", "secret-x"), nil))
	require.NoError(t, call(t, o, context.Background(), nil))
	o.Wait()
	assert.Empty(t, rec.Calls())

	require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "secret-ticket"), nil))
	o.Wait()
	assert.Equal(t, []observed{{"alice", "secret-ticket"}}, rec.Calls())
}

func TestObserver_ThrottlesPerUser(t *testing.T) {
	rec := &recorder{}
	clock := &fakeClock{now: t0}
	o := newTestObserver(rec, clock)

	for range 3 {
		require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "t"), nil))
	}
	require.NoError(t, call(t, o, reqCtx("bob", "bk_ticket", "t"), nil))
	o.Wait()
	assert.Len(t, rec.Calls(), 2, "节流窗口内同一用户只处理一次")

	clock.Advance(time.Hour + time.Second)
	require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "t"), nil))
	o.Wait()
	assert.Len(t, rec.Calls(), 3)
}

func TestObserver_DropsWhenConcurrencyFullWithoutBlocking(t *testing.T) {
	rec := &recorder{block: make(chan struct{})}
	o := newTestObserver(rec, &fakeClock{now: t0}, func(c *ObserverConfig) { c.MaxConcurrent = 1 })

	require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "t"), nil))
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = call(t, o, reqCtx("bob", "bk_ticket", "t"), nil)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("并发已满时请求被阻塞")
	}
	close(rec.block)
	o.Wait()
	assert.Equal(t, []observed{{"alice", "t"}}, rec.Calls())

	require.NoError(t, call(t, o, reqCtx("bob", "bk_ticket", "t"), nil))
	o.Wait()
	assert.Len(t, rec.Calls(), 2, "被丢弃的用户不计入节流，下次请求重试")
}

func TestObserver_DoesNotAffectHandlerResult(t *testing.T) {
	rec := &recorder{err: errors.New("exchange failed")}
	o := newTestObserver(rec, &fakeClock{now: t0})
	handlerErr := errors.New("handler error")

	require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "t"), nil))
	require.ErrorIs(t, call(t, o, reqCtx("bob", "bk_ticket", "t"), handlerErr), handlerErr)
	o.Wait()
	assert.Len(t, rec.Calls(), 2)
}

func TestObserver_UsesDetachedContextWithTimeout(t *testing.T) {
	rec := &recorder{block: make(chan struct{})}
	o := newTestObserver(rec, &fakeClock{now: t0})
	ctx, cancel := context.WithCancel(reqCtx("alice", "bk_ticket", "t"))

	require.NoError(t, call(t, o, ctx, nil))
	cancel()
	close(rec.block)
	o.Wait()
	require.Len(t, rec.ctxOK, 1)
	assert.True(t, rec.ctxOK[0], "请求结束不应取消异步换取，且应带超时")
}

func TestObserver_DisabledDoesNothing(t *testing.T) {
	rec := &recorder{}
	o := newTestObserver(rec, &fakeClock{now: t0}, func(c *ObserverConfig) { c.Enabled = false })

	require.NoError(t, call(t, o, reqCtx("alice", "bk_ticket", "t"), nil))
	o.Wait()
	assert.Empty(t, rec.Calls())
}
