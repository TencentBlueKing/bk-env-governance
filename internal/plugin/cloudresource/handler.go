// Package cloudresource provides plugin resource handlers for cloud resources.
package cloudresource

import (
	"context"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
)

// Handler 实现 PluginResourceServiceHandler 接口
type Handler struct {
	hcmClient hcm.Client
	logger    *zap.Logger
}

// NewHandler 创建 PluginResourceService handler
func NewHandler(hcmClient hcm.Client, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{
		hcmClient: hcmClient,
		logger:    logger,
	}
}

// ListRegions 查询云区域列表
func (h *Handler) ListRegions(ctx context.Context, req *pb.ListRegionsRequest, rsp *pb.ListRegionsResponse) error {
	regions, err := h.hcmClient.ListRegions(ctx)
	if err != nil {
		h.logger.Error("failed to list regions", zap.Error(err))
		return status.Errorf(codes.Internal, "failed to list regions: %v", err)
	}

	rsp.Total = int32(len(regions))
	rsp.Regions = make([]*pb.CloudRegion, 0, len(regions))
	for _, r := range regions {
		rsp.Regions = append(rsp.Regions, &pb.CloudRegion{
			RegionId:   r.RegionID,
			RegionName: r.RegionName,
			Status:     r.Status,
		})
	}

	return nil
}

// ListVpcs 查询 VPC 列表
func (h *Handler) ListVpcs(ctx context.Context, req *pb.ListVpcsRequest, rsp *pb.ListVpcsResponse) error {
	if req.BkBizId == 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}

	listReq := &hcm.ListVpcsReq{
		BkBizID: req.BkBizId,
		Region:  req.Region,
	}

	vpcs, err := h.hcmClient.ListVpcs(ctx, listReq)
	if err != nil {
		h.logger.Error("failed to list vpcs", zap.Error(err))
		return status.Errorf(codes.Internal, "failed to list vpcs: %v", err)
	}

	rsp.Total = int32(len(vpcs))
	rsp.Vpcs = make([]*pb.CloudVpc, 0, len(vpcs))
	for _, v := range vpcs {
		rsp.Vpcs = append(rsp.Vpcs, &pb.CloudVpc{
			CloudId: v.CloudID,
			Name:    v.Name,
			Region:  v.Region,
		})
	}

	return nil
}

// ListSubnets 查询子网列表
func (h *Handler) ListSubnets(ctx context.Context, req *pb.ListSubnetsRequest, rsp *pb.ListSubnetsResponse) error {
	if req.BkBizId == 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}

	listReq := &hcm.ListSubnetsReq{
		BkBizID:    req.BkBizId,
		Region:     req.Region,
		CloudVpcID: req.CloudVpcId,
		Zone:       req.Zone,
	}

	subnets, err := h.hcmClient.ListSubnets(ctx, listReq)
	if err != nil {
		h.logger.Error("failed to list subnets", zap.Error(err))
		return status.Errorf(codes.Internal, "failed to list subnets: %v", err)
	}

	rsp.Total = int32(len(subnets))
	rsp.Subnets = make([]*pb.CloudSubnet, 0, len(subnets))
	for _, s := range subnets {
		subnet := &pb.CloudSubnet{
			CloudId:    s.CloudID,
			Name:       s.Name,
			CloudVpcId: s.CloudVpcID,
			Region:     s.Region,
			Zone:       s.Zone,
			Ipv4Cidr:   s.Ipv4Cidr,
		}
		if s.Memo != nil {
			subnet.Memo = *s.Memo
		}
		rsp.Subnets = append(rsp.Subnets, subnet)
	}

	return nil
}

// ListZones 查询指定区域的可用区列表（过滤 SOLD_OUT）
func (h *Handler) ListZones(ctx context.Context, req *pb.ListZonesRequest, rsp *pb.ListZonesResponse) error {
	if req.Region == "" {
		return status.Error(codes.InvalidArgument, "region is required")
	}

	zones, err := h.hcmClient.ListZones(ctx, req.Region)
	if err != nil {
		h.logger.Error("failed to list zones", zap.Error(err), zap.String("region", req.Region))
		return status.Errorf(codes.Internal, "failed to list zones: %v", err)
	}

	rsp.Zones = make([]*pb.CloudZone, 0, len(zones))
	for _, z := range zones {
		if z.State == "SOLD_OUT" {
			continue
		}
		rsp.Zones = append(rsp.Zones, &pb.CloudZone{
			Name:   z.Name,
			NameCn: z.NameCN,
			State:  z.State,
			Region: z.Region,
		})
	}
	rsp.Total = int32(len(rsp.Zones))

	return nil
}
