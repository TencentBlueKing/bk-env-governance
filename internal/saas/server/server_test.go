package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/handler"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
)

func setupTestServer(t *testing.T, gatewayURL string, mutate ...func(*config.Config)) (*Server, string) {
	t.Helper()

	staticDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(staticDir, "index.html"),
		[]byte("<!doctype html><html><body>bkenv-spa</body></html>"),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(staticDir, "assets", "app.js"),
		[]byte("console.log('ok');"),
		0o600,
	))

	cfg := config.Default()
	cfg.Static.Dir = staticDir
	cfg.Upstream.Bkenv.Mode = config.UpstreamModeDirect
	cfg.Upstream.Bkenv.Endpoint = gatewayURL
	cfg.FrontendEnv = config.FrontendEnvConfig{
		BKAPIURL:      "",
		BKLoginURL:    "https://login.example.com",
		BKEnableLogin: "true",
		BKUserWebURL:  "https://user.example.com",
	}
	cfg.Upstream.Services["bk_sops"] = config.ExternalServiceConfig{
		Endpoint: "https://sops.example.com",
	}
	for _, fn := range mutate {
		fn(cfg)
	}

	srv, err := New(cfg, nil)
	require.NoError(t, err)
	return srv, staticDir
}

func TestServerHealthAndMetaEndpoints(t *testing.T) {
	srv, _ := setupTestServer(t, "http://127.0.0.1:8080")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("X-Request-Id"))
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"bkenv_mode":"direct"`)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/meta", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	var meta map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
	assert.Equal(t, "bkenv-saas", meta["service"])
	assert.Equal(t, "direct", meta["bkenv_mode"])

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/unknown", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestServerRuntimeEnvJS(t *testing.T) {
	srv, _ := setupTestServer(t, "http://127.0.0.1:8080")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/__env.js", nil)
	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/javascript")

	body := rec.Body.String()
	assert.True(t, strings.HasPrefix(body, "window.__ENV__ = "))
	rawJSON := strings.TrimSuffix(strings.TrimPrefix(body, "window.__ENV__ = "), ";\n")

	var envMap map[string]string
	require.NoError(t, json.Unmarshal([]byte(rawJSON), &envMap))
	assert.Equal(t, "", envMap["BK_API_URL"])
	assert.Equal(t, "https://login.example.com", envMap["BK_LOGIN_URL"])
	assert.Equal(t, "true", envMap["BK_ENABLE_LOGIN"])
	assert.Equal(t, "https://user.example.com", envMap["BK_USER_WEB_URL"])
	assert.Equal(t, "bkenv_csrftoken", envMap["BK_CSRF_COOKIE_NAME"])
	assert.Equal(t, "X-CSRFToken", envMap["BK_CSRF_HEADER_NAME"])
	// 未开启 CSRF 时不下发令牌 Cookie
	assert.Empty(t, rec.Result().Cookies())
}

// TestServerCSRFTokenFlow 模拟前端行为：加载 /__env.js 拿到令牌 Cookie 与头名，
// 再把 Cookie 值写入请求头发起写请求。
func TestServerCSRFTokenFlow(t *testing.T) {
	var gatewayHits int
	fakeGateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		gatewayHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	defer fakeGateway.Close()

	srv, _ := setupTestServer(t, fakeGateway.URL, func(c *config.Config) {
		c.Auth.CSRFEnabled = true
		c.Auth.CSRFCookieName = "custom_csrf"
		c.Auth.CSRFHeaderName = "X-Custom-CSRF"
	})

	// 1. 加载 /__env.js：下发令牌 Cookie，并告知前端 Cookie 名与请求头名
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__env.js", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"BK_CSRF_COOKIE_NAME":"custom_csrf"`)
	assert.Contains(t, rec.Body.String(), `"BK_CSRF_HEADER_NAME":"X-Custom-CSRF"`)

	var token *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "custom_csrf" {
			token = c
		}
	}
	require.NotNil(t, token, "开启 CSRF 时 /__env.js 必须下发令牌 Cookie")
	require.NotEmpty(t, token.Value)
	assert.False(t, token.HttpOnly, "前端需要读取该 Cookie，不能设置 HttpOnly")

	// 已有令牌时不重复下发，避免并发请求之间令牌不一致
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/__env.js", nil)
	req.AddCookie(token)
	srv.Handler().ServeHTTP(rec, req)
	assert.Empty(t, rec.Result().Cookies())

	// 2. 写请求未带请求头 → 403，且不会到达上游
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/spaces", strings.NewReader(`{}`))
	req.AddCookie(token)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "CSRF_INVALID")
	assert.Equal(t, 0, gatewayHits)

	// 3. 写请求把 Cookie 值写入请求头 → 透传成功
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/spaces", strings.NewReader(`{}`))
	req.AddCookie(token)
	req.Header.Set("X-Custom-CSRF", token.Value)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, gatewayHits)
}

func TestServerDirectProxyToBkenvGateway(t *testing.T) {
	var receivedPath, receivedQuery, receivedAuth, receivedCookie, receivedReqID string
	fakeGateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		receivedQuery = r.URL.RawQuery
		receivedAuth = r.Header.Get("Authorization")
		receivedCookie = r.Header.Get("Cookie")
		receivedReqID = r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"items":[{"id":"space-1"}]}`)
	}))
	defer fakeGateway.Close()

	srv, _ := setupTestServer(t, fakeGateway.URL)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces?limit=10", nil)
	req.Header.Set("Authorization", "Bearer jwt-123")
	req.Header.Set("Cookie", "bk_ticket=tkt-456")
	req.Header.Set("X-Request-Id", "trace-xyz")

	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/spaces", receivedPath)
	assert.Equal(t, "limit=10", receivedQuery)
	assert.Equal(t, "Bearer jwt-123", receivedAuth)
	assert.Equal(t, "bk_ticket=tkt-456", receivedCookie)
	assert.Equal(t, "trace-xyz", receivedReqID)
	assert.JSONEq(t, `{"items":[{"id":"space-1"}]}`, rec.Body.String())
}

func TestServerDirectProxyUpstreamUnavailable(t *testing.T) {
	// 启动后立即关闭以构造不可达端口。
	closedSrv := httptest.NewServer(http.NewServeMux())
	unreachableURL := closedSrv.URL
	closedSrv.Close()

	srv, _ := setupTestServer(t, unreachableURL)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	srv.Handler().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"UPSTREAM_UNAVAILABLE"`)
}

func TestServerStaticAndSPAFallback(t *testing.T) {
	srv, _ := setupTestServer(t, "http://127.0.0.1:8080")

	// 1. 静态资源命中
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Cache-Control"), "immutable")
	assert.Contains(t, rec.Body.String(), "console.log('ok')")

	// 2. 前端路由回退至 index.html
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/spaces/demo/environments", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Body.String(), "bkenv-spa")

	// 3. 静态路由拒绝非 GET/HEAD
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/spaces/demo", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

type fakeDBPinger struct {
	err error
}

func (f fakeDBPinger) Ping(_ context.Context) error {
	return f.err
}

func TestServerReadyzWithDatabasePinger(t *testing.T) {
	cfg := config.Default()
	cfg.Static.Dir = t.TempDir()
	cfg.Database.Enabled = true

	// 1. 数据库连通正常返回 200 + database: ok
	srvOK, err := New(cfg, nil, WithDBPinger(fakeDBPinger{}))
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	srvOK.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"database":"ok"`)
	assert.Contains(t, rec.Body.String(), `"status":"ready"`)

	// 2. 数据库连通异常返回 503 + database: unhealthy
	srvBad, err := New(cfg, nil, WithDBPinger(fakeDBPinger{err: errors.New("db down")}))
	require.NoError(t, err)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	srvBad.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"database":"unhealthy"`)
	assert.Contains(t, rec.Body.String(), `"status":"not_ready"`)
}

type fakeLoginClient struct {
	user *bklogin.UserInfo
}

func (f fakeLoginClient) GetUserInfo(_ context.Context, _ string, _ string) (*bklogin.UserInfo, error) {
	return f.user, nil
}

func (f fakeLoginClient) GetUserInfoByToken(_ context.Context, _ string) (*bklogin.UserInfo, error) {
	return f.user, nil
}

type noopChecker struct{}

func (noopChecker) Check(_ context.Context, _ authz.CheckRequest) (*authz.CheckResult, error) {
	return &authz.CheckResult{Allowed: true}, nil
}

func (noopChecker) Ensure(_ context.Context, _ authz.CheckRequest) error {
	return nil
}

func TestServerLocalAuthRoutesAndProtection(t *testing.T) {
	cfg := config.Default()
	cfg.Static.Dir = t.TempDir()
	cfg.Auth.Enabled = true
	cfg.Auth.LocalRoutes = true
	cfg.Auth.LoginHost = "https://login.example.com"

	authN, err := auth.NewAuthenticator(cfg.Auth, fakeLoginClient{
		user: &bklogin.UserInfo{Username: "sheenwang"},
	}, nil)
	require.NoError(t, err)

	srv, err := New(cfg, nil, WithAuthenticator(authN), WithPermissionChecker(noopChecker{}))
	require.NoError(t, err)

	// 1. 未登录访问 /saas-api/v1/meta 返回 401
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/saas-api/v1/meta", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. 携带 bk_ticket 访问本地 /api/v1/auth/userinfo 返回当前用户
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, auth.UserInfoPath, nil)
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "t-ok"})
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"sheenwang"`)
}

type customTestModule struct{}

func (customTestModule) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /saas-api/v1/custom/hello", func(w http.ResponseWriter, _ *http.Request) {
		handler.WriteJSON(w, http.StatusOK, map[string]string{"hello": "world"})
	})
}

func TestServerWithCustomModuleAndClientManager(t *testing.T) {
	cfg := config.Default()
	cfg.Static.Dir = t.TempDir()
	mgr, err := client.NewManager(cfg.Upstream, cfg.Service.Version)
	require.NoError(t, err)

	srv, err := New(cfg, nil, WithClientManager(mgr), WithModules(customTestModule{}))
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/saas-api/v1/custom/hello", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"hello":"world"`)
}
