// Package auth provides unified user identity extraction from gRPC metadata.
// Gateway's AuthMiddleware writes X-User-Id / X-User-Name / X-User-Display-Name
// headers after authentication, and gRPC-Gateway forwards them as metadata.
package auth

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const (
	metadataKeyUserID      = "x-user-id"
	metadataKeyUsername    = "x-user-name"
	metadataKeyDisplayName = "x-user-display-name"

	// ExecutionContextUserID 是异步任务链路中透传操作人用户 ID 的上下文键。
	ExecutionContextUserID = "operator_user_id"
	// ExecutionContextUsername 是异步任务链路中透传操作人登录名的上下文键。
	ExecutionContextUsername = "operator_username"
	// ExecutionContextDisplayName 是异步任务链路中透传操作人展示名的上下文键。
	ExecutionContextDisplayName = "operator_display_name"
	// ExecutionContextLastEditedBy 是异步任务链路中透传组件最后编辑人的上下文键。
	ExecutionContextLastEditedBy = "last_edited_by"

	// SystemOperator 系统操作人
	SystemOperator = "system"
)

// UserInfo holds user identity extracted from gRPC metadata.
type UserInfo struct {
	UserID      string
	Username    string
	DisplayName string
}

// GetUserInfo extracts full user info from gRPC incoming metadata.
func GetUserInfo(ctx context.Context) UserInfo {
	return UserInfo{
		UserID:      metadataValue(ctx, metadataKeyUserID),
		Username:    metadataValue(ctx, metadataKeyUsername),
		DisplayName: metadataValue(ctx, metadataKeyDisplayName),
	}
}

func metadataValue(ctx context.Context, key string) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// WithUserInfo merges user info into incoming gRPC metadata so downstream code
// that relies on auth.GetOperator can work in async task execution contexts.
func WithUserInfo(ctx context.Context, info UserInfo) context.Context {
	if strings.TrimSpace(info.UserID) == "" &&
		strings.TrimSpace(info.Username) == "" &&
		strings.TrimSpace(info.DisplayName) == "" {
		return ctx
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		md = metadata.MD{}
	} else {
		md = md.Copy()
	}

	if info.UserID != "" && len(md.Get(metadataKeyUserID)) == 0 {
		md.Set(metadataKeyUserID, info.UserID)
	}
	if info.Username != "" && len(md.Get(metadataKeyUsername)) == 0 {
		md.Set(metadataKeyUsername, info.Username)
	}
	if info.DisplayName != "" && len(md.Get(metadataKeyDisplayName)) == 0 {
		md.Set(metadataKeyDisplayName, info.DisplayName)
	}

	return metadata.NewIncomingContext(ctx, md)
}

// ExecutionContextFromUserInfo converts user info to the async execution context map.
func ExecutionContextFromUserInfo(info UserInfo) map[string]string {
	ctxMap := make(map[string]string, 3)
	if info.UserID != "" {
		ctxMap[ExecutionContextUserID] = info.UserID
	}
	if info.Username != "" {
		ctxMap[ExecutionContextUsername] = info.Username
	}
	if info.DisplayName != "" {
		ctxMap[ExecutionContextDisplayName] = info.DisplayName
	}
	if len(ctxMap) == 0 {
		return nil
	}
	return ctxMap
}

// UserInfoFromExecutionContext restores user info from the async execution context map.
func UserInfoFromExecutionContext(ctxMap map[string]string) UserInfo {
	if len(ctxMap) == 0 {
		return UserInfo{}
	}
	return UserInfo{
		UserID:      strings.TrimSpace(ctxMap[ExecutionContextUserID]),
		Username:    strings.TrimSpace(ctxMap[ExecutionContextUsername]),
		DisplayName: strings.TrimSpace(ctxMap[ExecutionContextDisplayName]),
	}
}

// GetUserID is a shortcut to retrieve the user ID (bk_uid).
func GetUserID(ctx context.Context) string {
	return GetUserInfo(ctx).UserID
}

// GetUsername is a shortcut to retrieve the username.
func GetUsername(ctx context.Context) string {
	return GetUserInfo(ctx).Username
}

// GetOperator returns a human-readable operator identifier suitable for
// CreatedBy / UpdatedBy / ChangedBy audit fields.
// Priority: Username > UserID > SystemOperator.
func GetOperator(ctx context.Context) string {
	info := GetUserInfo(ctx)
	if info.Username != "" {
		return info.Username
	}
	if info.UserID != "" {
		return info.UserID
	}
	return SystemOperator
}

// ForwardUserIdentity 在内部 gRPC 请求中保留已认证的操作人，并保留其他出站元数据。
func ForwardUserIdentity(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn,
	invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	return invoke(ForwardUserInfoToOutgoing(ctx), method, req, reply, conn, opts...)
}

// ForwardUserInfoToOutgoing 将入站请求中的身份写入下游请求。
func ForwardUserInfoToOutgoing(ctx context.Context) context.Context {
	incoming, _ := metadata.FromIncomingContext(ctx)
	outgoing, _ := metadata.FromOutgoingContext(ctx)
	md := outgoing.Copy()
	for _, key := range []string{metadataKeyUserID, metadataKeyUsername, metadataKeyDisplayName} {
		if values := incoming.Get(key); len(values) > 0 {
			md.Set(key, values[0])
		}
	}
	return metadata.NewOutgoingContext(ctx, md)
}
