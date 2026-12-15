// Package audithelper provides package functionality.
package audithelper

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type stubGRPCClient struct {
	mu    sync.Mutex
	calls []*pb.RecordAuditLogRequest
	err   error
	done  chan struct{}
}

func (s *stubGRPCClient) RecordAuditLog(
	ctx context.Context,
	in *pb.RecordAuditLogRequest,
	_ ...grpc.CallOption,
) (*pb.RecordAuditLogResponse, error) {
	s.mu.Lock()
	s.calls = append(s.calls, in)
	s.mu.Unlock()
	if s.done != nil {
		select {
		case s.done <- struct{}{}:
		default:
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	return &pb.RecordAuditLogResponse{}, nil
}

func (s *stubGRPCClient) last() *pb.RecordAuditLogRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) == 0 {
		return nil
	}
	return s.calls[len(s.calls)-1]
}

func TestHelper_Record_CallsGRPCClient(t *testing.T) {
	stub := &stubGRPCClient{done: make(chan struct{}, 1)}
	h := NewHelper(stub, log.NewNop())
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-id", "uid-1",
		"x-user-name", "alice",
	))
	h.Record(ctx, RecordOptions{
		SpaceID: "sp1", Category: "space", Action: "create",
		ResourceType: "space", ResourceID: "sp1", ResourceName: "My",
		Result: "success",
	})
	select {
	case <-stub.done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for async RecordAuditLog")
	}
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "sp1", req.GetSpaceId())
	assert.Equal(t, "space", req.GetCategory())
	assert.Equal(t, "create", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	_, err := uuid.Parse(req.GetRequestId())
	require.NoError(t, err)
	op := req.GetOperator()
	require.NotNil(t, op)
	assert.Equal(t, "uid-1", op.GetUserId())
	assert.Equal(t, "alice", op.GetUsername())
}

func TestHelper_Record_SendErrorDoesNotPanic(t *testing.T) {
	stub := &stubGRPCClient{done: make(chan struct{}, 1), err: errors.New("unavailable")}
	h := NewHelper(stub, log.NewNop())
	h.Record(context.Background(), RecordOptions{
		SpaceID: "s", Category: "space", Action: "create",
		ResourceType: "space", ResourceID: "s", ResourceName: "n",
		Result: "success",
	})
	select {
	case <-stub.done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
}

func TestHelper_Record_NilHelperNoPanic(t *testing.T) {
	var h *Helper
	assert.NotPanics(t, func() {
		h.Record(context.Background(), RecordOptions{})
	})
}

func TestHelper_Record_NilClientNoPanic(t *testing.T) {
	h := &Helper{logger: log.NewNop()}
	assert.NotPanics(t, func() {
		h.Record(context.Background(), RecordOptions{SpaceID: "s", Result: "success"})
	})
}

func TestBuildRecordRequest_OptionsToProto(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-id", "u",
		"x-user-display-name", "显示",
		"x-real-ip", "10.0.0.1",
		"user-agent", "test-agent",
	))
	req, err := buildRecordRequest(ctx, RecordOptions{
		SpaceID: "sp", Category: "environment", Action: "update",
		ResourceType: "environment", ResourceID: "e1", ResourceName: "Env",
		Result:       "failed",
		ErrorCode:    "E1",
		ErrorMessage: "boom",
		BeforeState:  map[string]any{"name": "a"},
		AfterState:   map[string]any{"name": "b"},
		DurationMS:   12,
		IsSensitive:  true,
		Metadata:     map[string]any{"k": "v"},
		Labels:       map[string]string{"environment_id": "e1"},
	})
	require.NoError(t, err)
	assert.Equal(t, "sp", req.GetSpaceId())
	assert.Equal(t, "environment", req.GetCategory())
	assert.Equal(t, "update", req.GetAction())
	assert.Equal(t, "failed", req.GetResult())
	assert.Equal(t, "E1", req.GetErrorCode())
	assert.Equal(t, "boom", req.GetErrorMessage())
	assert.Equal(t, int32(12), req.GetDurationMs())
	assert.True(t, req.GetIsSensitive())
	assert.Equal(t, "e1", req.GetLabels()["environment_id"])
	require.NotNil(t, req.GetBeforeState())
	require.NotNil(t, req.GetAfterState())
	assert.Equal(t, "a", req.GetBeforeState().GetFields()["name"].GetStringValue())
	assert.Equal(t, "b", req.GetAfterState().GetFields()["name"].GetStringValue())
	require.NotNil(t, req.GetMetadata())
	assert.Equal(t, "v", req.GetMetadata().GetFields()["k"].GetStringValue())
	op := req.GetOperator()
	require.NotNil(t, op)
	assert.Equal(t, "u", op.GetUserId())
	assert.Equal(t, "显示", op.GetDisplayName())
	assert.Equal(t, "10.0.0.1", op.GetIpAddress())
	assert.Equal(t, "test-agent", op.GetUserAgent())
}

func TestBuildRecordRequest_ForwardedUserAgentAndDuration(t *testing.T) {
	startMS := time.Now().Add(-50 * time.Millisecond).UnixMilli()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"grpcgateway-user-agent", "Mozilla/5.0 Chrome/120.0",
		"user-agent", "grpc-go/1.80.0",
		"x-request-start-ms", strconv.FormatInt(startMS, 10),
	))
	req, err := buildRecordRequest(ctx, RecordOptions{
		SpaceID: "sp", Category: "environment", Action: "create", Result: "success",
	})
	require.NoError(t, err)
	assert.Equal(t, "Mozilla/5.0 Chrome/120.0", req.GetOperator().GetUserAgent())
	assert.GreaterOrEqual(t, req.GetDurationMs(), int32(40))
}

func TestExtractOperator_FromIncomingMetadata(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-id", "id-9",
		"x-user-name", "bob",
	))
	op := extractOperator(ctx)
	require.NotNil(t, op)
	assert.Equal(t, "id-9", op.GetUserId())
	assert.Equal(t, "bob", op.GetUsername())
}

func TestFilterEmptyLabels_OmitsEmptyValues(t *testing.T) {
	labels := FilterEmptyLabels(map[string]string{
		LabelEnvironmentID: "env-1",
		LabelTaskID:        "",
		LabelDeleteTaskID:  "task-del",
	})

	require.Len(t, labels, 2)
	assert.Equal(t, "env-1", labels[LabelEnvironmentID])
	assert.Equal(t, "task-del", labels[LabelDeleteTaskID])
	_, ok := labels[LabelTaskID]
	assert.False(t, ok)
}
