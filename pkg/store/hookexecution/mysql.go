package hookexecution

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore creates a MySQL-backed hook execution log store.
func NewMySQLStore(db *gorm.DB) Store {
	return &mysqlStore{db: db}
}

func (s *mysqlStore) Create(ctx context.Context, log *model.HookExecutionLog) error {
	return s.db.WithContext(ctx).Create(log).Error
}

func (s *mysqlStore) UpdateStatus(ctx context.Context, id uint64, update StatusUpdate) error {
	values := map[string]any{
		"status":         update.Status,
		"status_message": update.StatusMessage,
	}
	if update.StartedAt != nil {
		values["started_at"] = update.StartedAt
	}
	if update.EndedAt != nil {
		values["ended_at"] = update.EndedAt
	}
	if len(update.OutputValues) > 0 {
		values["output_values"] = update.OutputValues
	}
	return s.db.WithContext(ctx).Model(&model.HookExecutionLog{}).
		Where("id = ?", id).
		Updates(values).Error
}

func (s *mysqlStore) LatestByComponent(ctx context.Context, componentID string) (*model.HookExecutionLog, error) {
	var log model.HookExecutionLog
	err := s.db.WithContext(ctx).
		Where("component_id = ?", componentID).
		Order("id DESC").
		First(&log).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

func (s *mysqlStore) LatestByHookNames(
	ctx context.Context,
	componentID string,
	hookNames []string,
) (map[string]*model.HookExecutionLog, error) {
	result := make(map[string]*model.HookExecutionLog, len(hookNames))
	if len(hookNames) == 0 {
		return result, nil
	}

	var logs []*model.HookExecutionLog
	if err := s.db.WithContext(ctx).
		Where("component_id = ? AND hook_name IN ?", componentID, hookNames).
		Order("id DESC").
		Find(&logs).Error; err != nil {
		return nil, err
	}

	for _, log := range logs {
		if _, exists := result[log.HookName]; exists {
			continue
		}
		result[log.HookName] = log
	}
	return result, nil
}

func (s *mysqlStore) ListByEnvironment(
	ctx context.Context,
	environmentID uint64,
	opts *ListOptions,
) ([]*model.HookExecutionLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	query := s.db.WithContext(ctx).Model(&model.HookExecutionLog{}).
		Where("environment_id = ?", environmentID)
	query = applyListOptions(query, opts)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []*model.HookExecutionLog
	if err := query.Order("id DESC").Offset(opts.GetOffset()).Limit(opts.PageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

func (s *mysqlStore) ListByComponent(
	ctx context.Context,
	componentID string,
	opts *ListOptions,
) ([]*model.HookExecutionLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	query := s.db.WithContext(ctx).Model(&model.HookExecutionLog{}).
		Where("component_id = ?", componentID)
	query = applyListOptions(query, opts)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []*model.HookExecutionLog
	if err := query.Order("id DESC").Offset(opts.GetOffset()).Limit(opts.PageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

func applyListOptions(query *gorm.DB, opts *ListOptions) *gorm.DB {
	if opts.Status != "" {
		query = query.Where("status = ?", opts.Status)
	}
	if opts.TaskID != "" {
		query = query.Where("task_id = ?", opts.TaskID)
	}
	if opts.HookName != "" {
		query = query.Where("hook_name = ?", opts.HookName)
	}
	if opts.HookEvent != "" {
		query = query.Where("hook_event = ?", opts.HookEvent)
	}
	if opts.StepKey != "" {
		query = query.Where("step_key = ?", opts.StepKey)
	}
	if opts.StartTime != nil {
		query = query.Where("created_at >= ?", opts.StartTime)
	}
	if opts.EndTime != nil {
		query = query.Where("created_at <= ?", opts.EndTime)
	}
	return query
}
