// Package variable provides storage interfaces and implementations for variable service.
package variable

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

// VariableStore defines the interface for variable storage operations.
type VariableStore interface {
	// Create creates a new variable.
	Create(ctx context.Context, variable *model.Variable) error

	// Get retrieves a variable by ID.
	Get(ctx context.Context, id uint64) (*model.Variable, error)

	// GetByKey retrieves a variable by scope and key.
	GetByKey(ctx context.Context, spaceID string, scope, scopeID, key string) (*model.Variable, error)

	// Update updates an existing variable.
	Update(ctx context.Context, variable *model.Variable) error

	// Delete soft-deletes a variable by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves variables with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Variable, int64, error)

	// ListBySpace lists variables in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Variable, int64, error)

	// ListByScope lists variables by scope.
	ListByScope(
		ctx context.Context,
		spaceID string,
		scope, scopeID string,
		opts *ListOptions,
	) ([]*model.Variable, int64, error)

	// ListSpaceVariables lists space-level variables.
	ListSpaceVariables(ctx context.Context, spaceID string) ([]*model.Variable, error)

	// ListEnvironmentVariables lists environment-level variables.
	ListEnvironmentVariables(ctx context.Context, spaceID string, envID string) ([]*model.Variable, error)

	// ListComponentVariables lists component-level variables.
	ListComponentVariables(ctx context.Context, spaceID string, componentID string) ([]*model.Variable, error)

	// UpdateValue updates the value of a variable.
	UpdateValue(ctx context.Context, id uint64, value string, updatedBy string) error

	// IncrementVersion increments the version of a variable.
	IncrementVersion(ctx context.Context, id uint64) error

	// Exists checks if a variable exists by key in scope.
	Exists(ctx context.Context, spaceID string, scope, scopeID, key string) (bool, error)

	// BatchCreate creates multiple variables.
	BatchCreate(ctx context.Context, variables []*model.Variable) error

	// BatchDelete deletes multiple variables by IDs.
	BatchDelete(ctx context.Context, ids []uint64) error

	// CountBySpace counts variables in a space.
	CountBySpace(ctx context.Context, spaceID string) (int64, error)

	// CountByScope counts variables in a scope.
	CountByScope(ctx context.Context, spaceID string, scope, scopeID string) (int64, error)
}

// VariableHistoryStore defines the interface for variable history storage operations.
type VariableHistoryStore interface {
	// Create creates a new history record.
	Create(ctx context.Context, history *model.VariableHistory) error

	// Get retrieves a history record by ID.
	Get(ctx context.Context, id uint64) (*model.VariableHistory, error)

	// ListByVariable lists history records for a variable.
	ListByVariable(ctx context.Context, variableID uint64, opts *ListOptions) ([]*model.VariableHistory, int64, error)

	// GetVersion retrieves a specific version of a variable.
	GetVersion(ctx context.Context, variableID uint64, version int) (*model.VariableHistory, error)

	// GetLatest retrieves the latest history record for a variable.
	GetLatest(ctx context.Context, variableID uint64) (*model.VariableHistory, error)

	// DeleteByVariable deletes all history for a variable.
	DeleteByVariable(ctx context.Context, variableID uint64) error

	// CountByVariable counts history records for a variable.
	CountByVariable(ctx context.Context, variableID uint64) (int64, error)
}
