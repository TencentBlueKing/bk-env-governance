// Package cloudresource provides package functionality.
package cloudresource

import (
	"context"
	"fmt"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockHCMClient struct {
	regions  []hcm.RegionInfo
	vpcs     []hcm.VpcInfo
	subnets  []hcm.SubnetInfo
	zones    []hcm.ZoneInfo
	accounts []hcm.AccountInfo
	err      error
}

var _ hcm.Client = (*mockHCMClient)(nil)

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(_ context.Context, _ *hcm.CreateCLBApplicationReq) (string, error) {
	return "", nil
}

func (m *mockHCMClient) GetApplication(_ context.Context, _ string) (*hcm.ApplicationDetail, error) {
	return nil, nil
}

func (m *mockHCMClient) BatchDeleteLoadBalancer(_ context.Context, _ int64, _ []string) error {
	return nil
}

func (m *mockHCMClient) ListBizLoadBalancers(_ context.Context, _ int64, _ []string) ([]hcm.LoadBalancerInfo, error) {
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

func (m *mockHCMClient) ListVpcs(_ context.Context, _ *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.vpcs, nil
}

func (m *mockHCMClient) ListRegions(_ context.Context, _ string) ([]hcm.RegionInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.regions, nil
}

func (m *mockHCMClient) ListSubnets(_ context.Context, _ *hcm.ListSubnetsReq) ([]hcm.SubnetInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.subnets, nil
}

func (m *mockHCMClient) ListAccounts(_ context.Context, _ *hcm.ListAccountsReq) ([]hcm.AccountInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.accounts, nil
}

func (m *mockHCMClient) ListZones(_ context.Context, _ string) ([]hcm.ZoneInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.zones, nil
}
func (m *mockHCMClient) CreateCVMApplyOrder(
	_ context.Context,
	_ string,
	_ *hcm.CreateCVMApplyOrderReq,
) (*hcm.CreateCVMApplyOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCVMRecycleOrder(
	_ context.Context,
	_ string,
	_ *hcm.CreateCVMRecycleOrderReq,
) (*hcm.CreateCVMRecycleOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizApplyOrders(
	_ context.Context,
	_ string,
	_ *hcm.ListBizApplyOrdersReq,
) ([]hcm.BizApplyOrderInfo, error) {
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

func TestListRegions_Success(t *testing.T) {
	mock := &mockHCMClient{
		regions: []hcm.RegionInfo{
			{RegionID: "ap-guangzhou", RegionName: "华南地区(广州)", Status: "AVAILABLE"},
			{RegionID: "ap-shenzhen", RegionName: "华南地区(深圳)", Status: "AVAILABLE"},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListRegionsRequest{}
	rsp := &pb.ListRegionsResponse{}

	err := h.ListRegions(context.Background(), req, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 2 {
		t.Errorf("expected total=2, got %d", rsp.Total)
	}
	if rsp.Regions[0].RegionId != "ap-guangzhou" {
		t.Errorf("expected region_id=ap-guangzhou, got %s", rsp.Regions[0].RegionId)
	}
	if rsp.Regions[1].RegionName != "华南地区(深圳)" {
		t.Errorf("expected region_name=华南地区(深圳), got %s", rsp.Regions[1].RegionName)
	}
}

func TestListRegions_HCMError(t *testing.T) {
	mock := &mockHCMClient{err: fmt.Errorf("connection refused")}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListRegionsRequest{}
	rsp := &pb.ListRegionsResponse{}

	err := h.ListRegions(context.Background(), req, rsp)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Fatal("expected gRPC status error")
	}
	if st.Code() != codes.Internal {
		t.Errorf("expected Internal, got %s", st.Code())
	}
}

func TestListRegions_Empty(t *testing.T) {
	mock := &mockHCMClient{regions: []hcm.RegionInfo{}}
	h := NewHandler(mock, zap.NewNop())

	rsp := &pb.ListRegionsResponse{}
	err := h.ListRegions(context.Background(), &pb.ListRegionsRequest{}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 0 {
		t.Errorf("expected total=0, got %d", rsp.Total)
	}
}

func mixedAccountsMock() *mockHCMClient {
	return &mockHCMClient{
		accounts: []hcm.AccountInfo{
			{ID: "0000002a", Vendor: "tcloud", Name: "tcloud-hcm", Type: "resource", BkBizID: 213},
			{ID: "0000002b", Vendor: "tcloud-ziyan", Name: "ziyan", Type: "resource", BkBizID: 213},
			// 非 resource 账号（无论 vendor 都过滤）
			{ID: "0000008e", Vendor: "tcloud", Name: "reg-213", Type: "registration", BkBizID: 213},
			{ID: "00000b03", Vendor: "aws", Name: "aws-acc", Type: "resource", BkBizID: 213},
			// biz 不匹配
			{ID: "00000cc0", Vendor: "tcloud", Name: "other-biz", Type: "resource", BkBizID: 999},
		},
	}
}

// 指定 vendor=tcloud 时，仅返回 resource + tcloud + biz 匹配的账号。
func TestListAccounts_FiltersByVendorWhenSpecified(t *testing.T) {
	h := NewHandler(mixedAccountsMock(), zap.NewNop())

	rsp := &pb.ListAccountsResponse{}
	err := h.ListAccounts(context.Background(), &pb.ListAccountsRequest{BkBizId: 213, Vendor: "tcloud"}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 1 {
		t.Fatalf("expected total=1, got %d", rsp.Total)
	}
	if rsp.Accounts[0].AccountId != "0000002a" {
		t.Errorf("expected account_id=0000002a, got %s", rsp.Accounts[0].AccountId)
	}
	if rsp.Accounts[0].Vendor != "tcloud" {
		t.Errorf("expected vendor=tcloud, got %s", rsp.Accounts[0].Vendor)
	}
}

// 不指定 vendor 时，返回所有 resource + biz 匹配的账号（不限 vendor）。
func TestListAccounts_NoVendorFilterReturnsAllResource(t *testing.T) {
	h := NewHandler(mixedAccountsMock(), zap.NewNop())

	rsp := &pb.ListAccountsResponse{}
	err := h.ListAccounts(context.Background(), &pb.ListAccountsRequest{BkBizId: 213}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// tcloud + tcloud-ziyan + aws（registration 与 biz999 被过滤）
	if rsp.Total != 3 {
		t.Fatalf("expected total=3, got %d", rsp.Total)
	}
}

// 共享账号（bk_biz_id=-1，不绑定具体业务）应被返回。
// HCM 已按 URL /bizs/{id}+IAM 做业务级过滤，返回的共享账号即当前业务可用，
// 后端不得按 bk_biz_id == 严格过滤将其误杀。
func TestListAccounts_IncludesSharedAccount(t *testing.T) {
	mock := &mockHCMClient{
		accounts: []hcm.AccountInfo{
			// 共享账号：bk_biz_id = -1
			{ID: "0000060u", Vendor: "tcloud-ziyan", Name: "ieg_ziyan", Type: "resource", BkBizID: -1},
			// 显式归属其它业务，应被排除
			{ID: "00000cc0", Vendor: "tcloud-ziyan", Name: "other-biz", Type: "resource", BkBizID: 999},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	rsp := &pb.ListAccountsResponse{}
	err := h.ListAccounts(
		context.Background(),
		&pb.ListAccountsRequest{BkBizId: 100148, Vendor: "tcloud-ziyan"},
		rsp,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 1 {
		t.Fatalf("expected total=1, got %d", rsp.Total)
	}
	if rsp.Accounts[0].AccountId != "0000060u" {
		t.Errorf("expected shared account 0000060u, got %s", rsp.Accounts[0].AccountId)
	}
}

// HCM 账号的 bk_biz_id 是「主属业务」，rel_usage_biz_id 才是「关联使用业务」。
// 业务 213 的资源账号 tcloud-hcm 其 bk_biz_id=2005000002、rel_usage_biz_id=213，
// 只按 bk_biz_id 过滤会把它误杀导致下拉为空，故两字段任一匹配即视为该业务可用。
func TestListAccounts_MatchesRelUsageBizID(t *testing.T) {
	mock := &mockHCMClient{
		accounts: []hcm.AccountInfo{
			{
				ID: "0000002a", Vendor: "tcloud", Name: "tcloud-hcm", Type: "resource",
				BkBizID: 2005000002, RelUsageBizID: 213,
			},
			// 两个业务字段都不匹配，应被排除
			{
				ID: "00000cc0", Vendor: "tcloud", Name: "other-biz", Type: "resource",
				BkBizID: 999, RelUsageBizID: 888,
			},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	rsp := &pb.ListAccountsResponse{}
	err := h.ListAccounts(context.Background(), &pb.ListAccountsRequest{BkBizId: 213, Vendor: "tcloud"}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 1 {
		t.Fatalf("expected total=1, got %d", rsp.Total)
	}
	if rsp.Accounts[0].AccountId != "0000002a" {
		t.Errorf("expected account 0000002a matched by rel_usage_biz_id, got %s", rsp.Accounts[0].AccountId)
	}
}

func TestListAccounts_MissingBkBizID(t *testing.T) {
	h := NewHandler(&mockHCMClient{}, zap.NewNop())
	err := h.ListAccounts(context.Background(), &pb.ListAccountsRequest{}, &pb.ListAccountsResponse{})
	if err == nil {
		t.Fatal("expected error for missing bk_biz_id")
	}
	if st, _ := status.FromError(err); st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", st.Code())
	}
}

func TestListAccounts_HCMError(t *testing.T) {
	mock := &mockHCMClient{err: fmt.Errorf("permission denied")}
	h := NewHandler(mock, zap.NewNop())
	err := h.ListAccounts(context.Background(), &pb.ListAccountsRequest{BkBizId: 213}, &pb.ListAccountsResponse{})
	if err == nil {
		t.Fatal("expected error")
	}
	if st, _ := status.FromError(err); st.Code() != codes.Internal {
		t.Errorf("expected Internal, got %s", st.Code())
	}
}

func TestListVpcs_Success(t *testing.T) {
	mock := &mockHCMClient{
		vpcs: []hcm.VpcInfo{
			{CloudID: "vpc-abc123", Name: "VPC-Test-01", Region: "ap-shenzhen"},
			{CloudID: "vpc-def456", Name: "VPC-Test-02", Region: "ap-shenzhen"},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListVpcsRequest{BkBizId: 213, Region: "ap-shenzhen"}
	rsp := &pb.ListVpcsResponse{}

	err := h.ListVpcs(context.Background(), req, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 2 {
		t.Errorf("expected total=2, got %d", rsp.Total)
	}
	if rsp.Vpcs[0].CloudId != "vpc-abc123" {
		t.Errorf("expected cloud_id=vpc-abc123, got %s", rsp.Vpcs[0].CloudId)
	}
	if rsp.Vpcs[1].Name != "VPC-Test-02" {
		t.Errorf("expected name=VPC-Test-02, got %s", rsp.Vpcs[1].Name)
	}
}

func TestListVpcs_MissingBkBizId(t *testing.T) {
	mock := &mockHCMClient{}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListVpcsRequest{Region: "ap-shenzhen"}
	rsp := &pb.ListVpcsResponse{}

	err := h.ListVpcs(context.Background(), req, rsp)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Fatal("expected gRPC status error")
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", st.Code())
	}
}

func TestListVpcs_HCMError(t *testing.T) {
	mock := &mockHCMClient{err: fmt.Errorf("connection timeout")}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListVpcsRequest{BkBizId: 213}
	rsp := &pb.ListVpcsResponse{}

	err := h.ListVpcs(context.Background(), req, rsp)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal {
		t.Errorf("expected Internal, got %s", st.Code())
	}
}

func TestListVpcs_Empty(t *testing.T) {
	mock := &mockHCMClient{vpcs: []hcm.VpcInfo{}}
	h := NewHandler(mock, zap.NewNop())

	rsp := &pb.ListVpcsResponse{}
	err := h.ListVpcs(context.Background(), &pb.ListVpcsRequest{BkBizId: 1}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 0 {
		t.Errorf("expected total=0, got %d", rsp.Total)
	}
}

func TestListSubnets_Success(t *testing.T) {
	memo := "test memo"
	mock := &mockHCMClient{
		subnets: []hcm.SubnetInfo{
			{
				CloudID:    "subnet-abc",
				Name:       "test-subnet",
				CloudVpcID: "vpc-xyz",
				Region:     "ap-shenzhen",
				Zone:       "ap-shenzhen-3",
				Ipv4Cidr:   []string{"10.0.0.0/24"},
				Memo:       &memo,
			},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListSubnetsRequest{BkBizId: 213, Region: "ap-shenzhen"}
	rsp := &pb.ListSubnetsResponse{}

	err := h.ListSubnets(context.Background(), req, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Total != 1 {
		t.Errorf("expected total=1, got %d", rsp.Total)
	}
	s := rsp.Subnets[0]
	if s.CloudId != "subnet-abc" {
		t.Errorf("expected cloud_id=subnet-abc, got %s", s.CloudId)
	}
	if s.Memo != "test memo" {
		t.Errorf("expected memo='test memo', got %s", s.Memo)
	}
	if len(s.Ipv4Cidr) != 1 || s.Ipv4Cidr[0] != "10.0.0.0/24" {
		t.Errorf("unexpected ipv4_cidr: %v", s.Ipv4Cidr)
	}
}

func TestListSubnets_MissingBkBizId(t *testing.T) {
	mock := &mockHCMClient{}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListSubnetsRequest{Region: "ap-shenzhen"}
	rsp := &pb.ListSubnetsResponse{}

	err := h.ListSubnets(context.Background(), req, rsp)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Fatal("expected gRPC status error")
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", st.Code())
	}
}

func TestListSubnets_HCMError(t *testing.T) {
	mock := &mockHCMClient{err: fmt.Errorf("timeout")}
	h := NewHandler(mock, zap.NewNop())

	req := &pb.ListSubnetsRequest{BkBizId: 213}
	rsp := &pb.ListSubnetsResponse{}

	err := h.ListSubnets(context.Background(), req, rsp)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal {
		t.Errorf("expected Internal, got %s", st.Code())
	}
}

func TestListSubnets_NilMemo(t *testing.T) {
	mock := &mockHCMClient{
		subnets: []hcm.SubnetInfo{
			{CloudID: "subnet-1", Name: "s1", Memo: nil},
		},
	}
	h := NewHandler(mock, zap.NewNop())

	rsp := &pb.ListSubnetsResponse{}
	err := h.ListSubnets(context.Background(), &pb.ListSubnetsRequest{BkBizId: 1}, rsp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp.Subnets[0].Memo != "" {
		t.Errorf("expected empty memo for nil, got %s", rsp.Subnets[0].Memo)
	}
}
