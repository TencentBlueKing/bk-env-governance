// Package environment provides storage interfaces and implementations for environment service.
package environment

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions contains options for list queries.
type ListOptions struct {
	Page     int
	PageSize int
	Filters  map[string]interface{}
	OrderBy  string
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

// EnvironmentStore defines the interface for environment storage operations.
type EnvironmentStore interface {
	// Create creates a new environment.
	Create(ctx context.Context, env *model.Environment) error

	// Get retrieves an environment by ID.
	Get(ctx context.Context, id uint64) (*model.Environment, error)

	// GetByEnvironmentID retrieves an environment by business ID.
	GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error)

	// GetBySpaceAndName retrieves an environment by space ID (business ID) and name.
	GetBySpaceAndName(ctx context.Context, spaceID string, name string) (*model.Environment, error)

	// Update updates an existing environment.
	Update(ctx context.Context, env *model.Environment) error

	// Delete soft-deletes an environment by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves environments with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Environment, int64, error)

	// ListBySpace lists all environments in a space (by business ID).
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Environment, int64, error)

	// UpdateStatus updates the status of an environment.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateDeployInfo updates deployment information.
	UpdateDeployInfo(ctx context.Context, id uint64) error

	// UpdateComponentCount updates the component count.
	UpdateComponentCount(ctx context.Context, id uint64, delta int) error

	// Exists checks if an environment exists by name within a space (by business ID).
	Exists(ctx context.Context, spaceID string, name string) (bool, error)

	// ExistsByEnvID checks if an environment exists by business ID.
	ExistsByEnvID(ctx context.Context, envID string) (bool, error)

	// CountBySpace counts environments in a space (by business ID).
	CountBySpace(ctx context.Context, spaceID string) (int64, error)

	// CountByTemplate counts environments using a template.
	CountByTemplate(ctx context.Context, templateID string) (int64, error)

	// ListByStatus lists environments by status.
	ListByStatus(ctx context.Context, status string, opts *ListOptions) ([]*model.Environment, int64, error)

	// UpdateStatistics updates the component statistics.
	UpdateStatistics(ctx context.Context, id uint64, total, running, failed, healthScore int) error

	// UpdateDeployedBy updates the last deployed by user.
	UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error
}

// EnvironmentTemplateStore defines the interface for environment template storage operations.
type EnvironmentTemplateStore interface {
	// Create creates a new template.
	Create(ctx context.Context, template *model.EnvironmentTemplate) error

	// Get retrieves a template by ID.
	Get(ctx context.Context, id uint64) (*model.EnvironmentTemplate, error)

	// GetByTemplateID retrieves a template by business ID.
	GetByTemplateID(ctx context.Context, templateID string) (*model.EnvironmentTemplate, error)

	// Update updates an existing template.
	Update(ctx context.Context, template *model.EnvironmentTemplate) error

	// Delete soft-deletes a template by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves templates with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.EnvironmentTemplate, int64, error)

	// ListBySpace lists templates in a space (by business ID).
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.EnvironmentTemplate, int64, error)

	// ListPublished lists published templates.
	ListPublished(ctx context.Context, opts *ListOptions) ([]*model.EnvironmentTemplate, int64, error)

	// UpdateStatus updates the status of a template.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// IncrementUsageCount increments the usage count.
	IncrementUsageCount(ctx context.Context, id uint64) error

	// Exists checks if a template exists by template ID.
	Exists(ctx context.Context, templateID string) (bool, error)
}
