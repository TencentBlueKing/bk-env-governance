package tcaplusschema

import (
	"context"
	"fmt"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestHandlerListArtifacts_ValidRequest_ShouldMapNodes(t *testing.T) {
	// 测试场景：Tcaplus schema handler 查询 artifact 列表。
	// 前置条件：BKRepo backend 返回一个合法文件节点。
	// 输入数据：bk_biz_id/branch/version 完整，分页未指定。
	// 预期结果：handler 使用默认分页并裁剪映射为 proto response。
	backend := &fakeBackend{
		listArtifactsFn: func(ctx context.Context, req bkrepo.ListArtifactsRequest) (*bkrepo.ListNodesResponse, error) {
			assert.Equal(t, 639, req.BkBizID)
			assert.Equal(t, "main", req.Branch)
			assert.Equal(t, "1.0.0", req.Version)
			assert.Equal(t, int64(1), req.PageNumber)
			assert.Equal(t, int64(20), req.PageSize)
			return &bkrepo.ListNodesResponse{
				Nodes: []bkrepo.Node{{
					Name:             "schema.tgz",
					Size:             1024,
					SHA256:           "abc123",
					LastModifiedDate: "2026-06-25T12:00:00Z",
					LastModifiedBy:   "alice",
				}},
				PageNumber: 1,
				PageSize:   20,
				Total:      1,
			}, nil
		},
	}
	handler := NewHandler(backend, zap.NewNop())

	var resp pb.ListTcaplusSchemaNodesResponse
	err := handler.ListTcaplusSchemaArtifacts(context.Background(), &pb.ListTcaplusSchemaArtifactsRequest{
		BkBizId: 639,
		Branch:  "main",
		Version: "1.0.0",
	}, &resp)
	require.NoError(t, err)
	require.Len(t, resp.Nodes, 1)
	assert.Equal(t, "schema.tgz", resp.Nodes[0].Name)
	assert.Equal(t, int64(1024), resp.Nodes[0].Size)
	assert.Equal(t, "abc123", resp.Nodes[0].Sha256)
	assert.Equal(t, int64(1), resp.Total)
}

func TestHandlerListVersions_MissingBranch_ShouldReturnInvalidArgument(t *testing.T) {
	// 测试场景：查询 version 时缺少 branch。
	// 前置条件：backend 不应被调用。
	// 输入数据：bk_biz_id 有值但 branch 为空。
	// 预期结果：返回 InvalidArgument。
	handler := NewHandler(&fakeBackend{}, zap.NewNop())

	var resp pb.ListTcaplusSchemaNodesResponse
	err := handler.ListTcaplusSchemaVersions(context.Background(), &pb.ListTcaplusSchemaVersionsRequest{
		BkBizId: 639,
	}, &resp)
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

type fakeCredResolver struct {
	cred     *credgrpc.GenericCredential
	err      error
	requests []string
	opts     []credgrpc.ResolveOptions
}

func (f *fakeCredResolver) ResolveGeneric(
	_ context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
) (*credgrpc.GenericCredential, error) {
	f.requests = append(f.requests, spaceID+"/"+credentialID)
	f.opts = append(f.opts, opts)
	if f.err != nil {
		return nil, f.err
	}
	return f.cred, nil
}

func TestHandlerListBranches_WithCredential_ShouldQueryBusinessRepo(t *testing.T) {
	// 测试场景：表单选择了空间级 generic 凭证与业务仓库。
	// 预期结果：按 (space_id, credential_id) 解析凭证（用途审计为下拉查询），用业务仓库与凭证账号列目录。
	var got bkrepo.ListBranchesRequest
	backend := &fakeBackend{listBranchesFn: func(_ context.Context, req bkrepo.ListBranchesRequest) (*bkrepo.ListNodesResponse, error) {
		got = req
		return &bkrepo.ListNodesResponse{}, nil
	}}
	cred := &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "biz-user", Password: "biz-pass"}}
	handler := NewHandler(backend, zap.NewNop()).WithCredentialResolver(cred)

	var resp pb.ListTcaplusSchemaNodesResponse
	err := handler.ListTcaplusSchemaBranches(context.Background(), &pb.ListTcaplusSchemaBranchesRequest{
		BkBizId: 639, SpaceId: "space-1", CredentialId: "cred-1", Project: "game-proj", Repo: "tcaplus-schema",
	}, &resp)

	require.NoError(t, err)
	assert.Equal(t, []string{"space-1/cred-1"}, cred.requests)
	assert.Equal(t, credgrpc.ResolveOptions{Purpose: "list_tcaplus_schema", ResourceType: "space", ResourceID: "space-1"},
		cred.opts[0])
	assert.Equal(t, &bkrepo.Repository{
		Project: "game-proj", Repo: "tcaplus-schema", Username: "biz-user", Password: "biz-pass",
	}, got.Repository)
}

func TestHandlerListVersionsAndArtifacts_WithCredential_ShouldPassRepository(t *testing.T) {
	var versions bkrepo.ListVersionsRequest
	var artifacts bkrepo.ListArtifactsRequest
	backend := &fakeBackend{
		listVersionsFn: func(_ context.Context, req bkrepo.ListVersionsRequest) (*bkrepo.ListNodesResponse, error) {
			versions = req
			return &bkrepo.ListNodesResponse{}, nil
		},
		listArtifactsFn: func(_ context.Context, req bkrepo.ListArtifactsRequest) (*bkrepo.ListNodesResponse, error) {
			artifacts = req
			return &bkrepo.ListNodesResponse{}, nil
		},
	}
	cred := &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "u", Password: "p"}}
	handler := NewHandler(backend, zap.NewNop()).WithCredentialResolver(cred)

	var resp pb.ListTcaplusSchemaNodesResponse
	require.NoError(t, handler.ListTcaplusSchemaVersions(context.Background(), &pb.ListTcaplusSchemaVersionsRequest{
		BkBizId: 639, Branch: "main", SpaceId: "space-1", CredentialId: "cred-1", Project: "game", Repo: "schema",
	}, &resp))
	require.NoError(t, handler.ListTcaplusSchemaArtifacts(context.Background(), &pb.ListTcaplusSchemaArtifactsRequest{
		BkBizId: 639, Branch: "main", Version: "1.0.0",
		SpaceId: "space-1", CredentialId: "cred-1", Project: "game", Repo: "schema",
	}, &resp))

	require.NotNil(t, versions.Repository)
	assert.Equal(t, "game", versions.Repository.Project)
	require.NotNil(t, artifacts.Repository)
	assert.Equal(t, "schema", artifacts.Repository.Repo)
}

func TestHandlerListBranches_WithoutCredential_ShouldUsePlatformRepo(t *testing.T) {
	var got bkrepo.ListBranchesRequest
	backend := &fakeBackend{listBranchesFn: func(_ context.Context, req bkrepo.ListBranchesRequest) (*bkrepo.ListNodesResponse, error) {
		got = req
		return &bkrepo.ListNodesResponse{}, nil
	}}
	cred := &fakeCredResolver{}
	handler := NewHandler(backend, zap.NewNop()).WithCredentialResolver(cred)

	var resp pb.ListTcaplusSchemaNodesResponse
	require.NoError(t, handler.ListTcaplusSchemaBranches(context.Background(),
		&pb.ListTcaplusSchemaBranchesRequest{BkBizId: 639}, &resp))

	assert.Nil(t, got.Repository)
	assert.Empty(t, cred.requests)
}

func TestHandlerListBranches_InvalidCredentialRequest(t *testing.T) {
	// 测试场景：凭证参数不完整、解析器未配置或凭证不可用。
	// 预期结果：返回对应 gRPC 错误码，不访问 bkrepo。
	full := func() *pb.ListTcaplusSchemaBranchesRequest {
		return &pb.ListTcaplusSchemaBranchesRequest{
			BkBizId: 639, SpaceId: "space-1", CredentialId: "cred-1", Project: "game", Repo: "schema",
		}
	}
	cases := map[string]struct {
		mutate   func(*pb.ListTcaplusSchemaBranchesRequest)
		cred     CredentialResolver
		code     codes.Code
		contains string
	}{
		"missing space": {mutate: func(r *pb.ListTcaplusSchemaBranchesRequest) { r.SpaceId = "" },
			cred: &fakeCredResolver{}, code: codes.InvalidArgument},
		"missing repo": {mutate: func(r *pb.ListTcaplusSchemaBranchesRequest) { r.Repo = "" },
			cred: &fakeCredResolver{}, code: codes.InvalidArgument},
		"resolver not configured": {cred: nil, code: codes.Unavailable},
		"credential unavailable": {cred: &fakeCredResolver{err: fmt.Errorf("%w: cred-1", credgrpc.ErrCredentialUnavailable)},
			code: codes.FailedPrecondition, contains: "凭证不存在或已禁用"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			backend := &fakeBackend{listBranchesFn: func(context.Context, bkrepo.ListBranchesRequest) (*bkrepo.ListNodesResponse, error) {
				called = true
				return &bkrepo.ListNodesResponse{}, nil
			}}
			handler := NewHandler(backend, zap.NewNop())
			if tc.cred != nil {
				handler = handler.WithCredentialResolver(tc.cred)
			}
			req := full()
			if tc.mutate != nil {
				tc.mutate(req)
			}

			var resp pb.ListTcaplusSchemaNodesResponse
			err := handler.ListTcaplusSchemaBranches(context.Background(), req, &resp)

			require.Error(t, err)
			assert.Equal(t, tc.code, status.Code(err))
			assert.Contains(t, err.Error(), tc.contains)
			assert.False(t, called)
		})
	}
}

type fakeBackend struct {
	listBranchesFn  func(context.Context, bkrepo.ListBranchesRequest) (*bkrepo.ListNodesResponse, error)
	listVersionsFn  func(context.Context, bkrepo.ListVersionsRequest) (*bkrepo.ListNodesResponse, error)
	listArtifactsFn func(context.Context, bkrepo.ListArtifactsRequest) (*bkrepo.ListNodesResponse, error)
}

func (f *fakeBackend) ListBranches(
	ctx context.Context,
	req bkrepo.ListBranchesRequest,
) (*bkrepo.ListNodesResponse, error) {
	return f.listBranchesFn(ctx, req)
}

func (f *fakeBackend) ListVersions(
	ctx context.Context,
	req bkrepo.ListVersionsRequest,
) (*bkrepo.ListNodesResponse, error) {
	return f.listVersionsFn(ctx, req)
}

func (f *fakeBackend) ListArtifacts(
	ctx context.Context,
	req bkrepo.ListArtifactsRequest,
) (*bkrepo.ListNodesResponse, error) {
	return f.listArtifactsFn(ctx, req)
}
