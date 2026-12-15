// Package audit provides storage interfaces and implementations for audit service.
package audit

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions contains options for list queries.
type ListOptions struct {
	Page     int
	PageSize int
	Filters  map[string]interface{}
	OrderBy  string
}

// GetOffset calculates the offset for pagination.
func (o *ListOptions) GetOffset() int {
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.PageSize <= 0 {
		o.PageSize = 20
	}
	return (o.Page - 1) * o.PageSize
}

// RowAuthzMode selects how audit log rows are filtered for the current user.
type RowAuthzMode int

const (
	// RowAuthzModeNone — full access within space (e.g. space_admin); no extra SQL predicate.
	RowAuthzModeNone RowAuthzMode = iota
	// RowAuthzModeSpaceNonAdmin — space-scoped non-admin: rows with environment_id label OR operator_user_id = user.
	RowAuthzModeSpaceNonAdmin
	// RowAuthzModeEnvironment — environment-scoped: environment_id IN envIDs OR operator_user_id = user.
	RowAuthzModeEnvironment
)

// RowAuthzFilter is applied to audit log reads in addition to business filters (always scoped by space_id when used).
type RowAuthzFilter struct {
	Mode   RowAuthzMode
	UserID string
	EnvIDs []string
}

// AuditLogListOptions extends ListOptions with audit-specific filters.
type AuditLogListOptions struct {
	ListOptions
	SpaceID      string
	Category     string
	Action       string
	ResourceType string
	ResourceID   string
	OperatorID   string
	Result       string
	Keyword      string
	StartTime    *time.Time
	EndTime      *time.Time
	// LabelFilters matches JSON labels column: every key must equal the given value (AND).
	LabelFilters map[string]string
	// RowAuthz is optional row-level visibility for the caller (nil = no extra predicate).
	RowAuthz *RowAuthzFilter
}

// AuditLogStore defines the interface for audit log storage operations.
type AuditLogStore interface {
	// Create creates a new audit log.
	Create(ctx context.Context, log *model.AuditLog) error

	// BatchCreate creates multiple audit logs.
	BatchCreate(ctx context.Context, logs []*model.AuditLog) error

	// Get retrieves an audit log by ID.
	Get(ctx context.Context, id uint64) (*model.AuditLog, error)

	// GetByRequestID retrieves an audit log by request ID.
	GetByRequestID(ctx context.Context, requestID string) (*model.AuditLog, error)

	// List retrieves audit logs with pagination and filtering.
	List(ctx context.Context, opts *AuditLogListOptions) ([]*model.AuditLog, int64, error)

	// ListBySpace lists audit logs in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.AuditLog, int64, error)

	// ListByResource lists audit logs for a resource.
	ListByResource(
		ctx context.Context,
		resourceType, resourceID string,
		opts *ListOptions,
	) ([]*model.AuditLog, int64, error)

	// ListByOperator lists audit logs by operator.
	ListByOperator(ctx context.Context, operatorID string, opts *ListOptions) ([]*model.AuditLog, int64, error)

	// CountBySpace counts audit logs in a space (rowAuthz nil = no row filter).
	CountBySpace(ctx context.Context, spaceID string, rowAuthz *RowAuthzFilter) (int64, error)

	// CountByCategory counts audit logs by category.
	CountByCategory(ctx context.Context, spaceID string, category string) (int64, error)

	// CountByResult counts audit logs by result (rowAuthz nil = no row filter).
	CountByResult(ctx context.Context, spaceID string, result string, rowAuthz *RowAuthzFilter) (int64, error)

	// GetStatistics gets audit statistics for a space (rowAuthz nil = no row filter).
	GetStatistics(
		ctx context.Context,
		spaceID string,
		startTime, endTime time.Time,
		rowAuthz *RowAuthzFilter,
	) (map[string]int64, error)

	// DeleteOlderThan deletes audit logs older than the specified time.
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
}

// AlertRuleStore defines the interface for alert rule storage operations.
type AlertRuleStore interface {
	// Create creates a new alert rule.
	Create(ctx context.Context, rule *model.AlertRule) error

	// Get retrieves an alert rule by ID.
	Get(ctx context.Context, id uint64) (*model.AlertRule, error)

	// GetByName retrieves an alert rule by name.
	GetByName(ctx context.Context, name string) (*model.AlertRule, error)

	// Update updates an existing alert rule.
	Update(ctx context.Context, rule *model.AlertRule) error

	// Delete soft-deletes an alert rule by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves alert rules with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.AlertRule, int64, error)

	// ListBySpace lists alert rules in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.AlertRule, int64, error)

	// ListActive lists active alert rules.
	ListActive(ctx context.Context, opts *ListOptions) ([]*model.AlertRule, int64, error)

	// UpdateStatus updates the status of an alert rule.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateLastTriggered updates the last triggered time.
	UpdateLastTriggered(ctx context.Context, id uint64) error

	// Exists checks if an alert rule exists by name.
	Exists(ctx context.Context, name string) (bool, error)
}

// AlertStore defines the interface for alert storage operations.
type AlertStore interface {
	// Create creates a new alert.
	Create(ctx context.Context, alert *model.Alert) error

	// Get retrieves an alert by ID.
	Get(ctx context.Context, id uint64) (*model.Alert, error)

	// GetByAlertID retrieves an alert by business ID.
	GetByAlertID(ctx context.Context, alertID string) (*model.Alert, error)

	// Update updates an existing alert.
	Update(ctx context.Context, alert *model.Alert) error

	// Delete deletes an alert by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves alerts with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Alert, int64, error)

	// ListBySpace lists alerts in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Alert, int64, error)

	// ListByRule lists alerts by rule.
	ListByRule(ctx context.Context, ruleID uint64, opts *ListOptions) ([]*model.Alert, int64, error)

	// ListByStatus lists alerts by status.
	ListByStatus(ctx context.Context, status string, opts *ListOptions) ([]*model.Alert, int64, error)

	// ListUnresolved lists unresolved alerts.
	ListUnresolved(ctx context.Context, opts *ListOptions) ([]*model.Alert, int64, error)

	// UpdateStatus updates the status of an alert.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// Acknowledge acknowledges an alert.
	Acknowledge(ctx context.Context, id uint64, acknowledger string) error

	// Resolve resolves an alert.
	Resolve(ctx context.Context, id uint64, resolver, note string) error

	// CountByStatus counts alerts by status.
	CountByStatus(ctx context.Context, status string) (int64, error)

	// CountUnresolved counts unresolved alerts.
	CountUnresolved(ctx context.Context, spaceID string) (int64, error)
}
