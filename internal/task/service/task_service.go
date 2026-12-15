// Package service provides task execution services.
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/internal/task/action"
	"github.com/Tencent/bk-env-governance/internal/task/engine"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/templateutil"
)

// Action type constants
const (
	ActionTypeComponentInstance = "component_instance"
	// ActionTypeScript         = "script"       // 未来扩展
	// ActionTypeApproval       = "approval"     // 未来扩展
)

// TaskService provides task management operations.
type TaskService struct {
	workflowEngine engine.WorkflowEngine
	legacyReader   LegacyQueryReader
	pluginClient   plugin.Client
	logger         *zap.Logger
}

// TaskServiceConfig contains configuration for TaskService.
type TaskServiceConfig struct {
	WorkflowEngine    engine.WorkflowEngine
	LegacyQueryReader LegacyQueryReader
	PluginClient      plugin.Client
	Logger            *zap.Logger
}

// NewTaskService creates a new task service instance.
func NewTaskService(cfg *TaskServiceConfig) (*TaskService, error) {
	if cfg == nil {
		return nil, fmt.Errorf("TaskServiceConfig is required")
	}

	if cfg.PluginClient == nil {
		return nil, fmt.Errorf("PluginClient is required")
	}

	workflowEngine := cfg.WorkflowEngine
	if workflowEngine == nil {
		return nil, fmt.Errorf("WorkflowEngine is required")
	}

	return &TaskService{
		workflowEngine: workflowEngine,
		legacyReader:   cfg.LegacyQueryReader,
		pluginClient:   cfg.PluginClient,
		logger:         cfg.Logger,
	}, nil
}

// StepSpec is the generic step definition. service_impl.go only produces StepSpec,
// without knowing the specific parameter structure for each action_type.
type StepSpec struct {
	// StepKey is the unique identifier and variable namespace
	StepKey string

	// Name is the display name
	Name string

	// ActionType is the FastFlow Action type: "component_instance" | "script" | ...
	ActionType string

	// Action is the operation: "create" | "update" | "delete"
	Action string

	// Target describes the target resource (optional, depends on action_type)
	Target *StepTarget

	// Params contains action_type specific parameters (passed through to FastFlow Task.Params)
	Params map[string]any

	// Dependencies lists step_keys this step depends on
	Dependencies []string

	// Timeout in seconds
	Timeout int32
}

// StepTarget describes the target resource of a step.
type StepTarget struct {
	ResourceType  string // "component" | "script" | "config"
	ResourceID    string // Resource ID
	ResourceName  string // Resource name
	ComponentType string // Component type (e.g., "mysql")
	PluginService string // Plugin service name (e.g., "platform-plugin")
	ProviderType  string // Business provider type (e.g., "tencentcloud-mysql")
	InstanceType  string // Instance type (managed/imported/derived)
}

// ComponentInstanceSpec specifies a component instance to execute.
// Retained as an internal type, only used within buildComponentInstanceTask.
type ComponentInstanceSpec struct {
	// InstanceID is the unique identifier
	InstanceID string

	// ComponentID is the component definition ID
	ComponentID string

	// ComponentType specifies the component type
	ComponentType string

	// Action is the operation to perform
	Action string

	// PluginService identifies which plugin service to use (e.g., "platform-plugin")
	PluginService string

	// Config contains component configuration
	Config map[string]any

	// Credentials contains access credentials
	Credentials map[string]any

	// Dependencies lists instance IDs this depends on
	Dependencies []string

	// Timeout specifies execution timeout in seconds
	Timeout int32
}

// CreateTaskRequest contains parameters for creating a task.
type CreateTaskRequest struct {
	// Name is the task name
	Name string

	// Description provides task details
	Description string

	// Type 任务类型（如 environment_deploy / component_action / custom）
	Type string

	// Priority 任务优先级
	Priority string

	// SpaceID 所属空间 ID
	SpaceID string

	// EnvironmentID 所属环境 ID
	EnvironmentID string

	// TriggerType 触发类型（默认 manual）
	TriggerType string

	// TriggerSource 触发来源
	TriggerSource string

	// Steps contains the generic step definitions
	Steps []*StepSpec

	// Variables contains input variables for the task
	Variables map[string]any

	// Operator is the user who initiated the task
	Operator string
}

// CreateTaskResponse contains the result of task creation.
type CreateTaskResponse struct {
	// TaskID is the created task identifier
	TaskID string

	// Status is the initial task status
	Status string

	// CreatedAt is the creation timestamp
	CreatedAt time.Time
}

// CreateTask creates a new task and initiates execution.
func (s *TaskService) CreateTask(ctx context.Context, req *CreateTaskRequest) (*CreateTaskResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("CreateTaskRequest is required")
	}

	if req.Name == "" {
		if s.logger != nil {
			s.logger.Error("Task creation failed: name is required")
		}
		return nil, fmt.Errorf("task name is required")
	}

	if len(req.Steps) == 0 {
		if s.logger != nil {
			s.logger.Error("Task creation failed: no steps",
				zap.String("task_name", req.Name),
			)
		}
		return nil, fmt.Errorf("at least one step is required")
	}

	if s.logger != nil {
		s.logger.Info("Creating task",
			zap.String("name", req.Name),
			zap.String("description", req.Description),
			zap.Int("step_count", len(req.Steps)),
			zap.String("operator", req.Operator),
		)
	}

	// Build DAG from steps
	workflowID := fmt.Sprintf("task-%d", time.Now().UnixNano())

	if s.logger != nil {
		s.logger.Debug("Building DAG from steps",
			zap.String("workflow_id", workflowID),
			zap.Int("step_count", len(req.Steps)),
		)
	}

	dag, err := s.buildWorkflowDAGFromSteps(workflowID, req.Steps)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to build DAG",
				zap.String("workflow_id", workflowID),
				zap.Error(err),
			)
		}
		return nil, fmt.Errorf("failed to build DAG: %w", err)
	}

	if s.logger != nil {
		s.logger.Debug("DAG built successfully",
			zap.String("workflow_id", workflowID),
			zap.Int("task_count", len(dag.Tasks)),
		)
	}

	resp, err := s.workflowEngine.CreateTask(ctx, engine.CreateWorkflowRequest{
		TaskID:        workflowID,
		SpaceID:       req.SpaceID,
		EnvironmentID: req.EnvironmentID,
		Name:          req.Name,
		Description:   req.Description,
		TaskType:      req.Type,
		Priority:      req.Priority,
		TriggerType:   req.TriggerType,
		TriggerSource: req.TriggerSource,
		DAG:           dag,
		Vars:          req.Variables,
		Operator:      req.Operator,
	})
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to create task instance",
				zap.String("workflow_id", workflowID),
				zap.Error(err),
			)
		}
		return nil, fmt.Errorf("failed to create task instance: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("Task created successfully (status: init, not running)",
			zap.String("task_id", resp.TaskID),
			zap.String("workflow_id", workflowID),
			zap.String("status", resp.Status),
			zap.String("operator", req.Operator),
		)
	}

	return &CreateTaskResponse{
		TaskID:    resp.TaskID,
		Status:    resp.Status,
		CreatedAt: time.Now(),
	}, nil
}

// StartTaskRequest contains the task (workflow instance) id to start.
type StartTaskRequest struct {
	TaskID string
}

// StartTask starts a task that was created with CreateTask (workflow in "init" state).
func (s *TaskService) StartTask(ctx context.Context, req *StartTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("StartTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Starting task", zap.String("task_id", req.TaskID))
	}
	if err := s.workflowEngine.StartTask(ctx, req.TaskID); err != nil {
		safeErr := redact.SafeErrorMessage(err)
		if s.logger != nil {
			s.logger.Error("Failed to start task", zap.String("task_id", req.TaskID), zap.String("error", safeErr))
		}
		return fmt.Errorf("failed to start task: %s", safeErr)
	}
	if s.logger != nil {
		s.logger.Info("Task started", zap.String("task_id", req.TaskID))
	}
	return nil
}

// CancelTaskRequest contains the task id to cancel.
type CancelTaskRequest struct {
	TaskID   string
	InitOnly bool
}

// CancelTask cancels a running or pending task.
func (s *TaskService) CancelTask(ctx context.Context, req *CancelTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("CancelTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Cancelling task", zap.String("task_id", req.TaskID))
	}
	if req.InitOnly {
		if canceler, ok := s.workflowEngine.(interface {
			CancelInitTask(context.Context, string) error
		}); ok {
			return canceler.CancelInitTask(ctx, req.TaskID)
		}
		return status.Error(codes.Unimplemented, "任务引擎不支持仅取消 init")
	}
	return s.workflowEngine.CancelTask(ctx, req.TaskID)
}

// RetryTaskRequest contains the task id to retry.
type RetryTaskRequest struct {
	TaskID string
}

// RetryTask retries a failed task.
func (s *TaskService) RetryTask(ctx context.Context, req *RetryTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("RetryTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Retrying task", zap.String("task_id", req.TaskID))
	}
	return s.workflowEngine.RetryTask(ctx, req.TaskID)
}

// PauseTaskRequest contains the task id to pause.
type PauseTaskRequest struct {
	TaskID string
}

// PauseTask blocks (pauses) a running task.
func (s *TaskService) PauseTask(ctx context.Context, req *PauseTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("PauseTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Pausing task", zap.String("task_id", req.TaskID))
	}
	return s.workflowEngine.PauseTask(ctx, req.TaskID)
}

// ResumeTaskRequest contains the task id to resume.
type ResumeTaskRequest struct {
	TaskID string
}

// ResumeTask resumes a blocked (paused) task.
func (s *TaskService) ResumeTask(ctx context.Context, req *ResumeTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("ResumeTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Resuming task", zap.String("task_id", req.TaskID))
	}
	return s.workflowEngine.ResumeTask(ctx, req.TaskID)
}

// RollbackTaskRequest contains the task id to rollback.
type RollbackTaskRequest struct {
	TaskID string
}

// RollbackTask rolls back a task.
func (s *TaskService) RollbackTask(ctx context.Context, req *RollbackTaskRequest) error {
	if req == nil || req.TaskID == "" {
		return fmt.Errorf("RollbackTaskRequest with TaskID is required")
	}
	if s.logger != nil {
		s.logger.Info("Rolling back task", zap.String("task_id", req.TaskID))
	}
	return s.workflowEngine.RollbackTask(ctx, req.TaskID)
}

// buildDAGFromSteps keeps the historical helper name used by tests/callers.
func (s *TaskService) buildDAGFromSteps(workflowID string, steps []*StepSpec) (*engine.WorkflowDAG, error) {
	return s.buildWorkflowDAGFromSteps(workflowID, steps)
}

// buildWorkflowDAGFromSteps builds project-owned WorkflowDAG DTO from generic StepSpec list.
func (s *TaskService) buildWorkflowDAGFromSteps(workflowID string, steps []*StepSpec) (*engine.WorkflowDAG, error) {
	tasks := make([]engine.WorkflowTaskDef, 0, len(steps))
	jobUnits := countExternalJobUnits(steps)
	for _, step := range steps {
		task, err := s.convertStepToWorkflowTask(step)
		if err != nil {
			return nil, fmt.Errorf("failed to convert step %s: %w", step.StepKey, err)
		}
		if componentType, ok := externalJobComponentType(step); ok && jobUnits[componentType] > 1 {
			task.Params["scoped_external_jobs"] = true
		}
		tasks = append(tasks, *task)
	}
	return &engine.WorkflowDAG{
		ID:    workflowID,
		Name:  workflowID,
		Tasks: tasks,
	}, nil
}

// convertStepToWorkflowTask dispatches to specific builders based on action_type.
func (s *TaskService) convertStepToWorkflowTask(step *StepSpec) (*engine.WorkflowTaskDef, error) {
	switch step.ActionType {
	case ActionTypeComponentInstance:
		return s.buildComponentInstanceWorkflowTask(step)
	default:
		return nil, fmt.Errorf("unsupported action_type: %s", step.ActionType)
	}
}

// buildComponentInstanceWorkflowTask builds a ComponentInstance WorkflowTask from a generic StepSpec.
// Only this function knows what parameters ComponentInstanceAction needs.
func (s *TaskService) buildComponentInstanceWorkflowTask(step *StepSpec) (*engine.WorkflowTaskDef, error) {
	target := step.Target
	if target == nil {
		return nil, fmt.Errorf("target is required for component_instance action")
	}

	// Extract config from step.Params (may contain template expressions)
	var config map[string]any
	if c, ok := step.Params["config"]; ok {
		if cm, ok := c.(map[string]any); ok {
			config = templateutil.EscapeTemplateDelimiters(cm)
		}
	}

	params := map[string]any{
		"instance_id":    step.StepKey,
		"component_ref":  step.StepKey,
		"component_id":   target.ResourceID,
		"component_type": target.ComponentType,
		"action":         step.Action,
		"plugin_service": target.PluginService,
		"provider_type":  target.ProviderType,
		"config":         config,
		// 与 FastFlow DependOn 一致：含 hook 链锚定后的真实前驱，供任务详情 / 审计 DAG 还原真实串行顺序。
		"dependencies":  step.Dependencies,
		"instance_type": target.InstanceType,
	}
	// params["timeout"]：插件动作超时；有模板配置用模板，否则回退到整步 Timeout。
	if pluginTimeout, ok := step.Params["timeout"]; ok {
		params["timeout"] = pluginTimeout
	} else {
		params["timeout"] = step.Timeout
	}
	if pollRequestTimeout, ok := step.Params["poll_request_timeout"]; ok {
		params["poll_request_timeout"] = pollRequestTimeout
	}
	if dd, ok := step.Params["display_dependencies"]; ok {
		if ds := stringSliceFromWorkflowParam(dd); len(ds) > 0 {
			// 环境语义上的 forward 依赖（如 namespace → cluster），与执行锚定依赖对照使用。
			params["display_dependencies"] = ds
		}
	}
	if step.Name != "" {
		params["display_name"] = step.Name
	}
	if target.ResourceName != "" {
		params["target_name"] = target.ResourceName
	}

	// Pass through any additional context params
	if ctx, ok := step.Params["context"]; ok {
		params["context"] = templateutil.EscapeValue(ctx)
	}
	if renderDeps, ok := step.Params["render_dependencies"]; ok {
		params["render_dependencies"] = renderDeps
	}
	if renderData, ok := step.Params["render_data"]; ok {
		params["render_data"] = templateutil.EscapeValue(renderData)
	}
	if actionParams, ok := step.Params["action_params"]; ok {
		params["action_params"] = templateutil.EscapeValue(actionParams)
	}
	hookParamKeys := []string{
		"name", "hook_event", "template_ref", "required", "noop",
		"idempotent_skip", "row_cleanup", "await_row_cleanup",
		"release_step", "release_steps", "operation", "configset_refs", "ordered_release", action.OrderedDeploySnapshotParam,
	}
	for _, key := range hookParamKeys {
		if value, ok := step.Params[key]; ok {
			params[key] = value
		}
	}

	return &engine.WorkflowTaskDef{
		Name:        step.StepKey,
		DependOn:    step.Dependencies,
		ActionName:  "ComponentInstance",
		TimeoutSecs: int(step.Timeout),
		Params:      params,
	}, nil
}

// GetTaskRequest contains parameters for querying a task.
type GetTaskRequest struct {
	// TaskID is the task identifier
	TaskID string
}

// GetTaskResponse contains task details.
type GetTaskResponse struct {
	// RetryPending 防止服务层将重试前的步骤误推断为本次失败。
	RetryPending bool
	// TaskID is the task identifier
	TaskID string

	// WorkflowID is the underlying workflow ID
	WorkflowID string

	// Status is the current task status
	Status string

	// Reason contains task-level failure/cancel detail when available.
	Reason string

	// Variables contains input variables
	Variables map[string]any

	// Output contains execution results
	Output map[string]any

	// CreatedAt is the creation timestamp
	CreatedAt time.Time

	// UpdatedAt is the last update timestamp
	UpdatedAt time.Time

	// CompletedAt is the completion timestamp
	CompletedAt *time.Time
}

// GetTask retrieves task details.
func (s *TaskService) GetTask(ctx context.Context, req *GetTaskRequest) (*GetTaskResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("GetTaskRequest is required")
	}

	if req.TaskID == "" {
		return nil, fmt.Errorf("TaskID is required")
	}

	if s.logger != nil {
		s.logger.Debug("Getting task details",
			zap.String("task_id", req.TaskID),
		)
	}

	instance, err := s.workflowEngine.GetWorkflow(ctx, req.TaskID)
	if err != nil {
		if legacy, legacyErr := s.getLegacyTaskOnNotFound(ctx, req.TaskID, err); legacyErr == nil && legacy != nil {
			return legacy, nil
		}
		if s.logger != nil {
			s.logger.Error("Failed to get workflow",
				zap.String("task_id", req.TaskID),
				zap.Error(err),
			)
		}
		return nil, fmt.Errorf("failed to get workflow: %w", err)
	}

	if s.logger != nil {
		s.logger.Debug("Task details retrieved",
			zap.String("task_id", instance.TaskID),
			zap.String("workflow_id", instance.TaskID),
			zap.String("status", instance.Status),
		)
	}

	return &GetTaskResponse{
		RetryPending: instance.RetryPending,
		TaskID:       instance.TaskID,
		WorkflowID:   instance.TaskID,
		Status:       instance.Status,
		Reason:       instance.Reason,
		Variables:    instance.Vars,
		Output:       cloneMap(instance.Output),
		CreatedAt:    coalesceTime(instance.CreatedAt),
		UpdatedAt:    coalesceTime(instance.UpdatedAt),
		CompletedAt:  instance.CompletedAt,
	}, nil
}

// ListTasksRequest contains parameters for listing tasks.
type ListTasksRequest struct {
	// Page is the page number (1-based)
	Page int

	// PageSize is the number of items per page
	PageSize int

	// Status filters by task status
	Status string
}

// ListTasksResponse contains paginated task list.
type ListTasksResponse struct {
	// Tasks is the list of tasks
	Tasks []*TaskSummary

	// Total is the total count
	Total int

	// Page is the current page number
	Page int

	// PageSize is the page size
	PageSize int
}

// TaskSummary provides a summary of a task.
type TaskSummary struct {
	TaskID    string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListTasks retrieves a paginated list of tasks.
func (s *TaskService) ListTasks(ctx context.Context, req *ListTasksRequest) (*ListTasksResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("ListTasksRequest is required")
	}

	// Set defaults
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	if s.logger != nil {
		s.logger.Debug("Listing tasks",
			zap.Int("page", req.Page),
			zap.Int("page_size", req.PageSize),
			zap.String("status", req.Status),
		)
	}

	// TODO: Implement actual task listing via FastFlow or database
	// For now, return empty list

	if s.logger != nil {
		s.logger.Debug("Task list retrieved",
			zap.Int("total", 0),
			zap.Int("page", req.Page),
		)
	}

	return &ListTasksResponse{
		Tasks:    make([]*TaskSummary, 0),
		Total:    0,
		Page:     req.Page,
		PageSize: req.PageSize,
	}, nil
}

// GetTaskStepsRequest contains parameters for querying task steps.
type GetTaskStepsRequest struct {
	// TaskID is the task identifier
	TaskID string
}

// GetTaskStepsResponse contains list of task steps.
type GetTaskStepsResponse struct {
	// Steps is the list of task execution steps
	Steps []*TaskStepInfo

	// Total is the total count
	Total int
}

// TaskStepInfo represents a task execution step.
type TaskStepInfo struct {
	StepID      string
	InstanceID  string
	Status      string
	Input       map[string]any
	Output      map[string]any // Step output (e.g. plugin output, filled from ShareData)
	StartedAt   *time.Time
	CompletedAt *time.Time
	Error       string
}

// GetTaskSteps retrieves all execution steps for a task.
func (s *TaskService) GetTaskSteps(ctx context.Context, req *GetTaskStepsRequest) (*GetTaskStepsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("GetTaskStepsRequest is required")
	}

	if req.TaskID == "" {
		return nil, fmt.Errorf("TaskID is required")
	}

	if s.logger != nil {
		s.logger.Debug("Getting task steps",
			zap.String("task_id", req.TaskID),
		)
	}

	stepsResp, err := s.workflowEngine.ListSteps(ctx, req.TaskID)
	if err != nil {
		if legacy, legacyErr := s.getLegacyTaskStepsOnNotFound(ctx, req.TaskID, err); legacyErr == nil && legacy != nil {
			return &GetTaskStepsResponse{
				Steps: legacy,
				Total: len(legacy),
			}, nil
		}
		if s.logger != nil {
			s.logger.Error("Failed to get workflow steps",
				zap.String("task_id", req.TaskID),
				zap.Error(err),
			)
		}
		return nil, fmt.Errorf("failed to get task steps: %w", err)
	}

	// Convert to step info
	steps := make([]*TaskStepInfo, len(stepsResp))
	for i, inst := range stepsResp {
		steps[i] = &TaskStepInfo{
			StepID:      inst.Key,
			InstanceID:  inst.ID,
			Status:      inst.Status,
			Input:       cloneMap(inst.Input),
			Output:      cloneMap(inst.Output),
			StartedAt:   inst.StartedAt,
			CompletedAt: inst.FinishedAt,
			Error:       inst.Reason,
		}
	}

	if s.logger != nil {
		s.logger.Debug("Task steps retrieved",
			zap.String("task_id", req.TaskID),
			zap.Int("step_count", len(steps)),
		)
	}

	return &GetTaskStepsResponse{
		Steps: steps,
		Total: len(steps),
	}, nil
}

func (s *TaskService) getLegacyTaskOnNotFound(ctx context.Context, taskID string, err error) (*GetTaskResponse, error) {
	if s == nil || s.legacyReader == nil || !isTaskNotFoundErr(err) {
		return nil, err
	}
	resp, legacyErr := s.legacyReader.GetTask(ctx, taskID)
	if legacyErr != nil {
		return nil, err
	}
	return resp, nil
}

func (s *TaskService) getLegacyTaskStepsOnNotFound(
	ctx context.Context,
	taskID string,
	err error,
) ([]*TaskStepInfo, error) {
	if s == nil || s.legacyReader == nil || !isTaskNotFoundErr(err) {
		return nil, err
	}
	steps, legacyErr := s.legacyReader.GetTaskSteps(ctx, taskID)
	if legacyErr != nil {
		return nil, err
	}
	return steps, nil
}

func isTaskNotFoundErr(err error) bool {
	for err != nil {
		if status.Code(err) == codes.NotFound {
			return true
		}
		err = errors.Unwrap(err)
	}
	return false
}

// GetTaskStepRequest contains parameters for querying a single step.
type GetTaskStepRequest struct {
	// TaskID is the task identifier
	TaskID string

	// StepID is the step identifier
	StepID string
}

// GetTaskStepResponse contains step details.
type GetTaskStepResponse struct {
	StepID      string
	InstanceID  string
	Status      string
	Input       map[string]any
	Output      map[string]any
	Error       string
	StartedAt   *time.Time
	CompletedAt *time.Time
}

// GetTaskStep retrieves details of a single execution step.
func (s *TaskService) GetTaskStep(ctx context.Context, req *GetTaskStepRequest) (*GetTaskStepResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("GetTaskStepRequest is required")
	}

	if req.TaskID == "" || req.StepID == "" {
		return nil, fmt.Errorf("TaskID and StepID are required")
	}

	if s.logger != nil {
		s.logger.Debug("Getting task step details",
			zap.String("task_id", req.TaskID),
			zap.String("step_id", req.StepID),
		)
	}

	// Get all steps and find the requested one
	stepsReq := &GetTaskStepsRequest{TaskID: req.TaskID}
	stepsResp, err := s.GetTaskSteps(ctx, stepsReq)
	if err != nil {
		return nil, err
	}

	for _, step := range stepsResp.Steps {
		if step.StepID == req.StepID {
			if s.logger != nil {
				s.logger.Debug("Task step found",
					zap.String("task_id", req.TaskID),
					zap.String("step_id", req.StepID),
					zap.String("status", step.Status),
				)
			}

			out := step.Output
			if out == nil {
				out = make(map[string]any)
			}
			return &GetTaskStepResponse{
				StepID:      step.StepID,
				InstanceID:  step.InstanceID,
				Status:      step.Status,
				Input:       cloneMap(step.Input),
				Output:      out,
				Error:       step.Error,
				StartedAt:   step.StartedAt,
				CompletedAt: step.CompletedAt,
			}, nil
		}
	}

	if s.logger != nil {
		s.logger.Warn("Task step not found",
			zap.String("task_id", req.TaskID),
			zap.String("step_id", req.StepID),
		)
	}

	return nil, fmt.Errorf("step not found: %s", req.StepID)
}

func cloneMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// stringSliceFromWorkflowParam normalizes display_dependencies from StepSpec.Params.
func stringSliceFromWorkflowParam(v any) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, it := range s {
			if str, ok := it.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func coalesceTime(v *time.Time) time.Time {
	if v != nil {
		return *v
	}
	return time.Time{}
}
