// Package middleware provides shared HTTP and gRPC middleware helpers.
package middleware

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	// HeaderUserCredentialType 透传用户凭证类型（access_token / bk_ticket / bk_token）。
	HeaderUserCredentialType = "X-User-Credential-Type"
	// HeaderUserCredentialValue 透传用户凭证值。
	HeaderUserCredentialValue = "X-User-Credential-Value" //nolint:gosec // G101: 头名称，非凭证本身
	// HeaderBkenvAPIAuthorization 入站透传用户凭证 JSON 对象，仅网关 JWT 路径消费。
	// 形态为 {"bk_ticket":"...","bk_token":"...","access_token":"..."}，有哪个非空 key
	// 就按 bk_ticket → bk_token → access_token 取一个。
	HeaderBkenvAPIAuthorization = "X-Bkenvapi-Authorization" //nolint:gosec // G101: 头名称，非凭证本身
)

var errNoLoginCredentials = errors.New("no login credentials")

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
	apigwPublicKey := loadApigwPublicKey(apigwJWTConfig)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 凭证头是本平台内部约定，只能由本中间件写入；外部传入的同名头一律丢弃，
			// 否则调用方可以伪造凭证让后端代其访问蓝鲸网关。
			r.Header.Del(HeaderUserCredentialType)
			r.Header.Del(HeaderUserCredentialValue)

			bearerToken := extractBearerToken(r)
			if user, ok := tryBearerJWT(jwtConfig, bearerToken); ok {
				serveAuthenticated(next, w, r, user, user.DisplayName, auth.Credential{})
				return
			}

			apigwHeader := extractApigwJWTHeader(r)
			if result, ok := tryApigwJWT(apigwJWTConfig, apigwPublicKey, apigwHeader); ok {
				user := &bklogin.UserInfo{BkUID: result.UserID, Username: result.Username}
				serveAuthenticated(next, w, r, user, result.Username, extractPassthroughCredential(r, result))
				return
			}

			apigwTried := apigwJWTConfig.Enabled && apigwPublicKey != nil && apigwHeader != ""
			bearerFailed := jwtConfig.Enabled && bearerToken != ""
			if bearerFailed {
				writeBearerFailedError(w, apigwTried)
				return
			}

			if !loginConfig.Enabled || isPublicPath(r.URL.Path, loginConfig.PublicPaths) {
				next.ServeHTTP(w, r)
				return
			}

			user, credType, credValue, err := tryCookieLogin(r, client)
			if err != nil {
				writeLoginAuthError(w, err)
				return
			}
			serveAuthenticated(next, w, r, user, user.DisplayName, auth.NewCredential(credType, credValue))
		})
	}
}

func loadApigwPublicKey(cfg config.ApigwJWTConfig) *rsa.PublicKey {
	if !cfg.Enabled || cfg.PublicKeyPEM == "" {
		return nil
	}
	key, err := parseRSAPublicKey(cfg.PublicKeyPEM)
	if err != nil {
		return nil
	}
	return key
}

func tryBearerJWT(cfg config.JWTConfig, token string) (*bklogin.UserInfo, bool) {
	if !cfg.Enabled || token == "" {
		return nil, false
	}
	claims, err := ValidateToken(cfg, token)
	if err != nil {
		return nil, false
	}
	return &bklogin.UserInfo{
		BkUID:       claims.Subject,
		Username:    claims.Username,
		DisplayName: claims.DisplayName,
	}, true
}

func tryApigwJWT(cfg config.ApigwJWTConfig, key *rsa.PublicKey, header string) (*ApigwJWTResult, bool) {
	if !cfg.Enabled || key == nil || header == "" {
		return nil, false
	}
	result, err := ParseApigwJWT(cfg, key, header)
	if err != nil {
		return nil, false
	}
	return result, true
}

func extractPassthroughCredential(r *http.Request, result *ApigwJWTResult) auth.Credential {
	values := r.Header.Values(HeaderBkenvAPIAuthorization)
	r.Header.Del(HeaderBkenvAPIAuthorization)
	if len(values) == 0 {
		return auth.Credential{}
	}
	ctx := r.Context()
	if len(values) != 1 {
		logPassthroughSkipped(ctx, result.AppCode, "multi_value_header")
		return auth.Credential{}
	}
	if !result.AppVerified {
		logPassthroughSkipped(ctx, result.AppCode, "app_unverified")
		return auth.Credential{}
	}
	if !result.UserVerified {
		logPassthroughSkipped(ctx, result.AppCode, "user_unverified")
		return auth.Credential{}
	}
	cred, err := auth.ParsePassthroughCredential(values[0])
	if err != nil || cred.IsEmpty() {
		logPassthroughSkipped(ctx, result.AppCode, "invalid_header")
		return auth.Credential{}
	}
	return cred
}

func logPassthroughSkipped(ctx context.Context, appCode, reason string) {
	applog.FromContext(ctx).Info("apigw passthrough credential not consumed",
		applog.String("app_code", appCode),
		applog.String("reason", reason),
	)
}

func tryCookieLogin(r *http.Request, client bklogin.ClientInterface) (*bklogin.UserInfo, string, string, error) {
	bkUIDCookie, bkUIDErr := r.Cookie("bk_uid")
	bkTicketCookie, bkTicketErr := r.Cookie(auth.CredTypeBkTicket)
	if bkUIDErr == nil && bkTicketErr == nil {
		userInfo, err := client.GetUserInfo(r.Context(), bkUIDCookie.Value, bkTicketCookie.Value)
		if err != nil {
			return nil, "", "", err
		}
		return userInfo, auth.CredTypeBkTicket, bkTicketCookie.Value, nil
	}

	bkTokenCookie, bkTokenErr := r.Cookie(auth.CredTypeBkToken)
	if bkTokenErr == nil && bkTokenCookie.Value != "" {
		userInfo, err := client.GetUserInfoByToken(r.Context(), bkTokenCookie.Value)
		if err != nil {
			return nil, "", "", err
		}
		return userInfo, auth.CredTypeBkToken, bkTokenCookie.Value, nil
	}
	return nil, "", "", errNoLoginCredentials
}

func serveAuthenticated(
	next http.Handler,
	w http.ResponseWriter,
	r *http.Request,
	user *bklogin.UserInfo,
	displayName string,
	cred auth.Credential,
) {
	r.Header.Set("X-User-Id", user.BkUID)
	r.Header.Set("X-User-Name", user.Username)
	r.Header.Set("X-User-Display-Name", displayName)
	setUserCredential(r, cred)
	next.ServeHTTP(w, r.WithContext(SetUserToContext(r.Context(), user)))
}

func writeBearerFailedError(w http.ResponseWriter, apigwTried bool) {
	message := "Token 无效或已过期"
	if apigwTried {
		message = "认证失败，Bearer token 或网关 JWT 均无效"
	}
	writeJSONError(w, http.StatusUnauthorized, "INVALID_TOKEN", message)
}

func writeLoginAuthError(w http.ResponseWriter, err error) {
	if errors.Is(err, bklogin.ErrTicketExpired) {
		writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "登录已过期，请重新登录")
		return
	}
	writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
}

type bkError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	System  string `json:"system"`
}

type bkErrorResponse struct {
	Error bkError `json:"error"`
}

// setUserCredential 写入用户凭证头。空凭证不落头。
func setUserCredential(r *http.Request, cred auth.Credential) {
	if cred.IsEmpty() {
		return
	}
	r.Header.Set(HeaderUserCredentialType, cred.Type)
	r.Header.Set(HeaderUserCredentialValue, cred.Value)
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
