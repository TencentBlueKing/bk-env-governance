package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
	pkgcfg "github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	headerRequestID = "X-Request-Id"
	contentTypeJSON = "application/json; charset=utf-8"
	csrfTokenBytes  = 32
)

// Authenticator 封装蓝鲸登录态校验逻辑（复用 pkg/extapi/bklogin）。
type Authenticator struct {
	cfg    config.AuthConfig
	client bklogin.ClientInterface
	logger log.Logger
}

// NewAuthenticator 创建登录态校验器；当启用认证且未注入自定义 client 时自动构造 bklogin 客户端。
func NewAuthenticator(
	cfg config.AuthConfig,
	client bklogin.ClientInterface,
	logger log.Logger,
) (*Authenticator, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Enabled && client == nil {
		c, err := bklogin.NewClient(pkgcfg.LoginConfig{
			Enabled:      true,
			Host:         cfg.LoginHost,
			InnerHost:    cfg.LoginInnerHost,
			UserInfoPath: cfg.UserInfoPath,
		})
		if err != nil {
			return nil, fmt.Errorf("create bklogin client: %w", err)
		}
		client = c
	}
	return &Authenticator{
		cfg:    cfg,
		client: client,
		logger: logger,
	}, nil
}

// Config 返回当前认证配置。
func (a *Authenticator) Config() config.AuthConfig {
	return a.cfg
}

// CredentialMiddleware 提取入站请求凭证并写入 context，供下游代理与出站客户端透传。
func CredentialMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cred := ExtractCredential(r)
		ctx := WithCredential(r.Context(), cred)
		if reqID := strings.TrimSpace(r.Header.Get(headerRequestID)); reqID != "" {
			ctx = WithRequestID(ctx, reqID)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Middleware 对受保护接口执行登录态校验；若未启用认证则直接放行（仍保留凭证上下文）。
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cred := ExtractCredential(r)
		ctx := WithCredential(r.Context(), cred)
		if reqID := strings.TrimSpace(r.Header.Get(headerRequestID)); reqID != "" {
			ctx = WithRequestID(ctx, reqID)
		}

		if !a.cfg.Enabled {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		user, err := a.authenticate(r.WithContext(ctx), cred)
		if err != nil {
			if a.logger != nil {
				a.logger.Warn("saas authentication failed",
					log.String("request_id", r.Header.Get(headerRequestID)),
					log.String("path", r.URL.Path),
					log.Error(err),
				)
			}
			writeAuthError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "未登录或登录已过期，请重新登录",
				BuildLoginURL(a.cfg.LoginHost, resolveCallbackURL(r)))
			return
		}

		ctx = WithUser(ctx, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *Authenticator) authenticate(r *http.Request, cred Credential) (*User, error) {
	if !cred.HasTicket() {
		return nil, bklogin.ErrTicketExpired
	}
	if a.client == nil {
		return nil, fmt.Errorf("bklogin client is not initialized")
	}

	var (
		info *bklogin.UserInfo
		err  error
	)
	switch cred.TicketKey {
	case "bk_ticket":
		info, err = a.client.GetUserInfo(r.Context(), cred.BkUID, cred.TicketValue)
	case "bk_token":
		info, err = a.client.GetUserInfoByToken(r.Context(), cred.TicketValue)
	default:
		return nil, fmt.Errorf("unsupported ticket type: %s", cred.TicketKey)
	}
	if err != nil {
		return nil, err
	}
	if info == nil || strings.TrimSpace(info.Username) == "" {
		return nil, bklogin.ErrTicketExpired
	}
	return &User{
		BkUID:       info.BkUID,
		Username:    info.Username,
		DisplayName: info.DisplayName,
		Department:  info.Department,
		Email:       info.Email,
	}, nil
}

// CSRFMiddleware 对写请求（POST/PUT/PATCH/DELETE）实施 Double-Submit Cookie CSRF 防护。
// 对安全方法（GET/HEAD/OPTIONS/TRACE）自动补发 CSRF Cookie，方便前端读取并回填请求头。
func CSRFMiddleware(cfg config.AuthConfig) func(http.Handler) http.Handler {
	cookieName := strings.TrimSpace(cfg.CSRFCookieName)
	if cookieName == "" {
		cookieName = "bkenv_csrftoken"
	}
	headerName := strings.TrimSpace(cfg.CSRFHeaderName)
	if headerName == "" {
		headerName = "X-CSRFToken"
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.CSRFEnabled {
				next.ServeHTTP(w, r)
				return
			}

			if isSafeMethod(r.Method) {
				EnsureCSRFCookie(w, r, cookieName)
				next.ServeHTTP(w, r)
				return
			}

			cookie, err := r.Cookie(cookieName)
			headerVal := strings.TrimSpace(r.Header.Get(headerName))
			if err != nil || strings.TrimSpace(cookie.Value) == "" || headerVal == "" {
				writeAuthError(w, r, http.StatusForbidden, "CSRF_INVALID", "缺少有效的 CSRF 校验令牌", "")
				return
			}

			cookieVal := strings.TrimSpace(cookie.Value)
			if len(cookieVal) != len(headerVal) ||
				subtle.ConstantTimeCompare([]byte(cookieVal), []byte(headerVal)) != 1 {
				writeAuthError(w, r, http.StatusForbidden, "CSRF_INVALID", "CSRF 校验令牌不匹配", "")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// EnsureCSRFCookie 若请求尚未携带 CSRF Cookie，则生成随机令牌并下发给浏览器。
func EnsureCSRFCookie(w http.ResponseWriter, r *http.Request, cookieName string) string {
	if c, err := r.Cookie(cookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	token := generateCSRFToken()
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	})
	return token
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func generateCSRFToken() string {
	buf := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "fallback-csrf-token"
	}
	return hex.EncodeToString(buf)
}

// BuildLoginURL 根据登录服务地址和回调地址拼装蓝鲸登录跳转链接。
func BuildLoginURL(loginHost, callbackURL string) string {
	host := strings.TrimRight(strings.TrimSpace(loginHost), "/")
	if host == "" {
		return ""
	}
	if strings.TrimSpace(callbackURL) == "" {
		return host
	}
	sep := "?"
	if strings.Contains(host, "?") {
		sep = "&"
	}
	return host + sep + "c_url=" + url.QueryEscape(callbackURL)
}

func resolveCallbackURL(r *http.Request) string {
	if r == nil {
		return ""
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		return referer
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host == "" {
		return ""
	}
	return scheme + "://" + r.Host + "/"
}

func writeAuthError(w http.ResponseWriter, r *http.Request, status int, code, msg, loginURL string) {
	payload := map[string]any{
		"code":       code,
		"message":    msg,
		"request_id": r.Header.Get(headerRequestID),
	}
	if loginURL != "" {
		payload["login_url"] = loginURL
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
