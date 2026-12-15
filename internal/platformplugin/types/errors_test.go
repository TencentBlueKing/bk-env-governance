// Package types provides package functionality.
package types

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPluginError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *PluginError
		expected string
	}{
		{
			name: "error without details",
			err: &PluginError{
				Code:    ErrCodeValidationError,
				Message: "test error",
			},
			expected: "[VALIDATION_ERROR] test error",
		},
		{
			name: "error with details",
			err: &PluginError{
				Code:    ErrCodeInternalError,
				Message: "internal error",
				Details: "something went wrong",
			},
			expected: "[INTERNAL_ERROR] internal error: something went wrong",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.err.Error())
		})
	}
}

func TestNewPluginError(t *testing.T) {
	err := NewPluginError(ErrCodeValidationError, "test message", true)

	assert.Equal(t, ErrCodeValidationError, err.Code)
	assert.Equal(t, "test message", err.Message)
	assert.True(t, err.Retryable)
	assert.Empty(t, err.Details)
}

func TestPluginError_WithDetails(t *testing.T) {
	err := NewPluginError(ErrCodeInternalError, "test message", false)
	err = err.WithDetails("additional details")

	assert.Equal(t, "additional details", err.Details)
}

func TestErrClusterUnreachable(t *testing.T) {
	originalErr := errors.New("connection refused")
	err := ErrClusterUnreachable("BCS-K8S-00001", originalErr)

	assert.Equal(t, ErrCodeClusterUnreachable, err.Code)
	assert.Contains(t, err.Message, "BCS-K8S-00001")
	assert.True(t, err.Retryable)
	assert.Equal(t, "connection refused", err.Details)
}

func TestErrAuthFailed(t *testing.T) {
	originalErr := errors.New("invalid token")
	err := ErrAuthFailed(originalErr)

	assert.Equal(t, ErrCodeAuthFailed, err.Code)
	assert.Equal(t, "authentication failed", err.Message)
	assert.False(t, err.Retryable)
	assert.Equal(t, "invalid token", err.Details)
}

func TestErrResourceExists(t *testing.T) {
	tests := []struct {
		name         string
		resourceType string
		resourceName string
		namespace    string
		expected     string
	}{
		{
			name:         "cluster scoped resource",
			resourceType: "Namespace",
			resourceName: "test-ns",
			namespace:    "",
			expected:     "Namespace 'test-ns' already exists",
		},
		{
			name:         "namespaced resource",
			resourceType: "Etcd",
			resourceName: "test-etcd",
			namespace:    "default",
			expected:     "Etcd 'test-etcd' already exists in namespace 'default'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ErrResourceExists(tt.resourceType, tt.resourceName, tt.namespace)
			assert.Equal(t, ErrCodeResourceExists, err.Code)
			assert.Equal(t, tt.expected, err.Message)
			assert.False(t, err.Retryable)
		})
	}
}

func TestErrResourceNotFound(t *testing.T) {
	tests := []struct {
		name         string
		resourceType string
		resourceName string
		namespace    string
		expected     string
	}{
		{
			name:         "cluster scoped resource",
			resourceType: "Namespace",
			resourceName: "test-ns",
			namespace:    "",
			expected:     "Namespace 'test-ns' not found",
		},
		{
			name:         "namespaced resource",
			resourceType: "Etcd",
			resourceName: "test-etcd",
			namespace:    "default",
			expected:     "Etcd 'test-etcd' not found in namespace 'default'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ErrResourceNotFound(tt.resourceType, tt.resourceName, tt.namespace)
			assert.Equal(t, ErrCodeResourceNotFound, err.Code)
			assert.Equal(t, tt.expected, err.Message)
			assert.False(t, err.Retryable)
		})
	}
}

func TestErrQuotaExceeded(t *testing.T) {
	err := ErrQuotaExceeded("cpu", "4", "2")

	assert.Equal(t, ErrCodeQuotaExceeded, err.Code)
	assert.Contains(t, err.Message, "cpu")
	assert.Contains(t, err.Message, "requested 4")
	assert.Contains(t, err.Message, "available 2")
	assert.False(t, err.Retryable)
}

func TestErrOperationTimeout(t *testing.T) {
	err := ErrOperationTimeout("create etcd", "30s")

	assert.Equal(t, ErrCodeOperationTimeout, err.Code)
	assert.Contains(t, err.Message, "create etcd")
	assert.Contains(t, err.Message, "30s")
	assert.True(t, err.Retryable)
}

func TestErrOperationFailed(t *testing.T) {
	originalErr := errors.New("dbm ticket failed")
	err := ErrOperationFailed("poll dbm ticket", originalErr)

	assert.Equal(t, ErrCodeOperationFailed, err.Code)
	assert.Contains(t, err.Message, "poll dbm ticket")
	assert.False(t, err.Retryable)
	assert.Equal(t, "dbm ticket failed", err.Details)
}

func TestErrValidation(t *testing.T) {
	err := ErrValidation("cluster_id", "cannot be empty")

	assert.Equal(t, ErrCodeValidationError, err.Code)
	assert.Contains(t, err.Message, "cluster_id")
	assert.Contains(t, err.Message, "cannot be empty")
	assert.False(t, err.Retryable)
}

func TestErrPrerequisiteNotMet(t *testing.T) {
	err := ErrPrerequisiteNotMet("Percona Operator not installed")

	assert.Equal(t, ErrCodePrerequisiteNotMet, err.Code)
	assert.Contains(t, err.Message, "Percona Operator not installed")
	assert.False(t, err.Retryable)
}

func TestErrInternal(t *testing.T) {
	originalErr := errors.New("unexpected error")
	err := ErrInternal(originalErr)

	assert.Equal(t, ErrCodeInternalError, err.Code)
	assert.Equal(t, "internal error", err.Message)
	assert.True(t, err.Retryable)
	assert.Equal(t, "unexpected error", err.Details)
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "retryable plugin error",
			err:      ErrClusterUnreachable("test", errors.New("timeout")),
			expected: true,
		},
		{
			name:     "non-retryable plugin error",
			err:      ErrValidation("field", "invalid"),
			expected: false,
		},
		{
			name:     "non-plugin error",
			err:      errors.New("standard error"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, IsRetryable(tt.err))
		})
	}
}

func TestErrOperationNotSupported(t *testing.T) {
	err := ErrOperationNotSupported("namespace", "update")
	assert.Equal(t, ErrCodeOperationNotSupported, err.Code)
	assert.Contains(t, err.Message, "namespace")
	assert.Contains(t, err.Message, "update")
	assert.False(t, err.Retryable)
}

func TestErrCredentialMissing(t *testing.T) {
	err := ErrCredentialMissing()
	assert.Equal(t, ErrCodeCredentialMissing, err.Code)
	assert.Contains(t, err.Message, "credential")
	assert.False(t, err.Retryable)
}

func TestGetErrorCode(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{
			name:     "plugin error",
			err:      ErrValidation("field", "invalid"),
			expected: ErrCodeValidationError,
		},
		{
			name:     "operation failed plugin error",
			err:      ErrOperationFailed("poll dbm ticket", errors.New("dbm failed")),
			expected: ErrCodeOperationFailed,
		},
		{
			name:     "non-plugin error",
			err:      errors.New("standard error"),
			expected: ErrCodeInternalError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, GetErrorCode(tt.err))
		})
	}
}
