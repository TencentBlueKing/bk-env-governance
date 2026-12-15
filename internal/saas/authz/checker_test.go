package authz

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

// writeGatewayData 按 bkenv 平台网关真实格式（DataWrapperMarshaler）输出 {"data": ...}。
func writeGatewayData(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": payload})
}

// newBkenvPoster 使用与生产一致的 bkenv 出站客户端（Manager.Bkenv）。
func newBkenvPoster(t *testing.T, endpoint string) JSONPoster {
	t.Helper()
	cfg := config.Default().Upstream
	cfg.Bkenv.Endpoint = endpoint
	mgr, err := client.NewManager(cfg, "test")
	require.NoError(t, err)
	return mgr.Bkenv()
}

func TestBkenvCheckerAndHTTPStatusMapping(t *testing.T) {
	var receivedReq CheckRequest
	var receivedCookie, receivedReqID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/spaces/space-1/permissions/check", r.URL.Path)
		receivedCookie = r.Header.Get("Cookie")
		receivedReqID = r.Header.Get("X-Request-Id")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedReq))

		if receivedReq.Permission == "env:delete" {
			writeGatewayData(w, CheckResult{
				Allowed:      false,
				Role:         "viewer",
				DeniedReason: "viewer cannot delete environment",
			})
			return
		}
		writeGatewayData(w, CheckResult{
			Allowed: true,
			Role:    "admin",
		})
	}))
	defer srv.Close()

	checker, err := NewBkenvChecker(newBkenvPoster(t, srv.URL))
	require.NoError(t, err)

	ctx := auth.WithUser(context.Background(), &auth.User{Username: "sheenwang"})
	ctx = auth.WithCredential(ctx, auth.Credential{Cookie: "bk_ticket=t-1"})
	ctx = auth.WithRequestID(ctx, "req-xyz")

	// 1. 允许通过（UserID 自动从 context 补齐）
	err = checker.Ensure(ctx, CheckRequest{
		SpaceID:      "space-1",
		Permission:   "env:update",
		ResourceType: "environment",
		ResourceID:   "env-1",
	})
	require.NoError(t, err)
	// 回归：网关返回 {"data": {...}} 时必须正确剥壳，否则 Allowed 恒为 false。
	res, err := checker.Check(ctx, CheckRequest{SpaceID: "space-1", Permission: "env:update"})
	require.NoError(t, err)
	assert.True(t, res.Allowed)
	assert.Equal(t, "admin", res.Role)
	assert.Equal(t, "sheenwang", receivedReq.UserID)
	assert.Equal(t, "bk_ticket=t-1", receivedCookie)
	assert.Equal(t, "req-xyz", receivedReqID)

	// 2. 权限不足返回 ErrPermissionDenied（映射 403）
	err = checker.Ensure(ctx, CheckRequest{
		SpaceID:    "space-1",
		Permission: "env:delete",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrPermissionDenied)
	assert.Equal(t, http.StatusForbidden, HTTPStatus(err))

	// 3. 参数缺失返回 ErrBadRequest（映射 400）
	err = checker.Ensure(context.Background(), CheckRequest{Permission: "env:read"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBadRequest)
	assert.Equal(t, http.StatusBadRequest, HTTPStatus(err))

	// 4. 冲突与未知错误映射校验
	assert.Equal(t, http.StatusConflict, HTTPStatus(ErrConflict))
	assert.Equal(t, http.StatusBadGateway, HTTPStatus(errors.New("upstream timeout")))
	assert.Equal(t, http.StatusOK, HTTPStatus(nil))
}

type countingChecker struct {
	calls   int32
	allowed bool
}

func (c *countingChecker) Check(_ context.Context, _ CheckRequest) (*CheckResult, error) {
	atomic.AddInt32(&c.calls, 1)
	return &CheckResult{Allowed: c.allowed, Role: "operator"}, nil
}

func (c *countingChecker) Ensure(ctx context.Context, req CheckRequest) error {
	res, err := c.Check(ctx, req)
	if err != nil {
		return err
	}
	if !res.Allowed {
		return &DeniedError{Permission: req.Permission}
	}
	return nil
}

func TestCachedCheckerTTLAndInvalidate(t *testing.T) {
	delegate := &countingChecker{allowed: true}
	cached := NewCachedChecker(delegate, 30*time.Second)

	now := time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)
	cached.now = func() time.Time { return now }

	req := CheckRequest{
		SpaceID:    "space-1",
		UserID:     "alice",
		Permission: "env:read",
	}

	// 首次调用回源，第二次命中缓存
	require.NoError(t, cached.Ensure(context.Background(), req))
	require.NoError(t, cached.Ensure(context.Background(), req))
	assert.Equal(t, int32(1), atomic.LoadInt32(&delegate.calls))

	// 超过 TTL 后重新回源
	now = now.Add(31 * time.Second)
	require.NoError(t, cached.Ensure(context.Background(), req))
	assert.Equal(t, int32(2), atomic.LoadInt32(&delegate.calls))

	// 主动 Invalidate 后重新回源
	cached.Invalidate("space-1", "alice")
	require.NoError(t, cached.Ensure(context.Background(), req))
	assert.Equal(t, int32(3), atomic.LoadInt32(&delegate.calls))

	// InvalidateAll 清空后重新回源
	cached.InvalidateAll()
	delegate.allowed = false
	err := cached.Ensure(context.Background(), req)
	require.ErrorIs(t, err, ErrPermissionDenied)
	assert.Equal(t, int32(4), atomic.LoadInt32(&delegate.calls))
}
