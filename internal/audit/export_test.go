// Package audit provides package functionality.
package audit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestRenderAuditLogsCSV_DefaultFields(t *testing.T) {
	t.Parallel()

	ts := timestamppb.New(time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC))
	log := &pb.AuditLog{
		Id:           "1",
		SpaceId:      "s1",
		Action:       "create",
		ResourceType: "env",
		ResourceName: "e1",
		Result:       "success",
		DurationMs:   42,
		IsSensitive:  true,
		CreatedAt:    ts,
		Operator:     &pb.Operator{UserId: "u1", Username: "alice", DisplayName: "Alice", IpAddress: "127.0.0.10"},
	}

	out, err := renderAuditLogsCSV([]*pb.AuditLog{log}, nil)
	require.NoError(t, err)
	assert.Contains(t, string(out), "created_at")
	assert.Contains(t, string(out), "alice")
	assert.Contains(t, string(out), "2024-06-01T12:00:00Z")
}

func TestRenderAuditLogsCSV_CustomFieldsAndNilLog(t *testing.T) {
	t.Parallel()

	out, err := renderAuditLogsCSV(
		[]*pb.AuditLog{nil, {Id: "9", TraceId: "t1"}},
		[]string{"id", "trace_id", "operator.user_id", "unknown_col"},
	)
	require.NoError(t, err)
	s := string(out)
	assert.Contains(t, s, "id")
	assert.Contains(t, s, "9")
	assert.Contains(t, s, "t1")
}

func TestExtractAuditField_Cases(t *testing.T) {
	t.Parallel()

	ts := timestamppb.New(time.Unix(0, 0).UTC())
	log := &pb.AuditLog{
		Id: "1", SpaceId: "s", RequestId: "r", TraceId: "tr",
		Category: "c", Action: "a", ResourceType: "rt", ResourceId: "rid", ResourceName: "rn",
		Result: "ok", DurationMs: 3, IsSensitive: false, CreatedAt: ts,
		Operator: &pb.Operator{UserId: "u", Username: "un", DisplayName: "dn", IpAddress: "127.0.0.11"},
	}

	assert.Equal(t, "", extractAuditField(nil, "id"))
	assert.Equal(t, "1", extractAuditField(log, "ID")) // case insensitive
	assert.Equal(t, "false", extractAuditField(log, "is_sensitive"))
	assert.Equal(t, "true", extractAuditField(&pb.AuditLog{IsSensitive: true}, "is_sensitive"))
	assert.Equal(t, "", extractAuditField(&pb.AuditLog{}, "operator.username"))
	assert.Equal(t, "1970-01-01T00:00:00Z", extractAuditField(log, "created_at"))
	assert.Equal(t, "", extractAuditField(&pb.AuditLog{}, "created_at"))
}

func TestFormatTimestamp(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", formatTimestamp(nil))
	ts := timestamppb.New(time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("CET", 3600)))
	assert.Contains(t, formatTimestamp(ts), "2025-01-02")
}
