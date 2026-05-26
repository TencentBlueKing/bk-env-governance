// Package engine provides package functionality.
package engine

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// gRPC / HTTP 映射与 Phase 5 设计一致；
// 由 develop adapter 与路由层返回，经 handler 透传至客户端。

// ErrRollbackUnimplemented 当前 develop 引擎不支持回滚。
func ErrRollbackUnimplemented() error {
	return status.Errorf(codes.Unimplemented, "当前任务引擎不支持任务回滚")
}

// ErrPauseUnimplemented develop 引擎无完整暂停语义。
func ErrPauseUnimplemented() error {
	return status.Errorf(codes.Unimplemented, "当前任务引擎暂不支持暂停运行中任务")
}

// ErrCancelTaskAlreadyEnded 任务已终态，无法取消。
func ErrCancelTaskAlreadyEnded() error {
	return status.Errorf(codes.FailedPrecondition, "任务已结束，无法取消")
}

// ErrRetryTaskNotFailed 仅失败任务可重试。
func ErrRetryTaskNotFailed() error {
	return status.Errorf(codes.FailedPrecondition, "仅失败任务可重试")
}

// ErrResumeTaskNotBlocked 仅 blocked 任务可恢复。
func ErrResumeTaskNotBlocked() error {
	return status.Errorf(
		codes.FailedPrecondition,
		"仅 blocked 任务可恢复（ContinueDagIns 仅适用于 blocked 状态）",
	)
}

// ErrStartTaskMetadataNotFound Create 未落 metadata 或 task_id 错误。
func ErrStartTaskMetadataNotFound(taskID string) error {
	_ = taskID
	return status.Errorf(codes.NotFound, "任务不存在或尚未创建，无法启动")
}

// ErrStartTaskAlreadyStarted 任务不在 init，禁止重复启动。
func ErrStartTaskAlreadyStarted() error {
	return status.Errorf(codes.FailedPrecondition, "任务已启动或正在启动，无法重复启动")
}

// ErrTaskNotStartedEngine 引擎实例尚未创建（如未 Start）。
func ErrTaskNotStartedEngine() error {
	return status.Errorf(codes.FailedPrecondition, "任务尚未启动，无法执行该操作")
}

// ErrGetTaskNotFound 无 metadata / 无工作流记录。
func ErrGetTaskNotFound() error {
	return status.Errorf(codes.NotFound, "任务不存在")
}
