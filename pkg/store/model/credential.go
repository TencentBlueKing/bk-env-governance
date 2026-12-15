// Package model defines database models for the application.
package model

import "time"

// Built-in credential type codes (credential_types.code).
const (
	CredTypeGeneric = "generic"
	CredTypeRainbow = "rainbow"
)

// CredentialScope 凭证使用范围
type CredentialScope struct {
	Type           string      `gorm:"size:32;default:'space'" json:"type"` // space, environment
	EnvironmentIDs StringSlice `gorm:"type:json" json:"environment_ids,omitempty"`
}

// CredentialRotation 凭证轮转配置
type CredentialRotation struct {
	Enabled          bool       `gorm:"default:false" json:"enabled"`
	IntervalDays     int        `gorm:"default:0" json:"interval_days"`
	LastRotatedAt    *time.Time `json:"last_rotated_at,omitempty"`
	NextRotationAt   *time.Time `gorm:"index" json:"next_rotation_at,omitempty"`
	NotifyBeforeDays int        `gorm:"default:7" json:"notify_before_days"`
}

// CredentialData 凭证加密数据
type CredentialData struct {
	Encrypted       string `gorm:"type:text" json:"encrypted,omitempty"` // Encrypted JSON
	EncryptionKeyID string `gorm:"size:64" json:"encryption_key_id,omitempty"`
	Algorithm       string `gorm:"size:32" json:"algorithm,omitempty"`
	Nonce           string `gorm:"size:64" json:"nonce,omitempty"` // Encryption nonce (for AES-GCM etc.)
}

// Credential represents a credential entity.
type Credential struct {
	BaseModel
	AuditFields

	// SpaceID is the space ID
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`

	// Name is the credential name (unique within space)
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the credential
	Description string `gorm:"type:text" json:"description,omitempty"`

	// Type is the credential type code; logically references credential_types.code (CredentialType.Code).
	// Immutable after creation (enforced in CredentialStore.Update).
	Type string `gorm:"size:64;index;not null" json:"type"`
	// Provider is denormalized from credential_types.provider at create time for list/filter; not user-supplied.
	// Immutable after creation (enforced in CredentialStore.Update).
	Provider string `gorm:"size:64;index" json:"provider,omitempty"`

	// Status indicates if the credential is usable
	Status string `gorm:"size:32;default:'active';index" json:"status"` // active, disabled, expired

	// Data stores encrypted credential data
	Data CredentialData `gorm:"embedded;embeddedPrefix:data_" json:"data"`

	// Scope defines where the credential can be used
	Scope CredentialScope `gorm:"embedded;embeddedPrefix:scope_" json:"scope"`

	// Rotation stores rotation configuration
	Rotation CredentialRotation `gorm:"embedded;embeddedPrefix:rotation_" json:"rotation"`

	// Expiration
	ExpiresAt *time.Time `gorm:"index" json:"expires_at,omitempty"`

	// Usage tracking
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	UsageCount int        `gorm:"default:0" json:"usage_count"`

	// Labels for filtering
	Labels StringMap `gorm:"type:json" json:"labels,omitempty"`
}

// TableName returns the table name for Credential.
func (Credential) TableName() string {
	return "credentials"
}

// IsActive returns true if the credential is active.
func (c *Credential) IsActive() bool {
	return c.Status == StatusActive
}

// IsExpired returns true if the credential has expired.
func (c *Credential) IsExpired() bool {
	if c.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*c.ExpiresAt)
}

// NeedsRotation returns true if the credential needs rotation.
func (c *Credential) NeedsRotation() bool {
	if !c.Rotation.Enabled || c.Rotation.NextRotationAt == nil {
		return false
	}
	return time.Now().After(*c.Rotation.NextRotationAt)
}

// CredentialType represents a credential type definition.
type CredentialType struct {
	BaseModel

	// Code is the unique type identifier; referenced by credentials.type (Credential.Type).
	// Immutable after creation (enforced in CredentialTypeStore.Update).
	Code string `gorm:"size:64;uniqueIndex;not null" json:"code"`
	// Name is the display name
	Name string `gorm:"size:128;not null" json:"name"`
	// Description describes the credential type
	Description string `gorm:"type:text" json:"description,omitempty"`
	// Provider is the cloud vendor / platform tag; copied to credentials.provider when a credential is created.
	// Immutable after creation (enforced in CredentialTypeStore.Update).
	Provider string `gorm:"size:64;index" json:"provider,omitempty"`

	// Schema defines the credential fields (JSON Schema)
	Schema JSON `gorm:"type:json" json:"schema,omitempty"`
	// Icon is the URL to the type icon
	Icon string `gorm:"size:512" json:"icon,omitempty"`
	// IsSystem indicates if this is a built-in type
	IsSystem bool `gorm:"default:false" json:"is_system"`
}

// TableName returns the table name for CredentialType.
func (CredentialType) TableName() string {
	return "credential_types"
}

// CredentialUsageLog represents a credential usage log entry.
type CredentialUsageLog struct {
	BaseModel

	// CredentialID is the credential ID
	CredentialID uint64 `gorm:"index;not null" json:"credential_id"`
	// SpaceID for filtering
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`

	// User information
	UserID string `gorm:"size:64;index" json:"user_id"`

	// Action performed
	Action string `gorm:"size:32;not null" json:"action"` // read, inject, verify

	// Resource information
	ResourceType string `gorm:"size:64" json:"resource_type,omitempty"`
	ResourceID   string `gorm:"size:64" json:"resource_id,omitempty"`

	// Result information
	Result       string `gorm:"size:32;index" json:"result"` // success, denied, failed
	ErrorMessage string `gorm:"type:text" json:"error_message,omitempty"`

	// Request information
	IPAddress string `gorm:"size:64" json:"ip_address,omitempty"`
	UserAgent string `gorm:"size:512" json:"user_agent,omitempty"`
}

// TableName returns the table name for CredentialUsageLog.
func (CredentialUsageLog) TableName() string {
	return "credential_usage_logs"
}
