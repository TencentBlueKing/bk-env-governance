// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
)

// SpaceClient handles space APIs.
type SpaceClient struct {
	client *Client
}

// Create creates a space.
func (s *SpaceClient) Create(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return s.client.DoJSON(ctx, "POST", "/api/v1/spaces", payload)
}

// Get gets a space by ID.
func (s *SpaceClient) Get(ctx context.Context, spaceID string) (*Response, error) {
	return s.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s", spaceID), nil)
}

// Update updates a space by ID.
func (s *SpaceClient) Update(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return s.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s", spaceID), payload)
}

// Delete deletes a space and optionally forces deletion.
func (s *SpaceClient) Delete(ctx context.Context, spaceID string, force bool) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s?force=%t", spaceID, force)
	return s.client.DoJSON(ctx, "DELETE", path, nil)
}

// ListOptions contains optional filters for listing spaces.
type ListOptions struct {
	Status    string
	Owner     string
	Keyword   string
	Name      string
	SortBy    string
	SortOrder string
}

// List lists spaces with pagination.
func (s *SpaceClient) List(ctx context.Context, page, pageSize int) (*Response, error) {
	return s.ListWithOptions(ctx, page, pageSize, nil)
}

// ListWithOptions lists spaces with optional filters.
func (s *SpaceClient) ListWithOptions(ctx context.Context, page, pageSize int, opts *ListOptions) (*Response, error) {
	query := url.Values{}
	query.Set("page", fmt.Sprintf("%d", page))
	query.Set("pageSize", fmt.Sprintf("%d", pageSize))

	if opts != nil {
		if opts.Status != "" {
			query.Set("status", opts.Status)
		}
		if opts.Owner != "" {
			query.Set("owner", opts.Owner)
		}
		if opts.Keyword != "" {
			query.Set("keyword", opts.Keyword)
		}
		if opts.Name != "" {
			query.Set("name", opts.Name)
		}
		if opts.SortBy != "" {
			query.Set("sortBy", opts.SortBy)
		}
		if opts.SortOrder != "" {
			query.Set("sortOrder", opts.SortOrder)
		}
	}

	path := fmt.Sprintf("/api/v1/spaces?%s", query.Encode())
	return s.client.DoJSON(ctx, "GET", path, nil)
}

// Enable enables a space.
func (s *SpaceClient) Enable(ctx context.Context, spaceID string) (*Response, error) {
	return s.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/enable", spaceID), nil)
}

// Disable disables a space and can cascade to related resources.
func (s *SpaceClient) Disable(ctx context.Context, spaceID string, cascade bool) (*Response, error) {
	payload := map[string]interface{}{
		"cascade": cascade,
	}
	return s.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/disable", spaceID), payload)
}

// UpdateQuota updates the quota of a space.
func (s *SpaceClient) UpdateQuota(
	ctx context.Context,
	spaceID string,
	quota map[string]interface{},
) (*Response, error) {
	payload := map[string]interface{}{
		"quota": quota,
	}
	return s.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/quota", spaceID), payload)
}

// Statistics gets statistics for a space.
func (s *SpaceClient) Statistics(ctx context.Context, spaceID string) (*Response, error) {
	return s.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/statistics", spaceID), nil)
}

// CheckQuota checks whether a quota increment is allowed for a space.
func (s *SpaceClient) CheckQuota(
	ctx context.Context,
	spaceID string,
	resourceType string,
	increment int,
) (*Response, error) {
	payload := map[string]interface{}{
		"resourceType": resourceType,
		"increment":    increment,
	}
	return s.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/quota/check", spaceID), payload)
}

// ListAuthorizedBcsProjects 列出当前用户在指定 CC 业务下有权限的 BCS 容器项目。
// bkBizID <= 0 时不带查询参数，用于覆盖缺 bkBizId 的校验。
func (s *SpaceClient) ListAuthorizedBcsProjects(ctx context.Context, bkBizID int) (*Response, error) {
	path := "/api/v1/extapi/bcs/authorized-projects"
	if bkBizID > 0 {
		path += fmt.Sprintf("?bkBizId=%d", bkBizID)
	}
	return s.client.DoJSON(ctx, "GET", path, nil)
}

// SearchBkccBusinesses 搜索当前用户有权限的蓝鲸 CC 业务。
func (s *SpaceClient) SearchBkccBusinesses(ctx context.Context, keyword string) (*Response, error) {
	q := url.Values{}
	if keyword != "" {
		q.Set("keyword", keyword)
	}
	path := "/api/v1/extapi/bkcc/businesses"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return s.client.DoJSON(ctx, "GET", path, nil)
}
