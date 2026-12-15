package saas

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
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/server"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const spaIndexMarker = "bkenv-saas-e2e-index"

// newSaaSConfig 构造指向 E2E 平台网关的 saas-server 配置（direct 模式，关闭登录与数据库）。
func newSaaSConfig(t testctx.T) *config.Config {
	t.Helper()
	staticDir := t.TempDir()
	index := "<!doctype html><title>" + spaIndexMarker + "</title>"
	require.NoError(t, os.WriteFile(filepath.Join(staticDir, "index.html"), []byte(index), 0o600))

	cfg := config.Default()
	cfg.Upstream.Bkenv.Mode = config.UpstreamModeDirect
	cfg.Upstream.Bkenv.Endpoint = e2e.BaseURL()
	cfg.Static.Dir = staticDir
	require.NoError(t, cfg.Validate())
	return cfg
}

// startSaaSServer 在进程内启动 saas-server，返回其访问地址。
func startSaaSServer(t testctx.T, cfg *config.Config) string {
	t.Helper()
	srv, err := server.New(cfg, log.NewNop())
	require.NoError(t, err)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts.URL
}

func getJSON(t testctx.T, url string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(url) //nolint:gosec,noctx // E2E 测试访问本地 httptest 地址
	require.NoError(t, err)
	defer resp.Body.Close()
	var payload map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&payload))
	return resp.StatusCode, payload
}

// TestSaaS_HealthMetaAndSPAFallback 验证 saas-server 自身的探活、元数据与前端路由回退。
func TestSaaS_HealthMetaAndSPAFallback(t testctx.T) {
	// Arrange
	baseURL := startSaaSServer(t, newSaaSConfig(t))

	// Act & Assert：存活与就绪探针
	status, body := getJSON(t, baseURL+"/healthz")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "ok", body["status"])

	status, body = getJSON(t, baseURL+"/readyz")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "ready", body["status"])
	require.Equal(t, "disabled", body["database"])

	// SaaS 业务接口元数据
	status, body = getJSON(t, baseURL+"/saas-api/v1/meta")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, config.UpstreamModeDirect, body["bkenv_mode"])

	// 场景配置包清单（双视图底座）
	status, body = getJSON(t, baseURL+"/saas-api/v1/scene-packs")
	require.Equal(t, http.StatusOK, status)
	packs, ok := body["scenePacks"].([]any)
	require.True(t, ok && len(packs) >= 2, "预期至少返回 2 个内置场景配置包")

	// 空间工作台配置（未绑定时默认返回标准视图）
	status, body = getJSON(t, baseURL+"/saas-api/v1/spaces/smoke-space/workbench/config")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "default", body["defaultView"])

	// 未注册的 SaaS 接口返回 JSON 404，而不是前端页面
	status, body = getJSON(t, baseURL+"/saas-api/v1/not-exist")
	require.Equal(t, http.StatusNotFound, status)
	require.Equal(t, "NOT_FOUND", body["code"])

	// 前端 history 路由回退到 index.html
	resp, err := http.Get(baseURL + "/spaces/any/environments") //nolint:gosec,noctx // 本地 httptest 地址
	require.NoError(t, err)
	defer resp.Body.Close()
	html, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, string(html), spaIndexMarker)
}

// TestSaaS_APIProxyPassthrough 验证 /api/* 经 saas-server 透传到平台网关：
// 经 saas-server 创建的空间能直接在平台网关查到，反之亦然。
func TestSaaS_APIProxyPassthrough(t testctx.T) {
	if e2e.WriteForbidden() {
		t.Skip("只读外部环境禁止写入，跳过透传写请求冒烟")
	}

	// Arrange
	ctx := context.Background()
	saasURL := startSaaSServer(t, newSaaSConfig(t))
	gatewayClient := e2e.NewClient()
	viaSaaS := e2e.NewClient()
	viaSaaS.BaseURL = saasURL

	// Act：经 saas-server 创建空间（写请求 + 用户 Bearer 身份透传）
	resp, err := viaSaaS.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space, ok := resp.JSON["space"].(map[string]any)
	require.True(t, ok, "响应缺少 space 字段: %s", string(resp.Body))
	spaceID, _ := space["spaceId"].(string)
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() {
		_, _ = gatewayClient.Space.Delete(ctx, spaceID, true)
	})

	// Assert：平台网关直接可查到该空间
	direct, err := gatewayClient.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	directSpace, ok := direct.JSON["space"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, spaceID, directSpace["spaceId"])

	// Assert：经 saas-server 读取结果与平台一致
	proxied, err := viaSaaS.Space.Get(ctx, spaceID)
	require.NoError(t, err)
	proxiedSpace, ok := proxied.JSON["space"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, directSpace["name"], proxiedSpace["name"])
}

// TestSaaS_CSRFTokenRequiredForWrites 模拟前端行为验证 CSRF 双重提交契约：
// 加载 /__env.js 获得令牌 Cookie 与头名，写请求不带头被拒绝，带头后经平台网关写入成功。
func TestSaaS_CSRFTokenRequiredForWrites(t testctx.T) {
	if e2e.WriteForbidden() {
		t.Skip("只读外部环境禁止写入，跳过 CSRF 写请求冒烟")
	}

	// Arrange：开启 CSRF 启动 saas-server
	cfg := newSaaSConfig(t)
	cfg.Auth.CSRFEnabled = true
	require.NoError(t, cfg.Validate())
	saasURL := startSaaSServer(t, cfg)

	// 加载 /__env.js：拿到令牌 Cookie 与前端使用的头名
	envResp, err := http.Get(saasURL + "/__env.js") //nolint:gosec,noctx // 本地 httptest 地址
	require.NoError(t, err)
	envBody, err := io.ReadAll(envResp.Body)
	_ = envResp.Body.Close()
	require.NoError(t, err)
	require.Contains(t, string(envBody), `"BK_CSRF_HEADER_NAME":"`+cfg.Auth.CSRFHeaderName+`"`)
	var token *http.Cookie
	for _, c := range envResp.Cookies() {
		if c.Name == cfg.Auth.CSRFCookieName {
			token = c
		}
	}
	require.NotNil(t, token, "/__env.js 应下发 CSRF 令牌 Cookie")

	ctx := context.Background()
	gatewayClient := e2e.NewClient()
	createSpace := func(withHeader bool) *http.Response {
		raw, err := json.Marshal(fixtures.NewSpacePayload())
		require.NoError(t, err)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, saasURL+"/api/v1/spaces", strings.NewReader(string(raw)))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+e2e.AdminToken())
		req.AddCookie(token)
		if withHeader {
			req.Header.Set(cfg.Auth.CSRFHeaderName, token.Value)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		return resp
	}

	// Act & Assert：不带令牌请求头 → 403 CSRF_INVALID
	denied := createSpace(false)
	deniedBody, _ := io.ReadAll(denied.Body)
	_ = denied.Body.Close()
	require.Equal(t, http.StatusForbidden, denied.StatusCode)
	require.Contains(t, string(deniedBody), "CSRF_INVALID")

	// Act & Assert：带上与 Cookie 一致的请求头 → 透传到平台并创建成功
	allowed := createSpace(true)
	defer allowed.Body.Close()
	var created struct {
		Data struct {
			Space struct {
				SpaceID string `json:"spaceId"`
			} `json:"space"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(allowed.Body).Decode(&created))
	require.Equal(t, http.StatusOK, allowed.StatusCode)
	spaceID := created.Data.Space.SpaceID
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() {
		_, _ = gatewayClient.Space.Delete(ctx, spaceID, true)
	})
}

// TestSaaS_PermissionCheckerAgainstGateway 用与生产一致的权限检查器调用真实平台网关，
// 防止再次出现“未剥掉 {\"data\": ...} 包装导致所有请求都被判为无权限”的问题。
func TestSaaS_PermissionCheckerAgainstGateway(t testctx.T) {
	if e2e.WriteForbidden() {
		t.Skip("只读外部环境禁止写入，跳过需要创建空间的权限冒烟")
	}

	// Arrange：创建空间并添加一个 viewer 成员
	ctx := context.Background()
	gatewayClient := e2e.NewClient()
	resp, err := gatewayClient.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space, ok := resp.JSON["space"].(map[string]any)
	require.True(t, ok)
	spaceID, _ := space["spaceId"].(string)
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() {
		_, _ = gatewayClient.Space.Delete(ctx, spaceID, true)
	})

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	_, err = gatewayClient.Member.Add(ctx, spaceID, memberPayload)
	require.NoError(t, err)
	viewerID, _ := memberPayload["userId"].(string)

	// 与 server.New 中的生产装配一致：Manager.Bkenv() + BkenvChecker + CachedChecker
	cfg := newSaaSConfig(t)
	mgr, err := client.NewManager(cfg.Upstream, cfg.Service.Version)
	require.NoError(t, err)
	base, err := authz.NewBkenvChecker(mgr.Bkenv())
	require.NoError(t, err)
	checker := authz.NewCachedChecker(base, 30*time.Second)

	// 模拟入站请求中的用户凭证（E2E 以管理员 Bearer Token 调用平台）
	callCtx := auth.WithCredential(ctx, auth.Credential{Authorization: "Bearer " + e2e.AdminToken()})

	// Act & Assert：viewer 具备空间读权限
	res, err := checker.Check(callCtx, authz.CheckRequest{
		SpaceID: spaceID, UserID: viewerID, Permission: "space:read",
	})
	require.NoError(t, err)
	require.True(t, res.Allowed, "viewer 应具备 space:read")
	require.Equal(t, "viewer", res.Role)
	require.NoError(t, checker.Ensure(callCtx, authz.CheckRequest{
		SpaceID: spaceID, UserID: viewerID, Permission: "space:read",
	}))

	// Act & Assert：viewer 不具备环境部署权限，映射为 403
	err = checker.Ensure(callCtx, authz.CheckRequest{
		SpaceID: spaceID, UserID: viewerID, Permission: "env:deploy",
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, authz.ErrPermissionDenied), "应返回 ErrPermissionDenied: %v", err)
	require.Equal(t, http.StatusForbidden, authz.HTTPStatus(err))
}
