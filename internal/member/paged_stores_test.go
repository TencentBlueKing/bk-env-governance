// Package member provides package functionality.
package member

import (
	"context"

	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// pagedListMemberStore wraps fakeMemberStore so ListBySpace honors Page/PageSize while reporting full total.
// Used to exercise listMembersBySpaceAll pagination loops.
type pagedListMemberStore struct {
	*fakeMemberStore
}

func (s *pagedListMemberStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	if opts == nil {
		opts = &memberstore.ListOptions{}
	}
	filters := make(map[string]interface{})
	for k, v := range opts.Filters {
		filters[k] = v
	}
	filters["space_id"] = spaceID
	full, total, err := s.List(ctx, &memberstore.ListOptions{
		Page:     1,
		PageSize: 10000,
		Filters:  filters,
	})
	if err != nil {
		return nil, 0, err
	}
	page := opts.Page
	if page <= 0 {
		page = 1
	}
	ps := opts.PageSize
	if ps <= 0 {
		ps = 200
	}
	start := (page - 1) * ps
	if start >= len(full) {
		return nil, total, nil
	}
	end := start + ps
	if end > len(full) {
		end = len(full)
	}
	return full[start:end], total, nil
}

// pagedEnvStore wraps fakeEnvironmentStore to paginate ListBySpace for listEnvironmentsBySpaceAll.
type pagedEnvStore struct {
	*fakeEnvironmentStore
}

func (s *pagedEnvStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	_ = ctx
	if opts == nil {
		opts = &environmentstore.ListOptions{}
	}
	var all []*model.Environment
	for _, e := range s.environments {
		if e.SpaceID == spaceID {
			all = append(all, e)
		}
	}
	total := int64(len(all))
	page := opts.Page
	if page <= 0 {
		page = 1
	}
	ps := opts.PageSize
	if ps <= 0 {
		ps = 200
	}
	start := (page - 1) * ps
	if start >= len(all) {
		return nil, total, nil
	}
	end := start + ps
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}
