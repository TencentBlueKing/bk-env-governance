package tcapluszone

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	tcaplusplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/tcaplus"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

type fakeBackend struct {
	sets  []SetInfo
	err   error
	creds []tcaplusplugin.OMSCredential
}

func (f *fakeBackend) ListSets(ctx context.Context, _ int64) ([]SetInfo, error) {
	cred, _ := tcaplusplugin.OMSCredentialFrom(ctx)
	f.creds = append(f.creds, cred)
	return f.sets, f.err
}

type fakeCredResolver struct {
	cred                  *credgrpc.GenericCredential
	err                   error
	spaceID, credentialID string
	opts                  credgrpc.ResolveOptions
}

func (f *fakeCredResolver) ResolveGeneric(
	_ context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
) (*credgrpc.GenericCredential, error) {
	f.spaceID, f.credentialID, f.opts = spaceID, credentialID, opts
	return f.cred, f.err
}

func validCred() *fakeCredResolver {
	return &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "biz-sid", Password: "biz-skey"}}
}

func setsRequest(appID int64) *pb.ListTcaplusSetsRequest {
	return &pb.ListTcaplusSetsRequest{AppId: appID, SpaceId: "space-1", CredentialId: "cred-oms"}
}

func TestListTcaplusSets_ShouldQueryWithSpaceCredential(t *testing.T) {
	// 测试场景：表单选择空间级 OMS 凭证后查询 App 407 的 Set。
	// 预期结果：按 (space_id, credential_id) 解析凭证并带下拉审计参数，以凭证密钥调用 OMS 并返回 Set 列表。
	backend := &fakeBackend{sets: []SetInfo{{SetID: 21, SetName: "南京自研云测试"}}}
	cred := validCred()
	rsp := &pb.ListTcaplusSetsResponse{}

	err := NewHandler(backend, nil).WithCredentialResolver(cred).ListTcaplusSets(context.Background(), setsRequest(407), rsp)

	require.NoError(t, err)
	require.Len(t, rsp.Sets, 1)
	assert.Equal(t, int64(21), rsp.Sets[0].SetId)
	assert.Equal(t, "南京自研云测试", rsp.Sets[0].SetName)
	assert.Equal(t, "space-1", cred.spaceID)
	assert.Equal(t, "cred-oms", cred.credentialID)
	assert.Equal(t, credgrpc.ResolveOptions{Purpose: "list_tcaplus_sets", ResourceType: "space", ResourceID: "space-1"}, cred.opts)
	assert.Equal(t, []tcaplusplugin.OMSCredential{{SecretID: "biz-sid", SecretKey: "biz-skey"}}, backend.creds)
}

func TestListTcaplusSets_MissingSpaceOrCredential_ShouldBeInvalidArgument(t *testing.T) {
	// 测试场景：请求缺少 space_id 或 credential_id（平台不再提供全局 OMS 密钥）。
	// 预期结果：返回 InvalidArgument，不访问 OMS。
	for name, req := range map[string]*pb.ListTcaplusSetsRequest{
		"no_credential": {AppId: 407, SpaceId: "space-1"},
		"no_space":      {AppId: 407, CredentialId: "cred-oms"},
	} {
		t.Run(name, func(t *testing.T) {
			backend := &fakeBackend{}
			err := NewHandler(backend, nil).WithCredentialResolver(validCred()).
				ListTcaplusSets(context.Background(), req, &pb.ListTcaplusSetsResponse{})

			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Empty(t, backend.creds)
		})
	}
}

func TestListTcaplusSets_CredentialErrors(t *testing.T) {
	// 测试场景：凭证不存在 / 已禁用、不是 generic 凭证、凭证服务故障。
	// 预期结果：前两者返回 FailedPrecondition 并说明原因，故障返回 Unavailable；均不访问 OMS。
	cases := map[string]struct {
		err  error
		code codes.Code
		msg  string
	}{
		"unavailable": {fmt.Errorf("%w: cred-oms", credgrpc.ErrCredentialUnavailable), codes.FailedPrecondition,
			"Tcaplus OMS 凭证不存在或已禁用: credential_id=cred-oms"},
		"invalid": {fmt.Errorf("%w: no value", credgrpc.ErrCredentialDataInvalid), codes.FailedPrecondition,
			"key (SecretId) and value (SecretKey)"},
		"service_down": {errors.New("connection refused"), codes.Unavailable, "resolve tcaplus OMS credential"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			backend := &fakeBackend{}
			err := NewHandler(backend, nil).WithCredentialResolver(&fakeCredResolver{err: tc.err}).
				ListTcaplusSets(context.Background(), setsRequest(407), &pb.ListTcaplusSetsResponse{})

			st := status.Convert(err)
			assert.Equal(t, tc.code, st.Code())
			assert.Contains(t, st.Message(), tc.msg)
			assert.Empty(t, backend.creds)
		})
	}
}

func TestListTcaplusSets_OMSBusinessErrorShouldExplainCredentialScope(t *testing.T) {
	// 测试场景：所选 OMS 凭证无权访问用户填写的 App（OMS code=108）。
	// 预期结果：返回 PermissionDenied，说明所选凭证无法访问该 App 并保留 OMS 原文。
	handler := NewHandler(&fakeBackend{err: &tcaplusplugin.OMSBusinessError{
		RawCode: 108, Message: "您没有权限操作此项目(app_id=2)",
	}}, nil).WithCredentialResolver(validCred())

	err := handler.ListTcaplusSets(context.Background(), setsRequest(2), &pb.ListTcaplusSetsResponse{})

	st := status.Convert(err)
	assert.Equal(t, codes.PermissionDenied, st.Code())
	assert.Equal(t, "所选 Tcaplus OMS 凭证无法访问 App 2：您没有权限操作此项目(app_id=2)", st.Message())
}

func TestListTcaplusSets_TransportErrorShouldBeUnavailable(t *testing.T) {
	// 测试场景：OMS 网络不可达。
	// 预期结果：返回 Unavailable，信息说明 OMS 暂不可用。
	handler := NewHandler(&fakeBackend{err: errors.New("execute tcaplus OMS request: context deadline exceeded")}, nil).
		WithCredentialResolver(validCred())

	err := handler.ListTcaplusSets(context.Background(), setsRequest(2), &pb.ListTcaplusSetsResponse{})

	st := status.Convert(err)
	assert.Equal(t, codes.Unavailable, st.Code())
	assert.Contains(t, st.Message(), "Tcaplus OMS 暂不可用")
}
