// Package member provides member management service.
package member

import (
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// BuiltinRole describes a system built-in role.
type BuiltinRole struct {
	Code        string
	Name        string
	Description string
	ScopeType   string
	Permissions []string
	IsSystem    bool
}

// Role code constants.
const (
	RoleSpaceAdmin = "space_admin"
	RoleEnvAdmin   = "env_admin"
	RoleDeveloper  = "developer"
	RoleOperator   = "operator"
	RoleViewer     = "viewer"
)

// Permission aliases kept for backward compatibility within this package.
const (
	PermSpaceRead          = auth.PermSpaceRead
	PermSpaceUpdate        = auth.PermSpaceUpdate
	PermSpaceDelete        = auth.PermSpaceDelete
	PermSpaceManageMembers = auth.PermSpaceManageMembers

	PermEnvCreate        = auth.PermEnvCreate
	PermEnvRead          = auth.PermEnvRead
	PermEnvUpdate        = auth.PermEnvUpdate
	PermEnvDelete        = auth.PermEnvDelete
	PermEnvDeploy        = auth.PermEnvDeploy
	PermEnvManageMembers = auth.PermEnvManageMembers

	PermComponentCreate  = auth.PermComponentCreate
	PermComponentRead    = auth.PermComponentRead
	PermComponentUpdate  = auth.PermComponentUpdate
	PermComponentDelete  = auth.PermComponentDelete
	PermComponentOperate = auth.PermComponentOperate

	// PermVariableRead   = auth.PermVariableRead
	// PermVariableManage = auth.PermVariableManage

	// PermCredentialRead   = auth.PermCredentialRead
	// PermCredentialManage = auth.PermCredentialManage

	PermAuditRead = auth.PermAuditRead

	PermTaskRead   = auth.PermTaskRead
	PermTaskCancel = auth.PermTaskCancel
)

// BuiltinRoles defines the system built-in roles.
var BuiltinRoles = []BuiltinRole{
	{
		Code:        RoleSpaceAdmin,
		Name:        "空间管理员",
		Description: "拥有空间内所有权限，可管理成员、环境、组件等所有资源",
		ScopeType:   model.ScopeTypeSpace,
		Permissions: []string{
			PermSpaceRead, PermSpaceUpdate, PermSpaceDelete, PermSpaceManageMembers,
			PermEnvCreate, PermEnvRead, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentDelete, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		},
		IsSystem: true,
	},
	{
		Code:        RoleEnvAdmin,
		Name:        "环境管理员",
		Description: "可管理指定环境的所有资源，包括部署、配置和成员管理",
		ScopeType:   model.ScopeTypeEnvironment,
		Permissions: []string{
			PermSpaceRead,
			PermEnvCreate, PermEnvRead, PermEnvUpdate, PermEnvDelete, PermEnvDeploy, PermEnvManageMembers,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentDelete, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		},
		IsSystem: true,
	},
	{
		Code:        RoleDeveloper,
		Name:        "开发者",
		Description: "可进行组件部署和配置，但不能管理环境成员",
		ScopeType:   model.ScopeTypeEnvironment,
		Permissions: []string{
			PermSpaceRead,
			PermEnvRead, PermEnvDeploy,
			PermComponentCreate, PermComponentRead, PermComponentUpdate, PermComponentOperate,
			PermAuditRead,
			PermTaskRead, PermTaskCancel,
		},
		IsSystem: true,
	},
	{
		Code:        RoleOperator,
		Name:        "运维人员",
		Description: "可执行运维操作，如组件启停、重启等",
		ScopeType:   model.ScopeTypeEnvironment,
		Permissions: []string{
			PermSpaceRead,
			PermEnvRead,
			PermComponentRead, PermComponentOperate,
			PermAuditRead,
			PermTaskRead,
		},
		IsSystem: true,
	},
	{
		Code:        RoleViewer,
		Name:        "只读用户",
		Description: "仅可查看资源，不能进行任何修改操作",
		ScopeType:   model.ScopeTypeSpace,
		Permissions: []string{
			PermSpaceRead,
			PermEnvRead,
			PermComponentRead,
			PermAuditRead,
			PermTaskRead,
		},
		IsSystem: true,
	},
}

// RolePermissions maps role codes to their permission lists.
var RolePermissions = map[string][]string{
	RoleSpaceAdmin: BuiltinRoles[0].Permissions,
	RoleEnvAdmin:   BuiltinRoles[1].Permissions,
	RoleDeveloper:  BuiltinRoles[2].Permissions,
	RoleOperator:   BuiltinRoles[3].Permissions,
	RoleViewer:     BuiltinRoles[4].Permissions,
}

// GetBuiltinRole returns the built-in role definition by code.
func GetBuiltinRole(code string) (*BuiltinRole, bool) {
	for i := range BuiltinRoles {
		if BuiltinRoles[i].Code == code {
			return &BuiltinRoles[i], true
		}
	}
	return nil, false
}

// GetRolePermissions returns the permission list for a role code.
func GetRolePermissions(code string) ([]string, bool) {
	perms, ok := RolePermissions[code]
	return perms, ok
}

// BuiltinRoleDefs converts BuiltinRoles to auth.RoleDefinition slice for
// use with auth.NewStoreAuthorizer.
func BuiltinRoleDefs() []auth.RoleDefinition {
	defs := make([]auth.RoleDefinition, len(BuiltinRoles))
	for i, r := range BuiltinRoles {
		defs[i] = auth.RoleDefinition{
			Code:        r.Code,
			Permissions: r.Permissions,
			ScopeType:   r.ScopeType,
		}
	}
	return defs
}
