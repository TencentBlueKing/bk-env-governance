// Package gslb provides GSLB HTTP API client for public domain management.
package gslb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const apiPathPrefix = "/cgi-bin/gslb4"

// getDomainConfResultDomainNotFound 为 get_domain_conf 在域名不存在时返回的 Result。
// 示例 ErrMsg：Domain [ test.example.com. ] is not exist in Tbl_Domain_IDCConfig
const getDomainConfResultDomainNotFound = 16

// ErrDomainNotFound 表示 get_domain_conf 返回「域名不存在」的 API 语义（与 HTTP/网络错误区分）。
var ErrDomainNotFound = errors.New("gslb: domain not found")

// Client GSLB API 客户端接口
type Client interface {
	AddDomain(ctx context.Context, req *AddDomainReq) error
	ModDomain(ctx context.Context, req *ModDomainReq) error
	DeleteDomain(ctx context.Context, req *DeleteDomainReq) error
	GetDomainConf(ctx context.Context, req *GetDomainConfReq) (*GetDomainConfResp, error)
	AutorunIdcByIP(ctx context.Context, req *AutorunIdcByIPReq) (*AutorunIdcByIPResp, error)
}

// AutorunIdcByIPReq autorun_idc_by_ip 请求
type AutorunIdcByIPReq struct {
	Flag           int    `json:"flag"`
	IP             string `json:"ip"`                // 分号分隔的 IP 列表
	IsMergedByCity int    `json:"is_merged_by_city"` // 1 = 按城市合并
	IPType         string `json:"ip_type"`           // "ipv4"
}

// AutorunIdcByIPResp autorun_idc_by_ip 响应
type AutorunIdcByIPResp struct {
	BaseResp
	IDCConfigs []IDCAutorunResult `json:"Tbl_Domain_IDCConfig"`
}

// IDCAutorunResult IP → IDC 映射结果
type IDCAutorunResult struct {
	StrIPList string `json:"strIPlist"`
	IDCID     int    `json:"ulIDCID"`
	IDCFlag   int    `json:"ulIDCFlag"`
}

// ──────────────────── 请求结构体 ────────────────────

// AddDomainReq add_domain 请求
type AddDomainReq struct {
	NSysId           int         `json:"nSysId"`
	SProposer        string      `json:"sProposer"`
	SDomainName      string      `json:"sDomainName"`
	SOwner           string      `json:"sOwner"`
	SRespon          string      `json:"sRespon,omitempty"`
	UZoneID          int         `json:"uZoneID"`
	SZoneName        string      `json:"sZoneName"`
	UTTL             int         `json:"uTTL"`
	SCountry         string      `json:"sCountry"`
	SISP             string      `json:"sISP"`
	SDepart          string      `json:"sDepart,omitempty"`
	SBussiness1      string      `json:"sBussiness1,omitempty"` // API 历史拼写，非 Business
	SBussiness2      string      `json:"sBussiness2,omitempty"` // API 历史拼写，非 Business
	SRemark          string      `json:"sRemark,omitempty"`
	SComment         string      `json:"sComment,omitempty"`
	UCooperationFlag int         `json:"uCooperationFlag,omitempty"`
	Idc              []IdcRecord `json:"Idc"`
	RR               []RRRecord  `json:"RR"`
}

// ModDomainReq mod_domain 请求
type ModDomainReq struct {
	NSysId      int         `json:"nSysId"`
	SProposer   string      `json:"sProposer"`
	SDomainName string      `json:"sDomainName"`
	SOwner      string      `json:"sOwner"`
	SRespon     string      `json:"sRespon,omitempty"`
	UZoneID     int         `json:"uZoneID"`
	SZoneName   string      `json:"sZoneName"`
	UTTL        int         `json:"uTTL"`
	SCountry    string      `json:"sCountry"`
	SISP        string      `json:"sISP"`
	SDepart     string      `json:"sDepart,omitempty"`
	SBussiness1 string      `json:"sBussiness1,omitempty"` // API 历史拼写
	SBussiness2 string      `json:"sBussiness2,omitempty"` // API 历史拼写
	SRemark     string      `json:"sRemark,omitempty"`
	SComment    string      `json:"sComment,omitempty"`
	Idc         []IdcRecord `json:"Idc"`
	RR          []RRRecord  `json:"RR"`
}

// DeleteDomainReq delete_domain 请求（注意字段名为 sDomain，非 sDomainName）
type DeleteDomainReq struct {
	NSysId    int    `json:"nSysId"`
	SProposer string `json:"sProposer"`
	SDomain   string `json:"sDomain"`
}

// GetDomainConfReq get_domain_conf 请求（注意字段名为 sDomain，非 sDomainName）
type GetDomainConfReq struct {
	NSysId      int    `json:"nSysId"`
	SDomainName string `json:"sDomain"`
}

// ──────────────────── 响应结构体 ────────────────────

// BaseResp GSLB 统一响应信封
type BaseResp struct {
	Result int    `json:"Result"`
	ErrMsg string `json:"ErrMsg"`
}

// GetDomainConfResp get_domain_conf 响应
type GetDomainConfResp struct {
	BaseResp
	UDomainID   int         `json:"uDomainID"`
	SDomainName string      `json:"sDomainName"`
	UZoneID     int         `json:"uZoneID"`
	SZoneName   string      `json:"sZoneName"`
	UTTL        int         `json:"uTTL"`
	SCountry    string      `json:"sCountry"`
	SISP        string      `json:"sISP"`
	SComment    string      `json:"sComment"`
	UIDCCount   int         `json:"uIDCCount"`
	URRCount    int         `json:"uRRCount"`
	Idc         []IdcRecord `json:"Idc"`
	RR          []RRRecord  `json:"RR"`
}

// ──────────────────── 共用子结构体 ────────────────────

// RRRecord RR 记录（请求和响应共用）
type RRRecord struct {
	UCountry     int    `json:"uCountry"`
	UISP         int    `json:"uISP"`
	UProvince    int    `json:"uProvince"`
	UTTL         int    `json:"uTTL"`
	UType        int    `json:"uType"`
	SLocalDns    string `json:"sLocalDns"`
	SMasterIDCID string `json:"sMasterIDCID"` // string 类型，非 int
	SMasterList  string `json:"sMasterList"`
	SSlaveIDCID  string `json:"sSlaveIDCID"`
	SSlaveList   string `json:"sSlaveList"`
	UFlag        int    `json:"uFlag"`
}

// IdcRecord IDC 配置（请求和响应共用）
type IdcRecord struct {
	UIdcId   int    `json:"uIdcId"`
	UIdcFlag int    `json:"uIdcFlag"`
	SIPList  string `json:"sIPList"`
}

// ──────────────────── 客户端实现 ────────────────────

type gslbClient struct {
	apiURL     string
	sysId      int
	httpClient *http.Client
	logger     *zap.Logger
}

// NewClient 创建 GSLB 客户端
func NewClient(apiURL string, sysId int, timeout time.Duration, logger *zap.Logger) Client {
	apiURL = strings.TrimSuffix(apiURL, "/")
	apiURL += apiPathPrefix
	return &gslbClient{
		apiURL: apiURL,
		sysId:  sysId,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: timeout,
		}, "gslb", logger),
		logger: logger,
	}
}

func (c *gslbClient) doRequest(ctx context.Context, path string, reqBody interface{}, respTarget interface{}) error {
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request body: %w", err)
	}

	url := c.apiURL + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.logger.Error("GSLB API HTTP error",
			zap.String("url", url),
			zap.Int("status_code", resp.StatusCode),
			zap.String("body", string(respBody)),
		)
		return fmt.Errorf("GSLB API status %d: %s", resp.StatusCode, string(respBody))
	}

	if err := json.Unmarshal(respBody, respTarget); err != nil {
		return fmt.Errorf("unmarshal response: %w", err)
	}

	return nil
}

func ensureTrailingDot(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		return s + "."
	}
	return s
}

// AddDomain 创建域名（POST /add_domain）
func (c *gslbClient) AddDomain(ctx context.Context, req *AddDomainReq) error {
	req.NSysId = c.sysId
	req.SDomainName = ensureTrailingDot(req.SDomainName)
	req.SZoneName = ensureTrailingDot(req.SZoneName)

	var resp BaseResp
	if err := c.doRequest(ctx, "/add_domain", req, &resp); err != nil {
		return err
	}
	if resp.Result != 0 {
		return fmt.Errorf("add_domain failed: Result=%d, ErrMsg=%s", resp.Result, resp.ErrMsg)
	}
	return nil
}

// ModDomain 修改域名（POST /mod_domain）
func (c *gslbClient) ModDomain(ctx context.Context, req *ModDomainReq) error {
	req.NSysId = c.sysId
	req.SDomainName = ensureTrailingDot(req.SDomainName)
	req.SZoneName = ensureTrailingDot(req.SZoneName)

	var resp BaseResp
	if err := c.doRequest(ctx, "/mod_domain", req, &resp); err != nil {
		return err
	}
	if resp.Result != 0 {
		return fmt.Errorf("mod_domain failed: Result=%d, ErrMsg=%s", resp.Result, resp.ErrMsg)
	}
	return nil
}

// DeleteDomain 删除域名（POST /delete_domain）
func (c *gslbClient) DeleteDomain(ctx context.Context, req *DeleteDomainReq) error {
	req.NSysId = c.sysId
	req.SDomain = ensureTrailingDot(req.SDomain)

	var resp BaseResp
	if err := c.doRequest(ctx, "/delete_domain", req, &resp); err != nil {
		return err
	}
	if resp.Result != 0 {
		return fmt.Errorf("delete_domain failed: Result=%d, ErrMsg=%s", resp.Result, resp.ErrMsg)
	}
	return nil
}

// GetDomainConf 查询域名配置（POST /get_domain_conf）
func (c *gslbClient) GetDomainConf(ctx context.Context, req *GetDomainConfReq) (*GetDomainConfResp, error) {
	req.NSysId = c.sysId
	req.SDomainName = ensureTrailingDot(req.SDomainName)

	var resp GetDomainConfResp
	if err := c.doRequest(ctx, "/get_domain_conf", req, &resp); err != nil {
		return nil, err
	}
	if resp.Result != 0 {
		if resp.Result == getDomainConfResultDomainNotFound {
			return nil, fmt.Errorf("%w: Result=%d, ErrMsg=%s", ErrDomainNotFound, resp.Result, resp.ErrMsg)
		}
		return nil, fmt.Errorf("get_domain_conf failed: Result=%d, ErrMsg=%s", resp.Result, resp.ErrMsg)
	}
	return &resp, nil
}

// AutorunIdcByIP 根据 IP 列表自动解析 IDC 配置（POST /autorun_idc_by_ip）
func (c *gslbClient) AutorunIdcByIP(ctx context.Context, req *AutorunIdcByIPReq) (*AutorunIdcByIPResp, error) {
	var resp AutorunIdcByIPResp
	if err := c.doRequest(ctx, "/autorun_idc_by_ip", req, &resp); err != nil {
		return nil, err
	}
	if resp.Result != 0 {
		return nil, fmt.Errorf("autorun_idc_by_ip failed: Result=%d, ErrMsg=%s", resp.Result, resp.ErrMsg)
	}
	return &resp, nil
}
