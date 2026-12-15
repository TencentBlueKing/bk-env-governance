// Package service provides package functionality.
package service

import (
	"context"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

type localDryRunWorkflowEngine struct {
	mu           sync.RWMutex
	tasks        map[string]*engine.WorkflowInstance
	initCanceled map[string]bool
}

// NewLocalDryRunWorkflowEngine returns an in-memory workflow engine for local
// dry-run execution.
func NewLocalDryRunWorkflowEngine() engine.WorkflowEngine {
	return &localDryRunWorkflowEngine{
		tasks:        make(map[string]*engine.WorkflowInstance),
		initCanceled: make(map[string]bool),
	}
}

func (e *localDryRunWorkflowEngine) Init(context.Context, engine.EngineConfig) error { return nil }
func (e *localDryRunWorkflowEngine) Close(context.Context) error                     { return nil }
func (e *localDryRunWorkflowEngine) SaveDAG(context.Context, *engine.WorkflowDAG) error {
	return nil
}

func (e *localDryRunWorkflowEngine) CreateTask(
	_ context.Context,
	req engine.CreateWorkflowRequest,
) (*engine.WorkflowInstance, error) {
	now := time.Now()
	workflow := &engine.WorkflowInstance{
		TaskID:    req.TaskID,
		Status:    engine.TaskMetaStatusInit,
		Vars:      cloneAnyMap(req.Vars),
		CreatedAt: &now,
		UpdatedAt: &now,
		Output:    map[string]any{},
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.initCanceled, req.TaskID)
	e.tasks[req.TaskID] = workflow
	return cloneWorkflowInstance(workflow), nil
}

func (e *localDryRunWorkflowEngine) StartTask(_ context.Context, taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task := e.tasks[taskID]
	if task == nil {
		return engine.ErrStartTaskMetadataNotFound(taskID)
	}
	if task.Status != engine.TaskMetaStatusInit {
		return engine.ErrStartTaskAlreadyStarted()
	}
	now := time.Now()
	task.Status = engine.TaskMetaStatusRunning
	task.UpdatedAt = &now
	return nil
}

func (e *localDryRunWorkflowEngine) CancelTask(_ context.Context, taskID string) error {
	return e.cancelTask(taskID, false)
}

func (e *localDryRunWorkflowEngine) CancelInitTask(_ context.Context, taskID string) error {
	return e.cancelTask(taskID, true)
}

func (e *localDryRunWorkflowEngine) cancelTask(taskID string, initOnly bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task := e.tasks[taskID]
	if task == nil {
		return engine.ErrGetTaskNotFound()
	}
	if initOnly && task.Status != engine.TaskMetaStatusInit {
		if task.Status == engine.TaskMetaStatusCanceled && e.initCanceled[taskID] {
			return nil
		}
		return engine.ErrStartTaskAlreadyStarted()
	}
	if task.Status == engine.TaskMetaStatusInit {
		e.initCanceled[taskID] = true
	}
	task.Status = engine.TaskMetaStatusCanceled
	now := time.Now()
	task.CompletedAt = &now
	task.UpdatedAt = &now
	return nil
}

func (e *localDryRunWorkflowEngine) PauseTask(context.Context, string) error {
	return engine.ErrPauseUnimplemented()
}

func (e *localDryRunWorkflowEngine) ResumeTask(_ context.Context, taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task := e.tasks[taskID]
	if task == nil {
		return engine.ErrGetTaskNotFound()
	}
	if task.Status != engine.TaskMetaStatusSuspended {
		return engine.ErrResumeTaskNotBlocked()
	}
	now := time.Now()
	task.Status = engine.TaskMetaStatusRunning
	task.UpdatedAt = &now
	return nil
}

func (e *localDryRunWorkflowEngine) RetryTask(_ context.Context, taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task := e.tasks[taskID]
	if task == nil {
		return engine.ErrGetTaskNotFound()
	}
	if task.Status != engine.TaskMetaStatusFailed {
		return engine.ErrRetryTaskNotFailed()
	}
	now := time.Now()
	task.Status = engine.TaskMetaStatusRunning
	task.CompletedAt = nil
	task.UpdatedAt = &now
	return nil
}

func (e *localDryRunWorkflowEngine) RollbackTask(context.Context, string) error {
	return engine.ErrRollbackUnimplemented()
}

func (e *localDryRunWorkflowEngine) GetWorkflow(_ context.Context, taskID string) (*engine.WorkflowInstance, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	task := e.tasks[taskID]
	if task == nil {
		return nil, engine.ErrGetTaskNotFound()
	}
	return cloneWorkflowInstance(task), nil
}

func (e *localDryRunWorkflowEngine) ListSteps(context.Context, string) ([]*engine.WorkflowStep, error) {
	return []*engine.WorkflowStep{}, nil
}

func cloneWorkflowInstance(src *engine.WorkflowInstance) *engine.WorkflowInstance {
	if src == nil {
		return nil
	}
	dst := *src
	dst.Vars = cloneAnyMap(src.Vars)
	dst.Output = cloneAnyMap(src.Output)
	return &dst
}

func cloneAnyMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
