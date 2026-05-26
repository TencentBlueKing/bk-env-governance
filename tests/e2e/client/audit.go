// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// AuditClient handles audit APIs.
type AuditClient struct {
	client *Client
}

// ListLogs lists audit logs for a space.
func (a *AuditClient) ListLogs(ctx context.Context, spaceID string) (*Response, error) {
	return a.client.DoJSON(ctx, "GET", "/api/v1/audit/logs?spaceId="+spaceID+"&page=1&pageSize=20", nil)
}

// RecordLog creates an audit log entry.
func (a *AuditClient) RecordLog(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return a.client.DoJSON(ctx, "POST", "/api/v1/audit/logs", payload)
}

// ListAlerts lists audit alerts.
func (a *AuditClient) ListAlerts(ctx context.Context) (*Response, error) {
	return a.client.DoJSON(ctx, "GET", "/api/v1/audit/alerts?page=1&pageSize=20", nil)
}

// CreateAlertRule creates an audit alert rule.
func (a *AuditClient) CreateAlertRule(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return a.client.DoJSON(ctx, "POST", "/api/v1/audit/alert-rules", payload)
}

// ListAlertRules lists audit alert rules with pagination.
func (a *AuditClient) ListAlertRules(ctx context.Context, page, pageSize int) (*Response, error) {
	return a.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/audit/alert-rules?page=%d&pageSize=%d", page, pageSize), nil)
}
