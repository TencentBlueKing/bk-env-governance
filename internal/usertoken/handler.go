package usertoken

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/usertoken"
)

// TokenSource 内部接口背后的令牌来源，通常为 Manager。
type TokenSource interface {
	Get(ctx context.Context, username string) (AccessToken, error)
	Invalidate(ctx context.Context, username string) error
}

// Handler UserTokenService 实现。与其他内部 gRPC 接口一样经 AuthWrapper，未登记 permissions。
type Handler struct {
	source  TokenSource
	enabled bool
	logger  *zap.Logger
}

var _ pb.UserTokenServiceHandler = (*Handler)(nil)

// NewHandler 构造 Handler。enabled 为假时取令牌一律返回 NotFound。
func NewHandler(source TokenSource, enabled bool, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{source: source, enabled: enabled, logger: logger}
}

// GetUserAccessToken 返回用户的有效令牌。
func (h *Handler) GetUserAccessToken(
	ctx context.Context, req *pb.GetUserAccessTokenRequest, rsp *pb.GetUserAccessTokenResponse,
) error {
	username, err := checkUsername(req.GetUsername())
	if err != nil {
		return err
	}
	if !h.enabled {
		return status.Error(codes.NotFound, ErrNotFound.Error())
	}
	tok, err := h.source.Get(ctx, username)
	if errors.Is(err, ErrNotFound) {
		h.logger.Info("user token access", zap.String("username", username), zap.String("result", "not_found"))
		return status.Error(codes.NotFound, ErrNotFound.Error())
	}
	if err != nil {
		h.logger.Error("user token access failed", zap.String("username", username), zap.Error(err))
		return status.Error(codes.Internal, "usertoken: get access token failed")
	}
	h.logger.Info("user token access", zap.String("username", username), zap.String("result", "ok"))
	rsp.AccessToken = tok.Value
	rsp.ExpiresAt = timestamppb.New(tok.ExpiresAt)
	return nil
}

// InvalidateUserAccessToken 删除用户令牌。
func (h *Handler) InvalidateUserAccessToken(
	ctx context.Context, req *pb.InvalidateUserAccessTokenRequest, _ *emptypb.Empty,
) error {
	username, err := checkUsername(req.GetUsername())
	if err != nil || !h.enabled {
		return err
	}
	if err := h.source.Invalidate(ctx, username); err != nil {
		h.logger.Error("user token invalidate failed", zap.String("username", username), zap.Error(err))
		return status.Error(codes.Internal, "usertoken: invalidate failed")
	}
	return nil
}

func checkUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", status.Error(codes.InvalidArgument, "usertoken: username is required")
	}
	return username, nil
}
