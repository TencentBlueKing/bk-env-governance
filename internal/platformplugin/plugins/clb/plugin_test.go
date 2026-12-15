package clb

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"go.uber.org/zap"

	"github.com/stretchr/testify/assert"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type mockHCMClient struct {
	createResp  string
	createErr   error
	lastCreate  *hcm.CreateCLBApplicationReq
	getResp     *hcm.ApplicationDetail
	getErr      error
	deleteErr   error
	deletedIDs  []string
	listLBResp  []hcm.LoadBalancerInfo
	listLBErr   error
	createCalls int
	getCalls    int

	lastListLBCloudIDs []string
}

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(ctx context.Context, req *hcm.CreateCLBApplicationReq) (string, error) {
	m.createCalls++
	m.lastCreate = req
	return m.createResp, m.createErr
}

func (m *mockHCMClient) GetApplication(ctx context.Context, applicationID string) (*hcm.ApplicationDetail, error) {
	m.getCalls++
	return m.getResp, m.getErr
}

func (m *mockHCMClient) BatchDeleteLoadBalancer(_ context.Context, _ int64, lbIDs []string) error {
	m.deletedIDs = lbIDs
	return m.deleteErr
}

func (m *mockHCMClient) ListBizLoadBalancers(_ context.Context, _ int64, cloudIDs []string) ([]hcm.LoadBalancerInfo, error) {
	m.lastListLBCloudIDs = cloudIDs
	return m.listLBResp, m.listLBErr
}

func (m *mockHCMClient) ListRegions(_ context.Context, _ string) ([]hcm.RegionInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) ListVpcs(_ context.Context, _ *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) ListSubnets(_ context.Context, _ *hcm.ListSubnetsReq) ([]hcm.SubnetInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) ListAccounts(_ context.Context, _ *hcm.ListAccountsReq) ([]hcm.AccountInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) ListZones(_ context.Context, _ string) ([]hcm.ZoneInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) CreateCOSBucket(_ context.Context, _ *hcm.CreateCOSBucketReq) (string, error) {
	return "", nil
}

func (m *mockHCMClient) ListCOSBuckets(_ context.Context, _ *hcm.ListCOSBucketsReq) ([]hcm.COSBucketInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) DeleteCOSBucket(_ context.Context, _ *hcm.DeleteCOSBucketReq) error {
	return nil
}
func (m *mockHCMClient) CreateCVMApplyOrder(_ context.Context, _ string, _ *hcm.CreateCVMApplyOrderReq) (*hcm.CreateCVMApplyOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCVMRecycleOrder(_ context.Context, _ string, _ *hcm.CreateCVMRecycleOrderReq) (*hcm.CreateCVMRecycleOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizApplyOrders(_ context.Context, _ string, _ *hcm.ListBizApplyOrdersReq) ([]hcm.BizApplyOrderInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListDeviceApply(_ context.Context, _ string, _ int) ([]hcm.DeviceApplyInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) GetBizCvm(_ context.Context, _ int64, _ string) (*hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizCvms(_ context.Context, _ int64, _ *hcm.ListBizCvmsReq) ([]hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateTargetGroup(_ context.Context, _ int64, _ *hcm.CreateTargetGroupReq) ([]string, error) {
	return nil, nil
}
func (m *mockHCMClient) UpdateTargetGroup(_ context.Context, _ int64, _ string, _ *hcm.UpdateTargetGroupReq) error {
	return nil
}
func (m *mockHCMClient) GetTargetGroup(_ context.Context, _ int64, _ string) (*hcm.TargetGroupDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizTargetGroups(_ context.Context, _ int64, _ string) ([]hcm.TargetGroupInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTargetGroup(_ context.Context, _ int64, _ []string) error {
	return nil
}
func (m *mockHCMClient) BatchCreateTargetGroupRS(_ context.Context, _ int64, _ *hcm.BatchCreateTargetGroupRSReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchDeleteRS(_ context.Context, _ int64, _ []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSPort(_ context.Context, _ int64, _ string, _ *hcm.UpdateRSPortReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSWeight(_ context.Context, _ int64, _ *hcm.UpdateRSWeightReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) CreateBizListener(_ context.Context, _ int64, _ string, _ *hcm.CreateListenerReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateBizListener(_ context.Context, _ int64, _ string, _ *hcm.UpdateListenerReq) error {
	return nil
}
func (m *mockHCMClient) GetBizListener(_ context.Context, _ int64, _ string) (*hcm.ListenerDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizListeners(_ context.Context, _ int64, _ string) ([]hcm.ListenerInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteListener(_ context.Context, _ int64, _ []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchCreateTCloudRules(_ context.Context, _ int64, _ string, _ *hcm.BatchCreateRulesReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTCloudRule(_ context.Context, _ int64, _ string, _ string, _ *hcm.UpdateRuleReq) error {
	return nil
}
func (m *mockHCMClient) ListTCloudBizListenerRules(_ context.Context, _ int64, _ string) ([]hcm.ListenerRuleInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTCloudURLRule(_ context.Context, _ int64, _ string, _ []string) error {
	return nil
}

func (m *mockHCMClient) UpdateTargetGroupHealthCheck(_ context.Context, _ int64, _ string, _ map[string]any) error {
	return nil
}

func (m *mockHCMClient) ListTaskManagementStates(_ context.Context, _ int64, _ []string) ([]hcm.TaskManagementState, error) {
	return nil, nil
}

func newTestPlugin(mock *mockHCMClient) *clbPlugin {
	p := New(mock, zap.NewNop())
	return p.(*clbPlugin)
}

func validInternalConfig() map[string]interface{} {
	return map[string]interface{}{
		"bk_biz_id":          float64(1068),
		"region":             "ap-guangzhou",
		"name":               "test-clb",
		"load_balancer_type": "INTERNAL",
		"cloud_vpc_id":       "vpc-123",
		"cloud_subnet_id":    "subnet-456",
	}
}

func validOpenConfig() map[string]interface{} {
	return map[string]interface{}{
		"bk_biz_id":                  float64(1068),
		"region":                     "ap-guangzhou",
		"name":                       "test-clb-open",
		"load_balancer_type":         "OPEN",
		"cloud_vpc_id":               "vpc-123",
		"internet_charge_type":       "TRAFFIC_POSTPAID_BY_HOUR",
		"internet_max_bandwidth_out": float64(10),
	}
}

// ==================== Create Tests ====================

func TestCreate_Success(t *testing.T) {
	mock := &mockHCMClient{createResp: "app-001"}
	p := newTestPlugin(mock)

	result, err := p.Create(context.Background(), validInternalConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output, ok := result.(*types.CLBOutput)
	if !ok {
		t.Fatalf("unexpected result type: %T", result)
	}
	if output.ApplicationID != "app-001" {
		t.Errorf("expected application_id=app-001, got %s", output.ApplicationID)
	}
	if output.Status.Phase != "pending" {
		t.Errorf("expected status.phase=pending, got %s", output.Status.Phase)
	}
	if output.Status.Ready {
		t.Error("expected status.ready=false for pending")
	}
	if mock.lastCreate == nil || mock.lastCreate.RequireCount != 1 {
		t.Fatalf("expected require_count default to 1, got %+v", mock.lastCreate)
	}
}

func TestCreate_MissingSubnet(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := validInternalConfig()
	delete(cfg, "cloud_subnet_id")

	_, err := p.Create(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected validation error for missing cloud_subnet_id")
	}
}

func TestCreate_HCMError(t *testing.T) {
	mock := &mockHCMClient{createErr: fmt.Errorf("network error")}
	p := newTestPlugin(mock)

	_, err := p.Create(context.Background(), validInternalConfig())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCreate_ReusesExistingApplicationID(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:     "app-001",
			Status: hcmAppStatusDelivering,
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id":          float64(1068),
		"region":             "ap-guangzhou",
		"name":               "test-clb",
		"load_balancer_type": "INTERNAL",
		"cloud_vpc_id":       "vpc-123",
		"cloud_subnet_id":    "subnet-456",
		"application_id":     "app-001",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output, ok := result.(*types.CLBOutput)
	if !ok {
		t.Fatalf("unexpected result type: %T", result)
	}
	if output.ApplicationID != "app-001" {
		t.Fatalf("expected application_id=app-001, got %s", output.ApplicationID)
	}
	if output.ApplicationStatus != hcmAppStatusDelivering {
		t.Fatalf("expected application_status=%s, got %s", hcmAppStatusDelivering, output.ApplicationStatus)
	}
	if mock.getCalls != 1 {
		t.Fatalf("expected GetApplication called once, got %d", mock.getCalls)
	}
	if mock.createCalls != 0 {
		t.Fatalf("expected CreateBizApplicationForCreateLoadBalancer not called, got %d", mock.createCalls)
	}
}

func TestCreate_FallsBackToNewApplicationWhenExistingLookupFails(t *testing.T) {
	mock := &mockHCMClient{
		getErr:     fmt.Errorf("application not found"),
		createResp: "app-002",
	}
	p := newTestPlugin(mock)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id":          float64(1068),
		"region":             "ap-guangzhou",
		"name":               "test-clb",
		"load_balancer_type": "INTERNAL",
		"cloud_vpc_id":       "vpc-123",
		"cloud_subnet_id":    "subnet-456",
		"application_id":     "app-old",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output, ok := result.(*types.CLBOutput)
	if !ok {
		t.Fatalf("unexpected result type: %T", result)
	}
	if output.ApplicationID != "app-002" {
		t.Fatalf("expected application_id=app-002, got %s", output.ApplicationID)
	}
	if mock.getCalls != 1 {
		t.Fatalf("expected GetApplication called once, got %d", mock.getCalls)
	}
	if mock.createCalls != 1 {
		t.Fatalf("expected CreateBizApplicationForCreateLoadBalancer called once, got %d", mock.createCalls)
	}
}

func TestCLBInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := clbInputSchema()
	properties := schema["properties"].(map[string]interface{})
	bkBizID := properties["bk_biz_id"].(map[string]interface{})
	uiComponent := bkBizID["ui:component"].(map[string]interface{})
	uiProps := bkBizID["ui:props"].(map[string]interface{})
	reactions, ok := bkBizID["ui:reactions"].([]interface{})
	if !ok || len(reactions) == 0 {
		t.Fatalf("expected bk_biz_id ui:reactions, got %#v", bkBizID["ui:reactions"])
	}

	if visible, ok := uiProps["visible"].(bool); !ok || visible {
		t.Fatalf("expected bk_biz_id to be invisible, got %#v", uiProps)
	}
	if disabled, ok := uiComponent["disabled"].(bool); !ok || !disabled {
		t.Fatalf("expected bk_biz_id to be disabled, got %#v", uiComponent)
	}
	if reactions[0].(map[string]interface{})["then"].(map[string]interface{})["state"].(map[string]interface{})["value"] != "{{ $context.bkBizId }}" {
		t.Fatalf("expected init reaction to inject $context.bkBizId, got %#v", reactions)
	}
}

// ==================== Get Tests ====================

func TestGet_CompletedAndVerified(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-001",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`{"load_balancer_id":["lb-xxx"]}`),
		},
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "00001593", CloudID: "lb-xxx", PrivateIPv4Addresses: []string{"10.0.0.1"}},
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-001",
		"application_status": "delivering",
		"bk_biz_id":          float64(213),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if !output.Status.Ready {
		t.Error("expected status.ready=true for verified CLB")
	}
	if output.Status.Phase != "running" {
		t.Errorf("expected phase=running, got %s", output.Status.Phase)
	}
	if output.HCMLBID != "00001593" {
		t.Errorf("expected hcm_lb_id=00001593, got %s", output.HCMLBID)
	}
	if output.PrivateIPv4Address != "10.0.0.1" {
		t.Errorf("expected private_ipv4_address=10.0.0.1, got %s", output.PrivateIPv4Address)
	}
	if output.LoadBalancerID != "lb-xxx" {
		t.Errorf("expected load_balancer_id=lb-xxx, got %s", output.LoadBalancerID)
	}
}

func TestGet_CompletedAndVerified_DoubleEncodedDeliveryDetail(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-001",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`"{\"load_balancer_id\":[\"lb-xxx\"]}"`),
		},
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "00001593", CloudID: "lb-xxx", PrivateIPv4Addresses: []string{"10.0.0.1"}},
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-001",
		"application_status": "delivering",
		"bk_biz_id":          float64(213),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if !output.Status.Ready {
		t.Fatal("expected status.ready=true for double-encoded delivery detail")
	}
	if output.LoadBalancerID != "lb-xxx" {
		t.Fatalf("expected load_balancer_id=lb-xxx, got %s", output.LoadBalancerID)
	}
}

func TestGet_CompletedButNotSynced(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-001",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`{"load_balancer_id":["lb-xxx"]}`),
		},
		listLBResp: []hcm.LoadBalancerInfo{},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-001",
		"application_status": "delivering",
		"bk_biz_id":          float64(213),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if output.Status.Ready {
		t.Error("expected status.ready=false when CLB not synced yet")
	}
	if output.Status.Phase != "pending" {
		t.Errorf("expected phase=pending, got %s", output.Status.Phase)
	}
}

func TestGet_CachedWithSingleValueFields(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":       "app-001",
		"application_status":   "completed",
		"load_balancer_id":     "lb-aaa",
		"hcm_lb_id":            "00001593",
		"private_ipv4_address": "10.0.0.1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if !output.Status.Ready {
		t.Error("expected status.ready=true for cached completed")
	}
	if output.HCMLBID != "00001593" {
		t.Errorf("expected hcm_lb_id=00001593, got %s", output.HCMLBID)
	}
}

func TestGet_DeliverError(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-002",
			Status:         "deliver_error",
			DeliveryDetail: json.RawMessage(`{"error":"quota exceeded"}`),
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-002",
		"application_status": "delivering",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if output.Status.Phase != "failed" {
		t.Errorf("expected status.phase=failed, got %s", output.Status.Phase)
	}
	if output.Error != "quota exceeded" {
		t.Errorf("expected error='quota exceeded', got %s", output.Error)
	}
}

func TestGet_ShouldResolveApplicationIDFromOutputValues(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-001",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`{"load_balancer_id":["lb-xxx"]}`),
		},
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "00001593", CloudID: "lb-xxx", PrivateIPv4Addresses: []string{"10.0.0.1"}},
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_status": "delivering",
		"bk_biz_id":          float64(213),
		"output_values": map[string]interface{}{
			"application_id": "app-001",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if output.ApplicationID != "app-001" {
		t.Fatalf("expected application_id=app-001, got %s", output.ApplicationID)
	}
}

func TestGet_FailedTerminalCached(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-002",
		"application_status": "rejected",
		"error":              "denied by admin",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if output.Status.Phase != "failed" {
		t.Errorf("expected phase=failed, got %s", output.Status.Phase)
	}
	if output.Error != "denied by admin" {
		t.Errorf("expected error='denied by admin', got %s", output.Error)
	}
}

// ==================== Delete Tests ====================

func TestDelete_WithHCMLBID(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"hcm_lb_id": "00001593",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.deletedIDs) != 1 || mock.deletedIDs[0] != "00001593" {
		t.Errorf("expected deleted hcm ID [00001593], got %v", mock.deletedIDs)
	}
}

func TestDelete_FallbackViaCloudID(t *testing.T) {
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "00001593", CloudID: "lb-xxx"},
		},
	}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id":        float64(213),
		"load_balancer_id": "lb-xxx",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.deletedIDs) != 1 || mock.deletedIDs[0] != "00001593" {
		t.Errorf("expected deleted hcm ID [00001593], got %v", mock.deletedIDs)
	}
}

func TestDelete_NoIDsAvailable(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id":          float64(213),
		"application_id":     "app-001",
		"application_status": "pending",
	})
	if err != nil {
		t.Fatalf("expected no-op success for undelivered CLB delete, got %v", err)
	}
	if len(mock.deletedIDs) != 0 {
		t.Errorf("expected no cloud delete calls, got %v", mock.deletedIDs)
	}
}

func TestDelete_MissingBkBizID(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"hcm_lb_id": "00001593",
	})
	if err == nil {
		t.Fatal("expected error for missing bk_biz_id")
	}
}

func TestDelete_HCMError(t *testing.T) {
	mock := &mockHCMClient{deleteErr: fmt.Errorf("hcm error")}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"hcm_lb_id": "00001593",
	})
	if err == nil {
		t.Fatal("expected error from HCM")
	}
}

// ==================== HealthCheck Tests ====================

func TestHealthCheck_Completed(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"application_id":     "app-001",
		"application_status": "completed",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Healthy {
		t.Error("expected healthy=true")
	}
}

func TestHealthCheck_Failed(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"application_id":     "app-001",
		"application_status": "rejected",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Healthy {
		t.Error("expected healthy=false for rejected status")
	}
}

func TestDelete_DeliveredCLB(t *testing.T) {
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "00001000", CloudID: "lb-xxx"},
			{ID: "00001001", CloudID: "lb-yyy"},
		},
	}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id":        float64(213),
		"load_balancer_id": "lb-xxx",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.deletedIDs) != 2 || mock.deletedIDs[0] != "00001000" {
		t.Errorf("unexpected deleted IDs: %v", mock.deletedIDs)
	}
}

// ==================== Unit Tests ====================

func TestComponentType(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	if p.ComponentType() != types.ComponentTypeCLB {
		t.Errorf("expected ComponentType=clb, got %s", p.ComponentType())
	}
}

func TestTemplate(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	tmpl := p.Template()
	if tmpl == nil {
		t.Fatal("expected template, got nil")
	} else {
		if tmpl.Category != "network" {
			t.Errorf("expected category=network, got %s", tmpl.Category)
		}
		if tmpl.ComponentType != "clb" {
			t.Errorf("expected componentType=clb, got %s", tmpl.ComponentType)
		}
	}

	managed, ok := tmpl.InstanceTypes["managed"]
	if !ok {
		t.Fatal("expected managed instance type")
	}
	if managed.Lifecycle.Create == nil {
		t.Error("expected Create action definition")
	}
	if managed.Lifecycle.Get == nil {
		t.Error("expected Get action definition")
	}
}

func TestMapToUnifiedStatus(t *testing.T) {
	tests := []struct {
		input         string
		expectedPhase string
		expectedReady bool
	}{
		{"completed", "running", true},
		{"pending", "pending", false},
		{"pass", "pending", false},
		{"delivering", "pending", false},
		{"rejected", "failed", false},
		{"cancelled", "failed", false},
		{"deliver_error", "failed", false},
		{"deliver_partial", "failed", false},
		{"unknown_status", "unknown", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := mapToUnifiedStatus(tt.input)
			if got.Phase != tt.expectedPhase {
				t.Errorf("mapToUnifiedStatus(%s).Phase = %s, want %s", tt.input, got.Phase, tt.expectedPhase)
			}
			if got.Ready != tt.expectedReady {
				t.Errorf("mapToUnifiedStatus(%s).Ready = %v, want %v", tt.input, got.Ready, tt.expectedReady)
			}
		})
	}
}

func TestBuildCreateRequest_Internal(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	config := &types.CLBConfig{
		BkBizID:                 1068,
		Applicant:               "testuser",
		Region:                  "ap-guangzhou",
		Name:                    "test",
		LoadBalancerType:        "INTERNAL",
		CloudVpcID:              "vpc-123",
		CloudSubnetID:           "subnet-456",
		RequireCount:            5, // 故意传非 1，验证固定写死为 1
		InternetMaxBandwidthOut: 100,
		Zones:                   []string{"ap-guangzhou-3", "ap-guangzhou-4"},
		BackupZones:             []string{"ap-guangzhou-6"},
		SLAType:                 "small",
		AutoRenew:               true,
		TGWGroupName:            "ziyan_mianliu",
		Remark:                  "ticket-remark",
		CloudEipID:              "eip-internal-1",
		// 公网字段在内网模式下不应透传
		VipIsp:              "CMCC",
		BandwidthPackageID:  "bwp-ignored",
		BandwidthpkgSubType: "SINGLEISP",
		Vip:                 "1.2.3.4",
	}

	req := p.buildCreateRequest(config)
	if req.LoadBalancerType != "INTERNAL" {
		t.Errorf("expected LoadBalancerType=INTERNAL, got %s", req.LoadBalancerType)
	}
	if req.RequireCount != 1 {
		t.Errorf("expected RequireCount=1, got %d", req.RequireCount)
	}
	if req.CloudSubnetID != "subnet-456" {
		t.Errorf("expected CloudSubnetID=subnet-456, got %s", req.CloudSubnetID)
	}
	if req.CloudEipID != "eip-internal-1" {
		t.Errorf("expected CloudEipID=eip-internal-1 for INTERNAL, got %s", req.CloudEipID)
	}
	if req.Applicant != "testuser" {
		t.Errorf("expected Applicant=testuser, got %s", req.Applicant)
	}
	if req.InternetMaxBandwidthOut != 100 {
		t.Errorf("expected InternetMaxBandwidthOut=100, got %d", req.InternetMaxBandwidthOut)
	}
	if req.AddressIPVersion != "" || req.VipIsp != "" || req.BandwidthPackageID != "" ||
		req.BandwidthpkgSubType != "" || req.Vip != "" {
		t.Errorf("expected open-only fields empty for INTERNAL, got %+v", req)
	}
	if len(req.Zones) != 2 || req.Zones[0] != "ap-guangzhou-3" || req.Zones[1] != "ap-guangzhou-4" {
		t.Errorf("unexpected zones: %v", req.Zones)
	}
	if len(req.BackupZones) != 1 || req.BackupZones[0] != "ap-guangzhou-6" {
		t.Errorf("unexpected backup_zones: %v", req.BackupZones)
	}
	if req.SLAType != "small" {
		t.Errorf("expected SLAType=small, got %s", req.SLAType)
	}
	if !req.AutoRenew || req.TGWGroupName != "ziyan_mianliu" || req.Remark != "ticket-remark" {
		t.Errorf("unexpected common optional fields: auto_renew=%v tgw=%q remark=%q",
			req.AutoRenew, req.TGWGroupName, req.Remark)
	}
}

func TestBuildCreateRequest_Open(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	config := &types.CLBConfig{
		BkBizID:                 1068,
		Applicant:               "testuser",
		Region:                  "ap-guangzhou",
		Name:                    "test-open",
		LoadBalancerType:        "OPEN",
		CloudVpcID:              "vpc-123",
		Zones:                   []string{"ap-guangzhou-3"},
		BackupZones:             []string{"ap-guangzhou-4"},
		InternetChargeType:      "BANDWIDTH_PACKAGE",
		InternetMaxBandwidthOut: 50,
		AddressIPVersion:        "IPV4",
		VipIsp:                  "CMCC",
		BandwidthPackageID:      "bwp-12345",
		BandwidthpkgSubType:     "SINGLEISP",
		Vip:                     "1.2.3.4",
		CloudEipID:              "eip-999",
		ZhiTong:                 true,
		AutoRenew:               true,
		TGWGroupName:            "ziyan_mianliu",
		Remark:                  "open-remark",
		RequireCount:            3,
	}

	req := p.buildCreateRequest(config)
	if req.LoadBalancerType != "OPEN" {
		t.Errorf("expected LoadBalancerType=OPEN, got %s", req.LoadBalancerType)
	}
	if req.RequireCount != 1 {
		t.Errorf("expected RequireCount=1, got %d", req.RequireCount)
	}
	if req.CloudSubnetID != "" {
		t.Errorf("expected empty CloudSubnetID for OPEN, got %s", req.CloudSubnetID)
	}
	if req.AddressIPVersion != "IPV4" {
		t.Errorf("expected AddressIPVersion=IPV4, got %s", req.AddressIPVersion)
	}
	if req.InternetChargeType != "BANDWIDTH_PACKAGE" {
		t.Errorf("expected InternetChargeType=BANDWIDTH_PACKAGE, got %s", req.InternetChargeType)
	}
	if req.VipIsp != "CMCC" || req.BandwidthPackageID != "bwp-12345" || req.BandwidthpkgSubType != "SINGLEISP" {
		t.Errorf("unexpected isp/bandwidth fields: %+v", req)
	}
	if req.Vip != "1.2.3.4" || req.CloudEipID != "" {
		t.Errorf("unexpected eip fields for OPEN: vip=%q eip=%q", req.Vip, req.CloudEipID)
	}
	if req.InternetMaxBandwidthOut != 50 {
		t.Errorf("expected InternetMaxBandwidthOut=50, got %d", req.InternetMaxBandwidthOut)
	}
	if !req.ZhiTong || !req.AutoRenew || req.TGWGroupName != "ziyan_mianliu" || req.Remark != "open-remark" {
		t.Errorf("unexpected open optional fields: %+v", req)
	}
	if len(req.Zones) != 1 || req.Zones[0] != "ap-guangzhou-3" || len(req.BackupZones) != 1 || req.BackupZones[0] != "ap-guangzhou-4" {
		t.Errorf("unexpected zones/backup_zones: %v / %v", req.Zones, req.BackupZones)
	}
}

func TestBuildCreateRequest_EmptyOptionalFieldsOmittedFromJSON(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	req := p.buildCreateRequest(&types.CLBConfig{
		BkBizID:          1068,
		Region:           "ap-guangzhou",
		Name:             "min-clb",
		LoadBalancerType: "INTERNAL",
		CloudVpcID:       "vpc-123",
		CloudSubnetID:    "subnet-456",
		Zones:            []string{" ", ""},
		BackupZones:      []string{},
	})

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if payload["require_count"] != float64(1) {
		t.Fatalf("expected require_count=1, got %#v", payload["require_count"])
	}
	for _, key := range []string{
		"zones", "backup_zones", "sla_type", "memo", "remark", "auto_renew",
		"tgw_group_name", "address_ip_version", "vip_isp", "internet_charge_type",
		"internet_max_bandwidth_out", "bandwidth_package_id", "bandwidthpkg_sub_type",
		"vip", "cloud_eip_id", "zhi_tong",
	} {
		if _, exists := payload[key]; exists {
			t.Errorf("expected empty optional field %q to be omitted from JSON, got %#v", key, payload[key])
		}
	}
}

func TestValidateCreateConfig_LinkageRules(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})
	baseOpen := func() *types.CLBConfig {
		return &types.CLBConfig{
			BkBizID:            1068,
			Region:             "ap-guangzhou",
			Name:               "open-clb",
			LoadBalancerType:   "OPEN",
			CloudVpcID:         "vpc-123",
			InternetChargeType: "TRAFFIC_POSTPAID_BY_HOUR",
		}
	}

	tests := []struct {
		name    string
		mutate  func(*types.CLBConfig)
		wantErr bool
	}{
		{
			name:   "open BGP with traffic postpaid ok",
			mutate: func(c *types.CLBConfig) { c.VipIsp = "BGP" },
		},
		{
			name: "open invalid vip_isp rejected",
			mutate: func(c *types.CLBConfig) {
				c.VipIsp = "UNKNOWN"
			},
			wantErr: true,
		},
		{
			name: "single ISP CMCC without BANDWIDTH_PACKAGE rejected",
			mutate: func(c *types.CLBConfig) {
				c.VipIsp = "CMCC"
				c.InternetChargeType = "TRAFFIC_POSTPAID_BY_HOUR"
			},
			wantErr: true,
		},
		{
			name: "single ISP CUCC with BANDWIDTH_PACKAGE and package id ok",
			mutate: func(c *types.CLBConfig) {
				c.VipIsp = "CUCC"
				c.InternetChargeType = "BANDWIDTH_PACKAGE"
				c.BandwidthPackageID = "bwp-123"
				c.BandwidthpkgSubType = "SINGLEISP"
			},
		},
		{
			name: "BANDWIDTH_PACKAGE without bandwidth_package_id rejected",
			mutate: func(c *types.CLBConfig) {
				c.InternetChargeType = "BANDWIDTH_PACKAGE"
			},
			wantErr: true,
		},
		{
			name: "vip with IPv6 NAT64 rejected",
			mutate: func(c *types.CLBConfig) {
				c.AddressIPVersion = "IPV6"
				c.Vip = "1.2.3.4"
			},
			wantErr: true,
		},
		{
			name: "invalid vip format rejected",
			mutate: func(c *types.CLBConfig) {
				c.AddressIPVersion = "IPV4"
				c.Vip = "not-an-ip"
			},
			wantErr: true,
		},
		{
			name: "valid vip with IPV4 ok",
			mutate: func(c *types.CLBConfig) {
				c.AddressIPVersion = "IPV4"
				c.Vip = "1.2.3.4"
			},
		},
		{
			name: "cloud_eip_id on OPEN rejected",
			mutate: func(c *types.CLBConfig) {
				c.CloudEipID = "eip-123"
			},
			wantErr: true,
		},
		{
			name: "backup_zones with IPv6FullChain rejected",
			mutate: func(c *types.CLBConfig) {
				c.AddressIPVersion = "IPv6FullChain"
				c.BackupZones = []string{"ap-guangzhou-4"}
			},
			wantErr: true,
		},
		{
			name: "backup_zones with IPV4 ok",
			mutate: func(c *types.CLBConfig) {
				c.AddressIPVersion = "IPV4"
				c.BackupZones = []string{"ap-guangzhou-4"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := baseOpen()
			tt.mutate(cfg)
			err := p.validateCreateConfig(cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateCreateConfig() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCLBInputSchema_NewHCMFieldsAndRequireCountHidden(t *testing.T) {
	schema := clbInputSchema()
	props := schema["properties"].(map[string]interface{})

	if _, exists := props["require_count"]; exists {
		t.Fatal("require_count must not be exposed in clbInputSchema")
	}

	expectedFields := []string{
		"zones", "backup_zones", "vip_isp", "bandwidth_package_id",
		"bandwidthpkg_sub_type", "vip", "cloud_eip_id", "auto_renew",
		"tgw_group_name", "remark",
	}
	for _, field := range expectedFields {
		if _, ok := props[field]; !ok {
			t.Errorf("expected field %q in clbInputSchema", field)
		}
	}

	for _, zoneField := range []string{"zones", "backup_zones"} {
		f := props[zoneField].(map[string]interface{})
		if f["type"] != "array" {
			t.Errorf("expected %s type=array, got %v", zoneField, f["type"])
		}
		comp := f["ui:component"].(map[string]interface{})
		if multiple, _ := comp["multiple"].(bool); !multiple {
			t.Errorf("expected %s multiple=true", zoneField)
		}
	}
}

func TestBuildCreateRequest_DefaultsToInternal(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	config := &types.CLBConfig{
		BkBizID:       1068,
		Region:        "ap-guangzhou",
		Name:          "test",
		CloudVpcID:    "vpc-123",
		CloudSubnetID: "subnet-456",
		RequireCount:  1,
	}

	req := p.buildCreateRequest(config)
	if req.LoadBalancerType != "INTERNAL" {
		t.Errorf("expected default LoadBalancerType=INTERNAL, got %s", req.LoadBalancerType)
	}
}

// ==================== unwrapJSONString Tests ====================

func TestUnwrapJSONString_DoubleEncodedString_ShouldUnwrap(t *testing.T) {
	// 测试场景：HCM API 返回的双重编码 JSON 字符串应被正确解包
	// 输入数据：delivery_detail 是一个 JSON 字符串（带引号），内容是转义后的 JSON 对象
	// 预期结果：解包后返回纯 JSON 对象
	raw := json.RawMessage(`"{\"load_balancer_id\": [\"lb-n285zrvw\"]}"`)
	got := unwrapJSONString(raw)
	if string(got) != `{"load_balancer_id": ["lb-n285zrvw"]}` {
		t.Errorf("unwrapJSONString(double-encoded) = %s, want {\"load_balancer_id\": [\"lb-n285zrvw\"]}", string(got))
	}
}

func TestUnwrapJSONString_PlainJSONObject_ShouldReturnAsIs(t *testing.T) {
	// 测试场景：delivery_detail 已经是标准 JSON 对象时，不做额外处理
	// 输入数据：标准 JSON 对象（不以引号开头）
	// 预期结果：原样返回
	raw := json.RawMessage(`{"load_balancer_id": ["lb-xxx"]}`)
	got := unwrapJSONString(raw)
	if string(got) != `{"load_balancer_id": ["lb-xxx"]}` {
		t.Errorf("unwrapJSONString(plain object) = %s, want {\"load_balancer_id\": [\"lb-xxx\"]}", string(got))
	}
}

func TestUnwrapJSONString_Empty_ShouldReturnEmpty(t *testing.T) {
	// 测试场景：空输入应返回空
	// 输入数据：空的 json.RawMessage
	// 预期结果：返回空
	got := unwrapJSONString(json.RawMessage{})
	if len(got) != 0 {
		t.Errorf("unwrapJSONString(empty) = %s, want empty", string(got))
	}
}

func TestUnwrapJSONString_Null_ShouldReturnNull(t *testing.T) {
	// 测试场景：JSON null 值应原样返回
	// 输入数据：null
	// 预期结果：返回 null
	raw := json.RawMessage(`null`)
	got := unwrapJSONString(raw)
	if string(got) != `null` {
		t.Errorf("unwrapJSONString(null) = %s, want null", string(got))
	}
}

func TestUnwrapJSONString_InvalidQuotedString_ShouldReturnAsIs(t *testing.T) {
	// 测试场景：以引号开头但无法解引的无效 JSON 字符串，原样返回
	// 输入数据：残缺的带引号字符串
	// 预期结果：原样返回（解引失败时回退）
	raw := json.RawMessage(`"invalid-json-content`)
	got := unwrapJSONString(raw)
	if string(got) != `"invalid-json-content` {
		t.Errorf("unwrapJSONString(invalid quoted) = %s, want original", string(got))
	}
}

// ==================== Public CLB Create Tests ====================

func TestCreate_OpenCLB_Success(t *testing.T) {
	mock := &mockHCMClient{createResp: "app-open-001"}
	p := newTestPlugin(mock)

	result, err := p.Create(context.Background(), validOpenConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if output.ApplicationID != "app-open-001" {
		t.Errorf("expected application_id=app-open-001, got %s", output.ApplicationID)
	}
	if output.Status.Phase != "pending" {
		t.Errorf("expected phase=pending, got %s", output.Status.Phase)
	}
}

func TestCreate_OpenCLB_MissingChargeType(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := validOpenConfig()
	delete(cfg, "internet_charge_type")

	_, err := p.Create(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected validation error for missing internet_charge_type on OPEN CLB")
	}
}

func TestCreate_OpenCLB_SubnetNotRequired(t *testing.T) {
	mock := &mockHCMClient{createResp: "app-open-002"}
	p := newTestPlugin(mock)

	cfg := validOpenConfig()

	_, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("OPEN CLB should not require cloud_subnet_id, got error: %v", err)
	}
}

func TestCreate_InternalCLB_MissingSubnet(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := validInternalConfig()
	delete(cfg, "cloud_subnet_id")

	_, err := p.Create(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected validation error for missing cloud_subnet_id on INTERNAL CLB")
	}
}

func TestValidateConfig_InvalidType(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := validInternalConfig()
	cfg["load_balancer_type"] = "INVALID"

	_, err := p.Create(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected validation error for invalid load_balancer_type")
	}
}

// ==================== Public CLB Get/Verify Tests ====================

func TestGet_OpenCLB_CompletedAndVerified(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "app-open-001",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`{"load_balancer_id":["lb-pub-xxx"]}`),
		},
		listLBResp: []hcm.LoadBalancerInfo{
			{
				ID:                  "00002000",
				CloudID:             "lb-pub-xxx",
				LBType:              "OPEN",
				PublicIPv4Addresses: []string{"203.0.113.1"},
			},
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"application_id":     "app-open-001",
		"application_status": "delivering",
		"bk_biz_id":          float64(1068),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := result.(*types.CLBOutput)
	if !output.Status.Ready {
		t.Error("expected status.ready=true for verified public CLB")
	}
	if output.PublicIPv4Address != "203.0.113.1" {
		t.Errorf("expected public_ipv4_address=203.0.113.1, got %s", output.PublicIPv4Address)
	}
	if output.HCMLBID != "00002000" {
		t.Errorf("expected hcm_lb_id=00002000, got %s", output.HCMLBID)
	}
}

func TestCreate_ValidationErrors(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})
	_, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(0), "region": "r", "name": "n",
		"cloud_vpc_id": "v", "cloud_subnet_id": "s",
	})
	if err == nil {
		t.Fatal("expected bk_biz_id validation error")
	}
}

func TestHealthCheck_MissingApplicationID(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})
	res, err := p.HealthCheck(context.Background(), map[string]interface{}{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Healthy {
		t.Fatal("expected unhealthy")
	}
}

func TestHealthCheck_GetApplicationError(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{getErr: fmt.Errorf("hcm down")})
	res, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"application_id": "a1", "application_status": "delivering",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Healthy || res.Status != "error" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestHealthCheck_InProgressFromHCM(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "a1",
			Status:         "delivering",
			DeliveryDetail: json.RawMessage(`{}`),
		},
	})
	res, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"application_id": "a1", "application_status": "delivering",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Healthy || res.Status != "unhealthy" {
		t.Fatalf("unexpected: %+v", res)
	}
}

func TestGet_Completed_InvalidDeliveryJSON(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "a1",
			Status:         "completed",
			DeliveryDetail: json.RawMessage(`not-json`),
		},
	})
	_, err := p.Get(context.Background(), map[string]interface{}{
		"application_id": "a1", "application_status": "delivering",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestGet_DeliverPartial_InvalidErrorJSON(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:             "a1",
			Status:         "deliver_partial",
			DeliveryDetail: json.RawMessage(`<<<`),
		},
	})
	_, err := p.Get(context.Background(), map[string]interface{}{
		"application_id": "a1", "application_status": "delivering",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

// ==================== EnrichConfig ====================

func TestCLBPlugin_EnrichConfig_Create_InjectsApplicant(t *testing.T) {
	p := New(nil, zap.NewNop()).(*clbPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "alice", config["applicant"])
}

func TestCLBPlugin_EnrichConfig_Update_NoOp(t *testing.T) {
	p := New(nil, zap.NewNop()).(*clbPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionUpdate, config, plugin.ActionContext{Operator: "alice"})

	_, ok := config["applicant"]
	assert.False(t, ok)
}
