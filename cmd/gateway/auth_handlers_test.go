// Package main provides package functionality.
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

const (
	loginHost            = "https://login.example.com"
	callbackURL          = "https://env.example.com"
	callbackQueryKey     = "c_url"
	loginRootPath        = "/"
	testBkUID            = "bk_uid_001"
	testUsername         = "joe"
	testDisplayName      = "Joe"
	unauthorizedMessage  = "未登录，请先登录"
	expectedLogoutCookie = -1
	bkUIDCookieName      = "bk_uid"
	bkTicketCookieName   = "bk_ticket"
	testJWTSecret        = "auth-handler-test-secret"
	testJWTIssuer        = "auth-handler-test-issuer"
)

type loginConfigOption func(*config.LoginConfig)

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		System  string `json:"system"`
	} `json:"error"`
}

type currentUserPayload struct {
	User *bklogin.UserInfo `json:"user"`
}

type tokenPayload struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

func newLoginConfig(options ...loginConfigOption) config.LoginConfig {
	cfg := config.LoginConfig{
		Enabled: true,
		Host:    loginHost,
	}
	for _, opt := range options {
		opt(&cfg)
	}
	return cfg
}

func withLoginEnabled(enabled bool) loginConfigOption {
	return func(cfg *config.LoginConfig) {
		cfg.Enabled = enabled
	}
}

func withLoginHost(host string) loginConfigOption {
	return func(cfg *config.LoginConfig) {
		cfg.Host = host
	}
}

func newRequest(method string, target string) *http.Request {
	return httptest.NewRequest(method, target, nil)
}

func newUserInfo() *bklogin.UserInfo {
	return &bklogin.UserInfo{
		BkUID:       testBkUID,
		Username:    testUsername,
		DisplayName: testDisplayName,
	}
}

func newJWTConfig() config.JWTConfig {
	return config.JWTConfig{
		Enabled:       true,
		SecretKey:     testJWTSecret,
		Issuer:        testJWTIssuer,
		AccessExpiry:  2 * time.Hour,
		RefreshExpiry: 7 * 24 * time.Hour,
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("解析 URL 失败: %v", err)
	}
	return parsed
}

func decodeJSON(t *testing.T, recorder *httptest.ResponseRecorder, target interface{}) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("解码响应失败: %v", err)
	}
}

func assertStatus(t *testing.T, recorder *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if recorder.Code != expected {
		t.Fatalf("期望状态码 %d, 实际 %d", expected, recorder.Code)
	}
}

func assertCookieCleared(t *testing.T, cookies []*http.Cookie, name string) {
	t.Helper()
	for _, cookie := range cookies {
		if cookie.Name == name {
			if cookie.MaxAge != expectedLogoutCookie {
				t.Fatalf("cookie %s 未清理: MaxAge=%d", name, cookie.MaxAge)
			}
			return
		}
	}
	t.Fatalf("未找到 cookie %s", name)
}

func assertDurationWithin(t *testing.T, got time.Duration, want time.Duration) {
	t.Helper()
	const tolerance = time.Second
	if got < want-tolerance || got > want+tolerance {
		t.Fatalf("时长不匹配: got=%s, want=%s", got, want)
	}
}

func TestAuthLoginURLHandler(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), config.JWTConfig{})
	encodedCallback := url.QueryEscape(callbackURL)
	req := newRequest(http.MethodGet, loginURLPath+"?callback_url="+encodedCallback)
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data loginURLResponse `json:"data"`
	}
	decodeJSON(t, recorder, &resp)
	if resp.Data.LoginURL == "" {
		t.Fatalf("期望返回 login_url")
	}
	loginParsed := mustParseURL(t, resp.Data.LoginURL)
	expectedParsed := mustParseURL(t, loginHost)
	if loginParsed.Scheme != expectedParsed.Scheme || loginParsed.Host != expectedParsed.Host {
		t.Fatalf("login_url host 不匹配: %s", resp.Data.LoginURL)
	}
	if loginParsed.Path != loginRootPath {
		t.Fatalf("login_url path 不匹配: %s", loginParsed.Path)
	}
	if loginParsed.Query().Get(callbackQueryKey) != callbackURL {
		t.Fatalf("login_url 回调地址不匹配: %s", loginParsed.Query().Get(callbackQueryKey))
	}
}

func TestAuthLoginURLHandlerDisabled(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(withLoginEnabled(false), withLoginHost(loginHost)), config.JWTConfig{})
	req := newRequest(http.MethodGet, loginURLPath)
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data loginURLResponse `json:"data"`
	}
	decodeJSON(t, recorder, &resp)
	if resp.Data.LoginURL != "" {
		t.Fatalf("未登录模式不应返回 login_url, 实际: %s", resp.Data.LoginURL)
	}
}

func TestAuthCurrentUserHandlerUnauthorized(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), config.JWTConfig{})
	req := newRequest(http.MethodGet, userInfoPath)
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusUnauthorized)
	var resp errorResponse
	decodeJSON(t, recorder, &resp)
	if resp.Error.Code != "UNAUTHENTICATED" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
	if resp.Error.Message != unauthorizedMessage {
		t.Fatalf("错误信息不匹配: %s", resp.Error.Message)
	}
}

func TestAuthCurrentUserHandlerLoginDisabled(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(withLoginEnabled(false)), config.JWTConfig{})
	req := newRequest(http.MethodGet, userInfoPath)
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data currentUserPayload `json:"data"`
	}
	decodeJSON(t, recorder, &resp)
	if resp.Data.User != nil {
		t.Fatalf("未登录模式不应返回用户信息")
	}
}

func TestAuthCurrentUserHandlerSuccess(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), config.JWTConfig{})
	req := newRequest(http.MethodGet, userInfoPath)
	user := newUserInfo()
	req = req.WithContext(middleware.SetUserToContext(req.Context(), user))
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data currentUserPayload `json:"data"`
	}
	decodeJSON(t, recorder, &resp)
	if resp.Data.User == nil {
		t.Fatalf("期望返回用户信息")
	}
	if resp.Data.User.Username != user.Username {
		t.Fatalf("用户名不匹配: %s", resp.Data.User.Username)
	}
	if resp.Data.User.DisplayName != user.DisplayName {
		t.Fatalf("显示名称不匹配: %s", resp.Data.User.DisplayName)
	}
}

func TestAuthLogoutHandler(t *testing.T) {
	t.Parallel()

	// Arrange
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), config.JWTConfig{})
	req := newRequest(http.MethodPost, logoutPath)
	recorder := httptest.NewRecorder()

	// Act
	mux.ServeHTTP(recorder, req)

	// Assert
	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data logoutResponse `json:"data"`
	}
	decodeJSON(t, recorder, &resp)
	if !resp.Data.Success {
		t.Fatalf("期望 logout success=true")
	}
	if resp.Data.LoginURL == "" {
		t.Fatalf("期望返回 login_url")
	}
	logoutURL := mustParseURL(t, resp.Data.LoginURL)
	expectedURL := mustParseURL(t, loginHost)
	if logoutURL.Scheme != expectedURL.Scheme || logoutURL.Host != expectedURL.Host {
		t.Fatalf("logout login_url host 不匹配: %s", resp.Data.LoginURL)
	}
	cookies := recorder.Result().Cookies()
	assertCookieCleared(t, cookies, bkUIDCookieName)
	assertCookieCleared(t, cookies, bkTicketCookieName)
}

func TestAuthCreateTokenHandler_DefaultDuration(t *testing.T) {
	t.Parallel()

	// 测试场景：未传 duration 时应签发默认 30 天的 access token
	// 前置条件：JWT 开启且请求上下文中存在已登录用户
	// 预期结果：返回 200，expires_in 为 30 天秒数，access token 过期时间为 30 天
	mux := http.NewServeMux()
	jwtConfig := newJWTConfig()
	registerAuthRoutes(mux, newLoginConfig(), jwtConfig)

	req := newRequest(http.MethodGet, tokenPath)
	req = req.WithContext(middleware.SetUserToContext(req.Context(), newUserInfo()))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data tokenPayload `json:"data"`
	}
	decodeJSON(t, recorder, &resp)

	const wantDuration = 30 * 24 * time.Hour
	if resp.Data.AccessToken == "" {
		t.Fatalf("期望返回 access_token")
	}
	if resp.Data.RefreshToken == "" {
		t.Fatalf("期望返回 refresh_token")
	}
	if resp.Data.ExpiresIn != int(wantDuration.Seconds()) {
		t.Fatalf("expires_in 不匹配: got=%d, want=%d", resp.Data.ExpiresIn, int(wantDuration.Seconds()))
	}

	claims, err := middleware.ValidateToken(jwtConfig, resp.Data.AccessToken)
	if err != nil {
		t.Fatalf("校验 access token 失败: %v", err)
	}
	assertDurationWithin(t, claims.ExpiresAt.Sub(claims.IssuedAt.Time), wantDuration)
}

func TestAuthCreateTokenHandler_CustomDuration(t *testing.T) {
	t.Parallel()

	// 测试场景：传入 duration 查询参数时应按指定时长签发 access token
	// 前置条件：JWT 开启且请求上下文中存在已登录用户
	// 预期结果：返回 200，expires_in 与 token 有效期均等于请求的时长
	mux := http.NewServeMux()
	jwtConfig := newJWTConfig()
	registerAuthRoutes(mux, newLoginConfig(), jwtConfig)

	const wantDuration = 24 * time.Hour
	req := newRequest(http.MethodGet, tokenPath+"?duration=24h")
	req = req.WithContext(middleware.SetUserToContext(req.Context(), newUserInfo()))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assertStatus(t, recorder, http.StatusOK)
	var resp struct {
		Data tokenPayload `json:"data"`
	}
	decodeJSON(t, recorder, &resp)

	if resp.Data.ExpiresIn != int(wantDuration.Seconds()) {
		t.Fatalf("expires_in 不匹配: got=%d, want=%d", resp.Data.ExpiresIn, int(wantDuration.Seconds()))
	}

	claims, err := middleware.ValidateToken(jwtConfig, resp.Data.AccessToken)
	if err != nil {
		t.Fatalf("校验 access token 失败: %v", err)
	}
	assertDurationWithin(t, claims.ExpiresAt.Sub(claims.IssuedAt.Time), wantDuration)
}

func TestAuthCreateTokenHandler_InvalidDuration(t *testing.T) {
	t.Parallel()

	// 测试场景：传入非法 duration 时应返回参数错误
	// 前置条件：JWT 开启且请求上下文中存在已登录用户
	// 预期结果：返回 400，错误码为 BAD_REQUEST
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), newJWTConfig())

	req := newRequest(http.MethodGet, tokenPath+"?duration=not-a-duration")
	req = req.WithContext(middleware.SetUserToContext(req.Context(), newUserInfo()))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assertStatus(t, recorder, http.StatusBadRequest)
	var resp errorResponse
	decodeJSON(t, recorder, &resp)
	if resp.Error.Code != "BAD_REQUEST" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
}

func TestAuthCreateTokenHandler_ZeroDuration(t *testing.T) {
	t.Parallel()

	// 测试场景：传入 0 时长时应返回参数错误
	// 前置条件：JWT 开启且请求上下文中存在已登录用户
	// 预期结果：返回 400，错误码为 BAD_REQUEST
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), newJWTConfig())

	req := newRequest(http.MethodGet, tokenPath+"?duration=0s")
	req = req.WithContext(middleware.SetUserToContext(req.Context(), newUserInfo()))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assertStatus(t, recorder, http.StatusBadRequest)
	var resp errorResponse
	decodeJSON(t, recorder, &resp)
	if resp.Error.Code != "BAD_REQUEST" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
}

func TestAuthCreateTokenHandler_RejectsPostMethod(t *testing.T) {
	t.Parallel()

	// 测试场景：历史 POST 请求不再允许
	// 前置条件：JWT 开启且请求上下文中存在已登录用户
	// 预期结果：返回 405 Method Not Allowed
	mux := http.NewServeMux()
	registerAuthRoutes(mux, newLoginConfig(), newJWTConfig())

	req := newRequest(http.MethodPost, tokenPath)
	req = req.WithContext(middleware.SetUserToContext(req.Context(), newUserInfo()))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assertStatus(t, recorder, http.StatusMethodNotAllowed)
}
