package model

import "time"

const (
	// HookEventBeforeCreate runs before a component is created.
	HookEventBeforeCreate = "beforeCreate"
	// HookEventAfterCreate runs after a component is created.
	HookEventAfterCreate = "afterCreate"
	// HookEventBeforeUpdate runs before a component is updated.
	HookEventBeforeUpdate = "beforeUpdate"
	// HookEventAfterUpdate runs after a component is updated.
	HookEventAfterUpdate = "afterUpdate"
	// HookEventBeforeDelete runs before a component is deleted.
	HookEventBeforeDelete = "beforeDelete"
	// HookEventAfterDelete runs after a component is deleted.
	HookEventAfterDelete = "afterDelete"
)

const (
	// HookStatusPending indicates the hook has not started yet.
	HookStatusPending = "pending"
	// HookStatusRunning indicates the hook is currently executing.
	HookStatusRunning = "running"
	// HookStatusExecuted indicates the hook completed successfully.
	HookStatusExecuted = "executed"
	// HookStatusFailed indicates the hook execution failed.
	HookStatusFailed = "failed"
	// HookStatusSkipped indicates the hook was skipped.
	HookStatusSkipped = "skipped"
)

// ComponentHook is stored inside ComponentInstance.InputConfig/DesiredConfig hooks.
type ComponentHook struct {
	Name            string         `json:"name"`
	HookEvent       string         `json:"hookEvent"`
	OrderIndex      int            `json:"orderIndex"`
	TemplateRef     string         `json:"templateRef"`
	TemplateVersion string         `json:"templateVersion,omitempty"`
	DisplayName     string         `json:"displayName,omitempty"`
	InputConfig     map[string]any `json:"inputConfig,omitempty"`
	Required        bool           `json:"required,omitempty"`
	TimeoutSeconds  int            `json:"timeoutSeconds,omitempty"`
	RetryCount      int            `json:"retryCount,omitempty"`
}

// HookTemplate describes an available lifecycle hook template.
type HookTemplate struct {
	Name                string         `json:"name" yaml:"name"`
	DisplayName         string         `json:"display_name" yaml:"display_name"`
	InputSchema         map[string]any `json:"input_schema" yaml:"input_schema"`
	DefaultBindings     map[string]any `json:"default_bindings,omitempty" yaml:"default_bindings"`
	AllowUserEditFields []string       `json:"allow_user_edit_fields,omitempty" yaml:"allow_user_edit_fields"`
	SupportedEvents     []string       `json:"supported_events" yaml:"supported_events"`
	Implementation      string         `json:"implementation" yaml:"implementation"`
	ComponentType       string         `json:"component_type,omitempty" yaml:"component_type"`
	Version             string         `json:"version,omitempty" yaml:"version"`
}

// HookExecutionLog records one lifecycle hook execution attempt.
type HookExecutionLog struct {
	BaseModel
	AuditFields

	ComponentID   string  `gorm:"size:64;index;not null" json:"component_id"`
	ComponentName string  `gorm:"size:128" json:"component_name"`
	ComponentType string  `gorm:"size:64;index" json:"component_type"`
	EnvironmentID *uint64 `gorm:"index" json:"environment_id,omitempty"`
	HookName      string  `gorm:"column:hook_name;size:64;index;not null" json:"hook_name"`
	TaskID        string  `gorm:"size:64;index" json:"task_id"`
	StepKey       string  `gorm:"size:128;index" json:"step_key"`
	HookEvent     string  `gorm:"size:32;index;not null" json:"hook_event"`
	TemplateRef   string  `gorm:"size:128;not null" json:"template_ref"`

	Status        string     `gorm:"size:32;not null;index" json:"status"`
	StatusMessage string     `gorm:"type:text" json:"status_message,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	EndedAt       *time.Time `json:"ended_at,omitempty"`

	InputSnapshot JSON `gorm:"type:json" json:"input_snapshot,omitempty"`
	OutputValues  JSON `gorm:"type:json" json:"output_values,omitempty"`
}

// TableName returns the database table name for hook execution logs.
func (HookExecutionLog) TableName() string {
	return "hook_execution_logs"
}
