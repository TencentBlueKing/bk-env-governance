// Package audit provides package functionality.
package audit

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	memberpb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	storeaudit "github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// memberPermissionsClient is the subset of gRPC MemberService needed for audit reads.
type memberPermissionsClient interface {
	GetUserPermissions(
		ctx context.Context,
		in *memberpb.GetUserPermissionsRequest,
		opts ...grpc.CallOption,
	) (*memberpb.GetUserPermissionsResponse, error)
}

func rowAuthzFromMemberPermissions(
	userID string,
	perm *memberpb.GetUserPermissionsResponse,
) *storeaudit.RowAuthzFilter {
	if perm == nil {
		return nil
	}
	if perm.GetRole() == member.RoleSpaceAdmin {
		return nil
	}
	sc := perm.GetScope()
	if sc == nil || sc.GetType() == "" || sc.GetType() == model.ScopeTypeSpace {
		return &storeaudit.RowAuthzFilter{Mode: storeaudit.RowAuthzModeSpaceNonAdmin, UserID: userID}
	}
	if sc.GetType() == model.ScopeTypeEnvironment {
		ids := append([]string(nil), sc.GetEnvironmentIds()...)
		return &storeaudit.RowAuthzFilter{Mode: storeaudit.RowAuthzModeEnvironment, UserID: userID, EnvIDs: ids}
	}
	return &storeaudit.RowAuthzFilter{Mode: storeaudit.RowAuthzModeEnvironment, UserID: userID, EnvIDs: nil}
}

func auditLogVisible(log *model.AuditLog, authz *storeaudit.RowAuthzFilter) bool {
	if authz == nil {
		return true
	}
	if log.Operator.UserID == authz.UserID {
		return true
	}
	switch authz.Mode {
	case storeaudit.RowAuthzModeNone:
		return true
	case storeaudit.RowAuthzModeSpaceNonAdmin:
		envID := log.Labels["environment_id"]
		return envID != ""
	case storeaudit.RowAuthzModeEnvironment:
		envID := log.Labels["environment_id"]
		for _, id := range authz.EnvIDs {
			if id == envID {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (s *Service) resolveQueryAuthz(ctx context.Context, spaceID string) (*storeaudit.RowAuthzFilter, error) {
	if spaceID == "" {
		return nil, status.Error(codes.InvalidArgument, "space_id is required")
	}
	userID := auth.GetUserID(ctx)
	if userID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing user identity")
	}
	if s.memberClient == nil {
		return nil, status.Error(codes.Internal, "member service client is not configured")
	}
	perm, err := s.memberClient.GetUserPermissions(ctx, &memberpb.GetUserPermissionsRequest{
		SpaceId: spaceID,
		UserId:  userID,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			return nil, status.Error(codes.PermissionDenied, "access denied")
		}
		return nil, err
	}
	return rowAuthzFromMemberPermissions(userID, perm), nil
}
