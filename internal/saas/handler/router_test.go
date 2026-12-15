package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/upstream"
)

type demoModule struct{}

func (demoModule) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /saas-api/v1/demo/ping", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"pong": "ok"})
	})
}

func TestRouterMetaCustomModuleAndNotFound(t *testing.T) {
	cfg := config.Default()
	cfg.Database.Enabled = true
	cfg.Upstream.Services["bk_sops"] = config.ExternalServiceConfig{
		Endpoint: "https://sops.example.com",
	}
	reg, err := upstream.NewRegistry(cfg.Upstream, cfg.Service.Version)
	require.NoError(t, err)

	router := NewRouter(Deps{
		Config:   cfg,
		Registry: reg,
	}, demoModule{})

	// 1. 内置 /saas-api/v1/meta
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/saas-api/v1/meta", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	var meta map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
	assert.Equal(t, "bkenv-saas", meta["service"])
	assert.Equal(t, true, meta["database_enabled"])

	// 2. 自定义扩展模块路由
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/saas-api/v1/demo/ping", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"pong":"ok"`)

	// 3. 未知路径返回 JSON 404
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/saas-api/v1/unknown", nil)
	req.Header.Set("X-Request-Id", "req-404")
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), `"NOT_FOUND"`)
	assert.Contains(t, rec.Body.String(), `"req-404"`)
}

func TestWriteErrorMappings(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/saas-api/v1/demo", nil)
	req.Header.Set("X-Request-Id", "req-err")

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "permission denied",
			err:        &authz.DeniedError{Permission: "env:delete", Reason: "forbidden"},
			wantStatus: http.StatusForbidden,
			wantCode:   "PERMISSION_DENIED",
		},
		{
			name:       "bad request",
			err:        authz.ErrBadRequest,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "conflict",
			err:        authz.ErrConflict,
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name: "upstream api error",
			err: &client.APIError{
				Service:    "bkenv",
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "INVALID_SPEC",
				Message:    "spec invalid",
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "INVALID_SPEC",
		},
		{
			name:       "unknown error",
			err:        errors.New("boom"),
			wantStatus: http.StatusBadGateway,
			wantCode:   "UPSTREAM_ERROR",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteError(rec, req, tc.err)
			assert.Equal(t, tc.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.wantCode)
			assert.Contains(t, rec.Body.String(), "req-err")
		})
	}
}
