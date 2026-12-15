// Package types provides package functionality.
package types

import (
	"fmt"
)

// 错误码常量
const (
	// ErrCodeClusterUnreachable 集群连接失败
	ErrCodeClusterUnreachable = "CLUSTER_UNREACHABLE"
	// ErrCodeAuthFailed 认证失败
	ErrCodeAuthFailed = "AUTH_FAILED"
	// ErrCodeResourceExists 资源已存在
	ErrCodeResourceExists = "RESOURCE_EXISTS"
	// ErrCodeResourceNotFound 资源不存在
	ErrCodeResourceNotFound = "RESOURCE_NOT_FOUND"
	// ErrCodeQuotaExceeded 配额超限
	ErrCodeQuotaExceeded = "QUOTA_EXCEEDED"
	// ErrCodeOperationTimeout 操作超时
	ErrCodeOperationTimeout = "OPERATION_TIMEOUT"
	// ErrCodeOperationFailed 操作执行失败
	ErrCodeOperationFailed = "OPERATION_FAILED"
	// ErrCodeValidationError 参数校验失败
	ErrCodeValidationError = "VALIDATION_ERROR"
	// ErrCodePrerequisiteNotMet 前置条件不满足
	ErrCodePrerequisiteNotMet = "PREREQUISITE_NOT_MET"
	// ErrCodeInternalError 内部错误
	ErrCodeInternalError = "INTERNAL_ERROR"
	// ErrCodeCredentialMissing 凭证缺失
	ErrCodeCredentialMissing = "CREDENTIAL_MISSING"
)

// PluginError 插件错误类型
type PluginError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	Details   string `json:"details,omitempty"`
}

// Error 实现 error 接口
func (e *PluginError) Error() string {
	if e.Details != "" {
		return fmt.Sprintf("[%s] %s: %s", e.Code, e.Message, e.Details)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// NewPluginError 创建插件错误
func NewPluginError(code, message string, retryable bool) *PluginError {
	return &PluginError{
		Code:      code,
		Message:   message,
		Retryable: retryable,
	}
}

// WithDetails 添加错误详情
func (e *PluginError) WithDetails(details string) *PluginError {
	e.Details = details
	return e
}

// ErrClusterUnreachable 创建集群连接失败错误
func ErrClusterUnreachable(clusterID string, err error) *PluginError {
	return &PluginError{
		Code:      ErrCodeClusterUnreachable,
		Message:   fmt.Sprintf("failed to connect to cluster %s", clusterID),
		Retryable: true,
		Details:   err.Error(),
	}
}

// ErrAuthFailed 创建认证失败错误
func ErrAuthFailed(err error) *PluginError {
	return &PluginError{
		Code:      ErrCodeAuthFailed,
		Message:   "authentication failed",
		Retryable: false,
		Details:   err.Error(),
	}
}

// ErrResourceExists 创建资源已存在错误
func ErrResourceExists(resourceType, name, namespace string) *PluginError {
	msg := fmt.Sprintf("%s '%s' already exists", resourceType, name)
	if namespace != "" {
		msg = fmt.Sprintf("%s '%s' already exists in namespace '%s'", resourceType, name, namespace)
	}
	return &PluginError{
		Code:      ErrCodeResourceExists,
		Message:   msg,
		Retryable: false,
	}
}

// ErrResourceNotFound 创建资源不存在错误
func ErrResourceNotFound(resourceType, name, namespace string) *PluginError {
	msg := fmt.Sprintf("%s '%s' not found", resourceType, name)
	if namespace != "" {
		msg = fmt.Sprintf("%s '%s' not found in namespace '%s'", resourceType, name, namespace)
	}
	return &PluginError{
		Code:      ErrCodeResourceNotFound,
		Message:   msg,
		Retryable: false,
	}
}

// ErrQuotaExceeded 创建配额超限错误
func ErrQuotaExceeded(resource, requested, available string) *PluginError {
	return &PluginError{
		Code:      ErrCodeQuotaExceeded,
		Message:   fmt.Sprintf("quota exceeded for %s: requested %s, available %s", resource, requested, available),
		Retryable: false,
	}
}

// ErrOperationTimeout 创建操作超时错误
func ErrOperationTimeout(operation string, timeout string) *PluginError {
	return &PluginError{
		Code:      ErrCodeOperationTimeout,
		Message:   fmt.Sprintf("operation '%s' timed out after %s", operation, timeout),
		Retryable: true,
	}
}

// ErrOperationFailed 创建操作执行失败错误。
func ErrOperationFailed(operation string, err error) *PluginError {
	return &PluginError{
		Code:      ErrCodeOperationFailed,
		Message:   fmt.Sprintf("operation '%s' failed", operation),
		Retryable: false,
		Details:   err.Error(),
	}
}

// ErrValidation 创建参数校验失败错误
func ErrValidation(field, reason string) *PluginError {
	return &PluginError{
		Code:      ErrCodeValidationError,
		Message:   fmt.Sprintf("validation failed for field '%s': %s", field, reason),
		Retryable: false,
	}
}

// ErrPrerequisiteNotMet 创建前置条件不满足错误
func ErrPrerequisiteNotMet(prerequisite string) *PluginError {
	return &PluginError{
		Code:      ErrCodePrerequisiteNotMet,
		Message:   fmt.Sprintf("prerequisite not met: %s", prerequisite),
		Retryable: false,
	}
}

// ErrInternal 创建内部错误
func ErrInternal(err error) *PluginError {
	return &PluginError{
		Code:      ErrCodeInternalError,
		Message:   "internal error",
		Retryable: true,
		Details:   err.Error(),
	}
}

// IsRetryable 判断错误是否可重试
func IsRetryable(err error) bool {
	if pe, ok := err.(*PluginError); ok {
		return pe.Retryable
	}
	return false
}

// GetErrorCode 获取错误码
func GetErrorCode(err error) string {
	if pe, ok := err.(*PluginError); ok {
		return pe.Code
	}
	return ErrCodeInternalError
}

// ErrCodeResourceNotOwned 资源不归属于 bkenv 纳管
const ErrCodeResourceNotOwned = "RESOURCE_NOT_OWNED"

// ErrResourceNotOwned 创建资源不归属于 bkenv 纳管错误
func ErrResourceNotOwned(resourceType, name, namespace string) *PluginError {
	return &PluginError{
		Code: ErrCodeResourceNotOwned,
		Message: fmt.Sprintf(
			"%s '%s' in namespace '%s' is not managed by bk-env-governance",
			resourceType,
			name,
			namespace,
		),
		Retryable: false,
	}
}

// ErrCodeOperationNotSupported 操作不支持
const ErrCodeOperationNotSupported = "OPERATION_NOT_SUPPORTED"

// ErrOperationNotSupported 创建操作不支持错误
func ErrOperationNotSupported(componentType, operation string) *PluginError {
	return &PluginError{
		Code:      ErrCodeOperationNotSupported,
		Message:   fmt.Sprintf("operation '%s' is not supported for component type '%s'", operation, componentType),
		Retryable: false,
	}
}

// ErrCredentialMissing 返回缺少有效凭证错误。
func ErrCredentialMissing() *PluginError {
	return &PluginError{
		Code:      ErrCodeCredentialMissing,
		Message:   "credential not configured: neither space-level nor system default credential is available",
		Retryable: false,
	}
}
