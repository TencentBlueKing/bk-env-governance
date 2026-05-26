// Package service provides package functionality.
package service

import (
	"context"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

type unavailableWorkflowEngine struct {
	err error
}

// NewUnavailableWorkflowEngine returns a workflow engine that reports the same
// initialization error for all runtime operations.
func NewUnavailableWorkflowEngine(err error) engine.WorkflowEngine {
	return &unavailableWorkflowEngine{err: err}
}

func (e *unavailableWorkflowEngine) Init(context.Context, engine.EngineConfig) error { return e.err }
func (e *unavailableWorkflowEngine) Close(context.Context) error                     { return nil }
func (e *unavailableWorkflowEngine) SaveDAG(context.Context, *engine.WorkflowDAG) error {
	return e.err
}
func (e *unavailableWorkflowEngine) CreateTask(
	context.Context,
	engine.CreateWorkflowRequest,
) (*engine.WorkflowInstance, error) {
	return nil, e.err
}
func (e *unavailableWorkflowEngine) StartTask(context.Context, string) error    { return e.err }
func (e *unavailableWorkflowEngine) CancelTask(context.Context, string) error   { return e.err }
func (e *unavailableWorkflowEngine) PauseTask(context.Context, string) error    { return e.err }
func (e *unavailableWorkflowEngine) ResumeTask(context.Context, string) error   { return e.err }
func (e *unavailableWorkflowEngine) RetryTask(context.Context, string) error    { return e.err }
func (e *unavailableWorkflowEngine) RollbackTask(context.Context, string) error { return e.err }
func (e *unavailableWorkflowEngine) GetWorkflow(context.Context, string) (*engine.WorkflowInstance, error) {
	return nil, e.err
}
func (e *unavailableWorkflowEngine) ListSteps(context.Context, string) ([]*engine.WorkflowStep, error) {
	return nil, e.err
}
