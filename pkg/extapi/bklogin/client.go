// Package bklogin provides a client for BlueKing login APIs.
package bklogin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ClientInterface defines bk login client behavior.
type ClientInterface interface {
	GetUserInfo(ctx context.Context, bkUID string, bkTicket string) (*UserInfo, error)
	GetUserInfoByToken(ctx context.Context, bkToken string) (*UserInfo, error)
}

// ErrTicketExpired indicates ticket validation failed.
var ErrTicketExpired = errors.New("登录已过期，请重新登录")

// Client implements bk login API client.
type Client struct {
	config     LoginConfig
	httpClient *http.Client
}

const defaultLoginCheckPath = "/user/is_login/"

// NewClient creates a new bk login client.
func NewClient(cfg LoginConfig) (*Client, error) {
	if cfg.Host == "" && cfg.InnerHost == "" {
		return nil, fmt.Errorf("login host or inner_host is required")
	}
	if cfg.UserInfoPath == "" {
		cfg.UserInfoPath = defaultLoginCheckPath
	}
	return &Client{
		config: cfg,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}, nil
}

type bkTokenLoginResult struct {
	Result  bool   `json:"result"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Username string `json:"username"`
	} `json:"data"`
}

// GetUserInfoByToken fetches user info from bk login service using bk_token.
func (c *Client) GetUserInfoByToken(ctx context.Context, bkToken string) (*UserInfo, error) {
	if bkToken == "" {
		return nil, fmt.Errorf("bk_token is empty")
	}

	authHost := resolveAuthHost(c.config)
	fallbackHost := ""
	if c.config.InnerHost != "" && c.config.Host != "" && c.config.InnerHost != c.config.Host {
		fallbackHost = c.config.Host
	}

	user, status, err := c.getUserInfoByTokenFromHost(ctx, authHost, bkToken)
	if err != nil && status == http.StatusNotFound && fallbackHost != "" {
		user, _, err = c.getUserInfoByTokenFromHost(ctx, fallbackHost, bkToken)
		return user, err
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (c *Client) getUserInfoByTokenFromHost(ctx context.Context, host string, bkToken string) (*UserInfo, int, error) {
	endpoint, err := buildLoginCheckURL(host, "/accounts/is_login/")
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("create request failed: %w", err)
	}

	query := req.URL.Query()
	query.Set("bk_token", bkToken)
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read response failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("http code %d != 200, body: %s", resp.StatusCode, string(body))
	}

	var payload bkTokenLoginResult
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("decode response failed: %w, body: %s", err, string(body))
	}

	if !payload.Result {
		return nil, resp.StatusCode, fmt.Errorf("%w: code %s, message %s", ErrTicketExpired, payload.Code, payload.Message)
	}

	username := strings.TrimSpace(payload.Data.Username)
	if username == "" {
		return nil, resp.StatusCode, fmt.Errorf("%w: username is empty in response", ErrTicketExpired)
	}

	return &UserInfo{
		BkUID:       username,
		Username:    username,
		DisplayName: username,
	}, resp.StatusCode, nil
}

// GetUserInfo fetches user info from bk login service.
func (c *Client) GetUserInfo(ctx context.Context, bkUID string, bkTicket string) (*UserInfo, error) {
	if bkUID == "" || bkTicket == "" {
		return nil, fmt.Errorf("bk_uid or bk_ticket is empty")
	}

	authHost := resolveAuthHost(c.config)
	fallbackHost := ""
	if c.config.InnerHost != "" && c.config.Host != "" && c.config.InnerHost != c.config.Host {
		fallbackHost = c.config.Host
	}

	user, status, err := c.getUserInfoFromHost(ctx, authHost, bkUID, bkTicket)
	if err != nil && status == http.StatusNotFound && fallbackHost != "" {
		user, _, err = c.getUserInfoFromHost(ctx, fallbackHost, bkUID, bkTicket)
		return user, err
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (c *Client) getUserInfoFromHost(
	ctx context.Context,
	host string,
	bkUID string,
	bkTicket string,
) (*UserInfo, int, error) {
	endpoint, err := buildLoginCheckURL(host, c.config.UserInfoPath)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("create request failed: %w", err)
	}

	query := req.URL.Query()
	query.Set("bk_ticket", bkTicket)
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read response failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("http code %d != 200, body: %s", resp.StatusCode, string(body))
	}

	var payload bkLoginResult
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("decode response failed: %w, body: %s", err, string(body))
	}
	if payload.Ret != nil && *payload.Ret != 0 {
		return nil, resp.StatusCode, fmt.Errorf(
			"%w: ret code %d != 0, body: %s",
			ErrTicketExpired,
			*payload.Ret,
			string(body),
		)
	}
	if payload.Result != nil && !*payload.Result {
		return nil, resp.StatusCode, fmt.Errorf("%w: result false, body: %s", ErrTicketExpired, string(body))
	}

	return buildUserInfo(bkUID, payload.Data), resp.StatusCode, nil
}

func buildUserInfo(bkUID string, data *bkLoginUserData) *UserInfo {
	if data == nil {
		return &UserInfo{
			BkUID:    bkUID,
			Username: bkUID,
		}
	}
	username := firstNonEmpty(data.Username, data.BkUsername, bkUID)
	displayName := firstNonEmpty(data.DisplayName, data.ChName)
	department := firstNonEmpty(data.Department, data.DepartmentName)
	email := strings.TrimSpace(data.Email)
	resolvedBkUID := firstNonEmpty(data.BkUID, bkUID, username)
	return &UserInfo{
		BkUID:       resolvedBkUID,
		Username:    username,
		DisplayName: displayName,
		Department:  department,
		Email:       email,
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func resolveAuthHost(cfg LoginConfig) string {
	if cfg.InnerHost != "" {
		return cfg.InnerHost
	}
	return cfg.Host
}

func buildLoginCheckURL(baseURL string, loginCheckPath string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid login host: %w", err)
	}
	if loginCheckPath == "" {
		loginCheckPath = defaultLoginCheckPath
	}
	basePath := strings.TrimSuffix(parsed.Path, "/")
	relativePath := strings.TrimPrefix(loginCheckPath, "/")
	if basePath == "" {
		parsed.Path = "/" + relativePath
	} else {
		parsed.Path = basePath + "/" + relativePath
	}
	return parsed.String(), nil
}
