// Package main provides package functionality.
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

const (
	loginURLPath     = "/api/v1/auth/loginUrl"
	userInfoPath     = "/api/v1/auth/userinfo"
	logoutPath       = "/api/v1/auth/logout"
	tokenPath        = "/api/v1/auth/token"
	tokenRefreshPath = "/api/v1/auth/token/refresh"
	defaultTokenTTL  = 30 * 24 * time.Hour
)

var errInvalidTokenDuration = errors.New("invalid token duration")

type loginURLResponse struct {
	LoginURL string `json:"login_url"`
}

type currentUserResponse struct {
	User interface{} `json:"user"`
}

type logoutResponse struct {
	Success  bool   `json:"success"`
	LoginURL string `json:"login_url"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type bkError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	System  string `json:"system"`
}

type bkErrorResponse struct {
	Error bkError `json:"error"`
}

func registerAuthRoutes(mux *http.ServeMux, loginConfig config.LoginConfig, jwtConfig config.JWTConfig) {
	loginURLHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w)
			return
		}
		if !loginConfig.Enabled {
			writeJSON(w, http.StatusOK, loginURLResponse{LoginURL: ""})
			return
		}
		callbackURL := r.URL.Query().Get("callback_url")
		if callbackURL == "" {
			callbackURL = resolveCallbackURL(r)
		}
		loginURL := buildLoginURL(loginConfig.Host, callbackURL)
		writeJSON(w, http.StatusOK, loginURLResponse{LoginURL: loginURL})
	}
	mux.HandleFunc(loginURLPath, loginURLHandler)

	currentUserHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w)
			return
		}
		if !loginConfig.Enabled {
			writeJSON(w, http.StatusOK, currentUserResponse{User: nil})
			return
		}
		user, ok := middleware.GetUserFromContext(r.Context())
		if !ok || user == nil {
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
			return
		}
		writeJSON(w, http.StatusOK, currentUserResponse{User: user})
	}
	mux.HandleFunc(userInfoPath, currentUserHandler)

	logoutHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w)
			return
		}
		clearLoginCookies(w)
		loginURL := ""
		if loginConfig.Enabled {
			loginURL = buildLoginURL(loginConfig.Host, "")
		}
		writeJSON(w, http.StatusOK, logoutResponse{Success: true, LoginURL: loginURL})
	}
	mux.HandleFunc(logoutPath, logoutHandler)

	// GET /api/v1/auth/token — issue JWT tokens for the currently authenticated user
	createTokenHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w)
			return
		}
		if !jwtConfig.Enabled {
			writeJSONError(w, http.StatusBadRequest, "JWT_DISABLED", "JWT 认证未启用")
			return
		}
		user, ok := middleware.GetUserFromContext(r.Context())
		if !ok || user == nil {
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录")
			return
		}
		accessExpiry, err := parseTokenDuration(r.URL.Query().Get("duration"))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "BAD_REQUEST", "duration 参数非法")
			return
		}
		tokenConfig := jwtConfig
		tokenConfig.AccessExpiry = accessExpiry

		accessToken, err := middleware.GenerateAccessToken(tokenConfig, user)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "TOKEN_ERROR", "生成 Token 失败")
			return
		}
		refreshToken, err := middleware.GenerateRefreshToken(jwtConfig, user)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "TOKEN_ERROR", "生成 Token 失败")
			return
		}
		writeJSON(w, http.StatusOK, tokenResponse{
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
			TokenType:    "Bearer",
			ExpiresIn:    int(accessExpiry.Seconds()),
		})
	}
	mux.HandleFunc(tokenPath, createTokenHandler)

	// POST /api/v1/auth/token/refresh — exchange a refresh token for a new access token
	refreshTokenHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w)
			return
		}
		if !jwtConfig.Enabled {
			writeJSONError(w, http.StatusBadRequest, "JWT_DISABLED", "JWT 认证未启用")
			return
		}
		var req refreshTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
			writeJSONError(w, http.StatusBadRequest, "BAD_REQUEST", "请提供 refresh_token")
			return
		}
		claims, err := middleware.ValidateToken(jwtConfig, req.RefreshToken)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Refresh Token 无效或已过期")
			return
		}
		if claims.TokenType != middleware.TokenTypeRefresh {
			writeJSONError(w, http.StatusBadRequest, "WRONG_TOKEN_TYPE", "需要提供 Refresh Token")
			return
		}
		userInfo := &bklogin.UserInfo{
			BkUID:       claims.Subject,
			Username:    claims.Username,
			DisplayName: claims.DisplayName,
		}
		accessToken, err := middleware.GenerateAccessToken(jwtConfig, userInfo)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "TOKEN_ERROR", "生成 Token 失败")
			return
		}
		writeJSON(w, http.StatusOK, tokenResponse{
			AccessToken: accessToken,
			TokenType:   "Bearer",
			ExpiresIn:   int(jwtConfig.AccessExpiry.Seconds()),
		})
	}
	mux.HandleFunc(tokenRefreshPath, refreshTokenHandler)
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"data": payload,
	})
}

func writeJSONError(w http.ResponseWriter, status int, bkCode string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(bkErrorResponse{
		Error: bkError{
			Code:    bkCode,
			Message: message,
			System:  "bk-env-governance",
		},
	})
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func resolveCallbackURL(r *http.Request) string {
	if r.Referer() != "" {
		return r.Referer()
	}
	scheme := "http"
	if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		scheme = forwarded
	} else if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/"
}

func buildLoginURL(host string, callback string) string {
	if host == "" {
		return "/"
	}
	parsed, err := url.Parse(host)
	if err != nil {
		return "/"
	}
	basePath := strings.TrimSuffix(parsed.Path, "/")
	parsed.Path = path.Join(basePath, "/")
	if callback != "" {
		query := parsed.Query()
		query.Set("c_url", callback)
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

func clearLoginCookies(w http.ResponseWriter) {
	expired := func(name string) *http.Cookie {
		return &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
		}
	}
	http.SetCookie(w, expired("bk_uid"))
	http.SetCookie(w, expired("bk_ticket"))
	http.SetCookie(w, expired("bk_token"))
}

func parseTokenDuration(raw string) (time.Duration, error) {
	if raw == "" {
		return defaultTokenTTL, nil
	}

	duration, err := time.ParseDuration(raw)
	if err != nil {
		return 0, err
	}
	if duration <= 0 {
		return 0, errInvalidTokenDuration
	}
	return duration, nil
}
