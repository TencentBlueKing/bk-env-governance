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

	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

const defaultTimeout = 15 * time.Second

// Client is a lightweight HTTP client for E2E tests.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	UserID     string
	// BearerToken is sent as "Authorization: Bearer <token>" when non-empty.
	// JWT 只证明平台身份，不携带蓝鲸用户态凭证。
	BearerToken string
	// PassthroughJSON 作为 X-Bkenvapi-Authorization 发送。
	PassthroughJSON string
	// BkUID / BkTicket 走 Cookie 登录；新建 BCS 等需要用户态网关凭证的用例用这条路径。
	BkUID    string
	BkTicket string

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
	ConfigSet   *ConfigSetClient
	SaaS        *SaaSClient
}

// Response represents an HTTP response with decoded JSON.
type Response struct {
	StatusCode int
	Headers    http.Header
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
	c.ConfigSet = &ConfigSetClient{client: c}
	c.SaaS = &SaaSClient{client: c}
	return c
}

// WithUser returns a shallow copy with a different user id.
func (c *Client) WithUser(userID string) *Client {
	clone := *c
	clone.UserID = userID
	clone.BearerToken = c.BearerToken
	clone.PassthroughJSON = c.PassthroughJSON
	clone.BkUID = c.BkUID
	clone.BkTicket = c.BkTicket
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
	clone.ConfigSet = &ConfigSetClient{client: &clone}
	clone.SaaS = &SaaSClient{client: &clone}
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
	if c.PassthroughJSON != "" {
		req.Header.Set(middleware.HeaderBkenvAPIAuthorization, c.PassthroughJSON)
	}
	if c.BkUID != "" {
		req.AddCookie(&http.Cookie{Name: "bk_uid", Value: c.BkUID})
	}
	if c.BkTicket != "" {
		req.AddCookie(&http.Cookie{Name: "bk_ticket", Value: c.BkTicket})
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
		Headers:    resp.Header.Clone(),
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
