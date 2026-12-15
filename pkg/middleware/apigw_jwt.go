// Package middleware provides package functionality.
package middleware

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

var (
	// ErrApigwJWTDisabled is returned when apigw_jwt is not enabled.
	ErrApigwJWTDisabled = errors.New("apigw jwt is disabled")
	// ErrApigwJWTMissingHeader is returned when the X-Bkapi-JWT header is absent.
	ErrApigwJWTMissingHeader = errors.New("X-Bkapi-JWT header is missing")
	// ErrApigwJWTInvalid is returned when the token fails signature or claims validation.
	ErrApigwJWTInvalid = errors.New("X-Bkapi-JWT is invalid")
	// ErrApigwJWTMissingPublicKey is returned when public_key_pem is empty.
	ErrApigwJWTMissingPublicKey = errors.New("apigw jwt: public_key_pem is not configured")
)

// ApigwJWTResult holds the parsed identity from a Blueking API Gateway JWT.
type ApigwJWTResult struct {
	// UserID is the value to use as the internal user identifier (X-User-Id).
	// Derived from user.username or user.bk_username depending on user_id_from_apigw.
	UserID string
	// Username is user.username from the JWT.
	Username string
	// AppCode is app.app_code from the JWT.
	AppCode string
	// AppVerified is app.verified from the JWT.
	AppVerified bool
	// UserVerified is user.verified from the JWT.
	UserVerified bool
}

// apigwClaims is the registered + Blueking-specific JWT payload.
// The "app" and "user" fields are decoded as raw maps to accommodate
// different gateway versions that may add extra sub-fields.
type apigwClaims struct {
	App  map[string]any `json:"app"`
	User map[string]any `json:"user"`
	jwt.RegisteredClaims
}

// extractApigwJWTHeader returns the value of the X-Bkapi-JWT header (case-insensitive key match).
// Returns empty string when the header is absent or blank.
func extractApigwJWTHeader(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("X-Bkapi-Jwt"))
}

// parseRSAPublicKey parses a PEM-encoded RSA public key.
func parseRSAPublicKey(pemStr string) (*rsa.PublicKey, error) {
	if strings.TrimSpace(pemStr) == "" {
		return nil, ErrApigwJWTMissingPublicKey
	}
	key, err := jwt.ParseRSAPublicKeyFromPEM([]byte(pemStr))
	if err != nil {
		return nil, fmt.Errorf("apigw jwt: failed to parse public key PEM: %w", err)
	}
	return key, nil
}

// ValidateApigwJWTConfig returns an error if apigw_jwt is enabled but the public key PEM is missing or invalid.
func ValidateApigwJWTConfig(cfg config.ApigwJWTConfig) error {
	if !cfg.Enabled {
		return nil
	}
	_, err := parseRSAPublicKey(cfg.PublicKeyPEM)
	return err
}

// ParseApigwJWT validates the X-Bkapi-JWT token string using the given RSA public key
// and configuration, returning the parsed identity on success.
//
// Validation steps:
//  1. Parse and verify the RS512 signature with publicKey.
//  2. Validate standard claims: exp, nbf, iat (via golang-jwt built-in options).
//  3. Verify the issuer matches cfg.Issuer.
//  4. Extract user identity via cfg.UserIDFromApigw.
func ParseApigwJWT(cfg config.ApigwJWTConfig, publicKey *rsa.PublicKey, tokenString string) (*ApigwJWTResult, error) {
	claims := &apigwClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
				return nil, fmt.Errorf("apigw jwt: unexpected signing method: %v", t.Header["alg"])
			}
			if t.Method.Alg() != jwt.SigningMethodRS512.Alg() {
				return nil, fmt.Errorf("apigw jwt: algorithm must be RS512, got %s", t.Method.Alg())
			}
			return publicKey, nil
		},
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, fmt.Errorf("%w: token expired", ErrApigwJWTInvalid)
		}
		return nil, fmt.Errorf("%w: %w", ErrApigwJWTInvalid, err)
	}
	if !token.Valid {
		return nil, ErrApigwJWTInvalid
	}

	// Extract app sub-claims
	appCode, appVerified := extractAppClaims(claims.App)

	// Extract user sub-claims
	username, bkUsername, userVerified, err := extractUserClaims(claims.User)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrApigwJWTInvalid, err)
	}

	// Determine user ID based on configuration
	userID := username
	if cfg.UserIDFromApigw == "bk_username" {
		if bkUsername != "" {
			userID = bkUsername
		}
	}

	return &ApigwJWTResult{
		UserID:       userID,
		Username:     username,
		AppCode:      appCode,
		AppVerified:  appVerified,
		UserVerified: userVerified,
	}, nil
}

func extractAppClaims(app map[string]any) (appCode string, verified bool) {
	if app == nil {
		return "", false
	}
	if v, ok := app["app_code"]; ok {
		if s, ok := v.(string); ok {
			appCode = strings.TrimSpace(s)
		}
	}
	return appCode, claimBool(app, "verified")
}

func extractUserClaims(user map[string]any) (username, bkUsername string, verified bool, err error) {
	if user == nil {
		return "", "", false, fmt.Errorf("user claim is missing")
	}
	if v, ok := user["username"]; ok {
		username, _ = v.(string)
	}
	if v, ok := user["bk_username"]; ok {
		bkUsername, _ = v.(string)
	}
	return username, bkUsername, claimBool(user, "verified"), nil
}

func claimBool(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	return ok && b
}
