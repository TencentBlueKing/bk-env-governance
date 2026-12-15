// Package iamsync 同步空间在权限中心的分级管理员、角色用户组、授权与成员。
package iamsync

import (
	"context"
	"fmt"
	"time"

	"github.com/samber/lo"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/extapi/iam"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	iamstore "github.com/Tencent/bk-env-governance/pkg/store/iam"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	ensureTimeout = 120 * time.Second
	// spaceAdminRoleCode 与 internal/member.RoleSpaceAdmin 同值；pkg 不得引用 internal。
	spaceAdminRoleCode = "space_admin"
)

func spaceAdminGroupDescription(spaceName string) string {
	return fmt.Sprintf("工作空间(%s)的管理员, 拥有该工作空间下的所有权限", spaceName)
}

type createdBCSProjectReader interface {
	GetCreatedBySpaceID(ctx context.Context, spaceID string) (*model.SpaceBcsProject, error)
}

type spaceMemberLister interface {
	ListBySpace(ctx context.Context, spaceID string, opts *memberstore.ListOptions) ([]*model.Member, int64, error)
}

// Syncer 为内建 BCS 项目同步空间分级管理员、admin 用户组、授权与成员。
type Syncer struct {
	client      iam.Client
	store       iamstore.Store
	bcsProjects createdBCSProjectReader
	members     spaceMemberLister
	bcsSystemID string
}

// NewSyncer 构造 IAM 同步器。
func NewSyncer(
	client iam.Client,
	store iamstore.Store,
	bcsProjects createdBCSProjectReader,
	members spaceMemberLister,
	bcsSystemID string,
) *Syncer {
	return &Syncer{
		client:      client,
		store:       store,
		bcsProjects: bcsProjects,
		members:     members,
		bcsSystemID: bcsSystemID,
	}
}

// EnsureSpaceIAM 在独立 goroutine 中同步空间 IAM；失败只打日志。
func (s *Syncer) EnsureSpaceIAM(ctx context.Context, space *model.Space) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				applog.FromContext(ctx).Error("IAM 授权 goroutine panic，不影响空间操作",
					zap.String("space_id", space.SpaceID),
					zap.String("space_name", space.Name),
					zap.Any("panic", rec))
			}
		}()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ensureTimeout)
		defer cancel()
		if err := s.ensureSpaceIAM(ctx, space); err != nil {
			applog.FromContext(ctx).Error("IAM 授权失败，不影响空间操作",
				zap.String("space_id", space.SpaceID),
				zap.String("space_name", space.Name),
				zap.Error(err))
		}
	}()
}

func (s *Syncer) ensureSpaceIAM(ctx context.Context, space *model.Space) error {
	bcsProject, err := s.bcsProjects.GetCreatedBySpaceID(ctx, space.SpaceID)
	if err != nil {
		return fmt.Errorf("get created bcs project by space_id=%s: %w", space.SpaceID, err)
	}
	if bcsProject == nil {
		return nil
	}

	admins, err := s.spaceAdminIAMUsers(ctx, space.SpaceID)
	if err != nil {
		return err
	}

	scopes, err := iam.RenderBCSAdminScopes(iam.BCSAdminScopeVars{
		BCSSystemID: s.bcsSystemID,
		ProjectID:   bcsProject.ProjectID,
		ProjectName: bcsProject.ProjectName,
	})
	if err != nil {
		return err
	}

	adminRole, err := s.store.GetAdminRoleBySpaceID(ctx, space.SpaceID)
	if err != nil {
		return fmt.Errorf("read iam admin role: %w", err)
	}
	if adminRole == nil {
		adminRole, err = s.createSpaceAdminRole(ctx, space, admins, scopes)
		if err != nil {
			return err
		}
	}
	if err := s.client.GrantUserGroupPolicies(ctx, adminRole.UserGroupID, scopes); err != nil {
		return fmt.Errorf("grant policies: %w", err)
	}
	return s.syncIAMGroupMembers(ctx, adminRole.UserGroupID, admins)
}

func (s *Syncer) createSpaceAdminRole(
	ctx context.Context,
	space *model.Space,
	admins []string,
	scopes []iam.AuthorizationScope,
) (*model.IAMRole, error) {
	gm, err := s.store.GetGradeManagerBySpaceID(ctx, space.SpaceID)
	if err != nil {
		return nil, fmt.Errorf("read iam grade manager: %w", err)
	}
	if gm == nil {
		gmID, err := s.client.CreateGradeManager(ctx, iam.CreateGradeManagerRequest{
			Name:                fmt.Sprintf("bkenv-%s", space.Name),
			Description:         "space admin",
			Members:             admins,
			AuthorizationScopes: scopes,
		})
		if err != nil {
			return nil, fmt.Errorf("create grade manager: %w", err)
		}
		gm = &model.IAMGradeManager{
			SpaceID:        space.SpaceID,
			GradeManagerID: gmID,
		}
		if err := s.store.CreateGradeManager(ctx, gm); err != nil {
			return nil, fmt.Errorf("persist iam grade manager: %w", err)
		}
	}

	roleName := fmt.Sprintf("space(%s)-admin", space.Name)
	groups, err := s.client.CreateUserGroups(ctx, gm.GradeManagerID, iam.UserGroupParam{
		Name:        roleName,
		Description: spaceAdminGroupDescription(space.Name),
		Readonly:    true,
	})
	if err != nil {
		return nil, fmt.Errorf("create user groups: %w", err)
	}
	role := &model.IAMRole{
		Name:           roleName,
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        space.SpaceID,
		IsGradeManager: true,
		UserGroupID:    groups[0].ID,
	}
	if err := s.store.CreateRole(ctx, role); err != nil {
		return nil, fmt.Errorf("persist iam role: %w", err)
	}
	return role, nil
}

func (s *Syncer) spaceAdminIAMUsers(ctx context.Context, spaceID string) ([]string, error) {
	members, _, err := s.members.ListBySpace(ctx, spaceID, &memberstore.ListOptions{
		Page:     1,
		PageSize: 10000,
		Filters: map[string]any{
			"role_code": spaceAdminRoleCode,
			"status":    model.StatusActive,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("list space admins: %w", err)
	}
	// 权限中心 subject 只认登录名，对应 Member.UserID；UserName 是可由前端填写的展示名。
	return lo.Uniq(lo.Map(members, func(m *model.Member, _ int) string {
		return m.UserID
	})), nil
}

func (s *Syncer) syncIAMGroupMembers(ctx context.Context, groupID int, desired []string) error {
	currentMembers, err := s.client.ListUserGroupMembers(ctx, groupID)
	if err != nil {
		return fmt.Errorf("list group members: %w", err)
	}
	current := lo.Uniq(lo.FilterMap(currentMembers, func(m iam.UserMember, _ int) (string, bool) {
		return m.ID, m.Type == "user" && m.ID != ""
	}))
	if add := lo.Without(desired, current...); len(add) > 0 {
		if err := s.client.AddUserGroupMembers(ctx, groupID, add); err != nil {
			return fmt.Errorf("add group members: %w", err)
		}
	}
	if remove := lo.Without(current, desired...); len(remove) > 0 {
		if err := s.client.DeleteUserGroupMembers(ctx, groupID, remove); err != nil {
			return fmt.Errorf("delete group members: %w", err)
		}
	}
	return nil
}
