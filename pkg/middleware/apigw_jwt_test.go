// Package middleware provides package functionality.
package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
)

// generateTestRSAKey creates a 2048-bit RSA key pair for use in tests.
func generateTestRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}
	return key
}

// rsaPublicKeyPEMStr converts an RSA private key's public component to PKIX PEM format.
func rsaPublicKeyPEMStr(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("failed to marshal public key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubDER,
	})
	return string(pemBytes)
}

// buildApigwToken creates a signed RS512 JWT in the Blueking APIGW format.
func buildApigwToken(
	t *testing.T,
	key *rsa.PrivateKey,
	issuer string,
	expiry time.Duration,
	appCode string, appVerified bool,
	username string, userVerified bool,
) string {
	t.Helper()
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": issuer,
		"iat": now.Unix(),
		"nbf": now.Unix(),
		"exp": now.Add(expiry).Unix(),
		"app": map[string]any{
			"app_code": appCode,
			"verified": appVerified,
		},
		"user": map[string]any{
			"username": username,
			"verified": userVerified,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS512, claims)
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign apigw JWT: %v", err)
	}
	return signed
}

// --- ParseApigwJWT unit tests ---

func TestParseApigwJWT_Success(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	pemStr := rsaPublicKeyPEMStr(t, privateKey)

	cfg := config.ApigwJWTConfig{
		Enabled:         true,
		PublicKeyPEM:    pemStr,
		Issuer:          "APIGW",
		UserIDFromApigw: "username",
	}

	publicKey, err := parseRSAPublicKey(pemStr)
	if err != nil {
		t.Fatalf("parseRSAPublicKey: %v", err)
	}

	tokenStr := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"my-app", true, "alice", true)

	result, err := ParseApigwJWT(cfg, publicKey, tokenStr)
	if err != nil {
		t.Fatalf("ParseApigwJWT failed: %v", err)
	}
	if result.UserID != "alice" {
		t.Errorf("UserID: got %q, want %q", result.UserID, "alice")
	}
	if result.Username != "alice" {
		t.Errorf("Username: got %q, want %q", result.Username, "alice")
	}
	if result.AppCode != "my-app" {
		t.Errorf("AppCode: got %q, want %q", result.AppCode, "my-app")
	}
	if !result.AppVerified {
		t.Errorf("AppVerified: got false, want true")
	}
	if !result.UserVerified {
		t.Errorf("UserVerified: got false, want true")
	}
}

func TestParseApigwJWT_ExpiredToken(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	pemStr := rsaPublicKeyPEMStr(t, privateKey)
	publicKey, _ := parseRSAPublicKey(pemStr)

	cfg := config.ApigwJWTConfig{
		Enabled:      true,
		Issuer:       "APIGW",
		PublicKeyPEM: pemStr,
	}

	tokenStr := buildApigwToken(t, privateKey, "APIGW", -time.Minute,
		"my-app", true, "alice", true)

	_, err := ParseApigwJWT(cfg, publicKey, tokenStr)
	if err == nil {
		t.Fatal("expected error for expired token, got nil")
	}
}

func TestParseApigwJWT_WrongIssuer(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	pemStr := rsaPublicKeyPEMStr(t, privateKey)
	publicKey, _ := parseRSAPublicKey(pemStr)

	cfg := config.ApigwJWTConfig{
		Enabled:      true,
		Issuer:       "APIGW",
		PublicKeyPEM: pemStr,
	}

	tokenStr := buildApigwToken(t, privateKey, "OTHER_ISSUER", time.Hour,
		"my-app", true, "alice", true)

	_, err := ParseApigwJWT(cfg, publicKey, tokenStr)
	if err == nil {
		t.Fatal("expected error for wrong issuer, got nil")
	}
}

func TestParseApigwJWT_WrongSigningKey(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	otherKey := generateTestRSAKey(t)
	pemStr := rsaPublicKeyPEMStr(t, otherKey) // public key from different key pair
	publicKey, _ := parseRSAPublicKey(pemStr)

	cfg := config.ApigwJWTConfig{
		Enabled:      true,
		Issuer:       "APIGW",
		PublicKeyPEM: pemStr,
	}

	tokenStr := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"my-app", true, "alice", true)

	_, err := ParseApigwJWT(cfg, publicKey, tokenStr)
	if err == nil {
		t.Fatal("expected error for wrong signing key, got nil")
	}
}

// --- AuthMiddleware integration tests for APIGW JWT branch ---

func newApigwJWTConfig(t *testing.T, privateKey *rsa.PrivateKey) config.ApigwJWTConfig {
	t.Helper()
	pemStr := rsaPublicKeyPEMStr(t, privateKey)
	return config.ApigwJWTConfig{
		Enabled:         true,
		PublicKeyPEM:    pemStr,
		Issuer:          "APIGW",
		UserIDFromApigw: "username",
	}
}

// TestAuthMiddleware_ApigwJWT_OnlyHeader_Success: 典型 MCP 场景——无 Bearer，仅网关头，应认证成功。
func TestAuthMiddleware_ApigwJWT_OnlyHeader_Success(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	apigwCfg := newApigwJWTConfig(t, privateKey)

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		config.JWTConfig{Enabled: false},
		apigwCfg,
		fakeLoginClient{},
	)

	tokenStr := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"mcp-app", true, "alice", true)

	var capturedUserID, capturedUsername string
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = r.Header.Get("X-User-Id")
		capturedUsername = r.Header.Get("X-User-Name")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("X-Bkapi-Jwt", tokenStr)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if capturedUserID != "alice" {
		t.Errorf("X-User-Id: got %q, want %q", capturedUserID, "alice")
	}
	if capturedUsername != "alice" {
		t.Errorf("X-User-Name: got %q, want %q", capturedUsername, "alice")
	}
}

// TestAuthMiddleware_BearerSucceeds_ApigwIgnored: Bearer 成功时不读取网关头。
func TestAuthMiddleware_BearerSucceeds_ApigwIgnored(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	apigwCfg := newApigwJWTConfig(t, privateKey)

	jwtCfg := config.JWTConfig{
		Enabled:      true,
		SecretKey:    "test-secret",
		Issuer:       "bk-env-governance",
		AccessExpiry: 2 * time.Hour,
	}

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		jwtCfg,
		apigwCfg,
		fakeLoginClient{},
	)

	bearerToken, _ := GenerateAccessToken(jwtCfg, &bklogin.UserInfo{
		BkUID: "uid-bearer", Username: "bearer-user", DisplayName: "Bearer",
	})
	apigwToken := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"mcp-app", true, "apigw-user", true)

	var capturedUserID string
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = r.Header.Get("X-User-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+bearerToken)
	req.Header.Set("X-Bkapi-Jwt", apigwToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if capturedUserID != "uid-bearer" {
		t.Errorf("X-User-Id: got %q, want uid-bearer (bearer should win)", capturedUserID)
	}
}

// TestAuthMiddleware_InvalidBearer_ValidApigw_Success: Bearer 失败 + 合法网关头 → 应认证成功。
func TestAuthMiddleware_InvalidBearer_ValidApigw_Success(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	apigwCfg := newApigwJWTConfig(t, privateKey)

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: false},
		config.JWTConfig{Enabled: true, SecretKey: "secret", Issuer: "bk-env-governance"},
		apigwCfg,
		fakeLoginClient{},
	)

	apigwToken := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"mcp-app", true, "alice", true)

	var capturedUserID string
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = r.Header.Get("X-User-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	req.Header.Set("X-Bkapi-Jwt", apigwToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 (apigw fallback), got %d; body: %s", rec.Code, rec.Body.String())
	}
	if capturedUserID != "alice" {
		t.Errorf("X-User-Id: got %q, want %q", capturedUserID, "alice")
	}
}

// TestAuthMiddleware_InvalidBearer_InvalidApigw_Returns401_NoCookieFallback:
// Bearer 失败 + 网关头也失败 → 401，不尝试 Cookie。
func TestAuthMiddleware_InvalidBearer_InvalidApigw_Returns401_NoCookieFallback(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	apigwCfg := newApigwJWTConfig(t, privateKey)

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{Enabled: true, SecretKey: "secret", Issuer: "bk-env-governance"},
		apigwCfg,
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-cookie", Username: "cookie-user"}},
	)

	// Token signed with a different key than what's configured
	otherKey := generateTestRSAKey(t)
	badApigwToken := buildApigwToken(t, otherKey, "APIGW", time.Hour,
		"mcp-app", true, "alice", true)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called: bearer and apigw both invalid")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	req.Header.Set("X-Bkapi-Jwt", badApigwToken)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "cookie-user"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 (no cookie fallback), got %d", rec.Code)
	}

	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Error.Code != "INVALID_TOKEN" {
		t.Errorf("error code: got %q, want INVALID_TOKEN", resp.Error.Code)
	}
}

// TestAuthMiddleware_NoBearer_ApigwFails_FallsToPublicPath:
// 无 Bearer + 网关头失败 → 不阻断，继续走 public path 放行。
func TestAuthMiddleware_NoBearer_ApigwFails_FallsToPublicPath(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	apigwCfg := newApigwJWTConfig(t, privateKey)

	mw := AuthMiddleware(
		config.LoginConfig{
			Enabled:     true,
			PublicPaths: []string{"/health"},
		},
		config.JWTConfig{Enabled: false},
		apigwCfg,
		fakeLoginClient{},
	)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Bkapi-Jwt", "not.a.valid.jwt.token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected pass-through 200 for public path, got %d", rec.Code)
	}
}

// TestAuthMiddleware_ApigwDisabled_CookieStillWorks:
// apigw_jwt.enabled=false 时，Cookie 认证路径行为不变。
func TestAuthMiddleware_ApigwDisabled_CookieStillWorks(t *testing.T) {
	t.Parallel()

	privateKey := generateTestRSAKey(t)
	pemStr := rsaPublicKeyPEMStr(t, privateKey)

	disabledApigwCfg := config.ApigwJWTConfig{
		Enabled:      false,
		PublicKeyPEM: pemStr,
		Issuer:       "APIGW",
	}

	mw := AuthMiddleware(
		config.LoginConfig{Enabled: true},
		config.JWTConfig{Enabled: false},
		disabledApigwCfg,
		fakeLoginClient{user: &bklogin.UserInfo{BkUID: "uid-cookie", Username: "cookie-user"}},
	)

	apigwToken := buildApigwToken(t, privateKey, "APIGW", time.Hour,
		"mcp-app", true, "alice", true)

	var capturedUserID string
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = r.Header.Get("X-User-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	req.Header.Set("X-Bkapi-Jwt", apigwToken)
	req.AddCookie(&http.Cookie{Name: "bk_uid", Value: "cookie-user"})
	req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: "ticket"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 (cookie auth), got %d", rec.Code)
	}
	if capturedUserID != "uid-cookie" {
		t.Errorf("X-User-Id: got %q, want uid-cookie (apigw disabled, cookie should win)", capturedUserID)
	}
}
