// Package model defines database models for the application.
package model

import (
	"encoding/json"
	"time"
)

const (
	metadataKeyRetryControl    = "retry_control"
	metadataKeyCreateCommitted = "create_committed"
)

// ComponentTemplate represents a component template definition.
type ComponentTemplate struct {
	BaseModel
	AuditFields

	// TemplateID is the business ID (globally unique)
	TemplateID string `gorm:"size:64;uniqueIndex;not null" json:"template_id"`
	// SpaceID is the space business ID (same as Space.SpaceID, e.g. space-{uuid})
	SpaceID string `gorm:"size:64;index" json:"space_id"`
	// Name is the template name
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the template
	Description string `gorm:"type:text" json:"description"`
	// Version is the template version
	Version string `gorm:"size:32;not null" json:"version"`

	// Category classifies the component type.
	// infrastructure, middleware, config, access, observability, application
	Category string `gorm:"size:64;index" json:"category"`
	// Provider identifies the component provider (system/DBM/Tencent)
	Provider string `gorm:"size:64;index" json:"provider"`
	// ComponentType identifies the type of component (e.g., mysql, redis)
	ComponentType string `gorm:"size:64;index" json:"component_type"`
	// Icon is the URL to the component icon
	Icon string `gorm:"size:512" json:"icon,omitempty"`

	// Schema definitions
	InputSchema  JSON `gorm:"type:json" json:"input_schema,omitempty"`
	OutputSchema JSON `gorm:"type:json" json:"output_schema,omitempty"`
	// Lifecycle defines the component lifecycle operations
	Lifecycle JSON `gorm:"type:json" json:"lifecycle,omitempty"`

	// Status indicates if the template is usable
	Status string `gorm:"size:32;default:'draft'" json:"status"` // draft, published, deprecated
	// Enabled indicates if the template is enabled
	Enabled bool `gorm:"default:true" json:"enabled"`

	// Tags for categorization
	Tags StringSlice `gorm:"type:json" json:"tags,omitempty"`
	// Metadata stores additional information
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`

	// Derivation capability configuration
	AllowDerivation          bool `gorm:"default:false" json:"allow_derivation"` // Whether to allow derivation
	DerivationSchema         JSON `gorm:"type:json" json:"derivation_schema,omitempty"`
	DerivationOutputMappings JSON `gorm:"type:json" json:"derivation_output_mappings,omitempty"`
	DerivationLifecycle      JSON `gorm:"type:json" json:"derivation_lifecycle,omitempty"`

	// ComponentTypeDependencies defines which component types this template can depend on
	// Deprecated: 类型约束已移除，该字段保留仅用于向后兼容，不再参与业务逻辑
	ComponentTypeDependencies StringSlice `gorm:"type:json" json:"component_type_dependencies,omitempty"`

	// InstanceTypes defines lifecycle actions per instance type (managed/imported/derived)
	InstanceTypes JSON `gorm:"type:json" json:"instance_types,omitempty"`
}

// TableName returns the table name for ComponentTemplate.
func (ComponentTemplate) TableName() string {
	return "component_templates"
}

// IsPublished returns true if the template is published and enabled.
func (t *ComponentTemplate) IsPublished() bool {
	return t.Status == StatusPublished && t.Enabled
}

// PendingChangeType constants define the types of pending changes.
const (
	// PendingChangeTypeConfigUpdate indicates the component config has been updated (not yet deployed).
	PendingChangeTypeConfigUpdate = "config_update"
	// PendingChangeTypeAdd indicates a new component to be added (not yet deployed).
	PendingChangeTypeAdd = "add"
	// PendingChangeTypeRemove indicates a component to be removed (not yet deployed).
	PendingChangeTypeRemove = "remove"
)

// ComponentInstance represents a deployed component instance.
type ComponentInstance struct {
	BaseModel
	AuditFields

	// ComponentID is the business ID (globally unique)
	ComponentID string `gorm:"size:64;uniqueIndex;not null" json:"component_id"`
	// SpaceID is the space business ID (same as Space.SpaceID, e.g. space-{uuid})
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// EnvironmentID is the ID of the environment (null for shared components)
	EnvironmentID *uint64 `gorm:"index" json:"environment_id,omitempty"`

	// Template reference
	TemplateID      string `gorm:"size:64;index" json:"template_id"`
	TemplateVersion string `gorm:"size:32" json:"template_version"`

	// Name is the instance name
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the component
	Description string `gorm:"type:text" json:"description,omitempty"`

	// InstanceType indicates how the instance was created
	InstanceType string `gorm:"size:32;default:'managed'" json:"instance_type"` // managed, imported, derived
	// Category is inherited from template
	Category string `gorm:"size:64;index" json:"category"`
	// Provider is inherited from template (system/DBM/Tencent)
	Provider string `gorm:"size:64;index" json:"provider"`
	// ComponentType is inherited from template (e.g., mysql, redis)
	ComponentType string `gorm:"size:64;index" json:"component_type"`

	// Configuration - Dual-state storage for draft support
	InputConfig   JSON `gorm:"type:json" json:"input_config,omitempty"`   // 已部署配置（当前生效）
	DesiredConfig JSON `gorm:"type:json" json:"desired_config,omitempty"` // 期望配置（待部署草稿）
	OutputValues  JSON `gorm:"type:json" json:"output_values,omitempty"`

	// Pending change tracking
	HasPendingChanges bool `gorm:"default:false;index:idx_env_pending;index:idx_space_pending" json:"has_pending_changes"`
	// config_update/add/remove
	PendingChangeType string `gorm:"size:32" json:"pending_change_type,omitempty"`
	// LastEditedAt is the last edit time.
	LastEditedAt *time.Time `json:"last_edited_at,omitempty"`
	// LastEditedBy is the last editor.
	LastEditedBy string `gorm:"size:64" json:"last_edited_by,omitempty"`

	// Status tracking
	// creating, running, updating, stopped, failed, deleting, degraded
	Status string `gorm:"size:32;default:'creating';index" json:"status"`
	// StatusMessage records the latest status description.
	StatusMessage string `gorm:"type:text" json:"status_message,omitempty"`
	HealthStatus  string `gorm:"size:32;default:'unknown'" json:"health_status"` // healthy, unhealthy, unknown
	HealthMessage string `gorm:"type:text" json:"health_message,omitempty"`

	// Health check tracking
	LastHealthCheckAt *time.Time `json:"last_health_check_at,omitempty"`

	// ExternalInfo stores additional resource information (e.g., resource_id, provider, region, endpoint)
	ExternalInfo JSON `gorm:"type:json" json:"external_info,omitempty"`

	// Dependencies (JSON array of ComponentDependency)
	Dependencies JSON `gorm:"type:json" json:"dependencies,omitempty"`
	// SharedRefs stores environment IDs that reference this shared component
	SharedRefs StringSlice `gorm:"type:json" json:"shared_refs,omitempty"`

	// Derivation fields (for derived instances)
	Derivation       JSON `gorm:"type:json" json:"derivation,omitempty"` // DerivationInfo for instance_type=derived
	DerivedInstances JSON `gorm:"type:json" json:"derived_instances,omitempty"`

	// Metadata stores additional information
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`
}

// TableName returns the table name for ComponentInstance.
func (ComponentInstance) TableName() string {
	return "component_instances"
}

// IsHealthy returns true if the component is healthy.
func (c *ComponentInstance) IsHealthy() bool {
	return c.HealthStatus == HealthStatusHealthy
}

// IsRunning returns true if the component is running.
func (c *ComponentInstance) IsRunning() bool {
	return c.Status == StatusRunning
}

// IsShared returns true if the component is a shared component.
func (c *ComponentInstance) IsShared() bool {
	return c.EnvironmentID == nil
}

// ComponentDependency represents a dependency between components.
// This is stored as JSON in ComponentInstance.Dependencies
type ComponentDependency struct {
	ComponentID  string              `json:"component_id"`
	ComponentRef string              `json:"component_ref"`
	IsRequired   bool                `json:"is_required"`
	Mappings     []DependencyMapping `json:"mappings,omitempty"`
}

// DependencyMapping defines how output is mapped to input.
type DependencyMapping struct {
	TargetField      string `json:"target_field"`
	SourceExpression string `json:"source_expression"`
	DefaultValue     string `json:"default_value,omitempty"`
}

// DerivationInfo contains information about a derived instance.
// This is stored as JSON in ComponentInstance.Derivation
type DerivationInfo struct {
	SourceComponentID string     `json:"source_component_id"` // Source shared component ID
	Config            JSON       `json:"config,omitempty"`    // Derivation config (isolation parameters)
	DerivedAt         *time.Time `json:"derived_at,omitempty"`
}

// DerivedInstanceRef references a derived instance.
// This is stored as JSON array in ComponentInstance.DerivedInstances
type DerivedInstanceRef struct {
	ComponentID      string     `json:"component_id"`                // Derived instance component ID
	EnvironmentID    string     `json:"environment_id"`              // Derived instance environment ID
	DerivationConfig JSON       `json:"derivation_config,omitempty"` // Derivation config
	DerivedAt        *time.Time `json:"derived_at,omitempty"`
}

// DerivationLifecycle defines the lifecycle actions for derivation.
type DerivationLifecycle struct {
	Derive   *ActionDefinition `json:"derive,omitempty"`   // Action to execute when creating derived instance
	Underive *ActionDefinition `json:"underive,omitempty"` // Action to execute when deleting derived instance
}

// ActionDefinition defines an action configuration.
type ActionDefinition struct {
	Action         string `json:"action"`
	Config         JSON   `json:"config,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	RetryCount     int    `json:"retry_count,omitempty"`
}

// IsDerived returns true if the component is a derived instance.
func (c *ComponentInstance) IsDerived() bool {
	return c.InstanceType == InstanceTypeDerived
}

// IsPendingAdd returns true if the component is pending to be added.
func (c *ComponentInstance) IsPendingAdd() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeAdd
}

// IsPendingRemove returns true if the component is pending to be removed.
func (c *ComponentInstance) IsPendingRemove() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeRemove
}

// IsPendingConfigUpdate returns true if the component has pending config updates.
func (c *ComponentInstance) IsPendingConfigUpdate() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeConfigUpdate
}

// ClearPendingChanges clears all pending change fields.
func (c *ComponentInstance) ClearPendingChanges() {
	c.HasPendingChanges = false
	c.PendingChangeType = ""
	c.DesiredConfig = JSON(nil)
	c.LastEditedAt = nil
	c.LastEditedBy = ""
}

// GetEffectiveConfig returns the effective configuration for display.
// If there's a pending change, returns DesiredConfig; otherwise returns InputConfig.
func (c *ComponentInstance) GetEffectiveConfig() JSON {
	if c.HasPendingChanges && len(c.DesiredConfig) > 0 {
		return c.DesiredConfig
	}
	return c.InputConfig
}

// GetCreateCommitted reports whether task 层已成功发出 create 请求。
func (c *ComponentInstance) GetCreateCommitted() bool {
	if len(c.Metadata) == 0 {
		return false
	}

	var metadata map[string]any
	if err := json.Unmarshal(c.Metadata, &metadata); err != nil {
		return false
	}

	retryControl, ok := metadata[metadataKeyRetryControl].(map[string]any)
	if !ok {
		return false
	}

	committed, ok := retryControl[metadataKeyCreateCommitted].(bool)
	if !ok {
		return false
	}

	return committed
}

// SetCreateCommitted updates metadata.retry_control.create_committed.
// retry_control 命名空间仅允许 task 层写入。
func (c *ComponentInstance) SetCreateCommitted(v bool) {
	metadata := make(map[string]any)
	if len(c.Metadata) > 0 {
		_ = json.Unmarshal(c.Metadata, &metadata)
	}

	retryControl, _ := metadata[metadataKeyRetryControl].(map[string]any)
	if retryControl == nil {
		retryControl = make(map[string]any)
	}
	retryControl[metadataKeyCreateCommitted] = v
	metadata[metadataKeyRetryControl] = retryControl

	bytes, err := json.Marshal(metadata)
	if err != nil {
		return
	}
	c.Metadata = JSON(bytes)
}
