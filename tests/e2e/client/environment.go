// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// EnvironmentClient handles environment APIs.
type EnvironmentClient struct {
	client *Client
}

// Create creates an environment in a space.
func (e *EnvironmentClient) Create(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return e.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/environments", spaceID), payload)
}

// Get gets an environment by ID.
func (e *EnvironmentClient) Get(ctx context.Context, spaceID, envID string) (*Response, error) {
	return e.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/environments/%s", spaceID, envID), nil)
}

// Update updates an environment by ID.
func (e *EnvironmentClient) Update(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	return e.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/environments/%s", spaceID, envID), payload)
}

// Delete deletes an environment by ID.
func (e *EnvironmentClient) Delete(ctx context.Context, spaceID, envID string) (*Response, error) {
	return e.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/spaces/%s/environments/%s", spaceID, envID), nil)
}

// List lists environments in a space.
func (e *EnvironmentClient) List(ctx context.Context, spaceID string) (*Response, error) {
	return e.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/environments?page=1&pageSize=20", spaceID), nil)
}

// ListWithPagination lists environments in a space with pagination.
func (e *EnvironmentClient) ListWithPagination(
	ctx context.Context,
	spaceID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/environments?page=%d&pageSize=%d",
		spaceID,
		page,
		pageSize,
	)
	return e.client.DoJSON(ctx, "GET", path, nil)
}

// Deploy starts deployment for an environment.
func (e *EnvironmentClient) Deploy(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/deploy", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// Stop stops an environment.
func (e *EnvironmentClient) Stop(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/stop", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// Destroy destroys an environment.
func (e *EnvironmentClient) Destroy(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/destroy", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// SaveCanvas saves the environment canvas state.
func (e *EnvironmentClient) SaveCanvas(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/save-canvas", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, payload)
}

// Archive archives an environment.
func (e *EnvironmentClient) Archive(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/archive", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// Unarchive restores an archived environment.
func (e *EnvironmentClient) Unarchive(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/unarchive", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// Restart restarts an environment.
func (e *EnvironmentClient) Restart(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/restart", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// DeleteWithForce deletes an environment and optionally forces deletion.
func (e *EnvironmentClient) DeleteWithForce(ctx context.Context, spaceID, envID string, force bool) (*Response, error) {
	url := fmt.Sprintf("/api/v1/spaces/%s/environments/%s", spaceID, envID)
	if force {
		url += "?force=true"
	}
	return e.client.DoJSON(ctx, "DELETE", url, nil)
}

// RegisterEnvironmentTemplate registers an environment-level template.
func (e *EnvironmentClient) RegisterEnvironmentTemplate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environment-templates", spaceID)
	return e.client.DoJSON(ctx, "POST", path, payload)
}

// PublishEnvironmentTemplate publishes an environment template.
func (e *EnvironmentClient) PublishEnvironmentTemplate(
	ctx context.Context,
	spaceID, templateID string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environment-templates/%s/publish", spaceID, templateID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// DeleteEnvironmentTemplate deletes an environment template.
func (e *EnvironmentClient) DeleteEnvironmentTemplate(
	ctx context.Context,
	spaceID, templateID string,
	force bool,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environment-templates/%s", spaceID, templateID)
	if force {
		path += "?force=true"
	}
	return e.client.DoJSON(ctx, "DELETE", path, nil)
}

// CreateFromTemplate creates an environment from an environment template.
func (e *EnvironmentClient) CreateFromTemplate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/from-template", spaceID)
	return e.client.DoJSON(ctx, "POST", path, payload)
}

// Clone clones an environment into a new one in the same space.
func (e *EnvironmentClient) Clone(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/clone", spaceID)
	return e.client.DoJSON(ctx, "POST", path, payload)
}

// PreviewDeploy returns a preview of pending changes that will be deployed.
func (e *EnvironmentClient) PreviewDeploy(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/preview-deploy", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}
