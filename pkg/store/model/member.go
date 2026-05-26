// Package model defines database models for the application.
package model

import "time"

// MemberScope 成员权限范围
type MemberScope struct {
	Type           string      `gorm:"size:32;default:'space'" json:"type"`
	EnvironmentIDs StringSlice `gorm:"type:json" json:"environment_ids,omitempty"`
}

// Member represents a member in a space.
type Member struct {
	BaseModel
	AuditFields

	// SpaceID is the ID of the space this member belongs to
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// UserID is the unique identifier of the user
	UserID string `gorm:"size:64;index;not null" json:"user_id"`
	// UserName is the username
	UserName string `gorm:"size:128" json:"user_name"`
	// UserEmail is the user's email address
	UserEmail string `gorm:"size:256" json:"user_email"`
	// RoleCode is the role assigned to this member
	RoleCode string `gorm:"size:64;index;not null" json:"role_code"`

	// Scope defines the permission scope
	Scope MemberScope `gorm:"embedded;embeddedPrefix:scope_" json:"scope"`

	// Status indicates if the member is active or inactive
	Status string `gorm:"size:32;default:'active'" json:"status"`
	// InvitedBy is the user who invited this member
	InvitedBy string `gorm:"size:64" json:"invited_by"`
	// JoinedAt is when the member joined
	JoinedAt time.Time `gorm:"autoCreateTime" json:"joined_at"`
	// ExpiresAt is when the membership expires (optional)
	ExpiresAt *time.Time `gorm:"index" json:"expires_at,omitempty"`
}

// TableName returns the table name for Member.
func (Member) TableName() string {
	return "members"
}

// IsActive returns true if the member is active.
func (m *Member) IsActive() bool {
	return m.Status == StatusActive
}

// IsExpired returns true if the membership has expired.
func (m *Member) IsExpired() bool {
	if m.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*m.ExpiresAt)
}

// HasEnvironmentAccess checks if the member has access to a specific environment.
func (m *Member) HasEnvironmentAccess(envID string) bool {
	if m.Scope.Type == ScopeTypeSpace {
		return true // Space-level access grants access to all environments
	}
	if m.Scope.Type == ScopeTypeEnvironment && len(m.Scope.EnvironmentIDs) == 0 {
		return true // Empty list means all environments in the space
	}
	for _, id := range m.Scope.EnvironmentIDs {
		if id == envID {
			return true
		}
	}
	return false
}

// Role represents a role definition.
type Role struct {
	BaseModel

	// Code is the unique identifier for the role
	Code string `gorm:"size:64;uniqueIndex;not null" json:"code"`
	// Name is the display name of the role
	Name string `gorm:"size:128;not null" json:"name"`
	// Description describes the role
	Description string `gorm:"type:text" json:"description"`
	// ScopeType indicates the scope level (space or environment)
	ScopeType string `gorm:"size:32;default:'space'" json:"scope_type"`
	// Permissions is a list of permission codes
	Permissions StringSlice `gorm:"type:json" json:"permissions"`
	// IsSystem indicates if this is a built-in role
	IsSystem bool `gorm:"default:false" json:"is_system"`
}

// TableName returns the table name for Role.
func (Role) TableName() string {
	return "roles"
}

// HasPermission checks if the role has a specific permission.
func (r *Role) HasPermission(permission string) bool {
	for _, p := range r.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}
