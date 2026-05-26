// Package hcm provides package functionality.
package hcm

import (
	"context"
	"encoding/json"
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
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(&Config{
		APIURL:     server.URL,
		AppCode:    "test-app-code",
		AppSecret:  "test-app-secret",
		BkUsername: "test-user",
		AccountID:  "test-account-id",
		Vendor:     "tcloud",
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

	regions, err := client.ListRegions(context.Background())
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

	_, err := client.ListRegions(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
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
	_, err := client.ListRegions(context.Background())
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
