// Package member provides storage interfaces and implementations for member service.
package member

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlMemberStore implements MemberStore using MySQL.
type mysqlMemberStore struct {
	db *gorm.DB
}

// NewMySQLMemberStore creates a new MySQL-based member store.
func NewMySQLMemberStore(db *gorm.DB) MemberStore {
	return &mysqlMemberStore{db: db}
}

// Create creates a new member.
func (s *mysqlMemberStore) Create(ctx context.Context, member *model.Member) error {
	return s.db.WithContext(ctx).Create(member).Error
}

// Get retrieves a member by ID.
func (s *mysqlMemberStore) Get(ctx context.Context, id uint64) (*model.Member, error) {
	var member model.Member
	err := s.db.WithContext(ctx).First(&member, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &member, nil
}

// GetBySpaceAndUser retrieves a member by space ID and user ID.
func (s *mysqlMemberStore) GetBySpaceAndUser(
	ctx context.Context,
	spaceID string,
	userID string,
) (*model.Member, error) {
	var member model.Member
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND user_id = ?", spaceID, userID).
		First(&member).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &member, nil
}

// Update updates an existing member.
func (s *mysqlMemberStore) Update(ctx context.Context, member *model.Member) error {
	return s.db.WithContext(ctx).Save(member).Error
}

// Delete soft-deletes a member by ID.
func (s *mysqlMemberStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Member{}, id).Error
}

// DeleteBySpaceAndUser deletes a member by space ID and user ID.
func (s *mysqlMemberStore) DeleteBySpaceAndUser(ctx context.Context, spaceID string, userID string) error {
	return s.db.WithContext(ctx).
		Where("space_id = ? AND user_id = ?", spaceID, userID).
		Delete(&model.Member{}).Error
}

// List retrieves members with pagination and filtering.
func (s *mysqlMemberStore) List(ctx context.Context, opts *ListOptions) ([]*model.Member, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var members []*model.Member
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Member{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&members).Error; err != nil {
		return nil, 0, err
	}

	return members, total, nil
}

// ListBySpace lists all members in a space.
func (s *mysqlMemberStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Member, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListByUser lists all memberships for a user.
func (s *mysqlMemberStore) ListByUser(
	ctx context.Context,
	userID string,
	opts *ListOptions,
) ([]*model.Member, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["user_id"] = userID
	return s.List(ctx, opts)
}

// UpdateRole updates the role of a member.
func (s *mysqlMemberStore) UpdateRole(ctx context.Context, id uint64, roleCode string) error {
	return s.db.WithContext(ctx).Model(&model.Member{}).
		Where("id = ?", id).
		Update("role_code", roleCode).Error
}

// UpdateScope updates the scope of a member.
func (s *mysqlMemberStore) UpdateScope(ctx context.Context, id uint64, scopeType string, envIDs []string) error {
	return s.db.WithContext(ctx).Model(&model.Member{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"scope_type":      scopeType,
			"environment_ids": model.StringSlice(envIDs),
		}).Error
}

// UpdateStatus updates the status of a member.
func (s *mysqlMemberStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Member{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// Exists checks if a member exists by space and user.
func (s *mysqlMemberStore) Exists(ctx context.Context, spaceID string, userID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Member{}).
		Where("space_id = ? AND user_id = ?", spaceID, userID).
		Count(&count).Error
	return count > 0, err
}

// CountBySpace counts members in a space.
func (s *mysqlMemberStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Member{}).
		Where("space_id = ?", spaceID).
		Count(&count).Error
	return count, err
}

// BatchCreate creates multiple members in a transaction.
func (s *mysqlMemberStore) BatchCreate(ctx context.Context, members []*model.Member) error {
	return s.db.WithContext(ctx).CreateInBatches(members, 100).Error
}

// BatchDelete deletes multiple members by IDs.
func (s *mysqlMemberStore) BatchDelete(ctx context.Context, ids []uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Member{}, ids).Error
}

// mysqlRoleStore implements RoleStore using MySQL.
type mysqlRoleStore struct {
	db *gorm.DB
}

// NewMySQLRoleStore creates a new MySQL-based role store.
func NewMySQLRoleStore(db *gorm.DB) RoleStore {
	return &mysqlRoleStore{db: db}
}

// Create creates a new role.
func (s *mysqlRoleStore) Create(ctx context.Context, role *model.Role) error {
	return s.db.WithContext(ctx).Create(role).Error
}

// Get retrieves a role by ID.
func (s *mysqlRoleStore) Get(ctx context.Context, id uint64) (*model.Role, error) {
	var role model.Role
	err := s.db.WithContext(ctx).First(&role, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

// GetByCode retrieves a role by code.
func (s *mysqlRoleStore) GetByCode(ctx context.Context, code string) (*model.Role, error) {
	var role model.Role
	err := s.db.WithContext(ctx).Where("code = ?", code).First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

// Update updates an existing role.
func (s *mysqlRoleStore) Update(ctx context.Context, role *model.Role) error {
	return s.db.WithContext(ctx).Save(role).Error
}

// Delete soft-deletes a role by ID.
func (s *mysqlRoleStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Role{}, id).Error
}

// List retrieves all roles.
func (s *mysqlRoleStore) List(ctx context.Context, opts *ListOptions) ([]*model.Role, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 100}
	}

	var roles []*model.Role
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Role{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&roles).Error; err != nil {
		return nil, 0, err
	}

	return roles, total, nil
}

// ListByScope lists roles by scope type.
func (s *mysqlRoleStore) ListByScope(ctx context.Context, scopeType string) ([]*model.Role, error) {
	var roles []*model.Role
	err := s.db.WithContext(ctx).Where("scope_type = ?", scopeType).Find(&roles).Error
	return roles, err
}

// Exists checks if a role exists by code.
func (s *mysqlRoleStore) Exists(ctx context.Context, code string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Role{}).
		Where("code = ?", code).
		Count(&count).Error
	return count > 0, err
}
