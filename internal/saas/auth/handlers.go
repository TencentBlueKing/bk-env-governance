package auth

import (
	"encoding/json"
	"net/http"
	"strings"
)

const (
	// LoginURLPath 定义获取登录跳转地址的本地路径。
	LoginURLPath = "/api/v1/auth/loginUrl"
	// UserInfoPath 定义获取当前登录用户信息的本地路径。
	UserInfoPath = "/api/v1/auth/userinfo"
	// LogoutPath 定义登出清理 Cookie 的本地路径。
	LogoutPath = "/api/v1/auth/logout"
)

// RegisterLocalRoutes 注册 saas-server 本地 /api/v1/auth/* 处理器（兼容前端既有契约）。
func (a *Authenticator) RegisterLocalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+LoginURLPath, a.handleLoginURL)
	mux.Handle("GET "+UserInfoPath, a.Middleware(http.HandlerFunc(a.handleUserInfo)))
	mux.HandleFunc("POST "+LogoutPath, a.handleLogout)
}

func (a *Authenticator) handleLoginURL(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Enabled {
		writeJSON(w, http.StatusOK, map[string]string{"login_url": ""})
		return
	}
	callbackURL := strings.TrimSpace(r.URL.Query().Get("callback_url"))
	if callbackURL == "" {
		callbackURL = resolveCallbackURL(r)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"login_url": BuildLoginURL(a.cfg.LoginHost, callbackURL),
	})
}

func (a *Authenticator) handleUserInfo(w http.ResponseWriter, r *http.Request) {
	if a.cfg.CSRFEnabled {
		EnsureCSRFCookie(w, r, a.cfg.CSRFCookieName)
	}
	if !a.cfg.Enabled {
		writeJSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	user, ok := UserFromContext(r.Context())
	if !ok {
		writeAuthError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录，请先登录",
			BuildLoginURL(a.cfg.LoginHost, resolveCallbackURL(r)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *Authenticator) handleLogout(w http.ResponseWriter, r *http.Request) {
	for _, name := range []string{"bk_ticket", "bk_token", "bk_uid", a.cfg.CSRFCookieName} {
		if strings.TrimSpace(name) == "" {
			continue
		}
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: name != a.cfg.CSRFCookieName,
		})
	}
	loginURL := ""
	if a.cfg.Enabled {
		loginURL = BuildLoginURL(a.cfg.LoginHost, "")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"login_url": loginURL,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
