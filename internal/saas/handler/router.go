// Package handler 提供 /saas-api/v1/* 的模块化路由注册与统一 JSON 响应/错误映射。
package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/store"
	"github.com/Tencent/bk-env-governance/internal/saas/upstream"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	headerRequestID = "X-Request-Id"
	contentTypeJSON = "application/json; charset=utf-8"
)

// Module 定义 /saas-api/v1/* 子业务模块的路由注册协议。
type Module interface {
	Register(mux *http.ServeMux)
}

// Deps 汇总业务 Handler 可用的核心依赖（严禁引用底层业务 internal/* 包）。
type Deps struct {
	Config   *config.Config
	Registry *upstream.Registry
	Clients  *client.Manager
	Store    *store.Store
	Authz    authz.PermissionChecker
	Logger   log.Logger
}

// NewRouter 组装所有 /saas-api/v1/* 业务模块与兜底 JSON 404 处理器。
func NewRouter(deps Deps, modules ...Module) http.Handler {
	mux := http.NewServeMux()

	metaMod := NewMetaModule(deps)
	metaMod.Register(mux)

	for _, mod := range modules {
		if mod != nil {
			mod.Register(mux)
		}
	}

	mux.HandleFunc("/saas-api/", HandleNotFound)
	return mux
}

// MetaModule 提供 GET /saas-api/v1/meta 服务元数据接口。
type MetaModule struct {
	deps Deps
}

// NewMetaModule 创建元数据模块。
func NewMetaModule(deps Deps) *MetaModule {
	return &MetaModule{deps: deps}
}

// Register 注册 /saas-api/v1/meta 路由。
func (m *MetaModule) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /saas-api/v1/meta", m.handleMeta)
}

func (m *MetaModule) handleMeta(w http.ResponseWriter, _ *http.Request) {
	serviceName := ""
	version := ""
	dbEnabled := false
	if m.deps.Config != nil {
		serviceName = m.deps.Config.Service.Name
		version = m.deps.Config.Service.Version
		dbEnabled = m.deps.Config.Database.Enabled
	}

	bkenvMode := ""
	externalServices := []string{}
	if m.deps.Registry != nil {
		bkenvMode = m.deps.Registry.Bkenv().Mode()
		externalServices = m.deps.Registry.ServiceNames()
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"service":           serviceName,
		"version":           version,
		"bkenv_mode":        bkenvMode,
		"database_enabled":  dbEnabled,
		"external_services": externalServices,
	})
}

// HandleNotFound 返回结构化的 JSON 404 响应。
func HandleNotFound(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusNotFound, map[string]string{
		"code":       "NOT_FOUND",
		"message":    "saas api endpoint not found",
		"path":       r.URL.Path,
		"request_id": r.Header.Get(headerRequestID),
	})
}

// WriteJSON 输出 JSON 响应。
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// WriteError 将权限错误、业务冲突与上游 APIError 映射为标准 JSON 错误响应。
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	reqID := ""
	if r != nil {
		reqID = r.Header.Get(headerRequestID)
	}

	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.Code
		if code == "" {
			code = "UPSTREAM_ERROR"
		}
		WriteJSON(w, apiErr.StatusCode, map[string]any{
			"code":       code,
			"message":    apiErr.Message,
			"service":    apiErr.Service,
			"request_id": reqID,
		})
		return
	}

	status := authz.HTTPStatus(err)
	code := "INTERNAL_ERROR"
	switch status {
	case http.StatusForbidden:
		code = "PERMISSION_DENIED"
	case http.StatusBadRequest:
		code = "BAD_REQUEST"
	case http.StatusConflict:
		code = "CONFLICT"
	case http.StatusBadGateway:
		code = "UPSTREAM_ERROR"
	}

	WriteJSON(w, status, map[string]any{
		"code":       code,
		"message":    err.Error(),
		"request_id": reqID,
	})
}
