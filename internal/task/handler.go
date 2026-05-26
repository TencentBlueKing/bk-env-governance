// Package task provides package functionality.
package task

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Close releases optional develop-engine resources (Phase 5 / graceful shutdown).
func (h *Handler) Close(ctx context.Context) error {
	if h == nil || h.svc == nil {
		return nil
	}
	return h.svc.Close(ctx)
}

// Handler handles task gRPC requests.
type Handler struct {
	svc *Service
}

// InitError returns the initialization error captured by the underlying service.
func (h *Handler) InitError() error {
	if h == nil || h.svc == nil {
		return nil
	}
	return h.svc.initErr
}

// NewHandler creates a new task handler.
// Task state is fully managed by FastFlow, no separate stores needed.
func NewHandler(opts ...ServiceOption) *Handler {
	return &Handler{svc: NewService(opts...)}
}

// CreateTask creates a task through the underlying service and copies the response into rsp.
func (h *Handler) CreateTask(ctx context.Context, req *pb.CreateTaskRequest, rsp *pb.CreateTaskResponse) error {
	result, err := h.svc.CreateTask(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetTask loads a task through the underlying service and copies the response into rsp.
func (h *Handler) GetTask(ctx context.Context, req *pb.GetTaskRequest, rsp *pb.GetTaskResponse) error {
	result, err := h.svc.GetTask(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListTasks lists tasks through the underlying service and copies the response into rsp.
func (h *Handler) ListTasks(ctx context.Context, req *pb.ListTasksRequest, rsp *pb.ListTasksResponse) error {
	result, err := h.svc.ListTasks(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// StartTask starts a task through the underlying service.
func (h *Handler) StartTask(ctx context.Context, req *pb.StartTaskRequest, rsp *emptypb.Empty) error {
	return h.svc.StartTask(ctx, req)
}

// CancelTask cancels a task through the underlying service.
func (h *Handler) CancelTask(ctx context.Context, req *pb.CancelTaskRequest, rsp *emptypb.Empty) error {
	return h.svc.CancelTask(ctx, req)
}

// PauseTask pauses a task through the underlying service.
func (h *Handler) PauseTask(ctx context.Context, req *pb.PauseTaskRequest, rsp *emptypb.Empty) error {
	return h.svc.PauseTask(ctx, req)
}

// ResumeTask resumes a task through the underlying service.
func (h *Handler) ResumeTask(ctx context.Context, req *pb.ResumeTaskRequest, rsp *emptypb.Empty) error {
	return h.svc.ResumeTask(ctx, req)
}

// RetryTask retries a task through the underlying service and copies the response into rsp.
func (h *Handler) RetryTask(ctx context.Context, req *pb.RetryTaskRequest, rsp *pb.RetryTaskResponse) error {
	result, err := h.svc.RetryTask(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RollbackTask rolls back a task through the underlying service and copies the response into rsp.
func (h *Handler) RollbackTask(ctx context.Context, req *pb.RollbackTaskRequest, rsp *pb.RollbackTaskResponse) error {
	result, err := h.svc.RollbackTask(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
