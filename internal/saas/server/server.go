// Package server 组装 UI 专属后端的 HTTP 路由、静态资源托管、/__env.js 动态下发与中间件。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/handler"
	"github.com/Tencent/bk-env-governance/internal/saas/proxy"
	"github.com/Tencent/bk-env-governance/internal/saas/store"
	"github.com/Tencent/bk-env-governance/internal/saas/upstream"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	headerRequestID      = "X-Request-Id"
	contentTypeJSON      = "application/json; charset=utf-8"
	contentTypeJS        = "application/javascript; charset=utf-8"
	defaultReadyzTimeout = 2 * time.Second
	dbStatusDisabled     = "disabled"
	dbStatusOK           = "ok"
	dbStatusUnhealthy    = "unhealthy"
)

// DBPinger 定义就绪探针使用的数据库连通性检查接口。
type DBPinger interface {
	Ping(ctx context.Context) error
}

// Option 定义 Server 初始化可选参数。
type Option func(*Server)

// WithDBPinger 注入数据库连通性检查器，供 /readyz 就绪探针使用。
func WithDBPinger(pinger DBPinger) Option {
	return func(s *Server) {
		s.dbPinger = pinger
	}
}

// WithStore 注入 SaaS 独立数据库存储句柄（同时自动接入 /readyz 探活）。
func WithStore(st *store.Store) Option {
	return func(s *Server) {
		s.store = st
		if st != nil {
			s.dbPinger = st
		}
	}
}

// WithClientManager 注入自定义出站 HTTP 客户端管理器。
func WithClientManager(mgr *client.Manager) Option {
	return func(s *Server) {
		s.clients = mgr
	}
}

// WithModules 注册额外的 /saas-api/v1/* 业务路由模块。
func WithModules(modules ...handler.Module) Option {
	return func(s *Server) {
		s.modules = append(s.modules, modules...)
	}
}

// WithAuthenticator 注入自定义登录态校验器（主要用于测试注入 mock bklogin）。
func WithAuthenticator(authenticator *auth.Authenticator) Option {
	return func(s *Server) {
		s.authenticator = authenticator
	}
}

// WithPermissionChecker 注入自定义权限检查器（如未来切换至 IAM 实现）。
func WithPermissionChecker(checker authz.PermissionChecker) Option {
	return func(s *Server) {
		s.permChecker = checker
	}
}

// Server 封装 UI 专属后端的 HTTP 服务与依赖。
type Server struct {
	cfg           *config.Config
	registry      *upstream.Registry
	clients       *client.Manager
	store         *store.Store
	dbPinger      DBPinger
	authenticator *auth.Authenticator
	permChecker   authz.PermissionChecker
	modules       []handler.Module
	logger        log.Logger
	handler       http.Handler
}

// New 创建并初始化 UI 专属后端 HTTP 服务实例。
func New(cfg *config.Config, logger log.Logger, opts ...Option) (*Server, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config must not be nil")
	}
	reg, err := upstream.NewRegistry(cfg.Upstream, cfg.Service.Version)
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:      cfg,
		registry: reg,
		logger:   logger,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.clients == nil {
		mgr, err := client.NewManager(cfg.Upstream, cfg.Service.Version)
		if err != nil {
			return nil, fmt.Errorf("initialize client manager: %w", err)
		}
		s.clients = mgr
	}
	if s.authenticator == nil {
		authN, err := auth.NewAuthenticator(cfg.Auth, nil, logger)
		if err != nil {
			return nil, fmt.Errorf("initialize authenticator: %w", err)
		}
		s.authenticator = authN
	}
	if s.permChecker == nil {
		baseChecker, err := authz.NewBkenvChecker(s.clients.Bkenv())
		if err != nil {
			return nil, fmt.Errorf("initialize permission checker: %w", err)
		}
		s.permChecker = authz.NewCachedChecker(baseChecker, cfg.Authz.CacheTTL)
	}
	s.handler = s.buildHandler()
	return s, nil
}

// Handler 返回完整的 HTTP 处理器（已挂载请求追踪、日志与 Panic 恢复中间件）。
func (s *Server) Handler() http.Handler {
	return s.handler
}

// HTTPServer 构造带超时参数的 *http.Server。
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Addr:         s.cfg.ListenAddr(),
		Handler:      s.handler,
		ReadTimeout:  s.cfg.Server.ReadTimeout,
		WriteTimeout: s.cfg.Server.WriteTimeout,
		IdleTimeout:  s.cfg.Server.IdleTimeout,
	}
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.HandleFunc("GET /__env.js", s.handleRuntimeEnvJS)

	csrfMW := auth.CSRFMiddleware(s.cfg.Auth)
	protected := func(h http.Handler) http.Handler {
		return s.authenticator.Middleware(csrfMW(h))
	}

	// 可选本地承接 /api/v1/auth/*（默认关闭，透传至 bkenv gateway；切 apigw 或独立部署时开启）。
	if s.cfg.Auth.LocalRoutes {
		s.authenticator.RegisterLocalRoutes(mux)
	}

	// /api/* 统一经由可切换的 bkenv 反向代理转发（现阶段 direct 模式直连 cmd/gateway）。
	bkenvProxy := proxy.NewReverseProxy(
		s.registry.Bkenv(),
		s.cfg.Upstream.Bkenv.Timeout,
		s.cfg.Upstream.Bkenv.FlushInterval,
		s.logger,
	)
	mux.Handle("/api/", protected(bkenvProxy))

	// /saas-api/v1/* 经由模块化路由注册（统一承载元数据、业务聚合与外部平台交互接口）。
	deps := handler.Deps{
		Config:   s.cfg,
		Registry: s.registry,
		Clients:  s.clients,
		Store:    s.store,
		Authz:    s.permChecker,
		Logger:   s.logger,
	}
	modules := append([]handler.Module{handler.NewWorkbenchModule(deps)}, s.modules...)
	saasRouter := handler.NewRouter(deps, modules...)
	mux.Handle("/saas-api/", protected(saasRouter))

	// 兜底托管前端 SPA 静态资源与 history fallback。
	mux.Handle("/", s.newSPAHandler())

	return s.recoverMiddleware(s.requestIDMiddleware(auth.CredentialMiddleware(s.accessLogMiddleware(mux))))
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"status":     "ready",
		"bkenv_mode": s.registry.Bkenv().Mode(),
		"database":   dbStatusDisabled,
	}

	if s.dbPinger != nil {
		timeout := s.cfg.Database.PingTimeout
		if timeout <= 0 {
			timeout = defaultReadyzTimeout
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		err := s.dbPinger.Ping(ctx)
		cancel()
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("readyz database ping failed",
					log.String("request_id", r.Header.Get(headerRequestID)),
					log.Error(err),
				)
			}
			resp["status"] = "not_ready"
			resp["database"] = dbStatusUnhealthy
			resp["error"] = "database ping failed"
			writeJSON(w, http.StatusServiceUnavailable, resp)
			return
		}
		resp["database"] = dbStatusOK
	}

	writeJSON(w, http.StatusOK, resp)
}

// handleRuntimeEnvJS 动态生成前端运行时配置脚本，替代原 entrypoint.sh 写盘逻辑。
//
// 同时下发 CSRF Cookie 名与请求头名，前端据此读取 Cookie 并写入请求头，避免与后端配置不一致。
// 开启 CSRF 时在此预先下发令牌 Cookie：index.html 在应用启动前加载本脚本，
// 确保首个请求即使是写请求也能带上令牌。
func (s *Server) handleRuntimeEnvJS(w http.ResponseWriter, r *http.Request) {
	payload := map[string]string{
		"BK_API_URL":            s.cfg.FrontendEnv.BKAPIURL,
		"BK_LOGIN_URL":          s.cfg.FrontendEnv.BKLoginURL,
		"BK_LOGIN_CALLBACK_URL": s.cfg.FrontendEnv.BKLoginCallbackURL,
		"BK_ENABLE_LOGIN":       s.cfg.FrontendEnv.BKEnableLogin,
		"BK_USER_WEB_URL":       s.cfg.FrontendEnv.BKUserWebURL,
		"BK_CSRF_COOKIE_NAME":   s.cfg.Auth.CSRFCookieName,
		"BK_CSRF_HEADER_NAME":   s.cfg.Auth.CSRFHeaderName,
	}
	if s.cfg.Auth.CSRFEnabled {
		auth.EnsureCSRFCookie(w, r, s.cfg.Auth.CSRFCookieName)
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"code":    "INTERNAL_ERROR",
			"message": "failed to render runtime env",
		})
		return
	}

	w.Header().Set("Content-Type", contentTypeJS)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("window.__ENV__ = "))
	_, _ = w.Write(encoded)
	_, _ = w.Write([]byte(";\n"))
}

func (s *Server) newSPAHandler() http.Handler {
	staticDir := filepath.Clean(s.cfg.Static.Dir)
	indexPath := filepath.Join(staticDir, s.cfg.Static.IndexFile)
	fileServer := http.FileServer(http.Dir(staticDir))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		cleanPath := path.Clean("/" + r.URL.Path)
		relPath := strings.TrimPrefix(cleanPath, "/")

		if relPath != "" {
			candidate := filepath.Join(staticDir, filepath.FromSlash(relPath))
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				if strings.HasPrefix(cleanPath, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}

		// 前端路由 history fallback：未命中静态文件时回退至 index.html。
		if _, err := os.Stat(indexPath); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, indexPath)
	})
}

func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get(headerRequestID))
		if reqID == "" {
			reqID = uuid.NewString()
			r.Header.Set(headerRequestID, reqID)
		}
		w.Header().Set(headerRequestID, reqID)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) accessLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)

		if s.logger == nil {
			return
		}
		fields := []zap.Field{
			log.String("request_id", r.Header.Get(headerRequestID)),
			log.String("method", r.Method),
			log.String("path", r.URL.Path),
			log.Int("status", rw.status),
			log.Duration("latency", time.Since(start)),
		}
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			s.logger.Debug("http request", fields...)
			return
		}
		s.logger.Info("http request", fields...)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if s.logger != nil {
					s.logger.Error("panic recovered",
						log.String("request_id", r.Header.Get(headerRequestID)),
						log.String("path", r.URL.Path),
						log.Any("panic", rec),
					)
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{
					"code":       "INTERNAL_ERROR",
					"message":    "internal server error",
					"request_id": r.Header.Get(headerRequestID),
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush 透传 http.Flusher，确保反向代理的流式响应/SSE 正常工作。
func (w *statusResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
