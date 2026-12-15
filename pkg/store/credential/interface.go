// Package credential provides storage interfaces and implementations for credential service.
package credential

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions contains options for list queries.
type ListOptions struct {
	Page     int
	PageSize int
	// Filters 对指定列做等值匹配（column = value）。
	Filters map[string]interface{}
	// Keyword 对 name/display_name/description 做模糊匹配（LIKE %keyword%）；空值表示不启用关键字搜索。
	Keyword string
	OrderBy string
}

// GetOffset calculates the offset for pagination.
func (o *ListOptions) GetOffset() int {
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.PageSize <= 0 {
		o.PageSize = 20
	}
	return (o.Page - 1) * o.PageSize
}

// CredentialStore defines the interface for credential storage operations.
type CredentialStore interface {
	// Create creates a new credential.
	Create(ctx context.Context, credential *model.Credential) error

	// Get retrieves a credential by ID.
	Get(ctx context.Context, id uint64) (*model.Credential, error)

	// GetByName retrieves a credential by space and name.
	GetByName(ctx context.Context, spaceID string, name string) (*model.Credential, error)

	// Update updates an existing credential.
	// NOTE: 全量覆盖更新字段，调用方需传入完整对象
	Update(ctx context.Context, credential *model.Credential) error

	// Delete soft-deletes a credential by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves credentials with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Credential, int64, error)

	// ListBySpace lists credentials in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Credential, int64, error)

	// ListByType lists credentials by type.
	ListByType(ctx context.Context, spaceID string, credType string, opts *ListOptions) ([]*model.Credential, int64, error)

	// ListActive lists active credentials.
	ListActive(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Credential, int64, error)

	// ListExpiring lists credentials expiring before a certain time.
	ListExpiring(ctx context.Context, before time.Time, opts *ListOptions) ([]*model.Credential, int64, error)

	// ListPendingRotation lists credentials pending rotation.
	// spaceID is optional, pass "" to query all spaces.
	ListPendingRotation(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Credential, int64, error)

	// UpdateStatus updates the status of a credential.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateData updates the encrypted data of a credential.
	UpdateData(ctx context.Context, id uint64, data, encryptionKeyID, algorithm string) error

	// UpdateRotation updates rotation information.
	UpdateRotation(ctx context.Context, id uint64, lastRotatedAt time.Time, nextRotationAt *time.Time) error

	// UpdateLastUsed updates the last used time and increments usage count.
	UpdateLastUsed(ctx context.Context, id uint64) error

	// Exists checks if a credential exists by name in a space.
	Exists(ctx context.Context, spaceID string, name string) (bool, error)

	// ExistsActiveByType checks if an active credential exists for the given space and type.
	// excludeCredID > 0 时排除该凭证；0 表示不排除。
	ExistsActiveByType(
		ctx context.Context,
		spaceID string,
		credType string,
		excludeCredID uint64,
	) (bool, error)

	// CountBySpace counts credentials in a space.
	CountBySpace(ctx context.Context, spaceID string) (int64, error)

	// CountByType counts credentials by type.
	CountByType(ctx context.Context, spaceID string, credType string) (int64, error)
}

// CredentialTypeStore defines the interface for credential type storage operations.
type CredentialTypeStore interface {
	// Create creates a new credential type.
	Create(ctx context.Context, credType *model.CredentialType) error

	// Get retrieves a credential type by ID.
	Get(ctx context.Context, id uint64) (*model.CredentialType, error)

	// GetByCode retrieves a credential type by code.
	GetByCode(ctx context.Context, code string) (*model.CredentialType, error)

	// Update updates an existing credential type.
	// NOTE: 全量覆盖更新字段，调用方需传入完整对象
	Update(ctx context.Context, credType *model.CredentialType) error

	// Delete soft-deletes a credential type by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves all credential types.
	List(ctx context.Context, opts *ListOptions) ([]*model.CredentialType, int64, error)

	// ListByProvider lists credential types by provider.
	ListByProvider(ctx context.Context, provider string) ([]*model.CredentialType, error)

	// Exists checks if a credential type exists by code.
	Exists(ctx context.Context, code string) (bool, error)
}

// CredentialUsageLogStore defines the interface for credential usage log storage operations.
type CredentialUsageLogStore interface {
	// Create creates a new usage log.
	Create(ctx context.Context, log *model.CredentialUsageLog) error

	// Get retrieves a usage log by ID.
	Get(ctx context.Context, id uint64) (*model.CredentialUsageLog, error)

	// List retrieves usage logs with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.CredentialUsageLog, int64, error)

	// ListByCredential lists usage logs for a credential.
	ListByCredential(
		ctx context.Context,
		credentialID uint64,
		opts *ListOptions,
	) ([]*model.CredentialUsageLog, int64, error)

	// ListByUser lists usage logs by user.
	ListByUser(ctx context.Context, userID string, opts *ListOptions) ([]*model.CredentialUsageLog, int64, error)

	// CountByCredential counts usage logs for a credential.
	CountByCredential(ctx context.Context, credentialID uint64) (int64, error)

	// CountByResult counts usage logs by result.
	CountByResult(ctx context.Context, credentialID uint64, result string) (int64, error)

	// DeleteOlderThan deletes usage logs older than the specified time.
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
}
