package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultHTTPTimeout = 30 * time.Second

// BuiltinHTTP implements the "builtin-http" lifecycle hook.
// It sends an HTTP request and returns the parsed JSON response as output.
type BuiltinHTTP struct {
	client *http.Client
}

// NewBuiltinHTTP creates a new BuiltinHTTP implementation with the default timeout.
func NewBuiltinHTTP() *BuiltinHTTP {
	return &BuiltinHTTP{
		client: &http.Client{Timeout: defaultHTTPTimeout},
	}
}

// Name returns the hook implementation identifier.
func (h *BuiltinHTTP) Name() string { return "builtin-http" }

// ComponentType returns an empty string because this is a global hook implementation.
func (h *BuiltinHTTP) ComponentType() string { return "" }

// Execute sends an HTTP request based on input keys:
//   - method  (string, default "POST")
//   - url     (string, required)
//   - headers (optional): map[string]any（历史）或 []any 行对象 { "key","value" }（与模板 bfArray 一致）
//   - body    (any JSON-serialisable, optional)
//   - timeout (int or float64, seconds, optional)
//
// 2xx → success; non-2xx → error.
// Response body is decoded as JSON when possible; otherwise wrapped as
// {"body": "<text>", "statusCode": N}.
func (h *BuiltinHTTP) Execute(ctx HookCtx, input map[string]any) (map[string]any, error) {
	urlStr, _ := input["url"].(string)
	urlStr = normalizeHTTPURL(urlStr)
	if urlStr == "" {
		return nil, fmt.Errorf("builtin-http: input.url is required")
	}

	method := "POST"
	if m, _ := input["method"].(string); m != "" {
		method = strings.ToUpper(m)
	}

	// Build request body.
	var bodyReader io.Reader
	if body, ok := input["body"]; ok && body != nil {
		switch b := body.(type) {
		case string:
			s := strings.TrimSpace(b)
			if s != "" {
				var payload any
				if err := json.Unmarshal([]byte(s), &payload); err != nil {
					return nil, fmt.Errorf("builtin-http: body JSON: %w", err)
				}
				raw, err := json.Marshal(payload)
				if err != nil {
					return nil, fmt.Errorf("builtin-http: marshal body: %w", err)
				}
				bodyReader = bytes.NewReader(raw)
			}
		default:
			raw, err := json.Marshal(b)
			if err != nil {
				return nil, fmt.Errorf("builtin-http: marshal body: %w", err)
			}
			bodyReader = bytes.NewReader(raw)
		}
	}

	// Determine effective context (may be narrowed by per-request timeout).
	reqCtx := ctx.Ctx
	var cancelFn context.CancelFunc
	if secs := toFloat64(input["timeout"]); secs > 0 {
		reqCtx, cancelFn = context.WithTimeout(reqCtx, time.Duration(secs)*time.Second)
		defer cancelFn()
	}

	req, err := http.NewRequestWithContext(reqCtx, method, urlStr, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("builtin-http: create request: %w", err)
	}
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	applyRequestHeaders(req, input["headers"])

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("builtin-http: request: %w", err)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("builtin-http: non-2xx response %d: %s",
			resp.StatusCode, truncate(string(rawBody), 256))
	}

	// Try JSON decode; fall back to plain text wrapper.
	// 始终带上 statusCode，避免响应体为 {} 时 len(output)==0，导致任务步骤无法写入 ShareData、outputResult 为空。
	var parsed map[string]any
	if err := json.Unmarshal(rawBody, &parsed); err == nil && parsed != nil {
		out := map[string]any{"statusCode": resp.StatusCode}
		for k, v := range parsed {
			out[k] = v
		}
		return out, nil
	}
	return map[string]any{
		"body":       string(rawBody),
		"statusCode": resp.StatusCode,
	}, nil
}

func normalizeHTTPURL(raw string) string {
	urlStr := strings.TrimSpace(raw)
	if urlStr == "" || strings.Contains(urlStr, "://") {
		return urlStr
	}
	if strings.HasPrefix(urlStr, "//") {
		return "http:" + urlStr
	}
	if strings.HasPrefix(urlStr, "/") {
		return urlStr
	}
	return "http://" + urlStr
}

// toFloat64 converts numeric types to float64; returns 0 for unsupported types.
func toFloat64(v any) float64 {
	if v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case float32:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
