package model

import "time"

const (
	// IAMRoleCodeAdmin 空间分级管理员角色。
	IAMRoleCodeAdmin = "admin"
)

// IAMGradeManager 空间在权限中心的分级管理员。一个空间一行。
type IAMGradeManager struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updated_at"`
	AuditFields

	SpaceID        string `gorm:"size:64;not null;uniqueIndex" json:"space_id"`
	GradeManagerID int    `gorm:"not null" json:"grade_manager_id"`
}

// TableName 返回分级管理员表名。
func (IAMGradeManager) TableName() string {
	return "iam_grade_managers"
}

// IAMRole 权限中心用户组对应的角色。同一空间可有多条，权限由 role_code 决定。
type IAMRole struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updated_at"`
	AuditFields

	Name        string `gorm:"size:128;not null" json:"name"`
	UserGroupID int    `gorm:"not null;uniqueIndex" json:"user_group_id"`

	RoleCode    string `gorm:"size:32;not null;uniqueIndex:uk_iam_role_space_code" json:"role_code"`
	Description string `gorm:"size:256" json:"description"`

	SpaceID string `gorm:"size:64;not null;uniqueIndex:uk_iam_role_space_code" json:"space_id"`

	IsGradeManager bool `gorm:"not null" json:"is_grade_manager"`
}

// TableName 返回 IAM 角色表名。
func (IAMRole) TableName() string {
	return "iam_roles"
}
