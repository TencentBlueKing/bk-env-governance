// Package cmdb 实现基于 CMDB 的插件资源查询接口，以及公共静态编码表接口。
package cmdb

import (
	"context"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	plugcommon "github.com/Tencent/bk-env-governance/internal/plugin/common"
	"github.com/Tencent/bk-env-governance/pkg/component/cmdb"
)

// Handler 实现 CMDB 相关的 PluginResourceService RPC 以及公共静态编码表接口。
type Handler struct {
	client         cmdb.Client
	businessClient cmdb.BKCMDBBusinessClient
	logger         *zap.Logger
}

// NewHandler 创建 CMDB handler；client 可为 nil（未配置时所有 CMDB 接口返回 Unavailable）。
func NewHandler(client cmdb.Client, businessClient cmdb.BKCMDBBusinessClient, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{client: client, businessClient: businessClient, logger: logger}
}

// ListBusinessGroups CMDB 事业群全量列表。
func (h *Handler) ListBusinessGroups(
	ctx context.Context,
	_ *pb.ListBusinessGroupsRequest,
	rsp *pb.ListBusinessGroupsResponse,
) error {
	if h.client == nil {
		return status.Error(codes.Unavailable, "CMDB not configured")
	}
	groups, err := h.client.QueryBusinessGroups(ctx)
	if err != nil {
		h.logger.Error("list business groups failed", zap.Error(err))
		return status.Errorf(codes.Internal, "list business groups failed: %v", err)
	}
	rsp.Groups = make([]*pb.BusinessGroup, 0, len(groups))
	for _, g := range groups {
		rsp.Groups = append(rsp.Groups, &pb.BusinessGroup{Id: g.ID, Name: g.Name})
	}
	rsp.Total = int32(len(rsp.Groups))
	return nil
}

// SearchBusinessDepartments 业务部门搜索。
// req.BusinessDepartmentName 对应 CMDB 的 businessDepartmentName（IN 精确匹配）；
// req.BusinessDepartmentId 对应 CMDB 的 businessDepartmentId。
func (h *Handler) SearchBusinessDepartments(
	ctx context.Context,
	req *pb.SearchBusinessDepartmentsRequest,
	rsp *pb.SearchBusinessDepartmentsResponse,
) error {
	if h.client == nil {
		return status.Error(codes.Unavailable, "CMDB not configured")
	}
	limit := clampLimit(req.Limit)
	depts, err := h.client.QueryBusinessDepartments(
		ctx,
		strings.TrimSpace(req.BusinessDepartmentName),
		req.BusinessDepartmentId,
		limit,
	)
	if err != nil {
		h.logger.Error("search business departments failed", zap.Error(err))
		return status.Errorf(codes.Internal, "search business departments failed: %v", err)
	}
	rsp.Departments = make([]*pb.BusinessDepartmentInfo, 0, len(depts))
	for _, d := range depts {
		rsp.Departments = append(rsp.Departments, &pb.BusinessDepartmentInfo{Id: d.ID, Name: d.Name})
	}
	rsp.Total = int32(len(rsp.Departments))
	return nil
}

// SearchOperationProducts 运营产品搜索（queryProductInfo，支持全部过滤条件）。
func (h *Handler) SearchOperationProducts(
	ctx context.Context,
	req *pb.SearchOperationProductsRequest,
	rsp *pb.SearchOperationProductsResponse,
) error {
	if h.client == nil {
		return status.Error(codes.Unavailable, "CMDB not configured")
	}
	filter := &cmdb.OperationProductFilter{
		OperationProductName:         req.OperationProductName,
		BusinessGroupName:            req.BusinessGroupName,
		BusinessDepartmentName:       req.BusinessDepartmentName,
		BusinessGroupID:              req.BusinessGroupId,
		InitialOperationDepartmentID: req.InitialOperationDepartmentId,
	}
	products, err := h.client.QueryOperationProducts(ctx, filter)
	if err != nil {
		h.logger.Error("search operation products failed", zap.Error(err))
		return status.Errorf(codes.Internal, "search operation products failed: %v", err)
	}
	rsp.Products = make([]*pb.OperationProductInfo, 0, len(products))
	for _, p := range products {
		rsp.Products = append(rsp.Products, &pb.OperationProductInfo{
			OperationProductId:             p.OperationProductID,
			OperationProductName:           p.OperationProductName,
			BusinessGroupId:                p.BusinessGroupID,
			BusinessGroupName:              p.BusinessGroupName,
			BusinessDepartmentId:           p.BusinessDepartmentID,
			BusinessDepartmentName:         p.BusinessDepartmentName,
			PlanProductId:                  p.PlanProductID,
			PlanProductName:                p.PlanProductName,
			InitialOperationDepartmentId:   p.InitialOperationDepartmentID,
			InitialOperationDepartmentName: p.InitialOperationDepartmentName,
			VirtualBusinessGroupId:         p.VirtualBusinessGroupID,
			VirtualBusinessGroupName:       p.VirtualBusinessGroupName,
			IsVirtualDepartment:            p.IsVirtualDepartment,
			IsAbandon:                      p.IsAbandon,
			VirtualDepartmentId:            p.VirtualDepartmentID,
			VirtualDepartmentName:          p.VirtualDepartmentName,
		})
	}
	rsp.Total = int32(len(rsp.Products))
	return nil
}

// SearchBusinessLevel1 一级业务搜索（queryBusinessLevel1DetailInfo，支持全部过滤条件）。
func (h *Handler) SearchBusinessLevel1(
	ctx context.Context,
	req *pb.SearchBusinessLevel1Request,
	rsp *pb.SearchBusinessLevel1Response,
) error {
	if h.client == nil {
		return status.Error(codes.Unavailable, "CMDB not configured")
	}
	filter := &cmdb.BusinessLevel1Filter{
		BusinessDepartmentIDs:         req.BusinessDepartmentIds,
		BusinessLevel1IDs:             req.BusinessLevel1Ids,
		InitialOperationDepartmentIDs: req.InitialOperationDepartmentIds,
	}
	if dept := strings.TrimSpace(req.BusinessDepartmentName); dept != "" {
		filter.BusinessDepartmentNames = []string{dept}
	}
	if kw := strings.TrimSpace(req.BusinessLevel1Name); kw != "" {
		filter.BusinessLevel1Names = []string{kw}
	}
	list, err := h.client.QueryBusinessLevel1(ctx, filter, clampLimit(req.Limit))
	if err != nil {
		h.logger.Error("search business level1 failed", zap.Error(err))
		return status.Errorf(codes.Internal, "search business level1 failed: %v", err)
	}
	rsp.Businesses = make([]*pb.BusinessLevel1Info, 0, len(list))
	for _, b := range list {
		rsp.Businesses = append(rsp.Businesses, &pb.BusinessLevel1Info{
			Id:                             b.ID,
			Name:                           b.Name,
			Uid:                            b.UID,
			Operator:                       b.Operator,
			BusinessDepartmentId:           b.BusinessDepartmentID,
			BusinessDepartmentName:         b.BusinessDepartmentName,
			BusinessLevel1Path:             b.BusinessLevel1Path,
			BusinessLevel1PathKv:           b.BusinessLevel1PathKV,
			InitialOperationDepartmentId:   b.InitialOperationDepartmentID,
			InitialOperationDepartmentName: b.InitialOperationDepartmentName,
			OperationProductId:             b.OperationProductID,
			OperationProductName:           b.OperationProductName,
			PlanProductId:                  b.PlanProductID,
			PlanProductName:                b.PlanProductName,
			VirtualDepartmentId:            b.VirtualDepartmentID,
		})
	}
	rsp.Total = int32(len(rsp.Businesses))
	return nil
}

// SearchBusinessLevel2 二级业务搜索（queryBusinessLevel2DetailInfo，支持全部过滤条件）。
func (h *Handler) SearchBusinessLevel2(
	ctx context.Context,
	req *pb.SearchBusinessLevel2Request,
	rsp *pb.SearchBusinessLevel2Response,
) error {
	if h.client == nil {
		return status.Error(codes.Unavailable, "CMDB not configured")
	}
	filter := &cmdb.BusinessLevel2Filter{
		BusinessDepartmentIDs:         req.BusinessDepartmentIds,
		BusinessLevel1IDs:             req.BusinessLevel1Ids,
		BusinessLevel2IDs:             req.BusinessLevel2Ids,
		InitialOperationDepartmentIDs: req.InitialOperationDepartmentIds,
	}
	if req.BusinessLevel1Name != "" {
		filter.BusinessLevel1Names = []string{req.BusinessLevel1Name}
	}
	if kw := strings.TrimSpace(req.BusinessLevel2Name); kw != "" {
		filter.BusinessLevel2Names = []string{kw}
	}
	list, err := h.client.QueryBusinessLevel2(ctx, filter, clampLimit(req.Limit))
	if err != nil {
		h.logger.Error("search business level2 failed", zap.Error(err))
		return status.Errorf(codes.Internal, "search business level2 failed: %v", err)
	}
	rsp.Businesses = make([]*pb.BusinessLevel2Info, 0, len(list))
	for _, b := range list {
		rsp.Businesses = append(rsp.Businesses, &pb.BusinessLevel2Info{
			Id:                             b.ID,
			Name:                           b.Name,
			Uid:                            b.UID,
			Operator:                       b.Operator,
			BusinessLevel1Name:             b.BusinessLevel1Name,
			BusinessDepartmentId:           b.BusinessDepartmentID,
			BusinessDepartmentName:         b.BusinessDepartmentName,
			BusinessLevel1Id:               b.BusinessLevel1ID,
			BusinessLevel1Operator:         b.BusinessLevel1Operator,
			BusinessLevel1Path:             b.BusinessLevel1Path,
			BusinessLevel1PathKv:           b.BusinessLevel1PathKV,
			BusinessLevel2Path:             b.BusinessLevel2Path,
			BusinessLevel2PathKv:           b.BusinessLevel2PathKV,
			InitialOperationDepartmentId:   b.InitialOperationDepartmentID,
			InitialOperationDepartmentName: b.InitialOperationDepartmentName,
			OperationProductId:             b.OperationProductID,
			OperationProductName:           b.OperationProductName,
			PlanProductId:                  b.PlanProductID,
			PlanProductName:                b.PlanProductName,
			VirtualDepartmentId:            b.VirtualDepartmentID,
			VirtualDepartmentName:          b.VirtualDepartmentName,
			BusinessLevel1Uid:              b.BusinessLevel1UID,
		})
	}
	rsp.Total = int32(len(rsp.Businesses))
	return nil
}

// SearchBusinesses 搜索蓝鲸 CMDB 业务。
func (h *Handler) SearchBusinesses(
	ctx context.Context,
	req *pb.SearchBusinessesRequest,
	rsp *pb.SearchBusinessesResponse,
) error {
	if h.businessClient == nil {
		return status.Error(codes.Unavailable, "BK CMDB not configured")
	}
	result, err := h.businessClient.SearchBusinesses(ctx, cmdb.SearchBusinessesParams{
		Keyword: strings.TrimSpace(req.Keyword),
		Start:   req.Start,
		Limit:   req.Limit,
		BkBizID: req.BkBizId,
	})
	if err != nil {
		h.logger.Error("search businesses failed", zap.Error(err))
		return status.Errorf(codes.Internal, "search businesses failed: %v", err)
	}

	rsp.Count = int32(result.Count)
	rsp.Businesses = make([]*pb.BusinessInfo, 0, len(result.Businesses))
	for _, item := range result.Businesses {
		rsp.Businesses = append(rsp.Businesses, &pb.BusinessInfo{
			BkBizId:           item.BkBizID,
			BkBizName:         item.BkBizName,
			BkBizMaintainer:   item.BkBizMaintainer,
			BkBizProductor:    item.BkBizProductor,
			BkBizDeveloper:    item.BkBizDeveloper,
			BkBizTester:       item.BkBizTester,
			TimeZone:          item.TimeZone,
			Language:          item.Language,
			BkSupplierAccount: item.BkSupplierAccount,
			CreateTime:        item.CreateTime,
			LastTime:          item.LastTime,
			Default:           item.Default,
			Operator:          item.Operator,
			LifeCycle:         item.LifeCycle,
			BkCreatedAt:       item.BkCreatedAt,
			BkUpdatedAt:       item.BkUpdatedAt,
			BkCreatedBy:       item.BkCreatedBy,
		})
	}
	return nil
}

// ListCommonCountries 公共国家编码表。
func (h *Handler) ListCommonCountries(
	_ context.Context,
	_ *pb.ListCommonCountriesRequest,
	rsp *pb.ListCommonCountriesResponse,
) error {
	list := plugcommon.Countries()
	rsp.Countries = make([]*pb.CommonCountry, 0, len(list))
	for _, c := range list {
		rsp.Countries = append(rsp.Countries, &pb.CommonCountry{Id: c.ID, Name: c.Name})
	}
	rsp.Total = int32(len(rsp.Countries))
	return nil
}

// ListCommonProvinces 公共省份编码表（按国家过滤）。
func (h *Handler) ListCommonProvinces(
	_ context.Context,
	req *pb.ListCommonProvincesRequest,
	rsp *pb.ListCommonProvincesResponse,
) error {
	list := plugcommon.Provinces(req.CountryId)
	rsp.Provinces = make([]*pb.CommonProvince, 0, len(list))
	for _, p := range list {
		rsp.Provinces = append(rsp.Provinces, &pb.CommonProvince{Id: p.ID, Name: p.Name})
	}
	rsp.Total = int32(len(rsp.Provinces))
	return nil
}

// ListCommonISPs 公共运营商编码表。
func (h *Handler) ListCommonISPs(_ context.Context, _ *pb.ListCommonISPsRequest, rsp *pb.ListCommonISPsResponse) error {
	list := plugcommon.ISPs()
	rsp.Isps = make([]*pb.CommonISP, 0, len(list))
	for _, i := range list {
		rsp.Isps = append(rsp.Isps, &pb.CommonISP{Id: i.ID, Name: i.Name})
	}
	rsp.Total = int32(len(rsp.Isps))
	return nil
}

func clampLimit(l int32) int {
	if l <= 0 {
		return 500
	}
	if l > 5000 {
		return 5000
	}
	return int(l)
}
