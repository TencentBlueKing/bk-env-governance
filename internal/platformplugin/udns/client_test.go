package udns

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testLogger(t *testing.T) *zap.Logger {
	t.Helper()
	logger, err := zap.NewDevelopment()
	require.NoError(t, err)
	return logger
}

// udnsServerResp 模拟 UDNS 统一响应
type udnsServerResp struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
	Msg  string          `json:"msg"`
}

func TestClient_QueryAppsDomains_Success(t *testing.T) {
	wantData := map[string]interface{}{
		"count":  1,
		"data":   []map[string]interface{}{{"name": "app1", "domain": []string{"*.test.example.com."}, "operator": "op"}},
		"offset": 0,
		"limit":  100,
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openapi/v1/query_apps_domains", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	resp, err := client.QueryAppsDomains(context.Background(), &QueryAppsDomainsReq{
		User: "user",
		Name: []string{"app1"},
	})
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 1, resp.Count)
	assert.Len(t, resp.Data, 1)
	assert.Equal(t, "app1", resp.Data[0].Name)
}

func TestClient_QueryAppsDomains_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 1, Data: nil, Msg: "invalid app"}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	_, err := client.QueryAppsDomains(context.Background(), &QueryAppsDomainsReq{User: "user", Name: []string{"x"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "code=1")
}

func TestClient_QueryDomain_HasResult(t *testing.T) {
	wantData := map[string]interface{}{
		"count": 1,
		"data": []map[string]interface{}{
			{
				"id": "1", "name": "test.example.com.",
				"owner": "owner1", "operator": "op", "uTTL": 600,
				"description": "desc", "config": []map[string]interface{}{},
			},
		},
		"offset": 0,
		"limit":  100,
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openapi/v1/query_domain", r.URL.Path)
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	resp, err := client.QueryDomain(context.Background(), &QueryDomainReq{Name: []string{"test.example.com."}})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 1, resp.Count)
	assert.Len(t, resp.Data, 1)
	assert.Equal(t, "test.example.com.", resp.Data[0].Name)
	assert.Equal(t, "owner1", resp.Data[0].Owner)
}

func TestClient_QueryDomain_NoResult(t *testing.T) {
	wantData := map[string]interface{}{
		"count": 0, "data": []interface{}{}, "offset": 0, "limit": 100,
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	resp, err := client.QueryDomain(context.Background(), &QueryDomainReq{Name: []string{"none.example.com."}})
	require.NoError(t, err)
	assert.Equal(t, 0, resp.Count)
	assert.Empty(t, resp.Data)
}

func TestClient_AddDomain_Success(t *testing.T) {
	wantData := map[string]*DomainResult{
		"test.example.com.": {Message: "ok", Success: true},
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openapi/v1/add_domain", r.URL.Path)
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.AddDomain(context.Background(), []*AddDomainReq{
		{Name: "test.example.com.", Owner: "u", UTTL: 600, Config: []DomainConfig{{Content: "0.0.0.0", Route: "0-0-0", UType: 1}}},
	})
	require.NoError(t, err)
	require.NotNil(t, results["test.example.com."])
	assert.True(t, results["test.example.com."].Success)
}

func TestClient_AddDomain_PartialFailure(t *testing.T) {
	wantData := map[string]*DomainResult{
		"fail.example.com.": {Message: "duplicate", Success: false},
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.AddDomain(context.Background(), []*AddDomainReq{
		{Name: "fail.example.com.", Owner: "u", UTTL: 600, Config: []DomainConfig{}},
	})
	require.NoError(t, err)
	assert.False(t, results["fail.example.com."].Success)
}

func TestClient_DeleteDomain_Success(t *testing.T) {
	wantData := map[string]*DomainResult{
		"del.example.com.": {Message: "ok", Success: true},
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openapi/v1/del_domain", r.URL.Path)
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.DeleteDomain(context.Background(), &DeleteDomainReq{
		Name:   []string{"del.example.com."},
		Reason: "deleted by env-governance",
	})
	require.NoError(t, err)
	assert.True(t, results["del.example.com."].Success)
}

func TestClient_DeleteDomain_Idempotent(t *testing.T) {
	// 删除不存在的域名仍返回 200 + code 0，结果中该域名为 Success: true 或无该 key
	wantData := map[string]*DomainResult{}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.DeleteDomain(context.Background(), &DeleteDomainReq{
		Name:   []string{"none.example.com."},
		Reason: "deleted by env-governance",
	})
	require.NoError(t, err)
	assert.NotNil(t, results)
}

func TestClient_ModDomain_Success(t *testing.T) {
	wantData := map[string]*DomainResult{
		"test.example.com.": {Message: "ok", Success: true},
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openapi/v1/mod_domain", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.ModDomain(context.Background(), []*ModDomainReq{
		{Name: "test.example.com.", Owner: "u", UTTL: 300, Config: []DomainConfig{{Content: "1.2.3.4", Route: "0-0-0", UType: 1}}},
	})
	require.NoError(t, err)
	require.NotNil(t, results["test.example.com."])
	assert.True(t, results["test.example.com."].Success)
}

func TestClient_ModDomain_PartialFailure(t *testing.T) {
	wantData := map[string]*DomainResult{
		"fail.example.com.": {Message: "not found", Success: false},
	}
	dataBytes, _ := json.Marshal(wantData)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 0, Data: dataBytes, Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	results, err := client.ModDomain(context.Background(), []*ModDomainReq{
		{Name: "fail.example.com.", Owner: "u", UTTL: 300, Config: []DomainConfig{}},
	})
	require.NoError(t, err)
	assert.False(t, results["fail.example.com."].Success)
}

func TestClient_ModDomain_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 1, Data: nil, Msg: "permission denied"}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	_, err := client.ModDomain(context.Background(), []*ModDomainReq{
		{Name: "test.example.com.", Owner: "u", UTTL: 300},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "code=1")
}

func TestClient_doRequest_HTTPNonOK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	_, err := client.QueryDomain(context.Background(), &QueryDomainReq{Name: []string{"x"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "502")
}

func TestClient_doRequest_InvalidEnvelopeJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	_, err := client.QueryDomain(context.Background(), &QueryDomainReq{Name: []string{"x"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestClient_QueryDomain_InvalidDataPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := udnsServerResp{Code: 0, Data: json.RawMessage(`"not-an-object"`), Msg: ""}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "app", "token", true, 0, testLogger(t))
	_, err := client.QueryDomain(context.Background(), &QueryDomainReq{Name: []string{"x"}})
	require.Error(t, err)
}
