package dbm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validClusterApplyParams() *CreateRedisParams {
	return &CreateRedisParams{
		BkBizID: 3, TicketType: TicketTypeRedisClusterApply,
		ClusterName: "test-cluster", ClusterType: "TwemproxyRedisInstance",
		DBVersion: "Redis-6", ProxyPort: 50000, ClusterShardNum: 2,
		IPSource: IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"backend_group": map[string]any{"spec_id": 1, "count": 1},
			"proxy":         map[string]any{"spec_id": 2, "count": 2},
		},
		IdempotencyKey: "idem-cluster-01",
	}
}

func validInsApplyParams() *CreateRedisParams {
	return &CreateRedisParams{
		BkBizID: 3, TicketType: TicketTypeRedisInsApply,
		ClusterType: "RedisInstance", DBVersion: "Redis-6",
		IPSource: IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"backend_group": map[string]any{"spec_id": 1, "count": 1},
		},
		Infos:          []RedisInsInfo{{ClusterName: "test-ins-01", Databases: 2}},
		IdempotencyKey: "idem-ins-01",
	}
}

func TestHTTPClient_CreateRedis_ValidateParams_BkBizIDRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.BkBizID = 0
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bk_biz_id")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterTypeRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.ClusterType = ""
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster_type")
}

func TestHTTPClient_CreateRedis_ValidateParams_IPSourceRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.IPSource = ""
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ip_source")
}

func TestHTTPClient_CreateRedis_ValidateParams_ResourceSpecRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.ResourceSpec = nil
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resource_spec")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterApply_ClusterNameRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.ClusterName = ""
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster_name")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterApply_DBVersionRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.DBVersion = ""
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db_version")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterApply_ProxyPortRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.ProxyPort = 0
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "proxy_port")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterApply_ClusterShardNumRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.ClusterShardNum = 0
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster_shard_num")
}

func TestHTTPClient_CreateRedis_ValidateParams_ClusterApply_ResourceSpecNeedsBackendGroupAndProxy(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")

	params := validClusterApplyParams()
	params.ResourceSpec = map[string]any{
		"proxy": map[string]any{"spec_id": 2, "count": 2},
	}
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "backend_group")

	params2 := validClusterApplyParams()
	params2.ResourceSpec = map[string]any{
		"backend_group": map[string]any{"spec_id": 1, "count": 1},
	}
	_, err = client.CreateRedis(context.Background(), params2, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "proxy")
}

func TestHTTPClient_CreateRedis_ValidateParams_InsApply_InfosRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validInsApplyParams()
	params.Infos = nil
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "infos")
}

func TestHTTPClient_CreateRedis_ValidateParams_InsApply_DBVersionRequired(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validInsApplyParams()
	params.DBVersion = ""
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db_version")
}

func TestHTTPClient_CreateRedis_ValidateParams_UnsupportedTicketType(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.TicketType = "UNSUPPORTED"
	_, err := client.CreateRedis(context.Background(), params, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported ticket type")
}

// --- CreateRedis Success Tests ---

func TestHTTPClient_CreateRedis_ClusterApply_ShouldSendExpectedPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var authHeader map[string]string
		require.NoError(t, json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &authHeader))
		assert.Equal(t, "app-code", authHeader["bk_app_code"])
		assert.Equal(t, "app-secret", authHeader["bk_app_secret"])

		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":5001}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	params := validClusterApplyParams()
	params.BkCloudID = 0
	params.DBAppAbbr = "testapp"
	params.ClusterAlias = "test-alias"
	params.ProxyPwd = "secret123"
	params.CityCode = "sz"
	params.DisasterToleranceLevel = "NONE"
	params.Remark = "Redis集群部署"
	params.IgnoreDuplication = true

	ticketID, err := client.CreateRedis(context.Background(), params, "")
	require.NoError(t, err)
	assert.Equal(t, "5001", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeRedisClusterApply), captured["ticket_type"])
	assert.Equal(t, "Redis集群部署", captured["remark"])
	assert.Equal(t, true, captured["ignore_duplication"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(0), details["bk_cloud_id"])
	assert.Equal(t, "testapp", details["db_app_abbr"])
	assert.Equal(t, "test-cluster", details["cluster_name"])
	assert.Equal(t, "test-alias", details["cluster_alias"])
	assert.Equal(t, "TwemproxyRedisInstance", details["cluster_type"])
	assert.Equal(t, "Redis-6", details["db_version"])
	assert.Equal(t, float64(50000), details["proxy_port"])
	assert.Equal(t, "secret123", details["proxy_pwd"])
	assert.Equal(t, "sz", details["city_code"])
	assert.Equal(t, "NONE", details["disaster_tolerance_level"])
	assert.Equal(t, float64(2), details["cluster_shard_num"])
	assert.Equal(t, string(IPSourceResourcePool), details["ip_source"])

	resourceSpec, ok := details["resource_spec"].(map[string]any)
	require.True(t, ok)
	_, hasBackendGroup := resourceSpec["backend_group"]
	_, hasProxy := resourceSpec["proxy"]
	assert.True(t, hasBackendGroup)
	assert.True(t, hasProxy)

	cached, err := client.GetCreateTicketIDByIdempotencyKey(context.Background(), "idem-cluster-01")
	require.NoError(t, err)
	assert.Equal(t, "5001", cached)
}

func TestHTTPClient_CreateRedis_InsApply_ShouldSendExpectedPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":5002}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	params := validInsApplyParams()
	params.BkCloudID = 0
	params.DBAppAbbr = "testapp"
	params.Port = 6379
	params.CityCode = "sz"
	params.DisasterToleranceLevel = "NONE"
	params.AppendApply = false
	params.Remark = "Redis主从部署"

	ticketID, err := client.CreateRedis(context.Background(), params, "")
	require.NoError(t, err)
	assert.Equal(t, "5002", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeRedisInsApply), captured["ticket_type"])
	assert.Equal(t, "Redis主从部署", captured["remark"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(0), details["bk_cloud_id"])
	assert.Equal(t, "testapp", details["db_app_abbr"])
	assert.Equal(t, "RedisInstance", details["cluster_type"])
	assert.Equal(t, "Redis-6", details["db_version"])
	assert.Equal(t, float64(6379), details["port"])
	assert.Equal(t, "sz", details["city_code"])
	assert.Equal(t, "NONE", details["disaster_tolerance_level"])
	assert.Equal(t, false, details["append_apply"])
	assert.Equal(t, string(IPSourceResourcePool), details["ip_source"])

	infos, ok := details["infos"].([]any)
	require.True(t, ok)
	require.Len(t, infos, 1)
	firstInfo, ok := infos[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "test-ins-01", firstInfo["cluster_name"])
	assert.Equal(t, float64(2), firstInfo["databases"])

	resourceSpec, ok := details["resource_spec"].(map[string]any)
	require.True(t, ok)
	_, hasBackendGroup := resourceSpec["backend_group"]
	assert.True(t, hasBackendGroup)
}

// --- DeleteRedis / DisableRedis Tests ---

func TestHTTPClient_DeleteRedis_ShouldSendDestroyPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":6001}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("801", clusterLookupMeta{
		bkBizID:           3,
		clusterType:       "TwemproxyRedisInstance",
		destroyTicketType: TicketTypeRedisDestroy,
	})

	ticketID, err := client.DeleteRedis(context.Background(), "801", "")
	require.NoError(t, err)
	assert.Equal(t, "6001", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeRedisDestroy), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	assert.Equal(t, float64(801), details["cluster_id"])
}

func TestHTTPClient_DeleteRedis_NoCachedMeta_ShouldReturnError(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	_, err := client.DeleteRedis(context.Background(), "999", "")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClusterNotFound)
}

func TestHTTPClient_DisableRedis_ShouldSendClosePayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":6002}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("801", clusterLookupMeta{
		bkBizID:           3,
		clusterType:       "TwemproxyRedisInstance",
		destroyTicketType: TicketTypeRedisDestroy,
	})

	ticketID, err := client.DisableRedis(context.Background(), "801", "")
	require.NoError(t, err)
	assert.Equal(t, "6002", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeRedisProxyClose), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	assert.Equal(t, float64(801), details["cluster_id"])
}
