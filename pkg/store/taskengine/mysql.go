// Package taskengine provides package functionality.
package taskengine

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlMetadataStore struct {
	db *gorm.DB
}

// NewMySQLMetadataStore returns a MetadataStore backed by GORM.
func NewMySQLMetadataStore(db *gorm.DB) MetadataStore {
	return &mysqlMetadataStore{db: db}
}

// Create inserts a task engine metadata row.
func (s *mysqlMetadataStore) Create(ctx context.Context, row *model.TaskEngineMetadata) error {
	return s.db.WithContext(ctx).Create(row).Error
}

// GetByProjectAndTask returns metadata for the given project and task IDs.
func (s *mysqlMetadataStore) GetByProjectAndTask(
	ctx context.Context,
	projectID, taskID string,
) (*model.TaskEngineMetadata, error) {
	var row model.TaskEngineMetadata
	err := s.db.WithContext(ctx).
		Where("project_id = ? AND task_id = ?", projectID, taskID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// GetByTaskID returns the newest metadata row for the given task ID.
func (s *mysqlMetadataStore) GetByTaskID(ctx context.Context, taskID string) (*model.TaskEngineMetadata, error) {
	var row model.TaskEngineMetadata
	err := s.db.WithContext(ctx).
		Where("task_id = ?", taskID).
		Order("id DESC").
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// GetByEngineDagInsID returns metadata for the given engine DAG instance ID.
func (s *mysqlMetadataStore) GetByEngineDagInsID(
	ctx context.Context,
	engineDagInsID string,
) (*model.TaskEngineMetadata, error) {
	var row model.TaskEngineMetadata
	err := s.db.WithContext(ctx).
		Where("engine_dag_ins_id = ?", engineDagInsID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// Update saves the full metadata row.
func (s *mysqlMetadataStore) Update(ctx context.Context, row *model.TaskEngineMetadata) error {
	return s.db.WithContext(ctx).Save(row).Error
}

// TryTransitionStatus updates status when the current status matches fromStatus.
func (s *mysqlMetadataStore) TryTransitionStatus(
	ctx context.Context,
	projectID, taskID, fromStatus, toStatus string,
) (bool, error) {
	res := s.db.WithContext(ctx).Model(&model.TaskEngineMetadata{}).
		Where("project_id = ? AND task_id = ? AND status = ?", projectID, taskID, fromStatus).
		Update("status", toStatus)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// TryClaimCallbackNotified marks callback_notified as true when it was previously false.
func (s *mysqlMetadataStore) TryClaimCallbackNotified(ctx context.Context, projectID, taskID string) (bool, error) {
	res := s.db.WithContext(ctx).Model(&model.TaskEngineMetadata{}).
		Where("project_id = ? AND task_id = ? AND callback_notified = ?", projectID, taskID, false).
		Update("callback_notified", true)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// TryResetForRetry 原子地将任务从失败/已通知状态复位为 starting（重试提交中）且 callback_notified=false，
// 防止重试命令被引擎消费前的并发查询误将旧的 failed 状态当成新终态触发回调。
func (s *mysqlMetadataStore) TryResetForRetry(ctx context.Context, projectID, taskID string) (bool, error) {
	res := s.db.WithContext(ctx).Model(&model.TaskEngineMetadata{}).
		Where("project_id = ? AND task_id = ? AND (status = ? OR callback_notified = ?)",
			projectID, taskID, model.StatusFailed, true).
		Updates(map[string]any{
			"status":            "starting",
			"reason":            "",
			"callback_notified": false,
			"finished_at":       nil,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// RestoreAfterRetryError 在重试引擎调用失败时补偿恢复元数据记录。
func (s *mysqlMetadataStore) RestoreAfterRetryError(
	ctx context.Context,
	projectID, taskID, prevStatus, prevReason string,
	prevCallbackNotified bool, prevFinishedAt *time.Time,
) error {
	return s.db.WithContext(ctx).Model(&model.TaskEngineMetadata{}).
		Where("project_id = ? AND task_id = ? AND status = ?", projectID, taskID, "starting").
		Updates(map[string]any{
			"status":            prevStatus,
			"reason":            prevReason,
			"callback_notified": prevCallbackNotified,
			"finished_at":       prevFinishedAt,
		}).Error
}
