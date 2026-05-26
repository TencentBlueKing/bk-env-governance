// Package member provides storage interfaces and implementations for member service.
package member

import (
	"context"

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

// MemberStore defines the interface for member storage operations.
type MemberStore interface {
	// Create creates a new member.
	Create(ctx context.Context, member *model.Member) error

	// Get retrieves a member by ID.
	Get(ctx context.Context, id uint64) (*model.Member, error)

	// GetBySpaceAndUser retrieves a member by space ID and user ID.
	GetBySpaceAndUser(ctx context.Context, spaceID string, userID string) (*model.Member, error)

	// Update updates an existing member.
	Update(ctx context.Context, member *model.Member) error

	// Delete soft-deletes a member by ID.
	Delete(ctx context.Context, id uint64) error

	// DeleteBySpaceAndUser deletes a member by space ID and user ID.
	DeleteBySpaceAndUser(ctx context.Context, spaceID string, userID string) error

	// List retrieves members with pagination and filtering.
	List(ctx context.Context, opts *ListOptions) ([]*model.Member, int64, error)

	// ListBySpace lists all members in a space.
	ListBySpace(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.Member, int64, error)

	// ListByUser lists all memberships for a user.
	ListByUser(ctx context.Context, userID string, opts *ListOptions) ([]*model.Member, int64, error)

	// UpdateRole updates the role of a member.
	UpdateRole(ctx context.Context, id uint64, roleCode string) error

	// UpdateScope updates the scope of a member.
	UpdateScope(ctx context.Context, id uint64, scopeType string, envIDs []string) error

	// UpdateStatus updates the status of a member.
	UpdateStatus(ctx context.Context, id uint64, status string) error

	// Exists checks if a member exists by space and user.
	Exists(ctx context.Context, spaceID string, userID string) (bool, error)

	// CountBySpace counts members in a space.
	CountBySpace(ctx context.Context, spaceID string) (int64, error)

	// BatchCreate creates multiple members in a transaction.
	BatchCreate(ctx context.Context, members []*model.Member) error

	// BatchDelete deletes multiple members by IDs.
	BatchDelete(ctx context.Context, ids []uint64) error
}

// RoleStore defines the interface for role storage operations.
type RoleStore interface {
	// Create creates a new role.
	Create(ctx context.Context, role *model.Role) error

	// Get retrieves a role by ID.
	Get(ctx context.Context, id uint64) (*model.Role, error)

	// GetByCode retrieves a role by code.
	GetByCode(ctx context.Context, code string) (*model.Role, error)

	// Update updates an existing role.
	Update(ctx context.Context, role *model.Role) error

	// Delete soft-deletes a role by ID.
	Delete(ctx context.Context, id uint64) error

	// List retrieves all roles.
	List(ctx context.Context, opts *ListOptions) ([]*model.Role, int64, error)

	// ListByScope lists roles by scope type.
	ListByScope(ctx context.Context, scopeType string) ([]*model.Role, error)

	// Exists checks if a role exists by code.
	Exists(ctx context.Context, code string) (bool, error)
}
