// Package udns provides UDNS OpenAPI client for domain management.
package udns

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	apiPathQueryAppsDomains = "/openapi/v1/query_apps_domains"
	apiPathQueryDomain      = "/openapi/v1/query_domain"
	apiPathAddDomain        = "/openapi/v1/add_domain"
	apiPathDelDomain        = "/openapi/v1/del_domain"
	apiPathModDomain        = "/openapi/v1/mod_domain"
)

// Client UDNS API 客户端接口
type Client interface {
	QueryAppsDomains(ctx context.Context, req *QueryAppsDomainsReq) (*QueryAppsDomainsResp, error)
	QueryDomain(ctx context.Context, req *QueryDomainReq) (*QueryDomainResp, error)
	AddDomain(ctx context.Context, req []*AddDomainReq) (map[string]*DomainResult, error)
	DeleteDomain(ctx context.Context, req *DeleteDomainReq) (map[string]*DomainResult, error)
	ModDomain(ctx context.Context, req []*ModDomainReq) (map[string]*DomainResult, error)
}

// QueryAppsDomainsReq 查询应用泛域名请求
type QueryAppsDomainsReq struct {
	User   string   `json:"user"`
	Name   []string `json:"name"`
	Limit  int      `json:"limit,omitempty"`
	Offset int      `json:"offset,omitempty"`
}

// AppDomainInfo 应用泛域名信息
type AppDomainInfo struct {
	Name     string   `json:"name"`
	Domain   []string `json:"domain"`
	Operator string   `json:"operator"`
}

// QueryAppsDomainsResp 查询应用泛域名响应
type QueryAppsDomainsResp struct {
	Count  int             `json:"count"`
	Data   []AppDomainInfo `json:"data"`
	Offset int             `json:"offset"`
	Limit  int             `json:"limit"`
}

// QueryDomainReq 查询域名请求
type QueryDomainReq struct {
	Name   []string `json:"name,omitempty"`
	Owner  []string `json:"owner,omitempty"`
	Limit  int      `json:"limit,omitempty"`
	Offset int      `json:"offset,omitempty"`
}

// DomainConfig 域名解析配置
type DomainConfig struct {
	Content string `json:"content"`
	Route   string `json:"route"`
	UType   int    `json:"uType"`
}

// DomainRecord 域名记录
type DomainRecord struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Owner            string         `json:"owner"`
	Operator         string         `json:"operator"`
	UTTL             int            `json:"uTTL"`
	Description      string         `json:"description"`
	Config           []DomainConfig `json:"config"`
	CreatedTime      int64          `json:"created_time"`
	UpdatedTime      int64          `json:"updated_time"`
	BusinessName     string         `json:"business_name"`
	BusinessGroup    string         `json:"business_group"`
	BelongProduction string         `json:"belong_production"`
	Environment      string         `json:"environment"`
}

// QueryDomainResp 查询域名响应
type QueryDomainResp struct {
	Count  int            `json:"count"`
	Data   []DomainRecord `json:"data"`
	Offset int            `json:"offset"`
	Limit  int            `json:"limit"`
}

// AddDomainReq 新增域名请求（单条）
type AddDomainReq struct {
	Name             string         `json:"name"`
	Owner            string         `json:"owner"`
	Operator         string         `json:"operator,omitempty"`
	UTTL             int            `json:"uTTL"`
	Zone             string         `json:"zone,omitempty"`
	Config           []DomainConfig `json:"config"`
	Description      string         `json:"description,omitempty"`
	BusinessName     string         `json:"business_name,omitempty"`
	BusinessGroup    string         `json:"business_group,omitempty"`
	BelongProduction string         `json:"belong_production,omitempty"`
	Environment      string         `json:"environment,omitempty"`
}

// DeleteDomainReq 删除域名请求
type DeleteDomainReq struct {
	Name   []string `json:"name"`
	Reason string   `json:"reason"`
}

// ModDomainReq 修改域名请求（与 AddDomainReq 类似，无 zone 字段）
type ModDomainReq struct {
	Name             string         `json:"name"`
	Owner            string         `json:"owner"`
	Operator         string         `json:"operator,omitempty"`
	UTTL             int            `json:"uTTL"`
	Config           []DomainConfig `json:"config"`
	Description      string         `json:"description,omitempty"`
	BusinessName     string         `json:"business_name,omitempty"`
	BusinessGroup    string         `json:"business_group,omitempty"`
	BelongProduction string         `json:"belong_production,omitempty"`
	Environment      string         `json:"environment,omitempty"`
}

// DomainResult 域名操作结果
type DomainResult struct {
	Message string `json:"Message"`
	Success bool   `json:"Success"`
}

// udnsAPIResp UDNS 统一 API 响应格式
type udnsAPIResp struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
	Msg  string          `json:"msg"`
}

type udnsClient struct {
	apiURL     string
	appName    string
	appToken   string
	httpClient *http.Client
	logger     *zap.Logger
}

// NewClient 创建 UDNS 客户端。
func NewClient(
	apiURL, appName, appToken string,
	insecureSkipVerify bool,
	timeout time.Duration,
	logger *zap.Logger,
) Client {
	apiURL = strings.TrimSuffix(apiURL, "/")
	tlsConfig := &tls.Config{InsecureSkipVerify: insecureSkipVerify}
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	return &udnsClient{
		apiURL:   apiURL,
		appName:  appName,
		appToken: appToken,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout:   timeout,
			Transport: transport,
		}, "udns", logger),
		logger: logger,
	}
}

// buildHMACAuthHeaders 生成 HTTP HMAC-SHA256 鉴权请求头。
func buildHMACAuthHeaders(username, secretKey string, body []byte) map[string]string {
	sum := sha256.Sum256(body)
	bodyDigest := fmt.Sprintf("SHA-256=%s", base64.StdEncoding.EncodeToString(sum[:]))
	gmTime := time.Now().UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
	strToSign := fmt.Sprintf("date: %s\ndigest: %s", gmTime, bodyDigest)

	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(strToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	authStr := fmt.Sprintf(
		`hmac username="%s", algorithm="hmac-sha256", headers="date digest", signature="%s"`,
		username, signature,
	)
	return map[string]string{
		"Authorization": authStr,
		"Digest":        bodyDigest,
		"Date":          gmTime,
	}
}

// newSignedPOSTRequest 创建带 JSON 体与 HMAC 鉴权头的 POST 请求。
func (c *udnsClient) newSignedPOSTRequest(ctx context.Context, url string, bodyBytes []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	authHeaders := buildHMACAuthHeaders(c.appName, c.appToken, bodyBytes)
	for k, v := range authHeaders {
		req.Header.Set(k, v)
	}
	return req, nil
}

func (c *udnsClient) doRequest(ctx context.Context, path string, reqBody interface{}) ([]byte, error) {
	var bodyBytes []byte
	var err error
	if reqBody != nil {
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
	} else {
		bodyBytes = []byte("{}")
	}

	url := c.apiURL + path
	req, err := c.newSignedPOSTRequest(ctx, url, bodyBytes)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("UDNS API error",
			zap.String("url", url),
			zap.Int("status_code", resp.StatusCode),
			zap.String("body", string(respBody)),
		)
		return nil, fmt.Errorf("UDNS API status %d: %s", resp.StatusCode, string(respBody))
	}

	var base udnsAPIResp
	if err := json.Unmarshal(respBody, &base); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	if base.Code != 0 {
		return nil, fmt.Errorf("UDNS API code=%d: %s", base.Code, base.Msg)
	}

	return base.Data, nil
}

// QueryAppsDomains 查询应用支持的泛域名列表
func (c *udnsClient) QueryAppsDomains(ctx context.Context, req *QueryAppsDomainsReq) (*QueryAppsDomainsResp, error) {
	data, err := c.doRequest(ctx, apiPathQueryAppsDomains, req)
	if err != nil {
		return nil, err
	}
	var out QueryAppsDomainsResp
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unmarshal query_apps_domains response: %w", err)
	}
	return &out, nil
}

// QueryDomain 按名称精确查询域名记录
func (c *udnsClient) QueryDomain(ctx context.Context, req *QueryDomainReq) (*QueryDomainResp, error) {
	data, err := c.doRequest(ctx, apiPathQueryDomain, req)
	if err != nil {
		return nil, err
	}
	var out QueryDomainResp
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unmarshal query_domain response: %w", err)
	}
	return &out, nil
}

// AddDomain 新增域名记录
func (c *udnsClient) AddDomain(ctx context.Context, req []*AddDomainReq) (map[string]*DomainResult, error) {
	data, err := c.doRequest(ctx, apiPathAddDomain, req)
	if err != nil {
		return nil, err
	}
	var out map[string]*DomainResult
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unmarshal add_domain response: %w", err)
	}
	return out, nil
}

// DeleteDomain 删除域名记录
func (c *udnsClient) DeleteDomain(ctx context.Context, req *DeleteDomainReq) (map[string]*DomainResult, error) {
	data, err := c.doRequest(ctx, apiPathDelDomain, req)
	if err != nil {
		return nil, err
	}
	var out map[string]*DomainResult
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unmarshal del_domain response: %w", err)
	}
	return out, nil
}

// ModDomain 修改域名记录
func (c *udnsClient) ModDomain(ctx context.Context, req []*ModDomainReq) (map[string]*DomainResult, error) {
	data, err := c.doRequest(ctx, apiPathModDomain, req)
	if err != nil {
		return nil, err
	}
	var out map[string]*DomainResult
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unmarshal mod_domain response: %w", err)
	}
	return out, nil
}
