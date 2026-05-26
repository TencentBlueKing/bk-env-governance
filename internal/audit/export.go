// Package audit provides package functionality.
package audit

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func renderAuditLogsCSV(logs []*pb.AuditLog, fields []string) ([]byte, error) {
	if len(fields) == 0 {
		fields = []string{"created_at", "action", "resource_type", "resource_name", "operator.username", "result"}
	}

	buf := &bytes.Buffer{}
	writer := csv.NewWriter(buf)
	if err := writer.Write(fields); err != nil {
		return nil, err
	}

	for _, log := range logs {
		row := make([]string, 0, len(fields))
		for _, field := range fields {
			row = append(row, extractAuditField(log, field))
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func extractAuditField(log *pb.AuditLog, field string) string {
	if log == nil {
		return ""
	}
	switch strings.ToLower(field) {
	case "id":
		return log.GetId()
	case "space_id":
		return log.GetSpaceId()
	case "request_id":
		return log.GetRequestId()
	case "trace_id":
		return log.GetTraceId()
	case "category":
		return log.GetCategory()
	case "action":
		return log.GetAction()
	case "resource_type":
		return log.GetResourceType()
	case "resource_id":
		return log.GetResourceId()
	case "resource_name":
		return log.GetResourceName()
	case "result":
		return log.GetResult()
	case "duration_ms":
		return fmt.Sprintf("%d", log.GetDurationMs())
	case "is_sensitive":
		if log.GetIsSensitive() {
			return "true"
		}
		return "false"
	case "created_at":
		return formatTimestamp(log.GetCreatedAt())
	case "operator.user_id":
		if log.GetOperator() == nil {
			return ""
		}
		return log.GetOperator().GetUserId()
	case "operator.username":
		if log.GetOperator() == nil {
			return ""
		}
		return log.GetOperator().GetUsername()
	case "operator.display_name":
		if log.GetOperator() == nil {
			return ""
		}
		return log.GetOperator().GetDisplayName()
	case "operator.ip_address":
		if log.GetOperator() == nil {
			return ""
		}
		return log.GetOperator().GetIpAddress()
	default:
		return ""
	}
}

func formatTimestamp(ts *timestamppb.Timestamp) string {
	if ts == nil {
		return ""
	}
	return ts.AsTime().Format(time.RFC3339)
}
