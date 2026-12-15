package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
)

type fakeBKLoginClient struct {
	ticketUser *bklogin.UserInfo
	ticketErr  error
	tokenUser  *bklogin.UserInfo
	tokenErr   error
}

func (f *fakeBKLoginClient) GetUserInfo(_ context.Context, _ string, _ string) (*bklogin.UserInfo, error) {
	return f.ticketUser, f.ticketErr
}

func (f *fakeBKLoginClient) GetUserInfoByToken(_ context.Context, _ string) (*bklogin.UserInfo, error) {
	return f.tokenUser, f.tokenErr
}

func TestContextHelpersAndExtractCredential(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/saas-api/v1/meta", nil)
	req.Header.Set("Authorization", "Bearer jwt-123")
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "u-1"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket-abc"})

	cred := ExtractCredential(req)
	assert.True(t, cred.HasTicket())
	assert.Equal(t, "bk_ticket", cred.TicketKey)
	assert.Equal(t, "ticket-abc", cred.TicketValue)
	assert.Equal(t, "u-1", cred.BkUID)
	assert.Equal(t, "Bearer jwt-123", cred.Authorization)
	assert.Contains(t, cred.Cookie, "bk_ticket=ticket-abc")

	reqToken := httptest.NewRequest(http.MethodGet, "/", nil)
	reqToken.AddCookie(&http.Cookie{Name: "bk_token", Value: "token-xyz"})
	credToken := ExtractCredential(reqToken)
	assert.Equal(t, "bk_token", credToken.TicketKey)
	assert.Equal(t, "token-xyz", credToken.TicketValue)

	ctx := WithUser(context.Background(), &User{Username: "alice"})
	ctx = WithCredential(ctx, cred)
	ctx = WithRequestID(ctx, "req-1")

	u, ok := UserFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "alice", u.Username)

	gotCred, ok := CredentialFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "ticket-abc", gotCred.TicketValue)
	assert.Equal(t, "req-1", RequestIDFromContext(ctx))

	_, ok = UserFromContext(context.TODO())
	assert.False(t, ok)
	assert.Equal(t, "", RequestIDFromContext(context.TODO()))
}

func TestAuthenticatorMiddleware(t *testing.T) {
	fakeClient := &fakeBKLoginClient{
		ticketUser: &bklogin.UserInfo{BkUID: "u-1", Username: "alice", DisplayName: "Alice"},
		tokenUser:  &bklogin.UserInfo{Username: "bob", DisplayName: "Bob"},
	}

	cfg := config.Default().Auth
	cfg.Enabled = true
	cfg.LoginHost = "https://login.example.com"

	authN, err := NewAuthenticator(cfg, fakeClient, nil)
	require.NoError(t, err)

	var seenUser *User
	protected := authN.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUser, _ = UserFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	// 1. 无票据返回 401 + login_url
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://saas.example.com/saas-api/v1/test", nil)
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), `"UNAUTHENTICATED"`)
	assert.Contains(t, rec.Body.String(), "https://login.example.com")

	// 2. bk_ticket 校验成功注入用户
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/test", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "u-1"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "valid-ticket"})
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, seenUser)
	assert.Equal(t, "alice", seenUser.Username)

	// 3. bk_token 校验成功注入用户
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/test", nil)
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "valid-token"})
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, seenUser)
	assert.Equal(t, "bob", seenUser.Username)

	// 4. 上游校验失败返回 401
	fakeClient.ticketErr = errors.New("expired")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/test", nil)
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "expired-ticket"})
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticatorDisabledPassesThrough(t *testing.T) {
	cfg := config.Default().Auth
	cfg.Enabled = false

	authN, err := NewAuthenticator(cfg, nil, nil)
	require.NoError(t, err)

	var seenCred Credential
	h := authN.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCred, _ = CredentialFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "t-1"})
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "t-1", seenCred.TicketValue)
}

func TestCSRFMiddleware(t *testing.T) {
	cfg := config.Default().Auth
	cfg.CSRFEnabled = true

	mw := CSRFMiddleware(cfg)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. GET 安全方法自动下发 CSRF Cookie
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/saas-api/v1/meta", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.Equal(t, cfg.CSRFCookieName, cookies[0].Name)
	token := cookies[0].Value
	require.NotEmpty(t, token)

	// 2. POST 缺少令牌被拒绝（403）
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/saas-api/v1/actions", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), `"CSRF_INVALID"`)

	// 3. POST 令牌不匹配被拒绝（403）
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/saas-api/v1/actions", nil)
	req.AddCookie(&http.Cookie{Name: cfg.CSRFCookieName, Value: token})
	req.Header.Set(cfg.CSRFHeaderName, "wrong-token")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. POST 令牌匹配放行（200）
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/saas-api/v1/actions", nil)
	req.AddCookie(&http.Cookie{Name: cfg.CSRFCookieName, Value: token})
	req.Header.Set(cfg.CSRFHeaderName, token)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestLocalAuthRoutes(t *testing.T) {
	cfg := config.Default().Auth
	cfg.Enabled = true
	cfg.LocalRoutes = true
	cfg.CSRFEnabled = true
	cfg.LoginHost = "https://login.example.com"

	authN, err := NewAuthenticator(cfg, &fakeBKLoginClient{
		ticketUser: &bklogin.UserInfo{Username: "sheenwang", DisplayName: "Sheen"},
	}, nil)
	require.NoError(t, err)

	mux := http.NewServeMux()
	authN.RegisterLocalRoutes(mux)

	// 1. GET /api/v1/auth/loginUrl
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, LoginURLPath+"?callback_url=https://ui.example.com/", nil)
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "https://login.example.com?c_url=https%3A%2F%2Fui.example.com%2F")

	// 2. GET /api/v1/auth/userinfo
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, UserInfoPath, nil)
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ok-ticket"})
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"sheenwang"`)
	assert.NotEmpty(t, rec.Result().Cookies())

	// 3. POST /api/v1/auth/logout
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, LogoutPath, nil)
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
}

func TestAuthHelpersAndEdgeCases(t *testing.T) {
	// 1. CredentialMiddleware 透传凭证与 X-Request-Id
	var gotReqID string
	var gotCred Credential
	h := CredentialMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReqID = RequestIDFromContext(r.Context())
		gotCred, _ = CredentialFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Request-Id", "req-abc")
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "tok-1"})
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.Equal(t, "req-abc", gotReqID)
	assert.Equal(t, "tok-1", gotCred.TicketValue)

	// 2. BuildLoginURL 边界场景
	assert.Equal(t, "", BuildLoginURL("", "https://ui.example.com"))
	assert.Equal(t, "https://login.example.com", BuildLoginURL("https://login.example.com/", ""))
	assert.Equal(t, "https://login.example.com/login?app=1&c_url=https%3A%2F%2Fui.example.com",
		BuildLoginURL("https://login.example.com/login?app=1", "https://ui.example.com"))

	// 3. resolveCallbackURL 优先使用 Referer，其次 X-Forwarded-Proto
	reqRef := httptest.NewRequest(http.MethodGet, "http://saas.local/api", nil)
	reqRef.Header.Set("Referer", "https://ref.example.com/page")
	assert.Equal(t, "https://ref.example.com/page", resolveCallbackURL(reqRef))

	reqHTTPS := httptest.NewRequest(http.MethodGet, "http://saas.local/api", nil)
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	assert.Equal(t, "https://saas.local/", resolveCallbackURL(reqHTTPS))

	// 4. NewAuthenticator 开启时自动构造 bklogin.Client
	cfg := config.Default().Auth
	cfg.Enabled = true
	cfg.LoginHost = "https://login.example.com"
	autoAuth, err := NewAuthenticator(cfg, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "https://login.example.com", autoAuth.Config().LoginHost)

	// 5. 本地路由在 auth.enabled=false 时返回空值
	disabledAuth, err := NewAuthenticator(config.Default().Auth, nil, nil)
	require.NoError(t, err)
	mux := http.NewServeMux()
	disabledAuth.RegisterLocalRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, LoginURLPath, nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"login_url":""`)

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, UserInfoPath, nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"user":null`)
}
