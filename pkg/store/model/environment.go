// Package model defines database models for the application.
package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Task type constants for ActiveTask.
const (
	// TaskTypeDelete represents a task that deletes component instances.
	TaskTypeDelete = "delete"
	// TaskTypeSync represents a DAG task that syncs (deploys) component instances.
	TaskTypeSync = "sync"
	// TaskTypeRebuildDelete represents a delete task in a rebuild operation.
	// Unlike regular delete (deploy scenario), rebuild delete clears all runtime resources
	// before re-deploying all components.
	TaskTypeRebuildDelete = "rebuild_delete"
)

// Task variable keys persisted in task_engine_metadata.vars_json for environment lifecycle tasks.
const (
	// TaskVarEnvTaskType 记录环境级任务类型（"sync" | "delete" | "rebuild_delete"），供任务重试恢复 ActiveTasks 使用。
	TaskVarEnvTaskType = "env_task_type"
	// TaskVarEnvRunningStatus 记录任务执行期间环境应处于的过渡态（"deploying" | "stopping"），供任务重试恢复环境状态使用。
	TaskVarEnvRunningStatus = "env_running_status"

	// InitCancellationTaskIDPrefix 标识只允许取消 init 的内部补偿请求。
	// 与真实任务 ID 不相交，旧版任务服务也不会将其解释为普通取消。
	InitCancellationTaskIDPrefix = "init-only:"
)

// ActiveTask represents a task associated with the environment deployment.
type ActiveTask struct {
	TaskID   string `json:"task_id"`
	TaskType string `json:"task_type"` // "delete" | "sync"
	// AcquiredAt 区分同一任务 ID 的不同锁持有期；存量锁可能没有此字段。
	AcquiredAt     *time.Time `json:"acquired_at,omitempty"`
	FallbackStatus string     `json:"fallback_status,omitempty"`
	Retry          bool       `json:"retry,omitempty"`
	// CountDeployment 仅供抢锁写入部署计数，不进入持久化任务信息。
	CountDeployment bool `json:"-"`
}

// ActiveTaskSlice is a slice of ActiveTask that implements GORM's Scanner/Valuer interfaces.
type ActiveTaskSlice []ActiveTask

// Value implements driver.Valuer for database storage.
func (a ActiveTaskSlice) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return json.Marshal(a)
}

// Scan implements sql.Scanner for database retrieval.
func (a *ActiveTaskSlice) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case string:
		bytes = []byte(v)
	case []byte:
		bytes = v
	default:
		return errors.New("invalid type for ActiveTaskSlice")
	}
	return json.Unmarshal(bytes, a)
}

// EnvironmentConfig 环境配置
type EnvironmentConfig struct {
	Namespace     string `gorm:"size:128" json:"namespace,omitempty"`
	ClusterID     string `gorm:"size:64" json:"cluster_id,omitempty"`
	Region        string `gorm:"size:64" json:"region,omitempty"`
	ResourceQuota JSON   `gorm:"type:json" json:"resource_quota,omitempty"`
}

// EnvironmentStatistics 环境统计信息
type EnvironmentStatistics struct {
	TotalComponents   int `gorm:"default:0" json:"total_components"`
	RunningComponents int `gorm:"default:0" json:"running_components"`
	FailedComponents  int `gorm:"default:0" json:"failed_components"`
	HealthScore       int `gorm:"default:0" json:"health_score"`
}

// Environment represents an environment entity.
type Environment struct {
	BaseModel
	AuditFields

	// EnvironmentID is the business ID (globally unique)
	EnvironmentID string `gorm:"size:64;uniqueIndex;not null" json:"environment_id"`
	// SpaceID is the business ID of the space this environment belongs to (space-{uuid} format)
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// Name is the environment name (unique within space)
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the environment
	Description string `gorm:"type:text" json:"description"`

	// Type indicates how the environment was created
	Type string `gorm:"size:32;default:'blank'" json:"type"` // blank, template, cloned
	// Status is the current state of the environment
	Status string `gorm:"size:32;default:'undeployed';index" json:"status"`

	// Template information (if created from template)
	TemplateID      string `gorm:"size:64;index" json:"template_id,omitempty"`
	TemplateVersion string `gorm:"size:32" json:"template_version,omitempty"`
	// Source environment (if cloned)
	SourceEnvID string `gorm:"size:64" json:"source_env_id,omitempty"`

	// BcsProjectCode 引用的 BCS 容器项目标识，空值即未指定。
	// 取值必须是该空间 space_bcs_projects 中已关联的项目；创建后只读。
	BcsProjectCode string `gorm:"size:64" json:"bcs_project_code,omitempty"`

	// RequestedNumberCount 环境申请的连续正整数编号数量；NULL 表示普通环境（不启用编号分配），创建后只读。
	RequestedNumberCount *int `gorm:"column:requested_number_count" json:"requested_number_count,omitempty"`

	// Config stores environment configuration
	Config EnvironmentConfig `gorm:"embedded;embeddedPrefix:config_" json:"config"`

	// Components snapshot (JSON array of component references)
	Components JSON `gorm:"type:json" json:"components,omitempty"`

	// Statistics stores environment statistics
	Statistics EnvironmentStatistics `gorm:"embedded;embeddedPrefix:stats_" json:"statistics"`

	// ComponentCount is the total component count (for quick access)
	ComponentCount int `gorm:"default:0" json:"component_count"`
	// TaskCount is the total task count
	TaskCount int `gorm:"default:0" json:"task_count"`

	// Metadata
	Labels      StringMap  `gorm:"type:json" json:"labels,omitempty"`
	Annotations StringMap  `gorm:"type:json" json:"annotations,omitempty"`
	Metadata    JSON       `gorm:"type:json" json:"metadata,omitempty"`
	DeletedTime *time.Time `json:"deleted_time,omitempty"`

	// Deployment tracking
	LastDeployedAt *time.Time `json:"last_deployed_at,omitempty"`
	LastDeployedBy string     `gorm:"size:64" json:"last_deployed_by,omitempty"`
	DeployCount    int        `gorm:"default:0" json:"deploy_count"`

	// Active tasks for current deployment (JSON array of ActiveTask)
	ActiveTasks ActiveTaskSlice `gorm:"type:json" json:"active_tasks,omitempty"`

	// Archive tracking
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
	ArchivedBy string     `gorm:"size:64" json:"archived_by,omitempty"`
}

// TableName returns the table name for Environment.
func (Environment) TableName() string {
	return "environments"
}

// IsRunning returns true if the environment is running.
func (e *Environment) IsRunning() bool {
	return e.Status == StatusRunning
}

// IsArchived returns true if the environment is archived.
func (e *Environment) IsArchived() bool {
	return e.Status == StatusArchived
}

// CanUpdate returns true if the environment can be updated.
// Archived environments cannot be updated.
func (e *Environment) CanUpdate() bool {
	return e.Status != StatusArchived
}

// CanDelete returns true if the environment's status allows initiating delete (non-force path).
// Includes running so that an empty running environment can be removed; Environment Service still
// rejects delete when component instance count > 0 (see DeleteEnvironment).
func (e *Environment) CanDelete() bool {
	return e.Status == StatusUndeployed || e.Status == StatusStopped ||
		e.Status == StatusFailed || e.Status == StatusArchived || e.Status == StatusRunning
}

// CanSaveCanvas returns true if the environment canvas can be edited.
// Cannot edit canvas when deploying, stopping, or archived.
func (e *Environment) CanSaveCanvas() bool {
	return e.Status == StatusUndeployed || e.Status == StatusRunning ||
		e.Status == StatusOutOfSync || e.Status == StatusStopped || e.Status == StatusFailed
}

// CanDeploy returns true if the environment can be deployed.
func (e *Environment) CanDeploy() bool {
	return e.Status == StatusUndeployed || e.Status == StatusOutOfSync ||
		e.Status == StatusStopped || e.Status == StatusFailed
}

// CanStop returns true if the environment can be stopped.
// Only running or out_of_sync environments can be stopped.
func (e *Environment) CanStop() bool {
	return e.Status == StatusRunning || e.Status == StatusOutOfSync
}

// CanRebuild returns true if the environment can be rebuilt.
// Running, out_of_sync, or failed environments can be rebuilt.
func (e *Environment) CanRebuild() bool {
	return e.Status == StatusRunning || e.Status == StatusOutOfSync || e.Status == StatusFailed
}

// CanArchive returns true if the environment can be archived.
// Only stopped environments can be archived.
func (e *Environment) CanArchive() bool {
	return e.Status == StatusStopped
}

// EnvironmentTemplate represents an environment template.
type EnvironmentTemplate struct {
	BaseModel
	AuditFields

	// TemplateID is the business ID (globally unique)
	TemplateID string `gorm:"size:64;uniqueIndex;not null" json:"template_id"`
	// SpaceID is the business ID of the space this template belongs to (empty for global templates)
	SpaceID string `gorm:"size:64;index" json:"space_id"`
	// Name is the template name
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the template
	Description string `gorm:"type:text" json:"description"`
	// Version is the template version
	Version string `gorm:"size:32;not null" json:"version"`
	// Category is the template category
	Category string `gorm:"size:64;index" json:"category"`
	// Icon is the URL to the template icon
	Icon string `gorm:"size:512" json:"icon,omitempty"`

	// Status indicates if the template is usable
	Status string `gorm:"size:32;default:'draft'" json:"status"` // draft, published, deprecated
	// Enabled indicates if the template is enabled
	Enabled bool `gorm:"default:true" json:"enabled"`

	// Schema and configuration
	ConfigSchema  JSON `gorm:"type:json" json:"config_schema,omitempty"`
	DefaultConfig JSON `gorm:"type:json" json:"default_config,omitempty"`

	// ManifestYAML 是 Phase 1 模板的唯一环境配置源。
	ManifestYAML   string `gorm:"type:longtext" json:"manifest_yaml,omitempty"`
	ComponentCount int    `gorm:"default:0" json:"component_count"`

	// Components definition (JSON array)
	Components JSON `gorm:"type:json" json:"components,omitempty"`
	// Variables definition (JSON array)
	Variables JSON `gorm:"type:json" json:"variables,omitempty"`

	// Tags for categorization
	Tags StringSlice `gorm:"type:json" json:"tags,omitempty"`
	// Metadata stores additional information (author, repository, documentation)
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`
	// Usage statistics
	UsageCount int `gorm:"default:0" json:"usage_count"`
}

// TableName returns the table name for EnvironmentTemplate.
func (EnvironmentTemplate) TableName() string {
	return "environment_templates"
}

// IsPublished returns true if the template is published.
func (t *EnvironmentTemplate) IsPublished() bool {
	return t.Status == StatusPublished && t.Enabled
}
