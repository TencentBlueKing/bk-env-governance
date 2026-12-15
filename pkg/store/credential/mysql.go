// Package credential provides storage interfaces and implementations for credential service.
package credential

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlCredentialStore implements CredentialStore using MySQL.
type mysqlCredentialStore struct {
	db *gorm.DB
}

// NewMySQLCredentialStore creates a new MySQL-based credential store.
func NewMySQLCredentialStore(db *gorm.DB) CredentialStore {
	return &mysqlCredentialStore{db: db}
}

// Create creates a new credential.
func (s *mysqlCredentialStore) Create(ctx context.Context, credential *model.Credential) error {
	return s.db.WithContext(ctx).Create(credential).Error
}

// Get retrieves a credential by ID.
func (s *mysqlCredentialStore) Get(ctx context.Context, id uint64) (*model.Credential, error) {
	var credential model.Credential
	err := s.db.WithContext(ctx).First(&credential, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &credential, nil
}

// GetByName retrieves a credential by space and name.
func (s *mysqlCredentialStore) GetByName(ctx context.Context, spaceID string, name string) (*model.Credential, error) {
	var credential model.Credential
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND name = ?", spaceID, name).
		First(&credential).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &credential, nil
}

// Update updates an existing credential.
func (s *mysqlCredentialStore) Update(ctx context.Context, credential *model.Credential) error {
	if credential == nil || credential.ID == 0 {
		return ErrCredentialNotFound
	}
	existing, err := s.Get(ctx, credential.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrCredentialNotFound
	}
	if existing.Type != credential.Type || existing.Provider != credential.Provider {
		return ErrCredentialImmutableField
	}
	// NOTE: Save 是全量覆盖更新字段，调用方需传入完整对象
	return s.db.WithContext(ctx).Save(credential).Error
}

// Delete soft-deletes a credential by ID.
func (s *mysqlCredentialStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Credential{}, id).Error
}

// List retrieves credentials with pagination and filtering.
func (s *mysqlCredentialStore) List(ctx context.Context, opts *ListOptions) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var credentials []*model.Credential
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Credential{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if opts.Keyword != "" {
		pattern := "%" + opts.Keyword + "%"
		query = query.Where("name LIKE ? OR display_name LIKE ? OR description LIKE ?", pattern, pattern, pattern)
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

	if err := query.Find(&credentials).Error; err != nil {
		return nil, 0, err
	}

	return credentials, total, nil
}

// ListBySpace lists credentials in a space.
func (s *mysqlCredentialStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListByType lists credentials by type.
func (s *mysqlCredentialStore) ListByType(
	ctx context.Context,
	spaceID string,
	credType string,
	opts *ListOptions,
) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	opts.Filters["type"] = credType
	return s.List(ctx, opts)
}

// ListActive lists active credentials.
func (s *mysqlCredentialStore) ListActive(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	opts.Filters["status"] = model.StatusActive
	return s.List(ctx, opts)
}

// ListExpiring lists credentials expiring before a certain time.
func (s *mysqlCredentialStore) ListExpiring(
	ctx context.Context,
	before time.Time,
	opts *ListOptions,
) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var credentials []*model.Credential
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("expires_at IS NOT NULL AND expires_at <= ?", before)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("expires_at ASC")

	if err := query.Find(&credentials).Error; err != nil {
		return nil, 0, err
	}

	return credentials, total, nil
}

// ListPendingRotation lists credentials pending rotation.
// spaceID is optional, pass "" to query all spaces.
func (s *mysqlCredentialStore) ListPendingRotation(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Credential, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var credentials []*model.Credential
	var total int64

	now := time.Now()
	query := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("rotation_enabled = ? AND next_rotation_at IS NOT NULL AND next_rotation_at <= ?", true, now)

	// Filter by space if specified
	if spaceID != "" {
		query = query.Where("space_id = ?", spaceID)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("next_rotation_at ASC")

	if err := query.Find(&credentials).Error; err != nil {
		return nil, 0, err
	}

	return credentials, total, nil
}

// UpdateStatus updates the status of a credential.
func (s *mysqlCredentialStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateData updates the encrypted data of a credential.
func (s *mysqlCredentialStore) UpdateData(
	ctx context.Context,
	id uint64,
	data, encryptionKeyID, algorithm string,
) error {
	return s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"data":              data,
			"encryption_key_id": encryptionKeyID,
			"algorithm":         algorithm,
		}).Error
}

// UpdateRotation updates rotation information.
func (s *mysqlCredentialStore) UpdateRotation(
	ctx context.Context,
	id uint64,
	lastRotatedAt time.Time,
	nextRotationAt *time.Time,
) error {
	return s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_rotated_at":  lastRotatedAt,
			"next_rotation_at": nextRotationAt,
		}).Error
}

// UpdateLastUsed updates the last used time and increments usage count.
func (s *mysqlCredentialStore) UpdateLastUsed(ctx context.Context, id uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_used_at": now,
			"usage_count":  gorm.Expr("usage_count + 1"),
		}).Error
}

// Exists checks if a credential exists by name in a space.
func (s *mysqlCredentialStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("space_id = ? AND name = ?", spaceID, name).
		Count(&count).Error
	return count > 0, err
}

// ExistsActiveByType checks if an active credential exists for the given space and type.
func (s *mysqlCredentialStore) ExistsActiveByType(
	ctx context.Context,
	spaceID string,
	credType string,
	excludeCredID uint64,
) (bool, error) {
	query := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("space_id = ? AND type = ? AND status = ?", spaceID, credType, model.StatusActive)
	if excludeCredID > 0 {
		query = query.Where("id != ?", excludeCredID)
	}
	var count int64
	err := query.Count(&count).Error
	return count > 0, err
}

// CountBySpace counts credentials in a space.
func (s *mysqlCredentialStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("space_id = ?", spaceID).
		Count(&count).Error
	return count, err
}

// CountByType counts credentials by type.
func (s *mysqlCredentialStore) CountByType(ctx context.Context, spaceID string, credType string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Credential{}).
		Where("space_id = ? AND type = ?", spaceID, credType).
		Count(&count).Error
	return count, err
}

// mysqlCredentialTypeStore implements CredentialTypeStore using MySQL.
type mysqlCredentialTypeStore struct {
	db *gorm.DB
}

// NewMySQLCredentialTypeStore creates a new MySQL-based credential type store.
func NewMySQLCredentialTypeStore(db *gorm.DB) CredentialTypeStore {
	return &mysqlCredentialTypeStore{db: db}
}

// Create creates a new credential type.
func (s *mysqlCredentialTypeStore) Create(ctx context.Context, credType *model.CredentialType) error {
	return s.db.WithContext(ctx).Create(credType).Error
}

// Get retrieves a credential type by ID.
func (s *mysqlCredentialTypeStore) Get(ctx context.Context, id uint64) (*model.CredentialType, error) {
	var credType model.CredentialType
	err := s.db.WithContext(ctx).First(&credType, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &credType, nil
}

// GetByCode retrieves a credential type by code.
func (s *mysqlCredentialTypeStore) GetByCode(ctx context.Context, code string) (*model.CredentialType, error) {
	var credType model.CredentialType
	err := s.db.WithContext(ctx).Where("code = ?", code).First(&credType).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &credType, nil
}

// Update updates an existing credential type.
func (s *mysqlCredentialTypeStore) Update(ctx context.Context, credType *model.CredentialType) error {
	if credType == nil || credType.ID == 0 {
		return ErrCredentialTypeNotFound
	}
	existing, err := s.Get(ctx, credType.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrCredentialTypeNotFound
	}
	if existing.Code != credType.Code || existing.Provider != credType.Provider {
		return ErrCredentialTypeImmutableField
	}
	// NOTE: Save 是全量覆盖更新字段，调用方需传入完整对象
	return s.db.WithContext(ctx).Save(credType).Error
}

// Delete soft-deletes a credential type by ID.
func (s *mysqlCredentialTypeStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.CredentialType{}, id).Error
}

// List retrieves all credential types.
func (s *mysqlCredentialTypeStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.CredentialType, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 100}
	}

	var types []*model.CredentialType
	var total int64

	query := s.db.WithContext(ctx).Model(&model.CredentialType{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("name ASC")

	if err := query.Find(&types).Error; err != nil {
		return nil, 0, err
	}

	return types, total, nil
}

// ListByProvider lists credential types by provider.
func (s *mysqlCredentialTypeStore) ListByProvider(
	ctx context.Context,
	provider string,
) ([]*model.CredentialType, error) {
	var types []*model.CredentialType
	err := s.db.WithContext(ctx).
		Where("provider = ?", provider).
		Order("name ASC").
		Find(&types).Error
	return types, err
}

// Exists checks if a credential type exists by code.
func (s *mysqlCredentialTypeStore) Exists(ctx context.Context, code string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.CredentialType{}).
		Where("code = ?", code).
		Count(&count).Error
	return count > 0, err
}

// mysqlCredentialUsageLogStore implements CredentialUsageLogStore using MySQL.
type mysqlCredentialUsageLogStore struct {
	db *gorm.DB
}

// NewMySQLCredentialUsageLogStore creates a new MySQL-based credential usage log store.
func NewMySQLCredentialUsageLogStore(db *gorm.DB) CredentialUsageLogStore {
	return &mysqlCredentialUsageLogStore{db: db}
}

// Create creates a new usage log.
func (s *mysqlCredentialUsageLogStore) Create(ctx context.Context, log *model.CredentialUsageLog) error {
	return s.db.WithContext(ctx).Create(log).Error
}

// Get retrieves a usage log by ID.
func (s *mysqlCredentialUsageLogStore) Get(ctx context.Context, id uint64) (*model.CredentialUsageLog, error) {
	var log model.CredentialUsageLog
	err := s.db.WithContext(ctx).First(&log, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

// List retrieves usage logs with pagination and filtering.
func (s *mysqlCredentialUsageLogStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var logs []*model.CredentialUsageLog
	var total int64

	query := s.db.WithContext(ctx).Model(&model.CredentialUsageLog{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// ListByCredential lists usage logs for a credential.
func (s *mysqlCredentialUsageLogStore) ListByCredential(
	ctx context.Context,
	credentialID uint64,
	opts *ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["credential_id"] = credentialID
	return s.List(ctx, opts)
}

// ListByUser lists usage logs by user.
func (s *mysqlCredentialUsageLogStore) ListByUser(
	ctx context.Context,
	userID string,
	opts *ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["user_id"] = userID
	return s.List(ctx, opts)
}

// CountByCredential counts usage logs for a credential.
func (s *mysqlCredentialUsageLogStore) CountByCredential(ctx context.Context, credentialID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.CredentialUsageLog{}).
		Where("credential_id = ?", credentialID).
		Count(&count).Error
	return count, err
}

// CountByResult counts usage logs by result.
func (s *mysqlCredentialUsageLogStore) CountByResult(
	ctx context.Context,
	credentialID uint64,
	result string,
) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.CredentialUsageLog{}).
		Where("credential_id = ? AND result = ?", credentialID, result).
		Count(&count).Error
	return count, err
}

// DeleteOlderThan deletes usage logs older than the specified time.
func (s *mysqlCredentialUsageLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	result := s.db.WithContext(ctx).
		Where("created_at < ?", before).
		Delete(&model.CredentialUsageLog{})
	return result.RowsAffected, result.Error
}
