// Package middleware provides shared HTTP and gRPC middleware helpers.
package middleware

import (
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

// AuthMiddleware 认证中间件，按优先级依次尝试三种认证方式：
//
//  1. 平台 Bearer JWT（jwt.enabled 时，有 token 则尝试；成功即通过，失败即 401）。
//  2. 蓝鲸网关 X-Bkapi-JWT（apigw_jwt.enabled 且头非空，且步骤 1 未成功时）：
//     - 若 Bearer token 存在但校验失败，网关头也失败 → 401（不再尝试 Cookie）。
//     - 若无 Bearer token（或 jwt.enabled=false），网关头失败 → 继续步骤 3。
//  3. Cookie + bklogin（login.enabled 时）/ public_paths 放行。
func AuthMiddleware(
	loginConfig config.LoginConfig,
	jwtConfig config.JWTConfig,
	apigwJWTConfig config.ApigwJWTConfig,
	client bklogin.ClientInterface,
) func(http.Handler) http.Handler {
	var apigwPublicKey *rsa.PublicKey
	if apigwJWTConfig.Enabled && apigwJWTConfig.PublicKeyPEM != "" {
		if key, err := parseRSAPublicKey(apigwJWTConfig.PublicKeyPEM); err == nil {
			apigwPublicKey = key
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bearerToken := extractBearerToken(r)
			bearerTokenPresent := bearerToken != ""
			bearerFailed := false

			// Step 1: Bearer JWT
			if jwtConfig.Enabled && bearerTokenPresent {
				claims, err := ValidateToken(jwtConfig, bearerToken)
				if err != nil {
					bearerFailed = true
					// Defer 401 — check apigw header next (per spec)
				} else {
					r.Header.Set("X-User-Id", claims.Subject)
					r.Header.Set("X-User-Name", claims.Username)
					r.Header.Set("X-User-Display-Name", claims.DisplayName)
					ctx := SetUserToContext(r.Context(), &bklogin.UserInfo{
						BkUID:       claims.Subject,
						Username:    claims.Username,
						DisplayName: claims.DisplayName,
					})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}

			// Step 2: Blueking API Gateway X-Bkapi-JWT
			if apigwJWTConfig.Enabled && apigwPublicKey != nil {
				apigwHeader := extractApigwJWTHeader(r)
				if apigwHeader != "" {
					result, err := ParseApigwJWT(apigwJWTConfig, apigwPublicKey, apigwHeader)
					if err != nil {
						// If bearer token was present but failed, apigw failure → hard 401.
						// Only when no bearer token (or jwt disabled) do we fall through to Cookie.
						if bearerFailed {
							writeJSONError(
								w,
								http.StatusUnauthorized,
								"INVALID_TOKEN",
								"认证失败，Bearer token 或网关 JWT 均无效",
							)
							return
						}
						// No bearer attempt: fall through to Step 3
					} else {
						r.Header.Set("X-User-Id", result.UserID)
						r.Header.Set("X-User-Name", result.Username)
						r.Header.Set("X-User-Display-Name", result.Username)
						ctx := SetUserToContext(r.Context(), &bklogin.UserInfo{
							BkUID:    result.UserID,
							Username: result.Username,
						})
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
				} else if bearerFailed {
					// Bearer failed and no apigw header → hard 401
					writeJSONError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Token 无效或已过期")
					return
				}
			} else if bearerFailed {
				// apigw disabled but bearer failed → hard 401
				writeJSONError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Token 无效或已过期")
				return
			}

			// Step 3: Cookie + bklogin / public_paths
			if !loginConfig.Enabled || isPublicPath(r.URL.Path, loginConfig.PublicPaths) {
				next.ServeHTTP(w, r)
				return
			}

			bkUIDCookie, bkUIDErr := r.Cookie("bk_uid")
			bkTicketCookie, bkTicketErr := r.Cookie("bk_ticket")

			if bkUIDErr == nil && bkTicketErr == nil {
				userInfo, err := client.GetUserInfo(r.Context(), bkUIDCookie.Value, bkTicketCookie.Value)
				if err != nil {
					if errors.Is(err, bklogin.ErrTicketExpired) {
						writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "登录已过期，请重新登录")
						return
					}
					writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
					return
				}

				r.Header.Set("X-User-Id", userInfo.BkUID)
				r.Header.Set("X-User-Name", userInfo.Username)
				r.Header.Set("X-User-Display-Name", userInfo.DisplayName)

				ctx := SetUserToContext(r.Context(), userInfo)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			// Fallback: try bk_token when bk_uid or bk_ticket is missing
			bkTokenCookie, bkTokenErr := r.Cookie("bk_token")
			if bkTokenErr == nil && bkTokenCookie.Value != "" {
				userInfo, err := client.GetUserInfoByToken(r.Context(), bkTokenCookie.Value)
				if err != nil {
					if errors.Is(err, bklogin.ErrTicketExpired) {
						writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "登录已过期，请重新登录")
						return
					}
					writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
					return
				}

				r.Header.Set("X-User-Id", userInfo.BkUID)
				r.Header.Set("X-User-Name", userInfo.Username)
				r.Header.Set("X-User-Display-Name", userInfo.DisplayName)

				ctx := SetUserToContext(r.Context(), userInfo)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
		})
	}
}

type bkError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	System  string `json:"system"`
}

type bkErrorResponse struct {
	Error bkError `json:"error"`
}

func isPublicPath(path string, publicPaths []string) bool {
	for _, publicPath := range publicPaths {
		if publicPath == "" {
			continue
		}
		if path == publicPath || strings.HasPrefix(path, publicPath+"/") {
			return true
		}
	}
	return false
}

func writeJSONError(w http.ResponseWriter, code int, bkCode string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(bkErrorResponse{
		Error: bkError{
			Code:    bkCode,
			Message: message,
			System:  "bk-env-governance",
		},
	})
}
