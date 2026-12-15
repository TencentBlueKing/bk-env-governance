// Package engine provides package functionality.
package engine

import (
	"encoding/json"
	"time"
)

// --- Task engine metadata lifecycle (persisted on task_engine_metadata.status) ---

// TaskMetaStatus* values track persisted workflow execution state transitions.
const (
	TaskMetaStatusInit      = "init"     // pending: CreateTask done, DagInstance not created
	TaskMetaStatusStarting  = "starting" // StartTask claimed; Run + CreateDagIns in progress
	TaskMetaStatusRunning   = "running"  // engine instance accepted by dispatcher
	TaskMetaStatusSuccess   = "success"
	TaskMetaStatusFailed    = "failed"
	TaskMetaStatusCanceled  = "canceled"
	TaskMetaStatusSuspended = "suspended" // optional: blocked / paused semantics per adapter
)

// WorkflowDAG is the project-owned DAG DTO stored in metadata.dag_json.
// It is JSON-serializable and adapter-specific mapping to the target engine DAG happens in Phase 2.
type WorkflowDAG struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Tasks []WorkflowTaskDef `json:"tasks"`
}

// WorkflowTaskDef describes one executable step in the workflow graph.
type WorkflowTaskDef struct {
	Name        string         `json:"name"`
	DependOn    []string       `json:"depend_on,omitempty"`
	ActionName  string         `json:"action_name,omitempty"`
	TimeoutSecs int            `json:"timeout_secs,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

// CreateWorkflowRequest is the input for CreateTask (pending metadata only; no DagInstance).
type CreateWorkflowRequest struct {
	ProjectID     string
	TaskID        string // business id, equals workflow / task id in APIs
	SpaceID       string // 所属空间 ID
	EnvironmentID string // 所属环境 ID
	Name          string // 任务显示名称
	Description   string // 任务说明
	TaskType      string // 任务类型
	Priority      string // 任务优先级
	TriggerType   string // 触发类型（如 manual / api / schedule）
	TriggerSource string // 触发来源
	DAG           *WorkflowDAG
	// Vars are run-time variables / spec passed at creation (snapshot with metadata).
	Vars map[string]any
	// Operator is the user or principal creating the workflow.
	Operator string
}

// WorkflowInstance is the unified view returned to task service / gRPC layers.
type WorkflowInstance struct {
	ProjectID        string
	TaskID           string
	EngineDagInsID   string
	Status           string
	Reason           string
	Vars             map[string]any
	Output           map[string]any
	CreatedAt        *time.Time
	UpdatedAt        *time.Time
	CompletedAt      *time.Time
	CallbackNotified bool
	// RetryPending 表示引擎尚未消费重试命令，此时不能用上一轮步骤推断失败。
	RetryPending bool
}

// WorkflowStep is one step in a workflow for list/get APIs.
type WorkflowStep struct {
	ID         string
	Name       string
	Key        string
	Status     string
	Reason     string
	Input      map[string]any
	Output     map[string]any
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// EngineConfig carries init-time options for a WorkflowEngine implementation.
type EngineConfig struct {
	DatabaseDSN string
	ServerName  string
	// WorkerCount optional parser/worker tuning for the underlying engine.
	WorkerCount int
	// DryRun skips real engine init (tests).
	DryRun bool
	// OnWorkflowEnd is invoked when a workflow reaches a terminal outcome (adapter maps hook/store).
	OnWorkflowEnd func(dagInsID string, taskType string, status string, reason string, vars map[string]any)
}

// MarshalDAGJSON encodes WorkflowDAG for persistence in task_engine_metadata.dag_json.
func MarshalDAGJSON(dag *WorkflowDAG) ([]byte, error) {
	if dag == nil {
		return nil, nil
	}
	return json.Marshal(dag)
}

// UnmarshalDAGJSON decodes dag_json bytes into WorkflowDAG.
func UnmarshalDAGJSON(data []byte) (*WorkflowDAG, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var d WorkflowDAG
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
