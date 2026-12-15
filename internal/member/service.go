// Package member provides member management service.
package member

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
)

// Service provides member business logic.
type Service struct {
	authorizer         auth.Authorizer
	globalAdminChecker auth.GlobalAdminChecker
	memberStore        memberstore.MemberStore
	roleStore          memberstore.RoleStore
	spaceStore         spacestore.SpaceStore
	environmentStore   environmentstore.EnvironmentStore
	componentStore     componentstore.ComponentInstanceStore
	auditHelper        *audithelper.Helper
	iamSyncer          IAMSyncer
}

// IAMSyncer 空间 IAM 授权的幂等入口。由 pkg/iamsync 实现，避免 member 依赖 space。
type IAMSyncer interface {
	EnsureSpaceIAM(ctx context.Context, space *model.Space)
}

// ServiceOption configures the Service.
type ServiceOption func(*Service)

// WithMemberStore sets member store.
func WithMemberStore(store memberstore.MemberStore) ServiceOption {
	return func(s *Service) {
		s.memberStore = store
	}
}

// WithRoleStore sets role store.
func WithRoleStore(store memberstore.RoleStore) ServiceOption {
	return func(s *Service) {
		s.roleStore = store
	}
}

// WithSpaceStore sets space store.
func WithSpaceStore(store spacestore.SpaceStore) ServiceOption {
	return func(s *Service) {
		s.spaceStore = store
	}
}

// WithEnvironmentStore sets environment store.
func WithEnvironmentStore(store environmentstore.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.environmentStore = store
	}
}

// WithComponentStore sets component store.
func WithComponentStore(store componentstore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.componentStore = store
	}
}

// WithServiceAuthorizer sets the authorizer for permission checks in
// skip-middleware methods (RemoveMember, UpdateMember, BatchRemoveMembers).
func WithServiceAuthorizer(a auth.Authorizer) ServiceOption {
	return func(s *Service) {
		s.authorizer = a
	}
}

// WithGlobalAdminChecker sets the global admin checker.
func WithGlobalAdminChecker(c auth.GlobalAdminChecker) ServiceOption {
	return func(s *Service) {
		s.globalAdminChecker = c
	}
}

// WithAuditHelper sets the audit helper for recording audit logs.
func WithAuditHelper(h *audithelper.Helper) ServiceOption {
	return func(s *Service) {
		s.auditHelper = h
	}
}

// WithIAMSyncer 注入空间 IAM 同步；必须注入，未注入在空间管理员变更时 panic。
func WithIAMSyncer(syncer IAMSyncer) ServiceOption {
	return func(s *Service) {
		s.iamSyncer = syncer
	}
}

// NewService creates a new member service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// AddMember adds a member.
func (s *Service) AddMember(ctx context.Context, req *pb.AddMemberRequest) (_ *pb.AddMemberResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, nil, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, nil, afterSnap)
		}
	}()

	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if err := validateAddMemberRequest(req); err != nil {
		return nil, err
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}
	if spaceModel.Status != model.StatusActive {
		return nil, fmt.Errorf("%w: 空间已禁用", ErrValidation)
	}

	opts := makeMemberAuditOptions(spaceModel.SpaceID, audithelper.ActionAdd, req.UserId, req.UserName)
	auditOpts = &opts

	if !spaceModel.CanAddMember() {
		return nil, ErrMemberQuotaExceeded
	}

	exists, err := s.memberStore.Exists(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return nil, fmt.Errorf("%w: 校验成员失败", ErrInternal)
	}
	if exists {
		return nil, ErrMemberExists
	}

	roleModel, err := s.resolveRole(ctx, req.Role)
	if err != nil {
		return nil, err
	}

	scope := convertProtoScopeToModel(req.Scope)
	if err := s.validateScope(ctx, roleModel, scope); err != nil {
		return nil, err
	}

	operatorID := auth.GetOperator(ctx)
	memberModel := &model.Member{
		SpaceID:   spaceModel.SpaceID,
		UserID:    req.UserId,
		UserName:  req.UserName,
		UserEmail: req.UserEmail,
		RoleCode:  req.Role,
		Scope:     scope,
		Status:    model.StatusActive,
		InvitedBy: operatorID,
		JoinedAt:  time.Now(),
	}
	if req.ExpiresAt != nil {
		expiresAt := req.ExpiresAt.AsTime()
		memberModel.ExpiresAt = &expiresAt
	}
	memberModel.CreatedBy = operatorID
	memberModel.UpdatedBy = operatorID

	if err := s.memberStore.Create(ctx, memberModel); err != nil {
		return nil, fmt.Errorf("%w: 创建成员失败", ErrInternal)
	}
	if err := s.spaceStore.IncrementMemberCountBySpaceID(ctx, req.SpaceId, 1); err != nil {
		afterSnap = memberAuditSnapshot(memberModel)
		return nil, fmt.Errorf("%w: 更新成员统计失败", ErrInternal)
	}

	afterSnap = memberAuditSnapshot(memberModel)
	s.syncSpaceIAM(ctx, spaceModel.SpaceID, req.Role)
	return &pb.AddMemberResponse{
		Member: convertMemberModelToProto(memberModel),
	}, nil
}

// RemoveMember removes a member.
// This method bypasses the auth middleware and performs its own authorization
// to support self-removal and admin-protection rules.
func (s *Service) RemoveMember(ctx context.Context, req *pb.RemoveMemberRequest) (retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, nil)
		}
	}()

	if err := s.ensureMemberStore(); err != nil {
		return err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" {
		return ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return fmt.Errorf("%w: 空间不存在", ErrValidation)
	}

	// Cannot remove space owner
	if spaceModel.Owner == req.UserId {
		return ErrCannotRemoveOwner
	}

	operatorID := auth.GetUserID(ctx)
	isSelfRemove := operatorID != "" && operatorID == req.UserId

	opts := makeMemberAuditOptions(spaceModel.SpaceID, audithelper.ActionRemove, req.UserId, "")
	auditOpts = &opts

	if !isSelfRemove {
		if err := auth.Authorize(ctx, s.authorizer, req.SpaceId, PermSpaceManageMembers, "space", ""); err != nil {
			return ErrPermissionDenied
		}
	}

	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return ErrMemberNotFound
	}

	// Upgrade audit opts with full member info
	upgraded := makeMemberAuditOptions(
		spaceModel.SpaceID,
		audithelper.ActionRemove,
		memberModel.UserID,
		memberModel.UserName,
	)
	auditOpts = &upgraded
	beforeSnap = memberAuditSnapshot(memberModel)

	if !isSelfRemove && memberModel.RoleCode == RoleSpaceAdmin {
		opMember, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, operatorID)
		if err != nil {
			return fmt.Errorf("%w: 获取操作者信息失败", ErrInternal)
		}
		if opMember == nil || opMember.RoleCode != RoleSpaceAdmin {
			return ErrPermissionRemoveAdmin
		}
	}

	if memberModel.RoleCode == RoleSpaceAdmin {
		adminCount, err := s.countSpaceAdmins(ctx, spaceModel.SpaceID)
		if err != nil {
			return err
		}
		if adminCount <= 1 {
			return ErrLastAdmin
		}
	}

	if err := s.memberStore.DeleteBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId); err != nil {
		return fmt.Errorf("%w: 移除成员失败", ErrInternal)
	}
	if err := s.spaceStore.IncrementMemberCountBySpaceID(ctx, req.SpaceId, -1); err != nil {
		return fmt.Errorf("%w: 更新成员统计失败", ErrInternal)
	}
	s.syncSpaceIAM(ctx, spaceModel.SpaceID, memberModel.RoleCode)
	return nil
}

// GetMember gets a member.
func (s *Service) GetMember(ctx context.Context, req *pb.GetMemberRequest) (*pb.GetMemberResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" {
		return nil, ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}
	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return nil, ErrMemberNotFound
	}

	return &pb.GetMemberResponse{
		Member: convertMemberModelToProto(memberModel),
	}, nil
}

// UpdateMember updates a member.
// This method bypasses the auth middleware and performs its own authorization
// to support self-update and admin-protection rules.
func (s *Service) UpdateMember(
	ctx context.Context,
	req *pb.UpdateMemberRequest,
) (_ *pb.UpdateMemberResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap, afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, afterSnap)
		}
	}()

	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" {
		return nil, ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}

	operatorID := auth.GetUserID(ctx)
	isSelfUpdate := operatorID != "" && operatorID == req.UserId

	opts := makeMemberAuditOptions(spaceModel.SpaceID, audithelper.ActionUpdate, req.UserId, "")
	auditOpts = &opts

	if !isSelfUpdate {
		if err := auth.Authorize(ctx, s.authorizer, req.SpaceId, PermSpaceManageMembers, "space", ""); err != nil {
			return nil, ErrPermissionDenied
		}
	}

	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return nil, ErrMemberNotFound
	}

	// Upgrade audit opts with full member info
	upgraded := makeMemberAuditOptions(
		spaceModel.SpaceID,
		audithelper.ActionUpdate,
		memberModel.UserID,
		memberModel.UserName,
	)
	auditOpts = &upgraded
	beforeSnap = memberAuditSnapshot(memberModel)
	oldRole := memberModel.RoleCode

	if !isSelfUpdate && memberModel.RoleCode == RoleSpaceAdmin {
		opMember, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, operatorID)
		if err != nil {
			return nil, fmt.Errorf("%w: 获取操作者信息失败", ErrInternal)
		}
		if opMember == nil || opMember.RoleCode != RoleSpaceAdmin {
			return nil, ErrPermissionModifyAdmin
		}
	}

	roleCode := memberModel.RoleCode
	if req.Role != "" {
		roleCode = req.Role
	}
	roleModel, err := s.resolveRole(ctx, roleCode)
	if err != nil {
		return nil, err
	}

	if req.Role != "" && memberModel.RoleCode == RoleSpaceAdmin && req.Role != RoleSpaceAdmin {
		adminCount, err := s.countSpaceAdmins(ctx, spaceModel.SpaceID)
		if err != nil {
			return nil, err
		}
		if adminCount <= 1 {
			return nil, ErrLastAdminDowngrade
		}
	}

	scope := memberModel.Scope
	if req.Scope != nil {
		scope = convertProtoScopeToModel(req.Scope)
	}
	if err := s.validateScope(ctx, roleModel, scope); err != nil {
		return nil, err
	}

	if req.Role != "" {
		memberModel.RoleCode = req.Role
	}
	memberModel.Scope = scope
	if req.ExpiresAt != nil {
		expiresAt := req.ExpiresAt.AsTime()
		memberModel.ExpiresAt = &expiresAt
	}
	memberModel.UpdatedBy = auth.GetOperator(ctx)

	if err := s.memberStore.Update(ctx, memberModel); err != nil {
		return nil, fmt.Errorf("%w: 更新成员失败: %v", ErrInternal, err)
	}

	afterSnap = memberAuditSnapshot(memberModel)
	if oldRole == RoleSpaceAdmin || memberModel.RoleCode == RoleSpaceAdmin {
		s.syncSpaceIAM(ctx, spaceModel.SpaceID, RoleSpaceAdmin)
	}
	return &pb.UpdateMemberResponse{
		Member: convertMemberModelToProto(memberModel),
	}, nil
}

// ListMembers lists members.
func (s *Service) ListMembers(ctx context.Context, req *pb.ListMembersRequest) (*pb.ListMembersResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" {
		return nil, ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}

	page, pageSize := normalizePage(req.Page, req.PageSize)
	opts := &memberstore.ListOptions{
		Page:     page,
		PageSize: pageSize,
		Filters:  make(map[string]interface{}),
	}
	if req.Role != "" {
		opts.Filters["role_code"] = req.Role
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}

	var members []*model.Member
	var total int64
	needInMemoryFilter := req.EnvironmentId != "" || req.Keyword != ""
	if !needInMemoryFilter {
		members, total, err = s.memberStore.ListBySpace(ctx, spaceModel.SpaceID, opts)
		if err != nil {
			return nil, fmt.Errorf("%w: 查询成员失败", ErrInternal)
		}
	} else {
		members, err = s.listMembersBySpaceAll(ctx, spaceModel.SpaceID, opts)
		if err != nil {
			return nil, err
		}
		members = filterMembers(members, req.EnvironmentId, req.Keyword)
		total = int64(len(members))
		members = paginateMembers(members, page, pageSize)
	}

	respMembers := make([]*pb.Member, len(members))
	for i, memberModel := range members {
		respMembers[i] = convertMemberModelToProto(memberModel)
	}

	return &pb.ListMembersResponse{
		Members:  respMembers,
		Total:    int32(total),
		Page:     int32(page),
		PageSize: int32(pageSize),
	}, nil
}

// BatchAddMembers batch adds members.
func (s *Service) BatchAddMembers(
	ctx context.Context,
	req *pb.BatchAddMembersRequest,
) (*pb.BatchAddMembersResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || len(req.Members) == 0 {
		return nil, ErrValidation
	}

	results := make([]*pb.BatchAddMemberResult, 0, len(req.Members))
	successCount := 0
	for _, item := range req.Members {
		memberModel, err := s.addMemberItem(ctx, req.SpaceId, item)
		if err != nil {
			results = append(results, &pb.BatchAddMemberResult{
				UserId:       item.UserId,
				Success:      false,
				ErrorCode:    errorCodeFromError(err),
				ErrorMessage: err.Error(),
			})
			continue
		}
		successCount++
		results = append(results, &pb.BatchAddMemberResult{
			UserId:  item.UserId,
			Success: true,
			Member:  convertMemberModelToProto(memberModel),
		})
	}

	return &pb.BatchAddMembersResponse{
		SuccessCount: int32(successCount),
		FailedCount:  int32(len(req.Members) - successCount),
		Results:      results,
	}, nil
}

// BatchRemoveMembers batch removes members.
func (s *Service) BatchRemoveMembers(
	ctx context.Context,
	req *pb.BatchRemoveMembersRequest,
) (*pb.BatchRemoveMembersResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || len(req.UserIds) == 0 {
		return nil, ErrValidation
	}

	results := make([]*pb.BatchRemoveMemberResult, 0, len(req.UserIds))
	successCount := 0
	for _, userID := range req.UserIds {
		err := s.RemoveMember(ctx, &pb.RemoveMemberRequest{
			SpaceId: req.SpaceId,
			UserId:  userID,
		})
		if err != nil {
			results = append(results, &pb.BatchRemoveMemberResult{
				UserId:       userID,
				Success:      false,
				ErrorCode:    errorCodeFromError(err),
				ErrorMessage: err.Error(),
			})
			continue
		}
		successCount++
		results = append(results, &pb.BatchRemoveMemberResult{
			UserId:  userID,
			Success: true,
		})
	}

	return &pb.BatchRemoveMembersResponse{
		SuccessCount: int32(successCount),
		FailedCount:  int32(len(req.UserIds) - successCount),
		Results:      results,
	}, nil
}

// ListRoles lists roles.
func (s *Service) ListRoles(ctx context.Context, req *pb.ListRolesRequest) (*pb.ListRolesResponse, error) {
	roles := []*pb.Role{}
	if s.roleStore != nil {
		var roleModels []*model.Role
		var err error
		if req != nil && req.ScopeType != "" {
			roleModels, err = s.roleStore.ListByScope(ctx, req.ScopeType)
		} else {
			roleModels, _, err = s.roleStore.List(ctx, &memberstore.ListOptions{Page: 1, PageSize: 100})
		}
		if err != nil {
			return nil, fmt.Errorf("%w: 获取角色失败", ErrInternal)
		}
		for _, roleModel := range roleModels {
			roles = append(roles, convertRoleModelToProto(roleModel))
		}
	}

	if len(roles) == 0 {
		for _, role := range BuiltinRoles {
			if req != nil && req.ScopeType != "" && role.ScopeType != req.ScopeType {
				continue
			}
			roles = append(roles, &pb.Role{
				Id:          "",
				Code:        role.Code,
				Name:        role.Name,
				Description: role.Description,
				ScopeType:   role.ScopeType,
				Permissions: append([]string(nil), role.Permissions...),
				IsSystem:    role.IsSystem,
			})
		}
	}

	return &pb.ListRolesResponse{Roles: roles}, nil
}

// GetRole gets a role.
func (s *Service) GetRole(ctx context.Context, req *pb.GetRoleRequest) (*pb.GetRoleResponse, error) {
	if req == nil || req.RoleCode == "" {
		return nil, ErrValidation
	}

	if s.roleStore != nil {
		roleModel, err := s.roleStore.GetByCode(ctx, req.RoleCode)
		if err != nil {
			return nil, fmt.Errorf("%w: 获取角色失败", ErrInternal)
		}
		if roleModel != nil {
			return &pb.GetRoleResponse{Role: convertRoleModelToProto(roleModel)}, nil
		}
	}

	builtinRole, ok := GetBuiltinRole(req.RoleCode)
	if !ok {
		return nil, ErrRoleNotFound
	}
	return &pb.GetRoleResponse{
		Role: &pb.Role{
			Id:          "",
			Code:        builtinRole.Code,
			Name:        builtinRole.Name,
			Description: builtinRole.Description,
			ScopeType:   builtinRole.ScopeType,
			Permissions: append([]string(nil), builtinRole.Permissions...),
			IsSystem:    builtinRole.IsSystem,
		},
	}, nil
}

// CheckPermission checks permission.
func (s *Service) CheckPermission(
	ctx context.Context,
	req *pb.CheckPermissionRequest,
) (*pb.CheckPermissionResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" || req.Permission == "" {
		return nil, ErrValidation
	}

	allowed, role, reason, err := s.checkPermission(ctx, req)
	if err != nil {
		return nil, err
	}

	return &pb.CheckPermissionResponse{
		Allowed:      allowed,
		Role:         role,
		DeniedReason: reason,
	}, nil
}

// BatchCheckPermissions batch checks permissions.
func (s *Service) BatchCheckPermissions(
	ctx context.Context,
	req *pb.BatchCheckPermissionsRequest,
) (*pb.BatchCheckPermissionsResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" || len(req.Checks) == 0 {
		return nil, ErrValidation
	}

	results := make([]*pb.PermissionCheckResult, 0, len(req.Checks))
	for _, item := range req.Checks {
		allowed, _, _, err := s.checkPermission(ctx, &pb.CheckPermissionRequest{
			SpaceId:      req.SpaceId,
			UserId:       req.UserId,
			Permission:   item.Permission,
			ResourceType: item.ResourceType,
			ResourceId:   item.ResourceId,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, &pb.PermissionCheckResult{
			Permission:   item.Permission,
			ResourceType: item.ResourceType,
			ResourceId:   item.ResourceId,
			Allowed:      allowed,
		})
	}

	return &pb.BatchCheckPermissionsResponse{Results: results}, nil
}

// GetUserPermissions gets user permissions.
func (s *Service) GetUserPermissions(
	ctx context.Context,
	req *pb.GetUserPermissionsRequest,
) (*pb.GetUserPermissionsResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" {
		return nil, ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}
	if s.isGlobalAdmin(req.UserId) {
		return &pb.GetUserPermissionsResponse{
			Role:        globalAdminRoleCode,
			Scope:       &pb.MemberScope{Type: model.ScopeTypeSpace},
			Permissions: globalAdminPermissions(),
		}, nil
	}

	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return nil, ErrMemberNotFound
	}

	roleModel, err := s.resolveRole(ctx, memberModel.RoleCode)
	if err != nil {
		return nil, err
	}

	return &pb.GetUserPermissionsResponse{
		Role:        memberModel.RoleCode,
		Scope:       convertMemberScopeToProto(memberModel.Scope),
		Permissions: append([]string(nil), roleModel.Permissions...),
	}, nil
}

// ListUserSpaces lists user spaces.
func (s *Service) ListUserSpaces(
	ctx context.Context,
	req *pb.ListUserSpacesRequest,
) (*pb.ListUserSpacesResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if req == nil || req.UserId == "" {
		return nil, ErrValidation
	}

	page, pageSize := normalizePage(req.Page, req.PageSize)
	if s.isGlobalAdmin(req.UserId) {
		spaces, total, err := s.spaceStore.List(ctx, &spacestore.ListOptions{
			Page:     page,
			PageSize: pageSize,
			Filters:  make(map[string]interface{}),
		})
		if err != nil {
			return nil, fmt.Errorf("%w: 查询空间失败", ErrInternal)
		}

		items := make([]*pb.UserSpaceInfo, 0, len(spaces))
		for _, spaceModel := range spaces {
			items = append(items, &pb.UserSpaceInfo{
				SpaceId:   spaceModel.SpaceID,
				SpaceName: spaceModel.Name,
				Role:      globalAdminRoleCode,
				Scope:     &pb.MemberScope{Type: model.ScopeTypeSpace},
			})
		}

		return &pb.ListUserSpacesResponse{
			Spaces:   items,
			Total:    int32(total),
			Page:     int32(page),
			PageSize: int32(pageSize),
		}, nil
	}

	opts := &memberstore.ListOptions{
		Page:     page,
		PageSize: pageSize,
		Filters:  make(map[string]interface{}),
	}
	if req.Role != "" {
		opts.Filters["role_code"] = req.Role
	}

	members, total, err := s.memberStore.ListByUser(ctx, req.UserId, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: 查询成员失败", ErrInternal)
	}

	spaces := make([]*pb.UserSpaceInfo, 0, len(members))
	for _, memberModel := range members {
		spaceModel, err := s.spaceStore.GetBySpaceID(ctx, memberModel.SpaceID)
		if err != nil {
			return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
		}
		if spaceModel == nil {
			continue
		}
		spaces = append(spaces, &pb.UserSpaceInfo{
			SpaceId:   spaceModel.SpaceID,
			SpaceName: spaceModel.Name,
			Role:      memberModel.RoleCode,
			Scope:     convertMemberScopeToProto(memberModel.Scope),
			JoinedAt:  convertMemberModelToProto(memberModel).JoinedAt,
		})
	}

	return &pb.ListUserSpacesResponse{
		Spaces:   spaces,
		Total:    int32(total),
		Page:     int32(page),
		PageSize: int32(pageSize),
	}, nil
}

// ListUserEnvironments lists user environments.
func (s *Service) ListUserEnvironments(
	ctx context.Context,
	req *pb.ListUserEnvironmentsRequest,
) (*pb.ListUserEnvironmentsResponse, error) {
	if err := s.ensureMemberStore(); err != nil {
		return nil, err
	}
	if err := s.ensureSpaceStore(); err != nil {
		return nil, err
	}
	if err := s.ensureEnvironmentStore(); err != nil {
		return nil, err
	}
	if req == nil || req.SpaceId == "" || req.UserId == "" {
		return nil, ErrValidation
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}
	if s.isGlobalAdmin(req.UserId) {
		envModels, err := s.listEnvironmentsBySpaceAll(ctx, spaceModel.SpaceID)
		if err != nil {
			return nil, err
		}
		perms := globalAdminPermissions()
		environments := make([]*pb.UserEnvironmentInfo, 0, len(envModels))
		for _, envModel := range envModels {
			environments = append(environments, &pb.UserEnvironmentInfo{
				EnvironmentId:   envModel.EnvironmentID,
				EnvironmentName: chooseEnvironmentName(envModel),
				Permissions:     append([]string(nil), perms...),
			})
		}
		return &pb.ListUserEnvironmentsResponse{Environments: environments}, nil
	}

	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return nil, ErrMemberNotFound
	}
	if !memberModel.IsActive() || memberModel.IsExpired() {
		return nil, ErrPermissionDenied
	}

	roleModel, err := s.resolveRole(ctx, memberModel.RoleCode)
	if err != nil {
		return nil, err
	}

	environments := make([]*pb.UserEnvironmentInfo, 0)
	if memberModel.Scope.Type == model.ScopeTypeSpace {
		envModels, err := s.listEnvironmentsBySpaceAll(ctx, spaceModel.SpaceID)
		if err != nil {
			return nil, err
		}
		for _, envModel := range envModels {
			environments = append(environments, &pb.UserEnvironmentInfo{
				EnvironmentId:   envModel.EnvironmentID,
				EnvironmentName: chooseEnvironmentName(envModel),
				Permissions:     append([]string(nil), roleModel.Permissions...),
			})
		}
	} else {
		for _, envID := range memberModel.Scope.EnvironmentIDs {
			envModel, err := s.environmentStore.GetByEnvironmentID(ctx, envID)
			if err != nil {
				return nil, fmt.Errorf("%w: 获取环境失败", ErrInternal)
			}
			if envModel == nil {
				continue
			}
			environments = append(environments, &pb.UserEnvironmentInfo{
				EnvironmentId:   envModel.EnvironmentID,
				EnvironmentName: chooseEnvironmentName(envModel),
				Permissions:     append([]string(nil), roleModel.Permissions...),
			})
		}
	}

	return &pb.ListUserEnvironmentsResponse{
		Environments: environments,
	}, nil
}

func (s *Service) ensureMemberStore() error {
	if s.memberStore == nil {
		return fmt.Errorf("%w: 成员存储未初始化", ErrInternal)
	}
	return nil
}

func (s *Service) ensureSpaceStore() error {
	if s.spaceStore == nil {
		return fmt.Errorf("%w: 空间存储未初始化", ErrInternal)
	}
	return nil
}

func (s *Service) ensureEnvironmentStore() error {
	if s.environmentStore == nil {
		return fmt.Errorf("%w: 环境存储未初始化", ErrInternal)
	}
	return nil
}

func (s *Service) resolveRole(ctx context.Context, roleCode string) (*model.Role, error) {
	if roleCode == "" {
		return nil, ErrInvalidRole
	}
	if s.roleStore != nil {
		roleModel, err := s.roleStore.GetByCode(ctx, roleCode)
		if err != nil {
			return nil, fmt.Errorf("%w: 获取角色失败", ErrInternal)
		}
		if roleModel != nil {
			return roleModel, nil
		}
	}

	builtinRole, ok := GetBuiltinRole(roleCode)
	if !ok {
		return nil, ErrInvalidRole
	}
	return &model.Role{
		Code:        builtinRole.Code,
		Name:        builtinRole.Name,
		Description: builtinRole.Description,
		ScopeType:   builtinRole.ScopeType,
		Permissions: append([]string(nil), builtinRole.Permissions...),
		IsSystem:    true,
	}, nil
}

func (s *Service) validateScope(ctx context.Context, roleModel *model.Role, scope model.MemberScope) error {
	if roleModel == nil {
		return ErrInvalidRole
	}
	if scope.Type == "" {
		scope.Type = model.ScopeTypeSpace
	}
	switch scope.Type {
	case model.ScopeTypeSpace:
		if roleModel.ScopeType == model.ScopeTypeEnvironment {
			return ErrEnvScopeRequired
		}
	case model.ScopeTypeEnvironment:
		if roleModel.ScopeType == model.ScopeTypeSpace {
			return ErrInvalidScope
		}
		if s.environmentStore != nil {
			for _, envID := range scope.EnvironmentIDs {
				envModel, err := s.environmentStore.GetByEnvironmentID(ctx, envID)
				if err != nil {
					return fmt.Errorf("%w: 校验环境失败", ErrInternal)
				}
				if envModel == nil {
					return ErrInvalidScope
				}
			}
		}
	default:
		return ErrInvalidScope
	}
	return nil
}

func (s *Service) countSpaceAdmins(ctx context.Context, spaceID string) (int64, error) {
	if s.memberStore == nil {
		return 0, ErrInternal
	}
	opts := &memberstore.ListOptions{
		Page:     1,
		PageSize: 1,
		Filters: map[string]interface{}{
			"role_code": RoleSpaceAdmin,
			"status":    model.StatusActive,
		},
	}
	_, total, err := s.memberStore.ListBySpace(ctx, spaceID, opts)
	if err != nil {
		return 0, fmt.Errorf("%w: 统计管理员失败", ErrInternal)
	}
	return total, nil
}

func (s *Service) syncSpaceIAM(ctx context.Context, spaceID, role string) {
	if role != RoleSpaceAdmin || s.spaceStore == nil {
		return
	}
	space, err := s.spaceStore.GetBySpaceID(ctx, spaceID)
	if err != nil || space == nil {
		return
	}
	s.iamSyncer.EnsureSpaceIAM(ctx, space)
}

func (s *Service) listMembersBySpaceAll(
	ctx context.Context,
	spaceID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, error) {
	if opts == nil {
		opts = &memberstore.ListOptions{}
	}
	page := 1
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = 200
	}
	allMembers := make([]*model.Member, 0)
	for {
		opts.Page = page
		opts.PageSize = pageSize
		members, total, err := s.memberStore.ListBySpace(ctx, spaceID, opts)
		if err != nil {
			return nil, fmt.Errorf("%w: 查询成员失败", ErrInternal)
		}
		allMembers = append(allMembers, members...)
		if int64(len(allMembers)) >= total {
			break
		}
		page++
	}
	return allMembers, nil
}

func filterMembers(members []*model.Member, environmentID, keyword string) []*model.Member {
	if environmentID == "" && keyword == "" {
		return members
	}
	keyword = strings.TrimSpace(keyword)
	filtered := make([]*model.Member, 0, len(members))
	for _, member := range members {
		if environmentID != "" && !member.HasEnvironmentAccess(environmentID) {
			continue
		}
		if keyword != "" {
			if !strings.Contains(member.UserName, keyword) && !strings.Contains(member.UserEmail, keyword) {
				continue
			}
		}
		filtered = append(filtered, member)
	}
	return filtered
}

func paginateMembers(members []*model.Member, page, pageSize int) []*model.Member {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= len(members) {
		return []*model.Member{}
	}
	end := start + pageSize
	if end > len(members) {
		end = len(members)
	}
	return members[start:end]
}

func (s *Service) addMemberItem(ctx context.Context, spaceID string, item *pb.AddMemberItem) (*model.Member, error) {
	if item == nil {
		return nil, ErrValidation
	}
	req := &pb.AddMemberRequest{
		SpaceId:   spaceID,
		UserId:    item.UserId,
		UserName:  item.UserName,
		UserEmail: item.UserEmail,
		Role:      item.Role,
		Scope:     item.Scope,
	}
	_, err := s.AddMember(ctx, req)
	if err != nil {
		return nil, err
	}
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, spaceID)
	if err != nil {
		return nil, fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return nil, fmt.Errorf("%w: 空间不存在", ErrValidation)
	}
	return s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, item.UserId)
}

func (s *Service) checkPermission(ctx context.Context, req *pb.CheckPermissionRequest) (bool, string, string, error) {
	if s.authorizer != nil {
		result, err := s.authorizer.CheckPermission(ctx, &auth.CheckRequest{
			SpaceID:      req.SpaceId,
			UserID:       req.UserId,
			Permission:   req.Permission,
			ResourceType: req.ResourceType,
			ResourceID:   req.ResourceId,
		})
		if err != nil {
			return false, "", "权限校验失败", err
		}
		return result.Allowed, result.Role, result.Reason, nil
	}

	if s.isGlobalAdmin(req.UserId) {
		spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
		if err != nil {
			return false, "", "获取空间失败", fmt.Errorf("%w: 获取空间失败", ErrInternal)
		}
		if spaceModel == nil {
			return false, "", "空间不存在", nil
		}
		return true, globalAdminRoleCode, "", nil
	}

	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return false, "", "获取空间失败", fmt.Errorf("%w: 获取空间失败", ErrInternal)
	}
	if spaceModel == nil {
		return false, "", "空间不存在", nil
	}

	memberModel, err := s.memberStore.GetBySpaceAndUser(ctx, spaceModel.SpaceID, req.UserId)
	if err != nil {
		return false, "", "获取成员失败", fmt.Errorf("%w: 获取成员失败", ErrInternal)
	}
	if memberModel == nil {
		return false, "", "用户不是空间成员", nil
	}
	if !memberModel.IsActive() {
		return false, memberModel.RoleCode, "成员已被禁用", nil
	}
	if memberModel.IsExpired() {
		return false, memberModel.RoleCode, "权限已过期", nil
	}

	roleModel, err := s.resolveRole(ctx, memberModel.RoleCode)
	if err != nil {
		return false, memberModel.RoleCode, "角色不存在", nil
	}
	if !containsPermission(roleModel.Permissions, req.Permission) {
		return false, memberModel.RoleCode, fmt.Sprintf("角色 %s 没有 %s 权限", memberModel.RoleCode, req.Permission), nil
	}

	resourceType := req.ResourceType
	if resourceType == "" || resourceType == model.ScopeTypeSpace {
		if memberModel.Scope.Type == model.ScopeTypeSpace {
			return true, memberModel.RoleCode, "", nil
		}
		return false, memberModel.RoleCode, "权限范围不足", nil
	}

	if resourceType == model.ScopeTypeEnvironment {
		if memberModel.HasEnvironmentAccess(req.ResourceId) {
			return true, memberModel.RoleCode, "", nil
		}
		return false, memberModel.RoleCode, "环境不在授权范围", nil
	}

	if resourceType == model.ScopeTypeComponent {
		if s.componentStore == nil || s.environmentStore == nil {
			return false, memberModel.RoleCode, "组件权限校验未初始化", nil
		}
		if req.ResourceId == "" {
			return false, memberModel.RoleCode, "组件ID不能为空", nil
		}
		instance, err := s.componentStore.GetByComponentID(ctx, req.ResourceId)
		if err != nil {
			return false, memberModel.RoleCode, "获取组件失败", fmt.Errorf("%w: 获取组件失败", ErrInternal)
		}
		if instance == nil {
			return false, memberModel.RoleCode, "组件不存在", nil
		}
		if instance.EnvironmentID == nil {
			if memberModel.Scope.Type == model.ScopeTypeSpace {
				return true, memberModel.RoleCode, "", nil
			}
			return false, memberModel.RoleCode, "组件权限范围不足", nil
		}
		envModel, err := s.environmentStore.Get(ctx, *instance.EnvironmentID)
		if err != nil {
			return false, memberModel.RoleCode, "获取环境失败", fmt.Errorf("%w: 获取环境失败", ErrInternal)
		}
		if envModel == nil {
			return false, memberModel.RoleCode, "组件所属环境不存在", nil
		}
		if memberModel.HasEnvironmentAccess(envModel.EnvironmentID) {
			return true, memberModel.RoleCode, "", nil
		}
		return false, memberModel.RoleCode, "组件环境不在授权范围", nil
	}

	return false, memberModel.RoleCode, "资源类型不支持", nil
}

const globalAdminRoleCode = "global_admin"

func (s *Service) isGlobalAdmin(userID string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	if s.globalAdminChecker != nil && s.globalAdminChecker.IsGlobalAdmin(userID) {
		return true
	}
	checker, ok := s.authorizer.(auth.GlobalAdminChecker)
	return ok && checker.IsGlobalAdmin(userID)
}

func globalAdminPermissions() []string {
	seen := make(map[string]struct{})
	permissions := make([]string, 0)
	for _, role := range BuiltinRoles {
		for _, permission := range role.Permissions {
			if _, ok := seen[permission]; ok {
				continue
			}
			seen[permission] = struct{}{}
			permissions = append(permissions, permission)
		}
	}
	return permissions
}

func validateAddMemberRequest(req *pb.AddMemberRequest) error {
	if req == nil || req.SpaceId == "" || req.UserId == "" || req.UserName == "" || req.Role == "" || req.Scope == nil {
		return ErrValidation
	}
	return nil
}

func normalizePage(page, pageSize int32) (int, int) {
	p := int(page)
	ps := int(pageSize)
	if p <= 0 {
		p = 1
	}
	if ps <= 0 {
		ps = 20
	}
	return p, ps
}

func containsPermission(perms []string, target string) bool {
	for _, perm := range perms {
		if perm == target {
			return true
		}
	}
	return false
}

func errorCodeFromError(err error) string {
	if err == nil {
		return ""
	}
	errCodes := []error{
		ErrValidation,
		ErrInvalidRole,
		ErrLastAdmin,
		ErrInvalidScope,
		ErrLastAdminDowngrade,
		ErrEnvScopeRequired,
		ErrMemberNotFound,
		ErrRoleNotFound,
		ErrMemberExists,
		ErrPermissionDenied,
		ErrPermissionRemoveAdmin,
		ErrPermissionModifyAdmin,
		ErrPermissionCheckFailed,
		ErrMemberQuotaExceeded,
		ErrInternal,
	}
	for _, codeErr := range errCodes {
		if errors.Is(err, codeErr) {
			return codeErr.Error()
		}
	}
	return ErrInternal.Error()
}

func (s *Service) listEnvironmentsBySpaceAll(ctx context.Context, spaceID string) ([]*model.Environment, error) {
	page := 1
	pageSize := 200
	allEnvs := make([]*model.Environment, 0)
	for {
		envs, total, err := s.environmentStore.ListBySpace(ctx, spaceID, &environmentstore.ListOptions{
			Page:     page,
			PageSize: pageSize,
		})
		if err != nil {
			return nil, fmt.Errorf("%w: 查询环境失败", ErrInternal)
		}
		allEnvs = append(allEnvs, envs...)
		if int64(len(allEnvs)) >= total {
			break
		}
		page++
	}
	return allEnvs, nil
}

func chooseEnvironmentName(env *model.Environment) string {
	if env == nil {
		return ""
	}
	if env.DisplayName != "" {
		return env.DisplayName
	}
	return env.Name
}
