// Package credential provides a minimal gRPC client for credential-service with priority resolution.
package credential

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const credentialStatusActive = "active"

// GRPCClient 为凭证解析所需的最小 gRPC 客户端面，credential.CredentialServiceClient 满足该接口。
type GRPCClient interface {
	ListCredentials(
		ctx context.Context,
		in *pb.ListCredentialsRequest,
		opts ...grpc.CallOption,
	) (*pb.ListCredentialsResponse, error)
	GetCredentialData(
		ctx context.Context,
		in *pb.GetCredentialDataRequest,
		opts ...grpc.CallOption,
	) (*pb.GetCredentialDataResponse, error)
}

// ResolveOptions 传递给 GetCredentialData 的审计与用途参数。
type ResolveOptions struct {
	Purpose      string
	ResourceType string
	ResourceID   string
}

// Client 封装 credential-service 的优先级凭证解析。
type Client struct {
	grpc   GRPCClient
	logger log.Logger
}

// NewClient 构造 Client；grpc 可为 credential-service 的 gRPC 客户端。
func NewClient(grpc GRPCClient, logger log.Logger) *Client {
	if logger == nil {
		logger = log.NewNop()
	}
	return &Client{grpc: grpc, logger: logger}
}

// resolve 从 credential-service 获取空间级有效凭证。如果有效凭证不止一个，则返回最近更新过的凭证
func (c *Client) resolve(
	ctx context.Context,
	spaceID, credType string,
	opts ResolveOptions,
) (map[string]string, error) {
	listResp, err := c.grpc.ListCredentials(ctx, &pb.ListCredentialsRequest{
		SpaceId: spaceID,
		Type:    credType,
		Status:  credentialStatusActive,
	})
	if err != nil {
		return nil, err
	}

	creds := listResp.GetCredentials()
	if len(creds) == 0 {
		return nil, ErrCredentialNotFound
	}

	selected := selectLatestCredential(creds)
	if len(creds) > 1 {
		c.logger.Warn("multiple active credentials found, using most recently updated",
			log.String("space_id", spaceID),
			log.String("cred_type", credType),
			log.String("credential_id", selected.GetId()),
			log.Int("count", len(creds)),
		)
	}

	dataResp, err := c.grpc.GetCredentialData(ctx, &pb.GetCredentialDataRequest{
		SpaceId:      spaceID,
		CredentialId: selected.GetId(),
		Purpose:      opts.Purpose,
		ResourceType: opts.ResourceType,
		ResourceId:   opts.ResourceID,
	})
	if err != nil {
		return nil, err
	}

	data, err := structpbToMap(dataResp.GetData())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCredentialParse, err)
	}
	return data, nil
}

func selectLatestCredential(creds []*pb.Credential) *pb.Credential {
	// UpdatedAt 缺失时使用 CreatedAt；均为零值时视为最早，避免被误判为最新凭证。
	effectiveAt := func(c *pb.Credential) time.Time {
		if ts := c.GetUpdatedAt(); ts != nil {
			return ts.AsTime()
		}
		if ts := c.GetCreatedAt(); ts != nil {
			return ts.AsTime()
		}
		return time.Time{}
	}
	return slices.MaxFunc(creds, func(a, b *pb.Credential) int {
		return effectiveAt(a).Compare(effectiveAt(b))
	})
}

func structpbToMap(data *structpb.Struct) (map[string]string, error) {
	if data == nil {
		return nil, errors.New("credential data is nil")
	}
	raw := data.AsMap()
	if len(raw) == 0 {
		return nil, errors.New("credential data is empty")
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil, errors.New("credential data has no fields")
	}
	return out, nil
}
