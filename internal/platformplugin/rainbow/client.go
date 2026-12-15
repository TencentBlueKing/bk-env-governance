package rainbow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	createAppPath     = "/adminapi.BasicInfo/CreateAppReq"
	changeEnvInfoPath = "/adminapi.BasicInfo/ChangeEnvInfo"
	queryDeptListPath = "/adminapi.BasicInfo/QueryDeptListReq"
)

// AdminClient talks to Rainbow Admin API.
type AdminClient interface {
	WithCredential(cred *credgrpc.RainbowCredential) AdminClient
	CreateApp(ctx context.Context, req *CreateAppRequest) (*CreateAppResponse, error)
	ChangeEnvInfo(ctx context.Context, req *ChangeEnvInfoRequest) (*ChangeEnvInfoResponse, error)
	QueryDeptList(ctx context.Context, req *QueryDeptListRequest) (*QueryDeptListResponse, error)
}

// HTTPAdminClient implements AdminClient over HTTP.
type HTTPAdminClient struct {
	client *resty.Client
	cred   *credgrpc.RainbowCredential
}

// NewHTTPAdminClient constructs an HTTPAdminClient.
func NewHTTPAdminClient(endpoint string, timeout time.Duration) *HTTPAdminClient {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	client := resty.New().
		SetBaseURL(strings.TrimRight(endpoint, "/")).
		SetTimeout(timeout).
		SetHeader("Content-Type", "application/json")
	return &HTTPAdminClient{client: client}
}

// WithLogger 注入结构化日志，使 Rainbow 的请求 URL、请求体与响应体进入日志。
func (c *HTTPAdminClient) WithLogger(logger *zap.Logger) *HTTPAdminClient {
	if c == nil {
		return nil
	}
	httplog.WrapHTTPClient(c.client.GetClient(), "rainbow", logger)
	return c
}

// WithCredential returns a client bound to the given rainbow credential.
func (c *HTTPAdminClient) WithCredential(cred *credgrpc.RainbowCredential) AdminClient {
	return &HTTPAdminClient{
		client: c.client,
		cred:   cred,
	}
}

// CreateApp calls POST /adminapi.BasicInfo/CreateAppReq.
func (c *HTTPAdminClient) CreateApp(
	ctx context.Context,
	req *CreateAppRequest,
) (*CreateAppResponse, error) {
	var out CreateAppResponse
	if err := c.signedPostJSON(ctx, "", createAppPath, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ChangeEnvInfo calls POST /adminapi.BasicInfo/ChangeEnvInfo.
// rainbow_app_id in the signature header is the target app_id.
func (c *HTTPAdminClient) ChangeEnvInfo(
	ctx context.Context,
	req *ChangeEnvInfoRequest,
) (*ChangeEnvInfoResponse, error) {
	appID := ""
	if req != nil {
		appID = req.AppID
	}
	var out ChangeEnvInfoResponse
	if err := c.signedPostJSON(ctx, appID, changeEnvInfoPath, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// QueryDeptList calls POST /adminapi.BasicInfo/QueryDeptListReq.
func (c *HTTPAdminClient) QueryDeptList(
	ctx context.Context,
	req *QueryDeptListRequest,
) (*QueryDeptListResponse, error) {
	var out QueryDeptListResponse
	if err := c.signedPostJSON(ctx, "", queryDeptListPath, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPAdminClient) signedPostJSON(
	ctx context.Context,
	appID, path string,
	body, out any,
) error {
	if c.cred == nil || !c.cred.IsValid() {
		return types.ErrCredentialMissing()
	}

	headers, err := SignHeaders(appID, c.cred.UserID, c.cred.UserKey)
	if err != nil {
		return types.ErrInternal(err)
	}
	return c.postJSON(ctx, path, body, headers, out)
}

func (c *HTTPAdminClient) postJSON(
	ctx context.Context,
	path string,
	body any,
	headers map[string]string,
	out any,
) error {
	resp, err := c.client.R().
		SetContext(ctx).
		SetBody(body).
		SetHeaders(headers).
		Post(path)
	if err != nil {
		return types.ErrInternal(fmt.Errorf("rainbow admin request failed: %w", err))
	}
	if !resp.IsSuccess() {
		return types.ErrInternal(fmt.Errorf("rainbow admin http status %d: %s", resp.StatusCode(), resp.String()))
	}
	if err := json.Unmarshal(resp.Body(), out); err != nil {
		return types.ErrInternal(fmt.Errorf("decode rainbow admin response: %w", err))
	}
	return nil
}

// ErrBackendNotSupported indicates the Rainbow Admin API is not available yet.
func ErrBackendNotSupported() *types.PluginError {
	return &types.PluginError{
		Code:      types.ErrCodeOperationNotSupported,
		Message:   "后台暂未支持",
		Retryable: false,
	}
}
