// Package service provides package functionality.
package service

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

// FastFlowManager is a legacy compatibility shell.
// Production runtime execution has been removed; only local dry-run behavior and historical reads remain.
type FastFlowManager struct {
	initialized  bool
	dryRun       bool
	logger       *zap.Logger
	legacyReader LegacyQueryReader
}

// FastFlowConfig contains initialization options for FastFlowManager.
type FastFlowConfig struct {
	DatabaseDSN    string
	ServerName     string
	LeaderElection bool
	WorkerCount    int
	Logger         *zap.Logger
	DryRun         bool
	OnWorkflowEnd  func(dagInsID string, taskType string, status string, reason string, vars map[string]interface{})
}

// NewFastFlowManager creates a compatibility manager for dry-run execution and
// legacy FastFlow historical reads.
func NewFastFlowManager(cfg *FastFlowConfig) (*FastFlowManager, error) {
	if cfg == nil {
		return nil, fmt.Errorf("FastFlowConfig is required")
	}
	if cfg.DatabaseDSN == "" {
		return nil, fmt.Errorf("DatabaseDSN is required")
	}
	manager := &FastFlowManager{
		initialized: true,
		dryRun:      cfg.DryRun,
		logger:      cfg.Logger,
	}
	// Always open DB for legacy historical read-only queries (t_dag_instance / t_task_instance).
	// In DryRun mode the runtime is disabled, but historical reads must still work.
	// Tolerate open failures in DryRun mode so unit tests with mock DSNs can continue.
	db, err := gorm.Open(mysql.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		if !cfg.DryRun {
			return nil, fmt.Errorf("open legacy query db: %w", err)
		}
		if cfg.Logger != nil {
			cfg.Logger.Warn("legacy query DB unavailable; historical task reads disabled", zap.Error(err))
		}
	} else {
		manager.legacyReader = NewLegacyQueryReader(db)
	}
	return manager, nil
}

// RunDAGRequest describes a legacy DAG execution request.
type RunDAGRequest struct {
	WorkflowID string
	DAG        *engine.WorkflowDAG
	Variables  map[string]any
	Operator   string
	Context    context.Context
}

// RunDAGResponse returns the result of a legacy DAG execution request.
type RunDAGResponse struct {
	DagInsID  string
	Status    string
	CreatedAt time.Time
}

// RunDAG runs a workflow DAG through the legacy compatibility shell.
func (m *FastFlowManager) RunDAG(_ context.Context, req *RunDAGRequest) (*RunDAGResponse, error) {
	if req == nil || req.WorkflowID == "" || req.DAG == nil {
		return nil, fmt.Errorf("RunDAGRequest is required")
	}
	if m != nil && m.dryRun {
		return &RunDAGResponse{
			DagInsID:  req.WorkflowID,
			Status:    engine.TaskMetaStatusRunning,
			CreatedAt: time.Now(),
		}, nil
	}
	return nil, fmt.Errorf("legacy fastflow runtime has been removed")
}

// CreateTaskInstanceRequest describes a legacy task-instance creation request.
type CreateTaskInstanceRequest struct {
	WorkflowID string
	DAG        *engine.WorkflowDAG
	Variables  map[string]any
	Operator   string
	Context    context.Context
}

// CreateTaskInstanceResponse returns the result of creating a legacy task instance.
type CreateTaskInstanceResponse struct {
	DagInsID   string
	Status     string
	CreatedAt  time.Time
	WorkflowID string
}

// CreateTaskInstance creates a legacy task instance through the compatibility shell.
func (m *FastFlowManager) CreateTaskInstance(
	_ context.Context,
	req *CreateTaskInstanceRequest,
) (*CreateTaskInstanceResponse, error) {
	if req == nil || req.WorkflowID == "" || req.DAG == nil {
		return nil, fmt.Errorf("CreateTaskInstanceRequest is required")
	}
	if m != nil && m.dryRun {
		return &CreateTaskInstanceResponse{
			DagInsID:   req.WorkflowID,
			Status:     engine.TaskMetaStatusInit,
			CreatedAt:  time.Now(),
			WorkflowID: req.WorkflowID,
		}, nil
	}
	return nil, fmt.Errorf("legacy fastflow runtime has been removed")
}

// StartTaskInstance starts a legacy task instance when dry-run mode is enabled.
func (m *FastFlowManager) StartTaskInstance(context.Context, string) error {
	if m != nil && m.dryRun {
		return nil
	}
	return fmt.Errorf("legacy fastflow runtime has been removed")
}

// CancelWorkflow cancels a legacy workflow when dry-run mode is enabled.
func (m *FastFlowManager) CancelWorkflow(context.Context, string) error {
	if m != nil && m.dryRun {
		return nil
	}
	return fmt.Errorf("legacy fastflow runtime has been removed")
}

// RetryWorkflow retries a legacy workflow when dry-run mode is enabled.
func (m *FastFlowManager) RetryWorkflow(context.Context, string) error {
	if m != nil && m.dryRun {
		return nil
	}
	return fmt.Errorf("legacy fastflow runtime has been removed")
}

// RollbackWorkflow rolls back a legacy workflow when dry-run mode is enabled.
func (m *FastFlowManager) RollbackWorkflow(context.Context, string) error {
	if m != nil && m.dryRun {
		return nil
	}
	return fmt.Errorf("legacy fastflow runtime has been removed")
}

// BlockWorkflow blocks a legacy workflow when dry-run mode is enabled.
func (m *FastFlowManager) BlockWorkflow(context.Context, string) error {
	if m != nil && m.dryRun {
		return nil
	}
	return fmt.Errorf("legacy fastflow runtime has been removed")
}

// GetWorkflowInstanceRequest identifies a legacy workflow instance to query.
type GetWorkflowInstanceRequest struct {
	DagInsID string
}

// GetWorkflowInstanceResponse returns a legacy workflow instance snapshot.
type GetWorkflowInstanceResponse struct {
	DagInsID    string
	WorkflowID  string
	Status      string
	Reason      string
	Variables   map[string]any
	Output      map[string]any
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// GetWorkflowInstance returns workflow details from dry-run state or legacy storage.
func (m *FastFlowManager) GetWorkflowInstance(
	ctx context.Context,
	req *GetWorkflowInstanceRequest,
) (*GetWorkflowInstanceResponse, error) {
	if req == nil || req.DagInsID == "" {
		return nil, fmt.Errorf("GetWorkflowInstanceRequest is required")
	}
	if m != nil && m.dryRun {
		return &GetWorkflowInstanceResponse{
			DagInsID:   req.DagInsID,
			WorkflowID: req.DagInsID,
			Status:     engine.TaskMetaStatusRunning,
			Variables:  map[string]any{},
			Output:     map[string]any{},
			CreatedAt:  time.Now().Add(-time.Minute),
			UpdatedAt:  time.Now(),
		}, nil
	}
	if m == nil || m.legacyReader == nil {
		return nil, engine.ErrGetTaskNotFound()
	}
	resp, err := m.legacyReader.GetTask(ctx, req.DagInsID)
	if err != nil {
		return nil, err
	}
	return &GetWorkflowInstanceResponse{
		DagInsID:    resp.TaskID,
		WorkflowID:  resp.WorkflowID,
		Status:      resp.Status,
		Reason:      resp.Reason,
		Variables:   resp.Variables,
		Output:      resp.Output,
		CreatedAt:   resp.CreatedAt,
		UpdatedAt:   resp.UpdatedAt,
		CompletedAt: resp.CompletedAt,
	}, nil
}

// GetTaskInstancesRequest identifies a legacy DAG instance whose tasks should be listed.
type GetTaskInstancesRequest struct {
	DagInsID string
}

// TaskInstanceInfo describes one task instance from a legacy workflow.
type TaskInstanceInfo struct {
	TaskInsID   string
	TaskKey     string
	Status      string
	Input       map[string]any
	Output      map[string]any
	Error       string
	StartedAt   *time.Time
	CompletedAt *time.Time
	RetryCount  int
}

// GetTaskInstancesResponse returns the task instances for a legacy workflow.
type GetTaskInstancesResponse struct {
	Tasks []*TaskInstanceInfo
	Total int
}

// GetTaskInstances returns step-level details from dry-run state or legacy storage.
func (m *FastFlowManager) GetTaskInstances(
	ctx context.Context,
	req *GetTaskInstancesRequest,
) (*GetTaskInstancesResponse, error) {
	if req == nil || req.DagInsID == "" {
		return nil, fmt.Errorf("GetTaskInstancesRequest is required")
	}
	if m != nil && m.dryRun {
		return &GetTaskInstancesResponse{Tasks: []*TaskInstanceInfo{}, Total: 0}, nil
	}
	if m == nil || m.legacyReader == nil {
		return nil, engine.ErrGetTaskNotFound()
	}
	steps, err := m.legacyReader.GetTaskSteps(ctx, req.DagInsID)
	if err != nil {
		return nil, err
	}
	out := make([]*TaskInstanceInfo, 0, len(steps))
	for _, step := range steps {
		out = append(out, &TaskInstanceInfo{
			TaskInsID:   step.InstanceID,
			TaskKey:     step.StepID,
			Status:      step.Status,
			Input:       step.Input,
			Output:      step.Output,
			Error:       step.Error,
			StartedAt:   step.StartedAt,
			CompletedAt: step.CompletedAt,
		})
	}
	return &GetTaskInstancesResponse{
		Tasks: out,
		Total: len(out),
	}, nil
}

// Close marks the compatibility shell as no longer initialized.
func (m *FastFlowManager) Close() error {
	if m != nil {
		m.initialized = false
	}
	return nil
}

// LegacyReader exposes the configured legacy query reader.
func (m *FastFlowManager) LegacyReader() LegacyQueryReader {
	if m == nil {
		return nil
	}
	return m.legacyReader
}
