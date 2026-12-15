// Package middleware provides package functionality.
package middleware

import (
	"context"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
)

// captureCredentialHeaders 跑一遍中间件，返回下游 handler 看到的凭证头。
func captureCredentialHeaders(
	t *testing.T,
	mw func(http.Handler) http.Handler,
	req *http.Request,
) (credType string, credValue string) {
	t.Helper()
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		credType = r.Header.Get(HeaderUserCredentialType)
		credValue = r.Header.Get(HeaderUserCredentialValue)
		w.WriteHeader(http.StatusOK)
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code)
	return credType, credValue
}

func TestAuthMiddleware_CookieTicketWritesCredentialHeaders(t *testing.T) {
	t.Parallel()

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-joe", Username: "joe"}},
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket-value"})

	credType, credValue := captureCredentialHeaders(t, mw, req)
	require.Equal(t, auth.CredTypeBkTicket, credType)
	require.Equal(t, "ticket-value", credValue)
}

func TestAuthMiddleware_CookieTokenWritesCredentialHeaders(t *testing.T) {
	t.Parallel()

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{userByToken: &bklogin.UserInfo{BkUID: "admin", Username: "admin"}},
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "token-value"})

	credType, credValue := captureCredentialHeaders(t, mw, req)
	require.Equal(t, auth.CredTypeBkToken, credType)
	require.Equal(t, "token-value", credValue)
}

// Bearer JWT 只证明平台身份，不从 cookie 捡蓝鲸凭证；即使用户带着 ticket 也退回应用态。
func TestAuthMiddleware_BearerTokenIgnoresTicketCookie(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	require.NoError(t, err)

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	req.AddCookie(&http.Cookie{Name: auth.CredTypeBkTicket, Value: "ticket-from-cookie"})

	credType, credValue := captureCredentialHeaders(t, mw, req)
	require.Empty(t, credType)
	require.Empty(t, credValue)
}

// Bearer JWT 链路不存在蓝鲸用户凭证，下游只能退回应用态调用。
func TestAuthMiddleware_BearerTokenWritesNoCredentialHeaders(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	require.NoError(t, err)

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)

	credType, credValue := captureCredentialHeaders(t, mw, req)
	require.Empty(t, credType)
	require.Empty(t, credValue)
}

// 凭证头是内部约定，外部传入的同名头必须在入口丢弃，
// 否则调用方可以喂一个伪造凭证让后端拿去访问蓝鲸网关。
func TestAuthMiddleware_StripsForgedCredentialHeaders(t *testing.T) {
	t.Parallel()

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true, PublicPaths: []string{"/health"}},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-joe", Username: "joe"}},
	)

	t.Run("认证通过的请求", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
		req.Header.Set(HeaderUserCredentialType, auth.CredTypeAccessToken)
		req.Header.Set(HeaderUserCredentialValue, "forged")
		req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
		req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket-value"})

		credType, credValue := captureCredentialHeaders(t, mw, req)
		require.Equal(t, auth.CredTypeBkTicket, credType)
		require.Equal(t, "ticket-value", credValue)
	})

	t.Run("公开路径", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set(HeaderUserCredentialType, auth.CredTypeAccessToken)
		req.Header.Set(HeaderUserCredentialValue, "forged")

		credType, credValue := captureCredentialHeaders(t, mw, req)
		require.Empty(t, credType)
		require.Empty(t, credValue)
	})
}

type countingLoginClient struct {
	fakeLoginClient
	getUserInfo int
	getByToken  int
}

func (c *countingLoginClient) GetUserInfo(ctx context.Context, bkUID, bkTicket string) (*bklogin.UserInfo, error) {
	c.getUserInfo++
	return c.fakeLoginClient.GetUserInfo(ctx, bkUID, bkTicket)
}

func (c *countingLoginClient) GetUserInfoByToken(ctx context.Context, bkToken string) (*bklogin.UserInfo, error) {
	c.getByToken++
	return c.fakeLoginClient.GetUserInfoByToken(ctx, bkToken)
}

func newPassthroughMiddleware(
	t *testing.T,
	login bklogin.ClientInterface,
) (func(http.Handler) http.Handler, *rsa.PrivateKey) {
	t.Helper()
	key := generateTestRSAKey(t)
	cfg := newApigwJWTConfig(t, key)
	return AuthMiddleware(
		config.LoginConfig{Enabled: false},
		config.JWTConfig{Enabled: false},
		cfg,
		login,
	), key
}

func capturePassthroughAuth(
	t *testing.T,
	mw func(http.Handler) http.Handler,
	req *http.Request,
) (code int, credType, credValue, leftover string) {
	t.Helper()
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		credType = r.Header.Get(HeaderUserCredentialType)
		credValue = r.Header.Get(HeaderUserCredentialValue)
		leftover = r.Header.Get(HeaderBkenvAPIAuthorization)
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code, credType, credValue, leftover
}

func TestAuthMiddleware_Passthrough_VerifiedJWTWritesCredential(t *testing.T) {
	t.Parallel()
	mw, key := newPassthroughMiddleware(t, fakeLoginClient{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("X-Bkapi-Jwt", buildApigwToken(t, key, "APIGW", time.Hour, "any-app", true, "alice", true))
	req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t1"}`)

	code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, auth.CredTypeBkTicket, credType)
	require.Equal(t, "t1", credValue)
	require.Empty(t, leftover)
}

func TestAuthMiddleware_Passthrough_GateKeepsAppMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		appCode string
		appOK   bool
		user    string
		userOK  bool
	}{
		{name: "app.verified 假", appCode: "bk-foo", appOK: false, user: "alice", userOK: true},
		{name: "user.verified 假", appCode: "bk-foo", appOK: true, user: "", userOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mw, key := newPassthroughMiddleware(t, fakeLoginClient{})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
			req.Header.Set("X-Bkapi-Jwt", buildApigwToken(t, key, "APIGW", time.Hour, tt.appCode, tt.appOK, tt.user, tt.userOK))
			req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t1"}`)

			code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
			require.Equal(t, http.StatusOK, code)
			require.Empty(t, credType)
			require.Empty(t, credValue)
			require.Empty(t, leftover)
		})
	}
}

func TestAuthMiddleware_Passthrough_InvalidHeaderKeepsAppMode(t *testing.T) {
	t.Parallel()
	mw, key := newPassthroughMiddleware(t, fakeLoginClient{})
	token := buildApigwToken(t, key, "APIGW", time.Hour, "bk-foo", true, "alice", true)

	t.Run("非法 JSON", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
		req.Header.Set("X-Bkapi-Jwt", token)
		req.Header.Set(HeaderBkenvAPIAuthorization, `{not-json`)
		code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, credType)
		require.Empty(t, credValue)
		require.Empty(t, leftover)
	})
	t.Run("空 key", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
		req.Header.Set("X-Bkapi-Jwt", token)
		req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"","bk_token":"","access_token":""}`)
		code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, credType)
		require.Empty(t, credValue)
		require.Empty(t, leftover)
	})
	t.Run("同名头多值", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
		req.Header.Set("X-Bkapi-Jwt", token)
		req.Header.Add(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t1"}`)
		req.Header.Add(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t2"}`)
		code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, credType)
		require.Empty(t, credValue)
		require.Empty(t, leftover)
	})
}

func TestAuthMiddleware_Passthrough_CookieIgnoresForgedHeader(t *testing.T) {
	t.Parallel()
	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-joe", Username: "joe"}},
	)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket-value"})
	req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"forged"}`)

	code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, auth.CredTypeBkTicket, credType)
	require.Equal(t, "ticket-value", credValue)
	require.Equal(t, `{"bk_ticket":"forged"}`, leftover)
}

func TestAuthMiddleware_Passthrough_BearerIgnoresHeader(t *testing.T) {
	t.Parallel()
	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	require.NoError(t, err)
	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"forged"}`)

	code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
	require.Equal(t, http.StatusOK, code)
	require.Empty(t, credType)
	require.Empty(t, credValue)
	require.Equal(t, `{"bk_ticket":"forged"}`, leftover)
}

func TestAuthMiddleware_Passthrough_NoJWTHeaderIsIgnored(t *testing.T) {
	t.Parallel()
	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t1"}`)

	code, credType, credValue, leftover := capturePassthroughAuth(t, mw, req)
	require.Equal(t, http.StatusOK, code)
	require.Empty(t, credType)
	require.Empty(t, credValue)
	require.Equal(t, `{"bk_ticket":"t1"}`, leftover)
}

func TestAuthMiddleware_Passthrough_JWTPathDoesNotCallBklogin(t *testing.T) {
	t.Parallel()
	login := &countingLoginClient{}
	mw, key := newPassthroughMiddleware(t, login)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("X-Bkapi-Jwt", buildApigwToken(t, key, "APIGW", time.Hour, "bk-foo", true, "alice", true))
	req.Header.Set(HeaderBkenvAPIAuthorization, `{"bk_ticket":"t1"}`)

	code, _, _, _ := capturePassthroughAuth(t, mw, req)
	require.Equal(t, http.StatusOK, code)
	require.Zero(t, login.getUserInfo)
	require.Zero(t, login.getByToken)
}
