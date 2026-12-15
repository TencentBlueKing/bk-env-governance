// Package audit provides storage interfaces and implementations for audit service.
package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlAuditLogStore implements AuditLogStore using MySQL.
type mysqlAuditLogStore struct {
	db *gorm.DB
}

// NewMySQLAuditLogStore creates a new MySQL-based audit log store.
func NewMySQLAuditLogStore(db *gorm.DB) AuditLogStore {
	return &mysqlAuditLogStore{db: db}
}

// applyAuditRowAuthz injects JSON label / operator predicates for audit query authorization.
func applyAuditRowAuthz(db *gorm.DB, authz *RowAuthzFilter) *gorm.DB {
	if authz == nil || authz.Mode == RowAuthzModeNone {
		return db
	}
	switch authz.Mode {
	case RowAuthzModeSpaceNonAdmin:
		return db.Where(
			`(JSON_UNQUOTE(JSON_EXTRACT(labels, '$.environment_id')) IS NOT NULL `+
				`AND JSON_UNQUOTE(JSON_EXTRACT(labels, '$.environment_id')) != '') `+
				`OR operator_user_id = ?`,
			authz.UserID,
		)
	case RowAuthzModeEnvironment:
		if len(authz.EnvIDs) == 0 {
			return db.Where("operator_user_id = ?", authz.UserID)
		}
		return db.Where(
			`(JSON_UNQUOTE(JSON_EXTRACT(labels, '$.environment_id')) IN ?) OR operator_user_id = ?`,
			authz.EnvIDs, authz.UserID,
		)
	default:
		return db
	}
}

// Create creates a new audit log.
func (s *mysqlAuditLogStore) Create(ctx context.Context, log *model.AuditLog) error {
	return s.db.WithContext(ctx).Create(log).Error
}

// BatchCreate creates multiple audit logs.
func (s *mysqlAuditLogStore) BatchCreate(ctx context.Context, logs []*model.AuditLog) error {
	return s.db.WithContext(ctx).CreateInBatches(logs, 100).Error
}

// Get retrieves an audit log by ID.
func (s *mysqlAuditLogStore) Get(ctx context.Context, id uint64) (*model.AuditLog, error) {
	var log model.AuditLog
	err := s.db.WithContext(ctx).First(&log, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

// GetByRequestID retrieves an audit log by request ID.
func (s *mysqlAuditLogStore) GetByRequestID(ctx context.Context, requestID string) (*model.AuditLog, error) {
	var log model.AuditLog
	err := s.db.WithContext(ctx).Where("request_id = ?", requestID).First(&log).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

// List retrieves audit logs with pagination and filtering.
func (s *mysqlAuditLogStore) List(ctx context.Context, opts *AuditLogListOptions) ([]*model.AuditLog, int64, error) {
	if opts == nil {
		opts = &AuditLogListOptions{ListOptions: ListOptions{Page: 1, PageSize: 20}}
	}

	var logs []*model.AuditLog
	var total int64

	query := s.db.WithContext(ctx).Model(&model.AuditLog{})

	if opts.SpaceID != "" {
		query = query.Where("space_id = ?", opts.SpaceID)
	}
	if opts.Category != "" {
		query = query.Where("category = ?", opts.Category)
	}
	if opts.Action != "" {
		query = query.Where("action = ?", opts.Action)
	}
	if opts.ResourceType != "" {
		query = query.Where("resource_type = ?", opts.ResourceType)
	}
	if opts.ResourceID != "" {
		query = query.Where("resource_id = ?", opts.ResourceID)
	}
	if opts.OperatorID != "" {
		query = query.Where("operator_user_id = ?", opts.OperatorID)
	}
	if opts.Result != "" {
		query = query.Where("result = ?", opts.Result)
	}
	if kw := strings.TrimSpace(opts.Keyword); kw != "" {
		pattern := "%" + escapeLikePattern(kw) + "%"
		query = query.Where(
			`(resource_name LIKE ? ESCAPE '!' OR resource_id LIKE ? ESCAPE '!' `+
				`OR operator_username LIKE ? ESCAPE '!' OR operator_display_name LIKE ? ESCAPE '!' `+
				`OR error_message LIKE ? ESCAPE '!' OR request_id LIKE ? ESCAPE '!' OR trace_id LIKE ? ESCAPE '!')`,
			pattern, pattern, pattern, pattern, pattern, pattern, pattern,
		)
	}
	if opts.StartTime != nil {
		query = query.Where("created_at >= ?", opts.StartTime)
	}
	if opts.EndTime != nil {
		query = query.Where("created_at <= ?", opts.EndTime)
	}

	for k, v := range opts.LabelFilters {
		if k == "" || v == "" {
			continue
		}
		path := "$." + k
		query = query.Where("JSON_UNQUOTE(JSON_EXTRACT(labels, ?)) = ?", path, v)
	}

	query = applyAuditRowAuthz(query, opts.RowAuthz)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// ListBySpace lists audit logs in a space.
func (s *mysqlAuditLogStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.AuditLog, int64, error) {
	return s.List(ctx, &AuditLogListOptions{
		ListOptions: *opts,
		SpaceID:     spaceID,
	})
}

// ListByResource lists audit logs for a resource.
func (s *mysqlAuditLogStore) ListByResource(
	ctx context.Context,
	resourceType, resourceID string,
	opts *ListOptions,
) ([]*model.AuditLog, int64, error) {
	return s.List(ctx, &AuditLogListOptions{
		ListOptions:  *opts,
		ResourceType: resourceType,
		ResourceID:   resourceID,
	})
}

// ListByOperator lists audit logs by operator.
func (s *mysqlAuditLogStore) ListByOperator(
	ctx context.Context,
	operatorID string,
	opts *ListOptions,
) ([]*model.AuditLog, int64, error) {
	return s.List(ctx, &AuditLogListOptions{
		ListOptions: *opts,
		OperatorID:  operatorID,
	})
}

// CountBySpace counts audit logs in a space.
func (s *mysqlAuditLogStore) CountBySpace(
	ctx context.Context,
	spaceID string,
	rowAuthz *RowAuthzFilter,
) (int64, error) {
	var count int64
	q := s.db.WithContext(ctx).Model(&model.AuditLog{}).Where("space_id = ?", spaceID)
	q = applyAuditRowAuthz(q, rowAuthz)
	err := q.Count(&count).Error
	return count, err
}

// CountByCategory counts audit logs by category.
func (s *mysqlAuditLogStore) CountByCategory(ctx context.Context, spaceID string, category string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.AuditLog{}).
		Where("space_id = ? AND category = ?", spaceID, category).
		Count(&count).Error
	return count, err
}

// CountByResult counts audit logs by result.
func (s *mysqlAuditLogStore) CountByResult(
	ctx context.Context,
	spaceID string,
	result string,
	rowAuthz *RowAuthzFilter,
) (int64, error) {
	var count int64
	q := s.db.WithContext(ctx).Model(&model.AuditLog{}).
		Where("space_id = ? AND result = ?", spaceID, result)
	q = applyAuditRowAuthz(q, rowAuthz)
	err := q.Count(&count).Error
	return count, err
}

// GetStatistics gets audit statistics for a space.
func (s *mysqlAuditLogStore) GetStatistics(
	ctx context.Context,
	spaceID string,
	startTime, endTime time.Time,
	rowAuthz *RowAuthzFilter,
) (map[string]int64, error) {
	stats := make(map[string]int64)

	// Count by category
	// CategoryCount stores grouped audit counts for one category.
	type CategoryCount struct {
		Category string
		Count    int64
	}
	var categoryCounts []CategoryCount
	q1 := s.db.WithContext(ctx).Model(&model.AuditLog{}).
		Select("category, COUNT(*) as count").
		Where("space_id = ? AND created_at >= ? AND created_at <= ?", spaceID, startTime, endTime)
	q1 = applyAuditRowAuthz(q1, rowAuthz)
	err := q1.Group("category").Scan(&categoryCounts).Error
	if err != nil {
		return nil, err
	}

	for _, cc := range categoryCounts {
		stats[fmt.Sprintf("category_%s", cc.Category)] = cc.Count
	}

	// Count by result
	// ResultCount stores grouped audit counts for one result value.
	type ResultCount struct {
		Result string
		Count  int64
	}
	var resultCounts []ResultCount
	q2 := s.db.WithContext(ctx).Model(&model.AuditLog{}).
		Select("result, COUNT(*) as count").
		Where("space_id = ? AND created_at >= ? AND created_at <= ?", spaceID, startTime, endTime)
	q2 = applyAuditRowAuthz(q2, rowAuthz)
	err = q2.Group("result").Scan(&resultCounts).Error
	if err != nil {
		return nil, err
	}

	for _, rc := range resultCounts {
		stats[fmt.Sprintf("result_%s", rc.Result)] = rc.Count
	}

	return stats, nil
}

// DeleteOlderThan deletes audit logs older than the specified time.
func (s *mysqlAuditLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	result := s.db.WithContext(ctx).
		Where("created_at < ?", before).
		Delete(&model.AuditLog{})
	return result.RowsAffected, result.Error
}

// mysqlAlertRuleStore implements AlertRuleStore using MySQL.
type mysqlAlertRuleStore struct {
	db *gorm.DB
}

// NewMySQLAlertRuleStore creates a new MySQL-based alert rule store.
func NewMySQLAlertRuleStore(db *gorm.DB) AlertRuleStore {
	return &mysqlAlertRuleStore{db: db}
}

// Create creates a new alert rule.
func (s *mysqlAlertRuleStore) Create(ctx context.Context, rule *model.AlertRule) error {
	return s.db.WithContext(ctx).Create(rule).Error
}

// Get retrieves an alert rule by ID.
func (s *mysqlAlertRuleStore) Get(ctx context.Context, id uint64) (*model.AlertRule, error) {
	var rule model.AlertRule
	err := s.db.WithContext(ctx).First(&rule, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rule, nil
}

// GetByName retrieves an alert rule by name.
func (s *mysqlAlertRuleStore) GetByName(ctx context.Context, name string) (*model.AlertRule, error) {
	var rule model.AlertRule
	err := s.db.WithContext(ctx).Where("name = ?", name).First(&rule).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rule, nil
}

// Update updates an existing alert rule.
func (s *mysqlAlertRuleStore) Update(ctx context.Context, rule *model.AlertRule) error {
	return s.db.WithContext(ctx).Save(rule).Error
}

// Delete soft-deletes an alert rule by ID.
func (s *mysqlAlertRuleStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.AlertRule{}, id).Error
}

// List retrieves alert rules with pagination and filtering.
func (s *mysqlAlertRuleStore) List(ctx context.Context, opts *ListOptions) ([]*model.AlertRule, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var rules []*model.AlertRule
	var total int64

	query := s.db.WithContext(ctx).Model(&model.AlertRule{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&rules).Error; err != nil {
		return nil, 0, err
	}

	return rules, total, nil
}

// ListBySpace lists alert rules in a space.
func (s *mysqlAlertRuleStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.AlertRule, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListActive lists active alert rules.
func (s *mysqlAlertRuleStore) ListActive(ctx context.Context, opts *ListOptions) ([]*model.AlertRule, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = model.StatusActive
	return s.List(ctx, opts)
}

// UpdateStatus updates the status of an alert rule.
func (s *mysqlAlertRuleStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.AlertRule{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateLastTriggered updates the last triggered time.
func (s *mysqlAlertRuleStore) UpdateLastTriggered(ctx context.Context, id uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.AlertRule{}).
		Where("id = ?", id).
		Update("last_triggered_at", now).Error
}

// Exists checks if an alert rule exists by name.
func (s *mysqlAlertRuleStore) Exists(ctx context.Context, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.AlertRule{}).
		Where("name = ?", name).
		Count(&count).Error
	return count > 0, err
}

// mysqlAlertStore implements AlertStore using MySQL.
type mysqlAlertStore struct {
	db *gorm.DB
}

// NewMySQLAlertStore creates a new MySQL-based alert store.
func NewMySQLAlertStore(db *gorm.DB) AlertStore {
	return &mysqlAlertStore{db: db}
}

// Create creates a new alert.
func (s *mysqlAlertStore) Create(ctx context.Context, alert *model.Alert) error {
	return s.db.WithContext(ctx).Create(alert).Error
}

// Get retrieves an alert by ID.
func (s *mysqlAlertStore) Get(ctx context.Context, id uint64) (*model.Alert, error) {
	var alert model.Alert
	err := s.db.WithContext(ctx).First(&alert, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &alert, nil
}

// GetByAlertID retrieves an alert by business ID.
func (s *mysqlAlertStore) GetByAlertID(ctx context.Context, alertID string) (*model.Alert, error) {
	var alert model.Alert
	err := s.db.WithContext(ctx).Where("alert_id = ?", alertID).First(&alert).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &alert, nil
}

// Update updates an existing alert.
func (s *mysqlAlertStore) Update(ctx context.Context, alert *model.Alert) error {
	return s.db.WithContext(ctx).Save(alert).Error
}

// Delete deletes an alert by ID.
func (s *mysqlAlertStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Alert{}, id).Error
}

// List retrieves alerts with pagination and filtering.
func (s *mysqlAlertStore) List(ctx context.Context, opts *ListOptions) ([]*model.Alert, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var alerts []*model.Alert
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Alert{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&alerts).Error; err != nil {
		return nil, 0, err
	}

	return alerts, total, nil
}

// ListBySpace lists alerts in a space.
func (s *mysqlAlertStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Alert, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListByRule lists alerts by rule.
func (s *mysqlAlertStore) ListByRule(
	ctx context.Context,
	ruleID uint64,
	opts *ListOptions,
) ([]*model.Alert, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["rule_id"] = ruleID
	return s.List(ctx, opts)
}

// ListByStatus lists alerts by status.
func (s *mysqlAlertStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *ListOptions,
) ([]*model.Alert, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = status
	return s.List(ctx, opts)
}

// ListUnresolved lists unresolved alerts.
func (s *mysqlAlertStore) ListUnresolved(ctx context.Context, opts *ListOptions) ([]*model.Alert, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var alerts []*model.Alert
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("status != ?", "resolved")

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&alerts).Error; err != nil {
		return nil, 0, err
	}

	return alerts, total, nil
}

// UpdateStatus updates the status of an alert.
func (s *mysqlAlertStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// Acknowledge acknowledges an alert.
func (s *mysqlAlertStore) Acknowledge(ctx context.Context, id uint64, acknowledger string) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":          "acknowledged",
			"acknowledged_by": acknowledger,
			"acknowledged_at": now,
		}).Error
}

// Resolve resolves an alert.
func (s *mysqlAlertStore) Resolve(ctx context.Context, id uint64, resolver, note string) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":          "resolved",
			"resolved_by":     resolver,
			"resolved_at":     now,
			"resolution_note": note,
		}).Error
}

// CountByStatus counts alerts by status.
func (s *mysqlAlertStore) CountByStatus(ctx context.Context, status string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("status = ?", status).
		Count(&count).Error
	return count, err
}

// escapeLikePattern 转义 LIKE 通配符，配合 ESCAPE '!' 防止通配符注入并兼容 MySQL 与 SQLite。
func escapeLikePattern(raw string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return r.Replace(raw)
}

// CountUnresolved counts unresolved alerts.
func (s *mysqlAlertStore) CountUnresolved(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Alert{}).
		Where("space_id = ? AND status != ?", spaceID, "resolved").
		Count(&count).Error
	return count, err
}
