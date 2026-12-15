// Package server provides HTTP and gRPC server utilities.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/log"
)

// systemName is the system identifier used in error responses.
const systemName = "bk-env-governance"

// rpcErrorRegex matches "rpc error: code = CodeName desc = message"
var rpcErrorRegex = regexp.MustCompile(`rpc error: code = (\w+) desc = (.+)`)

// serviceCodeRegex matches service-level error codes like "ENV-VAL-002", "SPC-NF-001", "PLG-VAL-001".
var serviceCodeRegex = regexp.MustCompile(`^(\[?)([A-Z]{2,4}-[A-Z]+-\d{3})\]?[:\s]?\s*(.*)$`)

// GatewayRegisterFunc is a function type for registering gRPC-Gateway handlers
type GatewayRegisterFunc func(ctx context.Context, mux *runtime.ServeMux, endpoint string, opts []grpc.DialOption) error

// HTTPServerConfig contains configuration for the HTTP server
type HTTPServerConfig struct {
	Address      string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// DefaultHTTPServerConfig returns the default HTTP server configuration
func DefaultHTTPServerConfig(address string) HTTPServerConfig {
	return HTTPServerConfig{
		Address:      address,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

// HTTPGatewayServer wraps an HTTP server that serves gRPC-Gateway handlers
type HTTPGatewayServer struct {
	server *http.Server
	logger log.Logger
}

// NewHTTPGatewayServer creates a new HTTP Gateway server
func NewHTTPGatewayServer(
	ctx context.Context,
	httpAddr string,
	grpcAddr string,
	registerFuncs []GatewayRegisterFunc,
	logger log.Logger,
) (*HTTPGatewayServer, error) {
	return NewHTTPGatewayServerWithConfig(ctx, DefaultHTTPServerConfig(httpAddr), grpcAddr, registerFuncs, logger)
}

// grpcCodeToHTTPStatus maps gRPC codes to HTTP status codes.
func grpcCodeToHTTPStatus(code codes.Code) int {
	switch code {
	case codes.OK:
		return http.StatusOK
	case codes.Canceled:
		return http.StatusRequestTimeout
	case codes.Unknown:
		return http.StatusInternalServerError
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists:
		return http.StatusConflict
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests
	case codes.FailedPrecondition:
		return http.StatusPreconditionFailed
	case codes.Aborted:
		return http.StatusConflict
	case codes.OutOfRange:
		return http.StatusBadRequest
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Internal:
		return http.StatusInternalServerError
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DataLoss:
		return http.StatusInternalServerError
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}

// parseGRPCCodeFromMessage extracts gRPC code from wrapped error message.
// Handles messages like "rpc error: code = FailedPrecondition desc = ..."
func parseGRPCCodeFromMessage(msg string) (codes.Code, string) {
	matches := rpcErrorRegex.FindStringSubmatch(msg)
	if len(matches) == 3 {
		codeName := matches[1]
		desc := matches[2]

		// Map code name to codes.Code
		codeMap := map[string]codes.Code{
			"OK":                 codes.OK,
			"Canceled":           codes.Canceled,
			"Unknown":            codes.Unknown,
			"InvalidArgument":    codes.InvalidArgument,
			"DeadlineExceeded":   codes.DeadlineExceeded,
			"NotFound":           codes.NotFound,
			"AlreadyExists":      codes.AlreadyExists,
			"PermissionDenied":   codes.PermissionDenied,
			"ResourceExhausted":  codes.ResourceExhausted,
			"FailedPrecondition": codes.FailedPrecondition,
			"Aborted":            codes.Aborted,
			"OutOfRange":         codes.OutOfRange,
			"Unimplemented":      codes.Unimplemented,
			"Internal":           codes.Internal,
			"Unavailable":        codes.Unavailable,
			"DataLoss":           codes.DataLoss,
			"Unauthenticated":    codes.Unauthenticated,
		}

		if code, ok := codeMap[codeName]; ok {
			return code, desc
		}
	}
	return codes.Unknown, msg
}

// grpcCodeToBKErrorCode maps gRPC status codes to BlueKing error code strings.
func grpcCodeToBKErrorCode(code codes.Code) string {
	switch code {
	case codes.InvalidArgument, codes.OutOfRange:
		return "INVALID_ARGUMENT"
	case codes.Unauthenticated:
		return "UNAUTHENTICATED"
	case codes.PermissionDenied:
		return "PERMISSION_DENIED"
	case codes.NotFound:
		return "NOT_FOUND"
	case codes.AlreadyExists:
		return "ALREADY_EXISTS"
	case codes.Aborted:
		return "ABORTED"
	case codes.FailedPrecondition:
		return "FAILED_PRECONDITION"
	case codes.ResourceExhausted:
		return "RESOURCE_EXHAUSTED"
	case codes.Canceled:
		return "CANCELLED"
	case codes.Unimplemented:
		return "UNIMPLEMENTED"
	case codes.Unavailable:
		return "UNAVAILABLE"
	case codes.DeadlineExceeded:
		return "DEADLINE_EXCEEDED"
	case codes.DataLoss:
		return "DATA_LOSS"
	default:
		return "INTERNAL"
	}
}

// errorDetail represents a service-level error detail entry.
type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// bkErrorResponse represents the BlueKing standard error response.
type bkErrorResponse struct {
	Error bkError `json:"error"`
}

// bkError represents the error object inside a BlueKing error response.
type bkError struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	System  string        `json:"system"`
	Details []errorDetail `json:"details,omitempty"`
}

// parseServiceCode extracts a service-level error code and user message from an error message.
// It handles formats like:
//   - "ENV-VAL-002: 环境名称不能为空"
//   - "[PLG-NF-001] 插件 'xxx' 不存在"
//   - "[PLG-NF-001] 插件 'xxx' 不存在: some cause"
func parseServiceCode(msg string) (code string, userMessage string, ok bool) {
	matches := serviceCodeRegex.FindStringSubmatch(msg)
	if len(matches) >= 4 {
		return matches[2], matches[3], true
	}
	return "", "", false
}

// CustomErrorHandler handles gRPC errors and maps them to proper HTTP status codes
// using the BlueKing standard error response format.
func CustomErrorHandler(
	ctx context.Context,
	mux *runtime.ServeMux,
	marshaler runtime.Marshaler,
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	st, ok := status.FromError(err)
	if !ok {
		st = status.New(codes.Unknown, err.Error())
	}

	// If code is Unknown, try to parse from message (for wrapped errors)
	grpcCode := st.Code()
	message := st.Message()
	if grpcCode == codes.Unknown {
		grpcCode, message = parseGRPCCodeFromMessage(message)
	}

	httpStatus := grpcCodeToHTTPStatus(grpcCode)
	bkCode := grpcCodeToBKErrorCode(grpcCode)

	resp := bkErrorResponse{
		Error: bkError{
			Code:    bkCode,
			Message: message,
			System:  systemName,
		},
	}

	// Try to extract service-level error code from message for details
	if svcCode, userMsg, found := parseServiceCode(message); found {
		if strings.TrimSpace(userMsg) == "" {
			userMsg = message
		}
		resp.Error.Details = []errorDetail{
			{Code: svcCode, Message: userMsg},
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(resp)
}

// NewHTTPGatewayServerWithConfig creates a new HTTP Gateway server with custom configuration
func NewHTTPGatewayServerWithConfig(
	ctx context.Context,
	cfg HTTPServerConfig,
	grpcAddr string,
	registerFuncs []GatewayRegisterFunc,
	logger log.Logger,
) (*HTTPGatewayServer, error) {
	// Create gRPC-Gateway mux with custom error handler and data wrapper marshaler
	mux := runtime.NewServeMux(
		runtime.WithErrorHandler(CustomErrorHandler),
		runtime.WithMarshalerOption(runtime.MIMEWildcard, NewDataWrapperMarshaler()),
	)
	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}

	// Register all gateway handlers
	for i, registerFunc := range registerFuncs {
		if err := registerFunc(ctx, mux, grpcAddr, opts); err != nil {
			return nil, fmt.Errorf("failed to register gateway handler %d: %w", i, err)
		}
	}

	// Create HTTP server
	server := &http.Server{
		Addr:         cfg.Address,
		Handler:      mux,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	return &HTTPGatewayServer{
		server: server,
		logger: logger,
	}, nil
}

// Start starts the HTTP server in a goroutine
func (s *HTTPGatewayServer) Start() {
	go func() {
		s.logger.Info("starting HTTP gateway server", log.String("address", s.server.Addr))
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.logger.Error("HTTP gateway server error", log.Error(err))
		}
	}()
}

// Shutdown gracefully shuts down the HTTP server
func (s *HTTPGatewayServer) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down HTTP gateway server")
	return s.server.Shutdown(ctx)
}

// Address returns the server's listening address
func (s *HTTPGatewayServer) Address() string {
	return s.server.Addr
}

// StartHTTPGateway is a convenience function that starts an HTTP gateway server
// and returns a shutdown function
func StartHTTPGateway(
	ctx context.Context,
	httpAddr string,
	grpcAddr string,
	registerFuncs []GatewayRegisterFunc,
	logger log.Logger,
) (shutdownFunc func(context.Context) error, err error) {
	server, err := NewHTTPGatewayServer(ctx, httpAddr, grpcAddr, registerFuncs, logger)
	if err != nil {
		return nil, err
	}

	server.Start()
	return server.Shutdown, nil
}

// GRPCStatus 返回错误的原始 gRPC 状态码与描述。
// 当下游为 go-micro gRPC 服务时，原 status 会被包成 codes.Unknown 并将原码写入消息
// 「rpc error: code = X desc = ...」；本函数会解包还原原始 code 与 desc，供上游服务透传错误码。
func GRPCStatus(err error) (codes.Code, string) {
	if err == nil {
		return codes.OK, ""
	}
	st, ok := status.FromError(err)
	if !ok {
		return codes.Unknown, err.Error()
	}
	if st.Code() != codes.Unknown {
		return st.Code(), st.Message()
	}
	return parseGRPCCodeFromMessage(st.Message())
}

// GRPCCode 返回错误的 gRPC 状态码。go-micro gRPC 服务端会把 handler 返回的 status 错误包成 Unknown，
// 原状态码只保留在消息「rpc error: code = X desc = ...」里，此时从消息中解析（取最外层）。
// 原生 gRPC 客户端调用 environment-server 等 go-micro 服务时，应使用本函数而非 status.Code 判断错误类型。
func GRPCCode(err error) codes.Code {
	code, _ := GRPCStatus(err)
	return code
}
