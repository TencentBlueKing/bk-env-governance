// Package txcmdb 提供腾讯内部 CMDB 客户端。
package txcmdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/spf13/cast"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	pathQueryLevel2BusinessDetail = "/cmdb-service-business-domain/queryBusinessLevel2DetailInfo"
	defaultPageSize               = 200
)

// Client Tx CMDB 客户端。未配齐 BaseURL/AppID/AppKey 时 NewClient 返回 nil。
type Client struct {
	appID  string
	appKey string
	resty  *resty.Client
}

// NewClient 构造 Tx CMDB 客户端。缺 BaseURL/AppID/AppKey 时返回 nil，调用方按未配置处理。
func NewClient(cfg Config, logger *zap.Logger) *Client {
	if cfg.BaseURL == "" || cfg.AppID == "" || cfg.AppKey == "" {
		return nil
	}
	rc := resty.New().
		SetBaseURL(strings.TrimRight(cfg.BaseURL, "/")).
		SetTimeout(30*time.Second).
		SetHeader("Accept", "application/json").
		SetHeader("Content-Type", "application/json;charset=utf-8")
	httplog.WrapHTTPClient(rc.GetClient(), "tx-cmdb", logger)
	return &Client{appID: cfg.AppID, appKey: cfg.AppKey, resty: rc}
}

// GetLevel2BusinessDetail 按二级业务 ID 查询运营产品等信息。
func (c *Client) GetLevel2BusinessDetail(
	ctx context.Context,
	level2BizID int64,
) (*Level2BusinessDetail, error) {
	body := map[string]any{
		"size":     defaultPageSize,
		"scrollId": "0",
		"resultColumn": []string{
			"businessLevel1Id",
			"businessLevel1Name",
			"businessLevel2Id",
			"businessLevel2Name",
			"operationProductId",
			"operationProductName",
		},
		"condition": map[string]any{
			"businessLevel2Id": map[string]any{
				"operator": "IN",
				"value":    []int64{level2BizID},
			},
		},
	}
	result, err := c.post(ctx, pathQueryLevel2BusinessDetail, body)
	if err != nil {
		return nil, err
	}
	var list []Level2BusinessDetail
	for _, item := range mapx.GetList(result, "data.list") {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		list = append(list, Level2BusinessDetail{
			Level1BizID:    cast.ToString(mapx.Get(v, "businessLevel1Id", 0)),
			Level1BizName:  mapx.GetStr(v, "businessLevel1Name"),
			Level2BizID:    cast.ToString(mapx.Get(v, "businessLevel2Id", 0)),
			Level2BizName:  mapx.GetStr(v, "businessLevel2Name"),
			ObsProductID:   cast.ToString(mapx.Get(v, "operationProductId", 0)),
			ObsProductName: mapx.GetStr(v, "operationProductName"),
		})
	}
	if len(list) == 0 {
		return nil, nil
	}
	return &list[0], nil
}

func (c *Client) post(ctx context.Context, path string, body any) (map[string]any, error) {
	req := c.resty.R().SetContext(ctx).SetBody(body)
	for k, v := range signHeaders(c.appID, c.appKey) {
		req.SetHeader(k, v)
	}
	resp, err := req.Post(path)
	if err != nil {
		return nil, fmt.Errorf("txcmdb request: %w", err)
	}
	if !resp.IsSuccess() {
		return nil, fmt.Errorf("txcmdb: HTTP %d: %s", resp.StatusCode(), resp.String())
	}
	var result map[string]any
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return nil, fmt.Errorf("txcmdb: decode response: %w", err)
	}
	return result, nil
}

func signHeaders(appID, appKey string) map[string]string {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	sum := sha256.Sum256([]byte(timestamp + appKey))
	return map[string]string{
		"x-app-id":    appID,
		"x-timestamp": timestamp,
		"x-signature": hex.EncodeToString(sum[:]),
	}
}
