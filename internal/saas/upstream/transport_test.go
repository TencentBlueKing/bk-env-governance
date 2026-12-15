package upstream

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

func TestDirectRewriterPreservesHeadersAndSetsTarget(t *testing.T) {
	rw, err := NewDirectRewriter("http://gateway.internal:8080")
	require.NoError(t, err)
	assert.Equal(t, config.UpstreamModeDirect, rw.Mode())
	assert.Equal(t, "http://gateway.internal:8080", rw.TargetURL().String())

	inReq := httptest.NewRequest(http.MethodGet, "http://ui.local:3000/api/v1/spaces?page=1", nil)
	inReq.Header.Set("Authorization", "Bearer test-token")
	inReq.Header.Set("Cookie", "bk_ticket=abc123")
	inReq.Header.Set("X-Request-Id", "req-001")

	outReq := inReq.Clone(inReq.Context())
	pr := &httputil.ProxyRequest{In: inReq, Out: outReq}
	rw.Rewrite(pr)

	assert.Equal(t, "http", pr.Out.URL.Scheme)
	assert.Equal(t, "gateway.internal:8080", pr.Out.URL.Host)
	assert.Equal(t, "gateway.internal:8080", pr.Out.Host)
	assert.Equal(t, "/api/v1/spaces", pr.Out.URL.Path)
	assert.Equal(t, "page=1", pr.Out.URL.RawQuery)
	assert.Equal(t, "Bearer test-token", pr.Out.Header.Get("Authorization"))
	assert.Equal(t, "bk_ticket=abc123", pr.Out.Header.Get("Cookie"))
	assert.Equal(t, "req-001", pr.Out.Header.Get("X-Request-Id"))
}

func TestAPIGWRewriterSanitizesAndInjectsHeaders(t *testing.T) {
	rw, err := NewAPIGWRewriter(
		"https://apigw.example.com/api/bk-env/stag",
		config.APIGWConfig{
			AppCode:   "bkenv-saas",
			AppSecret: "top-secret",
		},
		"v1.2.3",
	)
	require.NoError(t, err)
	assert.Equal(t, config.UpstreamModeAPIGW, rw.Mode())

	inReq := httptest.NewRequest(http.MethodPost, "http://ui.local:3000/api/v1/spaces", nil)
	inReq.Header.Set("Cookie", "bk_ticket=ticket-xyz")
	inReq.Header.Set("Authorization", "Bearer forged")
	inReq.Header.Set("X-Bkapi-Jwt", "forged-jwt")
	inReq.Header.Set("X-Bkenvapi-Authorization", "forged-passthrough")
	inReq.Header.Set("X-Request-Id", "req-002")

	outReq := inReq.Clone(inReq.Context())
	pr := &httputil.ProxyRequest{In: inReq, Out: outReq}
	rw.Rewrite(pr)

	assert.Empty(t, pr.Out.Header.Get("Cookie"))
	assert.Empty(t, pr.Out.Header.Get("Authorization"))
	assert.Empty(t, pr.Out.Header.Get("X-Bkapi-Jwt"))
	assert.Equal(t, "bkenv-saas/v1.2.3", pr.Out.Header.Get("User-Agent"))
	assert.Equal(t, "req-002", pr.Out.Header.Get("X-Request-Id"))

	var bkapiAuth map[string]string
	require.NoError(t, json.Unmarshal([]byte(pr.Out.Header.Get("X-Bkapi-Authorization")), &bkapiAuth))
	assert.Equal(t, "bkenv-saas", bkapiAuth["bk_app_code"])
	assert.Equal(t, "top-secret", bkapiAuth["bk_app_secret"])
	assert.Equal(t, "ticket-xyz", bkapiAuth["bk_ticket"])

	var passthrough map[string]string
	require.NoError(t, json.Unmarshal([]byte(pr.Out.Header.Get("X-Bkenvapi-Authorization")), &passthrough))
	assert.Equal(t, "ticket-xyz", passthrough["bk_ticket"])
}

func TestRegistryAndExternalServices(t *testing.T) {
	reg, err := NewRegistry(config.UpstreamConfig{
		Bkenv: config.BkenvUpstreamConfig{
			Mode:     config.UpstreamModeDirect,
			Endpoint: "http://gateway:8080",
		},
		Services: map[string]config.ExternalServiceConfig{
			"bk_sops": {Endpoint: "https://apigw.example.com/api/bk-sops/prod"},
			"cmdb":    {Endpoint: "https://apigw.example.com/api/bk-cmdb/prod"},
		},
	}, "v1.0.0")
	require.NoError(t, err)

	assert.Equal(t, config.UpstreamModeDirect, reg.Bkenv().Mode())
	assert.Equal(t, []string{"bk_sops", "cmdb"}, reg.ServiceNames())

	u, ok := reg.ServiceURL("bk_sops")
	require.True(t, ok)
	assert.Equal(t, "https://apigw.example.com/api/bk-sops/prod", u.String())

	_, ok = reg.ServiceURL("unknown")
	assert.False(t, ok)
}
