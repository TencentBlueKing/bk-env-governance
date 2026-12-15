package bkcc

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

// pathListHostsWithoutApp 仅校验应用的主机查询路径。/open 前缀的同名资源开启用户认证，后台任务无法通过。
const pathListHostsWithoutApp = "/api/v3/hosts/list_hosts_without_app"

// HostClient 提供独立主机查询接口，避免扩展业务 Client 破坏既有 mock。
type HostClient interface {
	ListHostsByIP(ctx context.Context, ip string) ([]Host, error)
}

// Host 蓝鲸 CMDB 主机标识、内网 IPv4 及固资号。
type Host struct {
	ID      int64  `json:"bk_host_id"`
	IP      string `json:"bk_host_innerip"`
	AssetID string `json:"bk_asset_id"`
}

type hostClient struct {
	gw *gateway.Client
}

type hostListResponse struct {
	Result  bool   `json:"result"`
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Info []Host `json:"info"`
	} `json:"data"`
}

// NewHostClient 创建主机查询客户端。
func NewHostClient(gw *gateway.Client) HostClient {
	return &hostClient{gw: gw}
}

// ListHostsByIP 按内网 IP 精确查询主机，仅要求操作人，不要求用户凭证。
func (c *hostClient) ListHostsByIP(ctx context.Context, ip string) ([]Host, error) {
	req, err := c.gw.Request(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"page":                 map[string]int{"start": 0, "limit": 10},
		"fields":               []string{"bk_host_id", "bk_host_innerip", "bk_asset_id"},
		"host_property_filter": propertyFilter(propertyRule("bk_host_innerip", "equal", ip)),
	}
	resp, err := req.SetBody(body).Post(pathListHostsWithoutApp)
	if err != nil {
		return nil, fmt.Errorf("bkcc: 主机查询请求失败: %w", err)
	}
	if !resp.IsSuccess() {
		return nil, &gateway.HTTPError{StatusCode: resp.StatusCode(), Body: resp.String()}
	}
	var result hostListResponse
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return nil, fmt.Errorf("bkcc: 主机查询响应格式错误: %w", err)
	}
	if !result.Result || result.Code != 0 {
		return nil, fmt.Errorf("bkcc: 主机查询失败 code=%d: %s", result.Code, result.Message)
	}
	return result.Data.Info, nil
}
