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

func TestHTTPClient_CreateES(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7101}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.CreateES(context.Background(), &CreateESParams{
		BkBizID:        3,
		TicketType:     TicketTypeESApply,
		BkCloudID:      0,
		DBAppAbbr:      "testapp",
		ClusterName:    "es-cluster-01",
		ClusterAlias:   "测试ES集群",
		DBVersion:      "7.14.2",
		HTTPPort:       9200,
		CityCode:       "sz",
		IPSource:       IPSourceResourcePool,
		ResourceSpec:   map[string]any{"master": map[string]any{"spec_id": 4001, "count": 3}},
		IdempotencyKey: "idem-es-01",
	}, "")
	require.NoError(t, err)
	assert.Equal(t, "7101", ticketID)

	assert.Equal(t, float64(3), captured["bk_biz_id"])
	assert.Equal(t, string(TicketTypeESApply), captured["ticket_type"])
	assert.Equal(t, "ES集群部署", captured["remark"])
	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(0), details["bk_cloud_id"])
	assert.Equal(t, "testapp", details["db_app_abbr"])
	assert.Equal(t, "es-cluster-01", details["cluster_name"])
	assert.Equal(t, "测试ES集群", details["cluster_alias"])
	assert.Equal(t, "7.14.2", details["db_version"])
	assert.Equal(t, float64(9200), details["http_port"])
	assert.Equal(t, "sz", details["city_code"])
	assert.Equal(t, string(IPSourceResourcePool), details["ip_source"])
	assert.Contains(t, details, "resource_spec")
	assert.NotContains(t, details, "disaster_tolerance_level")

	cached, err := client.GetCreateTicketIDByIdempotencyKey(context.Background(), "idem-es-01")
	require.NoError(t, err)
	assert.Equal(t, "7101", cached)
	assert.Equal(t, TicketTypeESDestroy, client.createMeta["7101"].destroyTicketType)
}

func TestHTTPClient_CreateES_CustomRemark(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7103}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.CreateES(context.Background(), &CreateESParams{
		BkBizID:     3,
		DBAppAbbr:   "testapp",
		ClusterName: "es-cluster-01",
		Remark:      "业务自定义备注",
	}, "")

	require.NoError(t, err)
	assert.Equal(t, "业务自定义备注", captured["remark"])
}

func TestHTTPClient_CreateES_Validation(t *testing.T) {
	t.Parallel()

	client := NewHTTPClientWithAppAuth("https://dbm.example.com", "app-code", "app-secret", "admin")
	tests := []struct {
		name   string
		params *CreateESParams
		field  string
	}{
		{name: "params nil", field: "create params"},
		{name: "bk_biz_id missing", params: &CreateESParams{ClusterName: "es", DBAppAbbr: "app"}, field: "bk_biz_id"},
		{name: "cluster_name missing", params: &CreateESParams{BkBizID: 3, DBAppAbbr: "app"}, field: "cluster_name"},
		{name: "db_app_abbr missing", params: &CreateESParams{BkBizID: 3, ClusterName: "es"}, field: "db_app_abbr"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := client.CreateES(context.Background(), tt.params, "")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.field)
		})
	}
}

func TestHTTPClient_DeleteAndDisableES(t *testing.T) {
	t.Parallel()

	var ticketTypes []string
	var details []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var captured map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		ticketTypes = append(ticketTypes, captured["ticket_type"].(string))
		details = append(details, captured["details"].(map[string]any))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":7102}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	client.cacheClusterLookupMeta("901", clusterLookupMeta{
		bkBizID:           3,
		clusterType:       "es",
		destroyTicketType: destroyTicketTypeFromClusterType("es"),
	})

	_, err := client.DisableES(context.Background(), "901", "")
	require.NoError(t, err)
	_, err = client.DeleteES(context.Background(), "901", "")
	require.NoError(t, err)

	assert.Equal(t, []string{string(TicketTypeESDisable), string(TicketTypeESDestroy)}, ticketTypes)
	for _, detail := range details {
		assert.Equal(t, float64(901), detail["cluster_id"])
		assert.Equal(t, false, detail["force"])
	}
}

func TestESTicketTypeFromClusterType(t *testing.T) {
	t.Parallel()

	assert.Equal(t, TicketTypeESDestroy, destroyTicketTypeFromClusterType("es"))
	assert.Equal(t, TicketTypeESDisable, disableTicketTypeFromClusterType("ES"))
}
