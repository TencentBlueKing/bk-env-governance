// Package environment provides environment management service.
package environment

import "errors"

// Service layer errors for Environment Service.
var (
	// Validation errors (ENV-VAL-xxx)
	ErrInvalidName   = errors.New("ENV-VAL-001: 环境名称格式非法")
	ErrNameRequired  = errors.New("ENV-VAL-002: 环境名称不能为空")
	ErrSpaceRequired = errors.New("ENV-VAL-003: 空间ID不能为空")
	ErrInvalidID     = errors.New("ENV-VAL-004: 环境ID格式非法")
	// ErrReferenceSourceInvalid 环境引用实例（instanceType: reference）绑定的空间级组件无效
	ErrReferenceSourceInvalid = errors.New("ENV-VAL-005: 环境引用实例绑定的空间级组件无效")

	// Not found errors (ENV-NF-xxx)
	ErrEnvironmentNotFound = errors.New("ENV-NF-001: 环境不存在")
	ErrSpaceNotFound       = errors.New("ENV-NF-002: 空间不存在")
	ErrTemplateNotFound    = errors.New("ENV-NF-003: 环境模板不存在")

	// Conflict errors (ENV-CONF-xxx)
	ErrEnvironmentExists = errors.New("ENV-CONF-001: 环境名称已存在")
	ErrHasComponents     = errors.New("ENV-CONF-002: 环境存在组件，无法删除")

	// Permission errors (ENV-PERM-xxx)
	ErrSpaceMismatch = errors.New("ENV-PERM-001: 环境不属于该空间")

	// Internal errors (ENV-INT-xxx)
	ErrInternalError = errors.New("ENV-INT-001: 环境服务内部错误")

	// Canvas errors (ENV-CVS-xxx)
	ErrCanvasValidationFailed  = errors.New("ENV-CVS-001: 画布校验失败")
	ErrCanvasCyclicDependency  = errors.New("ENV-CVS-002: 画布存在循环依赖")
	ErrCanvasInvalidDependency = errors.New("ENV-CVS-003: 画布依赖无效")
	ErrCanvasTemplateNotFound  = errors.New("ENV-CVS-004: 组件模板不存在")
	ErrCanvasSaveFailed        = errors.New("ENV-CVS-005: 画布保存失败")

	// Dependency errors (ENV-DEP-xxx)
	// ENV-DEP-001 预留给「环境循环依赖」（历史设计稿口径），当前实现循环依赖归到 ENV-CVS-002，故此处从 003 起分配以避免歧义。
	ErrDependencyDataCorrupted = errors.New("ENV-DEP-002: 依赖数据损坏")
	ErrSpaceDependencyNotReady = errors.New("ENV-DEP-003: 依赖的空间级组件未就绪")

	// State constraint errors (ENV-STATE-xxx)
	ErrCannotUpdateArchived   = errors.New("ENV-STATE-001: 已归档环境不能更新")
	ErrCannotDeleteState      = errors.New("ENV-STATE-002: 当前状态不允许删除环境")
	ErrCannotSaveCanvasLocked = errors.New("ENV-STATE-003: 当前状态不允许编辑画布")
	ErrCannotDeployState      = errors.New("ENV-STATE-004: 当前状态不允许部署")
	ErrCannotStopState        = errors.New("ENV-STATE-005: 当前状态不允许停止")
	ErrCannotArchiveState     = errors.New("ENV-STATE-006: 只有未运行状态才能归档")
	ErrCannotUnarchiveState   = errors.New("ENV-STATE-007: 只有已归档状态才能恢复")
	ErrCannotRebuildState     = errors.New("ENV-STATE-008: 当前状态不允许重建")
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
	return "ENV-INT-001"
}
