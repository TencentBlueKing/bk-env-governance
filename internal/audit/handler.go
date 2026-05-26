// Package audit provides package functionality.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/audit"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles audit gRPC requests.
type Handler struct {
	svc *Service
}

// NewHandler creates a new audit handler with the given stores.
// If any store is nil, a panic will occur when calling service methods that use it.
// Optional ServiceOption values (e.g. WithMemberClient) configure the underlying Service.
func NewHandler(
	logStore audit.AuditLogStore,
	ruleStore audit.AlertRuleStore,
	alertStore audit.AlertStore,
	opts ...ServiceOption,
) *Handler {
	base := []ServiceOption{
		WithAuditLogStore(logStore),
		WithAlertRuleStore(ruleStore),
		WithAlertStore(alertStore),
	}
	return &Handler{svc: NewService(append(base, opts...)...)}
}

// RecordAuditLog records a single audit log entry.
func (h *Handler) RecordAuditLog(
	ctx context.Context,
	req *pb.RecordAuditLogRequest,
	rsp *pb.RecordAuditLogResponse,
) error {
	result, err := h.svc.RecordAuditLog(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchRecordAuditLogs records multiple audit log entries in one request.
func (h *Handler) BatchRecordAuditLogs(
	ctx context.Context,
	req *pb.BatchRecordAuditLogsRequest,
	rsp *pb.BatchRecordAuditLogsResponse,
) error {
	result, err := h.svc.BatchRecordAuditLogs(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListAuditLogs lists audit logs that match the request filters.
func (h *Handler) ListAuditLogs(
	ctx context.Context,
	req *pb.ListAuditLogsRequest,
	rsp *pb.ListAuditLogsResponse,
) error {
	result, err := h.svc.ListAuditLogs(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetAuditLog returns a single audit log by ID.
func (h *Handler) GetAuditLog(ctx context.Context, req *pb.GetAuditLogRequest, rsp *pb.GetAuditLogResponse) error {
	result, err := h.svc.GetAuditLog(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetResourceHistory returns audit history for a specific resource.
func (h *Handler) GetResourceHistory(
	ctx context.Context,
	req *pb.GetResourceHistoryRequest,
	rsp *pb.GetResourceHistoryResponse,
) error {
	result, err := h.svc.GetResourceHistory(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExportAuditLogs exports audit logs in the requested format.
func (h *Handler) ExportAuditLogs(
	ctx context.Context,
	req *pb.ExportAuditLogsRequest,
	stream pb.AuditService_ExportAuditLogsStream,
) error {
	resp, err := h.svc.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{
		SpaceId:   req.GetSpaceId(),
		StartTime: req.GetStartTime(),
		EndTime:   req.GetEndTime(),
		Page:      1,
		PageSize:  1000,
		SortBy:    "created_at",
		SortOrder: "desc",
	})
	if err != nil {
		return err
	}

	format := req.GetFormat()
	if format == "" {
		format = "json"
	}

	var payload []byte
	switch format {
	case "json":
		payload, err = json.Marshal(resp.GetLogs())
	case "csv":
		payload, err = renderAuditLogsCSV(resp.GetLogs(), req.GetFields())
	default:
		return fmt.Errorf("unsupported export format: %s", format)
	}
	if err != nil {
		return err
	}

	return stream.Send(&pb.ExportAuditLogsResponse{
		Data:         payload,
		IsComplete:   true,
		TotalRecords: int32(len(resp.GetLogs())),
	})
}

// GetAuditStatistics returns aggregated audit statistics for the given range.
func (h *Handler) GetAuditStatistics(
	ctx context.Context,
	req *pb.GetAuditStatisticsRequest,
	rsp *pb.GetAuditStatisticsResponse,
) error {
	result, err := h.svc.GetAuditStatistics(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateAlertRule creates a new audit alert rule.
func (h *Handler) CreateAlertRule(
	ctx context.Context,
	req *pb.CreateAlertRuleRequest,
	rsp *pb.CreateAlertRuleResponse,
) error {
	result, err := h.svc.CreateAlertRule(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateAlertRule updates an existing audit alert rule.
func (h *Handler) UpdateAlertRule(
	ctx context.Context,
	req *pb.UpdateAlertRuleRequest,
	rsp *pb.UpdateAlertRuleResponse,
) error {
	result, err := h.svc.UpdateAlertRule(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteAlertRule deletes an audit alert rule.
func (h *Handler) DeleteAlertRule(ctx context.Context, req *pb.DeleteAlertRuleRequest, rsp *emptypb.Empty) error {
	return h.svc.DeleteAlertRule(ctx, req)
}

// GetAlertRule returns an audit alert rule by ID.
func (h *Handler) GetAlertRule(ctx context.Context, req *pb.GetAlertRuleRequest, rsp *pb.GetAlertRuleResponse) error {
	result, err := h.svc.GetAlertRule(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListAlertRules lists audit alert rules that match the request filters.
func (h *Handler) ListAlertRules(
	ctx context.Context,
	req *pb.ListAlertRulesRequest,
	rsp *pb.ListAlertRulesResponse,
) error {
	result, err := h.svc.ListAlertRules(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// EnableAlertRule enables an audit alert rule.
func (h *Handler) EnableAlertRule(
	ctx context.Context,
	req *pb.EnableAlertRuleRequest,
	rsp *pb.EnableAlertRuleResponse,
) error {
	result, err := h.svc.EnableAlertRule(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DisableAlertRule disables an audit alert rule.
func (h *Handler) DisableAlertRule(
	ctx context.Context,
	req *pb.DisableAlertRuleRequest,
	rsp *pb.DisableAlertRuleResponse,
) error {
	result, err := h.svc.DisableAlertRule(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListAlerts lists triggered alerts that match the request filters.
func (h *Handler) ListAlerts(ctx context.Context, req *pb.ListAlertsRequest, rsp *pb.ListAlertsResponse) error {
	result, err := h.svc.ListAlerts(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetAlert returns a single alert by ID.
func (h *Handler) GetAlert(ctx context.Context, req *pb.GetAlertRequest, rsp *pb.GetAlertResponse) error {
	result, err := h.svc.GetAlert(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// AcknowledgeAlert acknowledges a pending alert.
func (h *Handler) AcknowledgeAlert(
	ctx context.Context,
	req *pb.AcknowledgeAlertRequest,
	rsp *pb.AcknowledgeAlertResponse,
) error {
	result, err := h.svc.AcknowledgeAlert(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ResolveAlert resolves an alert with an optional note.
func (h *Handler) ResolveAlert(ctx context.Context, req *pb.ResolveAlertRequest, rsp *pb.ResolveAlertResponse) error {
	result, err := h.svc.ResolveAlert(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
