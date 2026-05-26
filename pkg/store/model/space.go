// Package model defines database models for the application.
package model

// SpaceQuota 空间配额配置
type SpaceQuota struct {
	MaxEnvironments int `gorm:"default:10" json:"max_environments"`
	MaxComponents   int `gorm:"default:100" json:"max_components"`
	MaxMembers      int `gorm:"default:50" json:"max_members"`
}

// SpaceStatistics 空间统计信息
type SpaceStatistics struct {
	EnvironmentCount int `gorm:"default:0" json:"environment_count"`
	ComponentCount   int `gorm:"default:0" json:"component_count"`
	MemberCount      int `gorm:"default:0" json:"member_count"`
}

// Space represents a space entity in the system.
// A space is the top-level resource container for multi-tenancy.
type Space struct {
	BaseModel
	AuditFields

	// SpaceID is the business ID (globally unique, format: space-{uuid})
	SpaceID string `gorm:"size:64;uniqueIndex;not null" json:"space_id"`
	// Name is the unique identifier for the space (e.g., "my-project")
	Name string `gorm:"size:128;uniqueIndex;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description provides details about the space
	Description string `gorm:"type:text" json:"description"`
	// Status indicates if the space is active or disabled
	Status string `gorm:"size:32;default:'active';index" json:"status"`
	// Owner is the user ID of the space owner
	Owner string `gorm:"size:64;index" json:"owner"`
	// BkBizID is the Blueking CMDB business ID (optional, application-level uniqueness when set)
	BkBizID *int `gorm:"index:idx_bk_biz_id" json:"bk_biz_id,omitempty"`

	// Quota stores resource quota configuration
	Quota SpaceQuota `gorm:"embedded;embeddedPrefix:quota_" json:"quota"`

	// Statistics stores space statistics (can be computed or cached)
	Statistics SpaceStatistics `gorm:"embedded;embeddedPrefix:stats_" json:"statistics"`

	// Labels stores additional metadata as JSON
	Labels StringMap `gorm:"type:json" json:"labels,omitempty"`
}

// TableName returns the table name for Space.
func (Space) TableName() string {
	return "spaces"
}

// IsActive returns true if the space is active.
func (s *Space) IsActive() bool {
	return s.Status == StatusActive
}

// CanCreateEnvironment checks if the space can create more environments.
func (s *Space) CanCreateEnvironment() bool {
	return s.Statistics.EnvironmentCount < s.Quota.MaxEnvironments
}

// CanCreateComponent checks if the space can create more components.
func (s *Space) CanCreateComponent() bool {
	return s.Statistics.ComponentCount < s.Quota.MaxComponents
}

// CanAddMember checks if the space can add more members.
func (s *Space) CanAddMember() bool {
	return s.Statistics.MemberCount < s.Quota.MaxMembers
}
