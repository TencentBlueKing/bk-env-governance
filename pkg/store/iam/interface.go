// Package iam 提供权限中心分级管理员与角色的持久化。
package iam

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Store 权限中心分级管理员与角色的持久化接口。
type Store interface {
	GetGradeManagerBySpaceID(ctx context.Context, spaceID string) (*model.IAMGradeManager, error)
	CreateGradeManager(ctx context.Context, gm *model.IAMGradeManager) error
	GetAdminRoleBySpaceID(ctx context.Context, spaceID string) (*model.IAMRole, error)
	CreateRole(ctx context.Context, role *model.IAMRole) error
}
