// Package resource 提供 PluginResourceService 的组合 handler，
// 将 HCM 云资源查询（cloudresource）与 CMDB/静态数据查询（cmdb）两个独立子 handler 组合为一个
// 满足 pb.PluginResourceServiceHandler 接口的注册实体。
// Package resource provides plugin resource handlers.
package resource

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	pluginbksops "github.com/Tencent/bk-env-governance/internal/plugin/bksops"
	"github.com/Tencent/bk-env-governance/internal/plugin/cloudresource"
	plugincmdb "github.com/Tencent/bk-env-governance/internal/plugin/cmdb"
	"github.com/Tencent/bk-env-governance/internal/plugin/tcaplusschema"
	"github.com/Tencent/bk-env-governance/internal/plugin/tcapluszone"
)

// Handler 组合 HCM 云资源 handler 与 CMDB handler，实现完整的 PluginResourceServiceHandler 接口。
type Handler struct {
	hcm         *cloudresource.Handler
	cmdb        *plugincmdb.Handler
	tcaplus     *tcaplusschema.Handler
	tcaplusZone *tcapluszone.Handler
	bksops      *pluginbksops.Handler
}

// NewHandler 创建组合 handler。
func NewHandler(
	hcm *cloudresource.Handler,
	cmdb *plugincmdb.Handler,
	tcaplus ...*tcaplusschema.Handler,
) *Handler {
	handler := &Handler{hcm: hcm, cmdb: cmdb}
	if len(tcaplus) > 0 {
		handler.tcaplus = tcaplus[0]
	}
	return handler
}

// WithTcaplusZoneHandler 注入 tcapluszone.Handler，用于 OMS Set 查询。
func (h *Handler) WithTcaplusZoneHandler(z *tcapluszone.Handler) *Handler {
	h.tcaplusZone = z
	return h
}

// WithBKSopsHandler 注入 bksops.Handler，用于标准运维模板/常量查询。
func (h *Handler) WithBKSopsHandler(b *pluginbksops.Handler) *Handler {
	h.bksops = b
	return h
}

// --- HCM 云资源方法 ---

// ListRegions lists regions.
func (h *Handler) ListRegions(
	ctx context.Context,
	req *pb.ListRegionsRequest,
	rsp *pb.ListRegionsResponse,
) error {
	return h.hcm.ListRegions(ctx, req, rsp)
}

// ListVpcs lists VPCs.
func (h *Handler) ListVpcs(
	ctx context.Context,
	req *pb.ListVpcsRequest,
	rsp *pb.ListVpcsResponse,
) error {
	return h.hcm.ListVpcs(ctx, req, rsp)
}

// ListSubnets lists subnets.
func (h *Handler) ListSubnets(
	ctx context.Context,
	req *pb.ListSubnetsRequest,
	rsp *pb.ListSubnetsResponse,
) error {
	return h.hcm.ListSubnets(ctx, req, rsp)
}

// ListZones lists zones.
func (h *Handler) ListZones(
	ctx context.Context,
	req *pb.ListZonesRequest,
	rsp *pb.ListZonesResponse,
) error {
	return h.hcm.ListZones(ctx, req, rsp)
}

// ListAccounts lists available cloud accounts for a business.
func (h *Handler) ListAccounts(
	ctx context.Context,
	req *pb.ListAccountsRequest,
	rsp *pb.ListAccountsResponse,
) error {
	return h.hcm.ListAccounts(ctx, req, rsp)
}

// --- CMDB 方法 ---

// ListBusinessGroups lists business groups.
func (h *Handler) ListBusinessGroups(
	ctx context.Context,
	req *pb.ListBusinessGroupsRequest,
	rsp *pb.ListBusinessGroupsResponse,
) error {
	return h.cmdb.ListBusinessGroups(ctx, req, rsp)
}

// SearchBusinessDepartments searches business departments.
func (h *Handler) SearchBusinessDepartments(
	ctx context.Context,
	req *pb.SearchBusinessDepartmentsRequest,
	rsp *pb.SearchBusinessDepartmentsResponse,
) error {
	return h.cmdb.SearchBusinessDepartments(ctx, req, rsp)
}

// SearchOperationProducts searches operation products.
func (h *Handler) SearchOperationProducts(
	ctx context.Context,
	req *pb.SearchOperationProductsRequest,
	rsp *pb.SearchOperationProductsResponse,
) error {
	return h.cmdb.SearchOperationProducts(ctx, req, rsp)
}

// SearchBusinessLevel1 searches first-level businesses.
func (h *Handler) SearchBusinessLevel1(
	ctx context.Context,
	req *pb.SearchBusinessLevel1Request,
	rsp *pb.SearchBusinessLevel1Response,
) error {
	return h.cmdb.SearchBusinessLevel1(ctx, req, rsp)
}

// SearchBusinessLevel2 searches second-level businesses.
func (h *Handler) SearchBusinessLevel2(
	ctx context.Context,
	req *pb.SearchBusinessLevel2Request,
	rsp *pb.SearchBusinessLevel2Response,
) error {
	return h.cmdb.SearchBusinessLevel2(ctx, req, rsp)
}

// SearchBusinesses searches businesses.
func (h *Handler) SearchBusinesses(
	ctx context.Context,
	req *pb.SearchBusinessesRequest,
	rsp *pb.SearchBusinessesResponse,
) error {
	return h.cmdb.SearchBusinesses(ctx, req, rsp)
}

// --- 公共静态编码表方法 ---

// ListCommonCountries lists common countries.
func (h *Handler) ListCommonCountries(
	ctx context.Context,
	req *pb.ListCommonCountriesRequest,
	rsp *pb.ListCommonCountriesResponse,
) error {
	return h.cmdb.ListCommonCountries(ctx, req, rsp)
}

// ListCommonProvinces lists common provinces.
func (h *Handler) ListCommonProvinces(
	ctx context.Context,
	req *pb.ListCommonProvincesRequest,
	rsp *pb.ListCommonProvincesResponse,
) error {
	return h.cmdb.ListCommonProvinces(ctx, req, rsp)
}

// ListCommonISPs lists common ISPs.
func (h *Handler) ListCommonISPs(
	ctx context.Context,
	req *pb.ListCommonISPsRequest,
	rsp *pb.ListCommonISPsResponse,
) error {
	return h.cmdb.ListCommonISPs(ctx, req, rsp)
}

// --- Tcaplus 表结构来源方法 ---

// ListTcaplusSchemaBranches lists Tcaplus schema branches.
func (h *Handler) ListTcaplusSchemaBranches(
	ctx context.Context,
	req *pb.ListTcaplusSchemaBranchesRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.tcaplus == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	return h.tcaplus.ListTcaplusSchemaBranches(ctx, req, rsp)
}

// ListTcaplusSchemaVersions lists Tcaplus schema versions.
func (h *Handler) ListTcaplusSchemaVersions(
	ctx context.Context,
	req *pb.ListTcaplusSchemaVersionsRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.tcaplus == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	return h.tcaplus.ListTcaplusSchemaVersions(ctx, req, rsp)
}

// ListTcaplusSchemaArtifacts lists Tcaplus schema artifacts.
func (h *Handler) ListTcaplusSchemaArtifacts(
	ctx context.Context,
	req *pb.ListTcaplusSchemaArtifactsRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.tcaplus == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	return h.tcaplus.ListTcaplusSchemaArtifacts(ctx, req, rsp)
}

// ListTcaplusSets lists Tcaplus OMS sets for managed mode set_id selection.
func (h *Handler) ListTcaplusSets(
	ctx context.Context,
	req *pb.ListTcaplusSetsRequest,
	rsp *pb.ListTcaplusSetsResponse,
) error {
	if h.tcaplusZone == nil {
		return status.Error(codes.Unavailable, "tcaplus oms backend is not configured")
	}
	return h.tcaplusZone.ListTcaplusSets(ctx, req, rsp)
}

// --- bksops(标准运维) 方法 ---

// ListBkSopsTemplates lists bksops business flow templates.
func (h *Handler) ListBkSopsTemplates(
	ctx context.Context,
	req *pb.ListBkSopsTemplatesRequest,
	rsp *pb.ListBkSopsTemplatesResponse,
) error {
	if h.bksops == nil {
		return status.Error(codes.Unavailable, "bksops backend is not configured")
	}
	return h.bksops.ListBkSopsTemplates(ctx, req, rsp)
}

// GetBkSopsTemplateInfo lists bksops template custom constants.
func (h *Handler) GetBkSopsTemplateInfo(
	ctx context.Context,
	req *pb.GetBkSopsTemplateInfoRequest,
	rsp *pb.GetBkSopsTemplateInfoResponse,
) error {
	if h.bksops == nil {
		return status.Error(codes.Unavailable, "bksops backend is not configured")
	}
	return h.bksops.GetBkSopsTemplateInfo(ctx, req, rsp)
}
