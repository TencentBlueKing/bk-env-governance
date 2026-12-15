package bkcc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestListHostsByIP(t *testing.T) {
	// 测试场景：后台任务仅提供操作人，网关鉴权及筛选字段准确。
	t.Parallel()
	c := hostTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v3/hosts/list_hosts_without_app", r.URL.Path)
		var authorization map[string]string
		require.NoError(t, json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &authorization))
		require.Equal(t, "alice", authorization["bk_username"])
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, map[string]any{"condition": "AND", "rules": []any{
			map[string]any{"field": "bk_host_innerip", "operator": "equal", "value": "10.2.3.4"},
		}}, body["host_property_filter"])
		_, _ = w.Write([]byte(`{"result":true,"code":0,"data":{"count":1,"info":[
			{"bk_host_id":9007199254740993,"bk_host_innerip":"10.2.3.4","bk_asset_id":"asset"}]}}`))
	}))
	got, err := c.ListHostsByIP(aliceCtx(auth.Credential{}), "10.2.3.4")
	require.NoError(t, err)
	require.Equal(t, []Host{{ID: 9007199254740993, IP: "10.2.3.4", AssetID: "asset"}}, got)
}

func TestListHostsByIPFailures(t *testing.T) {
	// 测试场景：业务失败、HTTP 失败和缺操作人均返回错误。
	t.Parallel()
	for _, response := range []string{`{"result":false,"code":0}`, `{"result":true,"code":1}`, `not-json`} {
		c := hostTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(response))
		}))
		_, err := c.ListHostsByIP(aliceCtx(auth.Credential{}), "10.2.3.4")
		require.Error(t, err)
	}
	c := hostTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	_, err := c.ListHostsByIP(aliceCtx(auth.Credential{}), "10.2.3.4")
	var httpErr *gateway.HTTPError
	require.ErrorAs(t, err, &httpErr)
	require.Equal(t, http.StatusForbidden, httpErr.StatusCode)
	_, err = c.ListHostsByIP(context.Background(), "10.2.3.4")
	require.ErrorIs(t, err, gateway.ErrUsernameRequired)
}

func hostTestClient(t *testing.T, handler http.Handler) HostClient {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	gw, err := gateway.New(gateway.Config{
		URLTmpl: ts.URL, AppCode: "bk-env-governance", AppSecret: "secret",
	}, APIName, zap.NewNop())
	require.NoError(t, err)
	return NewHostClient(gw)
}
