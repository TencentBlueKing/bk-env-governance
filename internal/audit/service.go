// Package audit provides audit management service.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sort"
	"strings"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Service provides audit business logic.
type Service struct {
	logStore     audit.AuditLogStore
	ruleStore    audit.AlertRuleStore
	alertStore   audit.AlertStore
	memberClient memberPermissionsClient
	now          func() time.Time
}

// ServiceOption configures the Service.
type ServiceOption func(*Service)

// WithAuditLogStore sets the audit log store.
func WithAuditLogStore(store audit.AuditLogStore) ServiceOption {
	return func(s *Service) {
		s.logStore = store
	}
}

// WithAlertRuleStore sets the alert rule store.
func WithAlertRuleStore(store audit.AlertRuleStore) ServiceOption {
	return func(s *Service) {
		s.ruleStore = store
	}
}

// WithAlertStore sets the alert store.
func WithAlertStore(store audit.AlertStore) ServiceOption {
	return func(s *Service) {
		s.alertStore = store
	}
}

// WithNow overrides time source for tests.
func WithNow(now func() time.Time) ServiceOption {
	return func(s *Service) {
		s.now = now
	}
}

// WithMemberClient injects a MemberService gRPC client for audit query authorization.
func WithMemberClient(c memberPermissionsClient) ServiceOption {
	return func(s *Service) {
		s.memberClient = c
	}
}

// Service errors.
var (
	ErrAuditLogNotFound      = errors.New("audit log not found")
	ErrAlertRuleNotFound     = errors.New("alert rule not found")
	ErrAlertRuleNameExists   = errors.New("alert rule name already exists")
	ErrAlertNotFound         = errors.New("alert not found")
	ErrAlertAlreadyProcessed = errors.New("alert already acknowledged or resolved")
)

// NewService creates a new audit service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{
		now: time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// RecordAuditLog records a single audit log entry.
func (s *Service) RecordAuditLog(
	ctx context.Context,
	req *pb.RecordAuditLogRequest,
) (*pb.RecordAuditLogResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}
	logModel, err := buildAuditLogModel(req)
	if err != nil {
		return nil, err
	}

	if err := s.logStore.Create(ctx, logModel); err != nil {
		return nil, fmt.Errorf("failed to create audit log: %w", err)
	}

	return &pb.RecordAuditLogResponse{
		LogId: fmt.Sprintf("%d", logModel.ID),
	}, nil
}

// BatchRecordAuditLogs records multiple audit log entries in one request.
func (s *Service) BatchRecordAuditLogs(
	ctx context.Context,
	req *pb.BatchRecordAuditLogsRequest,
) (*pb.BatchRecordAuditLogsResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}
	if req == nil || len(req.Logs) == 0 {
		return &pb.BatchRecordAuditLogsResponse{}, nil
	}

	logs := make([]*model.AuditLog, 0, len(req.Logs))
	for _, logReq := range req.Logs {
		logModel, err := buildAuditLogModel(logReq)
		if err != nil {
			return &pb.BatchRecordAuditLogsResponse{
				SuccessCount: int32(len(logs)),
				FailedCount:  int32(len(req.Logs) - len(logs)),
			}, err
		}
		logs = append(logs, logModel)
	}

	if err := s.logStore.BatchCreate(ctx, logs); err != nil {
		return nil, fmt.Errorf("failed to batch create audit logs: %w", err)
	}

	logIDs := make([]string, 0, len(logs))
	for _, log := range logs {
		logIDs = append(logIDs, fmt.Sprintf("%d", log.ID))
	}

	return &pb.BatchRecordAuditLogsResponse{
		LogIds:       logIDs,
		SuccessCount: int32(len(logIDs)),
		FailedCount:  0,
	}, nil
}

// ListAuditLogs lists audit logs that match the request filters.
func (s *Service) ListAuditLogs(ctx context.Context, req *pb.ListAuditLogsRequest) (*pb.ListAuditLogsResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}

	rowAuthz, err := s.resolveQueryAuthz(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}

	opts := &audit.AuditLogListOptions{
		ListOptions: audit.ListOptions{
			Page:     int(req.GetPage()),
			PageSize: int(req.GetPageSize()),
		},
		Category:     req.GetCategory(),
		Action:       req.GetAction(),
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
		OperatorID:   req.GetOperatorUserId(),
		Result:       req.GetResult(),
		Keyword:      strings.TrimSpace(req.GetKeyword()),
		StartTime:    timestampToTime(req.GetStartTime()),
		EndTime:      timestampToTime(req.GetEndTime()),
	}

	if req.GetSpaceId() != "" {
		opts.SpaceID = req.GetSpaceId()
	}
	if lbl := req.GetLabels(); len(lbl) > 0 {
		opts.LabelFilters = maps.Clone(lbl)
	}
	opts.RowAuthz = rowAuthz

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	orderBy, err := buildOrderBy(req.GetSortBy(), req.GetSortOrder(), map[string]struct{}{
		"created_at":        {},
		"action":            {},
		"category":          {},
		"resource_type":     {},
		"resource_id":       {},
		"operator_user_id":  {},
		"result":            {},
		"duration_ms":       {},
		"resource_name":     {},
		"operator_username": {},
	})
	if err != nil {
		return nil, err
	}
	opts.OrderBy = orderBy

	logs, total, err := s.logStore.List(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list audit logs: %w", err)
	}

	protoLogs := make([]*pb.AuditLog, 0, len(logs))
	for _, log := range logs {
		protoLog, err := convertAuditLogToProto(log)
		if err != nil {
			return nil, fmt.Errorf("failed to convert audit log: %w", err)
		}
		protoLogs = append(protoLogs, protoLog)
	}

	return &pb.ListAuditLogsResponse{
		Logs:     protoLogs,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// GetAuditLog returns a single audit log by ID.
func (s *Service) GetAuditLog(ctx context.Context, req *pb.GetAuditLogRequest) (*pb.GetAuditLogResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}
	logID, err := parseUint64(req.GetLogId())
	if err != nil {
		return nil, fmt.Errorf("invalid log_id: %w", err)
	}
	logModel, err := s.logStore.Get(ctx, logID)
	if err != nil {
		return nil, fmt.Errorf("failed to get audit log: %w", err)
	}
	if logModel == nil {
		return nil, ErrAuditLogNotFound
	}
	authz, err := s.resolveQueryAuthz(ctx, logModel.SpaceID)
	if err != nil {
		return nil, err
	}
	if !auditLogVisible(logModel, authz) {
		return nil, status.Error(codes.PermissionDenied, "access denied")
	}
	protoLog, err := convertAuditLogToProto(logModel)
	if err != nil {
		return nil, fmt.Errorf("failed to convert audit log: %w", err)
	}
	return &pb.GetAuditLogResponse{Log: protoLog}, nil
}

// GetResourceHistory returns audit history for a specific resource.
func (s *Service) GetResourceHistory(
	ctx context.Context,
	req *pb.GetResourceHistoryRequest,
) (*pb.GetResourceHistoryResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}
	if req.GetResourceType() == "" || req.GetResourceId() == "" {
		return nil, errors.New("resource_type and resource_id are required")
	}
	peekOpts := &audit.AuditLogListOptions{
		ListOptions: audit.ListOptions{
			Page:     1,
			PageSize: 1,
		},
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
		StartTime:    timestampToTime(req.GetStartTime()),
		EndTime:      timestampToTime(req.GetEndTime()),
	}
	peekLogs, total, err := s.logStore.List(ctx, peekOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to list resource history: %w", err)
	}
	if total == 0 {
		return &pb.GetResourceHistoryResponse{Logs: []*pb.AuditLog{}, Total: 0}, nil
	}
	spaceID := peekLogs[0].SpaceID
	rowAuthz, err := s.resolveQueryAuthz(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	opts := &audit.AuditLogListOptions{
		ListOptions: audit.ListOptions{
			Page:     int(req.GetPage()),
			PageSize: int(req.GetPageSize()),
		},
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
		StartTime:    timestampToTime(req.GetStartTime()),
		EndTime:      timestampToTime(req.GetEndTime()),
		RowAuthz:     rowAuthz,
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}
	logs, total, err := s.logStore.List(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list resource history: %w", err)
	}
	protoLogs := make([]*pb.AuditLog, 0, len(logs))
	for _, log := range logs {
		protoLog, err := convertAuditLogToProto(log)
		if err != nil {
			return nil, fmt.Errorf("failed to convert audit log: %w", err)
		}
		protoLogs = append(protoLogs, protoLog)
	}
	return &pb.GetResourceHistoryResponse{
		Logs:  protoLogs,
		Total: int32(total),
	}, nil
}

// GetAuditStatistics returns aggregated audit statistics for the given range.
func (s *Service) GetAuditStatistics(
	ctx context.Context,
	req *pb.GetAuditStatisticsRequest,
) (*pb.GetAuditStatisticsResponse, error) {
	if s.logStore == nil {
		return nil, errors.New("audit log store is not initialized")
	}
	spaceID := req.GetSpaceId()
	rowAuthz, err := s.resolveQueryAuthz(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	start := time.Time{}
	end := time.Now()
	if req.GetStartTime() != nil {
		start = req.GetStartTime().AsTime()
	}
	if req.GetEndTime() != nil {
		end = req.GetEndTime().AsTime()
	}

	total, err := s.logStore.CountBySpace(ctx, spaceID, rowAuthz)
	if err != nil {
		return nil, fmt.Errorf("failed to count total logs: %w", err)
	}
	successCount, err := s.logStore.CountByResult(ctx, spaceID, "success", rowAuthz)
	if err != nil {
		return nil, fmt.Errorf("failed to count success logs: %w", err)
	}
	failedCount, err := s.logStore.CountByResult(ctx, spaceID, "failed", rowAuthz)
	if err != nil {
		return nil, fmt.Errorf("failed to count failed logs: %w", err)
	}
	deniedCount, err := s.logStore.CountByResult(ctx, spaceID, "denied", rowAuthz)
	if err != nil {
		return nil, fmt.Errorf("failed to count denied logs: %w", err)
	}

	stats, err := s.logStore.GetStatistics(ctx, spaceID, start, end, rowAuthz)
	if err != nil {
		return nil, fmt.Errorf("failed to get statistics: %w", err)
	}

	items := make([]*pb.StatisticsItem, 0)
	groupBy := req.GetGroupBy()
	prefix := ""
	switch groupBy {
	case "category":
		prefix = "category_"
	case "result":
		prefix = "result_"
	default:
		prefix = ""
	}

	if prefix != "" {
		keys := make([]string, 0)
		for key := range stats {
			if strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			count := stats[key]
			displayKey := strings.TrimPrefix(key, prefix)
			percentage := 0.0
			if total > 0 {
				percentage = float64(count) / float64(total) * 100
			}
			items = append(items, &pb.StatisticsItem{
				Key:        displayKey,
				Count:      int32(count),
				Percentage: percentage,
			})
		}
	}

	return &pb.GetAuditStatisticsResponse{
		TotalOperations: int32(total),
		SuccessCount:    int32(successCount),
		FailedCount:     int32(failedCount),
		DeniedCount:     int32(deniedCount),
		Items:           items,
	}, nil
}

// CreateAlertRule creates a new audit alert rule.
func (s *Service) CreateAlertRule(
	ctx context.Context,
	req *pb.CreateAlertRuleRequest,
) (*pb.CreateAlertRuleResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	if req.GetName() == "" {
		return nil, errors.New("name is required")
	}

	exists, err := s.ruleStore.Exists(ctx, req.GetName())
	if err != nil {
		return nil, fmt.Errorf("failed to check rule existence: %w", err)
	}
	if exists {
		return nil, ErrAlertRuleNameExists
	}

	rule := &model.AlertRule{
		Name:         req.GetName(),
		Description:  req.GetDescription(),
		SpaceID:      req.GetSpaceId(),
		Status:       model.StatusActive,
		Priority:     req.GetPriority(),
		Condition:    conditionFromPB(req.GetCondition()),
		Notification: notificationFromPB(req.GetNotification()),
		Cooldown:     int(req.GetCooldown()),
	}
	if rule.Priority == "" {
		rule.Priority = "medium"
	}
	rule.CreatedBy = auth.SystemOperator
	rule.UpdatedBy = auth.SystemOperator

	if err := s.ruleStore.Create(ctx, rule); err != nil {
		return nil, fmt.Errorf("failed to create alert rule: %w", err)
	}

	protoRule, err := convertAlertRuleToProto(rule)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert rule: %w", err)
	}
	return &pb.CreateAlertRuleResponse{Rule: protoRule}, nil
}

// UpdateAlertRule updates an existing audit alert rule.
func (s *Service) UpdateAlertRule(
	ctx context.Context,
	req *pb.UpdateAlertRuleRequest,
) (*pb.UpdateAlertRuleResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	ruleID, err := parseUint64(req.GetRuleId())
	if err != nil {
		return nil, fmt.Errorf("invalid rule_id: %w", err)
	}
	rule, err := s.ruleStore.Get(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert rule: %w", err)
	}
	if rule == nil {
		return nil, ErrAlertRuleNotFound
	}

	if req.GetName() != "" && req.GetName() != rule.Name {
		exists, err := s.ruleStore.Exists(ctx, req.GetName())
		if err != nil {
			return nil, fmt.Errorf("failed to check rule existence: %w", err)
		}
		if exists {
			return nil, ErrAlertRuleNameExists
		}
		rule.Name = req.GetName()
	}
	if req.GetDescription() != "" {
		rule.Description = req.GetDescription()
	}
	if req.GetPriority() != "" {
		rule.Priority = req.GetPriority()
	}
	if req.GetCondition() != nil {
		rule.Condition = conditionFromPB(req.GetCondition())
	}
	if req.GetNotification() != nil {
		rule.Notification = notificationFromPB(req.GetNotification())
	}
	if req.GetCooldown() > 0 {
		rule.Cooldown = int(req.GetCooldown())
	}
	rule.UpdatedBy = auth.SystemOperator

	if err := s.ruleStore.Update(ctx, rule); err != nil {
		return nil, fmt.Errorf("failed to update alert rule: %w", err)
	}
	protoRule, err := convertAlertRuleToProto(rule)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert rule: %w", err)
	}
	return &pb.UpdateAlertRuleResponse{Rule: protoRule}, nil
}

// DeleteAlertRule deletes an audit alert rule.
func (s *Service) DeleteAlertRule(ctx context.Context, req *pb.DeleteAlertRuleRequest) error {
	if s.ruleStore == nil {
		return errors.New("alert rule store is not initialized")
	}
	ruleID, err := parseUint64(req.GetRuleId())
	if err != nil {
		return fmt.Errorf("invalid rule_id: %w", err)
	}
	return s.ruleStore.Delete(ctx, ruleID)
}

// GetAlertRule returns an audit alert rule by ID.
func (s *Service) GetAlertRule(ctx context.Context, req *pb.GetAlertRuleRequest) (*pb.GetAlertRuleResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	ruleID, err := parseUint64(req.GetRuleId())
	if err != nil {
		return nil, fmt.Errorf("invalid rule_id: %w", err)
	}
	rule, err := s.ruleStore.Get(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert rule: %w", err)
	}
	if rule == nil {
		return nil, ErrAlertRuleNotFound
	}
	protoRule, err := convertAlertRuleToProto(rule)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert rule: %w", err)
	}
	return &pb.GetAlertRuleResponse{Rule: protoRule}, nil
}

// ListAlertRules lists audit alert rules that match the request filters.
func (s *Service) ListAlertRules(
	ctx context.Context,
	req *pb.ListAlertRulesRequest,
) (*pb.ListAlertRulesResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	opts := &audit.ListOptions{
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
		Filters:  make(map[string]interface{}),
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}
	if req.GetSpaceId() != "" {
		opts.Filters["space_id"] = req.GetSpaceId()
	}
	if req.GetStatus() != "" {
		opts.Filters["status"] = req.GetStatus()
	}
	if req.GetPriority() != "" {
		opts.Filters["priority"] = req.GetPriority()
	}

	rules, total, err := s.ruleStore.List(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list alert rules: %w", err)
	}
	protoRules := make([]*pb.AlertRule, 0, len(rules))
	for _, rule := range rules {
		protoRule, err := convertAlertRuleToProto(rule)
		if err != nil {
			return nil, fmt.Errorf("failed to convert alert rule: %w", err)
		}
		protoRules = append(protoRules, protoRule)
	}
	return &pb.ListAlertRulesResponse{
		Rules:    protoRules,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// EnableAlertRule enables an audit alert rule.
func (s *Service) EnableAlertRule(
	ctx context.Context,
	req *pb.EnableAlertRuleRequest,
) (*pb.EnableAlertRuleResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	ruleID, err := parseUint64(req.GetRuleId())
	if err != nil {
		return nil, fmt.Errorf("invalid rule_id: %w", err)
	}
	if err := s.ruleStore.UpdateStatus(ctx, ruleID, model.StatusActive); err != nil {
		return nil, fmt.Errorf("failed to enable alert rule: %w", err)
	}
	rule, err := s.ruleStore.Get(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert rule: %w", err)
	}
	if rule == nil {
		return nil, ErrAlertRuleNotFound
	}
	protoRule, err := convertAlertRuleToProto(rule)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert rule: %w", err)
	}
	return &pb.EnableAlertRuleResponse{Rule: protoRule}, nil
}

// DisableAlertRule disables an audit alert rule.
func (s *Service) DisableAlertRule(
	ctx context.Context,
	req *pb.DisableAlertRuleRequest,
) (*pb.DisableAlertRuleResponse, error) {
	if s.ruleStore == nil {
		return nil, errors.New("alert rule store is not initialized")
	}
	ruleID, err := parseUint64(req.GetRuleId())
	if err != nil {
		return nil, fmt.Errorf("invalid rule_id: %w", err)
	}
	if err := s.ruleStore.UpdateStatus(ctx, ruleID, model.StatusDisabled); err != nil {
		return nil, fmt.Errorf("failed to disable alert rule: %w", err)
	}
	rule, err := s.ruleStore.Get(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert rule: %w", err)
	}
	if rule == nil {
		return nil, ErrAlertRuleNotFound
	}
	protoRule, err := convertAlertRuleToProto(rule)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert rule: %w", err)
	}
	return &pb.DisableAlertRuleResponse{Rule: protoRule}, nil
}

// ListAlerts lists triggered alerts that match the request filters.
func (s *Service) ListAlerts(ctx context.Context, req *pb.ListAlertsRequest) (*pb.ListAlertsResponse, error) {
	if s.alertStore == nil {
		return nil, errors.New("alert store is not initialized")
	}
	opts := &audit.ListOptions{
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
		Filters:  make(map[string]interface{}),
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}
	if req.GetSpaceId() != "" {
		opts.Filters["space_id"] = req.GetSpaceId()
	}
	if req.GetRuleId() != "" {
		ruleID, err := parseUint64(req.GetRuleId())
		if err != nil {
			return nil, fmt.Errorf("invalid rule_id: %w", err)
		}
		opts.Filters["rule_id"] = ruleID
	}
	if req.GetStatus() != "" {
		opts.Filters["status"] = req.GetStatus()
	}
	if req.GetPriority() != "" {
		opts.Filters["priority"] = req.GetPriority()
	}

	alerts, total, err := s.alertStore.List(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list alerts: %w", err)
	}
	protoAlerts := make([]*pb.Alert, 0, len(alerts))
	for _, alert := range alerts {
		protoAlert, err := convertAlertToProto(alert)
		if err != nil {
			return nil, fmt.Errorf("failed to convert alert: %w", err)
		}
		protoAlerts = append(protoAlerts, protoAlert)
	}
	return &pb.ListAlertsResponse{
		Alerts:   protoAlerts,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// GetAlert returns a single alert by ID.
func (s *Service) GetAlert(ctx context.Context, req *pb.GetAlertRequest) (*pb.GetAlertResponse, error) {
	if s.alertStore == nil {
		return nil, errors.New("alert store is not initialized")
	}
	alertID, err := parseUint64(req.GetAlertId())
	if err != nil {
		return nil, fmt.Errorf("invalid alert_id: %w", err)
	}
	alert, err := s.alertStore.Get(ctx, alertID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert: %w", err)
	}
	if alert == nil {
		return nil, ErrAlertNotFound
	}
	protoAlert, err := convertAlertToProto(alert)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert: %w", err)
	}

	triggeredLogs := make([]*pb.AuditLog, 0)
	if s.logStore != nil {
		for _, logIDStr := range alert.TriggeredLogIDs {
			logID, err := parseUint64(logIDStr)
			if err != nil {
				continue
			}
			logModel, err := s.logStore.Get(ctx, logID)
			if err != nil || logModel == nil {
				continue
			}
			protoLog, err := convertAuditLogToProto(logModel)
			if err == nil {
				triggeredLogs = append(triggeredLogs, protoLog)
			}
		}
	}

	return &pb.GetAlertResponse{
		Alert:         protoAlert,
		TriggeredLogs: triggeredLogs,
	}, nil
}

// AcknowledgeAlert acknowledges a pending alert.
func (s *Service) AcknowledgeAlert(
	ctx context.Context,
	req *pb.AcknowledgeAlertRequest,
) (*pb.AcknowledgeAlertResponse, error) {
	if s.alertStore == nil {
		return nil, errors.New("alert store is not initialized")
	}
	alertID, err := parseUint64(req.GetAlertId())
	if err != nil {
		return nil, fmt.Errorf("invalid alert_id: %w", err)
	}
	alert, err := s.alertStore.Get(ctx, alertID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert: %w", err)
	}
	if alert == nil {
		return nil, ErrAlertNotFound
	}
	if alert.Status == "acknowledged" || alert.Status == "resolved" {
		return nil, ErrAlertAlreadyProcessed
	}
	if err := s.alertStore.Acknowledge(ctx, alertID, auth.SystemOperator); err != nil {
		return nil, fmt.Errorf("failed to acknowledge alert: %w", err)
	}
	alert, err = s.alertStore.Get(ctx, alertID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert: %w", err)
	}
	protoAlert, err := convertAlertToProto(alert)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert: %w", err)
	}
	return &pb.AcknowledgeAlertResponse{Alert: protoAlert}, nil
}

// ResolveAlert resolves an alert with an optional note.
func (s *Service) ResolveAlert(ctx context.Context, req *pb.ResolveAlertRequest) (*pb.ResolveAlertResponse, error) {
	if s.alertStore == nil {
		return nil, errors.New("alert store is not initialized")
	}
	alertID, err := parseUint64(req.GetAlertId())
	if err != nil {
		return nil, fmt.Errorf("invalid alert_id: %w", err)
	}
	alert, err := s.alertStore.Get(ctx, alertID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert: %w", err)
	}
	if alert == nil {
		return nil, ErrAlertNotFound
	}
	if alert.Status == "resolved" {
		return nil, ErrAlertAlreadyProcessed
	}
	if err := s.alertStore.Resolve(ctx, alertID, auth.SystemOperator, req.GetResolutionNote()); err != nil {
		return nil, fmt.Errorf("failed to resolve alert: %w", err)
	}
	alert, err = s.alertStore.Get(ctx, alertID)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert: %w", err)
	}
	protoAlert, err := convertAlertToProto(alert)
	if err != nil {
		return nil, fmt.Errorf("failed to convert alert: %w", err)
	}
	return &pb.ResolveAlertResponse{Alert: protoAlert}, nil
}

type diffField struct {
	Field    string      `json:"field"`
	OldValue interface{} `json:"old_value"`
	NewValue interface{} `json:"new_value"`
}

type diffResult struct {
	ChangedFields []diffField `json:"changed_fields"`
}

func calculateDiff(before, after map[string]interface{}) (diffResult, model.StringSlice) {
	result := diffResult{}
	changedFields := make(model.StringSlice, 0)

	switch {
	case before == nil && after == nil:
		return result, changedFields
	case before == nil:
		for key, value := range after {
			result.ChangedFields = append(result.ChangedFields, diffField{
				Field:    key,
				OldValue: nil,
				NewValue: value,
			})
			changedFields = append(changedFields, key)
		}
		return result, changedFields
	case after == nil:
		for key, value := range before {
			result.ChangedFields = append(result.ChangedFields, diffField{
				Field:    key,
				OldValue: value,
				NewValue: nil,
			})
			changedFields = append(changedFields, key)
		}
		return result, changedFields
	}

	keys := make([]string, 0, len(before)+len(after))
	seen := make(map[string]struct{})
	for key := range before {
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key := range after {
		if _, ok := seen[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		beforeValue, beforeOK := before[key]
		afterValue, afterOK := after[key]
		if !beforeOK {
			result.ChangedFields = append(result.ChangedFields, diffField{
				Field:    key,
				OldValue: nil,
				NewValue: afterValue,
			})
			changedFields = append(changedFields, key)
			continue
		}
		if !afterOK {
			result.ChangedFields = append(result.ChangedFields, diffField{
				Field:    key,
				OldValue: beforeValue,
				NewValue: nil,
			})
			changedFields = append(changedFields, key)
			continue
		}
		if !reflect.DeepEqual(beforeValue, afterValue) {
			result.ChangedFields = append(result.ChangedFields, diffField{
				Field:    key,
				OldValue: beforeValue,
				NewValue: afterValue,
			})
			changedFields = append(changedFields, key)
		}
	}

	return result, changedFields
}

func structToJSON(input *structpb.Struct) (model.JSON, map[string]interface{}, error) {
	if input == nil {
		return nil, nil, nil
	}
	mapped := input.AsMap()
	raw, err := json.Marshal(mapped)
	if err != nil {
		return nil, nil, err
	}
	return model.JSON(raw), mapped, nil
}

func jsonToStruct(input model.JSON) (*structpb.Struct, error) {
	if len(input) == 0 {
		return nil, nil
	}
	var data map[string]interface{}
	if err := json.Unmarshal(input, &data); err != nil {
		return nil, err
	}
	return structpb.NewStruct(data)
}

func parseUint64(value string) (uint64, error) {
	if value == "" {
		return 0, nil
	}
	var id uint64
	if _, err := fmt.Sscanf(value, "%d", &id); err != nil {
		return 0, err
	}
	return id, nil
}

func timestampToTime(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func buildOrderBy(sortBy, sortOrder string, allow map[string]struct{}) (string, error) {
	if sortBy == "" {
		return "", nil
	}
	if _, ok := allow[sortBy]; !ok {
		return "", fmt.Errorf("invalid sort_by: %s", sortBy)
	}
	direction := "desc"
	if strings.EqualFold(sortOrder, "asc") {
		direction = "asc"
	}
	return sortBy + " " + direction, nil
}

func convertAuditLogToProto(logModel *model.AuditLog) (*pb.AuditLog, error) {
	if logModel == nil {
		return nil, nil
	}
	beforeState, err := jsonToStruct(logModel.BeforeState)
	if err != nil {
		return nil, err
	}
	afterState, err := jsonToStruct(logModel.AfterState)
	if err != nil {
		return nil, err
	}
	requestParams, err := jsonToStruct(logModel.RequestParams)
	if err != nil {
		return nil, err
	}
	responseSummary, err := jsonToStruct(logModel.ResponseSummary)
	if err != nil {
		return nil, err
	}
	metadata, err := jsonToStruct(logModel.Metadata)
	if err != nil {
		return nil, err
	}

	diff := &pb.DiffResult{}
	if len(logModel.Diff) > 0 {
		var stored diffResult
		if err := json.Unmarshal(logModel.Diff, &stored); err == nil {
			for _, field := range stored.ChangedFields {
				oldVal, err := structpb.NewValue(field.OldValue)
				if err != nil {
					continue
				}
				newVal, err := structpb.NewValue(field.NewValue)
				if err != nil {
					continue
				}
				diff.ChangedFields = append(diff.ChangedFields, &pb.ChangedField{
					Field:    field.Field,
					OldValue: oldVal,
					NewValue: newVal,
				})
			}
		}
	}

	return &pb.AuditLog{
		Id:           fmt.Sprintf("%d", logModel.ID),
		SpaceId:      logModel.SpaceID,
		RequestId:    logModel.RequestID,
		TraceId:      logModel.TraceID,
		Category:     logModel.Category,
		Action:       logModel.Action,
		ResourceType: logModel.ResourceType,
		ResourceId:   logModel.ResourceID,
		ResourceName: logModel.ResourceName,
		Operator: &pb.Operator{
			UserId:      logModel.Operator.UserID,
			Username:    logModel.Operator.Username,
			DisplayName: logModel.Operator.DisplayName,
			IpAddress:   logModel.Operator.IPAddress,
			UserAgent:   logModel.Operator.UserAgent,
		},
		Result:          logModel.Result,
		ErrorCode:       logModel.ErrorCode,
		ErrorMessage:    logModel.ErrorMessage,
		BeforeState:     beforeState,
		AfterState:      afterState,
		Diff:            diff,
		RequestParams:   requestParams,
		ResponseSummary: responseSummary,
		DurationMs:      int32(logModel.DurationMS),
		Metadata:        metadata,
		Labels:          logModel.Labels,
		IsSensitive:     logModel.IsSensitive,
		CreatedAt:       timestamppb.New(logModel.CreatedAt),
	}, nil
}

func convertAlertRuleToProto(rule *model.AlertRule) (*pb.AlertRule, error) {
	if rule == nil {
		return nil, nil
	}
	condition := &pb.AlertCondition{
		Category:     rule.Condition.Categories,
		Action:       rule.Condition.Actions,
		ResourceType: rule.Condition.ResourceTypes,
		Result:       rule.Condition.Results,
	}
	if rule.Condition.Threshold > 0 || rule.Condition.TimeWindow > 0 {
		condition.Threshold = &pb.AlertThreshold{
			Count:      int32(rule.Condition.Threshold),
			TimeWindow: int32(rule.Condition.TimeWindow),
		}
	}

	return &pb.AlertRule{
		Id:          fmt.Sprintf("%d", rule.ID),
		Name:        rule.Name,
		Description: rule.Description,
		SpaceId:     rule.SpaceID,
		Status:      rule.Status,
		Condition:   condition,
		Notification: &pb.AlertNotification{
			Channels:   rule.Notification.Channels,
			Recipients: rule.Notification.Recipients,
			Template:   rule.Notification.Template,
		},
		Cooldown:  int32(rule.Cooldown),
		Priority:  rule.Priority,
		CreatedBy: rule.CreatedBy,
		UpdatedBy: rule.UpdatedBy,
		CreatedAt: timestamppb.New(rule.CreatedAt),
		UpdatedAt: timestamppb.New(rule.UpdatedAt),
	}, nil
}

func convertAlertToProto(alert *model.Alert) (*pb.Alert, error) {
	if alert == nil {
		return nil, nil
	}
	ruleID := ""
	if alert.RuleID > 0 {
		ruleID = fmt.Sprintf("%d", alert.RuleID)
	}
	id := alert.AlertID
	if id == "" {
		id = fmt.Sprintf("%d", alert.ID)
	}
	details, err := jsonToStruct(alert.Details)
	if err != nil {
		return nil, err
	}

	return &pb.Alert{
		Id:              id,
		RuleId:          ruleID,
		RuleName:        alert.RuleName,
		SpaceId:         alert.SpaceID,
		Priority:        alert.Priority,
		Status:          alert.Status,
		TriggeredLogIds: alert.TriggeredLogIDs,
		Summary:         alert.Summary,
		Details:         details,
		NotifiedAt:      toTimestamp(alert.NotifiedAt),
		AcknowledgedBy:  alert.AcknowledgedBy,
		AcknowledgedAt:  toTimestamp(alert.AcknowledgedAt),
		ResolvedBy:      alert.ResolvedBy,
		ResolvedAt:      toTimestamp(alert.ResolvedAt),
		ResolutionNote:  alert.ResolutionNote,
		CreatedAt:       timestamppb.New(alert.CreatedAt),
	}, nil
}

func toTimestamp(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}
	return timestamppb.New(*value)
}

func conditionFromPB(condition *pb.AlertCondition) model.AlertCondition {
	if condition == nil {
		return model.AlertCondition{}
	}
	result := model.AlertCondition{
		Categories:    condition.GetCategory(),
		Actions:       condition.GetAction(),
		ResourceTypes: condition.GetResourceType(),
		Results:       condition.GetResult(),
	}
	if condition.GetThreshold() != nil {
		result.Threshold = int(condition.GetThreshold().GetCount())
		result.TimeWindow = int(condition.GetThreshold().GetTimeWindow())
	}
	return result
}

func notificationFromPB(notification *pb.AlertNotification) model.AlertNotification {
	if notification == nil {
		return model.AlertNotification{}
	}
	return model.AlertNotification{
		Channels:   notification.GetChannels(),
		Recipients: notification.GetRecipients(),
		Template:   notification.GetTemplate(),
	}
}

func buildAuditLogModel(req *pb.RecordAuditLogRequest) (*model.AuditLog, error) {
	if req.GetRequestId() == "" {
		return nil, errors.New("request_id is required")
	}
	if req.GetCategory() == "" ||
		req.GetAction() == "" ||
		req.GetResourceType() == "" ||
		req.GetResourceId() == "" ||
		req.GetResourceName() == "" {
		return nil, errors.New("category/action/resource_type/resource_id/resource_name are required")
	}
	if req.GetOperator() == nil || req.GetOperator().GetUserId() == "" || req.GetOperator().GetUsername() == "" {
		return nil, errors.New("operator.user_id and operator.username are required")
	}
	if req.GetResult() == "" {
		return nil, errors.New("result is required")
	}

	beforeJSON, beforeMap, err := structToJSON(req.GetBeforeState())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal before_state: %w", err)
	}
	afterJSON, afterMap, err := structToJSON(req.GetAfterState())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal after_state: %w", err)
	}
	reqParamsJSON, _, err := structToJSON(req.GetRequestParams())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request_params: %w", err)
	}
	respSummaryJSON, _, err := structToJSON(req.GetResponseSummary())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal response_summary: %w", err)
	}
	metadataJSON, _, err := structToJSON(req.GetMetadata())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal metadata: %w", err)
	}

	diffResult, changedFields := calculateDiff(beforeMap, afterMap)
	diffJSON, err := json.Marshal(diffResult)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal diff: %w", err)
	}

	logModel := &model.AuditLog{
		RequestID:    req.GetRequestId(),
		SpaceID:      req.GetSpaceId(),
		TraceID:      req.GetTraceId(),
		Category:     req.GetCategory(),
		Action:       req.GetAction(),
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
		ResourceName: req.GetResourceName(),
		Operator: model.AuditOperator{
			UserID:      req.GetOperator().GetUserId(),
			Username:    req.GetOperator().GetUsername(),
			DisplayName: req.GetOperator().GetDisplayName(),
			IPAddress:   req.GetOperator().GetIpAddress(),
			UserAgent:   req.GetOperator().GetUserAgent(),
		},
		Result:          req.GetResult(),
		ErrorCode:       req.GetErrorCode(),
		ErrorMessage:    req.GetErrorMessage(),
		BeforeState:     beforeJSON,
		AfterState:      afterJSON,
		ChangedFields:   changedFields,
		Diff:            model.JSON(diffJSON),
		RequestParams:   reqParamsJSON,
		ResponseSummary: respSummaryJSON,
		DurationMS:      int64(req.GetDurationMs()),
		IsSensitive:     req.GetIsSensitive(),
		Metadata:        metadataJSON,
		Labels:          model.StringMap(req.GetLabels()),
	}

	return logModel, nil
}
