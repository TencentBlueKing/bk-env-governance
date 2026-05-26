// Package auth provides package functionality.
package auth

import (
	"context"
	"fmt"

	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
)

// RoleDefinition describes a built-in role used as fallback when the role is
// not found in the database.
type RoleDefinition struct {
	Code        string
	Permissions []string
	ScopeType   string
}

// StoreAuthorizer implements Authorizer using MySQL-backed stores.
type StoreAuthorizer struct {
	memberStore        memberstore.MemberStore
	roleStore          memberstore.RoleStore
	spaceStore         spacestore.SpaceStore
	globalAdminChecker GlobalAdminChecker
	builtinRoles       map[string]*RoleDefinition
}

// StoreAuthorizerOption configures a StoreAuthorizer.
type StoreAuthorizerOption func(*StoreAuthorizer)

// WithMemberStore sets the member store.
func WithMemberStore(s memberstore.MemberStore) StoreAuthorizerOption {
	return func(a *StoreAuthorizer) { a.memberStore = s }
}

// WithRoleStore sets the role store.
func WithRoleStore(s memberstore.RoleStore) StoreAuthorizerOption {
	return func(a *StoreAuthorizer) { a.roleStore = s }
}

// WithSpaceStore sets the space store.
func WithSpaceStore(s spacestore.SpaceStore) StoreAuthorizerOption {
	return func(a *StoreAuthorizer) { a.spaceStore = s }
}

// WithGlobalAdminChecker sets the global admin checker.
func WithGlobalAdminChecker(c GlobalAdminChecker) StoreAuthorizerOption {
	return func(a *StoreAuthorizer) { a.globalAdminChecker = c }
}

// WithBuiltinRoles registers built-in role definitions as fallback.
func WithBuiltinRoles(roles []RoleDefinition) StoreAuthorizerOption {
	return func(a *StoreAuthorizer) {
		for i := range roles {
			a.builtinRoles[roles[i].Code] = &roles[i]
		}
	}
}

// NewStoreAuthorizer creates a StoreAuthorizer with the given options.
func NewStoreAuthorizer(opts ...StoreAuthorizerOption) *StoreAuthorizer {
	a := &StoreAuthorizer{
		builtinRoles: make(map[string]*RoleDefinition),
	}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// CheckPermission implements Authorizer.
func (a *StoreAuthorizer) CheckPermission(ctx context.Context, req *CheckRequest) (*CheckResult, error) {
	if req == nil || req.SpaceID == "" || req.UserID == "" || req.Permission == "" {
		return &CheckResult{Allowed: false, Reason: "参数不完整"}, nil
	}

	// 1. Validate space and check owner
	if a.spaceStore != nil {
		spaceModel, err := a.spaceStore.GetBySpaceID(ctx, req.SpaceID)
		if err != nil {
			return nil, fmt.Errorf("获取空间失败: %w", err)
		}
		if spaceModel == nil {
			return &CheckResult{Allowed: false, Reason: "空间不存在"}, nil
		}
		if spaceModel.Owner == req.UserID {
			return &CheckResult{Allowed: true, Role: "owner"}, nil
		}
	}

	if a.IsGlobalAdmin(req.UserID) {
		return &CheckResult{Allowed: true, Role: "global_admin"}, nil
	}

	// 2. Get member
	if a.memberStore == nil {
		return nil, fmt.Errorf("成员存储未初始化")
	}
	memberModel, err := a.memberStore.GetBySpaceAndUser(ctx, req.SpaceID, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("获取成员失败: %w", err)
	}
	if memberModel == nil {
		return &CheckResult{Allowed: false, Reason: "用户不是空间成员"}, nil
	}

	// 3. Check active and not expired
	if !memberModel.IsActive() {
		return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "成员已被禁用"}, nil
	}
	if memberModel.IsExpired() {
		return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "权限已过期"}, nil
	}

	// 4. Resolve role (DB first, builtin fallback)
	permissions, scopeType, err := a.resolveRolePermissions(ctx, memberModel.RoleCode)
	if err != nil {
		return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "角色不存在"}, nil
	}
	_ = scopeType

	// 5. Check permission
	if !containsString(permissions, req.Permission) {
		return &CheckResult{
			Allowed: false,
			Role:    memberModel.RoleCode,
			Reason:  fmt.Sprintf("角色 %s 没有 %s 权限", memberModel.RoleCode, req.Permission),
		}, nil
	}

	// 6. Check resource scope
	resourceType := req.ResourceType
	if resourceType == "" || resourceType == model.ScopeTypeSpace {
		if memberModel.Scope.Type == model.ScopeTypeSpace {
			return &CheckResult{Allowed: true, Role: memberModel.RoleCode}, nil
		}
		return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "权限范围不足"}, nil
	}

	if resourceType == model.ScopeTypeEnvironment {
		if memberModel.HasEnvironmentAccess(req.ResourceID) {
			return &CheckResult{Allowed: true, Role: memberModel.RoleCode}, nil
		}
		return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "环境不在授权范围"}, nil
	}

	return &CheckResult{Allowed: false, Role: memberModel.RoleCode, Reason: "资源类型不支持"}, nil
}

// IsGlobalAdmin reports whether the given user ID is configured as a global admin.
func (a *StoreAuthorizer) IsGlobalAdmin(userID string) bool {
	if a == nil || a.globalAdminChecker == nil {
		return false
	}
	return a.globalAdminChecker.IsGlobalAdmin(userID)
}

func (a *StoreAuthorizer) resolveRolePermissions(
	ctx context.Context,
	roleCode string,
) (permissions []string, scopeType string, err error) {
	if a.roleStore != nil {
		roleModel, err := a.roleStore.GetByCode(ctx, roleCode)
		if err != nil {
			return nil, "", err
		}
		if roleModel != nil {
			return []string(roleModel.Permissions), roleModel.ScopeType, nil
		}
	}

	if def, ok := a.builtinRoles[roleCode]; ok {
		return def.Permissions, def.ScopeType, nil
	}

	return nil, "", fmt.Errorf("角色 %s 不存在", roleCode)
}

func containsString(ss []string, target string) bool {
	for _, s := range ss {
		if s == target {
			return true
		}
	}
	return false
}
