// Package dependency provides storage interfaces and implementations for dependency service.
package dependency

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// mysqlDependencyValidationResultStore implements DependencyValidationResultStore using MySQL.
type mysqlDependencyValidationResultStore struct {
	db *gorm.DB
}

// NewMySQLDependencyValidationResultStore creates a new MySQL-based dependency validation result store.
func NewMySQLDependencyValidationResultStore(db *gorm.DB) DependencyValidationResultStore {
	return &mysqlDependencyValidationResultStore{db: db}
}

// Create creates a new validation result.
func (s *mysqlDependencyValidationResultStore) Create(ctx context.Context, result *DependencyValidationResult) error {
	return s.db.WithContext(ctx).Create(result).Error
}

// Get retrieves a validation result by ID.
func (s *mysqlDependencyValidationResultStore) Get(
	ctx context.Context,
	id uint64,
) (*DependencyValidationResult, error) {
	var result DependencyValidationResult
	err := s.db.WithContext(ctx).First(&result, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &result, nil
}

// GetByValidationID retrieves a validation result by validation ID.
func (s *mysqlDependencyValidationResultStore) GetByValidationID(
	ctx context.Context,
	validationID string,
) (*DependencyValidationResult, error) {
	var result DependencyValidationResult
	err := s.db.WithContext(ctx).Where("validation_id = ?", validationID).First(&result).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &result, nil
}

// List retrieves validation results with pagination and filtering.
func (s *mysqlDependencyValidationResultStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*DependencyValidationResult, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var results []*DependencyValidationResult
	var total int64

	query := s.db.WithContext(ctx).Model(&DependencyValidationResult{})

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

	if err := query.Find(&results).Error; err != nil {
		return nil, 0, err
	}

	return results, total, nil
}

// ListByEnvironment lists validation results for an environment.
func (s *mysqlDependencyValidationResultStore) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *ListOptions,
) ([]*DependencyValidationResult, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["environment_id"] = envID
	return s.List(ctx, opts)
}

// GetLatestByEnvironment gets the latest validation result for an environment.
func (s *mysqlDependencyValidationResultStore) GetLatestByEnvironment(
	ctx context.Context,
	envID uint64,
) (*DependencyValidationResult, error) {
	var result DependencyValidationResult
	err := s.db.WithContext(ctx).
		Where("environment_id = ?", envID).
		Order("created_at DESC").
		First(&result).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &result, nil
}

// Delete deletes a validation result.
func (s *mysqlDependencyValidationResultStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&DependencyValidationResult{}, id).Error
}

// DeleteByEnvironment deletes all validation results for an environment.
func (s *mysqlDependencyValidationResultStore) DeleteByEnvironment(ctx context.Context, envID uint64) error {
	return s.db.WithContext(ctx).Where("environment_id = ?", envID).Delete(&DependencyValidationResult{}).Error
}

// CountByEnvironment counts validation results for an environment.
func (s *mysqlDependencyValidationResultStore) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&DependencyValidationResult{}).
		Where("environment_id = ?", envID).
		Count(&count).Error
	return count, err
}
