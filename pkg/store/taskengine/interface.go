// Package taskengine provides persistence for workflow engine metadata (pending Create / Start).
package taskengine

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListFilter 定义 task_engine_metadata 列表查询的筛选、排序与分页条件。
type ListFilter struct {
	SpaceID       string
	EnvironmentID string
	TaskType      string
	Status        string
	Priority      string
	TriggeredBy   string
	StartTime     *time.Time
	EndTime       *time.Time
	Keyword       string
	Page          int
	PageSize      int
	SortBy        string
	SortOrder     string
}

// TaskListItem 是已补全展示字段的任务列表项，只用于读取。
type TaskListItem struct {
	ID            uint64
	TaskID        string
	SpaceID       string
	EnvironmentID string
	Name          string
	Description   string
	TaskType      string
	Status        string
	Priority      string
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	StartedAt     *time.Time
	FinishedAt    *time.Time
	TriggerType   string
	TriggerSource string
	Reason        string
}

// MetadataStore is CRUD + conditional updates for task_engine_metadata.
type MetadataStore interface {
	Create(ctx context.Context, row *model.TaskEngineMetadata) error
	GetByProjectAndTask(ctx context.Context, projectID, taskID string) (*model.TaskEngineMetadata, error)
	GetByTaskID(ctx context.Context, taskID string) (*model.TaskEngineMetadata, error)
	GetByEngineDagInsID(ctx context.Context, engineDagInsID string) (*model.TaskEngineMetadata, error)
	List(ctx context.Context, filter *ListFilter) ([]TaskListItem, int64, error)
	Update(ctx context.Context, row *model.TaskEngineMetadata) error

	// TryTransitionStatus runs UPDATE ... WHERE project_id AND task_id AND status = fromStatus.
	// Returns true if one row was updated.
	TryTransitionStatus(ctx context.Context, projectID, taskID, fromStatus, toStatus string) (bool, error)

	// TryClaimCallbackNotified sets callback_notified=true if it was false (CAS). Returns true if claimed.
	TryClaimCallbackNotified(ctx context.Context, projectID, taskID string) (bool, error)

	// TryResetForRetry 原子地将可重试任务重置为 starting（重试提交中）并复位 callback_notified=false、清空 reason。
	// 仅当任务当前 status='failed' 或 callback_notified=true 时更新成功，避免并发重复重试。
	TryResetForRetry(ctx context.Context, projectID, taskID string) (bool, error)

	// RestoreAfterRetryError 在引擎重试提交失败时将元数据补偿回滚到重试前的状态。
	RestoreAfterRetryError(
		ctx context.Context,
		projectID, taskID, prevStatus, prevReason string,
		prevCallbackNotified bool, prevFinishedAt *time.Time,
	) error
}
