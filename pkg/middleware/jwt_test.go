// Package middleware provides package functionality.
package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

var testJWTConfig = config.JWTConfig{
	Enabled:       true,
	SecretKey:     "test-secret-key-for-unit-tests-only",
	Issuer:        "bk-env-governance-test",
	AccessExpiry:  2 * time.Hour,
	RefreshExpiry: 168 * time.Hour,
}

var testUser = &bklogin.UserInfo{
	BkUID:       "uid-alice",
	Username:    "alice",
	DisplayName: "Alice W",
}

func TestGenerateAndValidateAccessToken(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	if tokenStr == "" {
		t.Fatal("expected non-empty token")
	}

	claims, err := ValidateToken(testJWTConfig, tokenStr)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}

	if claims.Subject != "uid-alice" {
		t.Errorf("Subject: got %q, want %q", claims.Subject, "uid-alice")
	}
	if claims.Username != "alice" {
		t.Errorf("Username: got %q, want %q", claims.Username, "alice")
	}
	if claims.DisplayName != "Alice W" {
		t.Errorf("DisplayName: got %q, want %q", claims.DisplayName, "Alice W")
	}
	if claims.TokenType != TokenTypeAccess {
		t.Errorf("TokenType: got %q, want %q", claims.TokenType, TokenTypeAccess)
	}
	if claims.Issuer != testJWTConfig.Issuer {
		t.Errorf("Issuer: got %q, want %q", claims.Issuer, testJWTConfig.Issuer)
	}
	if claims.ID == "" {
		t.Error("expected non-empty JTI")
	}
}

func TestGenerateAndValidateRefreshToken(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateRefreshToken(testJWTConfig, testUser)
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	claims, err := ValidateToken(testJWTConfig, tokenStr)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}

	if claims.TokenType != TokenTypeRefresh {
		t.Errorf("TokenType: got %q, want %q", claims.TokenType, TokenTypeRefresh)
	}
	if claims.Subject != "uid-alice" {
		t.Errorf("Subject: got %q, want %q", claims.Subject, "uid-alice")
	}
}

func TestValidateToken_Expired(t *testing.T) {
	t.Parallel()

	cfg := testJWTConfig
	cfg.AccessExpiry = -1 * time.Hour // already expired

	tokenStr, err := GenerateAccessToken(cfg, testUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	_, err = ValidateToken(testJWTConfig, tokenStr)
	if err == nil {
		t.Fatal("expected error for expired token, got nil")
	}
	if err != ErrTokenExpired {
		t.Errorf("expected ErrTokenExpired, got %v", err)
	}
}

func TestValidateToken_InvalidSignature(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	wrongCfg := testJWTConfig
	wrongCfg.SecretKey = "wrong-secret-key"

	_, err = ValidateToken(wrongCfg, tokenStr)
	if err == nil {
		t.Fatal("expected error for wrong signature, got nil")
	}
	if err != ErrTokenInvalid {
		t.Errorf("expected ErrTokenInvalid, got %v", err)
	}
}

func TestValidateToken_WrongIssuer(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	wrongCfg := testJWTConfig
	wrongCfg.Issuer = "other-issuer"

	_, err = ValidateToken(wrongCfg, tokenStr)
	if err == nil {
		t.Fatal("expected error for wrong issuer, got nil")
	}
	if err != ErrTokenInvalid {
		t.Errorf("expected ErrTokenInvalid, got %v", err)
	}
}

func TestValidateToken_MalformedString(t *testing.T) {
	t.Parallel()

	_, err := ValidateToken(testJWTConfig, "not-a-jwt-token")
	if err == nil {
		t.Fatal("expected error for malformed token, got nil")
	}
}

func TestValidateToken_UnsupportedAlgorithm(t *testing.T) {
	t.Parallel()

	// Create a token signed with "none" algorithm
	claims := Claims{
		Username:    "alice",
		DisplayName: "Alice",
		TokenType:   TokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testJWTConfig.Issuer,
			Subject:   "uid-alice",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	tokenStr, err := token.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("failed to sign token with none: %v", err)
	}

	_, err = ValidateToken(testJWTConfig, tokenStr)
	if err == nil {
		t.Fatal("expected error for 'none' algorithm token, got nil")
	}
}

func TestExtractBearerToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header string
		want   string
	}{
		{"valid bearer", "Bearer eyJtoken123", "eyJtoken123"},
		{"empty header", "", ""},
		{"no bearer prefix", "Basic abc123", ""},
		{"bearer lowercase", "bearer xyz", ""},
		{"bearer only", "Bearer ", ""},
		{"with extra spaces", "Bearer  eyJ123 ", "eyJ123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			got := extractBearerToken(req)
			if got != tt.want {
				t.Errorf("extractBearerToken(%q): got %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

func TestAuthMiddleware_BearerToken(t *testing.T) {
	t.Parallel()

	tokenStr, err := GenerateAccessToken(testJWTConfig, testUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)

	var capturedUserID, capturedUsername, capturedDisplayName string
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = r.Header.Get("X-User-Id")
		capturedUsername = r.Header.Get("X-User-Name")
		capturedDisplayName = r.Header.Get("X-User-Display-Name")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if capturedUserID != "uid-alice" {
		t.Errorf("X-User-Id: got %q, want %q", capturedUserID, "uid-alice")
	}
	if capturedUsername != "alice" {
		t.Errorf("X-User-Name: got %q, want %q", capturedUsername, "alice")
	}
	if capturedDisplayName != "Alice W" {
		t.Errorf("X-User-Display-Name: got %q, want %q", capturedDisplayName, "Alice W")
	}
}

func TestAuthMiddleware_CookieFallback(t *testing.T) {
	t.Parallel()

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-bob", Username: "bob", DisplayName: "Bob"}},
	)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-User-Id"); got != "uid-bob" {
			t.Errorf("X-User-Id: got %q, want %q", got, "uid-bob")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "bob"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestAuthMiddleware_InvalidToken_Returns401(t *testing.T) {
	t.Parallel()

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		testJWTConfig,
		config.ApigwJWTConfig{},
		fakeLoginClient{},
	)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called for invalid token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Error.Code != "INVALID_TOKEN" {
		t.Errorf("error code: got %q, want %q", resp.Error.Code, "INVALID_TOKEN")
	}
}

func TestAuthMiddleware_BearerIgnoredWhenJWTDisabled(t *testing.T) {
	t.Parallel()

	disabledJWT := config.JWTConfig{Enabled: false}

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		disabledJWT,
		config.ApigwJWTConfig{},
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-bob", Username: "bob", DisplayName: "Bob"}},
	)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Send a request with Bearer header but JWT disabled — should fall back to cookie
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer some.token")
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "bob"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 (cookie fallback), got %d", rec.Code)
	}
}
