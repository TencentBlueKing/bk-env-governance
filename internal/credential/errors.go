// Package credential provides credential management service.
package credential

import (
	"errors"
	"strings"
)

// Service layer errors for Credential Service.
var (
	// Validation errors (CRD-VAL-xxx)
	ErrValidationFailed      = errors.New("CRD-VAL-001: 参数校验失败")
	ErrInvalidCredentialType = errors.New("CRD-VAL-002: 无效的凭证类型")
	ErrDataFormatError       = errors.New("CRD-VAL-003: 凭证数据格式错误，不符合类型Schema")
	ErrInvalidScope          = errors.New("CRD-VAL-004: 无效的使用范围配置")
	ErrCredentialDisabled    = errors.New("CRD-VAL-005: 凭证已禁用，无法使用")
	ErrCredentialExpired     = errors.New("CRD-VAL-006: 凭证已过期，需要轮转")
	ErrVerifyNotSupported    = errors.New("CRD-VAL-007: 该凭证类型不支持验证")
	ErrInvalidNameFormat     = errors.New("CRD-VAL-008: 凭证名称格式不合法")

	// Not found errors (CRD-NF-xxx)
	ErrCredentialNotFound     = errors.New("CRD-NF-001: 凭证不存在")
	ErrCredentialTypeNotFound = errors.New("CRD-NF-002: 凭证类型不存在")

	// Conflict errors (CRD-CONF-xxx)
	ErrCredentialReferenced   = errors.New("CRD-CONF-001: 凭证被其他资源引用，无法删除")
	ErrCredentialNameExists   = errors.New("CRD-CONF-002: 凭证名称已存在")
	ErrCredentialActiveExists = errors.New("CRD-CONF-003: 该空间已存在同类型的有效凭证")

	// Permission errors (CRD-PERM-xxx)
	ErrNoPermission          = errors.New("CRD-PERM-001: 无权限管理凭证")
	ErrScopePermissionDenied = errors.New("CRD-PERM-002: 凭证不在授权使用范围")

	// Internal errors (CRD-INT-xxx)
	ErrInternalError      = errors.New("CRD-INT-001: 凭证服务内部错误")
	ErrEncryptionFailed   = errors.New("CRD-INT-002: 凭证加密/解密失败")
	ErrVerificationFailed = errors.New("CRD-INT-003: 凭证验证失败（网络/超时）")
)

// ErrorCode extracts the error code from an error.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	// Format: "CRD-XXX-NNN: message"（分类段长度可变，如 CRD-NF-001、CRD-CONF-003）
	msg := err.Error()
	if before, _, ok := strings.Cut(msg, ": "); ok && strings.HasPrefix(before, "CRD-") {
		return before
	}
	return "CRD-INT-001"
}
