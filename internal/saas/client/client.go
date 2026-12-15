// Package client 封装 saas-server 面向 bkenv 及多外部平台/蓝鲸网关服务的统一服务端 HTTP 客户端。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

const (
	defaultClientTimeout = 30 * time.Second
	defaultRetryBackoff  = 100 * time.Millisecond
	defaultGetRetries    = 2

	headerContentType        = "Content-Type"
	headerAccept             = "Accept"
	headerRequestID          = "X-Request-Id"
	headerCookie             = "Cookie"
	headerAuthorization      = "Authorization"
	headerUserAgent          = "User-Agent"
	headerBkapiAuthorization = "X-Bkapi-Authorization"
	headerBkenvAuthorization = "X-Bkenvapi-Authorization"
)

// APIError 表示下游 HTTP 接口返回非 2xx 状态码时的结构化错误。
type APIError struct {
	Service    string
	StatusCode int
	Code       string
	Message    string
	RawBody    string
}

// Error 返回易读的下游错误信息。
func (e *APIError) Error() string {
	if e.Code != "" && e.Message != "" {
		return fmt.Sprintf("upstream %s error (status=%d, code=%s): %s", e.Service, e.StatusCode, e.Code, e.Message)
	}
	if e.Message != "" {
		return fmt.Sprintf("upstream %s error (status=%d): %s", e.Service, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("upstream %s error (status=%d): %s", e.Service, e.StatusCode, e.RawBody)
}

// Options 定义单个上游 HTTP 客户端的构造参数。
type Options struct {
	ServiceName   string
	Mode          string
	Endpoint      string
	Timeout       time.Duration
	Retries       int
	RetryBackoff  time.Duration
	StaticHeaders map[string]string
	APIGW         config.APIGWConfig
	UserAgent     string
	HTTPClient    *http.Client
	// Credential 定义出站请求携带的用户凭证策略（config.Credential*），空值视为 none。
	Credential string
	// UnwrapData 为 true 时，成功响应若包含顶层 data 字段则先剥壳再反序列化（bkenv 网关统一以 {"data": ...} 包装）。
	UnwrapData bool
}

// Client 面向 Go 业务 Handler 提供统一出站调用、凭证透传、幂等重试与错误解析。
type Client struct {
	serviceName   string
	mode          string
	baseURL       string
	retries       int
	retryBackoff  time.Duration
	staticHeaders map[string]string
	apigw         config.APIGWConfig
	userAgent     string
	httpClient    *http.Client
	credential    string
	unwrapData    bool
}

// New 创建单个上游服务的 HTTP 客户端。
func New(opts Options) (*Client, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(opts.Endpoint), "/")
	if endpoint == "" {
		return nil, errors.New("client endpoint must not be empty")
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = config.UpstreamModeDirect
	}
	if mode == config.UpstreamModeAPIGW {
		if strings.TrimSpace(opts.APIGW.AppCode) == "" || strings.TrimSpace(opts.APIGW.AppSecret) == "" {
			return nil, fmt.Errorf("service %q: apigw app_code and app_secret are required", opts.ServiceName)
		}
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultClientTimeout
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	backoff := opts.RetryBackoff
	if backoff <= 0 {
		backoff = defaultRetryBackoff
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = "bkenv-saas"
	}

	credential := strings.ToLower(strings.TrimSpace(opts.Credential))
	switch credential {
	case "":
		credential = config.CredentialNone
	case config.CredentialNone, config.CredentialTicket, config.CredentialForward:
	default:
		return nil, fmt.Errorf("service %q: unsupported credential %q", opts.ServiceName, opts.Credential)
	}

	headers := make(map[string]string, len(opts.StaticHeaders))
	for k, v := range opts.StaticHeaders {
		headers[k] = v
	}

	return &Client{
		serviceName:   opts.ServiceName,
		mode:          mode,
		baseURL:       endpoint,
		retries:       opts.Retries,
		retryBackoff:  backoff,
		staticHeaders: headers,
		apigw:         opts.APIGW,
		userAgent:     ua,
		httpClient:    httpClient,
		credential:    credential,
		unwrapData:    opts.UnwrapData,
	}, nil
}

// ServiceName 返回客户端对应的服务名。
func (c *Client) ServiceName() string {
	return c.serviceName
}

// Mode 返回客户端传输模式（direct / apigw）。
func (c *Client) Mode() string {
	return c.mode
}

// GetJSON 发起 GET 请求并将 JSON 响应反序列化至 respOut。
func (c *Client) GetJSON(ctx context.Context, path string, respOut any) error {
	return c.DoJSON(ctx, http.MethodGet, path, nil, respOut)
}

// PostJSON 发起 POST JSON 请求并将响应反序列化至 respOut（同时满足 authz.JSONPoster）。
func (c *Client) PostJSON(ctx context.Context, path string, reqBody any, respOut any) error {
	return c.DoJSON(ctx, http.MethodPost, path, reqBody, respOut)
}

// PutJSON 发起 PUT JSON 请求并将响应反序列化至 respOut。
func (c *Client) PutJSON(ctx context.Context, path string, reqBody any, respOut any) error {
	return c.DoJSON(ctx, http.MethodPut, path, reqBody, respOut)
}

// DeleteJSON 发起 DELETE 请求并将响应反序列化至 respOut。
func (c *Client) DeleteJSON(ctx context.Context, path string, reqBody any, respOut any) error {
	return c.DoJSON(ctx, http.MethodDelete, path, reqBody, respOut)
}

// DoJSON 执行 JSON HTTP 调用，自动透传 context 中的用户凭证与 X-Request-Id，并对幂等方法执行安全重试。
func (c *Client) DoJSON(ctx context.Context, method, path string, reqBody any, respOut any) error {
	var bodyBytes []byte
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyBytes = raw
	}

	fullURL := c.baseURL + "/" + strings.TrimLeft(path, "/")
	maxAttempts := 1
	if isIdempotentMethod(method) && c.retries > 0 {
		maxAttempts += c.retries
	}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		statusCode, respBody, err := c.doOnce(ctx, method, fullURL, bodyBytes)
		if err != nil {
			lastErr = err
			if attempt < maxAttempts && ctx.Err() == nil {
				if waitErr := waitBackoff(ctx, c.retryBackoff*time.Duration(attempt)); waitErr != nil {
					return waitErr
				}
				continue
			}
			return err
		}

		if statusCode >= 200 && statusCode < 300 {
			if err := decodeSuccessBody(respBody, respOut, c.unwrapData); err != nil {
				return fmt.Errorf("decode %s response: %w", c.serviceName, err)
			}
			return nil
		}

		apiErr := parseAPIError(c.serviceName, statusCode, respBody)
		lastErr = apiErr
		if attempt < maxAttempts && isRetryableStatus(statusCode) && isIdempotentMethod(method) {
			if waitErr := waitBackoff(ctx, c.retryBackoff*time.Duration(attempt)); waitErr != nil {
				return waitErr
			}
			continue
		}
		return apiErr
	}

	return lastErr
}

func (c *Client) doOnce(ctx context.Context, method, fullURL string, bodyBytes []byte) (int, []byte, error) {
	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return 0, nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set(headerAccept, "application/json")
	if len(bodyBytes) > 0 {
		req.Header.Set(headerContentType, "application/json; charset=utf-8")
	}
	for k, v := range c.staticHeaders {
		req.Header.Set(k, v)
	}

	c.applyContextHeaders(ctx, req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("request %s %s failed: %w", method, fullURL, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read response body: %w", err)
	}
	return resp.StatusCode, respBody, nil
}

func (c *Client) applyContextHeaders(ctx context.Context, req *http.Request) {
	if reqID := auth.RequestIDFromContext(ctx); reqID != "" {
		req.Header.Set(headerRequestID, reqID)
	}

	cred, _ := auth.CredentialFromContext(ctx)
	withTicket := c.credential != config.CredentialNone && cred.HasTicket()

	if c.mode == config.UpstreamModeAPIGW {
		req.Header.Set(headerUserAgent, c.userAgent)
		authPayload := map[string]string{
			"bk_app_code":   strings.TrimSpace(c.apigw.AppCode),
			"bk_app_secret": strings.TrimSpace(c.apigw.AppSecret),
		}
		if withTicket {
			authPayload[cred.TicketKey] = cred.TicketValue
		}
		if raw, err := json.Marshal(authPayload); err == nil {
			req.Header.Set(headerBkapiAuthorization, string(raw))
		}
		// X-Bkenvapi-Authorization 是 bkenv 平台网关专用的凭证透传头，只发给 bkenv，
		// 否则第三方网关会把它连同用户票据一起转给其后端。
		if c.credential == config.CredentialForward && cred.HasTicket() {
			if raw, err := json.Marshal(map[string]string{cred.TicketKey: cred.TicketValue}); err == nil {
				req.Header.Set(headerBkenvAuthorization, string(raw))
			}
		}
		return
	}

	switch c.credential {
	case config.CredentialForward:
		// 仅 bkenv 主上游：与 /api/* 反向代理保持一致，原样转发登录 Cookie 与 Authorization。
		if cred.Cookie != "" {
			req.Header.Set(headerCookie, cred.Cookie)
		}
		if cred.Authorization != "" {
			req.Header.Set(headerAuthorization, cred.Authorization)
		}
	case config.CredentialTicket:
		// 只携带登录票据（bk_ticket 场景一并带上 bk_uid），不转发浏览器的其他 Cookie 与 Authorization。
		if withTicket {
			req.AddCookie(&http.Cookie{Name: cred.TicketKey, Value: cred.TicketValue})
			if cred.TicketKey == "bk_ticket" && cred.BkUID != "" {
				req.AddCookie(&http.Cookie{Name: "bk_uid", Value: cred.BkUID})
			}
		}
	}
}

// decodeSuccessBody 反序列化成功响应；unwrap 为 true 且顶层包含 data 字段时只解析 data 内容（与前端拦截器剥壳规则一致）。
func decodeSuccessBody(body []byte, respOut any, unwrap bool) error {
	if respOut == nil || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if unwrap {
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(body, &envelope); err == nil {
			if data, ok := envelope["data"]; ok {
				body = data
			}
		}
	}
	return json.Unmarshal(body, respOut)
}

// Manager 集中管理 bkenv 主上游客户端及所有已注册的外部平台/网关服务客户端。
type Manager struct {
	bkenv    *Client
	services map[string]*Client
}

// NewManager 根据 UpstreamConfig 构造全部出站服务客户端。
func NewManager(cfg config.UpstreamConfig, version string) (*Manager, error) {
	ua := "bkenv-saas"
	if strings.TrimSpace(version) != "" {
		ua = "bkenv-saas/" + strings.TrimSpace(version)
	}

	bkenvClient, err := New(Options{
		ServiceName: "bkenv",
		Mode:        cfg.Bkenv.Mode,
		Endpoint:    cfg.Bkenv.Endpoint,
		Timeout:     cfg.Bkenv.Timeout,
		Retries:     defaultGetRetries,
		APIGW:       cfg.Bkenv.APIGW,
		UserAgent:   ua,
		Credential:  config.CredentialForward,
		UnwrapData:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("create bkenv client: %w", err)
	}

	services := make(map[string]*Client, len(cfg.Services))
	for name, svcCfg := range cfg.Services {
		credential, err := config.NormalizeExternalCredential(svcCfg.Credential)
		if err != nil {
			return nil, fmt.Errorf("external service %q: %w", name, err)
		}
		svcClient, err := New(Options{
			ServiceName:   name,
			Mode:          svcCfg.Mode,
			Endpoint:      svcCfg.Endpoint,
			Timeout:       svcCfg.Timeout,
			Retries:       defaultGetRetries,
			StaticHeaders: svcCfg.Headers,
			APIGW:         cfg.Bkenv.APIGW,
			UserAgent:     ua,
			Credential:    credential,
		})
		if err != nil {
			return nil, fmt.Errorf("create external service client %q: %w", name, err)
		}
		services[name] = svcClient
	}

	return &Manager{
		bkenv:    bkenvClient,
		services: services,
	}, nil
}

// Bkenv 返回 bkenv 主上游出站客户端。
func (m *Manager) Bkenv() *Client {
	return m.bkenv
}

// Service 按名称获取已注册的外部平台或蓝鲸 API 网关客户端。
func (m *Manager) Service(name string) (*Client, bool) {
	c, ok := m.services[name]
	return c, ok
}

// ServiceNames 返回已注册的外部服务名称列表（按字典序）。
func (m *Manager) ServiceNames() []string {
	names := make([]string, 0, len(m.services))
	for name := range m.services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func isIdempotentMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func isRetryableStatus(code int) bool {
	return code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func waitBackoff(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func parseAPIError(service string, statusCode int, body []byte) *APIError {
	apiErr := &APIError{
		Service:    service,
		StatusCode: statusCode,
		RawBody:    strings.TrimSpace(string(body)),
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return apiErr
	}

	// 优先兼容蓝鲸标准嵌套错误格式 {"error":{"code":...,"message":...}}
	var nested struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &nested); err == nil && (nested.Error.Code != "" || nested.Error.Message != "") {
		apiErr.Code = nested.Error.Code
		apiErr.Message = nested.Error.Message
		return apiErr
	}

	// 兼容平铺错误格式 {"code":...,"message":...}
	var flat struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &flat); err == nil && (flat.Code != nil || flat.Message != "") {
		if flat.Code != nil {
			apiErr.Code = fmt.Sprint(flat.Code)
		}
		apiErr.Message = flat.Message
		return apiErr
	}

	// 兼容网关 select / bkrepo 只读代理等端点返回的字符串错误格式 {"error":"..."}
	var simple struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &simple); err == nil && simple.Error != "" {
		apiErr.Message = simple.Error
	}
	return apiErr
}
