// Package plugin provides package functionality.
package plugin

import (
	"context"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// ContextKey 定义上下文键类型
type ContextKey string

const (
	// RequestIDKey 请求 ID 上下文键
	RequestIDKey ContextKey = "request_id"
	// MetadataRequestIDKey 元数据中的请求 ID 键
	MetadataRequestIDKey = "x-request-id"
)

// GetRequestID 从上下文获取请求 ID
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(RequestIDKey).(string); ok {
		return id
	}

	// 尝试从 gRPC 元数据获取
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if values := md.Get(MetadataRequestIDKey); len(values) > 0 {
			return values[0]
		}
	}

	return ""
}

// WithRequestID 将请求 ID 添加到上下文
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, RequestIDKey, requestID)
}

// GenerateRequestID 生成新的请求 ID
func GenerateRequestID() string {
	return uuid.New().String()
}

// RequestIDUnaryInterceptor 创建 gRPC 一元请求 ID 拦截器
func RequestIDUnaryInterceptor(logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		// 获取或生成请求 ID
		requestID := GetRequestID(ctx)
		if requestID == "" {
			requestID = GenerateRequestID()
		}

		// 添加到上下文
		ctx = WithRequestID(ctx, requestID)

		// 添加到响应元数据
		if err := grpc.SetHeader(ctx, metadata.Pairs(MetadataRequestIDKey, requestID)); err != nil {
			logger.Warn("failed to set request_id header", zap.Error(err))
		}

		// 记录请求开始日志
		logger.Debug("request started",
			zap.String("request_id", requestID),
			zap.String("method", info.FullMethod),
		)

		// 调用处理器
		resp, err := handler(ctx, req)

		// 记录请求结束日志
		if err != nil {
			logger.Error("request failed",
				zap.String("request_id", requestID),
				zap.String("method", info.FullMethod),
				zap.Error(err),
			)
		} else {
			logger.Debug("request completed",
				zap.String("request_id", requestID),
				zap.String("method", info.FullMethod),
			)
		}

		return resp, err
	}
}

// RequestIDStreamInterceptor 创建 gRPC 流请求 ID 拦截器
func RequestIDStreamInterceptor(logger *zap.Logger) grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		// 获取或生成请求 ID
		ctx := ss.Context()
		requestID := GetRequestID(ctx)
		if requestID == "" {
			requestID = GenerateRequestID()
		}

		// 添加到响应元数据
		if err := grpc.SetHeader(ctx, metadata.Pairs(MetadataRequestIDKey, requestID)); err != nil {
			logger.Warn("failed to set request_id header", zap.Error(err))
		}

		// 包装 ServerStream 以传递新上下文
		wrappedStream := &requestIDServerStream{
			ServerStream: ss,
			ctx:          WithRequestID(ctx, requestID),
		}

		// 记录流开始日志
		logger.Debug("stream started",
			zap.String("request_id", requestID),
			zap.String("method", info.FullMethod),
		)

		// 调用处理器
		err := handler(srv, wrappedStream)

		// 记录流结束日志
		if err != nil {
			logger.Error("stream failed",
				zap.String("request_id", requestID),
				zap.String("method", info.FullMethod),
				zap.Error(err),
			)
		} else {
			logger.Debug("stream completed",
				zap.String("request_id", requestID),
				zap.String("method", info.FullMethod),
			)
		}

		return err
	}
}

// requestIDServerStream 包装 ServerStream 以支持自定义上下文
type requestIDServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

// Context 返回包含请求 ID 的上下文
func (s *requestIDServerStream) Context() context.Context {
	return s.ctx
}

// LoggerWithRequestID 创建带请求 ID 的 logger
func LoggerWithRequestID(ctx context.Context, logger *zap.Logger) *zap.Logger {
	requestID := GetRequestID(ctx)
	if requestID == "" {
		return logger
	}
	return logger.With(zap.String("request_id", requestID))
}
