package credential

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
)

func TestResolveGeneric_ByID_MapsKeyAndValue(t *testing.T) {
	// 测试场景：按凭证 ID 解析空间级 generic 凭证，key 为用户名，value 为密码。
	// 预期结果：直接调用 GetCredentialData（不按类型列举），透传空间与审计参数。
	mock := &mockGRPCClient{getResp: &pb.GetCredentialDataResponse{
		CredentialId: "cred-1",
		Type:         "generic",
		Data:         credData(map[string]string{"key": "repo-user", "value": "repo-pass"}),
	}}
	opts := ResolveOptions{Purpose: "tcaplus_schema", ResourceType: "component_instance", ResourceID: "cmp_1"}

	cred, err := NewClient(mock, nil).ResolveGeneric(context.Background(), "space-1", "cred-1", opts)

	require.NoError(t, err)
	assert.Equal(t, &GenericCredential{Username: "repo-user", Password: "repo-pass"}, cred)
	assert.Nil(t, mock.lastListReq, "按 ID 解析不应列举凭证")
	require.NotNil(t, mock.lastGetReq)
	assert.Equal(t, "space-1", mock.lastGetReq.SpaceId)
	assert.Equal(t, "cred-1", mock.lastGetReq.CredentialId)
	assert.Equal(t, "tcaplus_schema", mock.lastGetReq.Purpose)
	assert.Equal(t, "component_instance", mock.lastGetReq.ResourceType)
	assert.Equal(t, "cmp_1", mock.lastGetReq.ResourceId)
}

func TestResolveGeneric_Unavailable_ShouldReturnSentinel(t *testing.T) {
	// 测试场景：凭证不存在 / 属于其他空间 / 已禁用 / 已过期（凭证服务以错误码前缀返回）。
	// 预期结果：统一为 ErrCredentialUnavailable，错误信息包含「凭证不存在或已禁用」。
	cases := map[string]error{
		"not found":     status.Error(codes.Unknown, "CRD-NF-001: 凭证不存在"),
		"grpc notfound": status.Error(codes.NotFound, "credential not found"),
		"disabled":      status.Error(codes.Unknown, "CRD-VAL-005: 凭证已禁用，无法使用"),
		"expired":       status.Error(codes.Unknown, "CRD-VAL-006: 凭证已过期，需要轮转"),
	}
	for name, getErr := range cases {
		t.Run(name, func(t *testing.T) {
			mock := &mockGRPCClient{getErr: getErr}

			_, err := NewClient(mock, nil).ResolveGeneric(context.Background(), "space-1", "cred-1", ResolveOptions{})

			require.ErrorIs(t, err, ErrCredentialUnavailable)
			assert.Contains(t, err.Error(), "凭证不存在或已禁用")
		})
	}
}

func TestResolveGeneric_OtherErrorPropagates(t *testing.T) {
	cause := errors.New("connection refused")
	mock := &mockGRPCClient{getErr: cause}

	_, err := NewClient(mock, nil).ResolveGeneric(context.Background(), "space-1", "cred-1", ResolveOptions{})

	require.ErrorIs(t, err, cause)
	assert.NotErrorIs(t, err, ErrCredentialUnavailable)
}

func TestResolveGeneric_InvalidData_ShouldFail(t *testing.T) {
	cases := map[string]*pb.GetCredentialDataResponse{
		"missing key":   {Type: "generic", Data: credData(map[string]string{"value": "p"})},
		"missing value": {Type: "generic", Data: credData(map[string]string{"key": "u"})},
		"wrong type":    {Type: "rainbow", Data: credData(map[string]string{"key": "u", "value": "p"})},
	}
	for name, resp := range cases {
		t.Run(name, func(t *testing.T) {
			mock := &mockGRPCClient{getResp: resp}

			_, err := NewClient(mock, nil).ResolveGeneric(context.Background(), "space-1", "cred-1", ResolveOptions{})

			require.ErrorIs(t, err, ErrCredentialDataInvalid)
		})
	}
}

func TestResolveGeneric_EmptyIDs_ShouldFail(t *testing.T) {
	mock := &mockGRPCClient{}

	_, err := NewClient(mock, nil).ResolveGeneric(context.Background(), "", "cred-1", ResolveOptions{})
	require.Error(t, err)
	_, err = NewClient(mock, nil).ResolveGeneric(context.Background(), "space-1", "", ResolveOptions{})
	require.Error(t, err)
	assert.Nil(t, mock.lastGetReq)
}
