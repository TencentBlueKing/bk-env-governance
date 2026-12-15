// Package audithelper provides helpers for recording audit events.
package audithelper

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
)

// GRPCClient 为审计写入所需的最小 gRPC 客户端面，audit.AuditServiceClient 满足该接口。
type GRPCClient interface {
	RecordAuditLog(
		ctx context.Context,
		in *pb.RecordAuditLogRequest,
		opts ...grpc.CallOption,
	) (*pb.RecordAuditLogResponse, error)
}

// Helper 异步将审计事件发送至 audit-server。
type Helper struct {
	client GRPCClient
	logger log.Logger
}

// NewHelper 构造 Helper；client 可为 audit 服务的 gRPC 客户端。
func NewHelper(client GRPCClient, logger log.Logger) *Helper {
	if logger == nil {
		logger = log.NewNop()
	}
	return &Helper{client: client, logger: logger}
}

// Record 在独立 goroutine 中发送审计日志；失败仅打 Warn，不返回错误。
// nil 接收者或 client 为 nil 时不执行（便于可选注入与测试）。
func (h *Helper) Record(ctx context.Context, opts RecordOptions) {
	if h == nil || h.client == nil {
		return
	}
	req, err := buildRecordRequest(ctx, opts)
	if err != nil {
		h.logger.Warn("audithelper: build record request", log.Error(err))
		return
	}
	go func() {
		_, err := h.client.RecordAuditLog(context.Background(), req)
		if err != nil {
			h.logger.Warn("audithelper: record audit log", log.Error(err))
		}
	}()
}

// RecordSuccess records a successful audit event with optional before/after snapshots.
func (h *Helper) RecordSuccess(ctx context.Context, opts RecordOptions, before, after any) {
	opts.Result = ResultSuccess
	opts.BeforeState = before
	opts.AfterState = after
	h.Record(ctx, opts)
}

// RecordFailure records a failed audit event with optional before/after snapshots.
func (h *Helper) RecordFailure(ctx context.Context, opts RecordOptions, err error, before, after any) {
	opts.Result = ResultFailed
	if err != nil {
		opts.ErrorMessage = err.Error()
	}
	opts.BeforeState = before
	opts.AfterState = after
	h.Record(ctx, opts)
}

// RecordDenied records an authorization-denied audit event.
func (h *Helper) RecordDenied(ctx context.Context, opts RecordOptions, err error) {
	opts.Result = ResultDenied
	if err != nil {
		opts.ErrorMessage = err.Error()
	}
	h.Record(ctx, opts)
}

func buildRecordRequest(ctx context.Context, opts RecordOptions) (*pb.RecordAuditLogRequest, error) {
	before, err := toStruct(opts.BeforeState)
	if err != nil {
		return nil, err
	}
	after, err := toStruct(opts.AfterState)
	if err != nil {
		return nil, err
	}
	meta, err := toStruct(opts.Metadata)
	if err != nil {
		return nil, err
	}
	labels := FilterEmptyLabels(opts.Labels)
	durationMS := opts.DurationMS
	if durationMS == 0 {
		durationMS = extractDurationMS(ctx)
	}
	return &pb.RecordAuditLogRequest{
		SpaceId:      opts.SpaceID,
		RequestId:    uuid.NewString(),
		Category:     opts.Category,
		Action:       opts.Action,
		ResourceType: opts.ResourceType,
		ResourceId:   opts.ResourceID,
		ResourceName: opts.ResourceName,
		Operator:     extractOperator(ctx),
		Result:       opts.Result,
		ErrorCode:    opts.ErrorCode,
		ErrorMessage: opts.ErrorMessage,
		BeforeState:  before,
		AfterState:   after,
		Metadata:     meta,
		DurationMs:   durationMS,
		Labels:       labels,
		IsSensitive:  opts.IsSensitive,
	}, nil
}

func extractOperator(ctx context.Context) *pb.Operator {
	info := auth.GetUserInfo(ctx)
	op := &pb.Operator{
		UserId:      info.UserID,
		Username:    info.Username,
		DisplayName: info.DisplayName,
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return op
	}
	if v := firstMeta(md, "x-real-ip"); v != "" {
		op.IpAddress = v
	} else if v := firstMeta(md, "x-forwarded-for"); v != "" {
		op.IpAddress = strings.TrimSpace(strings.Split(v, ",")[0])
	}
	if v := firstMeta(md, "grpcgateway-user-agent"); v != "" {
		op.UserAgent = v
	} else if v := firstMeta(md, "x-forwarded-user-agent"); v != "" {
		op.UserAgent = v
	} else if v := firstMeta(md, "user-agent"); v != "" {
		op.UserAgent = v
	}
	return op
}

func extractDurationMS(ctx context.Context) int32 {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0
	}
	raw := firstMeta(md, "x-request-start-ms")
	if raw == "" {
		return 0
	}
	startMS, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || startMS <= 0 {
		return 0
	}
	elapsed := time.Now().UnixMilli() - startMS
	if elapsed < 0 {
		return 0
	}
	return int32(elapsed)
}

func firstMeta(md metadata.MD, key string) string {
	if v := md.Get(key); len(v) > 0 {
		return v[0]
	}
	return ""
}

func toStruct(v interface{}) (*structpb.Struct, error) {
	if v == nil {
		return nil, nil
	}
	if s, ok := v.(*structpb.Struct); ok {
		return s, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return structpb.NewStruct(m)
}
