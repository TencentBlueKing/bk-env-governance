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
func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "API error [%d] %s: %s", e.StatusCode, e.Code, e.Message)
	for _, d := range e.Details {
		fmt.Fprintf(&b, "\n  %s: %s", d.Code, d.Message)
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

	// Fallback for non-standard errors
	msg := string(body)
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	return &APIError{
		StatusCode: statusCode,
		Code:       "UNKNOWN",
		Message:    msg,
	}
}
