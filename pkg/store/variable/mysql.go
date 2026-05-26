// Package variable provides storage interfaces and implementations for variable service.
package variable

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlVariableStore implements VariableStore using MySQL.
type mysqlVariableStore struct {
	db *gorm.DB
}

// NewMySQLVariableStore creates a new MySQL-based variable store.
func NewMySQLVariableStore(db *gorm.DB) VariableStore {
	return &mysqlVariableStore{db: db}
}

// Create creates a new variable.
func (s *mysqlVariableStore) Create(ctx context.Context, variable *model.Variable) error {
	return s.db.WithContext(ctx).Create(variable).Error
}

// Get retrieves a variable by ID.
func (s *mysqlVariableStore) Get(ctx context.Context, id uint64) (*model.Variable, error) {
	var variable model.Variable
	err := s.db.WithContext(ctx).First(&variable, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &variable, nil
}

// GetByKey retrieves a variable by scope and key.
func (s *mysqlVariableStore) GetByKey(
	ctx context.Context,
	spaceID string,
	scope, scopeID, key string,
) (*model.Variable, error) {
	var variable model.Variable
	query := s.db.WithContext(ctx).
		Where("space_id = ? AND scope = ? AND `key` = ?", spaceID, scope, key)

	if scopeID != "" {
		query = query.Where("scope_id = ?", scopeID)
	} else {
		query = query.Where("scope_id = '' OR scope_id IS NULL")
	}

	err := query.First(&variable).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &variable, nil
}

// Update updates an existing variable.
func (s *mysqlVariableStore) Update(ctx context.Context, variable *model.Variable) error {
	return s.db.WithContext(ctx).Save(variable).Error
}

// Delete soft-deletes a variable by ID.
func (s *mysqlVariableStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Variable{}, id).Error
}

// List retrieves variables with pagination and filtering.
func (s *mysqlVariableStore) List(ctx context.Context, opts *ListOptions) ([]*model.Variable, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var variables []*model.Variable
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Variable{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("`key` ASC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&variables).Error; err != nil {
		return nil, 0, err
	}

	return variables, total, nil
}

// ListBySpace lists variables in a space.
func (s *mysqlVariableStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Variable, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 100}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListByScope lists variables by scope.
func (s *mysqlVariableStore) ListByScope(
	ctx context.Context,
	spaceID string,
	scope, scopeID string,
	opts *ListOptions,
) ([]*model.Variable, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 100}
	}

	var variables []*model.Variable
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("space_id = ? AND scope = ?", spaceID, scope)

	if scopeID != "" {
		query = query.Where("scope_id = ?", scopeID)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("`key` ASC")

	if err := query.Find(&variables).Error; err != nil {
		return nil, 0, err
	}

	return variables, total, nil
}

// ListSpaceVariables lists space-level variables.
func (s *mysqlVariableStore) ListSpaceVariables(ctx context.Context, spaceID string) ([]*model.Variable, error) {
	var variables []*model.Variable
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND scope = ?", spaceID, model.ScopeTypeSpace).
		Order("`key` ASC").
		Find(&variables).Error
	return variables, err
}

// ListEnvironmentVariables lists environment-level variables.
func (s *mysqlVariableStore) ListEnvironmentVariables(
	ctx context.Context,
	spaceID string,
	envID string,
) ([]*model.Variable, error) {
	var variables []*model.Variable
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND scope = ? AND scope_id = ?", spaceID, model.ScopeTypeEnvironment, envID).
		Order("`key` ASC").
		Find(&variables).Error
	return variables, err
}

// ListComponentVariables lists component-level variables.
func (s *mysqlVariableStore) ListComponentVariables(
	ctx context.Context,
	spaceID string,
	componentID string,
) ([]*model.Variable, error) {
	var variables []*model.Variable
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND scope = ? AND scope_id = ?", spaceID, model.ScopeTypeComponent, componentID).
		Order("`key` ASC").
		Find(&variables).Error
	return variables, err
}

// UpdateValue updates the value of a variable.
func (s *mysqlVariableStore) UpdateValue(ctx context.Context, id uint64, value string, updatedBy string) error {
	return s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"value":      value,
			"updated_by": updatedBy,
			"version":    gorm.Expr("version + 1"),
		}).Error
}

// IncrementVersion increments the version of a variable.
func (s *mysqlVariableStore) IncrementVersion(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("id = ?", id).
		UpdateColumn("version", gorm.Expr("version + 1")).Error
}

// Exists checks if a variable exists by key in scope.
func (s *mysqlVariableStore) Exists(ctx context.Context, spaceID string, scope, scopeID, key string) (bool, error) {
	var count int64
	query := s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("space_id = ? AND scope = ? AND `key` = ?", spaceID, scope, key)

	if scopeID != "" {
		query = query.Where("scope_id = ?", scopeID)
	}

	err := query.Count(&count).Error
	return count > 0, err
}

// BatchCreate creates multiple variables.
func (s *mysqlVariableStore) BatchCreate(ctx context.Context, variables []*model.Variable) error {
	return s.db.WithContext(ctx).CreateInBatches(variables, 100).Error
}

// BatchDelete deletes multiple variables by IDs.
func (s *mysqlVariableStore) BatchDelete(ctx context.Context, ids []uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Variable{}, ids).Error
}

// CountBySpace counts variables in a space.
func (s *mysqlVariableStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("space_id = ?", spaceID).
		Count(&count).Error
	return count, err
}

// CountByScope counts variables in a scope.
func (s *mysqlVariableStore) CountByScope(ctx context.Context, spaceID string, scope, scopeID string) (int64, error) {
	var count int64
	query := s.db.WithContext(ctx).Model(&model.Variable{}).
		Where("space_id = ? AND scope = ?", spaceID, scope)

	if scopeID != "" {
		query = query.Where("scope_id = ?", scopeID)
	}

	err := query.Count(&count).Error
	return count, err
}

// mysqlVariableHistoryStore implements VariableHistoryStore using MySQL.
type mysqlVariableHistoryStore struct {
	db *gorm.DB
}

// NewMySQLVariableHistoryStore creates a new MySQL-based variable history store.
func NewMySQLVariableHistoryStore(db *gorm.DB) VariableHistoryStore {
	return &mysqlVariableHistoryStore{db: db}
}

// Create creates a new history record.
func (s *mysqlVariableHistoryStore) Create(ctx context.Context, history *model.VariableHistory) error {
	return s.db.WithContext(ctx).Create(history).Error
}

// Get retrieves a history record by ID.
func (s *mysqlVariableHistoryStore) Get(ctx context.Context, id uint64) (*model.VariableHistory, error) {
	var history model.VariableHistory
	err := s.db.WithContext(ctx).First(&history, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &history, nil
}

// ListByVariable lists history records for a variable.
func (s *mysqlVariableHistoryStore) ListByVariable(
	ctx context.Context,
	variableID uint64,
	opts *ListOptions,
) ([]*model.VariableHistory, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var histories []*model.VariableHistory
	var total int64

	query := s.db.WithContext(ctx).Model(&model.VariableHistory{}).
		Where("variable_id = ?", variableID)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("version DESC")

	if err := query.Find(&histories).Error; err != nil {
		return nil, 0, err
	}

	return histories, total, nil
}

// GetVersion retrieves a specific version of a variable.
func (s *mysqlVariableHistoryStore) GetVersion(
	ctx context.Context,
	variableID uint64,
	version int,
) (*model.VariableHistory, error) {
	var history model.VariableHistory
	err := s.db.WithContext(ctx).
		Where("variable_id = ? AND version = ?", variableID, version).
		First(&history).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &history, nil
}

// GetLatest retrieves the latest history record for a variable.
func (s *mysqlVariableHistoryStore) GetLatest(ctx context.Context, variableID uint64) (*model.VariableHistory, error) {
	var history model.VariableHistory
	err := s.db.WithContext(ctx).
		Where("variable_id = ?", variableID).
		Order("version DESC").
		First(&history).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &history, nil
}

// DeleteByVariable deletes all history for a variable.
func (s *mysqlVariableHistoryStore) DeleteByVariable(ctx context.Context, variableID uint64) error {
	return s.db.WithContext(ctx).
		Where("variable_id = ?", variableID).
		Delete(&model.VariableHistory{}).Error
}

// CountByVariable counts history records for a variable.
func (s *mysqlVariableHistoryStore) CountByVariable(ctx context.Context, variableID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.VariableHistory{}).
		Where("variable_id = ?", variableID).
		Count(&count).Error
	return count, err
}
