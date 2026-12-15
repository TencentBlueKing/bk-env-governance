package client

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
	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

func TestClientDirectModeContextPropagationAndRetry(t *testing.T) {
	var attempts int32
	var gotCookie, gotAuth, gotReqID, gotCustom string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		gotCookie = r.Header.Get("Cookie")
		gotAuth = r.Header.Get("Authorization")
		gotReqID = r.Header.Get("X-Request-Id")
		gotCustom = r.Header.Get("X-Custom")

		if r.Method == http.MethodGet && n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"TEMP","message":"try again"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer srv.Close()

	c, err := New(Options{
		ServiceName:   "bkenv",
		Mode:          config.UpstreamModeDirect,
		Endpoint:      srv.URL,
		Retries:       2,
		RetryBackoff:  2 * time.Millisecond,
		StaticHeaders: map[string]string{"X-Custom": "yes"},
		Credential:    config.CredentialForward,
	})
	require.NoError(t, err)
	assert.Equal(t, "bkenv", c.ServiceName())
	assert.Equal(t, config.UpstreamModeDirect, c.Mode())

	ctx := auth.WithCredential(context.Background(), auth.Credential{
		Cookie:        "bk_ticket=t-1",
		Authorization: "Bearer tok",
	})
	ctx = auth.WithRequestID(ctx, "req-123")

	var out map[string]string
	require.NoError(t, c.GetJSON(ctx, "/api/v1/spaces", &out))
	assert.Equal(t, "ok", out["status"])
	assert.Equal(t, int32(2), atomic.LoadInt32(&attempts))
	assert.Equal(t, "bk_ticket=t-1", gotCookie)
	assert.Equal(t, "Bearer tok", gotAuth)
	assert.Equal(t, "req-123", gotReqID)
	assert.Equal(t, "yes", gotCustom)

	// PUT / DELETE / POST 正常路径
	require.NoError(t, c.PostJSON(ctx, "/api/v1/spaces", map[string]string{"name": "s1"}, &out))
	require.NoError(t, c.PutJSON(ctx, "/api/v1/spaces/1", map[string]string{"name": "s1"}, &out))
	require.NoError(t, c.DeleteJSON(ctx, "/api/v1/spaces/1", nil, &out))
}

func TestClientAPIGWModeInjectsHeadersAndParsesErrors(t *testing.T) {
	var gotBkapiAuth, gotBkenvAuth, gotUA, gotCookie string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBkapiAuth = r.Header.Get("X-Bkapi-Authorization")
		gotBkenvAuth = r.Header.Get("X-Bkenvapi-Authorization")
		gotUA = r.Header.Get("User-Agent")
		gotCookie = r.Header.Get("Cookie")

		switch r.URL.Path {
		case "/nested-error":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"ALREADY_EXISTS","message":"env already exists"}}`))
		case "/flat-error":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":40001,"message":"invalid param"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()

	c, err := New(Options{
		ServiceName: "bkenv",
		Mode:        config.UpstreamModeAPIGW,
		Endpoint:    srv.URL,
		APIGW: config.APIGWConfig{
			AppCode:   "bkenv-saas",
			AppSecret: "sec-123",
		},
		UserAgent:  "bkenv-saas/v1.0.0",
		Credential: config.CredentialForward,
	})
	require.NoError(t, err)

	ctx := auth.WithCredential(context.Background(), auth.Credential{
		TicketKey:   "bk_ticket",
		TicketValue: "ticket-xyz",
		Cookie:      "bk_ticket=ticket-xyz",
	})

	var out map[string]bool
	require.NoError(t, c.GetJSON(ctx, "/ok", &out))
	assert.True(t, out["ok"])
	assert.Empty(t, gotCookie)
	assert.Equal(t, "bkenv-saas/v1.0.0", gotUA)
	assert.Contains(t, gotBkapiAuth, `"bk_app_code":"bkenv-saas"`)
	assert.Contains(t, gotBkapiAuth, `"bk_ticket":"ticket-xyz"`)
	assert.Contains(t, gotBkenvAuth, `"bk_ticket":"ticket-xyz"`)

	// 解析嵌套错误格式
	err = c.PostJSON(ctx, "/nested-error", map[string]string{"name": "demo"}, nil)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "ALREADY_EXISTS", apiErr.Code)
	assert.Equal(t, "env already exists", apiErr.Message)
	assert.Contains(t, apiErr.Error(), "ALREADY_EXISTS")

	// 解析平铺错误格式
	err = c.PostJSON(ctx, "/flat-error", map[string]string{"name": "demo"}, nil)
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "40001", apiErr.Code)
	assert.Equal(t, "invalid param", apiErr.Message)
}

// capturedHeaders 记录上游收到的与用户凭证相关的请求头。
type capturedHeaders struct {
	cookie, authorization, bkapiAuth, bkenvAuth string
}

func newCaptureServer(t *testing.T, got *capturedHeaders) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.cookie = r.Header.Get("Cookie")
		got.authorization = r.Header.Get("Authorization")
		got.bkapiAuth = r.Header.Get("X-Bkapi-Authorization")
		got.bkenvAuth = r.Header.Get("X-Bkenvapi-Authorization")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClientCredentialPolicies(t *testing.T) {
	ctx := auth.WithCredential(context.Background(), auth.Credential{
		TicketKey:     "bk_ticket",
		TicketValue:   "ticket-xyz",
		BkUID:         "alice",
		Cookie:        "bk_ticket=ticket-xyz; bk_uid=alice; other_session=secret",
		Authorization: "Bearer user-jwt",
	})
	apigwCfg := config.APIGWConfig{AppCode: "bkenv-saas", AppSecret: "sec-123"}

	t.Run("外部服务默认不携带任何用户凭证", func(t *testing.T) {
		var got capturedHeaders
		srv := newCaptureServer(t, &got)
		c, err := New(Options{ServiceName: "cmdb", Endpoint: srv.URL})
		require.NoError(t, err)

		require.NoError(t, c.GetJSON(ctx, "/x", nil))
		assert.Empty(t, got.cookie)
		assert.Empty(t, got.authorization)
		assert.Empty(t, got.bkenvAuth)
	})

	t.Run("bk_ticket 策略直连时只发登录票据", func(t *testing.T) {
		var got capturedHeaders
		srv := newCaptureServer(t, &got)
		c, err := New(Options{ServiceName: "cmdb", Endpoint: srv.URL, Credential: config.CredentialTicket})
		require.NoError(t, err)

		require.NoError(t, c.GetJSON(ctx, "/x", nil))
		assert.Equal(t, "bk_ticket=ticket-xyz; bk_uid=alice", got.cookie)
		assert.NotContains(t, got.cookie, "other_session")
		assert.Empty(t, got.authorization)
	})

	t.Run("外部 apigw 服务默认只带应用身份", func(t *testing.T) {
		var got capturedHeaders
		srv := newCaptureServer(t, &got)
		c, err := New(Options{
			ServiceName: "bk_sops", Mode: config.UpstreamModeAPIGW, Endpoint: srv.URL, APIGW: apigwCfg,
		})
		require.NoError(t, err)

		require.NoError(t, c.GetJSON(ctx, "/x", nil))
		assert.Contains(t, got.bkapiAuth, `"bk_app_code":"bkenv-saas"`)
		assert.NotContains(t, got.bkapiAuth, "ticket-xyz")
		assert.Empty(t, got.bkenvAuth)
		assert.Empty(t, got.cookie)
	})

	t.Run("外部 apigw 服务 bk_ticket 策略不发 bkenv 专用透传头", func(t *testing.T) {
		var got capturedHeaders
		srv := newCaptureServer(t, &got)
		c, err := New(Options{
			ServiceName: "bk_sops", Mode: config.UpstreamModeAPIGW, Endpoint: srv.URL,
			APIGW: apigwCfg, Credential: config.CredentialTicket,
		})
		require.NoError(t, err)

		require.NoError(t, c.GetJSON(ctx, "/x", nil))
		assert.Contains(t, got.bkapiAuth, `"bk_ticket":"ticket-xyz"`)
		assert.Empty(t, got.bkenvAuth)
		assert.Empty(t, got.cookie)
	})

	t.Run("非法策略构造失败", func(t *testing.T) {
		_, err := New(Options{ServiceName: "cmdb", Endpoint: "https://cmdb.example.com", Credential: "cookie"})
		require.Error(t, err)
	})
}

func TestManagerCredentialAndUnwrapDefaults(t *testing.T) {
	var bkenvGot, extGot capturedHeaders
	bkenvSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bkenvGot.cookie = r.Header.Get("Cookie")
		// 模拟 bkenv 平台网关 DataWrapperMarshaler 的真实返回格式。
		_, _ = w.Write([]byte(`{"data":{"allowed":true,"role":"admin"}}`))
	}))
	defer bkenvSrv.Close()
	extSrv := newCaptureServer(t, &extGot)

	cfg := config.Default().Upstream
	cfg.Bkenv.Endpoint = bkenvSrv.URL
	cfg.Services["cmdb"] = config.ExternalServiceConfig{Endpoint: extSrv.URL}
	mgr, err := NewManager(cfg, "v1")
	require.NoError(t, err)

	ctx := auth.WithCredential(context.Background(), auth.Credential{
		TicketKey: "bk_ticket", TicketValue: "t-1", Cookie: "bk_ticket=t-1",
	})

	// bkenv：转发登录 Cookie，并剥掉 {"data": ...} 包装。
	var out struct {
		Allowed bool   `json:"allowed"`
		Role    string `json:"role"`
	}
	require.NoError(t, mgr.Bkenv().PostJSON(ctx, "/api/v1/spaces/s1/permissions/check", map[string]string{}, &out))
	assert.True(t, out.Allowed)
	assert.Equal(t, "admin", out.Role)
	assert.Equal(t, "bk_ticket=t-1", bkenvGot.cookie)

	// 外部服务：未配置 credential 时不携带任何用户凭证。
	cmdb, ok := mgr.Service("cmdb")
	require.True(t, ok)
	require.NoError(t, cmdb.GetJSON(ctx, "/x", nil))
	assert.Empty(t, extGot.cookie)

	// 外部服务配置 forward 必须被拒绝。
	cfg.Services["cmdb"] = config.ExternalServiceConfig{Endpoint: extSrv.URL, Credential: config.CredentialForward}
	_, err = NewManager(cfg, "v1")
	require.Error(t, err)
}

func TestDecodeSuccessBody(t *testing.T) {
	var out map[string]any
	require.NoError(t, decodeSuccessBody([]byte(`{"data":{"a":1}}`), &out, true))
	assert.Equal(t, map[string]any{"a": float64(1)}, out)

	out = nil
	require.NoError(t, decodeSuccessBody([]byte(`{"a":1}`), &out, true))
	assert.Equal(t, map[string]any{"a": float64(1)}, out)

	out = nil
	require.NoError(t, decodeSuccessBody([]byte(`{"data":{"a":1}}`), &out, false))
	assert.Contains(t, out, "data")

	require.NoError(t, decodeSuccessBody(nil, &out, true))
	require.NoError(t, decodeSuccessBody([]byte(`{"a":1}`), nil, true))
	require.Error(t, decodeSuccessBody([]byte(`not-json`), &out, true))
}

func TestManagerAndValidationErrors(t *testing.T) {
	_, err := New(Options{ServiceName: "bad"})
	require.Error(t, err)

	_, err = New(Options{
		ServiceName: "bad-apigw",
		Mode:        config.UpstreamModeAPIGW,
		Endpoint:    "https://apigw.example.com",
	})
	require.Error(t, err)

	cfg := config.Default().Upstream
	cfg.Bkenv.Endpoint = "http://127.0.0.1:8080"
	cfg.Services["bk_sops"] = config.ExternalServiceConfig{
		Mode:     config.UpstreamModeDirect,
		Endpoint: "https://sops.example.com",
		Headers:  map[string]string{"X-App": "sops"},
	}
	cfg.Services["cmdb"] = config.ExternalServiceConfig{
		Endpoint: "https://cmdb.example.com",
	}

	mgr, err := NewManager(cfg, "v1.2.3")
	require.NoError(t, err)
	require.NotNil(t, mgr.Bkenv())
	assert.Equal(t, []string{"bk_sops", "cmdb"}, mgr.ServiceNames())

	sops, ok := mgr.Service("bk_sops")
	require.True(t, ok)
	assert.Equal(t, "bk_sops", sops.ServiceName())

	_, ok = mgr.Service("nonexistent")
	assert.False(t, ok)

	// 验证上下文取消中断重试
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = waitBackoff(ctx, time.Second)
	assert.True(t, errors.Is(err, context.Canceled))
}

func TestParseAPIErrorStringError(t *testing.T) {
	apiErr := parseAPIError("bkenv", http.StatusServiceUnavailable, []byte(`{"error":"平台未配置制品仓库服务"}`))
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.Equal(t, "bkenv", apiErr.Service)
	assert.Empty(t, apiErr.Code)
	assert.Equal(t, "平台未配置制品仓库服务", apiErr.Message)
}
