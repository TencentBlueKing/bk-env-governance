package bkcc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestSearchBusinesses(t *testing.T) {
	t.Parallel()

	t.Run("returns businesses and sends identity headers", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod     string
			gotPath       string
			gotAuthHeader string
			gotBody       map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{
				"result": true,
				"code": 0,
				"message": "ok",
				"data": {
					"count": 1,
					"info": [{
						"bk_biz_id": 2,
						"bk_biz_name": "蓝鲸游戏",
						"bk_biz_maintainer": "alice",
						"bk_supplier_account": "0"
					}]
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		resp, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(
			auth.NewCredential(auth.CredTypeBkTicket, "ticket-value"),
		), SearchBusinessesParams{
			Keyword: "蓝鲸",
		})
		require.NoError(t, err)
		require.Equal(t, http.MethodPost, gotMethod)
		require.Equal(t, "/api/v3/open/biz/search/0", gotPath)

		var payload map[string]string
		require.NoError(t, json.Unmarshal([]byte(gotAuthHeader), &payload))
		require.Equal(t, map[string]string{
			"bk_app_code":   "bk-env-governance",
			"bk_app_secret": "secret",
			"bk_username":   "alice",
			"bk_ticket":     "ticket-value",
		}, payload)

		require.Equal(t, float64(0), gotBody["page"].(map[string]any)["start"])
		require.Equal(t, float64(200), gotBody["page"].(map[string]any)["limit"])
		requireFilterRules(t, gotBody, []map[string]any{
			{"field": "bk_biz_maintainer", "operator": "contains", "value": "alice"},
			{"field": "bk_biz_name", "operator": "contains", "value": "蓝鲸"},
		})

		require.Equal(t, int64(1), resp.Count)
		require.Len(t, resp.Businesses, 1)
		require.Equal(t, int64(2), resp.Businesses[0].BkBizID)
		require.Equal(t, "蓝鲸游戏", resp.Businesses[0].BkBizName)
		require.Equal(t, "alice", resp.Businesses[0].BkBizMaintainer)
	})

	// CMDB 按 fields 回填全部字段，空值是 JSON null，应视为空串而不是 panic。
	t.Run("treats null string fields as empty", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{
				"result": true,
				"code": 0,
				"message": "ok",
				"data": {
					"count": 1,
					"info": [{
						"bk_biz_id": 2,
						"bk_biz_name": "蓝鲸游戏",
						"bk_biz_maintainer": "alice",
						"bk_biz_productor": null,
						"bk_biz_developer": null,
						"bk_biz_tester": null,
						"bs2_name_id": null
					}]
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		resp, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{})
		require.NoError(t, err)
		require.Len(t, resp.Businesses, 1)
		require.Equal(t, "蓝鲸游戏", resp.Businesses[0].BkBizName)
		require.Equal(t, "alice", resp.Businesses[0].BkBizMaintainer)
		require.Empty(t, resp.Businesses[0].BkBizProductor)
		require.Empty(t, resp.Businesses[0].BkBizDeveloper)
		require.Empty(t, resp.Businesses[0].BkBizTester)
		require.Empty(t, resp.Businesses[0].Level2BizID)
	})

	// CMDB Open API 按用户凭证识别调用方，仅有操作人、没有 ticket/token 时必须拒绝。
	t.Run("rejects username without credential", func(t *testing.T) {
		t.Parallel()

		_, err := newTestClient(t, "http://example.invalid").SearchBusinesses(
			aliceCtx(auth.Credential{}), SearchBusinessesParams{})
		require.ErrorIs(t, err, gateway.ErrCredentialRequired)
	})

	t.Run("rejects empty credential", func(t *testing.T) {
		t.Parallel()

		_, err := newTestClient(t, "http://example.invalid").SearchBusinesses(
			context.Background(), SearchBusinessesParams{})
		require.ErrorIs(t, err, gateway.ErrCredentialRequired)
	})

	t.Run("rejects credential without username", func(t *testing.T) {
		t.Parallel()

		_, err := newTestClient(t, "http://example.invalid").SearchBusinesses(
			credCtx(ticketCred()), SearchBusinessesParams{})
		require.ErrorIs(t, err, gateway.ErrUsernameRequired)
	})

	t.Run("empty keyword still filters by maintainer", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"result":true,"code":0,"message":"ok","data":{"count":0,"info":[]}}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{
			Keyword: "   ",
		})
		require.NoError(t, err)
		requireFilterRules(t, gotBody, []map[string]any{
			{"field": "bk_biz_maintainer", "operator": "contains", "value": "alice"},
		})
		require.Equal(t, float64(0), gotBody["page"].(map[string]any)["start"])
		require.Equal(t, float64(200), gotBody["page"].(map[string]any)["limit"])
	})

	t.Run("filters by bk_biz_id", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{
				"result": true,
				"code": 0,
				"message": "ok",
				"data": {"count":1,"info":[{"bk_biz_id":42,"bk_biz_name":"蓝鲸平台","bs2_name_id":2001}]}
			}`))
		}))
		t.Cleanup(ts.Close)

		resp, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{
			BkBizID: 42,
		})
		require.NoError(t, err)
		require.Equal(t, int64(42), resp.Businesses[0].BkBizID)
		require.Equal(t, "2001", resp.Businesses[0].Level2BizID)

		requireFilterRules(t, gotBody, []map[string]any{
			{"field": "bk_biz_maintainer", "operator": "contains", "value": "alice"},
			{"field": "bk_biz_id", "operator": "equal", "value": float64(42)},
		})
	})

	t.Run("returns error when cmdb code is not zero", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"result":false,"code":1,"message":"permission denied","data":{}}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{})
		require.Error(t, err)
		require.Contains(t, err.Error(), "permission denied")
	})

	t.Run("maps 401/403 to gateway identity sentinels", func(t *testing.T) {
		t.Parallel()

		tests := map[int]error{
			http.StatusUnauthorized: gateway.ErrUnauthenticated,
			http.StatusForbidden:    gateway.ErrPermissionDenied,
		}
		for statusCode, wantErr := range tests {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"message":"no access"}`))
			}))
			t.Cleanup(ts.Close)

			_, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{})
			require.ErrorIs(t, err, wantErr)
		}
	})

	t.Run("includes http error body", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream boom"))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).SearchBusinesses(aliceCtx(ticketCred()), SearchBusinessesParams{})
		require.Error(t, err)
		require.Contains(t, err.Error(), "HTTP 500")
		require.Contains(t, err.Error(), "upstream boom")
	})

}

func TestNewRequest_AuthRequirements(t *testing.T) {
	t.Parallel()

	c := newTestClient(t, "http://example.invalid").(*client)

	t.Run("no requirement allows empty identity", func(t *testing.T) {
		t.Parallel()
		_, err := c.newRequest(context.Background())
		require.NoError(t, err)
	})

	t.Run("RequireCredential rejects empty identity", func(t *testing.T) {
		t.Parallel()
		_, err := c.newRequest(context.Background(), gateway.RequireCredential)
		require.ErrorIs(t, err, gateway.ErrCredentialRequired)
	})
}

func requireFilterRules(t *testing.T, body map[string]any, want []map[string]any) {
	t.Helper()
	filter, ok := body["biz_property_filter"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "AND", filter["condition"])
	rules, ok := filter["rules"].([]any)
	require.True(t, ok)
	require.Len(t, rules, len(want))
	for i, rule := range want {
		got, ok := rules[i].(map[string]any)
		require.True(t, ok)
		require.Equal(t, rule["field"], got["field"])
		require.Equal(t, rule["operator"], got["operator"])
		require.Equal(t, rule["value"], got["value"])
	}
}

func newTestClient(t *testing.T, urlTmpl string) Client {
	t.Helper()
	gw, err := gateway.New(gateway.Config{
		URLTmpl:   urlTmpl,
		AppCode:   "bk-env-governance",
		AppSecret: "secret",
	}, APIName, zap.NewNop())
	require.NoError(t, err)
	return NewClient(gw)
}

func ticketCred() auth.Credential {
	return auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")
}

func aliceCtx(cred auth.Credential) context.Context {
	md := metadata.Pairs("x-user-name", "alice")
	if !cred.IsEmpty() {
		md.Set("x-user-credential-type", cred.Type)
		md.Set("x-user-credential-value", cred.Value)
	}
	return metadata.NewIncomingContext(context.Background(), md)
}

func credCtx(cred auth.Credential) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-credential-type", cred.Type,
		"x-user-credential-value", cred.Value,
	))
}
