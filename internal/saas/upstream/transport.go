// Package upstream 抽象 UI 专属后端对 bkenv 及外部服务的出站传输与请求改写策略。
package upstream

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

const (
	headerAuthorization      = "Authorization"
	headerCookie             = "Cookie"
	headerUserAgent          = "User-Agent"
	headerBkapiAuthorization = "X-Bkapi-Authorization"
	headerBkenvAuthorization = "X-Bkenvapi-Authorization"
	headerBkapiPrefix        = "X-Bkapi-"
)

// RequestRewriter 定义反向代理出站请求改写策略（如 direct 直连与 apigw 蓝鲸网关模式）。
type RequestRewriter interface {
	// Mode 返回当前传输模式标识。
	Mode() string
	// TargetURL 返回上游目标基础地址。
	TargetURL() *url.URL
	// Rewrite 改写出站代理请求。
	Rewrite(req *httputil.ProxyRequest)
}

// DirectRewriter 将请求直连转发至 bkenv 平台网关（cmd/gateway），保留登录 Cookie 与 Authorization。
type DirectRewriter struct {
	target *url.URL
}

// NewDirectRewriter 创建直连模式改写器。
func NewDirectRewriter(endpoint string) (*DirectRewriter, error) {
	u, err := parseEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	return &DirectRewriter{target: u}, nil
}

// Mode 返回 direct 模式标识。
func (r *DirectRewriter) Mode() string {
	return config.UpstreamModeDirect
}

// TargetURL 返回上游基础地址的副本。
func (r *DirectRewriter) TargetURL() *url.URL {
	cp := *r.target
	return &cp
}

// Rewrite 将出站请求指向 bkenv gateway，保留用户凭证头并补充转发头。
func (r *DirectRewriter) Rewrite(req *httputil.ProxyRequest) {
	req.SetURL(r.target)
	req.SetXForwarded()
	// 覆盖 Host 为上游目标主机，避免上游网关按虚拟主机路由失败。
	req.Out.Host = r.target.Host
}

// APIGWRewriter 面向后置接入蓝鲸 API 网关的改写器：
// 清洗客户端敏感头，改写 User-Agent，并按登录票据注入网关认证头与用户凭证透传头。
type APIGWRewriter struct {
	target    *url.URL
	appCode   string
	appSecret string
	userAgent string
}

// NewAPIGWRewriter 创建蓝鲸 API 网关模式改写器。
func NewAPIGWRewriter(endpoint string, apigw config.APIGWConfig, version string) (*APIGWRewriter, error) {
	u, err := parseEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(apigw.AppCode) == "" || strings.TrimSpace(apigw.AppSecret) == "" {
		return nil, fmt.Errorf("apigw app_code and app_secret are required")
	}
	ua := "bkenv-saas"
	if strings.TrimSpace(version) != "" {
		ua = "bkenv-saas/" + strings.TrimSpace(version)
	}
	return &APIGWRewriter{
		target:    u,
		appCode:   strings.TrimSpace(apigw.AppCode),
		appSecret: strings.TrimSpace(apigw.AppSecret),
		userAgent: ua,
	}, nil
}

// Mode 返回 apigw 模式标识。
func (r *APIGWRewriter) Mode() string {
	return config.UpstreamModeAPIGW
}

// TargetURL 返回上游基础地址的副本。
func (r *APIGWRewriter) TargetURL() *url.URL {
	cp := *r.target
	return &cp
}

// Rewrite 清洗客户端不可信头并注入蓝鲸 API 网关认证头与用户凭证透传头。
func (r *APIGWRewriter) Rewrite(req *httputil.ProxyRequest) {
	ticketKey, ticketVal := extractUserTicket(req.In)

	req.SetURL(r.target)
	req.SetXForwarded()
	req.Out.Host = r.target.Host

	sanitizeClientHeaders(req.Out.Header)
	req.Out.Header.Set(headerUserAgent, r.userAgent)

	authPayload := map[string]string{
		"bk_app_code":   r.appCode,
		"bk_app_secret": r.appSecret,
	}
	if ticketKey != "" && ticketVal != "" {
		authPayload[ticketKey] = ticketVal
	}
	if raw, err := json.Marshal(authPayload); err == nil {
		req.Out.Header.Set(headerBkapiAuthorization, string(raw))
	}

	if ticketKey != "" && ticketVal != "" {
		passthrough := map[string]string{ticketKey: ticketVal}
		if raw, err := json.Marshal(passthrough); err == nil {
			req.Out.Header.Set(headerBkenvAuthorization, string(raw))
		}
	}
}

// NewBkenvRewriter 根据配置构造 bkenv 上游改写器。
func NewBkenvRewriter(cfg config.BkenvUpstreamConfig, version string) (RequestRewriter, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Mode)) {
	case "", config.UpstreamModeDirect:
		return NewDirectRewriter(cfg.Endpoint)
	case config.UpstreamModeAPIGW:
		return NewAPIGWRewriter(cfg.Endpoint, cfg.APIGW, version)
	default:
		return nil, fmt.Errorf("unsupported bkenv upstream mode: %q", cfg.Mode)
	}
}

// Registry 管理已注册的上游服务（bkenv 主上游 + 后续扩展的第三方或蓝鲸网关服务）。
type Registry struct {
	bkenv    RequestRewriter
	services map[string]*url.URL
}

// NewRegistry 根据配置构建上游注册表。
func NewRegistry(cfg config.UpstreamConfig, version string) (*Registry, error) {
	bkenvRewriter, err := NewBkenvRewriter(cfg.Bkenv, version)
	if err != nil {
		return nil, err
	}

	services := make(map[string]*url.URL, len(cfg.Services))
	for name, svc := range cfg.Services {
		u, err := parseEndpoint(svc.Endpoint)
		if err != nil {
			return nil, fmt.Errorf("upstream service %q: %w", name, err)
		}
		services[name] = u
	}

	return &Registry{
		bkenv:    bkenvRewriter,
		services: services,
	}, nil
}

// Bkenv 返回 bkenv 主上游改写器。
func (r *Registry) Bkenv() RequestRewriter {
	return r.bkenv
}

// ServiceNames 返回已配置的扩展外部服务名称（按字典序）。
func (r *Registry) ServiceNames() []string {
	names := make([]string, 0, len(r.services))
	for name := range r.services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ServiceURL 查询指定扩展外部服务的地址。
func (r *Registry) ServiceURL(name string) (*url.URL, bool) {
	u, ok := r.services[name]
	if !ok {
		return nil, false
	}
	cp := *u
	return &cp, true
}

func parseEndpoint(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("upstream endpoint must not be empty")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("parse upstream endpoint %q: %w", raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid upstream endpoint %q", raw)
	}
	return u, nil
}

func extractUserTicket(r *http.Request) (string, string) {
	if r == nil {
		return "", ""
	}
	if c, err := r.Cookie("bk_ticket"); err == nil && strings.TrimSpace(c.Value) != "" {
		return "bk_ticket", strings.TrimSpace(c.Value)
	}
	if c, err := r.Cookie("bk_token"); err == nil && strings.TrimSpace(c.Value) != "" {
		return "bk_token", strings.TrimSpace(c.Value)
	}
	return "", ""
}

func sanitizeClientHeaders(h http.Header) {
	h.Del(headerCookie)
	h.Del(headerAuthorization)
	h.Del(headerBkenvAuthorization)
	for k := range h {
		if strings.HasPrefix(http.CanonicalHeaderKey(k), headerBkapiPrefix) {
			h.Del(k)
		}
	}
}
