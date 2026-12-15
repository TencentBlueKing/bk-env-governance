// Package space provides storage interfaces and implementations for space service.
package space

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlStore implements SpaceStore using MySQL.
type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore creates a new MySQL-based space store.
func NewMySQLStore(db *gorm.DB) SpaceStore {
	return &mysqlStore{db: db}
}

// Create creates a new space.
func (s *mysqlStore) Create(ctx context.Context, space *model.Space) error {
	return s.db.WithContext(ctx).Create(space).Error
}

// Get retrieves a space by ID.
func (s *mysqlStore) Get(ctx context.Context, id uint64) (*model.Space, error) {
	var space model.Space
	err := s.db.WithContext(ctx).First(&space, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &space, nil
}

// GetBySpaceID retrieves a space by business ID (space-{uuid}).
func (s *mysqlStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	var space model.Space
	err := s.db.WithContext(ctx).Where("space_id = ?", spaceID).First(&space).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &space, nil
}

// GetByBkBizID retrieves a space by CMDB business ID.
func (s *mysqlStore) GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error) {
	var space model.Space
	err := s.db.WithContext(ctx).Where("bk_biz_id = ?", bkBizID).First(&space).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &space, nil
}

// GetByName retrieves a space by name.
func (s *mysqlStore) GetByName(ctx context.Context, name string) (*model.Space, error) {
	var space model.Space
	err := s.db.WithContext(ctx).Where("name = ?", name).First(&space).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &space, nil
}

// Update updates an existing space.
func (s *mysqlStore) Update(ctx context.Context, space *model.Space) error {
	return s.db.WithContext(ctx).Save(space).Error
}

// Delete soft-deletes a space by ID.
func (s *mysqlStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Space{}, id).Error
}

// List retrieves spaces with pagination and filtering.
func (s *mysqlStore) List(ctx context.Context, opts *ListOptions) ([]*model.Space, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var spaces []*model.Space
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Space{})

	// Apply filters
	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply ordering
	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	// Apply pagination
	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&spaces).Error; err != nil {
		return nil, 0, err
	}

	return spaces, total, nil
}

// UpdateStatus updates the status of a space.
func (s *mysqlStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateQuota updates the quota of a space.
func (s *mysqlStore) UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"quota_max_environments": maxEnvs,
			"quota_max_components":   maxComps,
			"quota_max_members":      maxMembers,
		}).Error
}

// UpdateStatistics updates the statistics counters.
func (s *mysqlStore) UpdateStatistics(ctx context.Context, id uint64, envCount, compCount, memberCount int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"stats_environment_count": envCount,
			"stats_component_count":   compCount,
			"stats_member_count":      memberCount,
		}).Error
}

// IncrementEnvironmentCount increments the environment count.
func (s *mysqlStore) IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		UpdateColumn("stats_environment_count", gorm.Expr("stats_environment_count + ?", delta)).Error
}

// IncrementComponentCount increments the component count.
func (s *mysqlStore) IncrementComponentCount(ctx context.Context, id uint64, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		UpdateColumn("stats_component_count", gorm.Expr("stats_component_count + ?", delta)).Error
}

// IncrementMemberCount increments the member count.
func (s *mysqlStore) IncrementMemberCount(ctx context.Context, id uint64, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("id = ?", id).
		UpdateColumn("stats_member_count", gorm.Expr("stats_member_count + ?", delta)).Error
}

// Exists checks if a space exists by name.
func (s *mysqlStore) Exists(ctx context.Context, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Space{}).
		Where("name = ?", name).
		Count(&count).Error
	return count > 0, err
}

// ListByOwner lists spaces owned by a user.
func (s *mysqlStore) ListByOwner(ctx context.Context, owner string, opts *ListOptions) ([]*model.Space, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	opts.Filters = map[string]interface{}{
		"owner": owner,
	}
	return s.List(ctx, opts)
}

// DeleteBySpaceID soft-deletes a space by business ID (space-{uuid}).
func (s *mysqlStore) DeleteBySpaceID(ctx context.Context, spaceID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, record := range []any{&model.ConfigSetVersion{}, &model.ConfigSet{}, &model.Space{}} {
			if err := tx.Where("space_id = ?", spaceID).Delete(record).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateStatusBySpaceID updates the status of a space by business ID.
func (s *mysqlStore) UpdateStatusBySpaceID(ctx context.Context, spaceID string, status string) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		Update("status", status).Error
}

// UpdateQuotaBySpaceID updates the quota of a space by business ID.
func (s *mysqlStore) UpdateQuotaBySpaceID(
	ctx context.Context,
	spaceID string,
	maxEnvs, maxComps, maxMembers int,
) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		Updates(map[string]interface{}{
			"quota_max_environments": maxEnvs,
			"quota_max_components":   maxComps,
			"quota_max_members":      maxMembers,
		}).Error
}

// UpdateStatisticsBySpaceID updates the statistics counters by business ID.
func (s *mysqlStore) UpdateStatisticsBySpaceID(
	ctx context.Context,
	spaceID string,
	envCount, compCount, memberCount int,
) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		Updates(map[string]interface{}{
			"stats_environment_count": envCount,
			"stats_component_count":   compCount,
			"stats_member_count":      memberCount,
		}).Error
}

// IncrementEnvironmentCountBySpaceID increments the environment count by business ID.
func (s *mysqlStore) IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		UpdateColumn("stats_environment_count", gorm.Expr("stats_environment_count + ?", delta)).Error
}

// IncrementComponentCountBySpaceID increments the component count by business ID.
func (s *mysqlStore) IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		UpdateColumn("stats_component_count", gorm.Expr("stats_component_count + ?", delta)).Error
}

// IncrementMemberCountBySpaceID increments the member count by business ID.
func (s *mysqlStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Space{}).
		Where("space_id = ?", spaceID).
		UpdateColumn("stats_member_count", gorm.Expr("stats_member_count + ?", delta)).Error
}
