package space

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

// grpcErrorFromExtAPI 把 pkg/extapi/gateway 的哨兵错误转为 gRPC error。
// action 用于失败描述。
func grpcErrorFromExtAPI(err error, action string) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, gateway.ErrAPIURLRequired):
		return status.Error(codes.Unavailable, "第三方服务未配置")
	case errors.Is(err, gateway.ErrCredentialRequired):
		return status.Error(codes.Unauthenticated, "missing user credential")
	case errors.Is(err, gateway.ErrUsernameRequired):
		return status.Error(codes.Unauthenticated, "missing user identity")
	case errors.Is(err, gateway.ErrUnauthenticated):
		return status.Errorf(codes.Unauthenticated, "%s失败: %v", action, err)
	case errors.Is(err, gateway.ErrPermissionDenied):
		return status.Errorf(codes.PermissionDenied, "%s失败: %v", action, err)
	case errors.Is(err, gateway.ErrInvalidArgument):
		return status.Errorf(codes.InvalidArgument, "%s失败: %v", action, err)
	default:
		return status.Errorf(codes.Internal, "%s失败: %v", action, err)
	}
}
