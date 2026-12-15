// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
)

// ConfigSetClient handles configSet (配置集) APIs.
type ConfigSetClient struct {
	client *Client
}

func configSetPath(spaceID, name string) string {
	return fmt.Sprintf("/api/v1/spaces/%s/configsets/%s", spaceID, url.PathEscape(name))
}

// Create creates a configSet in a space.
func (c *ConfigSetClient) Create(
	ctx context.Context, spaceID string, payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/configsets", spaceID), payload)
}

// Update updates a configSet by name.
func (c *ConfigSetClient) Update(
	ctx context.Context, spaceID, name string, payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "PUT", configSetPath(spaceID, name), payload)
}

// Get 读取配置集当前文件。
func (c *ConfigSetClient) Get(ctx context.Context, spaceID, name string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", configSetPath(spaceID, name), nil)
}

// List lists configSets in a space.
func (c *ConfigSetClient) List(ctx context.Context, spaceID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/configsets?pageSize=100", spaceID), nil)
}

// Delete deletes a configSet by name.
func (c *ConfigSetClient) Delete(ctx context.Context, spaceID, name string) (*Response, error) {
	return c.client.DoJSON(ctx, "DELETE", configSetPath(spaceID, name), nil)
}

// ListReferences lists references of a configSet.
func (c *ConfigSetClient) ListReferences(ctx context.Context, spaceID, name string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", configSetPath(spaceID, name)+"/references", nil)
}
