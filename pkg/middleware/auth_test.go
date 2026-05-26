// Package middleware provides package functionality.
package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

type fakeLoginClient struct {
	user        *bklogin.UserInfo
	userByToken *bklogin.UserInfo
	err         error
	errByToken  error
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		System  string `json:"system"`
	} `json:"error"`
}

func (f fakeLoginClient) GetUserInfo(ctx context.Context, bkUID string, bkTicket string) (*bklogin.UserInfo, error) {
	return f.user, f.err
}

func (f fakeLoginClient) GetUserInfoByToken(ctx context.Context, bkToken string) (*bklogin.UserInfo, error) {
	return f.userByToken, f.errByToken
}

func decodeErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder) errorResponse {
	t.Helper()
	var resp errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解码响应失败: %v", err)
	}
	return resp
}

func TestAuthMiddlewareUnauthorized(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
	resp := decodeErrorResponse(t, recorder)
	if resp.Error.Code != "UNAUTHENTICATED" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
	if resp.Error.Message != "未登录，请先登录" {
		t.Fatalf("错误信息不匹配: %s", resp.Error.Message)
	}
	if resp.Error.System != "bk-env-governance" {
		t.Fatalf("系统标识不匹配: %s", resp.Error.System)
	}
}

func TestAuthMiddlewareValidTicket(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			user: &bklogin.UserInfo{BkUID: "uid-joe", Username: "joe", DisplayName: "Joe D"},
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetUserFromContext(r.Context())
		if !ok || user == nil {
			t.Fatalf("expected user in context")
		}
		if got := r.Header.Get("X-User-Id"); got != "uid-joe" {
			t.Fatalf("X-User-Id header: got %q, want %q", got, "uid-joe")
		}
		if got := r.Header.Get("X-User-Name"); got != "joe" {
			t.Fatalf("X-User-Name header: got %q, want %q", got, "joe")
		}
		if got := r.Header.Get("X-User-Display-Name"); got != "Joe D" {
			t.Fatalf("X-User-Display-Name header: got %q, want %q", got, "Joe D")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthMiddlewareValidTicketPassThrough(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			user: &bklogin.UserInfo{Username: "joe"},
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthMiddleware_JWT_WorksWhenLoginDisabled(t *testing.T) {
	t.Parallel()

	jwtCfg := config.JWTConfig{
		Enabled:      true,
		SecretKey:    "test-secret",
		Issuer:       "bk-env-governance",
		AccessExpiry: 2 * 3600_000_000_000, // 2h in nanoseconds
	}

	token, err := GenerateAccessToken(jwtCfg, &bklogin.UserInfo{
		BkUID: "uid-admin", Username: "admin", DisplayName: "Admin",
	})
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	middleware := AuthMiddleware(config.LoginConfig{Enabled: false}, jwtCfg, config.ApigwJWTConfig{}, fakeLoginClient{})
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-User-Id"); got != "uid-admin" {
			t.Errorf("X-User-Id: got %q, want %q", got, "uid-admin")
		}
		if got := r.Header.Get("X-User-Name"); got != "admin" {
			t.Errorf("X-User-Name: got %q, want %q", got, "admin")
		}
		user, ok := GetUserFromContext(r.Context())
		if !ok || user == nil {
			t.Fatal("expected user in context")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", recorder.Code, recorder.Body.String())
	}
}

func TestAuthMiddleware_NoToken_LoginDisabled_PassThrough(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		config.JWTConfig{Enabled: true, SecretKey: "s"},
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected pass-through 200, got %d", recorder.Code)
	}
}

func TestAuthMiddlewareExpiredTicket(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			err: bklogin.ErrTicketExpired,
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "expired"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
	resp := decodeErrorResponse(t, recorder)
	if resp.Error.Code != "UNAUTHENTICATED" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
	if resp.Error.Message != "登录已过期，请重新登录" {
		t.Fatalf("错误信息不匹配: %s", resp.Error.Message)
	}
	if resp.Error.System != "bk-env-governance" {
		t.Fatalf("系统标识不匹配: %s", resp.Error.System)
	}
}

func TestAuthMiddleware_BkToken_Valid(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			userByToken: &bklogin.UserInfo{
				BkUID: "admin", Username: "admin", DisplayName: "admin",
			},
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-User-Id"); got != "admin" {
			t.Fatalf("X-User-Id header: got %q, want %q", got, "admin")
		}
		if got := r.Header.Get("X-User-Name"); got != "admin" {
			t.Fatalf("X-User-Name header: got %q, want %q", got, "admin")
		}
		if got := r.Header.Get("X-User-Display-Name"); got != "admin" {
			t.Fatalf("X-User-Display-Name header: got %q, want %q", got, "admin")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "valid-token"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthMiddleware_BkToken_Invalid(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			errByToken: bklogin.ErrTicketExpired,
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "invalid-token"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
	resp := decodeErrorResponse(t, recorder)
	if resp.Error.Code != "UNAUTHENTICATED" {
		t.Fatalf("错误码不匹配: %s", resp.Error.Code)
	}
}

func TestAuthMiddleware_BkToken_PriorityOverMissingTicket(t *testing.T) {
	t.Parallel()

	middleware := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{},
		config.ApigwJWTConfig{},
		fakeLoginClient{
			userByToken: &bklogin.UserInfo{
				BkUID: "token-user", Username: "token-user", DisplayName: "token-user",
			},
		},
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-User-Id"); got != "token-user" {
			t.Fatalf("X-User-Id header: got %q, want %q", got, "token-user")
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Only bk_uid present, bk_ticket missing → should fallback to bk_token
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "joe"})
	req.AddCookie(&http.Cookie{Name: "bk_token", Value: "token"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}
