// Package component provides storage interfaces and implementations for component service.
package component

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

// ComponentTemplateStore defines the interface for component template storage operations.
type ComponentTemplateStore interface {
	// Create creates a new template.
	Create(ctx context.Context, template *model.ComponentTemplate) error

	// Get retrieves a template by ID.
	Get(ctx context.Context, id uint64) (*model.ComponentTemplate, error)

	// GetByTemplateID retrieves a template by business ID.
	GetByTemplateID(ctx context.Context, templateID string) (*model.ComponentTemplate, error)

	// ListByTemplateIDs retrieves templates by a list of business template IDs in a single
	// batch query. Missing IDs are silently absent from the result.
	ListByTemplateIDs(ctx context.Context, templateIDs []string) ([]*model.ComponentTemplate, error)

	// Update updates an existing template.
	Update(ctx context.Context, template *model.ComponentTemplate) error

	// Delete soft-deletes a template by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves templates with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)

	// ListBySpace lists templates in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)

	// ListByCategory lists templates by category.
	ListByCategory(ctx context.Context, category string, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)

	// ListByProvider lists templates by provider.
	ListByProvider(ctx context.Context, provider string, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)

	// ListPublished lists published templates.
	ListPublished(ctx context.Context, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)

	// UpdateStatus updates the status of a template.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// Exists checks if a template exists by template ID.
	Exists(ctx context.Context, templateID string) (bool, error)

	// ListByComponentType lists templates by component type.
	ListByComponentType(
		ctx context.Context,
		componentType string,
		opts *ListOptions,
	) ([]*model.ComponentTemplate, int64, error)

	// GetByProviderAndComponentType retrieves a template by provider and component type.
	// Used for idempotent plugin registration.
	GetByProviderAndComponentType(ctx context.Context, provider, componentType string) (*model.ComponentTemplate, error)

	// ListTemplateCandidates returns all templates in one exact scope matching provider and name.
	// It deliberately retains disabled, draft, deprecated, and duplicate rows for business-layer validation.
	ListTemplateCandidates(ctx context.Context, spaceID, provider, name string) ([]*model.ComponentTemplate, error)

	// ListDerivable lists templates that allow derivation.
	ListDerivable(ctx context.Context, opts *ListOptions) ([]*model.ComponentTemplate, int64, error)
}

// ComponentInstanceStore defines the interface for component instance storage operations.
type ComponentInstanceStore interface {
	// Create creates a new instance.
	Create(ctx context.Context, instance *model.ComponentInstance) error

	// Get retrieves an instance by ID.
	Get(ctx context.Context, id uint64) (*model.ComponentInstance, error)

	// GetByComponentID retrieves an instance by business ID.
	GetByComponentID(ctx context.Context, componentID string) (*model.ComponentInstance, error)

	// Update updates an existing instance.
	Update(ctx context.Context, instance *model.ComponentInstance) error

	// Delete soft-deletes an instance by ID.
	Delete(ctx context.Context, id uint64) error

	// RestoreDeleted restores the exact row removed by Delete for compensation.
	RestoreDeleted(ctx context.Context, instance *model.ComponentInstance) error

	// List retrieves instances with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.ComponentInstance, int64, error)

	// ListBySpace lists instances in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.ComponentInstance, int64, error)

	// ListByEnvironment lists instances in an environment.
	ListByEnvironment(ctx context.Context, envID uint64, opts *ListOptions) ([]*model.ComponentInstance, int64, error)

	// ListSpaceScoped lists space-scoped instances (environment_id IS NULL) in a space.
	ListSpaceScoped(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.ComponentInstance, int64, error)

	// ListByComponentIDs retrieves instances by a list of business component IDs in a single
	// batch query (e.g. used to check readiness of multiple space-scoped dependency targets).
	ListByComponentIDs(ctx context.Context, componentIDs []string) ([]*model.ComponentInstance, error)

	// UpdateStatus updates the status of an instance.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateHealthStatus updates the health status of an instance.
	UpdateHealthStatus(ctx context.Context, id uint64, healthStatus, healthMessage string) error

	// UpdateOutputValues updates the output values of an instance.
	UpdateOutputValues(ctx context.Context, id uint64, outputValues model.JSON) error

	// UpdateMetadata updates only the metadata column of an instance.
	UpdateMetadata(ctx context.Context, id uint64, metadata model.JSON) error

	// UpdateDependencies updates the dependencies of an instance.
	UpdateDependencies(ctx context.Context, id uint64, dependencies model.JSON) error

	// AddSharedRef adds an environment reference to a shared instance.
	AddSharedRef(ctx context.Context, id uint64, envID uint64) error

	// RemoveSharedRef removes an environment reference from a shared instance.
	RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error

	// Exists checks if an instance exists by component ID.
	Exists(ctx context.Context, componentID string) (bool, error)

	// ExistsSpaceScopedName reports whether a space-scoped instance (environment_id IS NULL)
	// already uses the given name in the space (case-insensitive).
	ExistsSpaceScopedName(ctx context.Context, spaceID, name string) (bool, error)

	// CountBySpace counts instances in a space.
	CountBySpace(ctx context.Context, spaceID string) (int64, error)

	// CountByEnvironment counts instances in an environment.
	CountByEnvironment(ctx context.Context, envID uint64) (int64, error)

	// CountByTemplate counts instances using a template.
	CountByTemplate(ctx context.Context, templateID string) (int64, error)

	// ListByStatus lists instances by status.
	ListByStatus(ctx context.Context, status string, opts *ListOptions) ([]*model.ComponentInstance, int64, error)

	// ListByHealthStatus lists instances by health status.
	ListByHealthStatus(
		ctx context.Context,
		healthStatus string,
		opts *ListOptions,
	) ([]*model.ComponentInstance, int64, error)

	// BatchUpdateStatus updates status for multiple instances.
	BatchUpdateStatus(ctx context.Context, ids []uint64, status string) error

	// ==================== Derivation Methods ====================

	// ListDerivedInstances lists instances derived from a source component.
	ListDerivedInstances(
		ctx context.Context,
		sourceComponentID string,
		opts *ListOptions,
	) ([]*model.ComponentInstance, int64, error)

	// ListDerivableComponents lists shared components that allow derivation.
	ListDerivableComponents(
		ctx context.Context,
		spaceID string,
		opts *ListOptions,
	) ([]*model.ComponentInstance, int64, error)

	// UpdateDerivation updates the derivation info of a derived instance.
	UpdateDerivation(ctx context.Context, id uint64, derivation model.JSON) error

	// AddDerivedInstance adds a derived instance reference to a shared component.
	AddDerivedInstance(ctx context.Context, id uint64, derivedRef model.JSON) error

	// RemoveDerivedInstance removes a derived instance reference from a shared component.
	RemoveDerivedInstance(ctx context.Context, id uint64, derivedComponentID string) error

	// CountDerivedInstances counts instances derived from a source component.
	CountDerivedInstances(ctx context.Context, sourceComponentID string) (int64, error)

	// ==================== ComponentRef Methods ====================

	// GetByComponentRef retrieves an instance by environment ID and component ref.
	GetByComponentRef(ctx context.Context, envID uint64, componentRef string) (*model.ComponentInstance, error)

	// ListComponentRefsByEnvironment returns all component refs in an environment.
	ListComponentRefsByEnvironment(ctx context.Context, envID uint64) ([]string, error)

	// UpdateExternalInfo updates the external info of an instance.
	UpdateExternalInfo(ctx context.Context, id uint64, externalInfo model.JSON) error

	// ==================== Config Draft Methods ====================

	// ListPendingChangesByEnvironment lists instances with pending changes in an environment.
	ListPendingChangesByEnvironment(ctx context.Context, envID uint64) ([]*model.ComponentInstance, error)

	// ListPendingChangesBySpace lists instances with pending changes in a space.
	ListPendingChangesBySpace(ctx context.Context, spaceID string) ([]*model.ComponentInstance, error)

	// CountPendingChangesByEnvironment counts instances with pending changes in an environment.
	CountPendingChangesByEnvironment(ctx context.Context, envID uint64) (int64, error)

	// ClearPendingChanges clears pending change status for specified instances.
	// If componentIDs is empty, clears all pending changes in the environment.
	ClearPendingChanges(ctx context.Context, envID uint64, componentIDs []string) error

	// MarkForRemoval marks a component instance for removal (pending delete).
	MarkForRemoval(ctx context.Context, id uint64, editedBy string) error

	// UpdateDesiredConfig updates the desired config and pending change status.
	UpdateDesiredConfig(ctx context.Context, id uint64, desiredConfig model.JSON, changeType, editedBy string) error

	// DeletePendingAddComponents deletes components that are pending add (not yet deployed).
	DeletePendingAddComponents(ctx context.Context, envID uint64, componentIDs []string) error
}

// ComponentUpdateTransactionStore extends an instance store with one update transaction.
// The callback receives a store bound to the same transaction handle used for row locks.
type ComponentUpdateTransactionStore interface {
	ComponentInstanceStore
	WithUpdateTransaction(
		ctx context.Context,
		lockIDs []uint64,
		callback func(ComponentInstanceStore) error,
	) error
}
