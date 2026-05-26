// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// ComponentClient handles component APIs.
type ComponentClient struct {
	client *Client
}

// Template APIs

// RegisterTemplate registers a component template in a space.
func (c *ComponentClient) RegisterTemplate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/component-templates", spaceID), payload)
}

// GetTemplate gets a component template by ID.
func (c *ComponentClient) GetTemplate(ctx context.Context, templateID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/component-templates/%s", templateID), nil)
}

// UpdateTemplate updates a component template by ID.
func (c *ComponentClient) UpdateTemplate(
	ctx context.Context,
	templateID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/component-templates/%s", templateID), payload)
}

// DeleteTemplate deletes a component template by ID.
func (c *ComponentClient) DeleteTemplate(ctx context.Context, templateID string) (*Response, error) {
	return c.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/component-templates/%s", templateID), nil)
}

// ListTemplates lists component templates in a space with pagination.
func (c *ComponentClient) ListTemplates(
	ctx context.Context,
	spaceID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/component-templates?page=%d&pageSize=%d",
		spaceID,
		page,
		pageSize,
	)
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// SetTemplateStatus updates the status of a component template.
func (c *ComponentClient) SetTemplateStatus(ctx context.Context, templateID, status string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/component-templates/%s/status", templateID)
	return c.client.DoJSON(ctx, "PATCH", path, map[string]interface{}{
		"status": status,
	})
}

// Instance APIs

// CreateInstance creates a component instance in an environment.
func (c *ComponentClient) CreateInstance(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/components", spaceID, envID)
	return c.client.DoJSON(ctx, "POST", path, payload)
}

// GetInstance gets a component instance by ID.
func (c *ComponentClient) GetInstance(ctx context.Context, componentID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/components/%s", componentID), nil)
}

// UpdateInstance updates a component instance by ID.
func (c *ComponentClient) UpdateInstance(
	ctx context.Context,
	componentID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/components/%s", componentID), payload)
}

// DeleteInstance deletes a component instance by ID.
func (c *ComponentClient) DeleteInstance(ctx context.Context, componentID string) (*Response, error) {
	return c.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/components/%s", componentID), nil)
}

// ListInstances lists component instances in an environment with pagination.
func (c *ComponentClient) ListInstances(
	ctx context.Context,
	spaceID, envID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/environments/%s/components?page=%d&pageSize=%d",
		spaceID,
		envID,
		page,
		pageSize,
	)
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// ListInstancesByEnv lists component instances by environment with pagination.
func (c *ComponentClient) ListInstancesByEnv(
	ctx context.Context,
	spaceID, envID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/environments/%s/components?page=%d&pageSize=%d",
		spaceID,
		envID,
		page,
		pageSize,
	)
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// HealthCheck triggers a health check for a component instance.
func (c *ComponentClient) HealthCheck(ctx context.Context, componentID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/components/%s/health-check", componentID)
	return c.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// SyncStatus triggers a status sync for a component instance.
func (c *ComponentClient) SyncStatus(ctx context.Context, componentID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/components/%s/sync-status", componentID)
	return c.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// GetOutputValues retrieves the output values of a component instance.
func (c *ComponentClient) GetOutputValues(ctx context.Context, componentID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/components/%s/output-values", componentID), nil)
}

// CreateSharedInstance creates a shared component instance in a space.
func (c *ComponentClient) CreateSharedInstance(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/shared-components", spaceID), payload)
}

// ListSharedInstances lists shared component instances in a space.
func (c *ComponentClient) ListSharedInstances(
	ctx context.Context,
	spaceID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/shared-components?page=%d&pageSize=%d",
		spaceID,
		page,
		pageSize,
	)
	return c.client.DoJSON(ctx, "GET", path, nil)
}
