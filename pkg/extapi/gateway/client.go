// Package gateway 提供蓝鲸 APIGW 的共享 resty 客户端：超时、请求日志、按次写入鉴权头。
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/spf13/cast"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	defaultTimeout           = 30 * time.Second
	defaultStage             = "prod"
	headerBkapiAuthorization = "X-Bkapi-Authorization"
)

// ErrAPIURLRequired 未配置网关地址模板。
var ErrAPIURLRequired = errors.New("gateway: url_tmpl is required")

// ErrUnauthenticated 未经认证。
var ErrUnauthenticated = errors.New("gateway: unauthenticated")

// ErrPermissionDenied 无权限。
var ErrPermissionDenied = errors.New("gateway: permission denied")

// ErrInvalidArgument 下游以 HTTP 400 拒绝请求。
var ErrInvalidArgument = errors.New("gateway: invalid argument")

// HTTPError 非 2xx HTTP 响应。
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("gateway http: HTTP %d: %s", e.StatusCode, e.Body)
}

// APIError 业务 code 非 0。
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("gateway: code=%d message=%s", e.Code, e.Message)
}

// Config 蓝鲸 APIGW 共享身份 + 地址模板。
// URLTmpl 为 Jinja 模板，变量 apiName 与 stage。
// 形如 http://bkapi.example.com/api/{{ apiName }}/{{ stage }}，
// 或 http://{{ apiName }}.example.com/{{ stage }}；无占位符时视为完整地址。
type Config struct {
	URLTmpl   string
	Stage     string
	AppCode   string
	AppSecret string
}

// options 客户端的可调默认值，只能经 Option 覆盖。
type options struct {
	timeout time.Duration
}

// Option 覆盖客户端默认值。
type Option func(*options)

// WithTimeout 覆盖默认 30s 超时。
func WithTimeout(timeout time.Duration) Option {
	return func(o *options) { o.timeout = timeout }
}

// NewFromConfig 按共享的 bk_apigw 配置构造网关客户端。
func NewFromConfig(
	cfg config.BkAPIGWConfig,
	apiName string,
	logger *zap.Logger,
	opts ...Option,
) (*Client, error) {
	return New(Config{
		URLTmpl:   cfg.URLTmpl,
		Stage:     cfg.Stage,
		AppCode:   cfg.AppCode,
		AppSecret: cfg.AppSecret,
	}, apiName, logger, opts...)
}

// renderBaseURL 用 gonja 渲染 resty BaseURL（可含 path），并去掉尾斜杠。
func renderBaseURL(urlTmpl, apiName, stage string) (string, error) {
	tpl, err := gonja.FromString(urlTmpl)
	if err != nil {
		return "", fmt.Errorf("gateway: render url_tmpl: %w", err)
	}
	rendered, err := tpl.ExecuteToString(exec.NewContext(map[string]any{
		"apiName": apiName,
		"stage":   stage,
	}))
	if err != nil {
		return "", fmt.Errorf("gateway: render url_tmpl: %w", err)
	}
	return strings.TrimRight(rendered, "/"), nil
}

// Client APIGW resty 客户端。未调用 WithAuth 时身份取自请求 ctx。
type Client struct {
	cfg      Config
	userAuth *auth.UserAuth
	resty    *resty.Client
}

// New 构造网关客户端。URLTmpl 为空时返回 ErrAPIURLRequired。
func New(cfg Config, apiName string, logger *zap.Logger, opts ...Option) (*Client, error) {
	if cfg.URLTmpl == "" {
		return nil, ErrAPIURLRequired
	}
	if cfg.Stage == "" {
		cfg.Stage = defaultStage
	}
	opt := options{timeout: defaultTimeout}
	for _, o := range opts {
		o(&opt)
	}
	root, err := renderBaseURL(cfg.URLTmpl, apiName, cfg.Stage)
	if err != nil {
		return nil, err
	}
	rc := resty.New().
		SetTimeout(opt.timeout).
		SetHeader("Accept", "application/json").
		SetHeader("Content-Type", "application/json").
		SetBaseURL(root)
	httplog.WrapHTTPClient(rc.GetClient(), apiName, logger)
	return &Client{cfg: cfg, resty: rc}, nil
}

// BaseURL 返回已渲染的网关根地址。
func (c *Client) BaseURL() string {
	return c.resty.BaseURL
}

// WithAuth 返回固定身份的副本，副本不再从 ctx 取身份。
// 返回副本而非就地修改，避免共享客户端时身份被覆盖。
// resty 客户端随副本共享，不重复建连接池。
func (c *Client) WithAuth(userAuth auth.UserAuth) *Client {
	clone := *c
	clone.userAuth = &userAuth
	return &clone
}

// UserAuth 返回当次网关鉴权身份：WithAuth 优先，否则从 ctx 取。
func (c *Client) UserAuth(ctx context.Context) auth.UserAuth {
	if c.userAuth != nil {
		return *c.userAuth
	}
	return auth.UserAuthFromContext(ctx)
}

// Request 返回已带 X-Bkapi-Authorization 的 resty 请求。
// 身份为空即纯应用态，只有 Username 即应用态带操作人，带凭证则为用户态。
// authRequires 为空则不校验身份。
func (c *Client) Request(ctx context.Context, authRequires ...AuthRequirement) (*resty.Request, error) {
	userAuth := c.UserAuth(ctx)
	for _, authRequire := range authRequires {
		if err := authRequire(userAuth); err != nil {
			return nil, err
		}
	}
	payload, err := json.Marshal(c.authorization(userAuth))
	if err != nil {
		return nil, err
	}
	return c.resty.R().
		SetContext(ctx).
		SetHeader(headerBkapiAuthorization, string(payload)), nil
}

// authorization 按身份内容拼装网关鉴权载荷。access_token 已标识用户，此时不携带 bk_username。
func (c *Client) authorization(userAuth auth.UserAuth) map[string]string {
	payload := map[string]string{
		"bk_app_code":   c.cfg.AppCode,
		"bk_app_secret": c.cfg.AppSecret,
	}
	if userAuth.Username != "" && userAuth.Cred.Type != auth.CredTypeAccessToken {
		payload["bk_username"] = userAuth.Username
	}
	if !userAuth.Cred.IsEmpty() {
		payload[userAuth.Cred.Type] = userAuth.Cred.Value
	}
	return payload
}

// ParseResponse 解析蓝鲸 APIGW 响应，依次校验传输、HTTP 状态与业务码，返回 JSON 信封。
// 传输失败包装底层 error；非 2xx 返回 HTTPError；业务码非 0 返回 APIError。
func ParseResponse(resp *resty.Response, err error) (map[string]any, error) {
	if err != nil {
		return nil, fmt.Errorf("gateway http: %w", err)
	}
	if !resp.IsSuccess() {
		return nil, httpError(resp)
	}
	var result map[string]any
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return nil, fmt.Errorf("gateway: decode response: %w", err)
	}
	if err := checkCode(result); err != nil {
		return nil, err
	}
	return result, nil
}

// checkCode 校验信封业务码。code 缺失视为 0；非 0 返回 APIError，不是数字则返回解析错误。
func checkCode(result map[string]any) error {
	code, err := cast.ToIntE(result["code"])
	if err != nil {
		return fmt.Errorf("gateway: decode envelope code: %w", err)
	}
	if code != 0 {
		return &APIError{Code: code, Message: mapx.GetStr(result, "message")}
	}
	return nil
}

// httpError 把非 2xx 响应转为 HTTPError；400 / 401 / 403 另裹上对应哨兵。
func httpError(resp *resty.Response) error {
	statusCode := resp.StatusCode()
	httpErr := &HTTPError{StatusCode: statusCode, Body: resp.String()}
	switch statusCode {
	case http.StatusBadRequest:
		return fmt.Errorf("%w: %w", ErrInvalidArgument, httpErr)
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: %w", ErrUnauthenticated, httpErr)
	case http.StatusForbidden:
		return fmt.Errorf("%w: %w", ErrPermissionDenied, httpErr)
	default:
		return httpErr
	}
}
