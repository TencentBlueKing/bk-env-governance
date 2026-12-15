package space

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
)

// SearchBkccBusinesses 搜索当前用户有权限的蓝鲸 CC 业务。
//
// 本方法不做空间维度鉴权（创建空间时还没有 spaceId）：结果的可见范围由 CC
// 按当前用户凭证过滤保证。
func (s *Service) SearchBkccBusinesses(
	ctx context.Context,
	req *pb.SearchBkccBusinessesRequest,
) (*pb.SearchBkccBusinessesResponse, error) {
	result, err := s.bkccClient.SearchBusinesses(ctx, bkcc.SearchBusinessesParams{
		Keyword: req.GetKeyword(),
		BkBizID: req.GetBkBizId(),
	})
	if err != nil {
		return nil, grpcErrorFromExtAPI(err, "查询 CC 业务")
	}

	businesses := make([]*pb.BkccBusiness, 0, len(result.Businesses))
	for _, b := range result.Businesses {
		businesses = append(businesses, &pb.BkccBusiness{
			BkBizId:         b.BkBizID,
			BkBizName:       b.BkBizName,
			BkBizMaintainer: b.BkBizMaintainer,
			BkBizProductor:  b.BkBizProductor,
			BkBizDeveloper:  b.BkBizDeveloper,
			BkBizTester:     b.BkBizTester,
			Level2BizId:     b.Level2BizID,
		})
	}
	return &pb.SearchBkccBusinessesResponse{
		Businesses: businesses,
		Count:      int32(result.Count),
	}, nil
}
