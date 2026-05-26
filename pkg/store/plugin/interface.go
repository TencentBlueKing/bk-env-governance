// Package plugin provides storage interfaces and implementations for plugin service.
package plugin

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions contains options for list queries.
type ListOptions struct {
	Page     int
	PageSize int
	Filters  map[string]interface{}
	OrderBy  string
}

// GetOffset calculates the offset for pagination.
func (o *ListOptions) GetOffset() int {
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.PageSize <= 0 {
		o.PageSize = 20
	}
	return (o.Page - 1) * o.PageSize
}

// PluginStore defines the interface for plugin storage operations.
type PluginStore interface {
	// Create creates a new plugin.
	Create(ctx context.Context, plugin *model.Plugin) error

	// Get retrieves a plugin by ID.
	Get(ctx context.Context, id uint64) (*model.Plugin, error)

	// GetByName retrieves a plugin by name.
	GetByName(ctx context.Context, name string) (*model.Plugin, error)

	// Update updates an existing plugin.
	Update(ctx context.Context, plugin *model.Plugin) error

	// Delete soft-deletes a plugin by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves plugins with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Plugin, int64, error)

	// ListByType lists plugins by type.
	ListByType(ctx context.Context, pluginType string, opts *ListOptions) ([]*model.Plugin, int64, error)

	// ListActive lists active plugins.
	ListActive(ctx context.Context, opts *ListOptions) ([]*model.Plugin, int64, error)

	// ListByComponentType lists plugins that support a component type.
	ListByComponentType(ctx context.Context, componentType string) ([]*model.Plugin, error)

	// UpdateStatus updates the status of a plugin.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateHealthStatus updates the health status of a plugin.
	UpdateHealthStatus(ctx context.Context, id uint64, healthStatus, healthMessage string) error

	// UpdateHeartbeat updates the last heartbeat time.
	UpdateHeartbeat(ctx context.Context, id uint64) error

	// IncrementHealthFailure increments the health failure count.
	IncrementHealthFailure(ctx context.Context, id uint64) error

	// ResetHealthFailure resets the health failure count.
	ResetHealthFailure(ctx context.Context, id uint64) error

	// Exists checks if a plugin exists by name.
	Exists(ctx context.Context, name string) (bool, error)

	// CountByStatus counts plugins by status.
	CountByStatus(ctx context.Context, status string) (int64, error)

	// CountByHealthStatus counts plugins by health status.
	CountByHealthStatus(ctx context.Context, healthStatus string) (int64, error)
}

// PluginInstanceStore defines the interface for plugin instance storage operations.
type PluginInstanceStore interface {
	// Create creates a new instance.
	Create(ctx context.Context, instance *model.PluginInstance) error

	// Get retrieves an instance by ID.
	Get(ctx context.Context, id uint64) (*model.PluginInstance, error)

	// GetByInstanceID retrieves an instance by instance ID.
	GetByInstanceID(ctx context.Context, instanceID string) (*model.PluginInstance, error)

	// Update updates an existing instance.
	Update(ctx context.Context, instance *model.PluginInstance) error

	// Delete deletes an instance by ID.
	Delete(ctx context.Context, id uint64) error

	// DeleteByInstanceID deletes an instance by instance ID.
	DeleteByInstanceID(ctx context.Context, instanceID string) error

	// List retrieves instances with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.PluginInstance, int64, error)

	// ListByPlugin lists instances for a plugin.
	ListByPlugin(ctx context.Context, pluginID uint64, opts *ListOptions) ([]*model.PluginInstance, int64, error)

	// ListActive lists active instances for a plugin.
	ListActive(ctx context.Context, pluginID uint64) ([]*model.PluginInstance, error)

	// ListAvailable lists available instances for load balancing.
	ListAvailable(ctx context.Context, pluginID uint64) ([]*model.PluginInstance, error)

	// UpdateStatus updates the status of an instance.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateHealthStatus updates the health status of an instance.
	UpdateHealthStatus(ctx context.Context, id uint64, healthStatus string) error

	// UpdateHeartbeat updates the last heartbeat time.
	UpdateHeartbeat(ctx context.Context, id uint64) error

	// UpdateWeight updates the weight of an instance.
	UpdateWeight(ctx context.Context, id uint64, weight int) error

	// IncrementHealthFailure increments the health failure count.
	IncrementHealthFailure(ctx context.Context, id uint64) error

	// ResetHealthFailure resets the health failure count.
	ResetHealthFailure(ctx context.Context, id uint64) error

	// Exists checks if an instance exists by instance ID.
	Exists(ctx context.Context, instanceID string) (bool, error)

	// CountByPlugin counts instances for a plugin.
	CountByPlugin(ctx context.Context, pluginID uint64) (int64, error)

	// CountActiveByPlugin counts active instances for a plugin.
	CountActiveByPlugin(ctx context.Context, pluginID uint64) (int64, error)

	// DeleteByPlugin deletes all instances for a plugin.
	DeleteByPlugin(ctx context.Context, pluginID uint64) error
}

// PluginCallLogStore defines the interface for plugin call log storage operations.
type PluginCallLogStore interface {
	// Create creates a new call log.
	Create(ctx context.Context, log *model.PluginCallLog) error

	// Get retrieves a call log by ID.
	Get(ctx context.Context, id uint64) (*model.PluginCallLog, error)

	// List retrieves call logs with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.PluginCallLog, int64, error)

	// ListByPlugin lists call logs for a plugin.
	ListByPlugin(ctx context.Context, pluginID uint64, opts *ListOptions) ([]*model.PluginCallLog, int64, error)

	// ListByTask lists call logs for a task.
	ListByTask(ctx context.Context, taskID string, opts *ListOptions) ([]*model.PluginCallLog, int64, error)

	// ListByComponent lists call logs for a component.
	ListByComponent(ctx context.Context, componentID string, opts *ListOptions) ([]*model.PluginCallLog, int64, error)

	// GetStatistics gets call statistics for a plugin.
	GetStatistics(ctx context.Context, pluginID uint64, startTime, endTime time.Time) (*CallStatistics, error)

	// CountByPlugin counts call logs for a plugin.
	CountByPlugin(ctx context.Context, pluginID uint64) (int64, error)

	// CountByStatus counts call logs by status.
	CountByStatus(ctx context.Context, pluginID uint64, status string) (int64, error)

	// DeleteOlderThan deletes call logs older than the specified time.
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
}

// CallStatistics represents plugin call statistics.
type CallStatistics struct {
	TotalCalls   int64   `json:"total_calls"`
	SuccessCalls int64   `json:"success_calls"`
	FailedCalls  int64   `json:"failed_calls"`
	TimeoutCalls int64   `json:"timeout_calls"`
	AvgDuration  float64 `json:"avg_duration_ms"`
	MaxDuration  int64   `json:"max_duration_ms"`
	MinDuration  int64   `json:"min_duration_ms"`
}
