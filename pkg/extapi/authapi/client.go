// Package authapi 提供蓝鲸内部版 auth_api 客户端：用用户 bk_ticket 换取 access_token，并用 refresh_token 续期。
//
// 请求与响应都含用户凭证，不接入 httplog，错误信息也不带请求地址与响应体。
package authapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/spf13/cast"
)

const (
	defaultTimeout = 10 * time.Second
	defaultEnvName = "prod"

	pathToken        = "/token/"
	pathRefreshToken = "/refresh_token/"
)

var (
	// ErrConfigRequired 缺少地址或应用凭证。
	ErrConfigRequired = errors.New("authapi: url, app_code and app_secret are required")
	// ErrBusiness auth_api 以业务错误拒绝（HTTP 200 但 result/code 非成功，或缺少令牌）。
	ErrBusiness = errors.New("authapi: rejected")
	// ErrUnavailable 传输失败、超时、非 200 或响应无法解析，可重试。
	ErrUnavailable = errors.New("authapi: unavailable")
)

// Config auth_api 地址与应用凭证。URL 形如 http://apigw.example.com/auth_api。
type Config struct {
	URL       string
	AppCode   string
	AppSecret string
	// EnvName prod / test，默认 prod
	EnvName string
}

// Token auth_api 签发的用户令牌。
type Token struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
	UserID       string
}

// Option 覆盖客户端默认值。
type Option func(*resty.Client)

// WithTimeout 覆盖默认 10s 超时。
func WithTimeout(timeout time.Duration) Option {
	return func(c *resty.Client) { c.SetTimeout(timeout) }
}

// Client auth_api 客户端。
type Client struct {
	cfg   Config
	resty *resty.Client
}

// New 构造客户端。
func New(cfg Config, opts ...Option) (*Client, error) {
	if cfg.URL == "" || cfg.AppCode == "" || cfg.AppSecret == "" {
		return nil, ErrConfigRequired
	}
	if cfg.EnvName == "" {
		cfg.EnvName = defaultEnvName
	}
	rc := resty.New().
		SetTimeout(defaultTimeout).
		SetHeader("Accept", "application/json").
		SetBaseURL(strings.TrimRight(cfg.URL, "/"))
	for _, opt := range opts {
		opt(rc)
	}
	return &Client{cfg: cfg, resty: rc}, nil
}

// Exchange 用用户的 bk_ticket 换取令牌。need_new_token=0：现有令牌剩余有效期超过 300s 时原样返回，
// 不会作废其他环境已保存的令牌。
func (c *Client) Exchange(ctx context.Context, username, ticket string) (*Token, error) {
	resp, err := c.resty.R().SetContext(ctx).SetFormData(map[string]string{
		"app_code":       c.cfg.AppCode,
		"app_secret":     c.cfg.AppSecret,
		"env_name":       c.cfg.EnvName,
		"grant_type":     "authorization_code",
		"need_new_token": "0",
		"rtx":            username,
		"bk_ticket":      ticket,
	}).Post(pathToken)
	return parse("exchange", resp, err)
}

// Refresh 用 refresh_token 换取新令牌，原 access_token 立即失效。
// 不带 need_new_token=0：续期发生在过期前数天，带上会原样返回旧令牌而不延长有效期。
func (c *Client) Refresh(ctx context.Context, refreshToken string) (*Token, error) {
	resp, err := c.resty.R().SetContext(ctx).SetQueryParams(map[string]string{
		"app_code":      c.cfg.AppCode,
		"env_name":      c.cfg.EnvName,
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	}).Get(pathRefreshToken)
	return parse("refresh", resp, err)
}

type envelope struct {
	Result  bool   `json:"result"`
	Code    any    `json:"code"`
	Message string `json:"message"`
	Data    *struct {
		UserID       string `json:"user_id"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	} `json:"data"`
}

// parse 传输失败与非 200 归为 ErrUnavailable，业务拒绝归为 ErrBusiness。
func parse(op string, resp *resty.Response, err error) (*Token, error) {
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrUnavailable, op, stripURL(err))
	}
	if resp.StatusCode() != 200 {
		return nil, fmt.Errorf("%w: %s: HTTP %d", ErrUnavailable, op, resp.StatusCode())
	}
	var env envelope
	if err := json.Unmarshal(resp.Body(), &env); err != nil {
		return nil, fmt.Errorf("%w: %s: decode response: %w", ErrUnavailable, op, err)
	}
	code := cast.ToString(env.Code)
	if !env.Result || (code != "" && code != "0") {
		return nil, fmt.Errorf("%w: %s: code=%s message=%s", ErrBusiness, op, code, env.Message)
	}
	if env.Data == nil || env.Data.AccessToken == "" || env.Data.RefreshToken == "" {
		return nil, fmt.Errorf("%w: %s: response has no token", ErrBusiness, op)
	}
	return &Token{
		AccessToken:  env.Data.AccessToken,
		RefreshToken: env.Data.RefreshToken,
		ExpiresIn:    time.Duration(env.Data.ExpiresIn) * time.Second,
		UserID:       env.Data.UserID,
	}, nil
}

// stripURL 去掉 *url.Error 中的请求地址：刷新接口把 refresh_token 放在 query 里。
func stripURL(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return fmt.Errorf("%s: %w", uerr.Op, uerr.Err)
	}
	return err
}
