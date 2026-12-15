// Package hookexecution provides persistence for lifecycle hook execution logs.
package hookexecution

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions filters and paginates hook execution log queries.
type ListOptions struct {
	Page      int
	PageSize  int
	Status    string
	TaskID    string
	HookName  string
	HookEvent string
	StepKey   string
	StartTime *time.Time
	EndTime   *time.Time
}

// GetOffset returns the SQL offset for the current page.
func (o *ListOptions) GetOffset() int {
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.PageSize <= 0 {
		o.PageSize = 20
	}
	return (o.Page - 1) * o.PageSize
}

// StatusUpdate carries fields to persist when a hook execution status changes.
type StatusUpdate struct {
	Status        string
	StatusMessage string
	StartedAt     *time.Time
	EndedAt       *time.Time
	OutputValues  model.JSON
}

// Store persists and queries lifecycle hook execution logs.
type Store interface {
	Create(ctx context.Context, log *model.HookExecutionLog) error
	UpdateStatus(ctx context.Context, id uint64, update StatusUpdate) error
	LatestByComponent(ctx context.Context, componentID string) (*model.HookExecutionLog, error)
	LatestByHookNames(
		ctx context.Context, componentID string, hookNames []string,
	) (map[string]*model.HookExecutionLog, error)
	ListByEnvironment(
		ctx context.Context, environmentID uint64, opts *ListOptions,
	) ([]*model.HookExecutionLog, int64, error)
	ListByComponent(
		ctx context.Context, componentID string, opts *ListOptions,
	) ([]*model.HookExecutionLog, int64, error)
}
