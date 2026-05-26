// Package component provides component management service.
package component

import "errors"

const errCodeInternal = "CMP-INT-001"

// Service layer errors for Component Service.
var (
	// Validation errors (CMP-VAL-xxx)
	ErrTemplateNameRequired = errors.New("CMP-VAL-001: 模板名称不能为空")
	ErrInvalidCategory      = errors.New("CMP-VAL-002: 无效的组件分类")
	ErrProviderRequired     = errors.New("CMP-VAL-003: 组件提供者不能为空")
	ErrVersionRequired      = errors.New("CMP-VAL-004: 版本号不能为空")
	ErrInstanceNameRequired = errors.New("CMP-VAL-005: 实例名称不能为空")
	ErrTemplateIDRequired   = errors.New("CMP-VAL-006: 模板ID不能为空")
	ErrSpaceRequired        = errors.New("CMP-VAL-007: 空间ID不能为空")
	ErrInvalidID            = errors.New("CMP-VAL-008: ID格式非法")

	// Not found errors (CMP-NF-xxx)
	ErrTemplateNotFound    = errors.New("CMP-NF-001: 组件模板不存在")
	ErrInstanceNotFound    = errors.New("CMP-NF-002: 组件实例不存在")
	ErrSpaceNotFound       = errors.New("CMP-NF-003: 空间不存在")
	ErrEnvironmentNotFound = errors.New("CMP-NF-004: 环境不存在")

	// Conflict errors (CMP-CONF-xxx)
	ErrTemplateHasInstances = errors.New("CMP-CONF-001: 模板存在实例，无法删除")
	ErrInstanceHasDeps      = errors.New("CMP-CONF-002: 组件被依赖，无法删除")
	ErrTemplateNameExists   = errors.New("CMP-CONF-003: 模板名称已存在")

	// Precondition errors (CMP-PRE-xxx)
	ErrTemplateNotPublished = errors.New("CMP-PRE-001: 模板未发布，无法创建实例")

	// Internal errors (CMP-INT-xxx)
	ErrInternalError = errors.New(errCodeInternal + ": 组件服务内部错误")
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
	return errCodeInternal
}
