// Package model defines database models for the application.
package model

import "time"

// AuditOperator 操作者信息
type AuditOperator struct {
	UserID      string `gorm:"size:64;index" json:"user_id"`
	Username    string `gorm:"size:128" json:"username"`
	DisplayName string `gorm:"size:256" json:"display_name,omitempty"`
	IPAddress   string `gorm:"size:64" json:"ip_address,omitempty"`
	UserAgent   string `gorm:"size:512" json:"user_agent,omitempty"`
}

// AuditLog represents an audit log entry.
type AuditLog struct {
	BaseModel

	// RequestID is the unique request identifier
	RequestID string `gorm:"size:64;uniqueIndex;not null" json:"request_id"`
	// SpaceID is the space ID for filtering
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// TraceID is the distributed tracing ID
	TraceID string `gorm:"size:64;index" json:"trace_id,omitempty"`

	// Category classifies the audit log
	Category string `gorm:"size:64;index;not null" json:"category"` // space, environment, component, task, member, etc.
	// Action is the operation performed
	Action string `gorm:"size:64;index;not null" json:"action"` // create, update, delete, deploy, etc.

	// Resource information
	ResourceType string `gorm:"size:64;index" json:"resource_type"`
	ResourceID   string `gorm:"size:64;index" json:"resource_id"`
	ResourceName string `gorm:"size:256" json:"resource_name"`

	// Operator stores operator information
	Operator AuditOperator `gorm:"embedded;embeddedPrefix:operator_" json:"operator"`

	// Result information
	Result       string `gorm:"size:32;index" json:"result"` // success, failed, denied
	ErrorCode    string `gorm:"size:64" json:"error_code,omitempty"`
	ErrorMessage string `gorm:"type:text" json:"error_message,omitempty"`

	// State tracking
	BeforeState JSON `gorm:"type:json" json:"before_state,omitempty"`
	AfterState  JSON `gorm:"type:json" json:"after_state,omitempty"`
	// ChangedFields lists the fields that were changed
	ChangedFields StringSlice `gorm:"type:json" json:"changed_fields,omitempty"`
	// Diff contains detailed field-level diff information (JSON array of DiffItem)
	Diff JSON `gorm:"type:json" json:"diff,omitempty"`

	// Request and response
	RequestParams   JSON `gorm:"type:json" json:"request_params,omitempty"`
	ResponseSummary JSON `gorm:"type:json" json:"response_summary,omitempty"`

	// Performance
	DurationMS int64 `gorm:"default:0" json:"duration_ms"`

	// Security
	IsSensitive bool `gorm:"default:false" json:"is_sensitive"`

	// Metadata stores additional information
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`

	// Labels for filtering
	Labels StringMap `gorm:"type:json" json:"labels,omitempty"`
}

// TableName returns the table name for AuditLog.
func (AuditLog) TableName() string {
	return "audit_logs"
}

// AlertCondition 告警条件
type AlertCondition struct {
	Categories    StringSlice `gorm:"type:json" json:"category,omitempty"`
	Actions       StringSlice `gorm:"type:json" json:"action,omitempty"`
	ResourceTypes StringSlice `gorm:"type:json" json:"resource_type,omitempty"`
	Results       StringSlice `gorm:"type:json" json:"result,omitempty"`
	Threshold     int         `gorm:"default:1" json:"threshold"`
	TimeWindow    int         `gorm:"default:300" json:"time_window"` // seconds
}

// AlertNotification 告警通知配置
type AlertNotification struct {
	Channels   StringSlice `gorm:"type:json" json:"channels,omitempty"` // email, sms, webhook
	Recipients StringSlice `gorm:"type:json" json:"recipients,omitempty"`
	Template   string      `gorm:"size:64" json:"template,omitempty"`
}

// AlertRule represents an alert rule definition.
type AlertRule struct {
	BaseModel
	AuditFields

	// Name is the rule name
	Name string `gorm:"size:128;uniqueIndex;not null" json:"name"`
	// Description describes the rule
	Description string `gorm:"type:text" json:"description,omitempty"`
	// SpaceID is the space ID (empty for global rules)
	SpaceID string `gorm:"size:64;index" json:"space_id"`

	// Status indicates if the rule is active
	Status string `gorm:"size:32;default:'active'" json:"status"` // active, disabled
	// Priority indicates the alert priority
	Priority string `gorm:"size:32;default:'medium'" json:"priority"` // low, medium, high, critical

	// Condition stores alert trigger conditions
	Condition AlertCondition `gorm:"embedded;embeddedPrefix:condition_" json:"condition"`

	// Notification stores notification configuration
	Notification AlertNotification `gorm:"embedded;embeddedPrefix:notification_" json:"notification"`

	// Cooldown prevents alert spam (seconds)
	Cooldown int `gorm:"default:300" json:"cooldown"`

	// Last triggered time
	LastTriggeredAt *time.Time `json:"last_triggered_at,omitempty"`
}

// TableName returns the table name for AlertRule.
func (AlertRule) TableName() string {
	return "alert_rules"
}

// IsActive returns true if the rule is active.
func (r *AlertRule) IsActive() bool {
	return r.Status == StatusActive
}

// Alert represents an alert instance.
type Alert struct {
	BaseModel

	// AlertID is the unique identifier
	AlertID string `gorm:"size:64;uniqueIndex;not null" json:"alert_id"`
	// RuleID is the triggering rule ID
	RuleID uint64 `gorm:"index;not null" json:"rule_id"`
	// RuleName is the rule name (denormalized)
	RuleName string `gorm:"size:128" json:"rule_name"`
	// SpaceID is the space ID
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`

	// Priority inherited from rule
	Priority string `gorm:"size:32" json:"priority"`
	// Status is the alert state
	Status string `gorm:"size:32;default:'triggered';index" json:"status"` // triggered, acknowledged, resolved

	// Triggered logs (JSON array of log IDs)
	TriggeredLogIDs StringSlice `gorm:"type:json" json:"triggered_log_ids,omitempty"`
	// Summary of the alert
	Summary string `gorm:"type:text" json:"summary,omitempty"`
	// Details contains additional alert information
	Details JSON `gorm:"type:json" json:"details,omitempty"`

	// Notification tracking
	NotifiedAt *time.Time `json:"notified_at,omitempty"`

	// Acknowledgment
	AcknowledgedBy string     `gorm:"size:64" json:"acknowledged_by,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`

	// Resolution
	ResolvedBy     string     `gorm:"size:64" json:"resolved_by,omitempty"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	ResolutionNote string     `gorm:"type:text" json:"resolution_note,omitempty"`
}

// TableName returns the table name for Alert.
func (Alert) TableName() string {
	return "alerts"
}

// IsResolved returns true if the alert is resolved.
func (a *Alert) IsResolved() bool {
	return a.Status == "resolved"
}

// DiffItem represents a field-level diff entry.
type DiffItem struct {
	Field    string `json:"field"`     // Field path (e.g., "config.cpu")
	OldValue string `json:"old_value"` // Original value
	NewValue string `json:"new_value"` // New value
}
