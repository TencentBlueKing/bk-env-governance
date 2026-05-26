// Package resource 提供 PluginResourceService 的组合 handler，
// 将 HCM 云资源查询（cloudresource）与 CMDB/静态数据查询（cmdb）两个独立子 handler 组合为一个
// 满足 pb.PluginResourceServiceHandler 接口的注册实体。
// Package resource provides plugin resource handlers.
package resource

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/plugin/cloudresource"
	plugincmdb "github.com/Tencent/bk-env-governance/internal/plugin/cmdb"
)

// Handler 组合 HCM 云资源 handler 与 CMDB handler，实现完整的 PluginResourceServiceHandler 接口。
type Handler struct {
	hcm  *cloudresource.Handler
	cmdb *plugincmdb.Handler
}

// NewHandler 创建组合 handler。
func NewHandler(hcm *cloudresource.Handler, cmdb *plugincmdb.Handler) *Handler {
	return &Handler{hcm: hcm, cmdb: cmdb}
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
