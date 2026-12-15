// Package apiclient provides a unified wrapper around oapi-codegen generated
// HTTP clients for the bkenv CLI. It handles Gateway data envelope unwrapping,
// authentication, and error response parsing.
package apiclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/internal/apiclient/audit"
	"github.com/Tencent/bk-env-governance/internal/apiclient/component"
	"github.com/Tencent/bk-env-governance/internal/apiclient/credential"
	"github.com/Tencent/bk-env-governance/internal/apiclient/dependency"
	"github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/apiclient/member"
	"github.com/Tencent/bk-env-governance/internal/apiclient/plugin"
	"github.com/Tencent/bk-env-governance/internal/apiclient/space"
	"github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/apiclient/variable"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// Client is the top-level API client that wraps all service-specific clients.
// It provides authentication injection and response handling middleware.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// New creates a new API client with the given server URL and auth token.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// BaseURL returns the configured API server URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// HTTPClient returns the underlying http.Client, suitable for passing
// to oapi-codegen generated NewClient constructors.
func (c *Client) HTTPClient() *http.Client {
	return c.httpClient
}

// AuthRequestEditor returns a RequestEditorFn that injects the Bearer token
// into every request. Use as a request editor option with generated clients.
func (c *Client) AuthRequestEditor(ctx context.Context, req *http.Request) error {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/json")
	return nil
}

// SpaceClient creates the typed space service client with shared transport and auth editor.
func (c *Client) SpaceClient() (*space.Client, error) {
	return space.NewClient(
		c.baseURL,
		space.WithHTTPClient(c.httpClient),
		space.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// EnvironmentClient creates the typed environment service client with shared transport and auth editor.
func (c *Client) EnvironmentClient() (*environment.Client, error) {
	return environment.NewClient(
		c.baseURL,
		environment.WithHTTPClient(c.httpClient),
		environment.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// ComponentClient creates the typed component service client with shared transport and auth editor.
func (c *Client) ComponentClient() (*component.Client, error) {
	return component.NewClient(
		c.baseURL,
		component.WithHTTPClient(c.httpClient),
		component.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// MemberClient creates the typed member service client with shared transport and auth editor.
func (c *Client) MemberClient() (*member.Client, error) {
	return member.NewClient(
		c.baseURL,
		member.WithHTTPClient(c.httpClient),
		member.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// VariableClient creates the typed variable service client with shared transport and auth editor.
func (c *Client) VariableClient() (*variable.Client, error) {
	return variable.NewClient(
		c.baseURL,
		variable.WithHTTPClient(c.httpClient),
		variable.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// CredentialClient creates the typed credential service client with shared transport and auth editor.
func (c *Client) CredentialClient() (*credential.Client, error) {
	return credential.NewClient(
		c.baseURL,
		credential.WithHTTPClient(c.httpClient),
		credential.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// TaskClient creates the typed task service client with shared transport and auth editor.
func (c *Client) TaskClient() (*task.Client, error) {
	return task.NewClient(
		c.baseURL,
		task.WithHTTPClient(c.httpClient),
		task.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// PluginClient creates the typed plugin service client with shared transport and auth editor.
func (c *Client) PluginClient() (*plugin.Client, error) {
	return plugin.NewClient(
		c.baseURL,
		plugin.WithHTTPClient(c.httpClient),
		plugin.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// AuditClient creates the typed audit service client with shared transport and auth editor.
func (c *Client) AuditClient() (*audit.Client, error) {
	return audit.NewClient(
		c.baseURL,
		audit.WithHTTPClient(c.httpClient),
		audit.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// DependencyClient creates the typed dependency service client with shared transport and auth editor.
func (c *Client) DependencyClient() (*dependency.Client, error) {
	return dependency.NewClient(
		c.baseURL,
		dependency.WithHTTPClient(c.httpClient),
		dependency.WithRequestEditorFn(c.AuthRequestEditor),
	)
}

// DataEnvelope is the Gateway wrapper: {"data": <inner>}.
type DataEnvelope struct {
	Data json.RawMessage `json:"data"`
}

// ErrorEnvelope is the standard error format from Gateway.
type ErrorEnvelope struct {
	Error APIErrorBody `json:"error"`
}

// APIErrorBody is the body of an error response.
type APIErrorBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	System  string        `json:"system"`
	Details []ErrorDetail `json:"details"`
}

// ErrorDetail is a service-level error detail entry.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// APIError represents a parsed API error suitable for display.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Details    []ErrorDetail
}

// Error implements the error interface with a human-readable format.
// The gateway parses the service code out of the message into details, so a
// detail whose code and text both already appear in Message carries nothing
// new and is skipped. This covers both emitted shapes, "CODE: text" and
// "[CODE] text".
func (e *APIError) Error() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("API error [%d] %s: %s", e.StatusCode, e.Code, redact.RedactText(e.Message)))
	for _, d := range e.Details {
		if strings.Contains(e.Message, d.Code) && strings.Contains(e.Message, d.Message) {
			continue
		}
		b.WriteString(fmt.Sprintf("\n  %s: %s", d.Code, redact.RedactText(d.Message)))
	}
	return b.String()
}

// ParseResponse reads an http.Response, checks for errors, unwraps the
// Gateway data envelope, and returns the inner JSON data.
// Callers should json.Unmarshal the result into their expected response type.
func ParseResponse(resp *http.Response) (json.RawMessage, error) {
	if resp == nil {
		return nil, fmt.Errorf("nil response")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	// Handle errors
	if resp.StatusCode >= 400 {
		return nil, parseAPIError(body, resp.StatusCode)
	}

	// 204 No Content
	if resp.StatusCode == 204 || len(body) == 0 {
		return nil, nil
	}

	// Unwrap {"data": ...} envelope
	var envelope DataEnvelope
	if err := json.Unmarshal(body, &envelope); err == nil && len(envelope.Data) > 0 {
		return envelope.Data, nil
	}

	// Fallback: return raw body if not wrapped
	return body, nil
}

// ParseResponseInto is a convenience that calls ParseResponse and then
// unmarshals the inner data into the target value.
func ParseResponseInto(resp *http.Response, target interface{}) error {
	data, err := ParseResponse(resp)
	if err != nil {
		return err
	}
	if data == nil || target == nil {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("unmarshaling response: %w", err)
	}
	return nil
}

// ParseResponseRaw reads an http.Response, checks for errors, and returns
// the unwrapped data as a generic map. Useful for printer output where
// strong typing is not needed.
func ParseResponseRaw(resp *http.Response) (map[string]interface{}, error) {
	data, err := ParseResponse(resp)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing response as map: %w", err)
	}
	return result, nil
}

// parseAPIError parses the Gateway error response format.
func parseAPIError(body []byte, statusCode int) *APIError {
	var envelope ErrorEnvelope
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Error.Code != "" {
		return &APIError{
			StatusCode: statusCode,
			Code:       envelope.Error.Code,
			Message:    envelope.Error.Message,
			Details:    envelope.Error.Details,
		}
	}

	// Fallback for non-standard errors: truncate and redact before surfacing.
	msg := string(body)
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	msg = redact.RedactText(msg)
	return &APIError{
		StatusCode: statusCode,
		Code:       "UNKNOWN",
		Message:    msg,
	}
}
