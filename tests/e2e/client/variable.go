// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// VariableClient handles variable APIs.
type VariableClient struct {
	client *Client
}

// ListVariableOptions holds optional query params for List.
type ListVariableOptions struct {
	Page      int
	PageSize  int
	Scope     string
	ScopeID   string
	Type      string
	Keyword   string
	SortBy    string
	SortOrder string
}

// Create creates a variable in a space.
func (v *VariableClient) Create(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables", spaceID), payload)
}

// Get gets a variable by ID.
func (v *VariableClient) Get(ctx context.Context, spaceID, variableID string) (*Response, error) {
	return v.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/variables/%s", spaceID, variableID), nil)
}

// Update updates a variable by ID.
func (v *VariableClient) Update(
	ctx context.Context,
	spaceID, variableID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/variables/%s", spaceID, variableID), payload)
}

// Delete deletes a variable by ID.
func (v *VariableClient) Delete(
	ctx context.Context,
	spaceID, variableID string,
	changeReason string,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/variables/%s", spaceID, variableID)
	if changeReason != "" {
		path += "?changeReason=" + url.QueryEscape(changeReason)
	}
	return v.client.DoJSON(ctx, "DELETE", path, nil)
}

// List lists variables in a space with optional filters.
func (v *VariableClient) List(ctx context.Context, spaceID string, opts *ListVariableOptions) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/variables", spaceID)
	params := url.Values{}
	if opts != nil {
		if opts.Page > 0 {
			params.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.PageSize > 0 {
			params.Set("pageSize", strconv.Itoa(opts.PageSize))
		}
		if opts.Scope != "" {
			params.Set("scope", opts.Scope)
		}
		if opts.ScopeID != "" {
			params.Set("scopeId", opts.ScopeID)
		}
		if opts.Type != "" {
			params.Set("type", opts.Type)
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
	return v.client.DoJSON(ctx, "GET", path, nil)
}

// BatchCreate creates variables in batch.
func (v *VariableClient) BatchCreate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/batch", spaceID), payload)
}

// BatchUpdate updates variables in batch.
func (v *VariableClient) BatchUpdate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/variables/batch", spaceID), payload)
}

// BatchDelete deletes variables in batch.
func (v *VariableClient) BatchDelete(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/spaces/%s/variables/batch", spaceID), payload)
}

// Resolve resolves variables for a given scope.
func (v *VariableClient) Resolve(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/resolve", spaceID), payload)
}

// RenderTemplate renders a template with variables.
func (v *VariableClient) RenderTemplate(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/render", spaceID), payload)
}

// ValidateVariable validates variable input.
func (v *VariableClient) ValidateVariable(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/validate", spaceID), payload)
}

// ExportVariables exports variables from a space.
func (v *VariableClient) ExportVariables(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/export", spaceID), payload)
}

// ImportVariables imports variables into a space.
func (v *VariableClient) ImportVariables(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/import", spaceID), payload)
}

// GetVariableHistory gets the change history of a variable.
func (v *VariableClient) GetVariableHistory(
	ctx context.Context,
	spaceID, variableID string,
	page, pageSize int,
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/variables/%s/history", spaceID, variableID)
	if page > 0 || pageSize > 0 {
		params := url.Values{}
		if page > 0 {
			params.Set("page", strconv.Itoa(page))
		}
		if pageSize > 0 {
			params.Set("pageSize", strconv.Itoa(pageSize))
		}
		path += "?" + params.Encode()
	}
	return v.client.DoJSON(ctx, "GET", path, nil)
}

// RollbackVariable rolls a variable back to an earlier version.
func (v *VariableClient) RollbackVariable(
	ctx context.Context,
	spaceID, variableID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf("/api/v1/spaces/%s/variables/%s/rollback", spaceID, variableID)
	return v.client.DoJSON(ctx, "POST", path, payload)
}

// GetSecretValue gets the decrypted secret value of a variable.
func (v *VariableClient) GetSecretValue(ctx context.Context, spaceID, variableID string) (*Response, error) {
	payload := map[string]interface{}{
		"purpose": "e2e-get-secret-value",
	}
	return v.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/variables/%s/secret", spaceID, variableID), payload)
}
