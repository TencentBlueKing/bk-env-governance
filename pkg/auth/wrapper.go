// Package auth provides package functionality.
package auth

import (
	"context"

	"go-micro.dev/v5/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SpaceScoped is satisfied by any proto request with a GetSpaceId() method.
type SpaceScoped interface {
	GetSpaceId() string
}

// EnvironmentScoped is satisfied by any proto request with a GetEnvironmentId() method.
type EnvironmentScoped interface {
	GetEnvironmentId() string
}

// MethodPermission declares the permission required by a gRPC method.
type MethodPermission struct {
	Permission   string // required permission, e.g. "env:deploy"
	ResourceType string // "space" or "environment"
	// AllowServiceCall 放行无用户身份的内部服务调用；网关会拒绝未认证请求，
	// 因此无身份请求只可能来自内网服务。带用户身份时仍按 Permission 校验。
	AllowServiceCall bool
}

// AuthWrapper returns a go-micro HandlerWrapper that performs authorization
// based on a declarative method-to-permission mapping.
//
//   - permissions maps "ServiceName.MethodName" to the required permission.
//   - skipMethods lists methods that should bypass middleware authorization
//     (the service layer handles them, e.g. self-removal logic).
//   - Methods not present in either map are allowed through without checks.
func AuthWrapper(
	authorizer Authorizer,
	permissions map[string]MethodPermission,
	skipMethods map[string]bool,
) server.HandlerWrapper {
	return func(next server.HandlerFunc) server.HandlerFunc {
		return func(ctx context.Context, req server.Request, rsp interface{}) error {
			method := req.Method()

			if skipMethods[method] {
				return next(ctx, req, rsp)
			}

			perm, ok := permissions[method]
			if !ok {
				return next(ctx, req, rsp)
			}

			userID := GetUserID(ctx)
			if userID == "" {
				if perm.AllowServiceCall {
					return next(ctx, req, rsp)
				}
				return status.Error(codes.Unauthenticated, ErrUnauthenticated.Error())
			}

			body := req.Body()

			var spaceID string
			if scoped, ok := body.(SpaceScoped); ok {
				spaceID = scoped.GetSpaceId()
			}
			if spaceID == "" {
				return next(ctx, req, rsp)
			}

			var resourceID string
			if perm.ResourceType == "environment" {
				if scoped, ok := body.(EnvironmentScoped); ok {
					resourceID = scoped.GetEnvironmentId()
				}
			}

			result, err := authorizer.CheckPermission(ctx, &CheckRequest{
				SpaceID:      spaceID,
				UserID:       userID,
				Permission:   perm.Permission,
				ResourceType: perm.ResourceType,
				ResourceID:   resourceID,
			})
			if err != nil {
				return err
			}
			if !result.Allowed {
				if result.Reason == "空间不存在" {
					return status.Error(codes.NotFound, "space not found")
				}
				return status.Error(codes.PermissionDenied, ErrPermissionDenied.Error())
			}

			return next(ctx, req, rsp)
		}
	}
}
