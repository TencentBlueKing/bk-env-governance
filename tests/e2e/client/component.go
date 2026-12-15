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

// ListPublishedTemplates lists templates filtered by published status and enabled=true.
func (c *ComponentClient) ListPublishedTemplates(ctx context.Context, spaceID string) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/component-templates?page=1&pageSize=200&status=published&enabled=true",
		spaceID,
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

// DiscardDraft discards the draft of a component instance.
func (c *ComponentClient) DiscardDraft(
	ctx context.Context,
	componentID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/components/%s/discard-draft", componentID), payload)
}

// DeleteInstance deletes a component instance by ID.
func (c *ComponentClient) DeleteInstance(ctx context.Context, componentID string) (*Response, error) {
	return c.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/components/%s", componentID), nil)
}

// DeleteInstanceWithForce deletes a component instance; force skips the dependents check.
func (c *ComponentClient) DeleteInstanceWithForce(
	ctx context.Context, componentID string, force bool,
) (*Response, error) {
	return c.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/components/%s?force=%t", componentID, force), nil)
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

// ExecuteAction triggers a custom action declared by the component template.
func (c *ComponentClient) ExecuteAction(
	ctx context.Context,
	spaceID, componentID, actionName string,
	inputParams map[string]interface{},
) (*Response, error) {
	payload := map[string]interface{}{"spaceId": spaceID}
	if inputParams != nil {
		payload["inputParams"] = inputParams
	}
	path := fmt.Sprintf("/api/v1/components/%s/actions/%s", componentID, actionName)
	return c.client.DoJSON(ctx, "POST", path, payload)
}

// GetOutputValues retrieves the output values of a component instance.
func (c *ComponentClient) GetOutputValues(ctx context.Context, componentID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/components/%s/output-values", componentID), nil)
}

// CreateConsoleSession requests a temporary WebConsole session URL for a sandbox instance.
func (c *ComponentClient) CreateConsoleSession(
	ctx context.Context,
	spaceID, componentID, environmentID, instanceName string,
) (*Response, error) {
	payload := map[string]interface{}{}
	if environmentID != "" {
		payload["environmentId"] = environmentID
	}
	if instanceName != "" {
		payload["instanceName"] = instanceName
	}
	path := fmt.Sprintf("/api/v1/spaces/%s/components/%s/console-sessions", spaceID, componentID)
	return c.client.DoJSON(ctx, "POST", path, payload)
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

// CreateSpaceScopedComponent creates a space-scoped component instance.
func (c *ComponentClient) CreateSpaceScopedComponent(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components", spaceID), payload)
}

// GetSpaceScopedComponent gets a space-scoped component instance.
func (c *ComponentClient) GetSpaceScopedComponent(
	ctx context.Context,
	spaceID, componentID string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components/%s", spaceID, componentID)
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// UpdateSpaceScopedComponent updates a space-scoped component instance.
func (c *ComponentClient) UpdateSpaceScopedComponent(
	ctx context.Context,
	spaceID, componentID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components/%s", spaceID, componentID)
	return c.client.DoJSON(ctx, "PUT", path, payload)
}

// DeleteSpaceScopedComponent deletes a space-scoped component instance.
func (c *ComponentClient) DeleteSpaceScopedComponent(
	ctx context.Context,
	spaceID, componentID string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components/%s", spaceID, componentID)
	return c.client.DoJSON(ctx, "DELETE", path, nil)
}

// DeleteSpaceScopedComponentSkipCleanup deletes only the platform record of a space-scoped component,
// leaving its cloud resources in place.
func (c *ComponentClient) DeleteSpaceScopedComponentSkipCleanup(
	ctx context.Context,
	spaceID, componentID string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components/%s?skipCleanup=true", spaceID, componentID)
	return c.client.DoJSON(ctx, "DELETE", path, nil)
}

// ListSpaceScopedComponents lists space-scoped component instances in a space.
func (c *ComponentClient) ListSpaceScopedComponents(
	ctx context.Context,
	spaceID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/space-scoped-components?page=%d&pageSize=%d",
		spaceID,
		page,
		pageSize,
	)
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// DeploySpaceScopedComponent triggers the dedicated deploy entry point for a space-scoped
// component, driving it through the task pipeline so it produces a real Status/OutputValues.
func (c *ComponentClient) DeploySpaceScopedComponent(
	ctx context.Context,
	spaceID, componentID string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/space-scoped-components/%s/deploy", spaceID, componentID)
	return c.client.DoJSON(ctx, "POST", path, nil)
}
