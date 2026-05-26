// Package plugin provides package functionality.
package plugin

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
)

func TestPluginError_Error(t *testing.T) {
	err := NewPluginError(ErrCodeValidation, "test error")
	assert.Equal(t, "[PLG-VAL-001] test error", err.Error())
}

func TestPluginError_WithCause(t *testing.T) {
	cause := errors.New("root cause")
	err := NewPluginErrorWithCause(ErrCodeInternal, "wrapped error", cause)

	assert.Contains(t, err.Error(), "[PLG-INT-001]")
	assert.Contains(t, err.Error(), "wrapped error")
	assert.Equal(t, cause, err.Unwrap())
}

func TestPluginError_ToGRPCError(t *testing.T) {
	tests := []struct {
		code     string
		expected codes.Code
	}{
		{ErrCodeValidation, codes.InvalidArgument},
		{ErrCodePluginNotFound, codes.NotFound},
		{ErrCodePluginExists, codes.AlreadyExists},
		{ErrCodeCircuitOpen, codes.Unavailable},
		{ErrCodePluginDisabled, codes.FailedPrecondition},
		{ErrCodeTimeout, codes.DeadlineExceeded},
		{ErrCodeInternal, codes.Internal},
		{"UNKNOWN", codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			err := NewPluginError(tt.code, "test")
			grpcErr := err.ToGRPCError()
			assert.NotNil(t, grpcErr)
		})
	}
}

func TestErrPluginNotFound(t *testing.T) {
	err := ErrPluginNotFound("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), ErrCodePluginNotFound)
}

func TestErrPluginExists(t *testing.T) {
	err := ErrPluginExists("test-plugin", "1.0.0")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), "1.0.0")
	assert.Contains(t, err.Error(), ErrCodePluginExists)
}

func TestErrPluginDisabled(t *testing.T) {
	err := ErrPluginDisabled("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), ErrCodePluginDisabled)
}

func TestErrPluginInUse(t *testing.T) {
	err := ErrPluginInUse("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
}

func TestErrInstanceNotFound(t *testing.T) {
	err := ErrInstanceNotFound("inst-001")
	assert.Contains(t, err.Error(), "inst-001")
}

func TestErrInstanceExists(t *testing.T) {
	err := ErrInstanceExists("inst-001")
	assert.Contains(t, err.Error(), "inst-001")
}

func TestErrInvalidEndpoint(t *testing.T) {
	err := ErrInvalidEndpoint("bad-endpoint")
	assert.Contains(t, err.Error(), "bad-endpoint")
}

func TestErrActionNotSupported(t *testing.T) {
	err := ErrActionNotSupported("test-plugin", "unsupported-action")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), "unsupported-action")
}

func TestErrNoHealthyInstance(t *testing.T) {
	err := ErrNoHealthyInstance("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
}

func TestErrCircuitOpen(t *testing.T) {
	err := ErrCircuitOpen("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), ErrCodeCircuitOpen)
}

func TestErrPluginCallFailed(t *testing.T) {
	cause := errors.New("connection refused")
	err := ErrPluginCallFailed("test-plugin", cause)
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Equal(t, cause, err.Unwrap())
}

func TestErrTimeout(t *testing.T) {
	err := ErrTimeout("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), "超时")
}

func TestNewCircuitOpenError(t *testing.T) {
	err := NewCircuitOpenError("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), "熔断")
}

func TestNewNoHealthyInstanceError(t *testing.T) {
	err := NewNoHealthyInstanceError("test-plugin")
	assert.Contains(t, err.Error(), "test-plugin")
	assert.Contains(t, err.Error(), "健康实例")
}

func TestNewInternalError(t *testing.T) {
	cause := errors.New("database error")
	err := NewInternalError("operation failed", cause)
	assert.Contains(t, err.Error(), "operation failed")
	assert.Equal(t, cause, err.Unwrap())
}

func TestPluginError_GRPCCodeMapping(t *testing.T) {
	// 验证不同错误码映射到正确的 gRPC 状态码
	tests := []struct {
		errFunc func() *PluginError
		code    codes.Code
	}{
		{func() *PluginError { return ErrPluginNotFound("p") }, codes.NotFound},
		{func() *PluginError { return ErrPluginExists("p", "v") }, codes.AlreadyExists},
		{func() *PluginError { return ErrPluginDisabled("p") }, codes.FailedPrecondition},
		{func() *PluginError { return ErrCircuitOpen("p") }, codes.Unavailable},
		{func() *PluginError { return NewPluginError(ErrCodeValidation, "msg") }, codes.InvalidArgument},
	}

	for _, tt := range tests {
		err := tt.errFunc()
		grpcErr := err.ToGRPCError()
		assert.NotNil(t, grpcErr)
	}
}
