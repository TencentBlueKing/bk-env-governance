package bcs

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/TencentBlueKing/gopkg/mapx"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	// pathWebConsoleSessionsTmpl 蓝鲸 APIGW 上 bcs-api-gateway 的 create_web_console_sessions 路径模板。
	// 完整路径示例：
	// POST https://bcs-api-gateway.apigw.example.com/prod + pathWebConsoleSessionsTmpl
	pathWebConsoleSessionsTmpl = "/system/webconsole/api/portal/projects/%s/clusters/%s/web_console/sessions/"
)

// CreateWebConsoleSessionRequest 创建 BCS 容器 WebConsole 临时会话的请求参数。
// 全部字段由平台服务端推导或锁定，严禁从前端透传底层坐标、凭证、操作人或 viewers。
type CreateWebConsoleSessionRequest struct {
	ProjectID       string
	ClusterID       string
	Namespace       string
	PodName         string
	ContainerName   string
	Operator        string
	Command         string
	SessionTimeout  int64 // 单位：分钟
	ConnIdleTimeout int64 // 单位：分钟
}

// WebConsoleSession BCS WebConsole OpenAPI 返回的临时会话信息。
type WebConsoleSession struct {
	SessionID     string
	WebConsoleURL string
	RequestID     string
}

// WebConsoleClient 对接 BCS WebConsole Portal OpenAPI（create_web_console_sessions）。
type WebConsoleClient interface {
	CreateSession(ctx context.Context, req *CreateWebConsoleSessionRequest) (*WebConsoleSession, error)
}

type webConsoleClient struct {
	gw              *gateway.Client
	appCode         string
	appSecret       string
	allowedURLHosts map[string]struct{}
}

// NewWebConsoleClient 构造 BCS WebConsole OpenAPI 客户端。
// allowedURLHosts 为可选域名白名单（如 ["bcs.example.com"]），非空时严格校验上游返回链接的 Host。
func NewWebConsoleClient(
	gw *gateway.Client,
	appCode, appSecret string,
	allowedURLHosts []string,
) WebConsoleClient {
	hosts := make(map[string]struct{}, len(allowedURLHosts))
	for _, h := range allowedURLHosts {
		if normalized := strings.ToLower(strings.TrimSpace(h)); normalized != "" {
			hosts[normalized] = struct{}{}
		}
	}
	return &webConsoleClient{
		gw:              gw,
		appCode:         strings.TrimSpace(appCode),
		appSecret:       strings.TrimSpace(appSecret),
		allowedURLHosts: hosts,
	}
}

// CreateSession 以纯应用态凭证申请容器 WebConsole 会话。
// 请求体含 app_secret、响应体含 session_id 与 web_console_url，传输层日志全程脱敏。
func (c *webConsoleClient) CreateSession(
	ctx context.Context,
	req *CreateWebConsoleSessionRequest,
) (*WebConsoleSession, error) {
	if c == nil || c.gw == nil {
		return nil, errors.New("bcs webconsole: client is not configured")
	}
	if err := validateWebConsoleRequest(req); err != nil {
		return nil, err
	}
	if c.appCode == "" {
		return nil, errors.New("bcs webconsole: app_code is required")
	}

	callCtx := httplog.WithAction(ctx, "create_web_console_sessions")
	callCtx = httplog.WithSensitiveRequestBody(callCtx)
	callCtx = httplog.WithSensitiveResponseBody(callCtx)

	// 接口声明：应用认证=是、用户认证=否；清空 UserAuth 确保仅携带应用态 X-Bkapi-Authorization。
	httpReq, err := c.gw.WithAuth(auth.UserAuth{}).Request(callCtx)
	if err != nil {
		return nil, fmt.Errorf("bcs webconsole: build request: %w", err)
	}

	body := map[string]any{
		"app_code":       c.appCode,
		"namespace":      req.Namespace,
		"pod_name":       req.PodName,
		"container_name": req.ContainerName,
		"operator":       req.Operator,
	}
	if c.appSecret != "" {
		body["app_secret"] = c.appSecret
	}
	if req.Command != "" {
		body["command"] = req.Command
	}
	if req.SessionTimeout > 0 {
		body["session_timeout"] = req.SessionTimeout
	}
	if req.ConnIdleTimeout > 0 {
		body["conn_idle_timeout"] = req.ConnIdleTimeout
	}

	endpoint := fmt.Sprintf(
		pathWebConsoleSessionsTmpl,
		url.PathEscape(req.ProjectID),
		url.PathEscape(req.ClusterID),
	)
	result, err := gateway.ParseResponse(httpReq.SetBody(body).Post(endpoint))
	if err != nil {
		return nil, fmt.Errorf("bcs webconsole: create session failed: %w", err)
	}

	data := mapx.GetMap(result, "data")
	sessionID := strings.TrimSpace(mapx.GetStr(data, "session_id"))
	consoleURL := strings.TrimSpace(mapx.GetStr(data, "web_console_url"))
	requestID := strings.TrimSpace(mapx.GetStr(result, "request_id"))
	if consoleURL == "" {
		return nil, errors.New("bcs webconsole: empty web_console_url in response")
	}
	if err := c.validateConsoleURL(consoleURL); err != nil {
		return nil, err
	}

	return &WebConsoleSession{
		SessionID:     sessionID,
		WebConsoleURL: consoleURL,
		RequestID:     requestID,
	}, nil
}

func validateWebConsoleRequest(req *CreateWebConsoleSessionRequest) error {
	if req == nil {
		return errors.New("bcs webconsole: request is required")
	}
	switch {
	case strings.TrimSpace(req.ProjectID) == "":
		return errors.New("bcs webconsole: project_id is required")
	case strings.TrimSpace(req.ClusterID) == "":
		return errors.New("bcs webconsole: cluster_id is required")
	case strings.TrimSpace(req.Namespace) == "":
		return errors.New("bcs webconsole: namespace is required")
	case strings.TrimSpace(req.PodName) == "":
		return errors.New("bcs webconsole: pod_name is required")
	case strings.TrimSpace(req.ContainerName) == "":
		return errors.New("bcs webconsole: container_name is required")
	case strings.TrimSpace(req.Operator) == "":
		return errors.New("bcs webconsole: operator is required")
	default:
		return nil
	}
}

// validateConsoleURL 校验返回终端链接协议合法且命中允许域名白名单，错误消息不回显完整链接以防泄露 session_id。
func (c *webConsoleClient) validateConsoleURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("bcs webconsole: invalid web_console_url returned by upstream")
	}
	if len(c.allowedURLHosts) == 0 {
		return nil
	}
	host := strings.ToLower(parsed.Host)
	hostname := strings.ToLower(parsed.Hostname())
	if _, ok := c.allowedURLHosts[host]; ok {
		return nil
	}
	if _, ok := c.allowedURLHosts[hostname]; ok {
		return nil
	}
	return fmt.Errorf("bcs webconsole: upstream console url host %q is not in allowed_url_hosts", parsed.Host)
}
