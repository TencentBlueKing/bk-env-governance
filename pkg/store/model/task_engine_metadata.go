// Package model provides package functionality.
package model

// TaskEngineMetadata stores per-task workflow engine state for the FastFlow develop migration.
// One row per (project_id, task_id); engine_dag_ins_id is set after StartTask creates the instance.
type TaskEngineMetadata struct {
	BaseModel

	// ProjectID scopes the task (e.g. space or project business id).
	ProjectID string `gorm:"size:64;not null;uniqueIndex:idx_project_task" json:"project_id"`
	// TaskID is the business task id (same as workflow id in task APIs).
	TaskID string `gorm:"size:64;not null;uniqueIndex:idx_project_task" json:"task_id"`

	// EngineDagInsID is the target engine dag instance id after StartTask; nil while pending.
	EngineDagInsID *string `gorm:"size:128;uniqueIndex:idx_engine_dag_ins" json:"engine_dag_ins_id,omitempty"`

	// Status follows internal/task/engine.TaskMetaStatus* values.
	Status string `gorm:"size:32;not null;default:'init';index" json:"status"`

	// DagJSON is the serialized engine.WorkflowDAG snapshot at CreateTask.
	DagJSON JSON `gorm:"type:json;column:dag_json" json:"dag_json,omitempty"`
	// VarsJSON is optional JSON snapshot of run vars at CreateTask.
	VarsJSON JSON `gorm:"type:json;column:vars_json" json:"vars_json,omitempty"`

	Reason string `gorm:"type:text" json:"reason,omitempty"`

	// CallbackNotified is a persistent dedupe flag for OnWorkflowEnd (Phase 4).
	CallbackNotified bool `gorm:"not null;default:false;index" json:"callback_notified"`
}

// TableName returns the table name for TaskEngineMetadata.
func (TaskEngineMetadata) TableName() string {
	return "task_engine_metadata"
}
