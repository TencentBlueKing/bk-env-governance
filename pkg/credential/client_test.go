package credential

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
)

type mockGRPCClient struct {
	listResp *pb.ListCredentialsResponse
	listErr  error

	getResp *pb.GetCredentialDataResponse
	getErr  error

	lastListReq *pb.ListCredentialsRequest
	lastGetReq  *pb.GetCredentialDataRequest
}

func (m *mockGRPCClient) ListCredentials(
	_ context.Context,
	in *pb.ListCredentialsRequest,
	_ ...grpc.CallOption,
) (*pb.ListCredentialsResponse, error) {
	m.lastListReq = in
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.listResp, nil
}

func (m *mockGRPCClient) GetCredentialData(
	_ context.Context,
	in *pb.GetCredentialDataRequest,
	_ ...grpc.CallOption,
) (*pb.GetCredentialDataResponse, error) {
	m.lastGetReq = in
	if m.getErr != nil {
		return nil, m.getErr
	}
	return m.getResp, nil
}

func credData(fields map[string]string) *structpb.Struct {
	payload := make(map[string]any, len(fields))
	for k, v := range fields {
		payload[k] = v
	}
	s, err := structpb.NewStruct(payload)
	if err != nil {
		panic(err)
	}
	return s
}

func TestResolve_UsesSpaceCredential(t *testing.T) {
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{
			Credentials: []*pb.Credential{{
				Id:        "cred-1",
				CreatedAt: timestamppb.New(time.Unix(100, 0)),
			}},
		},
		getResp: &pb.GetCredentialDataResponse{
			Data: credData(map[string]string{
				"user_id":  "space-user",
				"user_key": "space-key",
			}),
		},
	}
	client := NewClient(mock, nil)

	got, err := client.resolve(
		context.Background(),
		"space-1",
		"rainbow",
		ResolveOptions{
			Purpose:      "rainbow_component_action",
			ResourceType: "component_instance",
			ResourceID:   "cmp-1",
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "space-user", got["user_id"])
	assert.Equal(t, "space-key", got["user_key"])

	require.NotNil(t, mock.lastListReq)
	assert.Equal(t, "space-1", mock.lastListReq.SpaceId)
	assert.Equal(t, "rainbow", mock.lastListReq.Type)
	assert.Equal(t, "active", mock.lastListReq.Status)

	require.NotNil(t, mock.lastGetReq)
	assert.Equal(t, "cred-1", mock.lastGetReq.CredentialId)
	assert.Equal(t, "rainbow_component_action", mock.lastGetReq.Purpose)
	assert.Equal(t, "component_instance", mock.lastGetReq.ResourceType)
	assert.Equal(t, "cmp-1", mock.lastGetReq.ResourceId)
}

func TestResolve_ReturnsCredentialNotFoundWhenNoSpaceCredential(t *testing.T) {
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{Credentials: nil},
	}
	client := NewClient(mock, nil)

	_, err := client.resolve(context.Background(), "space-1", "rainbow", ResolveOptions{})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	assert.Nil(t, mock.lastGetReq)
}

func TestResolve_PicksMostRecentlyUpdatedCredential(t *testing.T) {
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{
			Credentials: []*pb.Credential{
				{
					Id:        "cred-stale",
					CreatedAt: timestamppb.New(time.Unix(200, 0)),
					UpdatedAt: timestamppb.New(time.Unix(100, 0)),
				},
				{
					Id:        "cred-current",
					CreatedAt: timestamppb.New(time.Unix(100, 0)),
					UpdatedAt: timestamppb.New(time.Unix(200, 0)),
				},
			},
		},
		getResp: &pb.GetCredentialDataResponse{
			Data: credData(map[string]string{
				"user_id":  "current-user",
				"user_key": "current-key",
			}),
		},
	}
	client := NewClient(mock, nil)

	got, err := client.resolve(
		context.Background(),
		"space-1",
		"rainbow",
		ResolveOptions{Purpose: "p"},
	)
	require.NoError(t, err)
	assert.Equal(t, "current-user", got["user_id"])
	require.NotNil(t, mock.lastGetReq)
	assert.Equal(t, "cred-current", mock.lastGetReq.CredentialId)
}

func TestResolve_ListErrorPropagates(t *testing.T) {
	listErr := errors.New("rpc unavailable")
	mock := &mockGRPCClient{listErr: listErr}
	client := NewClient(mock, nil)

	_, err := client.resolve(
		context.Background(),
		"space-1",
		"rainbow",
		ResolveOptions{},
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, listErr)
	assert.False(t, errors.Is(err, ErrCredentialNotFound))
}

func TestResolve_GetCredentialDataErrorPropagates(t *testing.T) {
	getErr := errors.New("decrypt failed")
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{
			Credentials: []*pb.Credential{{
				Id:        "cred-1",
				CreatedAt: timestamppb.Now(),
			}},
		},
		getErr: getErr,
	}
	client := NewClient(mock, nil)

	_, err := client.resolve(
		context.Background(),
		"space-1",
		"rainbow",
		ResolveOptions{Purpose: "p"},
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, getErr)
}

func TestSelectLatestCredential_AllZeroTimestamps(t *testing.T) {
	// 测试场景：所有凭证的 CreatedAt 和 UpdatedAt 均为零值时，
	// selectLatestCredential 不应 panic，应返回其中一个凭证。
	// 前置条件：两个凭证均无时间戳
	// 预期结果：返回非 nil 的凭证（slices.MaxFunc 对全等元素返回第一个）
	creds := []*pb.Credential{
		{Id: "cred-a"}, // CreatedAt=nil, UpdatedAt=nil
		{Id: "cred-b"},
	}
	got := selectLatestCredential(creds)
	require.NotNil(t, got)
	assert.Contains(t, []string{"cred-a", "cred-b"}, got.GetId())
}

func TestSelectLatestCredential_FallsBackToCreatedAtWhenUpdatedAtMissing(t *testing.T) {
	// 测试场景：UpdatedAt 缺失时，应使用 CreatedAt 比较。
	// 前置条件：cred-a 的 CreatedAt 更晚，cred-b 无任何时间戳
	// 预期结果：选择 cred-a
	creds := []*pb.Credential{
		{Id: "cred-a", CreatedAt: timestamppb.New(time.Unix(300, 0))},
		{Id: "cred-b"}, // zero time
	}
	got := selectLatestCredential(creds)
	require.NotNil(t, got)
	assert.Equal(t, "cred-a", got.GetId())
}

func TestStructpbToMap_NonStringValuesDropped(t *testing.T) {
	// 测试场景：struct 中包含非 string 类型值（int/bool）时，
	// 这些值应被静默丢弃，仅保留 string 类型字段。
	data, err := structpb.NewStruct(map[string]any{
		"user_id":  "string-val",
		"port":     float64(3306), // protobuf Struct 中数字解析为 float64
		"enabled":  true,
		"user_key": "another-string",
	})
	require.NoError(t, err)

	got, err := structpbToMap(data)
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.Equal(t, "string-val", got["user_id"])
	assert.Equal(t, "another-string", got["user_key"])
	_, hasPort := got["port"]
	assert.False(t, hasPort, "non-string value should be dropped")
	_, hasEnabled := got["enabled"]
	assert.False(t, hasEnabled, "non-string value should be dropped")
}

func TestStructpbToMap_AllNonStringReturnsError(t *testing.T) {
	// 测试场景：struct 中所有值均为非 string 类型时，
	// 结果 map 为空，应返回错误。
	data, err := structpb.NewStruct(map[string]any{
		"port":    float64(3306),
		"enabled": true,
	})
	require.NoError(t, err)

	_, err = structpbToMap(data)
	require.Error(t, err)
}

func TestStructpbToMap_NilReturnsError(t *testing.T) {
	_, err := structpbToMap(nil)
	require.Error(t, err)
}

func TestResolve_GetCredentialDataEmptyReturnsParseError(t *testing.T) {
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{
			Credentials: []*pb.Credential{{
				Id:        "cred-1",
				CreatedAt: timestamppb.Now(),
			}},
		},
		getResp: &pb.GetCredentialDataResponse{
			Data: credData(map[string]string{}),
		},
	}
	client := NewClient(mock, nil)

	_, err := client.resolve(
		context.Background(),
		"space-1",
		"generic",
		ResolveOptions{Purpose: "p"},
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialParse)
}
