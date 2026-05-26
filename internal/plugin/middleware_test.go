// Package plugin provides package functionality.
package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestGenerateRequestID(t *testing.T) {
	id1 := GenerateRequestID()
	id2 := GenerateRequestID()

	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2, "每次生成的 ID 应该不同")
	assert.Len(t, id1, 36, "UUID 长度应为 36")
}

func TestWithRequestID(t *testing.T) {
	ctx := context.Background()
	requestID := "test-request-id-123"

	newCtx := WithRequestID(ctx, requestID)

	// 验证可以从上下文获取
	gotID := newCtx.Value(RequestIDKey)
	assert.Equal(t, requestID, gotID)
}

func TestGetRequestID_FromContext(t *testing.T) {
	ctx := context.Background()
	requestID := "test-request-id-456"
	ctx = WithRequestID(ctx, requestID)

	gotID := GetRequestID(ctx)
	assert.Equal(t, requestID, gotID)
}

func TestGetRequestID_FromMetadata(t *testing.T) {
	requestID := "metadata-request-id-789"
	md := metadata.New(map[string]string{
		MetadataRequestIDKey: requestID,
	})
	ctx := metadata.NewIncomingContext(context.Background(), md)

	gotID := GetRequestID(ctx)
	assert.Equal(t, requestID, gotID)
}

func TestGetRequestID_Empty(t *testing.T) {
	ctx := context.Background()
	gotID := GetRequestID(ctx)
	assert.Empty(t, gotID)
}

func TestGetRequestID_ContextPrecedence(t *testing.T) {
	// 当上下文和元数据都有时，上下文优先
	contextID := "context-id"
	metadataID := "metadata-id"

	md := metadata.New(map[string]string{
		MetadataRequestIDKey: metadataID,
	})
	ctx := metadata.NewIncomingContext(context.Background(), md)
	ctx = WithRequestID(ctx, contextID)

	gotID := GetRequestID(ctx)
	assert.Equal(t, contextID, gotID)
}

func TestLoggerWithRequestID(t *testing.T) {
	logger := zap.NewNop()

	// 无请求 ID 时返回原 logger
	ctx := context.Background()
	newLogger := LoggerWithRequestID(ctx, logger)
	assert.NotNil(t, newLogger)

	// 有请求 ID 时返回带字段的 logger
	ctx = WithRequestID(ctx, "test-id")
	newLogger = LoggerWithRequestID(ctx, logger)
	assert.NotNil(t, newLogger)
}

func TestRequestIDUnaryInterceptor(t *testing.T) {
	logger := zap.NewNop()
	interceptor := RequestIDUnaryInterceptor(logger)

	assert.NotNil(t, interceptor)
}

func TestRequestIDUnaryInterceptor_GeneratesAndPassesID(t *testing.T) {
	logger := zap.NewNop()
	interceptor := RequestIDUnaryInterceptor(logger)
	ctx := context.Background()
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Method"}
	var captured string
	resp, err := interceptor(ctx, struct{}{}, info, func(c context.Context, req interface{}) (interface{}, error) {
		captured = GetRequestID(c)
		assert.Equal(t, struct{}{}, req)
		return "ok", nil
	})
	require.NoError(t, err)
	assert.Equal(t, "ok", resp)
	assert.NotEmpty(t, captured)
}

func TestRequestIDUnaryInterceptor_ReusesMetadataID(t *testing.T) {
	logger := zap.NewNop()
	interceptor := RequestIDUnaryInterceptor(logger)
	md := metadata.Pairs(MetadataRequestIDKey, "from-metadata")
	ctx := metadata.NewIncomingContext(context.Background(), md)
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Method"}
	var captured string
	_, err := interceptor(ctx, nil, info, func(c context.Context, _ interface{}) (interface{}, error) {
		captured = GetRequestID(c)
		return nil, nil
	})
	require.NoError(t, err)
	assert.Equal(t, "from-metadata", captured)
}

func TestRequestIDUnaryInterceptor_HandlerError(t *testing.T) {
	logger := zap.NewNop()
	interceptor := RequestIDUnaryInterceptor(logger)
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Method"}
	boom := errors.New("handler failed")
	_, err := interceptor(context.Background(), nil, info, func(context.Context, interface{}) (interface{}, error) {
		return nil, boom
	})
	require.ErrorIs(t, err, boom)
}

func TestRequestIDStreamInterceptor(t *testing.T) {
	logger := zap.NewNop()
	interceptor := RequestIDStreamInterceptor(logger)

	assert.NotNil(t, interceptor)
}

func TestRequestIDServerStream_Context(t *testing.T) {
	ctx := WithRequestID(context.Background(), "stream-id")
	stream := &requestIDServerStream{
		ctx: ctx,
	}

	gotCtx := stream.Context()
	assert.Equal(t, ctx, gotCtx)
}
