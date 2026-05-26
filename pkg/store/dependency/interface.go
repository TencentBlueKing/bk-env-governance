// Package dependency provides storage interfaces and implementations for dependency service.
// Note: Dependency relationships are primarily stored as JSON in ComponentInstance.Dependencies.
// This package provides interfaces for dependency graph cache and validation results.
package dependency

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

// DependencyValidationResult represents a dependency validation result record.
type DependencyValidationResult struct {
	model.BaseModel

	// ValidationID is the unique identifier
	ValidationID string `gorm:"size:64;uniqueIndex;not null" json:"validation_id"`
	// SpaceID is the space ID
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// EnvironmentID is the environment ID
	EnvironmentID uint64 `gorm:"index;not null" json:"environment_id"`

	// ValidationType indicates the type of validation
	ValidationType string `gorm:"size:32;not null" json:"validation_type"` // create, update, delete, full
	// TargetComponentID is the target component (if applicable)
	TargetComponentID string `gorm:"size:64" json:"target_component_id,omitempty"`

	// Result is the validation result
	Result string `gorm:"size:32;not null" json:"result"` // passed, failed
	// Errors is a JSON array of error details
	Errors model.JSON `gorm:"type:json" json:"errors,omitempty"`

	// GraphSnapshot stores the dependency graph at validation time
	GraphSnapshot model.JSON `gorm:"type:json" json:"graph_snapshot,omitempty"`
	// TopologyOrder stores the topological sort result
	TopologyOrder model.StringSlice `gorm:"type:json" json:"topology_order,omitempty"`

	// CreatedBy is the user who triggered the validation
	CreatedBy string `gorm:"size:64" json:"created_by"`
}

// TableName returns the table name for DependencyValidationResult.
func (DependencyValidationResult) TableName() string {
	return "dependency_validation_results"
}

// DependencyValidationResultStore defines the interface for dependency validation result storage.
type DependencyValidationResultStore interface {
	// Create creates a new validation result.
	Create(ctx context.Context, result *DependencyValidationResult) error

	// Get retrieves a validation result by ID.
	Get(ctx context.Context, id uint64) (*DependencyValidationResult, error)

	// GetByValidationID retrieves a validation result by validation ID.
	GetByValidationID(ctx context.Context, validationID string) (*DependencyValidationResult, error)

	// List retrieves validation results with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*DependencyValidationResult, int64, error)

	// ListByEnvironment lists validation results for an environment.
	ListByEnvironment(ctx context.Context, envID uint64, opts *ListOptions) ([]*DependencyValidationResult, int64, error)

	// GetLatestByEnvironment gets the latest validation result for an environment.
	GetLatestByEnvironment(ctx context.Context, envID uint64) (*DependencyValidationResult, error)

	// Delete deletes a validation result.
	Delete(ctx context.Context, id uint64) error

	// DeleteByEnvironment deletes all validation results for an environment.
	DeleteByEnvironment(ctx context.Context, envID uint64) error

	// CountByEnvironment counts validation results for an environment.
	CountByEnvironment(ctx context.Context, envID uint64) (int64, error)
}

// DependencyNode represents a node in the dependency graph.
type DependencyNode struct {
	ComponentID   string   `json:"component_id"`
	ComponentName string   `json:"component_name"`
	Dependencies  []string `json:"dependencies"` // IDs of components this depends on
	Dependents    []string `json:"dependents"`   // IDs of components that depend on this
	Depth         int      `json:"depth"`        // Depth in the graph
}

// DependencyEdge represents an edge in the dependency graph.
type DependencyEdge struct {
	FromComponentID string                    `json:"from_component_id"`
	ToComponentID   string                    `json:"to_component_id"`
	Mappings        []model.DependencyMapping `json:"mappings,omitempty"`
	IsRequired      bool                      `json:"is_required"`
}

// DependencyGraph represents a complete dependency graph.
type DependencyGraph struct {
	EnvironmentID string            `json:"environment_id"`
	Nodes         []*DependencyNode `json:"nodes"`
	Edges         []*DependencyEdge `json:"edges"`
	TopologyOrder []string          `json:"topology_order"`
	MaxDepth      int               `json:"max_depth"`
}
