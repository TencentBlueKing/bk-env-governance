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

func TestHTTPClient_CreateMySQL_HAApply_ShouldSendExpectedTicketPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		var authHeader map[string]string
		require.NoError(t, json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &authHeader))
		assert.Equal(t, "app-code", authHeader["bk_app_code"])
		assert.Equal(t, "app-secret", authHeader["bk_app_secret"])
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":1024,"status":"PENDING","details":{"db_version":"MySQL-8.0","charset":"utf8mb4"}}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.CreateMySQL(context.Background(), &CreateMySQLParams{
		BkBizID:      3,
		TicketType:   TicketTypeMySQLHAApply,
		BkCloudID:    0,
		CityCode:     "sz",
		Spec:         "2C4G",
		DBModuleID:   10,
		ClusterCount: 2,
		InstNum:      1,
		IPSource:     IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"backend_group": map[string]any{
				"spec_id": 1001,
				"count":   4,
				"location_spec": map[string]any{
					"city":         "sz",
					"sub_zone_ids": []int{},
				},
			},
			"proxy": map[string]any{
				"spec_id": 1002,
				"count":   4,
				"location_spec": map[string]any{
					"city":         "sz",
					"sub_zone_ids": []int{},
				},
			},
		},
		Domains: []DomainKey{
			{Key: "game_order"},
			{Key: "game_pay"},
		},
		StartMySQLPort:         30000,
		StartProxyPort:         50000,
		DisasterToleranceLevel: "NONE",
		Remark:                 "MySQL高可用部署",
		IgnoreDuplication:      false,
		RequestConfig: map[string]any{
			"notify": true,
		},
	}, "")
	require.NoError(t, err)
	assert.Equal(t, "1024", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeMySQLHAApply), captured["ticket_type"])
	assert.Equal(t, "MySQL高可用部署", captured["remark"])
	assert.Equal(t, false, captured["ignore_duplication"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(0), details["bk_cloud_id"])
	assert.Equal(t, "sz", details["city_code"])
	assert.Equal(t, "2C4G", details["spec"])
	assert.Equal(t, float64(10), details["db_module_id"])
	assert.Equal(t, float64(2), details["cluster_count"])
	assert.Equal(t, float64(1), details["inst_num"])
	assert.Equal(t, string(IPSourceResourcePool), details["ip_source"])
	assert.Equal(t, float64(30000), details["start_mysql_port"])
	assert.Equal(t, float64(50000), details["start_proxy_port"])
	assert.Equal(t, "NONE", details["disaster_tolerance_level"])

	resourceSpec, ok := details["resource_spec"].(map[string]any)
	require.True(t, ok)
	_, hasBackendGroup := resourceSpec["backend_group"]
	_, hasProxy := resourceSpec["proxy"]
	assert.True(t, hasBackendGroup)
	assert.True(t, hasProxy)

	domains, ok := details["domains"].([]any)
	require.True(t, ok)
	require.Len(t, domains, 2)
	firstDomain, ok := domains[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "game_order", firstDomain["key"])

	config, ok := captured["config"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, config["notify"])
}

func TestHTTPClient_CreateMySQL_SingleApply_ShouldUseBackendSpec(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":2048,"status":"PENDING"}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.CreateMySQL(context.Background(), &CreateMySQLParams{
		BkBizID:      3,
		TicketType:   TicketTypeMySQLSingleApply,
		BkCloudID:    1,
		DBModuleID:   20,
		ClusterCount: 1,
		IPSource:     IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"backend": map[string]any{
				"spec_id": 2001,
				"count":   2,
			},
		},
		Domains: []DomainKey{
			{Key: "single_order"},
		},
	}, "")
	require.NoError(t, err)
	assert.Equal(t, "2048", ticketID)

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	resourceSpec, ok := details["resource_spec"].(map[string]any)
	require.True(t, ok)
	_, hasBackend := resourceSpec["backend"]
	assert.True(t, hasBackend)
}

func TestHTTPClient_CreateMySQL_UnsupportedTicketType_ShouldReturnError(t *testing.T) {
	t.Parallel()

	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	_, err := client.CreateMySQL(context.Background(), &CreateMySQLParams{
		BkBizID:      3,
		TicketType:   "UNSUPPORTED",
		BkCloudID:    1,
		DBModuleID:   20,
		ClusterCount: 1,
		IPSource:     IPSourceResourcePool,
		ResourceSpec: map[string]any{"backend": map[string]any{"spec_id": 2001, "count": 2}},
		Domains:      []DomainKey{{Key: "single_order"}},
	}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported ticket type")
}

func TestHTTPClient_CreateMySQL_Non2xxShouldReturnError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"INVALID","message":"bad request","system":"dbm"}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.CreateMySQL(context.Background(), &CreateMySQLParams{
		BkBizID:      3,
		TicketType:   TicketTypeMySQLSingleApply,
		BkCloudID:    1,
		DBModuleID:   20,
		ClusterCount: 1,
		IPSource:     IPSourceResourcePool,
		ResourceSpec: map[string]any{"backend": map[string]any{"spec_id": 2001, "count": 2}},
		Domains:      []DomainKey{{Key: "single_order"}},
	}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "INVALID")
	assert.Contains(t, err.Error(), "bad request")
}

func TestHTTPClient_DeleteMySQL_ShouldSendDestroyTicketPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":2048}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("507", clusterLookupMeta{
		bkBizID:           2005000840,
		clusterType:       "tendbha",
		destroyTicketType: TicketTypeMySQLHADestroy,
	})

	ticketID, err := client.DeleteMySQL(context.Background(), "507", "")
	require.NoError(t, err)
	assert.Equal(t, "2048", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(2005000840), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeMySQLHADestroy), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	clusterIDs, ok := details["cluster_ids"].([]any)
	require.True(t, ok)
	require.Len(t, clusterIDs, 1)
	assert.Equal(t, float64(507), clusterIDs[0])
}

func TestHTTPClient_DisableMySQL_ShouldSendDisableTicketPayload(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":2049}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("507", clusterLookupMeta{
		bkBizID:           2005000840,
		clusterType:       "tendbha",
		destroyTicketType: TicketTypeMySQLHADestroy,
	})

	ticketID, err := client.DisableMySQL(context.Background(), "507", "")
	require.NoError(t, err)
	assert.Equal(t, "2049", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(2005000840), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeMySQLHADisable), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	clusterIDs, ok := details["cluster_ids"].([]any)
	require.True(t, ok)
	require.Len(t, clusterIDs, 1)
	assert.Equal(t, float64(507), clusterIDs[0])
}

func TestHTTPClient_DisableMySQL_NoCachedMeta_ShouldReturnClusterNotFound(t *testing.T) {
	t.Parallel()

	client := NewHTTPClientWithAppAuth("http://127.0.0.1:1", "app-code", "app-secret", "admin")

	_, err := client.DisableMySQL(context.Background(), "999", "")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClusterNotFound)
}

// sameNameMySQLClustersServer 返回同一 cluster_name 下的多个集群，仅 master_domain 不同。
// 形状取自 biz 132 真实 filter_clusters 返回（next2 分片下多个组件共用 cluster_name）。
func next3ClustersServer(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 21083767,
					"status": "normal",
					"phase": "online",
					"cluster_name": "next3",
					"cluster_type": "tendbha",
					"db_module_id": 731,
					"master_domain": "velocitylimiterdb.next3.lol.db",
					"cluster_access_port": 3306,
					"bk_biz_id": 132
				},
				{
					"id": 21083768,
					"status": "normal",
					"phase": "online",
					"cluster_name": "next3",
					"cluster_type": "tendbha",
					"db_module_id": 888,
					"master_domain": "leaderboardsdb.next3.lol.db",
					"cluster_access_port": 3306,
					"bk_biz_id": 132
				},
				{
					"id": 21083775,
					"status": "normal",
					"phase": "online",
					"cluster_name": "next3",
					"cluster_type": "tendbha",
					"db_module_id": 898,
					"master_domain": "capdb.next3.lol.db",
					"cluster_access_port": 3306,
					"bk_biz_id": 132
				}
			]
		}`))
	}))
}

func TestHTTPClient_FindMySQLCluster_SameClusterName_ShouldMatchByModuleID(t *testing.T) {
	t.Parallel()

	server := next3ClustersServer(t)
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindMySQLCluster(context.Background(), 132, "next3", ClusterTypeTenDBHA, 888)
	require.NoError(t, err)
	assert.Equal(t, "21083768", info.ClusterID)
	assert.Equal(t, "leaderboardsdb.next3.lol.db", info.Domain)
	assert.Equal(t, int32(3306), info.Port)
	assert.Equal(t, 132, info.BkBizID)
}

// 建单超时后重新申请的组件，其集群尚未建出来时必须报 not found，
// 绝不能绑到同环境下已经建好的兄弟组件的集群上。
func TestHTTPClient_FindMySQLCluster_ModuleNotCreatedYet_ShouldReturnNotFound(t *testing.T) {
	t.Parallel()

	server := next3ClustersServer(t)
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.FindMySQLCluster(context.Background(), 132, "next3", ClusterTypeTenDBHA, 3758)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClusterNotFound)
	assert.Contains(t, err.Error(), "db_module_id=3758")
}

// 存量集群由 DBA 手工建单，模块前缀写在了 domains[].key 里，
// DBM 只把 key 的最后一段存为 cluster_name，此时按域名前缀兜底匹配。
func TestHTTPClient_FindMySQLCluster_LegacyDomainKeyShape_ShouldStillMatch(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 1005001,
					"status": "normal",
					"cluster_name": "bgp2cloud",
					"cluster_type": "tendbha",
					"db_module_id": 650,
					"master_domain": "eogddb.bgp2cloud.lol.db",
					"bk_biz_id": 132
				},
				{
					"id": 1005002,
					"status": "normal",
					"cluster_name": "bgp2cloud",
					"cluster_type": "tendbha",
					"db_module_id": 650,
					"master_domain": "capdb.bgp2cloud.lol.db",
					"bk_biz_id": 132
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindMySQLCluster(
		context.Background(), 132, "eogddb.bgp2cloud", ClusterTypeTenDBHA, 650,
	)
	require.NoError(t, err)
	assert.Equal(t, "1005001", info.ClusterID)
	assert.Equal(t, "eogddb.bgp2cloud.lol.db", info.Domain)
}

// 存量域名存在 shdb.PAAS.lol.db、Lagrangedb.next2.lol.db 这类大写写法，
// 域名本身不区分大小写，匹配区分大小写会漏查并触发重复建单。
func TestHTTPClient_FindMySQLCluster_UppercaseName_ShouldMatchCaseInsensitively(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 1005563,
					"status": "normal",
					"cluster_name": "PAAS",
					"cluster_type": "tendbha",
					"db_module_id": 653,
					"master_domain": "shdb.PAAS.lol.db",
					"bk_biz_id": 132
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindMySQLCluster(context.Background(), 132, "paas", ClusterTypeTenDBHA, 653)
	require.NoError(t, err)
	assert.Equal(t, "1005563", info.ClusterID)
}

// 老环境共用字符集模块（如 650 对应 24 个集群），(cluster_name, db_module_id)
// 并非全局唯一，多命中时必须报错并列出候选域名，禁止取第一条。
func TestHTTPClient_FindMySQLCluster_MultipleMatches_ShouldReturnAmbiguousWithCandidates(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 2001,
					"status": "normal",
					"cluster_name": "global",
					"cluster_type": "tendbha",
					"db_module_id": 650,
					"master_domain": "rsodb-sz.global.lol.db",
					"bk_biz_id": 132
				},
				{
					"id": 2002,
					"status": "normal",
					"cluster_name": "global",
					"cluster_type": "tendbha",
					"db_module_id": 650,
					"master_domain": "rsodb-nj.global.lol.db",
					"bk_biz_id": 132
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.FindMySQLCluster(context.Background(), 132, "global", ClusterTypeTenDBHA, 650)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrMySQLClusterAmbiguous)
	assert.Contains(t, err.Error(), "rsodb-sz.global.lol.db")
	assert.Contains(t, err.Error(), "rsodb-nj.global.lol.db")
}

// 缺少 db_module_id 时只剩同名集群可比，必须直接报错，
// 不能退化成按 cluster_name 猜一个——那正是同名集群误绑的根因。
func TestHTTPClient_FindMySQLCluster_WithoutModuleID_ShouldReturnError(t *testing.T) {
	t.Parallel()

	server := next3ClustersServer(t)
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.FindMySQLCluster(context.Background(), 132, "next3", ClusterTypeTenDBHA, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db_module_id is required")
}
