// Package member provides package functionality.
package member

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles member gRPC requests.
type Handler struct {
	svc *Service
}

// HandlerOption configures the Handler.
type HandlerOption func(*Handler)

// WithAuthorizer sets the authorizer for the member handler's service.
func WithAuthorizer(a auth.Authorizer) HandlerOption {
	return func(h *Handler) {
		h.svc.authorizer = a
	}
}

// WithHandlerAuditHelper sets the audit helper on the member service.
func WithHandlerAuditHelper(h *audithelper.Helper) HandlerOption {
	return func(hnd *Handler) {
		hnd.svc.auditHelper = h
	}
}

// WithHandlerIAMSyncer 注入空间 IAM 同步。
func WithHandlerIAMSyncer(syncer IAMSyncer) HandlerOption {
	return func(hnd *Handler) {
		hnd.svc.iamSyncer = syncer
	}
}

// NewHandler creates a new member handler.
func NewHandler(
	memberStore memberstore.MemberStore,
	roleStore memberstore.RoleStore,
	spaceStore spacestore.SpaceStore,
	envStore environmentstore.EnvironmentStore,
	componentStore componentstore.ComponentInstanceStore,
	opts ...HandlerOption,
) *Handler {
	h := &Handler{
		svc: NewService(
			WithMemberStore(memberStore),
			WithRoleStore(roleStore),
			WithSpaceStore(spaceStore),
			WithEnvironmentStore(envStore),
			WithComponentStore(componentStore),
		),
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// AddMember handles add member request.
func (h *Handler) AddMember(ctx context.Context, req *pb.AddMemberRequest, rsp *pb.AddMemberResponse) error {
	result, err := h.svc.AddMember(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.AddMemberResponse{
		Member: result.Member,
	}
	return nil
}

// RemoveMember handles remove member request.
func (h *Handler) RemoveMember(ctx context.Context, req *pb.RemoveMemberRequest, rsp *emptypb.Empty) error {
	return toGRPCError(h.svc.RemoveMember(ctx, req))
}

// GetMember handles get member request.
func (h *Handler) GetMember(ctx context.Context, req *pb.GetMemberRequest, rsp *pb.GetMemberResponse) error {
	result, err := h.svc.GetMember(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.GetMemberResponse{
		Member: result.Member,
	}
	return nil
}

// UpdateMember handles update member request.
func (h *Handler) UpdateMember(ctx context.Context, req *pb.UpdateMemberRequest, rsp *pb.UpdateMemberResponse) error {
	result, err := h.svc.UpdateMember(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.UpdateMemberResponse{
		Member: result.Member,
	}
	return nil
}

// ListMembers handles list members request.
func (h *Handler) ListMembers(ctx context.Context, req *pb.ListMembersRequest, rsp *pb.ListMembersResponse) error {
	result, err := h.svc.ListMembers(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.ListMembersResponse{
		Members:  result.Members,
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}
	return nil
}

// BatchAddMembers handles batch add members request.
func (h *Handler) BatchAddMembers(
	ctx context.Context,
	req *pb.BatchAddMembersRequest,
	rsp *pb.BatchAddMembersResponse,
) error {
	result, err := h.svc.BatchAddMembers(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.BatchAddMembersResponse{
		SuccessCount: result.SuccessCount,
		FailedCount:  result.FailedCount,
		Results:      result.Results,
	}
	return nil
}

// BatchRemoveMembers handles batch remove members request.
func (h *Handler) BatchRemoveMembers(
	ctx context.Context,
	req *pb.BatchRemoveMembersRequest,
	rsp *pb.BatchRemoveMembersResponse,
) error {
	result, err := h.svc.BatchRemoveMembers(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.BatchRemoveMembersResponse{
		SuccessCount: result.SuccessCount,
		FailedCount:  result.FailedCount,
		Results:      result.Results,
	}
	return nil
}

// ListRoles handles list roles request.
func (h *Handler) ListRoles(ctx context.Context, req *pb.ListRolesRequest, rsp *pb.ListRolesResponse) error {
	result, err := h.svc.ListRoles(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.ListRolesResponse{
		Roles: result.Roles,
	}
	return nil
}

// GetRole handles get role request.
func (h *Handler) GetRole(ctx context.Context, req *pb.GetRoleRequest, rsp *pb.GetRoleResponse) error {
	result, err := h.svc.GetRole(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.GetRoleResponse{
		Role: result.Role,
	}
	return nil
}

// CheckPermission handles check permission request.
func (h *Handler) CheckPermission(
	ctx context.Context,
	req *pb.CheckPermissionRequest,
	rsp *pb.CheckPermissionResponse,
) error {
	result, err := h.svc.CheckPermission(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.CheckPermissionResponse{
		Allowed:      result.Allowed,
		Role:         result.Role,
		DeniedReason: result.DeniedReason,
	}
	return nil
}

// BatchCheckPermissions handles batch check permissions request.
func (h *Handler) BatchCheckPermissions(
	ctx context.Context,
	req *pb.BatchCheckPermissionsRequest,
	rsp *pb.BatchCheckPermissionsResponse,
) error {
	result, err := h.svc.BatchCheckPermissions(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.BatchCheckPermissionsResponse{
		Results: result.Results,
	}
	return nil
}

// GetUserPermissions handles get user permissions request.
func (h *Handler) GetUserPermissions(
	ctx context.Context,
	req *pb.GetUserPermissionsRequest,
	rsp *pb.GetUserPermissionsResponse,
) error {
	result, err := h.svc.GetUserPermissions(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.GetUserPermissionsResponse{
		Role:        result.Role,
		Scope:       result.Scope,
		Permissions: result.Permissions,
	}
	return nil
}

// ListUserSpaces handles list user spaces request.
func (h *Handler) ListUserSpaces(
	ctx context.Context,
	req *pb.ListUserSpacesRequest,
	rsp *pb.ListUserSpacesResponse,
) error {
	result, err := h.svc.ListUserSpaces(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.ListUserSpacesResponse{
		Spaces:   result.Spaces,
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}
	return nil
}

// ListUserEnvironments handles list user environments request.
func (h *Handler) ListUserEnvironments(
	ctx context.Context,
	req *pb.ListUserEnvironmentsRequest,
	rsp *pb.ListUserEnvironmentsResponse,
) error {
	result, err := h.svc.ListUserEnvironments(ctx, req)
	if err != nil {
		return toGRPCError(err)
	}
	*rsp = pb.ListUserEnvironmentsResponse{
		Environments: result.Environments,
	}
	return nil
}
