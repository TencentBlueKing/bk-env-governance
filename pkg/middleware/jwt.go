// Package middleware provides package functionality.
package middleware

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

// TokenType* values identify supported JWT token purposes.
const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

// JWT validation sentinel errors.
var (
	ErrTokenInvalid = errors.New("token is invalid")
	ErrTokenExpired = errors.New("token has expired")
	ErrWrongType    = errors.New("unexpected token type")
)

// Claims holds JWT token payload.
type Claims struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	TokenType   string `json:"token_type"`
	jwt.RegisteredClaims
}

// GenerateAccessToken creates a short-lived access token for the given user.
func GenerateAccessToken(cfg config.JWTConfig, userInfo *bklogin.UserInfo) (string, error) {
	return generateToken(cfg, userInfo, TokenTypeAccess, cfg.AccessExpiry)
}

// GenerateRefreshToken creates a long-lived refresh token for the given user.
func GenerateRefreshToken(cfg config.JWTConfig, userInfo *bklogin.UserInfo) (string, error) {
	return generateToken(cfg, userInfo, TokenTypeRefresh, cfg.RefreshExpiry)
}

func generateToken(
	cfg config.JWTConfig,
	userInfo *bklogin.UserInfo,
	tokenType string,
	expiry time.Duration,
) (string, error) {
	now := time.Now()
	claims := Claims{
		Username:    userInfo.Username,
		DisplayName: userInfo.DisplayName,
		TokenType:   tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    cfg.Issuer,
			Subject:   userInfo.BkUID,
			ID:        uuid.New().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(cfg.SecretKey))
}

// ValidateToken parses and validates a JWT token string, returning the claims.
func ValidateToken(cfg config.JWTConfig, tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrTokenInvalid
		}
		return []byte(cfg.SecretKey), nil
	},
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrTokenInvalid
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrTokenInvalid
	}
	return claims, nil
}

// extractBearerToken extracts the token from an "Authorization: Bearer <token>" header.
// Returns empty string if the header is absent or malformed.
func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return ""
	}
	return strings.TrimSpace(auth[len(prefix):])
}
