package dbm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestHTTPClient_FindClusterByName_ShouldLogRequestURL(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 507,
					"status": "normal",
					"phase": "online",
					"cluster_name": "game_order",
					"cluster_access_port": 10000,
					"cluster_type": "tendbha",
					"master_domain": "my57db.game_order.dbmtest.db",
					"bk_biz_id": 2001,
					"major_version": "MySQL-5.7",
					"create_at": "2025-04-23T10:51:37+08:00"
				}
			]
		}`))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin").
		WithLogger(zap.New(core))

	_, err := client.FindClusterByName(context.Background(), 2001, "game_order", "tendbha")
	require.NoError(t, err)

	reqEntries := logs.FilterMessage("http request").All()
	require.NotEmpty(t, reqEntries, "expected http request log with URL")
	reqFields := reqEntries[0].ContextMap()
	gotURL, _ := reqFields["url"].(string)
	assert.Contains(t, gotURL, "/dbbase/filter_clusters/")
	assert.Contains(t, gotURL, "bk_biz_id=2001")
	assert.Contains(t, gotURL, "cluster_type=tendbha")
	// 排障时直接看日志里的 URL 即可确认未被写死分页截断。
	assert.Contains(t, gotURL, "limit=-1")
	assert.Equal(t, "dbm", reqFields["system"])
	assert.Equal(t, "filter clusters", reqFields["action"])
	assert.Equal(t, http.MethodGet, reqFields["method"])

	respEntries := logs.FilterMessage("http response").All()
	require.NotEmpty(t, respEntries, "expected http response log with body")
	respBody, _ := respEntries[0].ContextMap()["response_body"].(string)
	assert.Contains(t, respBody, "game_order")
	assert.Contains(t, respBody, `"id": 507`)
}

func TestHTTPClient_CreateMySQL_ShouldLogRequestAndResponseBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"result":true,"message":"OK","data":{"id":2401323}}`))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin").
		WithLogger(zap.New(core))

	ticketID, err := client.CreateMySQL(context.Background(), &CreateMySQLParams{
		BkBizID:      2001,
		TicketType:   TicketTypeMySQLHAApply,
		DBModuleID:   10,
		ClusterCount: 1,
		IPSource:     IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"backend_group": map[string]any{"spec_id": 1},
			"proxy":         map[string]any{"spec_id": 2},
		},
		Domains: []DomainKey{{Key: "game_order"}},
	}, "admin")
	require.NoError(t, err)
	assert.Equal(t, "2401323", ticketID)

	reqEntries := logs.FilterMessage("http request").All()
	require.NotEmpty(t, reqEntries)
	reqFields := reqEntries[0].ContextMap()
	assert.Equal(t, "create mysql ticket", reqFields["action"])
	reqBody, _ := reqFields["request_body"].(string)
	assert.Contains(t, reqBody, `"ticket_type":"MYSQL_HA_APPLY"`)
	assert.Contains(t, reqBody, `"key":"game_order"`)

	respEntries := logs.FilterMessage("http response").All()
	require.NotEmpty(t, respEntries)
	respBody, _ := respEntries[0].ContextMap()["response_body"].(string)
	assert.Contains(t, respBody, `"id":2401323`)
}

func TestHTTPClient_GetTicketStatus_ShouldUseGatewayAuthorizationHeader(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/tickets/2780/", r.URL.Path)
		assert.Equal(t, "0", r.URL.Query().Get("is_reviewed"))

		var authHeader map[string]string
		require.NoError(t, json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &authHeader))
		assert.Equal(t, "app-code", authHeader["bk_app_code"])
		assert.Equal(t, "app-secret", authHeader["bk_app_secret"])

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"request_id": "req-1",
			"data": {
				"id": 2780,
				"ticket_type": "MYSQL_HA_APPLY",
				"status": "RUNNING",
				"status_display": "执行中",
				"remark": "MySQL高可用部署",
				"details": {
					"cluster_id": 9527
				}
			}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	status, err := client.GetTicketStatus(context.Background(), "2780")
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, "2780", status.TicketID)
	assert.Equal(t, TicketStatusRunning, status.Status)
	assert.Equal(t, "执行中", status.Message)
}

func TestHTTPClient_GetTicketStatus_Succeeded_ShouldMapToSucceeded(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"request_id": "req-2",
			"data": {
				"id": 3001,
				"status": "SUCCEEDED",
				"status_display": "已完成",
				"details": {}
			}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	status, err := client.GetTicketStatus(context.Background(), "3001")
	require.NoError(t, err)
	assert.Equal(t, TicketStatusSucceeded, status.Status)
	assert.Equal(t, "已完成", status.Message)
}

func TestHTTPClient_GetTicketStatus_Failed_ShouldMapToFailed(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"request_id": "req-3",
			"data": {
				"id": 3002,
				"status": "FAILED",
				"status_display": "已失败",
				"details": {}
			}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	status, err := client.GetTicketStatus(context.Background(), "3002")
	require.NoError(t, err)
	assert.Equal(t, TicketStatusFailed, status.Status)
	assert.Equal(t, "已失败", status.Message)
}

func TestHTTPClient_GetTicketStatus_NonZeroCodeShouldReturnError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 1234,
			"result": false,
			"message": "permission denied",
			"request_id": "req-4",
			"data": {}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.GetTicketStatus(context.Background(), "3003")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
}

func TestHTTPClient_UpdateTicketCaches_ShouldRemoveCreateMetaOnTerminalState(t *testing.T) {
	t.Parallel()

	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	client.createMeta["ticket-create-terminal"] = ticketLookupMeta{
		bkBizID:        3,
		idempotencyKey: "idem-create-terminal",
	}
	client.createByKey["idem-create-terminal"] = "ticket-create-terminal"

	client.updateTicketCaches(&TicketStatus{
		TicketID: "ticket-create-terminal",
		Status:   TicketStatusFailed,
	})

	_, ok := client.createByKey["idem-create-terminal"]
	assert.False(t, ok)
	_, ok = client.createMeta["ticket-create-terminal"]
	assert.False(t, ok)
}

func TestHTTPClient_GetClusterInfo_ShouldUseFilterClustersAndMapFields(t *testing.T) {
	t.Parallel()

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/dbbase/filter_clusters/", r.URL.Path)
		capturedQuery = r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 507,
					"db_type": "mysql",
					"phase": "online",
					"status": "normal",
					"cluster_name": "eco0423-1",
					"cluster_access_port": 10000,
					"cluster_type": "tendbha",
					"master_domain": "my57db.eco0423-1.dbmtest.db",
					"slave_domain": "my57dr.eco0423-1.dbmtest.db",
					"cluster_entry": [
						{"cluster_entry_type": "dns", "entry": "my57db.eco0423-1.dbmtest.db", "role": "master_entry"}
					],
					"bk_biz_id": 2005000840,
					"major_version": "MySQL-5.7",
					"create_at": "2025-04-23T10:51:37+08:00"
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")

	info, err := client.GetClusterInfo(context.Background(), "507")
	require.NoError(t, err)
	assert.Equal(t, "507", info.ClusterID)
	assert.Equal(t, "my57db.eco0423-1.dbmtest.db", info.Domain)
	assert.Equal(t, int32(10000), info.Port)
	assert.Equal(t, "normal", info.Status)
	assert.Equal(t, 2005000840, info.BkBizID)
	assert.Equal(t, "MySQL-5.7", info.Version)
	assert.Equal(t, "2025-04-23T10:51:37+08:00", info.CreateTime)

	require.NotNil(t, capturedQuery)
	assert.Equal(t, "507", capturedQuery.Get("cluster_ids"))
	assert.Equal(t, "200", capturedQuery.Get("limit"))
	assert.Equal(t, "0", capturedQuery.Get("offset"))
}

// 非 MySQL 类型（ES/Kafka/Redis）建单时直接提交 cluster_name，DBM 原样存下，
// 因此仍按 cluster_name 精确比对，行为不受 MySQL 分支影响。
func TestHTTPClient_FindClusterByName_NonMySQL_ShouldMatchClusterName(t *testing.T) {
	t.Parallel()

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/dbbase/filter_clusters/", r.URL.Path)
		capturedQuery = r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 100,
					"status": "normal",
					"cluster_name": "other_cluster",
					"cluster_access_port": 9092,
					"master_domain": "other.dbm.local",
					"bk_biz_id": 2001,
					"major_version": "2.4.0",
					"create_at": "2025-01-01T00:00:00+08:00",
					"cluster_type": "kafka"
				},
				{
					"id": 507,
					"status": "normal",
					"phase": "online",
					"cluster_name": "game_order",
					"cluster_access_port": 10000,
					"cluster_type": "kafka",
					"master_domain": "kafka.game_order.dbmtest.db",
					"bk_biz_id": 2001,
					"major_version": "2.4.0",
					"create_at": "2025-04-23T10:51:37+08:00"
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindClusterByName(context.Background(), 2001, "game_order", ClusterTypeKafka)
	require.NoError(t, err)
	assert.Equal(t, "507", info.ClusterID)
	assert.Equal(t, "kafka.game_order.dbmtest.db", info.Domain)
	assert.Equal(t, int32(10000), info.Port)
	assert.Equal(t, "normal", info.Status)
	assert.Equal(t, 2001, info.BkBizID)
	assert.Equal(t, "2.4.0", info.Version)

	require.NotNil(t, capturedQuery)
	assert.Equal(t, "2001", capturedQuery.Get("bk_biz_id"))
	assert.Empty(t, capturedQuery.Get("cluster_ids"))
	assert.Equal(t, "kafka", capturedQuery.Get("cluster_type"))
	// name 为模糊匹配，语义与精确查找不符，刻意不下发，改由本地精确比对。
	assert.Empty(t, capturedQuery.Get("name"))
	// limit=-1 表示不分页：业务下同类型集群可能远超单页容量，写死分页会漏掉新建集群。
	assert.Equal(t, "-1", capturedQuery.Get("limit"))
}

func TestHTTPClient_FindClusterByName_ClusterBeyondFirstPage_ShouldStillMatch(t *testing.T) {
	t.Parallel()

	// 复现线上问题：业务下同类型集群数量远超旧实现写死的 200 条，
	// 目标集群排在后面。服务端返回全量后仍应精确匹配到目标集群。
	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.Query()

		items := make([]string, 0, 300)
		for i := 0; i < 300; i++ {
			items = append(items, fmt.Sprintf(
				`{"id":%d,"status":"normal","cluster_name":"other_%d","cluster_type":"tendbha","bk_biz_id":132}`,
				1000+i, i,
			))
		}
		items = append(items, `{
			"id": 1005999,
			"status": "normal",
			"phase": "online",
			"cluster_name": "bkenv_target",
			"cluster_access_port": 3306,
			"cluster_type": "tendbha",
			"master_domain": "atlas2db.bkenv_target.lol.db",
			"bk_biz_id": 132,
			"major_version": "MySQL-8.0-Community"
		}`)

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w,
			`{"code":0,"result":true,"message":"OK","data":[%s]}`,
			strings.Join(items, ","),
		)
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindClusterByName(context.Background(), 132, "bkenv_target", "tendbha")
	require.NoError(t, err)
	assert.Equal(t, "1005999", info.ClusterID)
	assert.Equal(t, "atlas2db.bkenv_target.lol.db", info.Domain)

	require.NotNil(t, capturedQuery)
	assert.NotEqual(t, "200", capturedQuery.Get("limit"), "不应再写死单页 200 条")
}

func TestHTTPClient_FindClusterByName_WithClusterType_ShouldSendQueryParam(t *testing.T) {
	t.Parallel()

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/dbbase/filter_clusters/", r.URL.Path)
		capturedQuery = r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 507,
					"status": "normal",
					"phase": "online",
					"cluster_name": "game_order",
					"cluster_access_port": 10000,
					"cluster_type": "tendbha",
					"master_domain": "my57db.game_order.dbmtest.db",
					"bk_biz_id": 2001,
					"major_version": "MySQL-5.7",
					"create_at": "2025-04-23T10:51:37+08:00"
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.FindClusterByName(context.Background(), 2001, "game_order", "tendbha")
	require.NoError(t, err)
	assert.Equal(t, "507", info.ClusterID)

	require.NotNil(t, capturedQuery)
	assert.Equal(t, "2001", capturedQuery.Get("bk_biz_id"))
	assert.Equal(t, "tendbha", capturedQuery.Get("cluster_type"))
}

func TestHTTPClient_FindClusterByName_NotFound(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"result":true,"message":"OK","data":[]}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.FindClusterByName(context.Background(), 2001, "nonexistent", "tendbha")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClusterNotFound)
}

func TestHTTPClient_GetClusterInfo_ShouldWorkWithClusterIDsOnly(t *testing.T) {
	t.Parallel()

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/dbbase/filter_clusters/", r.URL.Path)
		capturedQuery = r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 524,
					"status": "normal",
					"phase": "online",
					"cluster_access_port": 10000,
					"master_domain": "my57db.0813-a.dbmtest.db",
					"major_version": "MySQL-5.7",
					"bk_biz_id": 2005000840,
					"create_at": "2025-08-13T15:36:31+08:00",
					"cluster_type": "tendbha"
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.GetClusterInfo(context.Background(), "524")
	require.NoError(t, err)
	assert.Equal(t, "524", info.ClusterID)
	assert.Equal(t, "my57db.0813-a.dbmtest.db", info.Domain)
	assert.Equal(t, int32(10000), info.Port)

	require.NotNil(t, capturedQuery)
	assert.Equal(t, "524", capturedQuery.Get("cluster_ids"))
	assert.Empty(t, capturedQuery.Get("bk_biz_id"))
}

func TestHTTPClient_GetClusterInfo_WithClusterType_ShouldSendQueryParam(t *testing.T) {
	t.Parallel()

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/dbbase/filter_clusters/", r.URL.Path)
		capturedQuery = r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"result": true,
			"message": "OK",
			"data": [
				{
					"id": 507,
					"status": "normal",
					"phase": "online",
					"cluster_name": "eco0423-1",
					"cluster_access_port": 10000,
					"cluster_type": "tendbha",
					"master_domain": "my57db.eco0423-1.dbmtest.db",
					"bk_biz_id": 2005000840,
					"major_version": "MySQL-5.7",
					"create_at": "2025-04-23T10:51:37+08:00"
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	info, err := client.GetClusterInfo(context.Background(), "507")
	require.NoError(t, err)
	assert.Equal(t, "507", info.ClusterID)

	require.NotNil(t, capturedQuery)
	assert.Equal(t, "507", capturedQuery.Get("cluster_ids"))
}

func TestHTTPClient_FindClusterByName_EmptyClusterType_ShouldReturnError(t *testing.T) {
	t.Parallel()

	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	_, err := client.FindClusterByName(context.Background(), 2001, "game_order", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster_type is required")
}

func TestDestroyTicketTypeFromClusterType_RedisProxyTypes(t *testing.T) {
	t.Parallel()
	proxyTypes := []ClusterType{
		ClusterTypeTwemproxyRedisInstance,
		ClusterTypeTwemproxyTendisSSDInstance,
		ClusterTypePredixyRedisCluster,
		ClusterTypePredixyTendisplusCluster,
	}
	for _, ct := range proxyTypes {
		assert.Equal(t, TicketTypeRedisDestroy, destroyTicketTypeFromClusterType(ct), "cluster_type=%s", ct)
	}
}

func TestDestroyTicketTypeFromClusterType_RedisInstanceType(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketTypeRedisInstanceDestroy, destroyTicketTypeFromClusterType("RedisInstance"))
}

func TestDestroyTicketTypeFromClusterType_MySQLTypes(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketTypeMySQLHADestroy, destroyTicketTypeFromClusterType("tendbha"))
	assert.Equal(t, TicketTypeMySQLSingleDestroy, destroyTicketTypeFromClusterType("tendbsingle"))
}

func TestDestroyTicketTypeFromClusterType_UnknownType(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketType(""), destroyTicketTypeFromClusterType("unknown_type"))
}

func TestDisableTicketTypeFromClusterType_RedisProxyTypes(t *testing.T) {
	t.Parallel()
	proxyTypes := []ClusterType{
		ClusterTypeTwemproxyRedisInstance,
		ClusterTypeTwemproxyTendisSSDInstance,
		ClusterTypePredixyRedisCluster,
		ClusterTypePredixyTendisplusCluster,
	}
	for _, ct := range proxyTypes {
		assert.Equal(t, TicketTypeRedisProxyClose, disableTicketTypeFromClusterType(ct), "cluster_type=%s", ct)
	}
}

func TestDisableTicketTypeFromClusterType_RedisInstanceType(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketTypeRedisClose, disableTicketTypeFromClusterType("RedisInstance"))
}

func TestDisableTicketTypeFromClusterType_MySQLTypes(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketTypeMySQLHADisable, disableTicketTypeFromClusterType("tendbha"))
	assert.Equal(t, TicketTypeMySQLSingleDisable, disableTicketTypeFromClusterType("tendbsingle"))
}

func TestDisableTicketTypeFromClusterType_UnknownType(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TicketType(""), disableTicketTypeFromClusterType("unknown_type"))
}
