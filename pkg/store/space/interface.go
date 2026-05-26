// Package space provides storage interfaces and implementations for space service.
package space

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListOptions contains options for list queries.
type ListOptions struct {
	// Page is the page number (1-based)
	Page int
	// PageSize is the number of items per page
	PageSize int
	// Filters contains field filters
	Filters map[string]interface{}
	// OrderBy specifies the ordering field and direction (e.g., "created_at desc")
	OrderBy string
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

// SpaceStore defines the interface for space storage operations.
type SpaceStore interface {
	// Create creates a new space.
	Create(ctx context.Context, space *model.Space) error

	// Get retrieves a space by ID.
	Get(ctx context.Context, id uint64) (*model.Space, error)

	// GetBySpaceID retrieves a space by business ID (space-{uuid}).
	GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error)

	// GetByName retrieves a space by name.
	GetByName(ctx context.Context, name string) (*model.Space, error)

	// GetByBkBizID retrieves a space by CMDB business ID.
	GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error)

	// Update updates an existing space.
	Update(ctx context.Context, space *model.Space) error

	// Delete soft-deletes a space by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves spaces with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Space, int64, error)

	// UpdateStatus updates the status of a space.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// UpdateQuota updates the quota of a space.
	UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error

	// UpdateStatistics updates the statistics counters.
	UpdateStatistics(ctx context.Context, id uint64, envCount, compCount, memberCount int) error

	// IncrementEnvironmentCount increments the environment count.
	IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error

	// IncrementComponentCount increments the component count.
	IncrementComponentCount(ctx context.Context, id uint64, delta int) error

	// IncrementMemberCount increments the member count.
	IncrementMemberCount(ctx context.Context, id uint64, delta int) error

	// Exists checks if a space exists by name.
	Exists(ctx context.Context, name string) (bool, error)

	// ListByOwner lists spaces owned by a user.
	ListByOwner(ctx context.Context, owner string, opts *ListOptions) ([]*model.Space, int64, error)

	// DeleteBySpaceID soft-deletes a space by business ID (space-{uuid}).
	DeleteBySpaceID(ctx context.Context, spaceID string) error

	// UpdateStatusBySpaceID updates the status of a space by business ID.
	UpdateStatusBySpaceID(ctx context.Context, spaceID string, status string) error

	// UpdateQuotaBySpaceID updates the quota of a space by business ID.
	UpdateQuotaBySpaceID(ctx context.Context, spaceID string, maxEnvs, maxComps, maxMembers int) error

	// UpdateStatisticsBySpaceID updates the statistics counters by business ID.
	UpdateStatisticsBySpaceID(ctx context.Context, spaceID string, envCount, compCount, memberCount int) error

	// IncrementEnvironmentCountBySpaceID increments the environment count by business ID.
	IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error

	// IncrementComponentCountBySpaceID increments the component count by business ID.
	IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error

	// IncrementMemberCountBySpaceID increments the member count by business ID.
	IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error
}
