// Package engine provides package functionality.
package engine

import "context"

// WorkflowEngine abstracts the workflow runtime (FastFlow develop adapter in Phase 2+).
// Callers use project DTOs only; they must not import vendor DAG / instance types.
type WorkflowEngine interface {
	Init(ctx context.Context, cfg EngineConfig) error
	Close(ctx context.Context) error

	SaveDAG(ctx context.Context, dag *WorkflowDAG) error
	CreateTask(ctx context.Context, req CreateWorkflowRequest) (*WorkflowInstance, error)
	StartTask(ctx context.Context, taskID string) error

	CancelTask(ctx context.Context, taskID string) error
	PauseTask(ctx context.Context, taskID string) error
	ResumeTask(ctx context.Context, taskID string) error
	RetryTask(ctx context.Context, taskID string) error
	RollbackTask(ctx context.Context, taskID string) error

	GetWorkflow(ctx context.Context, taskID string) (*WorkflowInstance, error)
	ListSteps(ctx context.Context, taskID string) ([]*WorkflowStep, error)
}
