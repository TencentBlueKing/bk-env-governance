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

func TestHTTPClient_CreateKafka(t *testing.T) {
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
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7001}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.CreateKafka(context.Background(), &CreateKafkaParams{
		BkBizID:        3,
		BkCloudID:      0,
		DBAppAbbr:      "testapp",
		ClusterName:    "kafka-cluster-01",
		ClusterAlias:   "测试Kafka集群",
		CityCode:       "sz",
		DBVersion:      "Kafka-2.8",
		Port:           9092,
		ReplicationNum: 3,
		PartitionNum:   6,
		RetentionHours: 168,
		RetentionBytes: 1073741824,
		NoSecurity:     1,
		IPSource:       IPSourceResourcePool,
		ResourceSpec: map[string]any{
			"broker": map[string]any{"spec_id": 3001, "count": 3},
		},
		Remark:            "Kafka集群部署",
		IgnoreDuplication: true,
		IdempotencyKey:    "idem-kafka-01",
	}, "")
	require.NoError(t, err)
	assert.Equal(t, "7001", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeKafkaApply), captured["ticket_type"])
	assert.Equal(t, "Kafka集群部署", captured["remark"])
	assert.Equal(t, true, captured["ignore_duplication"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(0), details["bk_cloud_id"])
	assert.Equal(t, "testapp", details["db_app_abbr"])
	assert.Equal(t, "kafka-cluster-01", details["cluster_name"])
	assert.Equal(t, "测试Kafka集群", details["cluster_alias"])
	assert.Equal(t, "sz", details["city_code"])
	assert.Equal(t, "Kafka-2.8", details["db_version"])
	assert.Equal(t, float64(9092), details["port"])
	assert.Equal(t, float64(3), details["replication_num"])
	assert.Equal(t, float64(6), details["partition_num"])
	assert.Equal(t, float64(168), details["retention_hours"])
	assert.Equal(t, float64(1073741824), details["retention_bytes"])
	assert.Equal(t, float64(1), details["no_security"])
	assert.Equal(t, string(IPSourceResourcePool), details["ip_source"])

	resourceSpec, ok := details["resource_spec"].(map[string]any)
	require.True(t, ok)
	_, hasBroker := resourceSpec["broker"]
	assert.True(t, hasBroker)
}

func TestHTTPClient_CreateKafka_Validation(t *testing.T) {
	t.Parallel()
	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")

	t.Run("bk_biz_id=0", func(t *testing.T) {
		t.Parallel()
		_, err := client.CreateKafka(context.Background(), &CreateKafkaParams{
			BkBizID:     0,
			ClusterName: "test",
			DBAppAbbr:   "app",
		}, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bk_biz_id")
	})

	t.Run("cluster_name empty", func(t *testing.T) {
		t.Parallel()
		_, err := client.CreateKafka(context.Background(), &CreateKafkaParams{
			BkBizID:     3,
			ClusterName: "",
			DBAppAbbr:   "app",
		}, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cluster_name")
	})

	t.Run("db_app_abbr empty", func(t *testing.T) {
		t.Parallel()
		_, err := client.CreateKafka(context.Background(), &CreateKafkaParams{
			BkBizID:     3,
			ClusterName: "test",
			DBAppAbbr:   "",
		}, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db_app_abbr")
	})
}

func TestHTTPClient_DeleteKafka(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7002}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("901", clusterLookupMeta{
		bkBizID:           3,
		clusterType:       "kafka",
		destroyTicketType: TicketTypeKafkaDestroy,
	})

	ticketID, err := client.DeleteKafka(context.Background(), "901", "")
	require.NoError(t, err)
	assert.Equal(t, "7002", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeKafkaDestroy), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	assert.Equal(t, float64(901), details["cluster_id"])
}

func TestHTTPClient_DisableKafka(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7003}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("901", clusterLookupMeta{
		bkBizID:           3,
		clusterType:       "kafka",
		destroyTicketType: TicketTypeKafkaDestroy,
	})

	ticketID, err := client.DisableKafka(context.Background(), "901", "")
	require.NoError(t, err)
	assert.Equal(t, "7003", ticketID)

	require.NotNil(t, captured)
	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeKafkaDisable), captured["ticket_type"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, details["force"])
	assert.Equal(t, float64(901), details["cluster_id"])
}

func TestHTTPClient_CreateKafka_IdempotencyKey(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7004}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.CreateKafka(context.Background(), &CreateKafkaParams{
		BkBizID:        3,
		DBAppAbbr:      "testapp",
		ClusterName:    "kafka-idem",
		IdempotencyKey: "idem-kafka-lookup",
	}, "")
	require.NoError(t, err)
	assert.Equal(t, "7004", ticketID)

	cached, err := client.GetCreateTicketIDByIdempotencyKey(context.Background(), "idem-kafka-lookup")
	require.NoError(t, err)
	assert.Equal(t, "7004", cached)

	_, err = client.GetCreateTicketIDByIdempotencyKey(context.Background(), "nonexistent-key")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTicketNotFound)
}
