// Package cmdb provides package functionality.
package cmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	defaultBusinessSearchLimit = 20
	maxBusinessSearchLimit     = 200
)

// BKCMDBBusinessClient 蓝鲸 CMDB 开放接口业务搜索客户端。
type BKCMDBBusinessClient interface {
	SearchBusinesses(ctx context.Context, params SearchBusinessesParams) (*SearchBusinessesResult, error)
}

// SearchBusinessesParams 蓝鲸 CMDB 业务搜索参数。
type SearchBusinessesParams struct {
	Keyword string
	Start   int32
	Limit   int32
	BkBizID int64
}

// BKCMDBConfig 蓝鲸 CMDB 开放接口配置。
type BKCMDBConfig struct {
	APIURL            string
	AppCode           string
	AppSecret         string
	BkUsername        string
	BkSupplierAccount string
	Timeout           time.Duration
}

type bkcmdbClient struct {
	cfg        *BKCMDBConfig
	httpClient *http.Client
	logger     *zap.Logger
}

// NewBKCMDBClient 创建蓝鲸 CMDB 开放接口客户端。
func NewBKCMDBClient(cfg *BKCMDBConfig, logger *zap.Logger) BKCMDBBusinessClient {
	if logger == nil {
		logger = zap.NewNop()
	}
	timeout := 10 * time.Second
	if cfg != nil && cfg.Timeout > 0 {
		timeout = cfg.Timeout
	}
	return &bkcmdbClient{
		cfg: cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: timeout,
		}, "bkcmdb", logger),
		logger: logger,
	}
}

// NewBKCMDBClientFromPluginConfig 从 plugin-server 配置创建蓝鲸 CMDB 开放接口客户端。
func NewBKCMDBClientFromPluginConfig(cfg config.BKCMDBConfig, logger *zap.Logger) BKCMDBBusinessClient {
	return NewBKCMDBClient(&BKCMDBConfig{
		APIURL:            cfg.APIURL,
		AppCode:           cfg.AppCode,
		AppSecret:         cfg.AppSecret,
		BkUsername:        cfg.BkUsername,
		BkSupplierAccount: cfg.BkSupplierAccount,
		Timeout:           cfg.Timeout,
	}, logger)
}

// SearchBusinesses searches CMDB businesses by keyword or exact business ID.
func (c *bkcmdbClient) SearchBusinesses(
	ctx context.Context,
	params SearchBusinessesParams,
) (*SearchBusinessesResult, error) {
	if c.cfg == nil || strings.TrimSpace(c.cfg.APIURL) == "" {
		return nil, fmt.Errorf("bk_cmdb: api_url is required")
	}
	if c.cfg.AppCode == "" || c.cfg.AppSecret == "" || c.cfg.BkUsername == "" {
		return nil, fmt.Errorf("bk_cmdb: app_code, app_secret and bk_username are required")
	}
	supplier := strings.TrimSpace(c.cfg.BkSupplierAccount)
	if supplier == "" {
		return nil, fmt.Errorf("bk_cmdb: bk_supplier_account is required")
	}

	body := map[string]any{
		"page": map[string]int32{
			"start": normalizeBusinessSearchStart(params.Start),
			"limit": normalizeBusinessSearchLimit(params.Limit),
		},
		"fields": searchBusinessFields(),
	}

	switch {
	case params.BkBizID > 0:
		body["biz_property_filter"] = map[string]any{
			"condition": "AND",
			"rules": []map[string]any{
				{
					"field":    "bk_biz_id",
					"operator": "equal",
					"value":    params.BkBizID,
				},
			},
		}
	case strings.TrimSpace(params.Keyword) != "":
		keyword := strings.TrimSpace(params.Keyword)
		body["biz_property_filter"] = map[string]any{
			"condition": "AND",
			"rules": []map[string]any{
				{
					"field":    "bk_biz_name",
					"operator": "contains",
					"value":    keyword,
				},
			},
		}
	}

	raw, err := c.doBKCMDBRequest(ctx, fmt.Sprintf("/api/v3/biz/search/%s", supplier), body)
	if err != nil {
		return nil, err
	}

	var rsp struct {
		Count int64              `json:"count"`
		Info  []CMDBBusinessInfo `json:"info"`
	}
	if err := json.Unmarshal(raw, &rsp); err != nil {
		return nil, fmt.Errorf("bk_cmdb: decode business search response: %w", err)
	}

	return &SearchBusinessesResult{
		Count:      rsp.Count,
		Businesses: rsp.Info,
	}, nil
}

func (c *bkcmdbClient) doBKCMDBRequest(ctx context.Context, path string, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("bk_cmdb: marshal request: %w", err)
	}

	base := strings.TrimRight(c.cfg.APIURL, "/")
	urlStr := base + "/" + strings.TrimLeft(path, "/")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, strings.NewReader(string(payload)))
	if err != nil {
		return nil, fmt.Errorf("bk_cmdb: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	authPayload, err := json.Marshal(map[string]string{
		"bk_app_code":   c.cfg.AppCode,
		"bk_app_secret": c.cfg.AppSecret,
		"bk_username":   c.cfg.BkUsername,
	})
	if err != nil {
		return nil, fmt.Errorf("bk_cmdb: marshal authorization header: %w", err)
	}
	req.Header.Set("X-Bkapi-Authorization", string(authPayload))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bk_cmdb request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("bk_cmdb: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bk_cmdb: HTTP %d: %s", resp.StatusCode, string(raw))
	}

	return decodeBKCMDBEnvelope(raw)
}

func decodeBKCMDBEnvelope(raw []byte) ([]byte, error) {
	var top struct {
		Result  bool            `json:"result"`
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, fmt.Errorf("bk_cmdb: decode envelope: %w", err)
	}
	if top.Code != 0 || !top.Result {
		return nil, fmt.Errorf("bk_cmdb: code=%d message=%s", top.Code, top.Message)
	}
	if len(top.Data) == 0 {
		return nil, fmt.Errorf("bk_cmdb: missing data in response")
	}
	return top.Data, nil
}

func normalizeBusinessSearchStart(start int32) int32 {
	if start < 0 {
		return 0
	}
	return start
}

func normalizeBusinessSearchLimit(limit int32) int32 {
	if limit <= 0 {
		return defaultBusinessSearchLimit
	}
	if limit > maxBusinessSearchLimit {
		return maxBusinessSearchLimit
	}
	return limit
}

func searchBusinessFields() []string {
	return []string{
		"bk_biz_id",
		"bk_biz_name",
		"bk_biz_maintainer",
		"bk_biz_productor",
		"bk_biz_developer",
		"bk_biz_tester",
		"time_zone",
		"language",
		"bk_supplier_account",
		"create_time",
		"last_time",
		"default",
		"operator",
		"life_cycle",
		"bk_created_at",
		"bk_updated_at",
		"bk_created_by",
	}
}
