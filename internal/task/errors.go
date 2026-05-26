// Package task provides task management service.
package task

import "errors"

// 业务错误定义
var (
	// ErrTaskNotFound 任务不存在
	ErrTaskNotFound = errors.New("task not found")

	// ErrStepNotFound 步骤不存在
	ErrStepNotFound = errors.New("step not found")

	// ErrInvalidStatus 无效的任务状态
	ErrInvalidStatus = errors.New("invalid task status")

	// ErrCyclicDependency 循环依赖
	ErrCyclicDependency = errors.New("cyclic dependency detected")

	// ErrRetryLimitExceeded 重试次数超限
	ErrRetryLimitExceeded = errors.New("retry limit exceeded")

	// ErrNotAuthorized 无权限
	ErrNotAuthorized = errors.New("not authorized")

	// ErrTaskRunning 任务运行中
	ErrTaskRunning = errors.New("task is running")

	// ErrTaskNotRunning 任务未运行
	ErrTaskNotRunning = errors.New("task is not running")

	// ErrTaskCompleted 任务已完成
	ErrTaskCompleted = errors.New("task already completed")

	// ErrCannotCancel 无法取消
	ErrCannotCancel = errors.New("cannot cancel task in current status")

	// ErrCannotRetry 无法重试
	ErrCannotRetry = errors.New("cannot retry task in current status")

	// ErrCannotRollback 无法回滚
	ErrCannotRollback = errors.New("cannot rollback task")

	// ErrNoRollbackableSteps 没有可回滚的步骤
	ErrNoRollbackableSteps = errors.New("no rollbackable steps")

	// ErrSpaceNotFound 空间不存在
	ErrSpaceNotFound = errors.New("space not found")

	// ErrEnvironmentNotFound 环境不存在
	ErrEnvironmentNotFound = errors.New("environment not found")

	// ErrComponentNotFound 组件不存在
	ErrComponentNotFound = errors.New("component not found")

	// ErrEnvironmentBusy 环境繁忙（有任务在执行）
	ErrEnvironmentBusy = errors.New("environment has running task")

	// ErrInvalidParams 无效参数
	ErrInvalidParams = errors.New("invalid parameters")

	// ErrDAGBuildFailed DAG 构建失败
	ErrDAGBuildFailed = errors.New("failed to build DAG")

	// ErrTaskTimeout 任务超时
	ErrTaskTimeout = errors.New("task timeout")

	// ErrStepTimeout 步骤超时
	ErrStepTimeout = errors.New("step timeout")

	// ErrUnsupportedActionType 不支持的 action 类型
	ErrUnsupportedActionType = errors.New("unsupported action type")
)

// 错误码定义（用于 API 响应）
const (
	// 任务相关错误码
	ErrCodeTaskNotFound     = "TSK-NOT-001"
	ErrCodeInvalidStatus    = "TSK-STATUS-001"
	ErrCodeRetryExceeded    = "TSK-RETRY-001"
	ErrCodeNotAuthorized    = "TSK-PERM-001"
	ErrCodeCyclicDependency = "DEP-CYCLE-001"
	ErrCodeEnvironmentBusy  = "ENV-BUSY-001"
	ErrCodeTaskTimeout      = "TSK-TIMEOUT-001"
	ErrCodeStepTimeout      = "TSK-TIMEOUT-002"

	// 资源相关错误码
	ErrCodeSpaceNotFound       = "SPC-NOT-001"
	ErrCodeEnvironmentNotFound = "ENV-NOT-001"
	ErrCodeComponentNotFound   = "CMP-NOT-001"
)
