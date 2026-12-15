package credential

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
)

// 注意：resolve 的通用逻辑（多凭证选择、list/get error 传播、not found）
// 已在 client_test.go 中覆盖，此处仅测试 RainbowCredential 特有逻辑：
// IsValid 校验、字段映射、数据缺失校验。

func TestRainbowCredential_IsValid(t *testing.T) {
	assert.False(t, RainbowCredential{}.IsValid())
	assert.False(t, RainbowCredential{UserID: "u"}.IsValid())
	assert.False(t, RainbowCredential{UserKey: "k"}.IsValid())
	assert.True(t, RainbowCredential{UserID: "u", UserKey: "k"}.IsValid())
}

func TestResolveRainbow_MapsFieldsFromCredentialData(t *testing.T) {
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

	got, err := client.ResolveRainbow(
		context.Background(),
		"space-1",
		ResolveOptions{Purpose: "p"},
	)
	require.NoError(t, err)
	assert.Equal(t, &RainbowCredential{UserID: "space-user", UserKey: "space-key"}, got)
}

func TestResolveRainbow_MissingFieldsReturnsDataInvalid(t *testing.T) {
	mock := &mockGRPCClient{
		listResp: &pb.ListCredentialsResponse{
			Credentials: []*pb.Credential{{
				Id:        "cred-1",
				CreatedAt: timestamppb.Now(),
			}},
		},
		getResp: &pb.GetCredentialDataResponse{
			Data: credData(map[string]string{"user_id": "only-id"}),
		},
	}
	client := NewClient(mock, nil)

	_, err := client.ResolveRainbow(
		context.Background(),
		"space-1",
		ResolveOptions{Purpose: "p"},
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialDataInvalid)
}
