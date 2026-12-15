// Package hcm provides package functionality.
package hcm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

func newTestClient(t *testing.T, handler http.Handler) Client {
	t.Helper()
	return newTestVendorClient(t, "tcloud", handler)
}

func newTestVendorClient(t *testing.T, vendor string, handler http.Handler) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(&Config{
		APIURL:     server.URL,
		AppCode:    "test-app-code",
		AppSecret:  "test-app-secret",
		BkUsername: "test-user",
		AccountID:  "test-account-id",
		Vendor:     vendor,
		Timeout:    5 * time.Second,
	}, zap.NewNop())
}

func TestCreateBizApplicationForCreateLoadBalancer_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		authHeader := r.Header.Get("X-Bkapi-Authorization")
		if authHeader == "" {
			t.Error("missing X-Bkapi-Authorization header")
		}

		var auth map[string]string
		if err := json.Unmarshal([]byte(authHeader), &auth); err != nil {
			t.Errorf("failed to parse auth header: %v", err)
		}
		if auth["bk_app_code"] != "test-app-code" {
			t.Errorf("unexpected app_code: %s", auth["bk_app_code"])
		}

		resp := CreateApplicationResp{
			Code:    0,
			Message: "success",
			Data:    &CreateApplicationRespData{ID: "app-12345"},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	appID, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
		BkBizID:          1068,
		Region:           "ap-guangzhou",
		Name:             "test-clb",
		LoadBalancerType: "INTERNAL",
		CloudVpcID:       "vpc-123",
		CloudSubnetID:    "subnet-456",
		RequireCount:     1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appID != "app-12345" {
		t.Errorf("expected application_id=app-12345, got %s", appID)
	}
}

func TestCreateBizApplicationForCreateLoadBalancer_OptionalFieldsSerialization(t *testing.T) {
	var capturedBody map[string]any
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		resp := CreateApplicationResp{
			Code:    0,
			Message: "success",
			Data:    &CreateApplicationRespData{ID: "app-opt"},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
	client := newTestClient(t, handler)

	t.Run("all optional fields serialized with exact HCM keys", func(t *testing.T) {
		capturedBody = nil
		_, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
			Applicant:               "alice",
			BkBizID:                 1068,
			Region:                  "ap-guangzhou",
			Name:                    "open-clb",
			LoadBalancerType:        "OPEN",
			CloudVpcID:              "vpc-123",
			Zones:                   []string{"ap-guangzhou-3", "ap-guangzhou-4"},
			BackupZones:             []string{"ap-guangzhou-6"},
			RequireCount:            1,
			Memo:                    "memo-1",
			Remark:                  "remark-1",
			AutoRenew:               true,
			TGWGroupName:            "ziyan_mianliu",
			AddressIPVersion:        "IPV4",
			VipIsp:                  "CMCC",
			InternetChargeType:      "BANDWIDTH_PACKAGE",
			InternetMaxBandwidthOut: 100,
			BandwidthPackageID:      "bwp-123",
			BandwidthpkgSubType:     "SINGLEISP",
			Vip:                     "1.2.3.4",
			CloudEipID:              "eip-123",
			ZhiTong:                 true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for k, want := range map[string]any{
			"vip_isp":               "CMCC",
			"bandwidth_package_id":  "bwp-123",
			"bandwidthpkg_sub_type": "SINGLEISP",
			"vip":                   "1.2.3.4",
			"cloud_eip_id":          "eip-123",
			"auto_renew":            true,
			"tgw_group_name":        "ziyan_mianliu",
			"remark":                "remark-1",
			"memo":                  "memo-1",
			"require_count":         float64(1),
		} {
			if capturedBody[k] != want {
				t.Errorf("field %q = %#v, want %#v", k, capturedBody[k], want)
			}
		}
		zones, ok := capturedBody["zones"].([]any)
		if !ok || len(zones) != 2 || zones[0] != "ap-guangzhou-3" || zones[1] != "ap-guangzhou-4" {
			t.Errorf("unexpected zones: %#v", capturedBody["zones"])
		}
	})

	t.Run("empty optional fields omitted from JSON", func(t *testing.T) {
		capturedBody = nil
		_, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
			BkBizID:          1068,
			Region:           "ap-guangzhou",
			Name:             "min-clb",
			LoadBalancerType: "INTERNAL",
			CloudVpcID:       "vpc-123",
			CloudSubnetID:    "subnet-456",
			RequireCount:     1,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, omitted := range []string{
			"zones", "backup_zones", "sla_type", "memo", "remark", "auto_renew",
			"tgw_group_name", "address_ip_version", "vip_isp", "internet_charge_type",
			"internet_max_bandwidth_out", "bandwidth_package_id", "bandwidthpkg_sub_type",
			"vip", "cloud_eip_id", "zhi_tong",
		} {
			if _, exists := capturedBody[omitted]; exists {
				t.Errorf("expected optional field %q to be omitted, got %#v", omitted, capturedBody[omitted])
			}
		}
	})
}

func TestCreateBizApplicationForCreateLoadBalancer_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateApplicationResp{
			Code:    1,
			Message: "invalid parameter",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
		BkBizID:          1068,
		Region:           "ap-guangzhou",
		Name:             "test-clb",
		LoadBalancerType: "INTERNAL",
		CloudVpcID:       "vpc-123",
		CloudSubnetID:    "subnet-456",
		RequireCount:     1,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCreateBizApplicationForCreateLoadBalancer_HTTPError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	})

	client := newTestClient(t, handler)

	_, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
		BkBizID:          1068,
		Region:           "ap-guangzhou",
		Name:             "test-clb",
		LoadBalancerType: "INTERNAL",
		CloudVpcID:       "vpc-123",
		CloudSubnetID:    "subnet-456",
		RequireCount:     1,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetApplication_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}

		detail := json.RawMessage(`{"load_balancer_id":["lb-xxx123"]}`)
		resp := GetApplicationResp{
			Code:    0,
			Message: "success",
			Data: &ApplicationDetail{
				ID:             "app-12345",
				Status:         "completed",
				DeliveryDetail: detail,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	app, err := client.GetApplication(context.Background(), "app-12345")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if app.ID != "app-12345" {
		t.Errorf("expected ID=app-12345, got %s", app.ID)
	}
	if app.Status != "completed" {
		t.Errorf("expected status=completed, got %s", app.Status)
	}

	var successDetail DeliveryDetailSuccess
	if err := json.Unmarshal(app.DeliveryDetail, &successDetail); err != nil {
		t.Fatalf("failed to unmarshal delivery_detail: %v", err)
	}
	if len(successDetail.LoadBalancerID) != 1 || successDetail.LoadBalancerID[0] != "lb-xxx123" {
		t.Errorf("unexpected load_balancer_id: %v", successDetail.LoadBalancerID)
	}
}

func TestGetApplication_DeliverError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		detail := json.RawMessage(`{"error":"insufficient quota"}`)
		resp := GetApplicationResp{
			Code:    0,
			Message: "success",
			Data: &ApplicationDetail{
				ID:             "app-67890",
				Status:         "deliver_error",
				DeliveryDetail: detail,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	app, err := client.GetApplication(context.Background(), "app-67890")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if app.Status != "deliver_error" {
		t.Errorf("expected status=deliver_error, got %s", app.Status)
	}

	var errDetail DeliveryDetailError
	if err := json.Unmarshal(app.DeliveryDetail, &errDetail); err != nil {
		t.Fatalf("failed to unmarshal delivery_detail: %v", err)
	}
	if errDetail.Error != "insufficient quota" {
		t.Errorf("unexpected error message: %s", errDetail.Error)
	}
}

func TestGetApplication_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := GetApplicationResp{
			Code:    1,
			Message: "not found",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.GetApplication(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestListRegions_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/v1/cloud/vendors/tcloud/regions/list" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		resp := `{"code":0,"message":"","data":{"details":[
			{"region_id":"ap-guangzhou","region_name":"华南地区(广州)","status":"AVAILABLE"},
			{"region_id":"ap-shenzhen","region_name":"华南地区(深圳)","status":"AVAILABLE"}
		]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	regions, err := client.ListRegions(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(regions) != 2 {
		t.Fatalf("expected 2 regions, got %d", len(regions))
	}
	if regions[0].RegionID != "ap-guangzhou" {
		t.Errorf("expected region_id=ap-guangzhou, got %s", regions[0].RegionID)
	}
	if regions[1].Status != "AVAILABLE" {
		t.Errorf("expected status=AVAILABLE, got %s", regions[1].Status)
	}
}

func TestListRegions_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := `{"code":1,"message":"unauthorized","data":null}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	_, err := client.ListRegions(context.Background(), "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// tcloud-ziyan 是 bk-hcm 的自研云 vendor，也是部署配置里的默认 vendor，
// 必须在受支持列表内，否则地域下拉在未选账号时直接 500。
func TestListRegions_SupportsZiyanVendor(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/cloud/vendors/tcloud-ziyan/regions/list" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		resp := `{"code":0,"message":"","data":{"details":[
			{"region_id":"ap-guangzhou-open","region_name":"华南地区(广州OPEN)","status":"AVAILABLE"}
		]}}`
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	regions, err := client.ListRegions(context.Background(), "tcloud-ziyan")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(regions) != 1 {
		t.Fatalf("expected 1 region, got %d", len(regions))
	}
	if regions[0].RegionID != "ap-guangzhou-open" {
		t.Errorf("expected region_id=ap-guangzhou-open, got %s", regions[0].RegionID)
	}
}

func TestListRegions_InvalidVendor(t *testing.T) {
	handler := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("HCM should not be called for an invalid vendor")
	})

	client := newTestClient(t, handler)

	_, err := client.ListRegions(context.Background(), "../accounts/steal")
	if err == nil {
		t.Fatal("expected error for unsupported vendor, got nil")
	}
}

func TestListSubnets_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/v1/cloud/bizs/213/subnets/list" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		var body listRequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if body.Filter == nil || len(body.Filter.Rules) < 1 {
			t.Error("expected filter rules with account_id")
		}
		hasAccountID := false
		hasRegion := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "account_id" && rule.Value == "test-account-id" {
				hasAccountID = true
			}
			if rule.Field == "region" && rule.Value == "ap-shenzhen" {
				hasRegion = true
			}
		}
		if !hasAccountID {
			t.Error("expected account_id filter from config")
		}
		if !hasRegion {
			t.Error("expected region filter from request")
		}

		resp := `{"code":0,"message":"","data":{"count":0,"details":[
			{
				"cloud_id":"subnet-abc123",
				"name":"test-subnet",
				"cloud_vpc_id":"vpc-xyz",
				"region":"ap-shenzhen",
				"zone":"ap-shenzhen-3",
				"ipv4_cidr":["127.0.0.0/24"]
			}
		]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	subnets, err := client.ListSubnets(context.Background(), &ListSubnetsReq{
		BkBizID:    213,
		Region:     "ap-shenzhen",
		CloudVpcID: "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(subnets) != 1 {
		t.Fatalf("expected 1 subnet, got %d", len(subnets))
	}
	if subnets[0].CloudID != "subnet-abc123" {
		t.Errorf("expected cloud_id=subnet-abc123, got %s", subnets[0].CloudID)
	}
	if subnets[0].Zone != "ap-shenzhen-3" {
		t.Errorf("expected zone=ap-shenzhen-3, got %s", subnets[0].Zone)
	}
}

func TestNewClient_Defaults(t *testing.T) {
	cfg := &Config{APIURL: "http://localhost"}
	c := NewClient(cfg, zap.NewNop())
	impl := hc(t, c)
	assert.Equal(t, 30*time.Second, impl.config.Timeout)
	assert.Equal(t, "tcloud", impl.config.Vendor)
}

func hc(t *testing.T, c Client) *hcmClient {
	t.Helper()
	impl, ok := c.(*hcmClient)
	require.True(t, ok)
	return impl
}

func TestNewClientFromConfig(t *testing.T) {
	c := NewClientFromConfig(config.HCMConfig{
		APIURL:     "http://hcm",
		AppCode:    "c",
		AppSecret:  "s",
		BkUsername: "u",
		AccountID:  "acc",
		Vendor:     "custom-vendor",
		Timeout:    7 * time.Second,
	}, zap.NewNop())
	impl := hc(t, c)
	assert.Equal(t, "http://hcm", impl.config.APIURL)
	assert.Equal(t, "custom-vendor", impl.config.Vendor)
	assert.Equal(t, 7*time.Second, impl.config.Timeout)
}

func TestCreateBizApplicationForCreateLoadBalancer_EmptyApplicationID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateApplicationResp{Code: 0, Message: "ok", Data: &CreateApplicationRespData{ID: ""}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	client := newTestClient(t, handler)
	_, err := client.CreateBizApplicationForCreateLoadBalancer(context.Background(), &CreateCLBApplicationReq{
		BkBizID: 1, Region: "r", Name: "n", LoadBalancerType: "INTERNAL",
		CloudVpcID: "v", CloudSubnetID: "s", RequireCount: 1,
	})
	if err == nil {
		t.Fatal("expected error for empty application id")
	}
}

func TestGetApplication_EmptyData(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := GetApplicationResp{Code: 0, Message: "ok", Data: nil}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	client := newTestClient(t, handler)
	_, err := client.GetApplication(context.Background(), "id-1")
	if err == nil {
		t.Fatal("expected error for nil data")
	}
}

func TestBatchDeleteLoadBalancer_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		resp := BatchDeleteLoadBalancerResp{Code: 0, Message: "ok"}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	client := newTestClient(t, handler)
	if err := client.BatchDeleteLoadBalancer(context.Background(), 213, []string{"lb-1", "lb-2"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestBatchDeleteLoadBalancer_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := BatchDeleteLoadBalancerResp{Code: 9, Message: "denied"}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	client := newTestClient(t, handler)
	if err := client.BatchDeleteLoadBalancer(context.Background(), 1, []string{"lb"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestBatchDeleteLoadBalancer_HTTPError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad"))
	})
	client := newTestClient(t, handler)
	if err := client.BatchDeleteLoadBalancer(context.Background(), 1, []string{"lb"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestListRegions_InvalidJSONData(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"","data":{"details":"not-an-array"}}`))
	})
	client := newTestClient(t, handler)
	_, err := client.ListRegions(context.Background(), "")
	if err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestListSubnets_WithZoneFilter(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body listRequestBody
		_ = json.NewDecoder(r.Body).Decode(&body)
		hasZone := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "zone" && rule.Value == "z-1" {
				hasZone = true
			}
		}
		if !hasZone {
			t.Error("expected zone filter")
		}
		_, _ = w.Write([]byte(`{"code":0,"message":"","data":{"details":[]}}`))
	})
	client := newTestClient(t, handler)
	_, err := client.ListSubnets(context.Background(), &ListSubnetsReq{BkBizID: 1, Zone: "z-1"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestListSubnets_WithVPCFilter(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body listRequestBody
		json.NewDecoder(r.Body).Decode(&body)

		hasVPC := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "cloud_vpc_id" && rule.Value == "vpc-test" {
				hasVPC = true
			}
		}
		if !hasVPC {
			t.Error("expected cloud_vpc_id filter")
		}

		resp := `{"code":0,"message":"","data":{"details":[]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	subnets, err := client.ListSubnets(context.Background(), &ListSubnetsReq{
		BkBizID:    213,
		Region:     "ap-shenzhen",
		CloudVpcID: "vpc-test",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(subnets) != 0 {
		t.Errorf("expected 0 subnets, got %d", len(subnets))
	}
}

// ==================== COS Bucket Tests ====================

func TestCreateCOSBucket_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/213/cos/buckets/create", r.URL.Path)

		var body CreateCOSBucketReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-account-id", body.AccountID)
		assert.Equal(t, "ap-guangzhou", body.Region)
		assert.Equal(t, "mybucket", body.Name)
		assert.Equal(t, "testuser", body.Manager)
		assert.Equal(t, "testuser", body.BakManager)
		assert.NotNil(t, body.CreateBucketConfiguration)
		assert.Equal(t, "MAZ", body.CreateBucketConfiguration.BucketAZConfig)

		resp := CreateCOSBucketResp{
			Result: true, Code: 0,
			Data: &CreateCOSBucketRespData{CloudName: "mybucket-1258344700"},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	cloudName, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID:    213,
		Region:     "ap-guangzhou",
		Name:       "mybucket",
		Manager:    "testuser",
		BakManager: "testuser",
		CreateBucketConfiguration: &CreateBucketConfiguration{
			BucketAZConfig: "MAZ",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "mybucket-1258344700", cloudName)
}

func TestCreateCOSBucket_ExplicitDefaultAccountUsesBizPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 显式 account_id 等于配置默认账号时仍走业务路径（AC-008 / AC-T02）
		assert.Equal(t, "/api/v1/cloud/bizs/213/cos/buckets/create", r.URL.Path)

		var body CreateCOSBucketReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-account-id", body.AccountID)

		resp := CreateCOSBucketResp{
			Result: true, Code: 0,
			Data: &CreateCOSBucketRespData{CloudName: "mybucket-1258344700"},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID:   213,
		Region:    "ap-guangzhou",
		Name:      "mybucket",
		AccountID: "test-account-id",
	})
	require.NoError(t, err)
}

func TestCreateCOSBucket_UsesRequestAccountID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 自定义 account_id 时走无业务路径（公有云 tcloud 账号）
		assert.Equal(t, "/api/v1/cloud/cos/buckets/create", r.URL.Path)

		var body CreateCOSBucketReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		// 请求显式指定 account_id 时，不应被配置默认值覆盖
		assert.Equal(t, "custom-account", body.AccountID)

		resp := CreateCOSBucketResp{
			Result: true, Code: 0,
			Data: &CreateCOSBucketRespData{CloudName: "mybucket-1258344700"},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID:   213,
		Region:    "ap-guangzhou",
		Name:      "mybucket",
		AccountID: "custom-account",
	})
	require.NoError(t, err)
}

func TestListAccounts_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/v1/cloud/accounts/bizs/213", r.URL.Path)
		assert.Equal(t, "resource", r.URL.Query().Get("account_type"))

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"result": true, "code": 0, "message": "",
			"data": [
				{"id":"0000002a","vendor":"tcloud","name":"tcloud-hcm","type":"resource","site":"china","bk_biz_id":213},
				{"id":"0000008e","vendor":"tcloud","name":"reg-213","type":"registration","site":"china","bk_biz_id":213}
			]
		}`))
	})

	client := newTestClient(t, handler)

	accounts, err := client.ListAccounts(context.Background(), &ListAccountsReq{
		BkBizID:     213,
		AccountType: "resource",
	})
	require.NoError(t, err)
	require.Len(t, accounts, 2)
	assert.Equal(t, "0000002a", accounts[0].ID)
	assert.Equal(t, "tcloud", accounts[0].Vendor)
	assert.Equal(t, "resource", accounts[0].Type)
	assert.Equal(t, "china", accounts[0].Site)
}

func TestListAccounts_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"result": false, "code": 1, "message": "permission denied"}`))
	})

	client := newTestClient(t, handler)

	_, err := client.ListAccounts(context.Background(), &ListAccountsReq{BkBizID: 213})
	assert.Error(t, err)
}

func TestCreateCOSBucket_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCOSBucketResp{Result: false, Code: 1, Message: "bucket already exists"}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID: 213, Region: "ap-guangzhou", Name: "mybucket",
	})
	assert.Error(t, err)
}

func TestCreateCOSBucket_EmptyCloudName(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCOSBucketResp{Result: true, Code: 0, Data: &CreateCOSBucketRespData{CloudName: ""}}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID: 213, Region: "ap-guangzhou", Name: "mybucket",
	})
	assert.Error(t, err)
}

func TestCreateCOSBucket_HTTPError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
		BkBizID: 213, Region: "ap-guangzhou", Name: "mybucket",
	})
	assert.Error(t, err)
}

func TestListCOSBuckets_NonDefaultAccountUsesNoBizPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/cos/buckets/list", r.URL.Path)

		var body ListCOSBucketsReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "custom-account", body.AccountID)
		assert.Equal(t, "ap-guangzhou", body.Region)

		resp := `{"result":true,"code":0,"message":"","data":{"buckets":[]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	buckets, err := client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
		BkBizID:   213,
		Region:    "ap-guangzhou",
		AccountID: "custom-account",
	})
	require.NoError(t, err)
	assert.Empty(t, buckets)
}

func TestDeleteCOSBucket_NonDefaultAccountUsesNoBizPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/cloud/cos/buckets/delete", r.URL.Path)

		var body DeleteCOSBucketReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "custom-account", body.AccountID)
		assert.Equal(t, "mybucket-1258344700", body.CloudName)

		resp := HCMSimpleResp{Result: true, Code: 0, Message: ""}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	err := client.DeleteCOSBucket(context.Background(), &DeleteCOSBucketReq{
		BkBizID:   213,
		Region:    "ap-guangzhou",
		CloudName: "mybucket-1258344700",
		AccountID: "custom-account",
	})
	require.NoError(t, err)
}

func TestListCOSBuckets_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/213/cos/buckets/list", r.URL.Path)

		var body ListCOSBucketsReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-account-id", body.AccountID)
		assert.Equal(t, "ap-guangzhou", body.Region)

		resp := `{"result":true,"code":0,"message":"","data":{"buckets":[
			{
				"cloud_name":"mybucket-1258344700",
				"region":"ap-guangzhou",
				"creation_date":"2026-03-25T02:11:13Z",
				"bucket_type":"cos"
			},
			{
				"cloud_name":"other-bucket-1258344700",
				"region":"ap-guangzhou",
				"creation_date":"2026-03-24T08:21:43Z",
				"bucket_type":"unknown"
			}
		]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	buckets, err := client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
		BkBizID: 213, Region: "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.Len(t, buckets, 2)
	assert.Equal(t, "mybucket-1258344700", buckets[0].CloudName)
	assert.Equal(t, "cos", buckets[0].BucketType)
}

func TestListCOSBuckets_Empty(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := `{"result":true,"code":0,"message":"","data":{"buckets":[]}}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	buckets, err := client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
		BkBizID: 213, Region: "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.Empty(t, buckets)
}

func TestListCOSBuckets_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := `{"result":false,"code":1,"message":"unauthorized"}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resp))
	})

	client := newTestClient(t, handler)

	_, err := client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
		BkBizID: 213, Region: "ap-guangzhou",
	})
	assert.Error(t, err)
}

func TestDeleteCOSBucket_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/213/cos/buckets/delete", r.URL.Path)

		var body DeleteCOSBucketReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-account-id", body.AccountID)
		assert.Equal(t, "mybucket-1258344700", body.CloudName)
		assert.Equal(t, "ap-guangzhou", body.Region)

		resp := HCMSimpleResp{Result: true, Code: 0, Message: ""}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	err := client.DeleteCOSBucket(context.Background(), &DeleteCOSBucketReq{
		BkBizID:   213,
		Region:    "ap-guangzhou",
		CloudName: "mybucket-1258344700",
	})
	require.NoError(t, err)
}

func TestDeleteCOSBucket_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := HCMSimpleResp{Result: false, Code: 1, Message: "bucket not empty"}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	err := client.DeleteCOSBucket(context.Background(), &DeleteCOSBucketReq{
		BkBizID: 213, Region: "ap-guangzhou", CloudName: "mybucket-1258344700",
	})
	assert.Error(t, err)
}

func TestCOSBucketPathSelection(t *testing.T) {
	const bkBizID = int64(213)
	const defaultAccount = "test-account-id"
	const customAccount = "custom-account"

	tests := []struct {
		name        string
		operation   string // create | list | delete
		accountID   string
		wantBizPath bool
	}{
		{"create/empty_account", "create", "", true},
		{"create/explicit_default", "create", defaultAccount, true},
		{"create/explicit_non_default", "create", customAccount, false},
		{"list/empty_account", "list", "", true},
		{"list/explicit_default", "list", defaultAccount, true},
		{"list/explicit_non_default", "list", customAccount, false},
		{"delete/empty_account", "delete", "", true},
		{"delete/explicit_default", "delete", defaultAccount, true},
		{"delete/explicit_non_default", "delete", customAccount, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath string
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				switch tt.operation {
				case "create":
					json.NewEncoder(w).Encode(CreateCOSBucketResp{
						Result: true, Code: 0,
						Data: &CreateCOSBucketRespData{CloudName: "b-1"},
					})
				case "list":
					w.Write([]byte(`{"result":true,"code":0,"message":"","data":{"buckets":[]}}`))
				case "delete":
					json.NewEncoder(w).Encode(HCMSimpleResp{Result: true, Code: 0})
				}
			})

			client := newTestClient(t, handler)

			var err error
			switch tt.operation {
			case "create":
				_, err = client.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
					BkBizID: bkBizID, Region: "ap-guangzhou", Name: "b", AccountID: tt.accountID,
				})
			case "list":
				_, err = client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
					BkBizID: bkBizID, Region: "ap-guangzhou", AccountID: tt.accountID,
				})
			case "delete":
				err = client.DeleteCOSBucket(context.Background(), &DeleteCOSBucketReq{
					BkBizID: bkBizID, Region: "ap-guangzhou", CloudName: "b-1", AccountID: tt.accountID,
				})
			}
			require.NoError(t, err)

			if tt.wantBizPath {
				assert.Equal(t, fmt.Sprintf("/api/v1/cloud/bizs/%d/cos/buckets/%s", bkBizID, tt.operation), gotPath)
			} else {
				assert.Equal(t, fmt.Sprintf("/api/v1/cloud/cos/buckets/%s", tt.operation), gotPath)
			}
		})
	}
}

func TestCOSBucket_NoBizRequestBodyExcludesBkBizID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "bk_biz_id")

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"result":true,"code":0,"message":"","data":{"buckets":[]}}`))
	})

	client := newTestClient(t, handler)
	_, err := client.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
		BkBizID: 213, Region: "ap-guangzhou", AccountID: "custom-account",
	})
	require.NoError(t, err)
}

func TestCOSBucket_FailureSingleHTTPCall(t *testing.T) {
	const customAccount = "custom-account"
	operations := []struct {
		name string
		call func(Client) error
	}{
		{
			name: "create",
			call: func(c Client) error {
				_, err := c.CreateCOSBucket(context.Background(), &CreateCOSBucketReq{
					BkBizID: 213, Region: "ap-guangzhou", Name: "b", AccountID: customAccount,
				})
				return err
			},
		},
		{
			name: "list",
			call: func(c Client) error {
				_, err := c.ListCOSBuckets(context.Background(), &ListCOSBucketsReq{
					BkBizID: 213, Region: "ap-guangzhou", AccountID: customAccount,
				})
				return err
			},
		},
		{
			name: "delete",
			call: func(c Client) error {
				return c.DeleteCOSBucket(context.Background(), &DeleteCOSBucketReq{
					BkBizID: 213, Region: "ap-guangzhou", CloudName: "b-1", AccountID: customAccount,
				})
			},
		},
	}

	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			callCount := 0
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				callCount++
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"result":false,"code":99,"message":"permission denied"}`))
			})

			client := newTestClient(t, handler)
			err := op.call(client)
			require.Error(t, err)
			assert.Equal(t, 1, callCount)
			assert.Contains(t, err.Error(), "permission denied")
			assert.NotContains(t, err.Error(), "业务路径")
			assert.NotContains(t, err.Error(), "无业务路径")
		})
	}
}

// ==================== CreateCVMApplyOrder Tests ====================

func TestCreateCVMApplyOrder_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/api/v1/woa/bizs/")

		authHeader := r.Header.Get("X-Bkapi-Authorization")
		assert.NotEmpty(t, authHeader)

		var reqBody CreateCVMApplyOrderReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, "operator-user", reqBody.BkUsername)
		assert.Equal(t, 1, reqBody.RequireType)
		assert.Len(t, reqBody.Suborders, 1)
		assert.Equal(t, "QCLOUDCVM", reqBody.Suborders[0].ResourceType)
		assert.Equal(t, 2, reqBody.Suborders[0].Replicas)
		assert.Equal(t, 1, reqBody.Suborders[0].Spec.ResAssign)

		resp := CreateCVMApplyOrderResp{
			Code:    0,
			Message: "success",
			Data:    &CreateCVMApplyOrderRespData{OrderID: 12345},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)
	ctx := auth.WithUserInfo(context.Background(), auth.UserInfo{
		UserID:   "uid-001",
		Username: "operator-user",
	})

	orderID, err := client.CreateCVMApplyOrder(ctx, "1068", &CreateCVMApplyOrderReq{
		RequireType: 1,
		ExpectTime:  "2026-05-01 12:00:00",
		Suborders: []CVMSuborder{
			{
				ResourceType: "QCLOUDCVM",
				Replicas:     2,
				Spec: CVMSpec{
					Region:      "ap-shanghai",
					ImageID:     "img-test",
					NetworkType: "TENTHOUSAND",
					SystemDisk: DiskObject{
						DiskType: "CLOUD_PREMIUM",
						DiskSize: 100,
						DiskNum:  1,
					},
				},
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 12345, orderID.Data.OrderID)
}

func TestCreateCVMApplyOrder_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCVMApplyOrderResp{Code: 1, Message: "invalid parameter"}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMApplyOrder(context.Background(), "1068", &CreateCVMApplyOrderReq{})
	assert.Error(t, err)
}

func TestCreateCVMApplyOrder_HTTPError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMApplyOrder(context.Background(), "1068", &CreateCVMApplyOrderReq{})
	assert.Error(t, err)
}

func TestCreateCVMApplyOrder_EmptyOrderID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCVMApplyOrderResp{
			Code:    0,
			Message: "success",
			Data:    &CreateCVMApplyOrderRespData{OrderID: 0},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMApplyOrder(context.Background(), "1068", &CreateCVMApplyOrderReq{})
	assert.Error(t, err)
}

// ==================== CreateCVMRecycleOrder Tests ====================

func TestCreateCVMRecycleOrder_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/api/v1/woa/bizs/")

		authHeader := r.Header.Get("X-Bkapi-Authorization")
		assert.NotEmpty(t, authHeader)

		var reqBody CreateCVMRecycleOrderReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Len(t, reqBody.AssetIDs, 1)
		assert.Equal(t, "asset-001", reqBody.AssetIDs[0])

		resp := CreateCVMRecycleOrderResp{
			Code:    0,
			Message: "success",
			Data:    &CreateCVMRecycleOrderRespData{OrderID: 54321},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	resp, err := client.CreateCVMRecycleOrder(context.Background(), "1068", &CreateCVMRecycleOrderReq{
		AssetIDs: []string{"asset-001"},
	})
	require.NoError(t, err)
	assert.Equal(t, 54321, resp.Data.OrderID)
}

func TestCreateCVMRecycleOrder_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCVMRecycleOrderResp{Code: 1, Message: "invalid parameter"}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMRecycleOrder(context.Background(), "1068", &CreateCVMRecycleOrderReq{})
	assert.Error(t, err)
}

func TestCreateCVMRecycleOrder_HTTPError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMRecycleOrder(context.Background(), "1068", &CreateCVMRecycleOrderReq{})
	assert.Error(t, err)
}

func TestCreateCVMRecycleOrder_EmptyOrderID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := CreateCVMRecycleOrderResp{
			Code:    0,
			Message: "success",
			Data:    &CreateCVMRecycleOrderRespData{OrderID: 0},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.CreateCVMRecycleOrder(context.Background(), "1068", &CreateCVMRecycleOrderReq{})
	assert.Error(t, err)
}

// ==================== ListBizApplyOrders Tests ====================

func TestListBizApplyOrders_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/woa/bizs/1068/task/findmany/apply", r.URL.Path)

		var reqBody ListBizApplyOrdersReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, []int{12345}, reqBody.OrderIDs)
		assert.Equal(t, 0, reqBody.Page.Start)
		assert.Equal(t, 20, reqBody.Page.Limit)
		assert.True(t, reqBody.GetProduct)
		assert.Equal(t, []string{"business"}, reqBody.Source)
		assert.Equal(t, []string{"business"}, reqBody.ProductType)

		resp := ListBizApplyOrdersResp{
			Result:  true,
			Code:    0,
			Message: "success",
			Data: &ListBizApplyOrdersData{
				Count: 1,
				Info: []BizApplyOrderInfo{
					{
						OrderID:      12345,
						SuborderID:   "12345-1",
						BkBizID:      1068,
						ResourceType: "QCLOUDCVM",
						Stage:        "RUNNING",
						Status:       "Matching",
						Spec: BizApplyOrderSpec{
							Region:    "ap-shanghai",
							BkAssetID: "asset-001",
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	orders, err := client.ListBizApplyOrders(context.Background(), "1068", &ListBizApplyOrdersReq{
		OrderIDs:    []int{12345},
		Page:        ListBizApplyOrdersPage{Start: 0, Limit: 20},
		GetProduct:  true,
		Source:      []string{"business"},
		ProductType: []string{"business"},
	})
	require.NoError(t, err)
	require.Len(t, orders, 1)
	assert.Equal(t, 12345, orders[0].OrderID)
	assert.Equal(t, "RUNNING", orders[0].Stage)
	assert.Equal(t, "asset-001", orders[0].Spec.BkAssetID)
}

func TestListBizApplyOrders_APIError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ListBizApplyOrdersResp{Result: false, Code: 1, Message: "invalid parameter"}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.ListBizApplyOrders(context.Background(), "1068", &ListBizApplyOrdersReq{
		Page: ListBizApplyOrdersPage{Start: 0, Limit: 20},
	})
	assert.Error(t, err)
}

func TestListDeviceApply_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/woa/bizs/213/task/findmany/apply/device", r.URL.Path)

		var reqBody ListDeviceApplyReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		require.Len(t, reqBody.Filter.Rules, 1)
		assert.Equal(t, "and", reqBody.Filter.Op)
		assert.Equal(t, "order_id", reqBody.Filter.Rules[0].Field)
		assert.Equal(t, "eq", reqBody.Filter.Rules[0].Op)
		assert.EqualValues(t, 11102, reqBody.Filter.Rules[0].Value)
		assert.False(t, reqBody.Page.Count)
		assert.EqualValues(t, 1000, reqBody.Page.Limit)

		resp := ListDeviceApplyResp{
			Result: true,
			Code:   0,
			Data: &ListDeviceApplyData{Info: []DeviceApplyInfo{
				{OrderID: 11102, IP: "127.0.0.1", AssetID: "TC260506010382", ResourceType: "QCLOUDCVM"},
				{OrderID: 11102, IP: "127.0.0.2", AssetID: "TC260506010383", ResourceType: "QCLOUDCVM"},
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	devices, err := client.ListDeviceApply(context.Background(), "213", 11102)
	require.NoError(t, err)
	require.Len(t, devices, 2)
	assert.Equal(t, "TC260506010382", devices[0].AssetID)
	assert.Equal(t, "127.0.0.1", devices[0].IP)
}

func TestCreateTargetGroup_Success(t *testing.T) {
	// 测试场景：创建目标组时应自动注入 account_id，并返回创建出的目标组 ID 列表
	// 前置条件：HCM 创建目标组接口返回 code=0 且 data.ids 非空
	// 预期结果：客户端成功解析 IDs，并按现有 HCM 鉴权逻辑发起请求
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/target_groups/create", r.URL.Path)

		var reqBody CreateTargetGroupReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, "test-account-id", reqBody.AccountID)
		assert.Equal(t, "tg-demo", reqBody.Name)
		assert.Len(t, reqBody.RSList, 1)
		assert.Equal(t, "ins-1", reqBody.RSList[0].CloudInstID)

		resp := CreateTargetGroupResp{
			Code:    0,
			Message: "success",
			Data:    &CreateTargetGroupRespData{IDs: []string{"tg-001"}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	ids, err := client.CreateTargetGroup(context.Background(), 1068, &CreateTargetGroupReq{
		Name:       "tg-demo",
		Protocol:   "TCP",
		Port:       8080,
		Region:     "ap-guangzhou",
		CloudVpcID: "vpc-001",
		RSList: []CreateTargetGroupRS{
			{InstType: "CVM", CloudInstID: "ins-1", Port: 8080, Weight: 10},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"tg-001"}, ids)
}

func TestListBizTargetGroups_PaginateAllPages(t *testing.T) {
	// 测试场景：目标组列表超过单页限制时应自动翻页拉全
	// 前置条件：第一页返回 500 条并携带总数 501，第二页返回剩余 1 条
	// 预期结果：客户端合并两页结果并保留 account_id 过滤条件
	requestCount := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/target_groups/list", r.URL.Path)

		var body listRequestBody
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotNil(t, body.Page)
		require.NotNil(t, body.Filter)

		hasAccountID := false
		hasLBID := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "account_id" && rule.Value == "test-account-id" {
				hasAccountID = true
			}
			if rule.Field == "lb_id" && rule.Value == "lb-001" {
				hasLBID = true
			}
		}
		assert.True(t, hasAccountID)
		assert.True(t, hasLBID)

		requestCount++
		switch body.Page.Start {
		case 0:
			assert.Equal(t, uint(500), body.Page.Limit)
			firstPage := make([]TargetGroupInfo, 0, 500)
			for i := 0; i < 500; i++ {
				firstPage = append(firstPage, TargetGroupInfo{
					ID:   fmt.Sprintf("tg-bulk-%03d", i),
					Name: "tg-demo",
				})
			}
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count":   501,
					"details": firstPage,
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		case 500:
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count": 501,
					"details": []TargetGroupInfo{
						{ID: "tg-last", Name: "tg-last"},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Fatalf("unexpected page start: %d", body.Page.Start)
		}
	})

	client := newTestClient(t, handler)
	items, err := client.ListBizTargetGroups(context.Background(), 1068, "lb-001")
	require.NoError(t, err)
	assert.Len(t, items, 501)
	assert.Equal(t, 2, requestCount)
	assert.Equal(t, "tg-last", items[500].ID)
}

func TestCreateBizListener_Success(t *testing.T) {
	// 测试场景：创建监听器时应注入 account_id 并返回监听器 ID
	// 前置条件：HCM 创建监听器接口返回 code=0 且 data.ids[0] 非空
	// 预期结果：客户端能正确提交 target_group_id 与证书配置
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/system/bizs/1068/load_balancers/lb-001/listeners/create", r.URL.Path)

		var reqBody CreateListenerReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, "test-account-id", reqBody.AccountID)
		assert.Equal(t, "lb-001", reqBody.LBID)
		assert.Equal(t, "listener-demo", reqBody.Name)
		assert.Equal(t, "tg-001", reqBody.TargetGroupID)
		require.NotNil(t, reqBody.Certificate)
		assert.Equal(t, []string{"cert-001"}, reqBody.Certificate.CertCloudIDs)

		resp := CreateListenerResp{
			Code:    0,
			Message: "success",
			Data:    &CreateListenerRespData{IDs: []string{"listener-001"}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)
	listenerID, err := client.CreateBizListener(context.Background(), 1068, "lb-001", &CreateListenerReq{
		Name:          "listener-demo",
		Protocol:      "HTTPS",
		Port:          443,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 30,
		TargetGroupID: "tg-001",
		Certificate: &CertificateReq{
			SSLMode:      "UNIDIRECTIONAL",
			CertCloudIDs: []string{"cert-001"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "listener-001", listenerID)
}

func TestBatchDeleteListener_ShouldInjectAccountID(t *testing.T) {
	// 测试场景：删除监听器时应自动注入 account_id
	// 前置条件：HCM 删除监听器接口返回 code=0
	// 预期结果：客户端请求体包含 account_id 与 ids
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/cloud/system/bizs/1068/listeners/batch", r.URL.Path)

		var reqBody BatchDeleteListenerReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, "test-account-id", reqBody.AccountID)
		assert.Equal(t, []string{"listener-001"}, reqBody.IDs)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"task_management_id":"tm-001"}}`))
	})

	client := newTestClient(t, handler)
	ticket, err := client.BatchDeleteListener(context.Background(), 1068, []string{"listener-001"})
	require.NoError(t, err)
	assert.Equal(t, "tm-001", ticket)
}

func TestBatchDeleteListener_ResourceProcessing(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":false,"code":2000014,"message":"resID: lb-1 is processing"}`))
	})
	_, err := newTestClient(t, handler).BatchDeleteListener(context.Background(), 1068, []string{"listener-001"})
	require.Error(t, err)
	assert.True(t, IsResourceProcessing(err))
	assert.Contains(t, err.Error(), "code=2000014")
}

func TestBuildCreateListenerLogFields_ShouldExposeDebugSummary(t *testing.T) {
	fields := buildCreateListenerLogFields(1068, "00001j34", &CreateListenerReq{
		Name:          "test",
		Protocol:      "TCP",
		Port:          80,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 0,
		TargetGroupID: "0005k31f",
	})

	assert.Equal(t, int64(1068), fields.BkBizID)
	assert.Equal(t, "00001j34", fields.LBID)
	assert.Equal(t, "test", fields.Name)
	assert.Equal(t, "TCP", fields.Protocol)
	assert.Equal(t, 80, fields.Port)
	assert.Equal(t, "WRR", fields.Scheduler)
	assert.Equal(t, "NORMAL", fields.SessionType)
	assert.Equal(t, 0, fields.SessionExpire)
	assert.Equal(t, "0005k31f", fields.TargetGroupID)
	assert.False(t, fields.HasCertificate)
}

func TestCreateBizListener_ShouldFailWhenCreateResponseHasNoIDs(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/system/bizs/1068/load_balancers/lb-001/listeners/create", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":    0,
			"message": "success",
			"data":    map[string]interface{}{},
		})
	})

	client := newTestClient(t, handler)
	listenerID, err := client.CreateBizListener(context.Background(), 1068, "lb-001", &CreateListenerReq{
		Name:          "listener-demo",
		Protocol:      "TCP",
		Port:          8001,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 0,
		TargetGroupID: "tg-001",
	})
	require.Error(t, err)
	assert.Empty(t, listenerID)
	assert.Contains(t, err.Error(), "returned empty ids")
}

func TestListBizListeners_ShouldPaginateWithoutCount(t *testing.T) {
	// 测试场景：监听器列表接口不接受 count=true 时，客户端仍应能翻页拉全
	// 前置条件：第一页返回 500 条，第二页返回剩余 1 条
	// 预期结果：客户端使用 count=false 翻页，并保留 account_id 过滤条件
	requestCount := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/load_balancers/lb-001/listeners/list", r.URL.Path)

		var body listRequestBody
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotNil(t, body.Filter)
		require.NotNil(t, body.Page)
		assert.False(t, body.Page.Count)

		hasAccountID := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "account_id" && rule.Value == "test-account-id" {
				hasAccountID = true
			}
		}
		assert.True(t, hasAccountID)

		requestCount++
		switch body.Page.Start {
		case 0:
			assert.Equal(t, uint(500), body.Page.Limit)
			firstPage := make([]ListenerInfo, 0, 500)
			for i := 0; i < 500; i++ {
				firstPage = append(firstPage, ListenerInfo{
					ID:       fmt.Sprintf("listener-%03d", i),
					Name:     "listener-demo",
					Protocol: "HTTP",
					Port:     80,
				})
			}
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count":   501,
					"details": firstPage,
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		case 500:
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count": 501,
					"details": []ListenerInfo{
						{ID: "listener-last", Name: "listener-last", Protocol: "HTTP", Port: 80},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Fatalf("unexpected page start: %d", body.Page.Start)
		}
	})

	client := newTestClient(t, handler)
	items, err := client.ListBizListeners(context.Background(), 1068, "lb-001")
	require.NoError(t, err)
	assert.Len(t, items, 501)
	assert.Equal(t, 2, requestCount)
	assert.Equal(t, "listener-last", items[500].ID)
}

func TestListTCloudBizListenerRules_PaginateAllPages(t *testing.T) {
	// 测试场景：监听器规则列表查询需要按分页接口拉全全部规则
	// 前置条件：第一页返回 500 条，第二页返回剩余 1 条
	// 预期结果：客户端合并规则列表，且保留 account_id 过滤
	requestCount := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/vendors/tcloud-ziyan/listeners/listener-001/rules/list", r.URL.Path)

		var body listRequestBody
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotNil(t, body.Filter)
		require.NotNil(t, body.Page)

		hasAccountID := false
		for _, rule := range body.Filter.Rules {
			if rule.Field == "account_id" && rule.Value == "test-account-id" {
				hasAccountID = true
			}
		}
		assert.True(t, hasAccountID)

		requestCount++
		switch body.Page.Start {
		case 0:
			firstPage := make([]ListenerRuleInfo, 0, 500)
			for i := 0; i < 500; i++ {
				firstPage = append(firstPage, ListenerRuleInfo{
					ID:        fmt.Sprintf("rule-%03d", i),
					Domain:    "demo.example.com",
					URL:       "/",
					Scheduler: "WRR",
				})
			}
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count":   501,
					"details": firstPage,
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		case 500:
			resp := map[string]interface{}{
				"code":    0,
				"message": "success",
				"data": map[string]interface{}{
					"count": 501,
					"details": []ListenerRuleInfo{
						{ID: "rule-last", Domain: "last.example.com", URL: "/last", Scheduler: "LEAST_CONN"},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Fatalf("unexpected page start: %d", body.Page.Start)
		}
	})

	client := newTestVendorClient(t, "tcloud-ziyan", handler)
	items, err := client.ListTCloudBizListenerRules(context.Background(), 1068, "listener-001")
	require.NoError(t, err)
	assert.Len(t, items, 501)
	assert.Equal(t, 2, requestCount)
	assert.Equal(t, "rule-last", items[500].ID)
}

func TestBatchCreateTargetGroupRS_ReturnsTaskManagementID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/cloud/bizs/1068/target_groups/targets/create", r.URL.Path)
		_, _ = w.Write([]byte(`{"code":0,"data":{"task_management_id":"tm-001"}}`))
	})
	taskID, err := newTestClient(t, handler).BatchCreateTargetGroupRS(context.Background(), 1068,
		&BatchCreateTargetGroupRSReq{TargetGroups: []CreateRSTargetGroup{{TargetGroupID: "tg-001"}}})
	require.NoError(t, err)
	assert.Equal(t, "tm-001", taskID)
}

func TestUpdateTargetGroupHealthCheck_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPatch, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/target_groups/tg-001/health_check", r.URL.Path)
		var body map[string]map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, float64(1), body["health_check"]["health_switch"])
		_, _ = w.Write([]byte(`{"code":0}`))
	})
	err := newTestClient(t, handler).UpdateTargetGroupHealthCheck(context.Background(), 1068, "tg-001",
		map[string]any{"health_switch": 1})
	require.NoError(t, err)
}

func TestBatchCreateTCloudRules_SystemPathPerRule(t *testing.T) {
	var bodies []map[string]any
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/system/bizs/1068/vendors/tcloud-ziyan/listeners/lbl-001/rules/create", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"code":0,"data":{"success_cloud_ids":["loc-1"]}}`))
	})
	_, err := newTestVendorClient(t, "tcloud-ziyan", handler).BatchCreateTCloudRules(context.Background(), 1068, "lbl-001",
		&BatchCreateRulesReq{Rules: []CreateRuleItem{
			{URL: "/a", Domains: []string{"a.com"}, TargetGroupID: "tg-1"},
			{URL: "/b", Domains: []string{"a.com"}, TargetGroupID: "tg-2"},
		}})
	require.NoError(t, err)
	require.Len(t, bodies, 2)
	assert.Equal(t, "test-account-id", bodies[0]["account_id"])
	assert.Equal(t, "/a", bodies[0]["url"])
	assert.Equal(t, "tg-2", bodies[1]["target_group_id"])
}

func TestBatchDeleteRS_SystemPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/cloud/system/bizs/1068/target_groups/targets/batch", r.URL.Path)
		var body BatchDeleteRSReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, BatchDeleteRSReq{AccountID: "test-account-id", TargetIDs: []string{"t-1"}}, body)
		_, _ = w.Write([]byte(`{"code":0,"data":{"task_management_id":"tm-1"}}`))
	})
	ticket, err := newTestClient(t, handler).BatchDeleteRS(context.Background(), 1068, []string{"t-1"})
	require.NoError(t, err)
	assert.Equal(t, "tm-1", ticket)
}

func TestBatchDeleteTCloudURLRule_RuleIDsBody(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/vendors/tcloud-ziyan/listeners/lbl-001/rules/batch", r.URL.Path)
		var body map[string][]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, []string{"rule-1"}, body["rule_ids"])
		_, _ = w.Write([]byte(`{"code":0}`))
	})
	err := newTestVendorClient(t, "tcloud-ziyan", handler).BatchDeleteTCloudURLRule(context.Background(), 1068, "lbl-001",
		[]string{"rule-1"})
	require.NoError(t, err)
}

func TestListTaskManagementStates_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/1068/task_managements/list", r.URL.Path)
		var body listRequestBody
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Len(t, body.Filter.Rules, 1)
		assert.Equal(t, "id", body.Filter.Rules[0].Field)
		assert.Equal(t, "in", body.Filter.Rules[0].Op)
		assert.Equal(t, []any{"tm-001"}, body.Filter.Rules[0].Value)
		_, _ = w.Write([]byte(`{"code":0,"data":{"details":[{"id":"tm-001","state":"running"}]}}`))
	})
	states, err := newTestClient(t, handler).ListTaskManagementStates(context.Background(), 1068, []string{"tm-001"})
	require.NoError(t, err)
	assert.Equal(t, []TaskManagementState{{ID: "tm-001", State: "running"}}, states)
}

// bk-hcm 删除已不存在的 CLB 返回 2000003；删除是幂等的，视为成功（上次请求超时但 bk-hcm 已删完时会走到这里）。
func TestBatchDeleteLoadBalancer_NotFoundTreatedAsDeleted(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":false,"code":2000003,"message":"load_balancer not found resource: [00001obo]"}`))
	})
	client := newTestClient(t, handler)
	require.NoError(t, client.BatchDeleteLoadBalancer(context.Background(), 1, []string{"00001obo"}))
}

// 批量删除中部分实例已不存在时 bk-hcm 整批拒绝，须逐个删除剩余实例，不能把仍存在的实例当成已删除。
func TestBatchDeleteLoadBalancer_PartialNotFoundDeletesRemaining(t *testing.T) {
	existing := map[string]bool{"lb-live": true}
	var batches [][]string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body BatchDeleteLoadBalancerReq
		_ = json.NewDecoder(r.Body).Decode(&body)
		batches = append(batches, body.IDs)
		for _, id := range body.IDs {
			if !existing[id] {
				_, _ = fmt.Fprintf(w, `{"code":2000003,"message":"load_balancer not found resource: [%s]"}`, id)
				return
			}
		}
		for _, id := range body.IDs {
			delete(existing, id)
		}
		_, _ = w.Write([]byte(`{"code":0,"message":""}`))
	})
	client := newTestClient(t, handler)

	require.NoError(t, client.BatchDeleteLoadBalancer(context.Background(), 1, []string{"lb-gone", "lb-live"}))
	assert.Empty(t, existing, "仍存在的实例必须被删除")
	assert.Equal(t, [][]string{{"lb-gone", "lb-live"}, {"lb-gone"}, {"lb-live"}}, batches)
}

// 删除 CLB 是同步接口，bk-hcm 处理常超过通用请求超时（实测 24s），须使用单独的更长超时。
func TestBatchDeleteLoadBalancer_UsesLongerTimeoutThanDefault(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(`{"code":0,"message":""}`))
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewClient(&Config{APIURL: server.URL, Timeout: 100 * time.Millisecond}, zap.NewNop())

	_, err := client.ListRegions(context.Background(), "")
	require.Error(t, err, "普通请求仍受通用超时约束")
	require.NoError(t, client.BatchDeleteLoadBalancer(context.Background(), 1, []string{"lb"}))
}
