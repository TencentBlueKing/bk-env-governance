package cvm

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"
	structpb "google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// mockHCMClient 完整实现 hcm.Client 接口。
type mockHCMClient struct {
	applyResp        *hcm.CreateCVMApplyOrderResp
	applyErr         error
	lastApplyBkBizID string
	lastApplyReq     *hcm.CreateCVMApplyOrderReq

	recycleResp        *hcm.CreateCVMRecycleOrderResp
	recycleErr         error
	lastRecycleBkBizID string
	lastRecycleReq     *hcm.CreateCVMRecycleOrderReq

	getResp *hcm.ApplicationDetail
	getErr  error

	listApplyOrdersResp []hcm.BizApplyOrderInfo
	listApplyOrdersErr  error
	lastListBkBizID     string
	lastListReq         *hcm.ListBizApplyOrdersReq

	listDeviceApplyResp []hcm.DeviceApplyInfo
	listDeviceApplyErr  error
	lastDeviceBkBizID   string
	lastDeviceOrderID   int

	getBizCvmResp        *hcm.CVMInfo
	getBizCvmErr         error
	lastGetBizCvmBkBizID int64
	lastGetBizCvmID      string

	listBizCvmsResp        []hcm.CVMInfo
	listBizCvmsErr         error
	lastListBizCvmsBkBizID int64
	lastListBizCvmsReq     *hcm.ListBizCvmsReq
	// seedCVMs 非 nil 时按请求条件从种子池过滤（批量导入场景需要按 cloud_id / IP 区分结果）；
	// 为 nil 时沿用 listBizCvmsResp 固定返回。
	seedCVMs        []hcm.CVMInfo
	listBizCvmsReqs []*hcm.ListBizCvmsReq

	batchDeleteErr      error
	listLBResp          []hcm.LoadBalancerInfo
	listLBErr           error
	listRegionsResp     []hcm.RegionInfo
	listRegionsErr      error
	listVpcsResp        []hcm.VpcInfo
	listVpcsErr         error
	listSubnetsResp     []hcm.SubnetInfo
	listSubnetsErr      error
	listZonesResp       []hcm.ZoneInfo
	listZonesErr        error
	createCOSBucketResp string
	createCOSBucketErr  error
	listCOSBucketsResp  []hcm.COSBucketInfo
	listCOSBucketsErr   error
	deleteCOSBucketErr  error
}

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(_ context.Context, _ *hcm.CreateCLBApplicationReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) CreateCVMApplyOrder(_ context.Context, bkBizID string, req *hcm.CreateCVMApplyOrderReq) (*hcm.CreateCVMApplyOrderResp, error) {
	m.lastApplyBkBizID = bkBizID
	m.lastApplyReq = req
	return m.applyResp, m.applyErr
}
func (m *mockHCMClient) CreateCVMRecycleOrder(_ context.Context, bkBizID string, req *hcm.CreateCVMRecycleOrderReq) (*hcm.CreateCVMRecycleOrderResp, error) {
	m.lastRecycleBkBizID = bkBizID
	m.lastRecycleReq = req
	return m.recycleResp, m.recycleErr
}
func (m *mockHCMClient) GetApplication(_ context.Context, _ string) (*hcm.ApplicationDetail, error) {
	return m.getResp, m.getErr
}
func (m *mockHCMClient) ListBizApplyOrders(_ context.Context, bkBizID string, req *hcm.ListBizApplyOrdersReq) ([]hcm.BizApplyOrderInfo, error) {
	m.lastListBkBizID = bkBizID
	m.lastListReq = req
	return m.listApplyOrdersResp, m.listApplyOrdersErr
}
func (m *mockHCMClient) ListDeviceApply(_ context.Context, bkBizID string, orderID int) ([]hcm.DeviceApplyInfo, error) {
	m.lastDeviceBkBizID = bkBizID
	m.lastDeviceOrderID = orderID
	return m.listDeviceApplyResp, m.listDeviceApplyErr
}
func (m *mockHCMClient) GetBizCvm(_ context.Context, bkBizID int64, cvmID string) (*hcm.CVMInfo, error) {
	m.lastGetBizCvmBkBizID = bkBizID
	m.lastGetBizCvmID = cvmID
	return m.getBizCvmResp, m.getBizCvmErr
}
func (m *mockHCMClient) ListBizCvms(_ context.Context, bkBizID int64, req *hcm.ListBizCvmsReq) ([]hcm.CVMInfo, error) {
	m.lastListBizCvmsBkBizID = bkBizID
	m.lastListBizCvmsReq = req
	m.listBizCvmsReqs = append(m.listBizCvmsReqs, req)
	if m.listBizCvmsErr != nil {
		return nil, m.listBizCvmsErr
	}
	if m.seedCVMs != nil {
		return filterSeedCVMs(m.seedCVMs, req), nil
	}
	return m.listBizCvmsResp, nil
}

// filterSeedCVMs 模拟 bk-hcm list_biz_cvm 的过滤语义：cloud_id 走 in，IP 走 json_contains。
func filterSeedCVMs(seed []hcm.CVMInfo, req *hcm.ListBizCvmsReq) []hcm.CVMInfo {
	matched := make([]hcm.CVMInfo, 0, len(seed))
	for _, cvm := range seed {
		if len(req.CloudIDs) > 0 && !slices.Contains(req.CloudIDs, cvm.CloudID) {
			continue
		}
		if req.IP != "" && !slices.Contains(cvm.PrivateIPv4Addresses, req.IP) {
			continue
		}
		matched = append(matched, cvm)
	}
	return matched
}
func (m *mockHCMClient) BatchDeleteLoadBalancer(_ context.Context, _ int64, _ []string) error {
	return m.batchDeleteErr
}
func (m *mockHCMClient) ListBizLoadBalancers(_ context.Context, _ int64, _ []string) ([]hcm.LoadBalancerInfo, error) {
	return m.listLBResp, m.listLBErr
}
func (m *mockHCMClient) ListRegions(_ context.Context, _ string) ([]hcm.RegionInfo, error) {
	return m.listRegionsResp, m.listRegionsErr
}
func (m *mockHCMClient) ListVpcs(_ context.Context, _ *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	return m.listVpcsResp, m.listVpcsErr
}
func (m *mockHCMClient) ListSubnets(_ context.Context, _ *hcm.ListSubnetsReq) ([]hcm.SubnetInfo, error) {
	return m.listSubnetsResp, m.listSubnetsErr
}
func (m *mockHCMClient) ListAccounts(_ context.Context, _ *hcm.ListAccountsReq) ([]hcm.AccountInfo, error) {
	return nil, nil
}

func (m *mockHCMClient) ListZones(_ context.Context, _ string) ([]hcm.ZoneInfo, error) {
	return m.listZonesResp, m.listZonesErr
}
func (m *mockHCMClient) CreateCOSBucket(_ context.Context, _ *hcm.CreateCOSBucketReq) (string, error) {
	return m.createCOSBucketResp, m.createCOSBucketErr
}
func (m *mockHCMClient) ListCOSBuckets(_ context.Context, _ *hcm.ListCOSBucketsReq) ([]hcm.COSBucketInfo, error) {
	return m.listCOSBucketsResp, m.listCOSBucketsErr
}
func (m *mockHCMClient) DeleteCOSBucket(_ context.Context, _ *hcm.DeleteCOSBucketReq) error {
	return m.deleteCOSBucketErr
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

func newTestPlugin(mock *mockHCMClient) *cvmPlugin {
	return &cvmPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeCVM, cvmTemplate()),
		hcmClient:  mock,
		logger:     zap.NewNop(),
	}
}

func TestTemplateVersionBumpedForSchemaChanges(t *testing.T) {
	tmpl := cvmTemplate()
	if tmpl.Version != "v1.3.1" {
		t.Fatalf("expected CVM template version v1.3.1 after layer declaration, got %s", tmpl.Version)
	}
	if tmpl.Layer != "resource" {
		t.Fatalf("expected CVM template layer resource, got %q", tmpl.Layer)
	}
}

func TestCVMInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := buildCVMInputSchema()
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

func validCreateConfig() map[string]any {
	return map[string]any{
		"bk_biz_id":     "213",
		"require_type":  7,
		"expect_time":   "2026-05-02 12:00:00",
		"replicas":      3,
		"region":        "ap-guangzhou",
		"image_id":      "img-prod",
		"charge_type":   "PREPAID",
		"charge_months": 6,
		"system_disk": map[string]any{
			"disk_type": "CLOUD_SSD",
			"disk_size": 200,
		},
		"data_disk": []any{
			map[string]any{"disk_type": "CLOUD_PREMIUM", "disk_size": 500},
		},
	}
}

func TestCreate_Success(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 12345},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	result, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Pending" {
		t.Errorf("expected ComponentPhase=Pending, got %s", resp.ComponentPhase)
	}

	// 验证 rawConfig 已写入 order_id
	if raw, ok := cfg["rawConfig"].(map[string]interface{}); ok {
		if raw["order_id"] != 12345 {
			t.Errorf("expected rawConfig.order_id=12345, got %v", raw["order_id"])
		}
	} else {
		t.Error("expected rawConfig in config")
	}
	if mock.lastApplyReq == nil {
		t.Fatal("expected HCM apply request to be sent")
	}
	if mock.lastApplyBkBizID != "213" {
		t.Errorf("expected bk_biz_id=213, got %s", mock.lastApplyBkBizID)
	}
	if mock.lastApplyReq.RequireType != 7 {
		t.Errorf("expected require_type=7, got %d", mock.lastApplyReq.RequireType)
	}
	if mock.lastApplyReq.ExpectTime != "2026-05-02 12:00:00" {
		t.Errorf("expected expect_time from config, got %s", mock.lastApplyReq.ExpectTime)
	}
	if mock.lastApplyReq.Remark != "" {
		t.Errorf("expected empty remark, got %s", mock.lastApplyReq.Remark)
	}
	suborder := mock.lastApplyReq.Suborders[0]
	if suborder.ResourceType != "QCLOUDCVM" {
		t.Errorf("expected resource_type=QCLOUDCVM, got %s", suborder.ResourceType)
	}
	if suborder.Replicas != 3 {
		t.Errorf("expected replicas=3, got %d", suborder.Replicas)
	}
	if suborder.AntiAffinityLevel != "ANTI_NONE" {
		t.Errorf("expected anti_affinity_level=ANTI_NONE, got %s", suborder.AntiAffinityLevel)
	}
	if suborder.Remark != "" {
		t.Errorf("expected empty suborder remark, got %s", suborder.Remark)
	}
	spec := suborder.Spec
	if spec.Region != "ap-guangzhou" {
		t.Errorf("expected region=ap-guangzhou, got %s", spec.Region)
	}
	if spec.ImageID != "img-prod" || spec.NetworkType != "TENTHOUSAND" {
		t.Errorf("expected image/network from config/default, got %s/%s", spec.ImageID, spec.NetworkType)
	}
	if spec.ChargeType != "PREPAID" || spec.ChargeMonths != 6 {
		t.Errorf("expected charge config from input, got %s/%d", spec.ChargeType, spec.ChargeMonths)
	}
	if spec.VPC != "" || spec.Subnet != "" {
		t.Errorf("expected empty vpc/subnet, got %s/%s", spec.VPC, spec.Subnet)
	}
	if len(spec.Zones) != 1 || spec.Zones[0] != "all" {
		t.Fatalf("expected zones default all, got %#v", spec.Zones)
	}
	if spec.ResAssign != 1 {
		t.Fatalf("expected res_assign default to 1, got %d", spec.ResAssign)
	}
	if spec.SystemDisk.DiskType != "CLOUD_SSD" || spec.SystemDisk.DiskSize != 200 || spec.SystemDisk.DiskNum != 1 {
		t.Errorf("expected system disk with default disk_num from input, got %#v", spec.SystemDisk)
	}
	if len(spec.DataDisk) != 1 || spec.DataDisk[0].DiskSize != 500 {
		t.Fatalf("expected data disk from input, got %#v", spec.DataDisk)
	}
	if spec.DataDisk[0].DiskNum != 1 {
		t.Fatalf("expected data disk disk_num to default to 1, got %#v", spec.DataDisk[0])
	}
}

func TestBuildCreateRequest_NormalizesDatePickerTime(t *testing.T) {
	deliveryTime := time.Date(2026, 5, 2, 12, 30, 45, 0, time.Local)
	cfg := validCreateConfig()
	cfg["expect_time"] = deliveryTime

	req, err := buildCreateRequest(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.ExpectTime != "2026-05-02 12:30:45" {
		t.Fatalf("expected formatted expect_time, got %s", req.ExpectTime)
	}
}

func TestBuildCreateRequest_NormalizesRFC3339ExpectTimeToLocalTime(t *testing.T) {
	deliveryTime := time.Date(2026, 5, 2, 12, 30, 45, 0, time.Local)
	cfg := validCreateConfig()
	cfg["expect_time"] = deliveryTime.UTC().Format(time.RFC3339)

	req, err := buildCreateRequest(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.ExpectTime != "2026-05-02 12:30:45" {
		t.Fatalf("expected local formatted expect_time, got %s", req.ExpectTime)
	}
}

func TestBuildCreateRequest_PostpaidOmitsChargeMonths(t *testing.T) {
	cfg := validCreateConfig()
	cfg["charge_type"] = "POSTPAID_BY_HOUR"
	cfg["charge_months"] = 6

	req, err := buildCreateRequest(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	spec := req.Suborders[0].Spec
	if spec.ChargeMonths != 0 {
		t.Fatalf("expected postpaid charge_months to be omitted, got %d", spec.ChargeMonths)
	}
}

// ==================== Task 3.3: Get action tests ====================

func TestGet_Pending(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "UNCOMMIT"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "pending",
		"bk_biz_id":    "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Pending" {
		t.Errorf("expected ComponentPhase=Pending, got %s", resp.ComponentPhase)
	}
	if mock.lastListBkBizID != "213" {
		t.Fatalf("expected ListBizApplyOrders bk_biz_id=213, got %s", mock.lastListBkBizID)
	}
	if mock.lastListReq == nil || len(mock.lastListReq.OrderIDs) != 1 || mock.lastListReq.OrderIDs[0] != 12345 {
		t.Fatalf("expected ListBizApplyOrders order_id=12345, got %#v", mock.lastListReq)
	}
}

func TestCreate_UsesBkBizIDFromConfigWhenRawConfigMissing(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 12345},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	cfg["rawConfig"] = map[string]any{}
	_, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.lastApplyBkBizID != "213" {
		t.Fatalf("expected bk_biz_id from config, got %s", mock.lastApplyBkBizID)
	}
}

func TestCreate_ReusesExistingRunningApplyOrder(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 99999},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	cfg["rawConfig"] = map[string]any{
		"order_id":     12345,
		"order_status": "RUNNING",
		"bk_biz_id":    "213",
	}
	result, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if !resp.Success || resp.ComponentPhase != "Pending" {
		t.Fatalf("expected reused order to remain pending, got success=%v phase=%s", resp.Success, resp.ComponentPhase)
	}
	if mock.lastApplyReq != nil {
		t.Fatal("expected existing RUNNING order not to create another HCM apply order")
	}
}

func TestCreate_ReusesExistingApplyOrderRegardlessOfStatus(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 99999},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	cfg["rawConfig"] = map[string]any{
		"order_id":     12345,
		"order_status": "SUSPEND",
		"bk_biz_id":    "213",
	}
	result, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if !resp.Success || resp.ComponentPhase != "Pending" {
		t.Fatalf("expected reused order to remain pending for retry polling, got success=%v phase=%s", resp.Success, resp.ComponentPhase)
	}
	if mock.lastApplyReq != nil {
		t.Fatal("expected existing order not to create another HCM apply order regardless of order_status")
	}
}

func TestCreate_UsesNumericBkBizIDFromConfig(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 12345},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	cfg["bk_biz_id"] = float64(213)
	cfg["rawConfig"] = map[string]any{}
	_, err := p.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.lastApplyBkBizID != "213" {
		t.Fatalf("expected numeric bk_biz_id from config, got %s", mock.lastApplyBkBizID)
	}
}

func TestCreate_MissingBkBizID(t *testing.T) {
	mock := &mockHCMClient{
		applyResp: &hcm.CreateCVMApplyOrderResp{
			Code: 0,
			Data: &hcm.CreateCVMApplyOrderRespData{OrderID: 12345},
		},
	}
	p := newTestPlugin(mock)

	cfg := validCreateConfig()
	delete(cfg, "bk_biz_id")
	_, err := p.Create(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error for missing bk_biz_id")
	}
	if mock.lastApplyReq != nil {
		t.Fatal("expected missing bk_biz_id to fail before HCM request")
	}
}

func TestGet_Completed(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{
			OrderID: 12345,
			Stage:   "DONE",
			Status:  "DONE",
		}},
		listDeviceApplyResp: []hcm.DeviceApplyInfo{
			{OrderID: 12345, AssetID: "asset-001", IP: "198.51.100.20", ResourceType: "QCLOUDCVM"},
			{OrderID: 12345, AssetID: "asset-002", IP: "198.51.100.21", ResourceType: "QCLOUDCVM"},
		},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "completed",
		"bk_biz_id":    "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if !resp.ComponentReady {
		t.Error("expected ComponentReady=true")
	}
	if resp.ComponentPhase != "Running" {
		t.Errorf("expected ComponentPhase=Running, got %s", resp.ComponentPhase)
	}
	if mock.lastDeviceBkBizID != "213" || mock.lastDeviceOrderID != 12345 {
		t.Fatalf("expected ListDeviceApply called with bk_biz_id=213 order_id=12345, got %s %d", mock.lastDeviceBkBizID, mock.lastDeviceOrderID)
	}
	if resp.Output == nil {
		t.Fatal("expected Output not nil")
	}
	outputStruct, ok := resp.Output.(*structpb.Struct)
	if !ok {
		t.Fatal("expected Output to be *structpb.Struct")
	}
	fields := outputStruct.GetFields()
	if _, ok := fields["asset_ids"]; !ok {
		t.Error("expected output to contain asset_ids")
	}
	if _, ok := fields["ips"]; !ok {
		t.Error("expected output to contain ips")
	}
	assetIDs := fields["asset_ids"].GetListValue().GetValues()
	if len(assetIDs) != 2 || assetIDs[0].GetStringValue() != "asset-001" || assetIDs[1].GetStringValue() != "asset-002" {
		t.Fatalf("expected asset_ids from list_device_apply, got %#v", assetIDs)
	}
	ips := fields["ips"].GetListValue().GetValues()
	if len(ips) != 2 || ips[0].GetStringValue() != "198.51.100.20" || ips[1].GetStringValue() != "198.51.100.21" {
		t.Fatalf("expected ips from list_device_apply, got %#v", ips)
	}
}

func TestGet_CompletedWithDeliveryDetailArray(t *testing.T) {
	assetIDs, ips := parseDeliveryDetail(json.RawMessage(`[{"asset_id":"asset-001","private_ip":"10.0.0.1"},{"asset_id":"asset-002","ip":"10.0.0.2"}]`))
	if len(assetIDs) != 2 || assetIDs[0] != "asset-001" {
		t.Fatalf("expected asset_ids from delivery_detail array, got %#v", assetIDs)
	}
	if len(ips) != 2 || ips[0] != "10.0.0.1" {
		t.Fatalf("expected ips from delivery_detail array, got %#v", ips)
	}
}

func TestGet_CompletedByStatus(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "", Status: "DONE"}},
		listDeviceApplyResp: []hcm.DeviceApplyInfo{{OrderID: 12345, AssetID: "asset-001", IP: "198.51.100.20"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":  float64(12345),
		"bk_biz_id": "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if !resp.ComponentReady || resp.ComponentPhase != "Running" {
		t.Fatalf("expected status DONE to mark component running, got ready=%v phase=%s", resp.ComponentReady, resp.ComponentPhase)
	}
	if mock.lastDeviceOrderID != 12345 {
		t.Fatalf("expected status DONE to query ListDeviceApply, got order_id=%d", mock.lastDeviceOrderID)
	}
}

func TestGet_Delivering_ShouldReturnCreating(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "RUNNING"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "pending",
		"bk_biz_id":    "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.ComponentPhase != "Creating" {
		t.Fatalf("expected ComponentPhase=Creating, got %s", resp.ComponentPhase)
	}
}

func TestGet_CompletedShouldDedupeDeliveredAssets(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "DONE"}},
		listDeviceApplyResp: []hcm.DeviceApplyInfo{{OrderID: 12345, AssetID: "asset-002", IP: "10.0.0.2"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"rawConfig": map[string]any{
			"order_id":  12345,
			"bk_biz_id": "213",
			"asset_ids": []any{"asset-001"},
			"ips":       []any{"10.0.0.1"},
		},
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	output := resp.Output.(*structpb.Struct)
	assetIDs := output.GetFields()["asset_ids"].GetListValue().GetValues()
	if len(assetIDs) != 2 {
		t.Fatalf("expected deduped asset_ids, got %d: %#v", len(assetIDs), assetIDs)
	}
}

func TestGet_DeliverError_ShouldFail(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "SUSPEND", Status: "Paused"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "delivering",
		"bk_biz_id":    "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.Success {
		t.Fatal("expected Success=false for deliver_error")
	}
	if resp.ComponentPhase != "Failed" {
		t.Fatalf("expected ComponentPhase=Failed, got %s", resp.ComponentPhase)
	}
	output := resp.Output.(*structpb.Struct)
	if got := output.GetFields()["status"].GetStructValue().GetFields()["message"].GetStringValue(); got != "备货异常" {
		t.Fatalf("expected suspend message=备货异常, got %s", got)
	}
}

func TestGet_Terminate_ShouldFail(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "TERMINATE", Status: "Terminated"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "RUNNING",
		"bk_biz_id":    "213",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.Success {
		t.Fatal("expected Success=false for TERMINATE")
	}
	if resp.ComponentPhase != "Failed" {
		t.Fatalf("expected ComponentPhase=Failed, got %s", resp.ComponentPhase)
	}
	output := resp.Output.(*structpb.Struct)
	if got := output.GetFields()["status"].GetStructValue().GetFields()["message"].GetStringValue(); got != "已终止" {
		t.Fatalf("expected terminate message=已终止, got %s", got)
	}
}

func TestGet_NestedRawConfigDoesNotDuplicateAssets(t *testing.T) {
	mock := &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "DONE"}},
		listDeviceApplyResp: []hcm.DeviceApplyInfo{{OrderID: 12345, AssetID: "asset-002", IP: "10.0.0.2"}},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"rawConfig": map[string]any{
			"order_id":     12345,
			"order_status": "delivering",
			"bk_biz_id":    "213",
			"asset_ids":    []any{"asset-001"},
			"ips":          []any{"10.0.0.1"},
		},
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	output := resp.Output.(*structpb.Struct)
	assetIDs := output.GetFields()["asset_ids"].GetListValue().GetValues()
	if len(assetIDs) != 2 {
		t.Fatalf("expected two unique asset_ids, got %d: %#v", len(assetIDs), assetIDs)
	}
}

func TestGet_RecyclePending(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:     "999",
			Status: "pending",
		},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":         float64(12345),
		"order_status":     "completed",
		"recycle_order_id": float64(999),
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Deleting" {
		t.Errorf("expected ComponentPhase=Deleting, got %s", resp.ComponentPhase)
	}
}

func TestGet_RecycleCompleted(t *testing.T) {
	mock := &mockHCMClient{
		getResp: &hcm.ApplicationDetail{
			ID:     "999",
			Status: "completed",
		},
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":             float64(12345),
		"order_status":         "completed",
		"recycle_order_id":     float64(999),
		"recycle_order_status": "completed",
	}
	result, err := p.Get(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Deleted" {
		t.Errorf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
}

func TestGet_Error(t *testing.T) {
	mock := &mockHCMClient{
		getErr: fmt.Errorf("application not found"),
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id": float64(12345),
	}
	_, err := p.Get(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ==================== Task 3.4: Delete action tests ====================

func TestDelete_Success(t *testing.T) {
	mock := &mockHCMClient{
		recycleErr: fmt.Errorf("hcm recycle should not be called"),
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "completed",
		"bk_biz_id":    "213",
		"asset_ids":    []any{"asset-001", "asset-002"},
		"ips":          []any{"10.0.0.1", "10.0.0.2"},
	}
	result, err := p.Delete(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Deleted" {
		t.Errorf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
	if mock.lastRecycleReq != nil {
		t.Fatal("expected delete not to create HCM recycle request")
	}
	if raw, ok := cfg["rawConfig"].(map[string]interface{}); ok {
		if _, ok := raw["recycle_order_id"]; ok {
			t.Fatalf("expected rawConfig not to contain recycle_order_id, got %v", raw["recycle_order_id"])
		}
	}
}

func TestDelete_NoAssetIDs(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "completed",
	}
	result, err := p.Delete(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.ComponentPhase != "Deleted" {
		t.Errorf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
	if mock.lastRecycleReq != nil {
		t.Fatal("expected delete without asset_ids not to create HCM recycle request")
	}
}

func TestDelete_IgnoresRecycleOrderError(t *testing.T) {
	mock := &mockHCMClient{
		recycleErr: fmt.Errorf("hcm recycle should not be called"),
	}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":     float64(12345),
		"order_status": "completed",
		"bk_biz_id":    "213",
		"asset_ids":    []any{"asset-001"},
	}
	result, err := p.Delete(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.ComponentPhase != "Deleted" {
		t.Errorf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
	if mock.lastRecycleReq != nil {
		t.Fatal("expected delete not to create HCM recycle request")
	}
}

func TestSchema_RemovesResourceModeDeviceGroupAndModelType(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}

	for _, field := range []string{"resource_mode", "device_group", "model_type"} {
		if _, ok := properties[field]; ok {
			t.Fatalf("expected schema not to contain %s", field)
		}
	}

	required, ok := schema["required"].([]string)
	if !ok {
		t.Fatal("expected schema required fields")
	}
	for _, field := range required {
		if field == "resource_mode" || field == "device_group" || field == "model_type" {
			t.Fatalf("expected %s not to be required", field)
		}
	}
}

func TestSchema_RemovesHiddenHCMFields(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}

	for _, field := range []string{"vpc", "subnet", "remark", "anti_affinity_level", "zones", "network_type"} {
		if _, ok := properties[field]; ok {
			t.Fatalf("expected schema not to contain %s", field)
		}
	}
}

func TestSchema_DefinesDefaultsAndOrder(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}

	expectedOrder := []string{
		"bk_biz_id",
		"require_type",
		"expect_time",
		"replicas",
		"region",
		"device_type",
		"image_id",
		"charge_type",
		"charge_months",
		"system_disk",
		"data_disk",
	}
	order, ok := schema["ui:order"].([]string)
	if !ok {
		t.Fatal("expected root schema to define ui:order")
	}
	if len(order) != len(expectedOrder) {
		t.Fatalf("expected ui:order length %d, got %d", len(expectedOrder), len(order))
	}
	for index, field := range expectedOrder {
		if order[index] != field {
			t.Fatalf("expected ui:order[%d]=%s, got %s", index, field, order[index])
		}
		prop, ok := properties[field].(map[string]interface{})
		if !ok {
			t.Fatalf("expected schema to contain %s", field)
		}
		if field == "bk_biz_id" {
			continue
		}
		if _, ok := prop["default"]; !ok {
			t.Fatalf("expected %s to define default", field)
		}
	}

	chargeMonths, ok := properties["charge_months"].(map[string]interface{})
	if !ok {
		t.Fatal("expected charge_months schema to be object")
	}
	if _, ok := chargeMonths["ui:reactions"]; !ok {
		t.Fatal("expected charge_months to define ui:reactions")
	}
}

func TestSchema_ExpectTimeUsesStringType(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}
	expectTime, ok := properties["expect_time"].(map[string]interface{})
	if !ok {
		t.Fatal("expected expect_time schema to be object")
	}
	if expectTime["type"] != "string" {
		t.Fatalf("expected expect_time type=string, got %#v", expectTime["type"])
	}
	uiComponent, ok := expectTime["ui:component"].(map[string]interface{})
	if !ok {
		t.Fatal("expected expect_time to define ui:component")
	}
	if uiComponent["name"] != "dateTimeStringPicker" {
		t.Fatalf("expected expect_time to use dateTimeStringPicker, got %#v", uiComponent["name"])
	}
}

func TestSchema_SystemDiskUsesGroupedObjectAndOmitsDiskNum(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}
	systemDisk, ok := properties["system_disk"].(map[string]interface{})
	if !ok {
		t.Fatal("expected system_disk schema to be object")
	}
	diskProperties, ok := systemDisk["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected system_disk properties")
	}
	if _, ok := diskProperties["disk_num"]; ok {
		t.Fatal("expected system_disk not to contain disk_num")
	}
	if _, ok := systemDisk["ui:component"].(map[string]interface{}); ok {
		t.Fatal("expected system_disk to use object rendering without ui:component override")
	}
	uiGroup, ok := systemDisk["ui:group"].(map[string]interface{})
	if !ok {
		t.Fatal("expected system_disk to define ui:group for standalone object rendering")
	}
	if uiGroup["showTitle"] != true {
		t.Fatalf("expected system_disk ui:group.showTitle=true, got %#v", uiGroup["showTitle"])
	}
	if _, ok := uiGroup["type"]; ok {
		t.Fatalf("expected system_disk not to use card group type, got %#v", uiGroup["type"])
	}
	groupLayout, ok := uiGroup["layout"].(map[string]interface{})
	if !ok {
		t.Fatal("expected system_disk ui:group.layout for compact object rendering")
	}
	groupContainer, ok := groupLayout["container"].(map[string]interface{})
	if !ok {
		t.Fatal("expected system_disk ui:group.layout.container")
	}
	if groupContainer["gridTemplateColumns"] != "1fr 1fr" {
		t.Fatalf("expected system_disk two-column layout, got %#v", groupContainer["gridTemplateColumns"])
	}
	for _, field := range []string{"disk_type", "disk_size"} {
		prop, ok := diskProperties[field].(map[string]interface{})
		if !ok {
			t.Fatalf("expected system_disk.%s schema", field)
		}
		uiProps, ok := prop["ui:props"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected system_disk.%s ui:props", field)
		}
		if uiProps["showTitle"] != false {
			t.Fatalf("expected system_disk.%s to hide child title, got %#v", field, uiProps["showTitle"])
		}
	}
	order, ok := systemDisk["ui:order"].([]string)
	if !ok {
		t.Fatal("expected system_disk to define ui:order")
	}
	if len(order) != 2 || order[0] != "disk_type" || order[1] != "disk_size" {
		t.Fatalf("expected system_disk ui:order=[disk_type disk_size], got %#v", order)
	}
}

func TestSchema_DataDiskOmitsDiskNum(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}
	dataDisk, ok := properties["data_disk"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data_disk schema to be object")
	}
	itemSchema, ok := dataDisk["items"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data_disk items schema")
	}
	diskProperties, ok := itemSchema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data_disk item properties")
	}
	if _, ok := diskProperties["disk_num"]; ok {
		t.Fatal("expected data_disk not to contain disk_num")
	}
	required, ok := itemSchema["required"].([]string)
	if !ok {
		t.Fatal("expected data_disk item required fields")
	}
	for _, field := range required {
		if field == "disk_num" {
			t.Fatal("expected data_disk not to require disk_num")
		}
	}
	order, ok := itemSchema["ui:order"].([]string)
	if !ok {
		t.Fatal("expected data_disk item to define ui:order")
	}
	if len(order) != 2 || order[0] != "disk_type" || order[1] != "disk_size" {
		t.Fatalf("expected data_disk item ui:order=[disk_type disk_size], got %#v", order)
	}
}

func TestSchema_ChargeMonthsVisibleOnlyForPrepaid(t *testing.T) {
	schema := buildInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("expected schema properties")
	}
	chargeMonths, ok := properties["charge_months"].(map[string]interface{})
	if !ok {
		t.Fatal("expected charge_months schema to be object")
	}
	reactions, ok := chargeMonths["ui:reactions"].([]map[string]interface{})
	if !ok || len(reactions) == 0 {
		t.Fatal("expected charge_months to define ui:reactions")
	}
	var sourceReaction map[string]interface{}
	var initReaction map[string]interface{}
	for _, reaction := range reactions {
		if reaction["source"] == "charge_type" {
			sourceReaction = reaction
		}
		if reaction["lifetime"] == "init" {
			initReaction = reaction
		}
	}
	if sourceReaction == nil {
		t.Fatal("expected charge_months reaction source=charge_type")
	}
	if sourceReaction["if"] != "{{ $dep[0].value === 'PREPAID' }}" {
		t.Fatalf("expected charge_months reaction to depend on charge_type value, got %#v", sourceReaction["if"])
	}
	thenState, ok := sourceReaction["then"].(map[string]interface{})["state"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected charge_months reaction then.state, got %#v", sourceReaction["then"])
	}
	if thenState["visible"] != true {
		t.Fatalf("expected charge_months to be visible for PREPAID, got %#v", thenState["visible"])
	}
	elseState, ok := sourceReaction["else"].(map[string]interface{})["state"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected charge_months reaction else.state, got %#v", sourceReaction["else"])
	}
	if elseState["visible"] != false {
		t.Fatalf("expected charge_months to be hidden for postpaid, got %#v", elseState["visible"])
	}
	if initReaction == nil {
		t.Fatal("expected charge_months to define lifetime init reaction for default visibility")
	}
	if initReaction["if"] != "{{ $rootData.charge_type === 'PREPAID' }}" {
		t.Fatalf("expected charge_months init reaction to read root charge_type, got %#v", initReaction["if"])
	}
}

func TestSchema_DefinesActionOutputSchema(t *testing.T) {
	for _, action := range []*plugin.ActionDefinitionV2{
		cvmCreateAction(),
		cvmGetAction(),
		cvmDeleteAction(),
	} {
		if action.OutputSchema == nil {
			t.Fatalf("expected %s action to define output schema", action.Action)
		}
		properties, ok := action.OutputSchema["properties"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected %s output schema properties", action.Action)
		}
		for _, field := range []string{"order_id", "order_status", "asset_ids", "ips", "recycle_order_status", "status"} {
			if _, ok := properties[field]; !ok {
				t.Fatalf("expected %s output schema to contain %s", action.Action, field)
			}
		}
		if _, ok := action.OutputSchema["required"]; ok {
			t.Fatalf("expected %s output schema not to define required fields", action.Action)
		}
	}
}

func TestDelete_IdempotentWithNestedRawConfig(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"rawConfig": map[string]any{
			"order_id":             12345,
			"order_status":         "completed",
			"asset_ids":            []any{"asset-001"},
			"recycle_order_id":     999,
			"recycle_order_status": "pending",
		},
	}
	result, err := p.Delete(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp := result.(*plugin.ExecuteComponentResponse)
	if resp.ComponentPhase != "Deleted" {
		t.Fatalf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
	if mock.lastRecycleReq != nil {
		t.Fatal("expected nested rawConfig delete not to create recycle order")
	}
}

func TestDelete_Idempotent(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := map[string]any{
		"order_id":             float64(12345),
		"order_status":         "completed",
		"recycle_order_id":     float64(999),
		"recycle_order_status": "pending",
	}
	result, err := p.Delete(context.Background(), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	resp, ok := result.(*plugin.ExecuteComponentResponse)
	if !ok {
		t.Fatal("expected *ExecuteComponentResponse")
	}
	if !resp.Success {
		t.Error("expected Success=true")
	}
	if resp.ComponentReady {
		t.Error("expected ComponentReady=false")
	}
	if resp.ComponentPhase != "Deleted" {
		t.Errorf("expected ComponentPhase=Deleted, got %s", resp.ComponentPhase)
	}
	if mock.lastRecycleReq != nil {
		t.Fatal("expected delete not to create recycle order")
	}
}
