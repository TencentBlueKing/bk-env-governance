package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/upstream"
)

func TestNewReverseProxySuccessAndError(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "ok")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer backend.Close()

	rw, err := upstream.NewDirectRewriter(backend.URL)
	require.NoError(t, err)

	handler := NewReverseProxy(rw, 5*time.Second, 50*time.Millisecond, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/environments", nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "ok", rec.Header().Get("X-Backend"))
	assert.Equal(t, "/api/v1/environments", rec.Body.String())

	// 关闭后端后验证 502 结构化响应
	backend.Close()
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/environments", nil)
	req.Header.Set("X-Request-Id", "req-err-1")
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"UPSTREAM_UNAVAILABLE"`)
	assert.Contains(t, rec.Body.String(), `"req-err-1"`)
}
