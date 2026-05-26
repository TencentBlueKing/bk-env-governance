// Package plugin provides storage interfaces and implementations for plugin service.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlPluginStore implements PluginStore using MySQL.
type mysqlPluginStore struct {
	db *gorm.DB
}

// NewMySQLPluginStore creates a new MySQL-based plugin store.
func NewMySQLPluginStore(db *gorm.DB) PluginStore {
	return &mysqlPluginStore{db: db}
}

// Create creates a new plugin.
func (s *mysqlPluginStore) Create(ctx context.Context, plugin *model.Plugin) error {
	return s.db.WithContext(ctx).Create(plugin).Error
}

// Get retrieves a plugin by ID.
func (s *mysqlPluginStore) Get(ctx context.Context, id uint64) (*model.Plugin, error) {
	var plugin model.Plugin
	err := s.db.WithContext(ctx).First(&plugin, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &plugin, nil
}

// GetByName retrieves a plugin by name.
func (s *mysqlPluginStore) GetByName(ctx context.Context, name string) (*model.Plugin, error) {
	var plugin model.Plugin
	err := s.db.WithContext(ctx).Where("name = ?", name).First(&plugin).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &plugin, nil
}

// Update updates an existing plugin.
func (s *mysqlPluginStore) Update(ctx context.Context, plugin *model.Plugin) error {
	return s.db.WithContext(ctx).Save(plugin).Error
}

// Delete soft-deletes a plugin by ID.
func (s *mysqlPluginStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Plugin{}, id).Error
}

// List retrieves plugins with pagination and filtering.
func (s *mysqlPluginStore) List(ctx context.Context, opts *ListOptions) ([]*model.Plugin, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var plugins []*model.Plugin
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Plugin{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("name ASC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&plugins).Error; err != nil {
		return nil, 0, err
	}

	return plugins, total, nil
}

// ListByType lists plugins by type.
func (s *mysqlPluginStore) ListByType(
	ctx context.Context,
	pluginType string,
	opts *ListOptions,
) ([]*model.Plugin, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["type"] = pluginType
	return s.List(ctx, opts)
}

// ListActive lists active plugins.
func (s *mysqlPluginStore) ListActive(ctx context.Context, opts *ListOptions) ([]*model.Plugin, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = model.StatusActive
	return s.List(ctx, opts)
}

// ListByComponentType lists plugins that support a component type.
func (s *mysqlPluginStore) ListByComponentType(ctx context.Context, componentType string) ([]*model.Plugin, error) {
	var plugins []*model.Plugin
	err := s.db.WithContext(ctx).
		Where(
			"status = ? AND JSON_CONTAINS(supported_components, ?)",
			model.StatusActive,
			fmt.Sprintf("\"%s\"", componentType),
		).
		Find(&plugins).Error
	return plugins, err
}

// UpdateStatus updates the status of a plugin.
func (s *mysqlPluginStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateHealthStatus updates the health status of a plugin.
func (s *mysqlPluginStore) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus, healthMessage string,
) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"health_status":        healthStatus,
			"health_message":       healthMessage,
			"health_last_check_at": now,
		}).Error
}

// UpdateHeartbeat updates the last heartbeat time.
func (s *mysqlPluginStore) UpdateHeartbeat(ctx context.Context, id uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"health_last_heartbeat_at": now,
			"health_failure_count":     0,
			"health_status":            model.HealthStatusHealthy,
		}).Error
}

// IncrementHealthFailure increments the health failure count.
func (s *mysqlPluginStore) IncrementHealthFailure(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("id = ?", id).
		UpdateColumn("health_failure_count", gorm.Expr("health_failure_count + 1")).Error
}

// ResetHealthFailure resets the health failure count.
func (s *mysqlPluginStore) ResetHealthFailure(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("id = ?", id).
		Update("health_failure_count", 0).Error
}

// Exists checks if a plugin exists by name.
func (s *mysqlPluginStore) Exists(ctx context.Context, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("name = ?", name).
		Count(&count).Error
	return count > 0, err
}

// CountByStatus counts plugins by status.
func (s *mysqlPluginStore) CountByStatus(ctx context.Context, status string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("status = ?", status).
		Count(&count).Error
	return count, err
}

// CountByHealthStatus counts plugins by health status.
func (s *mysqlPluginStore) CountByHealthStatus(ctx context.Context, healthStatus string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Plugin{}).
		Where("health_status = ?", healthStatus).
		Count(&count).Error
	return count, err
}

// mysqlPluginInstanceStore implements PluginInstanceStore using MySQL.
type mysqlPluginInstanceStore struct {
	db *gorm.DB
}

// NewMySQLPluginInstanceStore creates a new MySQL-based plugin instance store.
func NewMySQLPluginInstanceStore(db *gorm.DB) PluginInstanceStore {
	return &mysqlPluginInstanceStore{db: db}
}

// Create creates a new instance.
func (s *mysqlPluginInstanceStore) Create(ctx context.Context, instance *model.PluginInstance) error {
	return s.db.WithContext(ctx).Create(instance).Error
}

// Get retrieves an instance by ID.
func (s *mysqlPluginInstanceStore) Get(ctx context.Context, id uint64) (*model.PluginInstance, error) {
	var instance model.PluginInstance
	err := s.db.WithContext(ctx).First(&instance, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

// GetByInstanceID retrieves an instance by instance ID.
func (s *mysqlPluginInstanceStore) GetByInstanceID(
	ctx context.Context,
	instanceID string,
) (*model.PluginInstance, error) {
	var instance model.PluginInstance
	err := s.db.WithContext(ctx).Where("instance_id = ?", instanceID).First(&instance).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

// Update updates an existing instance.
func (s *mysqlPluginInstanceStore) Update(ctx context.Context, instance *model.PluginInstance) error {
	return s.db.WithContext(ctx).Save(instance).Error
}

// Delete deletes an instance by ID.
func (s *mysqlPluginInstanceStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.PluginInstance{}, id).Error
}

// DeleteByInstanceID deletes an instance by instance ID.
func (s *mysqlPluginInstanceStore) DeleteByInstanceID(ctx context.Context, instanceID string) error {
	return s.db.WithContext(ctx).Where("instance_id = ?", instanceID).Delete(&model.PluginInstance{}).Error
}

// List retrieves instances with pagination and filtering.
func (s *mysqlPluginInstanceStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.PluginInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var instances []*model.PluginInstance
	var total int64

	query := s.db.WithContext(ctx).Model(&model.PluginInstance{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&instances).Error; err != nil {
		return nil, 0, err
	}

	return instances, total, nil
}

// ListByPlugin lists instances for a plugin.
func (s *mysqlPluginInstanceStore) ListByPlugin(
	ctx context.Context,
	pluginID uint64,
	opts *ListOptions,
) ([]*model.PluginInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["plugin_id"] = pluginID
	return s.List(ctx, opts)
}

// ListActive lists active instances for a plugin.
func (s *mysqlPluginInstanceStore) ListActive(ctx context.Context, pluginID uint64) ([]*model.PluginInstance, error) {
	var instances []*model.PluginInstance
	err := s.db.WithContext(ctx).
		Where("plugin_id = ? AND status = ?", pluginID, model.StatusActive).
		Find(&instances).Error
	return instances, err
}

// ListAvailable lists available instances for load balancing.
func (s *mysqlPluginInstanceStore) ListAvailable(
	ctx context.Context,
	pluginID uint64,
) ([]*model.PluginInstance, error) {
	var instances []*model.PluginInstance
	err := s.db.WithContext(ctx).
		Where(
			"plugin_id = ? AND status = ? AND health_status = ?",
			pluginID,
			model.StatusActive,
			model.HealthStatusHealthy,
		).
		Order("weight DESC").
		Find(&instances).Error
	return instances, err
}

// UpdateStatus updates the status of an instance.
func (s *mysqlPluginInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateHealthStatus updates the health status of an instance.
func (s *mysqlPluginInstanceStore) UpdateHealthStatus(ctx context.Context, id uint64, healthStatus string) error {
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		Update("health_status", healthStatus).Error
}

// UpdateHeartbeat updates the last heartbeat time.
func (s *mysqlPluginInstanceStore) UpdateHeartbeat(ctx context.Context, id uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"health_last_heartbeat_at": now,
			"health_failure_count":     0,
			"health_status":            model.HealthStatusHealthy,
		}).Error
}

// UpdateWeight updates the weight of an instance.
func (s *mysqlPluginInstanceStore) UpdateWeight(ctx context.Context, id uint64, weight int) error {
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		Update("weight", weight).Error
}

// IncrementHealthFailure increments the health failure count.
func (s *mysqlPluginInstanceStore) IncrementHealthFailure(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		UpdateColumn("health_failure_count", gorm.Expr("health_failure_count + 1")).Error
}

// ResetHealthFailure resets the health failure count.
func (s *mysqlPluginInstanceStore) ResetHealthFailure(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("id = ?", id).
		Update("health_failure_count", 0).Error
}

// Exists checks if an instance exists by instance ID.
func (s *mysqlPluginInstanceStore) Exists(ctx context.Context, instanceID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("instance_id = ?", instanceID).
		Count(&count).Error
	return count > 0, err
}

// CountByPlugin counts instances for a plugin.
func (s *mysqlPluginInstanceStore) CountByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("plugin_id = ?", pluginID).
		Count(&count).Error
	return count, err
}

// CountActiveByPlugin counts active instances for a plugin.
func (s *mysqlPluginInstanceStore) CountActiveByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.PluginInstance{}).
		Where("plugin_id = ? AND status = ?", pluginID, model.StatusActive).
		Count(&count).Error
	return count, err
}

// DeleteByPlugin deletes all instances for a plugin.
func (s *mysqlPluginInstanceStore) DeleteByPlugin(ctx context.Context, pluginID uint64) error {
	return s.db.WithContext(ctx).Where("plugin_id = ?", pluginID).Delete(&model.PluginInstance{}).Error
}

// mysqlPluginCallLogStore implements PluginCallLogStore using MySQL.
type mysqlPluginCallLogStore struct {
	db *gorm.DB
}

// NewMySQLPluginCallLogStore creates a new MySQL-based plugin call log store.
func NewMySQLPluginCallLogStore(db *gorm.DB) PluginCallLogStore {
	return &mysqlPluginCallLogStore{db: db}
}

// Create creates a new call log.
func (s *mysqlPluginCallLogStore) Create(ctx context.Context, log *model.PluginCallLog) error {
	return s.db.WithContext(ctx).Create(log).Error
}

// Get retrieves a call log by ID.
func (s *mysqlPluginCallLogStore) Get(ctx context.Context, id uint64) (*model.PluginCallLog, error) {
	var log model.PluginCallLog
	err := s.db.WithContext(ctx).First(&log, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

// List retrieves call logs with pagination and filtering.
func (s *mysqlPluginCallLogStore) List(ctx context.Context, opts *ListOptions) ([]*model.PluginCallLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var logs []*model.PluginCallLog
	var total int64

	query := s.db.WithContext(ctx).Model(&model.PluginCallLog{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// ListByPlugin lists call logs for a plugin.
func (s *mysqlPluginCallLogStore) ListByPlugin(
	ctx context.Context,
	pluginID uint64,
	opts *ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["plugin_id"] = pluginID
	return s.List(ctx, opts)
}

// ListByTask lists call logs for a task.
func (s *mysqlPluginCallLogStore) ListByTask(
	ctx context.Context,
	taskID string,
	opts *ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["task_id"] = taskID
	return s.List(ctx, opts)
}

// ListByComponent lists call logs for a component.
func (s *mysqlPluginCallLogStore) ListByComponent(
	ctx context.Context,
	componentID string,
	opts *ListOptions,
) ([]*model.PluginCallLog, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["component_id"] = componentID
	return s.List(ctx, opts)
}

// GetStatistics gets call statistics for a plugin.
func (s *mysqlPluginCallLogStore) GetStatistics(
	ctx context.Context,
	pluginID uint64,
	startTime, endTime time.Time,
) (*CallStatistics, error) {
	var stats CallStatistics

	// Get total and status counts
	// StatusCount stores grouped call counts for a plugin call status.
	type StatusCount struct {
		Status string
		Count  int64
	}
	var statusCounts []StatusCount
	err := s.db.WithContext(ctx).Model(&model.PluginCallLog{}).
		Select("status, COUNT(*) as count").
		Where("plugin_id = ? AND created_at >= ? AND created_at <= ?", pluginID, startTime, endTime).
		Group("status").
		Scan(&statusCounts).Error
	if err != nil {
		return nil, err
	}

	for _, sc := range statusCounts {
		stats.TotalCalls += sc.Count
		switch sc.Status {
		case "success":
			stats.SuccessCalls = sc.Count
		case "failed":
			stats.FailedCalls = sc.Count
		case "timeout":
			stats.TimeoutCalls = sc.Count
		}
	}

	// Get duration statistics
	// DurationStats stores aggregated plugin call duration metrics.
	type DurationStats struct {
		AvgDuration float64
		MaxDuration int64
		MinDuration int64
	}
	var durationStats DurationStats
	err = s.db.WithContext(ctx).Model(&model.PluginCallLog{}).
		Select("AVG(duration_ms) as avg_duration, MAX(duration_ms) as max_duration, MIN(duration_ms) as min_duration").
		Where("plugin_id = ? AND created_at >= ? AND created_at <= ?", pluginID, startTime, endTime).
		Scan(&durationStats).Error
	if err != nil {
		return nil, err
	}

	stats.AvgDuration = durationStats.AvgDuration
	stats.MaxDuration = durationStats.MaxDuration
	stats.MinDuration = durationStats.MinDuration

	return &stats, nil
}

// CountByPlugin counts call logs for a plugin.
func (s *mysqlPluginCallLogStore) CountByPlugin(ctx context.Context, pluginID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.PluginCallLog{}).
		Where("plugin_id = ?", pluginID).
		Count(&count).Error
	return count, err
}

// CountByStatus counts call logs by status.
func (s *mysqlPluginCallLogStore) CountByStatus(ctx context.Context, pluginID uint64, status string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.PluginCallLog{}).
		Where("plugin_id = ? AND status = ?", pluginID, status).
		Count(&count).Error
	return count, err
}

// DeleteOlderThan deletes call logs older than the specified time.
func (s *mysqlPluginCallLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	result := s.db.WithContext(ctx).
		Where("created_at < ?", before).
		Delete(&model.PluginCallLog{})
	return result.RowsAffected, result.Error
}
