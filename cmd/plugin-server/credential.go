package main

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	credentialpb "github.com/Tencent/bk-env-governance/api/proto/credential"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
)

// environmentServiceName 是凭证服务所在 environment-server 在注册中心的服务名。
const environmentServiceName = "bk-env-governance.environment"

// newCredentialClient 经注册中心连接 environment-server 的凭证服务，供 Tcaplus 表结构与 Set 下拉按凭证 ID 解析账号与密钥。
// 调用前须已执行 resolver.RegisterBuilder。
func newCredentialClient(logger log.Logger) (*credgrpc.Client, func()) {
	conn, err := grpc.NewClient(resolver.BuildTarget(environmentServiceName),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	)
	if err != nil {
		logger.Fatal("failed to create environment-server gRPC connection", log.Error(err))
	}
	closeFn := func() {
		if err := conn.Close(); err != nil {
			logger.Error("failed to close environment-server gRPC connection", log.Error(err))
		}
	}
	return credgrpc.NewClient(credentialpb.NewCredentialServiceClient(conn), logger), closeFn
}
