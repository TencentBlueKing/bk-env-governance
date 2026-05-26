// Package model defines database models for the application.
package model

// DependencyValidationResult 依赖校验结果记录
type DependencyValidationResult struct {
	BaseModel

	// ValidationID is the unique identifier
	ValidationID string `gorm:"size:64;uniqueIndex;not null" json:"validation_id"`
	// SpaceID is the space ID
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// EnvironmentID is the environment ID (optional)
	EnvironmentID *uint64 `gorm:"index" json:"environment_id,omitempty"`

	// ValidationType indicates the type of validation
	ValidationType string `gorm:"size:32;not null" json:"validation_type"` // create, update, delete, full
	// TargetComponentID is the target component ID (for single component validation)
	TargetComponentID string `gorm:"size:64" json:"target_component_id,omitempty"`

	// Result is the validation result
	Result string `gorm:"size:32;not null" json:"result"` // passed, failed

	// Errors stores validation errors (JSON array)
	Errors JSON `gorm:"type:json" json:"errors,omitempty"`
	// GraphSnapshot stores the dependency graph snapshot (JSON)
	GraphSnapshot JSON `gorm:"type:json" json:"graph_snapshot,omitempty"`
	// TopologyOrder stores the topology sort result (JSON array)
	TopologyOrder StringSlice `gorm:"type:json" json:"topology_order,omitempty"`

	// CreatedBy is the user who triggered the validation
	CreatedBy string `gorm:"size:64" json:"created_by"`
}

// TableName returns the table name for DependencyValidationResult.
func (DependencyValidationResult) TableName() string {
	return "dependency_validation_results"
}

// IsPassed returns true if the validation passed.
func (d *DependencyValidationResult) IsPassed() bool {
	return d.Result == "passed"
}

// DependencyValidationError represents a validation error entry.
type DependencyValidationError struct {
	Code        string   `json:"code"`                   // Error code
	Message     string   `json:"message"`                // Error message
	CyclePath   []string `json:"cycle_path,omitempty"`   // Cycle path (for circular dependency)
	MissingDeps []string `json:"missing_deps,omitempty"` // Missing dependencies (for required dependency not found)
}

// Validation type constants
const (
	ValidationTypeCreate = "create"
	ValidationTypeUpdate = "update"
	ValidationTypeDelete = "delete"
	ValidationTypeFull   = "full"
)

// Validation result constants
const (
	ValidationResultPassed = "passed"
	ValidationResultFailed = "failed"
)
