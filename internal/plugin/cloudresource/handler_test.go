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
	regions []hcm.RegionInfo
	vpcs    []hcm.VpcInfo
	subnets []hcm.SubnetInfo
	zones   []hcm.ZoneInfo
	err     error
}

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(
	_ context.Context,
	_ *hcm.CreateCLBApplicationReq,
) (string, error) {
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

func (m *mockHCMClient) ListVpcs(_ context.Context, _ *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.vpcs, nil
}

func (m *mockHCMClient) ListRegions(_ context.Context) ([]hcm.RegionInfo, error) {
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
				Ipv4Cidr:   []string{"127.0.0.0/24"},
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
	if len(s.Ipv4Cidr) != 1 || s.Ipv4Cidr[0] != "127.0.0.0/24" {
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
