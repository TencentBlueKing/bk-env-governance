package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"time"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/sandboxfiles"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	"github.com/Tencent/bk-env-governance/pkg/server"
	"github.com/google/uuid"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
)

type fileTargetClient interface {
	ResolveInstanceFileTarget(context.Context, *componentpb.ResolveInstanceFileTargetRequest, ...grpc.CallOption) (
		*componentpb.ResolveInstanceFileTargetResponse, error)
}

type fileRunner func(context.Context, *componentpb.ResolveInstanceFileTargetResponse,
	sandboxfiles.Request, io.Reader, io.Writer) error

type instanceFileHandler struct {
	targets fileTargetClient
	audit   audithelper.GRPCClient
	run     fileRunner
	logger  *zap.Logger
}

func (h *instanceFileHandler) register(mux *http.ServeMux) {
	const base = "/api/v1/spaces/{spaceId}/environments/{environmentId}/components/{componentId}/" +
		"instances/{instanceId}/files/"
	for _, op := range []string{"list", "preview", "download", "checksum", "upload"} {
		method := http.MethodGet
		if op == "upload" {
			method = http.MethodPut
		}
		mux.HandleFunc(method+" "+base+op, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				w.Header().Set("Allow", method)
				fileError(w, http.StatusMethodNotAllowed, "不支持该请求方法")
				return
			}
			h.serve(w, r, op)
		})
	}
}

func parseFileRequest(r *http.Request, op string) (sandboxfiles.Request, error) {
	q := r.URL.Query()
	req := sandboxfiles.Request{Operation: op, Path: q.Get("path"), Search: q.Get("search"),
		Algorithm: q.Get("algorithm"), Page: 1, PageSize: 20, Size: r.ContentLength}
	if req.Algorithm == "" {
		req.Algorithm = "md5"
	}
	var err error
	if q.Has("page") {
		req.Page, err = strconv.Atoi(q.Get("page"))
		if err != nil || req.Page < 1 {
			return req, sandboxfiles.ErrInvalid
		}
	}
	if q.Has("pageSize") {
		req.PageSize, err = strconv.Atoi(q.Get("pageSize"))
		if err != nil || req.PageSize < 1 {
			return req, sandboxfiles.ErrInvalid
		}
	}
	if q.Has("overwrite") {
		switch q.Get("overwrite") {
		case "true":
			req.Overwrite = true
		case "false":
		default:
			return req, sandboxfiles.ErrInvalid
		}
	}
	if op == "upload" && q.Has("size") {
		size, err := strconv.ParseInt(q.Get("size"), 10, 64)
		if err != nil || size < 0 || (r.ContentLength >= 0 && size != r.ContentLength) {
			return req, sandboxfiles.ErrInvalid
		}
		req.Size = size
	}
	return req, sandboxfiles.Validate(req)
}

func (h *instanceFileHandler) serve(w http.ResponseWriter, r *http.Request, op string) {
	user, ok := middleware.GetUserFromContext(r.Context())
	if !ok || user == nil || user.BkUID == "" || user.Username == "" {
		fileError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", user.BkUID, "x-user-name", user.Username)
	id := &componentpb.ResolveInstanceFileTargetRequest{
		SpaceId: r.PathValue("spaceId"), EnvironmentId: r.PathValue("environmentId"),
		ComponentId: r.PathValue("componentId"), InstanceId: r.PathValue("instanceId"), Operation: op,
	}
	target, err := h.targets.ResolveInstanceFileTarget(ctx, id)
	if err != nil {
		code, message := server.GRPCStatus(err)
		if code == codes.Internal || code == codes.Unknown || code == codes.Unavailable {
			message = "校验实例或权限失败"
		}
		fileError(w, runtime.HTTPStatusFromCode(code), message)
		return
	}
	req, err := parseFileRequest(r, op)
	if err != nil {
		writeFileOperationError(w, err)
		return
	}
	audit := &auditpb.RecordAuditLogRequest{
		TraceId: uuid.NewString(), SpaceId: target.SpaceId, Category: audithelper.CategoryComponent,
		Action: "file_" + op, ResourceType: audithelper.ResourceTypeComponent,
		ResourceId: target.ComponentId, ResourceName: target.InstanceName,
		Operator: &auditpb.Operator{UserId: user.BkUID, Username: user.Username},
		Labels:   map[string]string{audithelper.LabelEnvironmentID: target.EnvironmentId},
		Metadata: &structpb.Struct{Fields: map[string]*structpb.Value{
			"path": structpb.NewStringValue(req.Path), "overwrite": structpb.NewBoolValue(req.Overwrite),
		}}, IsSensitive: true,
	}
	transfer := op == "download" || op == "upload"
	if transfer && h.record(ctx, audit, "started") != nil {
		fileError(w, http.StatusServiceUnavailable, "审计服务不可用，请稍后重试")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// 目录按页、预览按 256 KiB 限制。审计结果落库后再发回这类小响应。
	var small bytes.Buffer
	stream := &fileStream{writer: &small, remaining: sandboxfiles.MaxPreviewSize}
	var output io.Writer = stream
	switch op {
	case "download":
		w.Header().Set("Content-Type", "application/octet-stream")
		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(req.Path)})
		w.Header().Set("Content-Disposition", disposition)
		stream.writer, stream.remaining = w, sandboxfiles.MaxFileSize
	case "preview":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	case "upload":
		output = io.Discard
	default:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	err = h.run(ctx, target, req, r.Body, output)
	outcome := audithelper.ResultSuccess
	if err != nil {
		outcome = audithelper.ResultFailed
	}
	if recordErr := h.record(context.WithoutCancel(ctx), audit, outcome); recordErr != nil && !transfer && err == nil {
		err = sandboxfiles.ErrUnavailable
	}
	if err != nil {
		// 响应已经开始时中断连接，避免把部分文件作为完整下载返回。
		if op == "download" && stream.started {
			panic(http.ErrAbortHandler)
		}
		writeFileOperationError(w, err)
		return
	}
	if op == "upload" {
		w.WriteHeader(http.StatusNoContent)
	} else if !transfer {
		_, _ = small.WriteTo(w)
	}
}

// record 为每条审计记录分配请求 ID，同一传输的开始和结果共用追踪 ID。
func (h *instanceFileHandler) record(ctx context.Context, event *auditpb.RecordAuditLogRequest, result string) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	event.RequestId = uuid.NewString()
	event.Result = result
	_, err := h.audit.RecordAuditLog(ctx, event)
	if err != nil {
		h.logger.Warn("写入实例文件审计失败", zap.String("trace_id", event.TraceId), zap.Error(err))
	}
	return err
}

type fileStream struct {
	writer    io.Writer
	remaining int64
	started   bool
}

func (s *fileStream) Write(p []byte) (int, error) {
	if int64(len(p)) > s.remaining {
		return 0, sandboxfiles.ErrTooLarge
	}
	n, err := s.writer.Write(p)
	s.remaining -= int64(n)
	s.started = s.started || n > 0
	return n, err
}

func writeFileOperationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sandboxfiles.ErrInvalid):
		fileError(w, 400, "文件路径或请求参数无效")
	case errors.Is(err, sandboxfiles.ErrForbidden):
		fileError(w, 403, "没有权限访问该路径")
	case errors.Is(err, sandboxfiles.ErrNotFound):
		fileError(w, 404, "目录或文件不存在")
	case errors.Is(err, sandboxfiles.ErrConflict):
		fileError(w, 409, "同名文件已存在")
	case errors.Is(err, sandboxfiles.ErrTooLarge):
		fileError(w, 413, "文件超过大小限制")
	case errors.Is(err, context.DeadlineExceeded):
		fileError(w, http.StatusGatewayTimeout, "实例文件操作超时")
	default:
		fileError(w, 503, "实例文件服务不可用，请稍后重试")
	}
}

func fileError(w http.ResponseWriter, code int, msg string) {
	w.Header().Del("Content-Disposition")
	w.Header().Set("Cache-Control", "no-store")
	writeJSONError(w, code, strconv.Itoa(code), msg)
}
