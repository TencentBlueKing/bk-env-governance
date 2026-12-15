// Package cloudresource provides package functionality.
package cloudresource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type mockPluginResourceServiceClient struct {
	listVpcsFn                   func(context.Context, *pb.ListVpcsRequest, ...grpc.CallOption) (*pb.ListVpcsResponse, error)
	listSubnetsFn                func(context.Context, *pb.ListSubnetsRequest, ...grpc.CallOption) (*pb.ListSubnetsResponse, error)
	listTcaplusSchemaBranchesFn  func(context.Context, *pb.ListTcaplusSchemaBranchesRequest, ...grpc.CallOption) (*pb.ListTcaplusSchemaNodesResponse, error)
	listTcaplusSchemaVersionsFn  func(context.Context, *pb.ListTcaplusSchemaVersionsRequest, ...grpc.CallOption) (*pb.ListTcaplusSchemaNodesResponse, error)
	listTcaplusSchemaArtifactsFn func(context.Context, *pb.ListTcaplusSchemaArtifactsRequest, ...grpc.CallOption) (*pb.ListTcaplusSchemaNodesResponse, error)
	listTcaplusSetsFn            func(context.Context, *pb.ListTcaplusSetsRequest, ...grpc.CallOption) (*pb.ListTcaplusSetsResponse, error)
	listAccountsFn               func(context.Context, *pb.ListAccountsRequest, ...grpc.CallOption) (*pb.ListAccountsResponse, error)
	listRegionsFn                func(context.Context, *pb.ListRegionsRequest, ...grpc.CallOption) (*pb.ListRegionsResponse, error)
}

func (m *mockPluginResourceServiceClient) ListRegions(
	ctx context.Context,
	req *pb.ListRegionsRequest,
	opts ...grpc.CallOption,
) (*pb.ListRegionsResponse, error) {
	if m.listRegionsFn != nil {
		return m.listRegionsFn(ctx, req, opts...)
	}
	return nil, nil
}
func (m *mockPluginResourceServiceClient) ListAccounts(
	ctx context.Context,
	req *pb.ListAccountsRequest,
	opts ...grpc.CallOption,
) (*pb.ListAccountsResponse, error) {
	if m.listAccountsFn != nil {
		return m.listAccountsFn(ctx, req, opts...)
	}
	return &pb.ListAccountsResponse{}, nil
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
func (m *mockPluginResourceServiceClient) ListTcaplusSchemaBranches(
	ctx context.Context,
	req *pb.ListTcaplusSchemaBranchesRequest,
	opts ...grpc.CallOption,
) (*pb.ListTcaplusSchemaNodesResponse, error) {
	return m.listTcaplusSchemaBranchesFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListTcaplusSchemaVersions(
	ctx context.Context,
	req *pb.ListTcaplusSchemaVersionsRequest,
	opts ...grpc.CallOption,
) (*pb.ListTcaplusSchemaNodesResponse, error) {
	return m.listTcaplusSchemaVersionsFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListTcaplusSchemaArtifacts(
	ctx context.Context,
	req *pb.ListTcaplusSchemaArtifactsRequest,
	opts ...grpc.CallOption,
) (*pb.ListTcaplusSchemaNodesResponse, error) {
	return m.listTcaplusSchemaArtifactsFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListTcaplusSets(
	ctx context.Context,
	req *pb.ListTcaplusSetsRequest,
	opts ...grpc.CallOption,
) (*pb.ListTcaplusSetsResponse, error) {
	return m.listTcaplusSetsFn(ctx, req, opts...)
}
func (m *mockPluginResourceServiceClient) ListBkSopsTemplates(
	context.Context,
	*pb.ListBkSopsTemplatesRequest,
	...grpc.CallOption,
) (*pb.ListBkSopsTemplatesResponse, error) {
	return nil, nil
}
func (m *mockPluginResourceServiceClient) GetBkSopsTemplateInfo(
	context.Context,
	*pb.GetBkSopsTemplateInfoRequest,
	...grpc.CallOption,
) (*pb.GetBkSopsTemplateInfoResponse, error) {
	return nil, nil
}

type mockSpaceServiceClient struct {
	spacepb.SpaceServiceClient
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
func (m *mockSpaceServiceClient) ListAuthorizedBcsProjects(
	context.Context,
	*spacepb.ListAuthorizedBcsProjectsRequest,
	...grpc.CallOption,
) (*spacepb.ListAuthorizedBcsProjectsResponse, error) {
	return nil, nil
}
func (m *mockSpaceServiceClient) SearchBkccBusinesses(
	context.Context,
	*spacepb.SearchBkccBusinessesRequest,
	...grpc.CallOption,
) (*spacepb.SearchBkccBusinessesResponse, error) {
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
					Space: &spacepb.SpaceDetail{SpaceId: "space-demo", BkBizId: 2001},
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

func TestSelectHandlers_Accounts_Success(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listAccountsFn: func(
				ctx context.Context,
				req *pb.ListAccountsRequest,
				opts ...grpc.CallOption,
			) (*pb.ListAccountsResponse, error) {
				assert.Equal(t, int64(213), req.BkBizId)
				assert.Equal(t, "tcloud", req.Vendor)
				return &pb.ListAccountsResponse{
					Accounts: []*pb.CloudAccount{
						{AccountId: "0000002a", Name: "tcloud-hcm", Vendor: "tcloud", Memo: "测试账号"},
						{AccountId: "0000002b", Name: "no-memo", Vendor: "tcloud"},
					},
				}, nil
			},
		},
		nil,
		zap.NewNop(),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/accounts?bk_biz_id=213&vendor=tcloud",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.Accounts(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp []SelectOption
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp, 2)
	assert.Equal(t, "0000002a", resp[0].Value)
	assert.Equal(t, "tcloud-hcm(测试账号)", resp[0].Label)
	// 无 memo 时仅展示 name
	assert.Equal(t, "no-memo", resp[1].Label)
}

func TestSelectHandlers_Accounts_RequireBiz(t *testing.T) {
	handler := NewSelectHandlers(&mockPluginResourceServiceClient{}, nil, zap.NewNop())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/accounts", nil)
	rec := httptest.NewRecorder()
	handler.Accounts(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

// 下游错误原因（如 bk-hcm 的 no permission）必须透传，
// 否则前端只看到笼统的"加载失败"，无法区分是权限不足还是接口故障。
func TestSelectHandlers_Accounts_PropagatesUpstreamError(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listAccountsFn: func(
				_ context.Context,
				_ *pb.ListAccountsRequest,
				_ ...grpc.CallOption,
			) (*pb.ListAccountsResponse, error) {
				return nil, status.Error(codes.Internal,
					"failed to list accounts: bk-hcm list accounts failed (code=2030403): no permission")
			},
		},
		nil,
		zap.NewNop(),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/accounts?bk_biz_id=100148&vendor=tcloud",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.Accounts(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "no permission")
	assert.NotContains(t, rec.Body.String(), "rpc error", "不应把 gRPC 包装层暴露给前端")
}

// 真实链路会叠好几层包装：plugin-server 用 status.Errorf 包一次，
// go-micro 客户端又把 gRPC 错误字符串（"rpc error: code = X desc = ..."）嵌进 message，
// 最终 message 形如 "failed to list accounts: rpc error: code = Internal desc = failed to list accounts: <真实原因>"。
// 这些包装层都要剥掉，只留下游可读原因，且不重复拼接 action 前缀。
func TestSelectHandlers_Accounts_StripsNestedErrorWrappers(t *testing.T) {
	const realCause = "bk-hcm list accounts failed (code=2030403): no permission"

	cases := map[string]error{
		"micro 裸错误字符串": errors.New("rpc error: code = Internal desc = failed to list accounts: " + realCause),
		"status 包裹嵌套 rpc 字符串": status.Error(codes.Internal,
			"failed to list accounts: rpc error: code = Internal desc = failed to list accounts: "+realCause),
		"单层 status": status.Error(codes.Internal, "failed to list accounts: "+realCause),
	}

	for name, upstreamErr := range cases {
		t.Run(name, func(t *testing.T) {
			handler := NewSelectHandlers(
				&mockPluginResourceServiceClient{
					listAccountsFn: func(
						_ context.Context,
						_ *pb.ListAccountsRequest,
						_ ...grpc.CallOption,
					) (*pb.ListAccountsResponse, error) {
						return nil, upstreamErr
					},
				},
				nil,
				zap.NewNop(),
			)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/plugin-resources/select/accounts?bk_biz_id=100148&vendor=tcloud",
				nil,
			)
			rec := httptest.NewRecorder()
			handler.Accounts(rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			var resp map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			assert.Equal(t, "failed to list accounts: "+realCause, resp["error"])
			assert.NotContains(t, resp["error"], "rpc error")
		})
	}
}

// 地域接口同样需要透传下游原因（例如 unsupported cloud vendor）。
func TestSelectHandlers_Regions_PropagatesUpstreamError(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listRegionsFn: func(
				_ context.Context,
				_ *pb.ListRegionsRequest,
				_ ...grpc.CallOption,
			) (*pb.ListRegionsResponse, error) {
				return nil, status.Error(codes.Internal,
					`failed to list regions: unsupported cloud vendor: "tcloud-ziyan"`)
			},
		},
		nil,
		zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/regions?bk_biz_id=213", nil)
	rec := httptest.NewRecorder()
	handler.Regions(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "unsupported cloud vendor")
}

// Regions 带 account_id 时按账号 vendor 拉取地域
func TestSelectHandlers_Regions_ResolvesVendorFromAccount(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listAccountsFn: func(
				ctx context.Context,
				req *pb.ListAccountsRequest,
				opts ...grpc.CallOption,
			) (*pb.ListAccountsResponse, error) {
				return &pb.ListAccountsResponse{
					Accounts: []*pb.CloudAccount{
						{AccountId: "0000002a", Name: "tcloud-hcm", Vendor: "tcloud"},
					},
				}, nil
			},
			listRegionsFn: func(
				ctx context.Context,
				req *pb.ListRegionsRequest,
				opts ...grpc.CallOption,
			) (*pb.ListRegionsResponse, error) {
				assert.Equal(t, "tcloud", req.Vendor)
				return &pb.ListRegionsResponse{
					Regions: []*pb.CloudRegion{{RegionId: "ap-guangzhou", RegionName: "广州"}},
				}, nil
			},
		},
		nil,
		zap.NewNop(),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/regions?bk_biz_id=213&account_id=0000002a",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.Regions(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp []SelectOption
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp, 1)
	assert.Equal(t, "ap-guangzhou", resp[0].Value)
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

// memberSpaceClient 模拟当前用户对空间有 space:read 权限，记录被校验的空间。
func memberSpaceClient(calls *[]string) *mockSpaceServiceClient {
	return &mockSpaceServiceClient{getSpaceFn: func(
		_ context.Context, req *spacepb.GetSpaceRequest, _ ...grpc.CallOption,
	) (*spacepb.GetSpaceResponse, error) {
		*calls = append(*calls, req.SpaceId)
		return &spacepb.GetSpaceResponse{Space: &spacepb.SpaceDetail{Id: req.SpaceId}}, nil
	}}
}

const tcaplusSetsURL = "/api/v1/plugin-resources/select/tcaplus-sets?app_id=44&space_id=space-1&credential_id=cred-oms"

func TestSelectHandlers_TcaplusSets_ChecksSpaceAndForwardsCredential(t *testing.T) {
	// 测试场景：表单选择空间级 OMS 凭证并填写 App 后加载 Set 下拉。
	// 预期结果：先以当前用户身份校验空间读权限，再把 space_id / credential_id 转发给 plugin-server；
	// Set 选项的 value 为数字。
	var spaceCalls []string
	var forwarded *pb.ListTcaplusSetsRequest
	handler := NewSelectHandlers(&mockPluginResourceServiceClient{
		listTcaplusSetsFn: func(
			_ context.Context, req *pb.ListTcaplusSetsRequest, _ ...grpc.CallOption,
		) (*pb.ListTcaplusSetsResponse, error) {
			forwarded = req
			return &pb.ListTcaplusSetsResponse{Sets: []*pb.TcaplusSet{{SetId: 21, SetName: "南京"}}}, nil
		},
	}, memberSpaceClient(&spaceCalls), zap.NewNop())

	rec := httptest.NewRecorder()
	handler.TcaplusSets(rec, httptest.NewRequest(http.MethodGet, tcaplusSetsURL, nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{"space-1"}, spaceCalls)
	require.NotNil(t, forwarded)
	assert.Equal(t, &pb.ListTcaplusSetsRequest{AppId: 44, SpaceId: "space-1", CredentialId: "cred-oms"}, forwarded)
	assert.JSONEq(t, `[{"label":"南京（21）","value":21}]`, rec.Body.String())
}

func TestSelectHandlers_TcaplusSets_Rejected(t *testing.T) {
	// 测试场景：缺少凭证或空间、非空间成员借用他人空间凭证。
	// 预期结果：400 / 403，不调用 plugin-server。
	cases := map[string]struct {
		query    string
		spaceErr error
		want     int
	}{
		"no credential": {query: "?app_id=44&space_id=space-1", want: http.StatusBadRequest},
		"no space":      {query: "?app_id=44&credential_id=cred-oms", want: http.StatusBadRequest},
		"not member": {query: "?app_id=44&space_id=space-1&credential_id=cred-oms",
			spaceErr: status.Error(codes.PermissionDenied, "permission denied"), want: http.StatusForbidden},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
				context.Context, *spacepb.GetSpaceRequest, ...grpc.CallOption,
			) (*spacepb.GetSpaceResponse, error) {
				return &spacepb.GetSpaceResponse{}, tc.spaceErr
			}}
			handler := NewSelectHandlers(&mockPluginResourceServiceClient{
				listTcaplusSetsFn: func(
					context.Context, *pb.ListTcaplusSetsRequest, ...grpc.CallOption,
				) (*pb.ListTcaplusSetsResponse, error) {
					called = true
					return &pb.ListTcaplusSetsResponse{}, nil
				},
			}, spaceClient, zap.NewNop())

			rec := httptest.NewRecorder()
			handler.TcaplusSets(rec, httptest.NewRequest(http.MethodGet,
				"/api/v1/plugin-resources/select/tcaplus-sets"+tc.query, nil))

			assert.Equal(t, tc.want, rec.Code, rec.Body.String())
			assert.False(t, called)
		})
	}
}

func TestSelectHandlers_TcaplusSets_QueryFailureShouldExposeReason(t *testing.T) {
	// 测试场景：Set 下拉查询失败时透传原因，便于用户区分凭证不可用、无权限、App 不存在与 OMS 不可用。
	cases := map[string]struct {
		err        error
		wantStatus int
		wantMsg    string
	}{
		"凭证不存在或已禁用": {
			err:        status.Error(codes.FailedPrecondition, "Tcaplus OMS 凭证不存在或已禁用: credential_id=cred-oms"),
			wantStatus: http.StatusBadRequest,
			wantMsg:    "Tcaplus OMS 凭证不存在或已禁用",
		},
		"所选凭证无权访问 App": {
			err:        status.Error(codes.PermissionDenied, "所选 Tcaplus OMS 凭证无法访问 App 44：您没有权限操作此项目(app_id=44)"),
			wantStatus: http.StatusForbidden,
			wantMsg:    "您没有权限操作此项目(app_id=44)",
		},
		"go-micro 包装的无权限错误": {
			err: status.Error(codes.Unknown,
				"rpc error: code = PermissionDenied desc = 所选 Tcaplus OMS 凭证无法访问 App 44：项目不存在,app_id:44"),
			wantStatus: http.StatusForbidden,
			wantMsg:    "项目不存在,app_id:44",
		},
		"OMS 不可用": {
			err:        status.Error(codes.Unavailable, "list tcaplus sets: context deadline exceeded"),
			wantStatus: http.StatusServiceUnavailable,
			wantMsg:    "context deadline exceeded",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var spaceCalls []string
			handler := NewSelectHandlers(
				&mockPluginResourceServiceClient{
					listTcaplusSetsFn: func(
						context.Context, *pb.ListTcaplusSetsRequest, ...grpc.CallOption,
					) (*pb.ListTcaplusSetsResponse, error) {
						return nil, tc.err
					},
				},
				memberSpaceClient(&spaceCalls),
				zap.NewNop(),
			)
			rec := httptest.NewRecorder()

			handler.TcaplusSets(rec, httptest.NewRequest(http.MethodGet, tcaplusSetsURL, nil))

			require.Equal(t, tc.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.wantMsg)
		})
	}
}

func TestSelectHandlers_TcaplusArtifacts_ShouldReturnLabelValue(t *testing.T) {
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listTcaplusSchemaArtifactsFn: func(
				ctx context.Context,
				req *pb.ListTcaplusSchemaArtifactsRequest,
				opts ...grpc.CallOption,
			) (*pb.ListTcaplusSchemaNodesResponse, error) {
				assert.Equal(t, int64(639), req.BkBizId)
				assert.Equal(t, "main", req.Branch)
				assert.Equal(t, "1.0.0", req.Version)
				return &pb.ListTcaplusSchemaNodesResponse{
					Nodes: []*pb.TcaplusSchemaNode{{
						Name:             "schema.tgz",
						Size:             1024,
						Sha256:           "abc123",
						LastModifiedDate: "2026-06-25T12:00:00Z",
					}},
				}, nil
			},
		},
		nil,
		zap.NewNop(),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/plugin-resources/select/tcaplus-schema/artifacts?bk_biz_id=639&branch=main&version=1.0.0",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.TcaplusArtifacts(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp []SelectOption
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp, 1)
	assert.Equal(t, "schema.tgz", resp[0].Value)
	assert.Contains(t, resp[0].Label, "schema.tgz")
	assert.Contains(t, resp[0].Label, "1024B")
	assert.Contains(t, resp[0].Label, "abc123")
}

func TestSelectHandlers_TcaplusArtifacts_GRPCError_ShouldMapHTTPStatus(t *testing.T) {
	// 测试场景：Tcaplus artifact 下拉接口透传 gRPC 错误语义。
	// 前置条件：PluginResourceService 返回不同 gRPC 状态码。
	// 输入数据：完整 bk_biz_id/branch/version 查询参数。
	// 预期结果：HTTP 状态码分别映射为 400/404/503，并返回明确错误信息。
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "invalid_argument", err: status.Error(codes.InvalidArgument, "branch is required"), wantStatus: http.StatusBadRequest},
		{name: "not_found", err: status.Error(codes.NotFound, "artifact not found"), wantStatus: http.StatusNotFound},
		{name: "unavailable", err: status.Error(codes.Unavailable, "tcaplus schema backend is not configured"), wantStatus: http.StatusServiceUnavailable},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewSelectHandlers(
				&mockPluginResourceServiceClient{
					listTcaplusSchemaArtifactsFn: func(
						ctx context.Context,
						req *pb.ListTcaplusSchemaArtifactsRequest,
						opts ...grpc.CallOption,
					) (*pb.ListTcaplusSchemaNodesResponse, error) {
						return nil, tt.err
					},
				},
				nil,
				zap.NewNop(),
			)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/plugin-resources/select/tcaplus-schema/artifacts?bk_biz_id=639&branch=main&version=1.0.0",
				nil,
			)
			rec := httptest.NewRecorder()
			handler.TcaplusArtifacts(rec, req)

			require.Equal(t, tt.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), status.Convert(tt.err).Message())
		})
	}
}

func TestSelectHandlers_TcaplusSchemaDropdowns_ShouldRequestExplicitPageSize(t *testing.T) {
	// 测试场景：Tcaplus 分支 / 版本 / 制品三级下拉查询 bkrepo 目录。
	// 预期结果：三个请求都显式携带 tcaplusSelectPageSize，避免后端默认 20 条截断。
	var pageSizes []int64
	empty := &pb.ListTcaplusSchemaNodesResponse{}
	handler := NewSelectHandlers(
		&mockPluginResourceServiceClient{
			listTcaplusSchemaBranchesFn: func(
				_ context.Context, req *pb.ListTcaplusSchemaBranchesRequest, _ ...grpc.CallOption,
			) (*pb.ListTcaplusSchemaNodesResponse, error) {
				pageSizes = append(pageSizes, req.PageSize)
				return empty, nil
			},
			listTcaplusSchemaVersionsFn: func(
				_ context.Context, req *pb.ListTcaplusSchemaVersionsRequest, _ ...grpc.CallOption,
			) (*pb.ListTcaplusSchemaNodesResponse, error) {
				pageSizes = append(pageSizes, req.PageSize)
				return empty, nil
			},
			listTcaplusSchemaArtifactsFn: func(
				_ context.Context, req *pb.ListTcaplusSchemaArtifactsRequest, _ ...grpc.CallOption,
			) (*pb.ListTcaplusSchemaNodesResponse, error) {
				pageSizes = append(pageSizes, req.PageSize)
				return empty, nil
			},
		},
		nil,
		zap.NewNop(),
	)
	base := "/api/v1/plugin-resources/select/tcaplus-schema"
	calls := []struct {
		url string
		fn  http.HandlerFunc
	}{
		{base + "/branches?bk_biz_id=639", handler.TcaplusBranches},
		{base + "/versions?bk_biz_id=639&branch=main", handler.TcaplusVersions},
		{base + "/artifacts?bk_biz_id=639&branch=main&version=1.0.0", handler.TcaplusArtifacts},
	}
	for _, c := range calls {
		rec := httptest.NewRecorder()
		c.fn(rec, httptest.NewRequest(http.MethodGet, c.url, nil))
		require.Equal(t, http.StatusOK, rec.Code, c.url)
	}

	assert.Equal(t, []int64{tcaplusSelectPageSize, tcaplusSelectPageSize, tcaplusSelectPageSize}, pageSizes)
}

func TestSelectHandlers_TcaplusSchema_WithCredential_ChecksSpaceAndForwards(t *testing.T) {
	// 测试场景：表单选择空间级凭证与业务仓库后加载三级下拉。
	// 预期结果：先以当前用户身份调用 GetSpace（environment-server 要求 space:read），
	// 通过后把 space_id / credential_id / project / repo 转发给 plugin-server。
	var spaceCalls []string
	var forwarded []*pb.ListTcaplusSchemaBranchesRequest
	spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
		ctx context.Context, req *spacepb.GetSpaceRequest, _ ...grpc.CallOption,
	) (*spacepb.GetSpaceResponse, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		assert.Equal(t, []string{"alice"}, md.Get("x-user-id"))
		spaceCalls = append(spaceCalls, req.SpaceId)
		return &spacepb.GetSpaceResponse{Space: &spacepb.SpaceDetail{Id: req.SpaceId, BkBizId: 639}}, nil
	}}
	handler := NewSelectHandlers(&mockPluginResourceServiceClient{
		listTcaplusSchemaBranchesFn: func(
			_ context.Context, req *pb.ListTcaplusSchemaBranchesRequest, _ ...grpc.CallOption,
		) (*pb.ListTcaplusSchemaNodesResponse, error) {
			forwarded = append(forwarded, req)
			return &pb.ListTcaplusSchemaNodesResponse{}, nil
		},
	}, spaceClient, zap.NewNop())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/tcaplus-schema/branches"+
		"?bk_biz_id=639&space_id=space-1&credential_id=cred-1&project=game&repo=schema", nil)
	req.Header.Set("X-User-Id", "alice")
	rec := httptest.NewRecorder()
	handler.TcaplusBranches(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{"space-1"}, spaceCalls)
	require.Len(t, forwarded, 1)
	assert.Equal(t, "space-1", forwarded[0].SpaceId)
	assert.Equal(t, "cred-1", forwarded[0].CredentialId)
	assert.Equal(t, "game", forwarded[0].Project)
	assert.Equal(t, "schema", forwarded[0].Repo)
}

func TestSelectHandlers_TcaplusSchema_WithCredential_Rejected(t *testing.T) {
	// 测试场景：非空间成员借用他人空间凭证，或缺少 space_id。
	// 预期结果：403 / 404 / 400，不调用 plugin-server。
	cases := map[string]struct {
		query    string
		spaceErr error
		want     int
	}{
		"not member": {query: "&space_id=space-1", spaceErr: status.Error(codes.PermissionDenied, "permission denied"), want: http.StatusForbidden},
		// go-micro 服务端把 handler 返回的 status 错误包成 Unknown，原状态码只在消息里
		"not member via micro": {query: "&space_id=space-1",
			spaceErr: status.Error(codes.Unknown, "rpc error: code = PermissionDenied desc = permission denied"),
			want:     http.StatusForbidden},
		"space missing": {query: "&space_id=space-x", spaceErr: status.Error(codes.NotFound, "space not found"), want: http.StatusNotFound},
		"no space_id":   {query: "", want: http.StatusBadRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
				context.Context, *spacepb.GetSpaceRequest, ...grpc.CallOption,
			) (*spacepb.GetSpaceResponse, error) {
				return nil, tc.spaceErr
			}}
			mock := &mockPluginResourceServiceClient{
				listTcaplusSchemaVersionsFn: func(
					context.Context, *pb.ListTcaplusSchemaVersionsRequest, ...grpc.CallOption,
				) (*pb.ListTcaplusSchemaNodesResponse, error) {
					called = true
					return &pb.ListTcaplusSchemaNodesResponse{}, nil
				},
			}
			handler := NewSelectHandlers(mock, spaceClient, zap.NewNop())

			req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/tcaplus-schema/versions"+
				"?bk_biz_id=639&branch=main&credential_id=cred-1&project=game&repo=schema"+tc.query, nil)
			req.Header.Set("X-User-Id", "mallory")
			rec := httptest.NewRecorder()
			handler.TcaplusVersions(rec, req)

			assert.Equal(t, tc.want, rec.Code, rec.Body.String())
			assert.False(t, called)
		})
	}
}

func TestSelectHandlers_ResolveBkBizIDBySpace_ShouldForwardIdentity(t *testing.T) {
	// 测试场景：下拉只传 space_id，由 gateway 查询空间绑定的业务。
	// 预期结果：GetSpace 携带当前用户身份（AuthWrapper 对 GetSpace 要求 space:read）。
	spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
		ctx context.Context, req *spacepb.GetSpaceRequest, _ ...grpc.CallOption,
	) (*spacepb.GetSpaceResponse, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		assert.Equal(t, []string{"alice"}, md.Get("x-user-id"))
		return &spacepb.GetSpaceResponse{Space: &spacepb.SpaceDetail{Id: req.SpaceId, BkBizId: 639}}, nil
	}}
	handler := NewSelectHandlers(&mockPluginResourceServiceClient{
		listTcaplusSchemaBranchesFn: func(
			_ context.Context, req *pb.ListTcaplusSchemaBranchesRequest, _ ...grpc.CallOption,
		) (*pb.ListTcaplusSchemaNodesResponse, error) {
			assert.Equal(t, int64(639), req.BkBizId)
			return &pb.ListTcaplusSchemaNodesResponse{}, nil
		},
	}, spaceClient, zap.NewNop())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/tcaplus-schema/branches?space_id=space-1", nil)
	req.Header.Set("X-User-Id", "alice")
	rec := httptest.NewRecorder()
	handler.TcaplusBranches(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestSelectHandlers_TcaplusSchema_MicroWrappedError_ShouldMapStatus(t *testing.T) {
	// 测试场景：plugin-server（go-micro）返回的 Unavailable / FailedPrecondition 被包装成 Unknown。
	// 预期结果：按消息中的原状态码映射 HTTP 状态，并返回去掉包装层的原因。
	cases := map[string]struct {
		err  error
		want int
		msg  string
	}{
		"unavailable": {err: status.Error(codes.Unknown,
			"rpc error: code = Unavailable desc = tcaplus schema backend is not configured"),
			want: http.StatusServiceUnavailable, msg: "tcaplus schema backend is not configured"},
		"credential unavailable": {err: status.Error(codes.Unknown,
			"rpc error: code = FailedPrecondition desc = bkrepo 凭证不存在或已禁用: credential_id=cred-1"),
			want: http.StatusBadRequest, msg: "凭证不存在或已禁用"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			handler := NewSelectHandlers(&mockPluginResourceServiceClient{
				listTcaplusSchemaBranchesFn: func(
					context.Context, *pb.ListTcaplusSchemaBranchesRequest, ...grpc.CallOption,
				) (*pb.ListTcaplusSchemaNodesResponse, error) {
					return nil, tc.err
				},
			}, nil, zap.NewNop())

			rec := httptest.NewRecorder()
			handler.TcaplusBranches(rec, httptest.NewRequest(http.MethodGet,
				"/api/v1/plugin-resources/select/tcaplus-schema/branches?bk_biz_id=639", nil))

			assert.Equal(t, tc.want, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.msg)
			assert.NotContains(t, rec.Body.String(), "rpc error")
		})
	}
}

type mockComponentServiceClient struct {
	componentpb.ComponentServiceClient
	listSpaceScopedFn func(
		context.Context,
		*componentpb.ListSpaceScopedComponentsRequest,
		...grpc.CallOption,
	) (*componentpb.ListSpaceScopedComponentsResponse, error)
}

func (m *mockComponentServiceClient) ListSpaceScopedComponents(
	ctx context.Context,
	req *componentpb.ListSpaceScopedComponentsRequest,
	opts ...grpc.CallOption,
) (*componentpb.ListSpaceScopedComponentsResponse, error) {
	return m.listSpaceScopedFn(ctx, req, opts...)
}

func TestSelectHandlers_SpaceScopedCLBs_AuthAndIdentityForwarding(t *testing.T) {
	t.Run("校验空间权限并透传用户身份后返回公共 CLB 选项", func(t *testing.T) {
		var spaceChecked bool
		spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
			ctx context.Context, req *spacepb.GetSpaceRequest, _ ...grpc.CallOption,
		) (*spacepb.GetSpaceResponse, error) {
			spaceChecked = true
			md, _ := metadata.FromOutgoingContext(ctx)
			assert.Equal(t, []string{"alice"}, md.Get("x-user-id"))
			assert.Equal(t, "space-1", req.SpaceId)
			return &spacepb.GetSpaceResponse{Space: &spacepb.SpaceDetail{Id: req.SpaceId}}, nil
		}}
		compClient := &mockComponentServiceClient{listSpaceScopedFn: func(
			ctx context.Context, req *componentpb.ListSpaceScopedComponentsRequest, _ ...grpc.CallOption,
		) (*componentpb.ListSpaceScopedComponentsResponse, error) {
			md, _ := metadata.FromOutgoingContext(ctx)
			assert.Equal(t, []string{"alice"}, md.Get("x-user-id"))
			assert.Equal(t, "space-1", req.SpaceId)
			assert.Equal(t, "clb", req.ComponentType)
			return &componentpb.ListSpaceScopedComponentsResponse{
				Instances: []*componentpb.ComponentInstance{
					{Name: "shared_clb", DisplayName: "公共网关 CLB"},
					{Name: "shared_clb_2"},
				},
			}, nil
		}}

		handler := NewSelectHandlers(&mockPluginResourceServiceClient{}, spaceClient, zap.NewNop()).
			WithComponentClient(compClient)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/space-clbs?space_id=space-1", nil)
		req.Header.Set("X-User-Id", "alice")
		rec := httptest.NewRecorder()
		handler.SpaceScopedCLBs(rec, req)

		require.True(t, spaceChecked)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var options []SelectOption
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &options))
		require.Equal(t, []SelectOption{
			{Label: "公共网关 CLB (shared_clb)", Value: "shared_clb"},
			{Label: "shared_clb_2", Value: "shared_clb_2"},
		}, options)
	})

	t.Run("无空间读权限时返回 403 且禁止调用组件服务", func(t *testing.T) {
		spaceClient := &mockSpaceServiceClient{getSpaceFn: func(
			context.Context, *spacepb.GetSpaceRequest, ...grpc.CallOption,
		) (*spacepb.GetSpaceResponse, error) {
			return nil, status.Error(codes.PermissionDenied, "denied")
		}}
		compCalled := false
		compClient := &mockComponentServiceClient{listSpaceScopedFn: func(
			context.Context, *componentpb.ListSpaceScopedComponentsRequest, ...grpc.CallOption,
		) (*componentpb.ListSpaceScopedComponentsResponse, error) {
			compCalled = true
			return &componentpb.ListSpaceScopedComponentsResponse{}, nil
		}}

		handler := NewSelectHandlers(&mockPluginResourceServiceClient{}, spaceClient, zap.NewNop()).
			WithComponentClient(compClient)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin-resources/select/space-clbs?space_id=space-other", nil)
		req.Header.Set("X-User-Id", "bob")
		rec := httptest.NewRecorder()
		handler.SpaceScopedCLBs(rec, req)

		require.Equal(t, http.StatusForbidden, rec.Code)
		require.False(t, compCalled, "未通过空间鉴权不应查询组件列表")
	})
}
