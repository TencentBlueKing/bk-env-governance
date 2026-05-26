// Package variable provides variable management service.
package variable

import "errors"

// Service layer errors for Variable Service.
var (
	// Validation errors (VAR-VAL-xxx)
	ErrValidationFailed      = errors.New("VAR-VAL-001: 参数校验失败")
	ErrScopeResourceInvalid  = errors.New("VAR-VAL-002: 作用域资源不存在")
	ErrInvalidKeyFormat      = errors.New("VAR-VAL-003: 变量键名格式非法")
	ErrValueValidationFailed = errors.New("VAR-VAL-004: 变量值校验失败")
	ErrTemplateSyntaxError   = errors.New("VAR-VAL-005: 模板语法错误")
	ErrImportFormatError     = errors.New("VAR-VAL-006: 导入格式错误")
	ErrUnsupportedOperation  = errors.New("VAR-VAL-007: 变量类型不支持该操作")

	// Not found errors (VAR-NF-xxx)
	ErrVariableNotFound        = errors.New("VAR-NF-001: 变量不存在")
	ErrVariableVersionNotFound = errors.New("VAR-NF-002: 变量版本不存在")

	// Conflict errors (VAR-CONF-xxx)
	ErrVariableKeyExists  = errors.New("VAR-CONF-001: 变量键名已存在")
	ErrVariableReferenced = errors.New("VAR-CONF-002: 变量被引用，无法删除")

	// Permission errors (VAR-PERM-xxx)
	ErrNoPermissionManage = errors.New("VAR-PERM-001: 无权限管理变量")
	ErrNoPermissionSecret = errors.New("VAR-PERM-002: 无权限访问敏感变量")

	// Internal errors (VAR-INT-xxx)
	ErrInternalError    = errors.New("VAR-INT-001: 变量服务内部错误")
	ErrEncryptionFailed = errors.New("VAR-INT-002: 加密操作失败")
	ErrRenderFailed     = errors.New("VAR-INT-003: 模板渲染失败")
)

// ErrorCode extracts the error code from an error.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	// Extract code from error message (format: "XXX-XXX-XXX: message")
	msg := err.Error()
	if len(msg) >= 11 && msg[3] == '-' && msg[7] == '-' {
		return msg[:11]
	}
	return "VAR-INT-001"
}
