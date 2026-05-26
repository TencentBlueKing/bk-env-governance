// Package model defines database models for the application.
package model

import "time"

// VariableValidation 变量校验规则
type VariableValidation struct {
	Required  bool        `gorm:"default:false" json:"required"`
	Pattern   string      `gorm:"size:512" json:"pattern,omitempty"`
	MinLength int         `gorm:"default:0" json:"min_length"`
	MaxLength int         `gorm:"default:0" json:"max_length"`
	Enum      StringSlice `gorm:"type:json" json:"enum,omitempty"`
}

// Variable represents a variable entity.
type Variable struct {
	BaseModel
	AuditFields

	// SpaceID is the space ID
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`

	// Scope information
	Scope   string `gorm:"size:32;index;not null" json:"scope"` // space, environment, component
	ScopeID string `gorm:"size:64;index" json:"scope_id"`       // environment_id or component_id

	// Key is the variable name (unique within scope)
	Key string `gorm:"size:256;index;not null" json:"key"`
	// Value is the variable value
	Value string `gorm:"type:text" json:"value"`
	// Type indicates the value type
	Type string `gorm:"size:32;default:'plain'" json:"type"` // plain, secret, file, json, reference

	// IsEncrypted indicates if the value is encrypted
	IsEncrypted bool `gorm:"default:false" json:"is_encrypted"`
	// EncryptionKeyID is the ID of the encryption key used
	EncryptionKeyID string `gorm:"size:64" json:"encryption_key_id,omitempty"`

	// Description describes the variable
	Description string `gorm:"type:text" json:"description,omitempty"`
	// DefaultValue is the default value if not set
	DefaultValue string `gorm:"type:text" json:"default_value,omitempty"`

	// Validation stores validation rules
	Validation VariableValidation `gorm:"embedded;embeddedPrefix:validation_" json:"validation"`

	// Version for optimistic locking
	Version int `gorm:"default:1" json:"version"`

	// Labels for filtering
	Labels StringMap `gorm:"type:json" json:"labels,omitempty"`
}

// TableName returns the table name for Variable.
func (Variable) TableName() string {
	return "variables"
}

// IsSecret returns true if the variable is a secret.
func (v *Variable) IsSecret() bool {
	return v.Type == VariableTypeSecret || v.IsEncrypted
}

// VariableHistory represents a variable change history record.
type VariableHistory struct {
	BaseModel

	// VariableID is the variable ID
	VariableID uint64 `gorm:"index;not null" json:"variable_id"`
	// SpaceID for filtering
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`

	// Version at the time of change
	Version int `gorm:"not null" json:"version"`

	// Snapshot of the variable
	Key         string `gorm:"size:256" json:"key"`
	Value       string `gorm:"type:text" json:"value"`
	Type        string `gorm:"size:32" json:"type"`
	IsEncrypted bool   `gorm:"default:false" json:"is_encrypted"`

	// Change information
	ChangeType   string    `gorm:"size:32;not null" json:"change_type"` // create, update, delete
	ChangedBy    string    `gorm:"size:64;index" json:"changed_by"`
	ChangedAt    time.Time `gorm:"not null" json:"changed_at"`
	ChangeReason string    `gorm:"type:text" json:"change_reason,omitempty"`
}

// TableName returns the table name for VariableHistory.
func (VariableHistory) TableName() string {
	return "variable_histories"
}
