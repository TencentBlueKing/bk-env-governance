// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultTimeout = 15 * time.Second

// Client is a lightweight HTTP client for E2E tests.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	UserID     string
	// BearerToken is sent as "Authorization: Bearer <token>" when non-empty (E2E security tests).
	BearerToken string

	Space       *SpaceClient
	Environment *EnvironmentClient
	Component   *ComponentClient
	Dependency  *DependencyClient
	Member      *MemberClient
	Task        *TaskClient
	Variable    *VariableClient
	Credential  *CredentialClient
	Audit       *AuditClient
	Plugin      *PluginClient
}

// Response represents an HTTP response with decoded JSON.
type Response struct {
	StatusCode int
	Body       []byte
	JSON       map[string]interface{}
}

// New creates a new E2E client.
func New(baseURL string) *Client {
	c := &Client{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: defaultTimeout,
		},
		UserID: "e2e-user",
	}
	c.Space = &SpaceClient{client: c}
	c.Environment = &EnvironmentClient{client: c}
	c.Component = &ComponentClient{client: c}
	c.Dependency = &DependencyClient{client: c}
	c.Member = &MemberClient{client: c}
	c.Task = &TaskClient{client: c}
	c.Variable = &VariableClient{client: c}
	c.Credential = &CredentialClient{client: c}
	c.Audit = &AuditClient{client: c}
	c.Plugin = &PluginClient{client: c}
	return c
}

// WithUser returns a shallow copy with a different user id.
func (c *Client) WithUser(userID string) *Client {
	clone := *c
	clone.UserID = userID
	clone.BearerToken = c.BearerToken
	clone.Space = &SpaceClient{client: &clone}
	clone.Environment = &EnvironmentClient{client: &clone}
	clone.Component = &ComponentClient{client: &clone}
	clone.Dependency = &DependencyClient{client: &clone}
	clone.Member = &MemberClient{client: &clone}
	clone.Task = &TaskClient{client: &clone}
	clone.Variable = &VariableClient{client: &clone}
	clone.Credential = &CredentialClient{client: &clone}
	clone.Audit = &AuditClient{client: &clone}
	clone.Plugin = &PluginClient{client: &clone}
	return &clone
}

// DoJSON executes an HTTP request and decodes JSON response.
func (c *Client) DoJSON(ctx context.Context, method, path string, body any) (*Response, error) {
	fullURL := fmt.Sprintf("%s%s", c.BaseURL, path)
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reader = bytes.NewBuffer(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.UserID != "" {
		req.Header.Set("X-User-Id", c.UserID)
		req.Header.Set("X-User-Name", c.UserID)
	}
	if c.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.BearerToken)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	response := &Response{
		StatusCode: resp.StatusCode,
		Body:       bodyBytes,
	}

	if len(bodyBytes) > 0 {
		var payload map[string]interface{}
		if err := json.Unmarshal(bodyBytes, &payload); err == nil {
			// Unwrap {"data": ...} envelope added by Gateway's DataWrapperMarshaler.
			// This lets all test code access fields directly (e.g. resp.JSON["space"])
			// without knowing about the data wrapper layer.
			if data, ok := payload["data"]; ok {
				if dataMap, ok := data.(map[string]interface{}); ok {
					payload = dataMap
				}
			}
			response.JSON = payload
		}
	}

	if resp.StatusCode >= http.StatusBadRequest {
		return response, fmt.Errorf("http %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return response, nil
}
