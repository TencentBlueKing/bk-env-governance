// Package model provides package functionality.
package model

import (
	"time"

	"gorm.io/gorm"
)

// TaskEngineMetadata stores per-task workflow engine state for the FastFlow develop migration.
// One row per (project_id, task_id); engine_dag_ins_id is set after StartTask creates the instance.
type TaskEngineMetadata struct {
	// 任务列表按空间、软删除状态过滤，再按创建时间和主键稳定分页。
	ID        uint64         `gorm:"primaryKey;autoIncrement;index:idx_task_space_page,priority:4" json:"id"`
	CreatedAt time.Time      `gorm:"autoCreateTime;index:idx_task_space_page,priority:3" json:"created_at"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;index:idx_task_space_page,priority:2" json:"deleted_at,omitempty"`

	// ProjectID scopes the task (e.g. space or project business id).
	ProjectID string `gorm:"size:64;not null;uniqueIndex:idx_project_task" json:"project_id"`
	// TaskID is the business task id (same as workflow id in task APIs).
	TaskID string `gorm:"size:64;not null;uniqueIndex:idx_project_task" json:"task_id"`

	// SpaceID 所属空间 ID（用于任务列表按空间筛选与权限隔离，由 idx_task_space_page 最左前缀覆盖）。
	SpaceID string `gorm:"size:64;not null;default:'';index:idx_task_space_page,priority:1" json:"space_id"`
	// EnvironmentID 所属环境 ID（用于任务列表按环境筛选）。
	EnvironmentID string `gorm:"size:64;not null;default:'';index" json:"environment_id"`

	// Name 任务显示名称。
	Name string `gorm:"size:255;not null;default:''" json:"name"`
	// Description 任务说明。
	Description string `gorm:"type:text" json:"description,omitempty"`
	// TaskType 任务类型（如 environment_deploy / component_instance / component_action / custom）。
	TaskType string `gorm:"size:64;not null;default:'';index" json:"task_type"`
	// Priority 任务优先级。
	Priority string `gorm:"size:32;not null;default:''" json:"priority"`

	// TriggerType 触发类型（如 manual / api / schedule）。
	TriggerType string `gorm:"size:32;not null;default:''" json:"trigger_type"`
	// TriggerSource 触发来源。
	TriggerSource string `gorm:"size:64;not null;default:''" json:"trigger_source"`
	// CreatedBy 创建人/触发人用户标识。
	CreatedBy string `gorm:"size:64;not null;default:'';index" json:"created_by"`

	// EngineDagInsID is the target engine dag instance id after StartTask; nil while pending.
	EngineDagInsID *string `gorm:"size:128;uniqueIndex:idx_engine_dag_ins" json:"engine_dag_ins_id,omitempty"`

	// Status follows internal/task/engine.TaskMetaStatus* values.
	Status string `gorm:"size:32;not null;default:'init';index" json:"status"`

	// DagJSON is the serialized engine.WorkflowDAG snapshot at CreateTask.
	DagJSON JSON `gorm:"type:json;column:dag_json" json:"dag_json,omitempty"`
	// VarsJSON is optional JSON snapshot of run vars at CreateTask.
	VarsJSON JSON `gorm:"type:json;column:vars_json" json:"vars_json,omitempty"`

	Reason string `gorm:"type:text" json:"reason,omitempty"`

	// StartedAt 任务首次开始执行时间。
	StartedAt *time.Time `json:"started_at,omitempty"`
	// FinishedAt 任务进入终态时间。
	FinishedAt *time.Time `json:"finished_at,omitempty"`

	// CallbackNotified is a persistent dedupe flag for OnWorkflowEnd (Phase 4).
	CallbackNotified bool `gorm:"not null;default:false;index" json:"callback_notified"`
}

// TableName returns the table name for TaskEngineMetadata.
func (TaskEngineMetadata) TableName() string {
	return "task_engine_metadata"
}
