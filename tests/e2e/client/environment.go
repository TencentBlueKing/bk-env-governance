// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
)

// EnvironmentClient handles environment APIs.
type EnvironmentClient struct {
	client *Client
}

// ListBcsProjects 列出空间已关联的 BCS 容器项目。
func (e *EnvironmentClient) ListBcsProjects(ctx context.Context, spaceID string) (*Response, error) {
	return e.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/bcs-projects", spaceID), nil)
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
	return e.DeployWithOptions(ctx, spaceID, envID, map[string]interface{}{})
}

// DeployWithOptions 按给定请求体部署环境，支持 orderedSteps。
func (e *EnvironmentClient) DeployWithOptions(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/deploy", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, payload)
}

// Stop stops an environment.
func (e *EnvironmentClient) Stop(ctx context.Context, spaceID, envID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/stop", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}

// Destroy destroys an environment (full teardown).
func (e *EnvironmentClient) Destroy(ctx context.Context, spaceID, envID string) (*Response, error) {
	return e.DestroyWithOptions(ctx, spaceID, envID, map[string]interface{}{})
}

// DestroyWithOptions destroys an environment with optional body fields (e.g. dryRun).
func (e *EnvironmentClient) DestroyWithOptions(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	if payload == nil {
		payload = map[string]interface{}{}
	}
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/destroy", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, payload)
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

// ExportYAML exports an environment as a declarative YAML manifest.
func (e *EnvironmentClient) ExportYAML(ctx context.Context, spaceID, envID string) (*Response, error) {
	return e.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/environments/%s/export-yaml", spaceID, envID), nil)
}

// ExportYAMLWithVersion exports an environment manifest in the given manifest version ("1" / "2").
func (e *EnvironmentClient) ExportYAMLWithVersion(
	ctx context.Context,
	spaceID, envID, version string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/export-yaml?manifestVersion=%s", spaceID, envID, version)
	return e.client.DoJSON(ctx, "GET", path, nil)
}

// ApplyYAML applies a declarative environment manifest in the target space.
func (e *EnvironmentClient) ApplyYAML(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return e.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/environments/apply", spaceID), payload)
}

// ListTemplates 按查询参数列出空间模板。
func (e *EnvironmentClient) ListTemplates(ctx context.Context, spaceID string, query url.Values) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environment-templates", spaceID)
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return e.client.DoJSON(ctx, "GET", path, nil)
}

// GetTemplate 读取空间环境模板详情。
func (e *EnvironmentClient) GetTemplate(ctx context.Context, spaceID, templateID string) (*Response, error) {
	return e.client.DoJSON(ctx, "GET", environmentTemplatePath(spaceID, templateID), nil)
}

// UpdateTemplate 更新空间环境模板。
func (e *EnvironmentClient) UpdateTemplate(
	ctx context.Context, spaceID, templateID string, body map[string]any,
) (*Response, error) {
	return e.client.DoJSON(ctx, "PUT", environmentTemplatePath(spaceID, templateID), body)
}

// SetTemplateEnabled 修改环境模板启用状态。
func (e *EnvironmentClient) SetTemplateEnabled(
	ctx context.Context, spaceID, templateID string, enabled bool,
) (*Response, error) {
	return e.client.DoJSON(ctx, "PATCH", environmentTemplatePath(spaceID, templateID)+"/enabled", map[string]any{
		"enabled": enabled,
	})
}

// SaveAsTemplate 将来源环境保存为模板。
func (e *EnvironmentClient) SaveAsTemplate(
	ctx context.Context, spaceID, envID string, body map[string]any,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/save-as-template", spaceID, envID)
	return e.client.DoJSON(ctx, "POST", path, body)
}

func environmentTemplatePath(spaceID, templateID string) string {
	return fmt.Sprintf("/api/v1/spaces/%s/environment-templates/%s", spaceID, templateID)
}
