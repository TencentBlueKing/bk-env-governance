// Package cloudresource provides package functionality.
package cloudresource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type mockPluginResourceServiceClient struct {
	listVpcsFn    func(context.Context, *pb.ListVpcsRequest, ...grpc.CallOption) (*pb.ListVpcsResponse, error)
	listSubnetsFn func(context.Context, *pb.ListSubnetsRequest, ...grpc.CallOption) (*pb.ListSubnetsResponse, error)
}

func (m *mockPluginResourceServiceClient) ListRegions(
	context.Context,
	*pb.ListRegionsRequest,
	...grpc.CallOption,
) (*pb.ListRegionsResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListVpcs(
	ctx context.Context,
	req *pb.ListVpcsRequest,
	opts ...grpc.CallOption,
) (*pb.ListVpcsResponse, error) {
	return m.listVpcsFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListSubnets(
	ctx context.Context,
	req *pb.ListSubnetsRequest,
	opts ...grpc.CallOption,
) (*pb.ListSubnetsResponse, error) {
	return m.listSubnetsFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListZones(
	context.Context,
	*pb.ListZonesRequest,
	...grpc.CallOption,
) (*pb.ListZonesResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListBusinessGroups(
	context.Context,
	*pb.ListBusinessGroupsRequest,
	...grpc.CallOption,
) (*pb.ListBusinessGroupsResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) SearchBusinessDepartments(
	context.Context,
	*pb.SearchBusinessDepartmentsRequest,
	...grpc.CallOption,
) (*pb.SearchBusinessDepartmentsResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) SearchOperationProducts(
	context.Context,
	*pb.SearchOperationProductsRequest,
	...grpc.CallOption,
) (*pb.SearchOperationProductsResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) SearchBusinessLevel1(
	context.Context,
	*pb.SearchBusinessLevel1Request,
	...grpc.CallOption,
) (*pb.SearchBusinessLevel1Response, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) SearchBusinessLevel2(
	context.Context,
	*pb.SearchBusinessLevel2Request,
	...grpc.CallOption,
) (*pb.SearchBusinessLevel2Response, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) SearchBusinesses(
	context.Context,
	*pb.SearchBusinessesRequest,
	...grpc.CallOption,
) (*pb.SearchBusinessesResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListCommonCountries(
	context.Context,
	*pb.ListCommonCountriesRequest,
	...grpc.CallOption,
) (*pb.ListCommonCountriesResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListCommonProvinces(
	context.Context,
	*pb.ListCommonProvincesRequest,
	...grpc.CallOption,
) (*pb.ListCommonProvincesResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListCommonISPs(
	context.Context,
	*pb.ListCommonISPsRequest,
	...grpc.CallOption,
) (*pb.ListCommonISPsResponse, error) {
	return nil, nil
}

type mockSpaceServiceClient struct {
	getSpaceFn func(context.Context, *spacepb.GetSpaceRequest, ...grpc.CallOption) (*spacepb.GetSpaceResponse, error)
}

func (m *mockSpaceServiceClient) CreateSpace(
	context.Context,
	*spacepb.CreateSpaceRequest,
	...grpc.CallOption,
) (*spacepb.CreateSpaceResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) GetSpace(
	ctx context.Context,
	req *spacepb.GetSpaceRequest,
	opts ...grpc.CallOption,
) (*spacepb.GetSpaceResponse, error) {
	return m.getSpaceFn(ctx, req, opts...)
}
func (m *mockSpaceServiceClient) UpdateSpace(
	context.Context,
	*spacepb.UpdateSpaceRequest,
	...grpc.CallOption,
) (*spacepb.UpdateSpaceResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) DeleteSpace(
	context.Context,
	*spacepb.DeleteSpaceRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) ListSpaces(
	context.Context,
	*spacepb.ListSpacesRequest,
	...grpc.CallOption,
) (*spacepb.ListSpacesResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) EnableSpace(
	context.Context,
	*spacepb.EnableSpaceRequest,
	...grpc.CallOption,
) (*spacepb.EnableSpaceResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) DisableSpace(
	context.Context,
	*spacepb.DisableSpaceRequest,
	...grpc.CallOption,
) (*spacepb.DisableSpaceResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) UpdateSpaceQuota(
	context.Context,
	*spacepb.UpdateSpaceQuotaRequest,
	...grpc.CallOption,
) (*spacepb.UpdateSpaceQuotaResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) GetSpaceStatistics(
	context.Context,
	*spacepb.GetSpaceStatisticsRequest,
	...grpc.CallOption,
) (*spacepb.GetSpaceStatisticsResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) CheckSpaceQuota(
	context.Context,
	*spacepb.CheckSpaceQuotaRequest,
	...grpc.CallOption,
) (*spacepb.CheckSpaceQuotaResponse, error) {
	return nil, nil
}

func TestSelectHandlers_Vpcs_ResolveBkBizIDFromSpaceID(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listVpcsFn: func(
				ctx context.Context,
				req *pb.ListVpcsRequest,
				opts ...grpc.CallOption,
			) (*pb.ListVpcsResponse, error) {
				assert.Equal(t, int64(2001), req.BkBizId)
				assert.Equal(t, "ap-shenzhen", req.Region)
				return &pb.ListVpcsResponse{
					Vpcs: []*pb.CloudVpc{{CloudId: "vpc-001", Name: "业务VPC"}},
				}, nil
			},
		},
		&mockSpaceServiceClient{
			getSpaceFn: func(
				ctx context.Context,
				req *spacepb.GetSpaceRequest,
				opts ...grpc.CallOption,
			) (*spacepb.GetSpaceResponse, error) {
				assert.Equal(t, "space-demo", req.SpaceId)
				return &spacepb.GetSpaceResponse{
					Space: &spacepb.Space{SpaceId: "space-demo", BkBizId: 2001},
				}, nil
			},
		},
		zap.NewNop(),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/vpcs?space_id=space-demo&region=ap-shenzhen",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.Vpcs(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp []SelectOption
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp, 1)
	assert.Equal(t, "vpc-001", resp[0].Value)
}

func TestSelectHandlers_Subnets_RequireBizOrSpace(t *testing.T) {
	handler := NewSelectHandlers(&mockPluginResourceServiceClient{}, nil, zap.NewNop())

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/subnets?region=ap-shenzhen&cloud_vpc_id=vpc-001",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.Subnets(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "bk_biz_id or space_id is required")
}
