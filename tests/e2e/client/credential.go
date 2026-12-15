// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// CredentialClient handles credential APIs.
type CredentialClient struct {
	client *Client
}

// ListCredentialOptions holds optional query params for List.
type ListCredentialOptions struct {
	Page      int
	PageSize  int
	Type      string
	Status    string
	Provider  string
	Keyword   string
	SortBy    string
	SortOrder string
}

// Create creates a credential in a space.
func (c *CredentialClient) Create(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/credentials", spaceID), payload)
}

// Get gets a credential by ID.
func (c *CredentialClient) Get(ctx context.Context, spaceID, credentialID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/credentials/%s", spaceID, credentialID), nil)
}

// Update updates a credential by ID.
func (c *CredentialClient) Update(
	ctx context.Context,
	spaceID, credentialID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/credentials/%s", spaceID, credentialID), payload)
}

// Delete deletes a credential by ID.
func (c *CredentialClient) Delete(ctx context.Context, spaceID, credentialID string, force bool) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/credentials/%s", spaceID, credentialID)
	if force {
		path += "?force=true"
	}
	return c.client.DoJSON(ctx, "DELETE", path, nil)
}

// List lists credentials in a space with optional filters.
func (c *CredentialClient) List(ctx context.Context, spaceID string, opts *ListCredentialOptions) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/credentials", spaceID)
	params := url.Values{}
	if opts != nil {
		if opts.Page > 0 {
			params.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.PageSize > 0 {
			params.Set("pageSize", strconv.Itoa(opts.PageSize))
		}
		if opts.Type != "" {
			params.Set("type", opts.Type)
		}
		if opts.Status != "" {
			params.Set("status", opts.Status)
		}
		if opts.Provider != "" {
			params.Set("provider", opts.Provider)
		}
		if opts.Keyword != "" {
			params.Set("keyword", opts.Keyword)
		}
		if opts.SortBy != "" {
			params.Set("sortBy", opts.SortBy)
		}
		if opts.SortOrder != "" {
			params.Set("sortOrder", opts.SortOrder)
		}
	}
	if len(params) == 0 {
		params.Set("page", "1")
		params.Set("pageSize", "20")
	}
	path += "?" + params.Encode()
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// Enable enables a credential by ID.
func (c *CredentialClient) Enable(ctx context.Context, spaceID, credentialID string) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/credentials/%s/enable", spaceID, credentialID), nil)
}

// Disable disables a credential by ID.
func (c *CredentialClient) Disable(ctx context.Context, spaceID, credentialID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/credentials/%s/disable", spaceID, credentialID)
	return c.client.DoJSON(ctx, "POST", path, nil)
}

// ListCredentialTypes GET /api/v1/credential-types，可选 provider。
func (c *CredentialClient) ListCredentialTypes(ctx context.Context, provider string) (*Response, error) {
	path := "/api/v1/credential-types"
	if provider != "" {
		path += "?provider=" + url.QueryEscape(provider)
	}
	return c.client.DoJSON(ctx, "GET", path, nil)
}

// GetData 请求已下线的明文读取路由，仅用于断言网关不再暴露该接口。
func (c *CredentialClient) GetData(
	ctx context.Context,
	spaceID, credentialID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/credentials/%s/data", spaceID, credentialID)
	return c.client.DoJSON(ctx, "POST", path, payload)
}

// Verify checks whether credential ciphertext can be decrypted.
func (c *CredentialClient) Verify(ctx context.Context, spaceID, credentialID string) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/credentials/%s/verify", spaceID, credentialID)
	return c.client.DoJSON(ctx, "POST", path, map[string]interface{}{})
}
