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

// ListRegions 查询云区域列表（支持按 vendor 过滤，默认使用配置 vendor）
func (h *Handler) ListRegions(ctx context.Context, req *pb.ListRegionsRequest, rsp *pb.ListRegionsResponse) error {
	regions, err := h.hcmClient.ListRegions(ctx, req.Vendor)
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

// ListAccounts 查询业务下可用云账号列表。
// 返回资源账号（type=resource）且归属当前业务（bk_biz_id 匹配）的账号；
// 若请求指定 vendor，则按 vendor 过滤（由调用方按组件类型决定，如 COS 传 tcloud）。
func (h *Handler) ListAccounts(ctx context.Context, req *pb.ListAccountsRequest, rsp *pb.ListAccountsResponse) error {
	if req.BkBizId == 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}

	accounts, err := h.hcmClient.ListAccounts(ctx, &hcm.ListAccountsReq{
		BkBizID:     req.BkBizId,
		AccountType: "resource",
	})
	if err != nil {
		h.logger.Error("failed to list accounts", zap.Error(err), zap.Int64("bk_biz_id", req.BkBizId))
		return status.Errorf(codes.Internal, "failed to list accounts: %v", err)
	}

	rsp.Accounts = make([]*pb.CloudAccount, 0, len(accounts))
	for _, a := range accounts {
		// 仅资源账号
		if a.Type != "resource" {
			continue
		}
		// HCM 已按 URL /bizs/{bk_biz_id} + IAM 做业务级过滤，返回的即当前业务可用账号。
		// 业务关联体现在两个字段上：bk_biz_id 是账号主属业务，rel_usage_biz_id 是关联使用业务
		// （例如业务 213 的资源账号 tcloud-hcm 其 bk_biz_id=2005000002、rel_usage_biz_id=213），
		// 因此任一匹配即视为可用；共享账号的 bk_biz_id 为 -1（不绑定业务）也必须接受。
		// 仅当两个业务字段都显式指向其它业务时才排除。
		if !accountBelongsToBiz(a, req.BkBizId) {
			continue
		}
		// 可选 vendor 过滤（由调用方指定）
		if req.Vendor != "" && a.Vendor != req.Vendor {
			continue
		}
		rsp.Accounts = append(rsp.Accounts, &pb.CloudAccount{
			AccountId: a.ID,
			Name:      a.Name,
			Vendor:    a.Vendor,
			Memo:      a.Memo,
		})
	}
	rsp.Total = int32(len(rsp.Accounts))

	return nil
}

// accountBelongsToBiz 判断账号是否属于目标业务：
// 主属业务（bk_biz_id）或关联使用业务（rel_usage_biz_id）任一匹配即算属于，
// 未绑定具体业务的共享账号（bk_biz_id <= 0 且无关联业务）同样视为可用。
func accountBelongsToBiz(account hcm.AccountInfo, bkBizID int64) bool {
	if account.BkBizID == bkBizID || account.RelUsageBizID == bkBizID {
		return true
	}
	return account.BkBizID <= 0 && account.RelUsageBizID <= 0
}
