// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// MemberClient handles member APIs.
type MemberClient struct {
	client *Client
}

// Add adds a member to a space.
func (m *MemberClient) Add(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/members", spaceID), payload)
}

// Get gets a member by user ID.
func (m *MemberClient) Get(ctx context.Context, spaceID, userID string) (*Response, error) {
	return m.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/members/%s", spaceID, userID), nil)
}

// Update updates a member by user ID.
func (m *MemberClient) Update(
	ctx context.Context,
	spaceID, userID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/members/%s", spaceID, userID), payload)
}

// Remove removes a member by user ID.
func (m *MemberClient) Remove(ctx context.Context, spaceID, userID string) (*Response, error) {
	return m.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/spaces/%s/members/%s", spaceID, userID), nil)
}

// List lists members in a space.
func (m *MemberClient) List(ctx context.Context, spaceID string) (*Response, error) {
	return m.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/members?page=1&pageSize=20", spaceID), nil)
}

// BatchAdd adds members to a space in batch.
func (m *MemberClient) BatchAdd(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/members/batch", spaceID), payload)
}

// BatchRemove removes members from a space in batch.
func (m *MemberClient) BatchRemove(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/spaces/%s/members/batch", spaceID), payload)
}

// CheckPermission checks a single permission in a space.
func (m *MemberClient) CheckPermission(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/permissions/check", spaceID), payload)
}

// BatchCheckPermissions checks multiple permissions in a space.
func (m *MemberClient) BatchCheckPermissions(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return m.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/permissions/batch-check", spaceID), payload)
}

// GetUserPermissions gets permissions for a user in a space.
func (m *MemberClient) GetUserPermissions(ctx context.Context, spaceID, userID string) (*Response, error) {
	return m.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/users/%s/permissions", spaceID, userID), nil)
}

// ListUserSpaces lists spaces visible to a user.
func (m *MemberClient) ListUserSpaces(ctx context.Context, userID string) (*Response, error) {
	return m.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/users/%s/spaces?page=1&pageSize=20", userID), nil)
}

// ListUserEnvironments lists environments visible to a user in a space.
func (m *MemberClient) ListUserEnvironments(ctx context.Context, spaceID, userID string) (*Response, error) {
	return m.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/users/%s/environments", spaceID, userID), nil)
}
