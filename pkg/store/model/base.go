// Package model defines database models for the application.
package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
)

// BaseModel contains common fields for all models.
type BaseModel struct {
	ID        uint64         `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// AuditFields contains audit-related fields.
type AuditFields struct {
	CreatedBy string `gorm:"size:64;index" json:"created_by"`
	UpdatedBy string `gorm:"size:64" json:"updated_by"`
}

// JSON is a custom type for storing JSON data in MySQL.
type JSON json.RawMessage

// Value implements the driver.Valuer interface.
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return json.RawMessage(j).MarshalJSON()
}

// Scan implements the sql.Scanner interface.
func (j *JSON) Scan(value interface{}) error {
	if value == nil {
		*j = JSON(nil)
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("invalid type for JSON")
	}
	result := json.RawMessage{}
	if err := json.Unmarshal(bytes, &result); err != nil {
		return err
	}
	*j = JSON(result)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return []byte(j), nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (j *JSON) UnmarshalJSON(data []byte) error {
	if j == nil {
		return errors.New("JSON: UnmarshalJSON on nil pointer")
	}
	*j = JSON(append([]byte(*j)[0:0], data...))
	return nil
}

// StringSlice is a custom type for storing string arrays in MySQL as JSON.
type StringSlice []string

// Value implements the driver.Valuer interface.
func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

// Scan implements the sql.Scanner interface.
func (s *StringSlice) Scan(value interface{}) error {
	if value == nil {
		*s = nil
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("invalid type for StringSlice")
	}
	return json.Unmarshal(bytes, s)
}

// StringMap is a custom type for storing map[string]string in MySQL as JSON.
type StringMap map[string]string

// Value implements the driver.Valuer interface.
func (m StringMap) Value() (driver.Value, error) {
	if m == nil {
		return nil, nil
	}
	return json.Marshal(m)
}

// Scan implements the sql.Scanner interface.
func (m *StringMap) Scan(value interface{}) error {
	if value == nil {
		*m = nil
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("invalid type for StringMap")
	}
	return json.Unmarshal(bytes, m)
}

// Status constants for various models.
const (
	// Common status values
	StatusActive   = "active"
	StatusDisabled = "disabled"
	StatusDeleted  = "deleted"

	// Environment status values
	StatusUndeployed = "undeployed"  // 未部署（首次创建后）
	StatusDeploying  = "deploying"   // 部署中
	StatusRunning    = "running"     // 运行中
	StatusOutOfSync  = "out_of_sync" // 未同步（有待部署变更）
	StatusStopping   = "stopping"    // 停止中
	StatusStopped    = "stopped"     // 未运行（已停止）
	StatusFailed     = "failed"      // 失败
	StatusArchived   = "archived"    // 已归档

	// Template status values
	StatusDraft         = "draft"
	StatusPublished     = "published"
	StatusDeprecated    = "deprecated"
	StatusPendingReview = "pending_review"
	StatusRejected      = "rejected"

	// Health status values
	HealthStatusHealthy   = "healthy"
	HealthStatusUnhealthy = "unhealthy"
	HealthStatusUnknown   = "unknown"
)

// Approval status constants.
const (
	ApprovalStatusPending  = "pending"
	ApprovalStatusApproved = "approved"
	ApprovalStatusRejected = "rejected"
	ApprovalStatusExpired  = "expired"
)

// Scope type constants.
const (
	ScopeTypeSpace       = "space"
	ScopeTypeEnvironment = "environment"
	ScopeTypeComponent   = "component"
)

// Variable type constants.
const (
	VariableTypePlain     = "plain"
	VariableTypeSecret    = "secret"
	VariableTypeFile      = "file"
	VariableTypeJSON      = "json"
	VariableTypeReference = "reference"
)

// Component category constants.
const (
	CategoryInfrastructure = "infrastructure"
	CategoryMiddleware     = "middleware"
	CategoryConfig         = "config"
	CategoryAccess         = "access"
	CategoryObservability  = "observability"
	CategoryApplication    = "application"
)

// Component instance type constants.
const (
	InstanceTypeManaged  = "managed"
	InstanceTypeImported = "imported"
	InstanceTypeDerived  = "derived"
	// InstanceTypeReference 环境引用实例：绑定同空间的空间级公共组件，共享其云资源，只管理本实例声明的策略
	InstanceTypeReference = "reference"
)

// Component status constants.
const (
	ComponentStatusDegraded      = "degraded"
	ComponentStatusDeleting      = "deleting" // delete 进行中（含 afterDelete hook 链等待 row_cleanup）
	StatusDeletedWithHookFailure = "deleted_with_hook_failure"
)
