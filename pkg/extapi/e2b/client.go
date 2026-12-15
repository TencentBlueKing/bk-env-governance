// Package e2b 提供 E2B 协议轻量客户端：控制面 connect 获取 envd 令牌，数据面执行短命令与上传文件。
//
// API Key、envd 令牌、命令与文件内容一律不入日志，日志只记录方法、路径、sandboxID、状态码与耗时。
package e2b

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
)

const maxErrorBody = 1024

// Client E2B 客户端，可并发使用。
type Client struct {
	apiURL     string
	sandboxURL string
	apiKey     string
	http       *http.Client
	logger     *zap.Logger
}

// New 校验配置并构造客户端。
func New(cfg Config) (*Client, error) {
	if cfg.APIURL == "" || cfg.SandboxURL == "" || cfg.APIKey == "" {
		return nil, fmt.Errorf("e2b: api_url, sandbox_url and api_key are required")
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{
		apiURL:     strings.TrimRight(cfg.APIURL, "/"),
		sandboxURL: strings.TrimRight(cfg.SandboxURL, "/"),
		apiKey:     cfg.APIKey,
		http:       hc,
		logger:     logger,
	}, nil
}

// ConnectSandbox 调用控制面只读查询获取 envd 令牌与版本，返回数据面会话。
// 使用 GET /sandboxes/{id} 而非 POST /connect，避免给长期沙箱引入或改写到期时间。
func (c *Client) ConnectSandbox(ctx context.Context, sandboxID string) (*Session, error) {
	return c.ConnectSandboxInNamespace(ctx, "", sandboxID)
}

// ConnectSandboxInNamespace 在指定命名空间下获取沙箱会话（使用平台级 Admin Key 时通过 X-Sandbox-Namespace 路由）。
func (c *Client) ConnectSandboxInNamespace(ctx context.Context, namespace, sandboxID string) (*Session, error) {
	ctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	path := "/sandboxes/" + url.PathEscape(sandboxID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiURL+path, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.apiKey)
	if namespace != "" {
		req.Header.Set("X-Sandbox-Namespace", namespace)
	}
	resp, err := c.do(req, sandboxID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s", ErrSandboxNotFound, sandboxID)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, readHTTPError(resp)
	}
	var body struct {
		SandboxID       string `json:"sandboxID"`
		EnvdVersion     string `json:"envdVersion"`
		EnvdAccessToken string `json:"envdAccessToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("e2b: decode connect response: %w", err)
	}
	return &Session{
		client:      c,
		sandboxID:   sandboxID,
		namespace:   namespace,
		token:       body.EnvdAccessToken,
		envdVersion: body.EnvdVersion,
	}, nil
}

// do 发送请求并记录摘要日志。
func (c *Client) do(req *http.Request, sandboxID string) (*http.Response, error) {
	start := time.Now()
	resp, err := c.http.Do(req)
	fields := []zap.Field{
		zap.String("method", req.Method),
		zap.String("path", req.URL.Path),
		zap.String("sandbox_id", sandboxID),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	}
	if err != nil {
		c.logger.Warn("e2b request failed", append(fields, zap.Error(err))...)
		return nil, fmt.Errorf("e2b http: %w", err)
	}
	c.logger.Info("e2b request", append(fields, zap.Int("status_code", resp.StatusCode))...)
	return resp, nil
}

func readHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	return &HTTPError{StatusCode: resp.StatusCode, Body: string(body)}
}
