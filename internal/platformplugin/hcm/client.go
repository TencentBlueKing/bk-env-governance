// Package hcm provides a client for the bk-hcm (BlueKing Hybrid Cloud Management) API gateway.
package hcm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

// Config HCM 客户端配置
type Config struct {
	APIURL     string
	AppCode    string
	AppSecret  string
	BkUsername string
	AccountID  string
	Vendor     string
	Timeout    time.Duration
}

// Client bk-hcm API 客户端接口
type Client interface {
	// CreateBizApplicationForCreateLoadBalancer 提交创建 CLB 的业务申请
	CreateBizApplicationForCreateLoadBalancer(ctx context.Context, req *CreateCLBApplicationReq) (string, error)
	// CreateCVMApplyOrder 提交 CVM 申领工单，返回 order_id
	CreateCVMApplyOrder(ctx context.Context, bkBizID string, req *CreateCVMApplyOrderReq) (*CreateCVMApplyOrderResp, error)
	// CreateCVMRecycleOrder 提交 CVM 回收工单，返回 recycle_order_id
	CreateCVMRecycleOrder(
		ctx context.Context,
		bkBizID string,
		req *CreateCVMRecycleOrderReq,
	) (*CreateCVMRecycleOrderResp, error)
	// ListBizApplyOrders 查询业务下的资源申请单据列表
	ListBizApplyOrders(ctx context.Context, bkBizID string, req *ListBizApplyOrdersReq) ([]BizApplyOrderInfo, error)
	// ListDeviceApply 查询设备申请结果列表
	ListDeviceApply(ctx context.Context, bkBizID string, orderID int) ([]DeviceApplyInfo, error)
	// GetApplication 查询申请状态
	GetApplication(ctx context.Context, applicationID string) (*ApplicationDetail, error)
	// BatchDeleteLoadBalancer 批量删除已交付的负载均衡实例
	BatchDeleteLoadBalancer(ctx context.Context, bkBizID int64, lbIDs []string) error
	// ListBizLoadBalancers 按业务查询负载均衡实例（支持 cloud_id 过滤）
	ListBizLoadBalancers(ctx context.Context, bkBizID int64, cloudIDs []string) ([]LoadBalancerInfo, error)
	// ListRegions 查询云区域列表
	ListRegions(ctx context.Context) ([]RegionInfo, error)
	// ListVpcs 查询 VPC 列表（支持按 region 过滤，供 CLB 表单联动使用）
	ListVpcs(ctx context.Context, req *ListVpcsReq) ([]VpcInfo, error)
	// ListSubnets 查询子网列表（支持按 region/vpc/zone 过滤）
	ListSubnets(ctx context.Context, req *ListSubnetsReq) ([]SubnetInfo, error)
	// ListZones 查询指定区域的可用区列表
	ListZones(ctx context.Context, region string) ([]ZoneInfo, error)
	// CreateCOSBucket 创建 COS Bucket（异步，返回 cloud_name）
	CreateCOSBucket(ctx context.Context, req *CreateCOSBucketReq) (string, error)
	// ListCOSBuckets 查询 COS Bucket 列表
	ListCOSBuckets(ctx context.Context, req *ListCOSBucketsReq) ([]COSBucketInfo, error)
	// DeleteCOSBucket 删除 COS Bucket
	DeleteCOSBucket(ctx context.Context, req *DeleteCOSBucketReq) error
}

// hcmClient bk-hcm API 客户端实现
type hcmClient struct {
	config     *Config
	httpClient *http.Client
	logger     *zap.Logger
}

// NewClientFromConfig 从共享配置 config.HCMConfig 创建 HCM 客户端
func NewClientFromConfig(cfg config.HCMConfig, logger *zap.Logger) Client {
	return NewClient(&Config{
		APIURL:     cfg.APIURL,
		AppCode:    cfg.AppCode,
		AppSecret:  cfg.AppSecret,
		BkUsername: cfg.BkUsername,
		AccountID:  cfg.AccountID,
		Vendor:     cfg.Vendor,
		Timeout:    cfg.Timeout,
	}, logger)
}

// NewClient 创建 bk-hcm 客户端
func NewClient(cfg *Config, logger *zap.Logger) Client {
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Vendor == "" {
		cfg.Vendor = "tcloud"
	}

	return &hcmClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
		logger: logger,
	}
}

// doRequest 执行 HTTP 请求的通用方法
// 自动添加 X-Bkapi-Authorization 认证头
func (c *hcmClient) doRequest(ctx context.Context, method, url string, body io.Reader) ([]byte, error) {
	var reqBodyBytes []byte
	if body != nil {
		var err error
		reqBodyBytes, err = io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("failed to read request body: %w", err)
		}
		body = bytes.NewReader(reqBodyBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	auth := map[string]string{
		"bk_app_code":   c.config.AppCode,
		"bk_app_secret": c.config.AppSecret,
		"bk_username":   c.config.BkUsername,
	}
	authJSON, err := json.Marshal(auth)
	if err != nil {
		return nil, fmt.Errorf("marshal auth header: %w", err)
	}
	req.Header.Set("X-Bkapi-Authorization", string(authJSON))
	req.Header.Set("Content-Type", "application/json")

	reqBodyLog := string(reqBodyBytes)
	if len(reqBodyLog) > 1024 {
		reqBodyLog = reqBodyLog[:1024] + "...(truncated)"
	}
	c.logger.Info("hcm request",
		zap.String("method", method),
		zap.String("url", url),
		zap.String("request_body", reqBodyLog),
	)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	requestID := resp.Header.Get("X-Bkapi-Request-Id")
	c.logger.Info("hcm response",
		zap.String("url", url),
		zap.Int("status_code", resp.StatusCode),
		zap.String("x_bkapi_request_id", requestID),
		zap.String("response_body", string(respBody)),
	)

	if resp.StatusCode != http.StatusOK {
		bodySnippet := string(respBody)
		if len(bodySnippet) > 512 {
			bodySnippet = bodySnippet[:512] + "...(truncated)"
		}
		c.logger.Error("bk-hcm API returned error",
			zap.String("url", url),
			zap.Int("status_code", resp.StatusCode),
			zap.String("x_bkapi_request_id", requestID),
			zap.String("body", bodySnippet),
		)
		return nil, fmt.Errorf("bk-hcm API returned status %d: %s", resp.StatusCode, bodySnippet)
	}

	return respBody, nil
}

// CreateBizApplicationForCreateLoadBalancer 提交创建 CLB 的业务申请
func (c *hcmClient) CreateBizApplicationForCreateLoadBalancer(
	ctx context.Context,
	req *CreateCLBApplicationReq,
) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/vendors/%s/system/applications/types/create_load_balancer",
		c.config.APIURL, c.config.Vendor)

	// account_id 由客户端配置注入，调用方无需关心
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	c.logger.Info("creating CLB application",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
		zap.String("name", req.Name),
		zap.String("load_balancer_type", req.LoadBalancerType),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create CLB application: %w", err)
	}

	var resp CreateApplicationResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if resp.Code != 0 {
		return "", fmt.Errorf("bk-hcm API error (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil || resp.Data.ID == "" {
		return "", fmt.Errorf("bk-hcm API returned empty application ID")
	}

	c.logger.Info("CLB application created",
		zap.String("application_id", resp.Data.ID),
	)

	return resp.Data.ID, nil
}

// GetApplication 查询申请状态
func (c *hcmClient) GetApplication(ctx context.Context, applicationID string) (*ApplicationDetail, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/applications/%s", c.config.APIURL, applicationID)

	c.logger.Debug("querying application status",
		zap.String("application_id", applicationID),
	)

	respBody, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get application: %w", err)
	}

	var resp GetApplicationResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm API error (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil {
		return nil, fmt.Errorf("bk-hcm API returned empty application data")
	}

	return resp.Data, nil
}

// BatchDeleteLoadBalancer 批量删除已交付的负载均衡实例
func (c *hcmClient) BatchDeleteLoadBalancer(ctx context.Context, bkBizID int64, lbIDs []string) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/load_balancers/batch",
		c.config.APIURL, bkBizID)

	reqBody := &BatchDeleteLoadBalancerReq{IDs: lbIDs}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal delete request: %w", err)
	}

	c.logger.Info("batch deleting load balancers",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("lb_ids", lbIDs),
	)

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to delete load balancers: %w", err)
	}

	var resp BatchDeleteLoadBalancerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal delete response: %w", err)
	}

	if resp.Code != 0 {
		return fmt.Errorf("bk-hcm batch delete error (code=%d): %s", resp.Code, resp.Message)
	}

	c.logger.Info("load balancers deleted successfully",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Int("count", len(lbIDs)),
	)

	return nil
}

// ListBizLoadBalancers 按业务查询负载均衡实例，支持按 cloud_id 过滤
func (c *hcmClient) ListBizLoadBalancers(
	ctx context.Context,
	bkBizID int64,
	cloudIDs []string,
) ([]LoadBalancerInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/load_balancers/list",
		c.config.APIURL, bkBizID)

	var rules []filterRule
	if len(cloudIDs) > 0 {
		rules = append(rules, filterRule{Field: "cloud_id", Op: "in", Value: cloudIDs})
	}

	c.logger.Debug("listing load balancers",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("cloud_ids", cloudIDs),
	)

	details, err := c.doListRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list load balancers: %w", err)
	}

	var lbs []LoadBalancerInfo
	if err := json.Unmarshal(details, &lbs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal load balancers: %w", err)
	}

	return lbs, nil
}

// doListRequest 执行 bk-hcm 列表查询通用方法
func (c *hcmClient) doListRequest(ctx context.Context, url string, filter *filterExpression) (json.RawMessage, error) {
	reqBody := &listRequestBody{
		Filter: filter,
		Page: &listPage{
			Count: false,
			Start: 0,
			Limit: 500,
		},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal list request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	var resp hcmListResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list response: %w", err)
	}

	if resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm API error (code=%d): %s", resp.Code, resp.Message)
	}

	var data hcmListData
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list data: %w", err)
	}

	return data.Details, nil
}

// buildFilter 构建 AND 过滤条件
func buildFilter(rules []filterRule) *filterExpression {
	if len(rules) == 0 {
		return &filterExpression{Op: "and", Rules: []filterRule{}}
	}
	return &filterExpression{Op: "and", Rules: rules}
}

// ListDeviceApply 查询设备申请结果列表。
func (c *hcmClient) ListDeviceApply(ctx context.Context, bkBizID string, orderID int) ([]DeviceApplyInfo, error) {
	url := fmt.Sprintf("%s/api/v1/woa/bizs/%s/task/findmany/apply/device", c.config.APIURL, bkBizID)
	req := ListDeviceApplyReq{
		Filter: filterExpression{Op: "and", Rules: []filterRule{{Field: "order_id", Op: "eq", Value: orderID}}},
		Page:   listPage{Count: false, Limit: 1000},
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device apply list request: %w", err)
	}

	c.logger.Info("listing device apply results",
		zap.String("url", url),
		zap.String("bk_biz_id", bkBizID),
		zap.Int("order_id", orderID),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to list device apply results: %w", err)
	}

	var resp ListDeviceApplyResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal device apply list response: %w", err)
	}
	if !resp.Result || resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm device apply list error (code=%d): %s", resp.Code, resp.Message)
	}
	if resp.Data == nil {
		return nil, nil
	}
	return resp.Data.Info, nil
}

// ListRegions 查询云区域列表
func (c *hcmClient) ListRegions(ctx context.Context) ([]RegionInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/vendors/%s/regions/list",
		c.config.APIURL, c.config.Vendor)

	c.logger.Debug("listing regions", zap.String("vendor", c.config.Vendor))

	details, err := c.doListRequest(ctx, url, buildFilter(nil))
	if err != nil {
		return nil, fmt.Errorf("failed to list regions: %w", err)
	}

	var regions []RegionInfo
	if err := json.Unmarshal(details, &regions); err != nil {
		return nil, fmt.Errorf("failed to unmarshal regions: %w", err)
	}

	return regions, nil
}

// ListVpcs 查询 VPC 列表（支持按 region 过滤）
// URL 格式：/api/v1/cloud/bizs/{bk_biz_id}/vendors/{vendor}/vpcs/list
func (c *hcmClient) ListVpcs(ctx context.Context, req *ListVpcsReq) ([]VpcInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/vendors/%s/vpcs/list",
		c.config.APIURL, req.BkBizID, c.config.Vendor)

	var rules []filterRule
	if c.config.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: c.config.AccountID})
	}
	if req.Region != "" {
		rules = append(rules, filterRule{Field: "region", Op: "eq", Value: req.Region})
	}

	c.logger.Debug("listing vpcs",
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
	)

	details, err := c.doListRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list vpcs: %w", err)
	}

	var vpcs []VpcInfo
	if err := json.Unmarshal(details, &vpcs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal vpcs: %w", err)
	}

	return vpcs, nil
}

// ListSubnets 查询子网列表（支持按 region/vpc/zone 过滤）
func (c *hcmClient) ListSubnets(ctx context.Context, req *ListSubnetsReq) ([]SubnetInfo, error) {
	if req == nil {
		return nil, fmt.Errorf("list subnets: request is required")
	}
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/subnets/list",
		c.config.APIURL, req.BkBizID)

	var rules []filterRule
	if c.config.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: c.config.AccountID})
	}
	if req.Region != "" {
		rules = append(rules, filterRule{Field: "region", Op: "eq", Value: req.Region})
	}
	if req.CloudVpcID != "" {
		rules = append(rules, filterRule{Field: "cloud_vpc_id", Op: "eq", Value: req.CloudVpcID})
	}
	if req.Zone != "" {
		rules = append(rules, filterRule{Field: "zone", Op: "eq", Value: req.Zone})
	}

	c.logger.Debug("listing subnets", zap.Int("filter_count", len(rules)))

	details, err := c.doListRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list subnets: %w", err)
	}

	var subnets []SubnetInfo
	if err := json.Unmarshal(details, &subnets); err != nil {
		return nil, fmt.Errorf("failed to unmarshal subnets: %w", err)
	}

	return subnets, nil
}

// ListZones 查询指定区域的可用区列表
// URL: POST /api/v1/cloud/vendors/{vendor}/regions/{region}/zones/list
func (c *hcmClient) ListZones(ctx context.Context, region string) ([]ZoneInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/vendors/%s/regions/%s/zones/list",
		c.config.APIURL, c.config.Vendor, region)

	c.logger.Debug("listing zones", zap.String("region", region))

	details, err := c.doListRequest(ctx, url, buildFilter(nil))
	if err != nil {
		return nil, fmt.Errorf("failed to list zones: %w", err)
	}

	var zones []ZoneInfo
	if err := json.Unmarshal(details, &zones); err != nil {
		return nil, fmt.Errorf("failed to unmarshal zones: %w", err)
	}

	return zones, nil
}

// CreateCOSBucket 创建 COS Bucket（异步，返回 cloud_name）
func (c *hcmClient) CreateCOSBucket(ctx context.Context, req *CreateCOSBucketReq) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cos/buckets/create",
		c.config.APIURL, req.BkBizID)

	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal COS create request: %w", err)
	}

	c.logger.Info("creating COS bucket",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
		zap.String("name", req.Name),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create COS bucket: %w", err)
	}

	var resp CreateCOSBucketResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal COS create response: %w", err)
	}

	if !resp.Result {
		return "", fmt.Errorf("bk-hcm COS create failed (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil || resp.Data.CloudName == "" {
		return "", fmt.Errorf("bk-hcm COS create returned empty cloud_name")
	}

	c.logger.Info("COS bucket create submitted",
		zap.String("cloud_name", resp.Data.CloudName),
	)
	return resp.Data.CloudName, nil
}

// ListCOSBuckets 查询 COS Bucket 列表
func (c *hcmClient) ListCOSBuckets(ctx context.Context, req *ListCOSBucketsReq) ([]COSBucketInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cos/buckets/list",
		c.config.APIURL, req.BkBizID)

	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal COS list request: %w", err)
	}

	c.logger.Debug("listing COS buckets",
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to list COS buckets: %w", err)
	}

	var resp ListCOSBucketsResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal COS list response: %w", err)
	}

	if !resp.Result {
		return nil, fmt.Errorf("bk-hcm COS list failed (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil {
		return nil, nil
	}

	return resp.Data.Buckets, nil
}

// DeleteCOSBucket 删除 COS Bucket
func (c *hcmClient) DeleteCOSBucket(ctx context.Context, req *DeleteCOSBucketReq) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cos/buckets/delete",
		c.config.APIURL, req.BkBizID)

	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal COS delete request: %w", err)
	}

	c.logger.Info("deleting COS bucket",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
		zap.String("cloud_name", req.CloudName),
	)

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to delete COS bucket: %w", err)
	}

	var resp HCMSimpleResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal COS delete response: %w", err)
	}

	if !resp.Result {
		return fmt.Errorf("bk-hcm COS delete failed (code=%d): %s", resp.Code, resp.Message)
	}

	c.logger.Info("COS bucket deleted successfully",
		zap.String("cloud_name", req.CloudName),
	)
	return nil
}

// CreateCVMApplyOrder 提交 CVM 申领工单，返回 order_id
func (c *hcmClient) CreateCVMApplyOrder(
	ctx context.Context,
	bkBizID string,
	req *CreateCVMApplyOrderReq,
) (*CreateCVMApplyOrderResp, error) {
	url := fmt.Sprintf("%s/api/v1/woa/bizs/%s/task/create/apply", c.config.APIURL, bkBizID)

	// WOA 申领单需要记录实际操作用户；无用户上下文时回退到客户端配置用户。
	req.BkUsername = c.config.BkUsername
	if username := auth.GetUsername(ctx); username != "" {
		req.BkUsername = username
	}
	for index := range req.Suborders {
		if req.Suborders[index].Spec.ResAssign == 0 {
			req.Suborders[index].Spec.ResAssign = 1
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal CVM apply request: %w", err)
	}

	c.logger.Info("creating CVM apply order",
		zap.String("url", url),
		zap.String("bk_biz_id", bkBizID),
		zap.Int("require_type", req.RequireType),
		zap.Int("suborder_count", len(req.Suborders)),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create CVM apply order: %w", err)
	}

	var resp CreateCVMApplyOrderResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CVM apply response: %w", err)
	}

	if resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm CVM apply error (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil || resp.Data.OrderID == 0 {
		return nil, fmt.Errorf("bk-hcm CVM apply returned empty order_id")
	}

	c.logger.Info("CVM apply order created",
		zap.Int("order_id", resp.Data.OrderID),
	)

	return &resp, nil
}

// ListBizApplyOrders 查询业务下的资源申请单据列表
func (c *hcmClient) ListBizApplyOrders(
	ctx context.Context,
	bkBizID string,
	req *ListBizApplyOrdersReq,
) ([]BizApplyOrderInfo, error) {
	if req == nil {
		req = &ListBizApplyOrdersReq{}
	}
	if req.Page.Limit == 0 {
		req.Page.Limit = 20
	}

	url := fmt.Sprintf("%s/api/v1/woa/bizs/%s/task/findmany/apply", c.config.APIURL, bkBizID)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal CVM apply order list request: %w", err)
	}

	c.logger.Info("listing CVM apply orders",
		zap.String("url", url),
		zap.String("bk_biz_id", bkBizID),
		zap.Ints("order_ids", req.OrderIDs),
		zap.Int("page_start", req.Page.Start),
		zap.Int("page_limit", req.Page.Limit),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to list CVM apply orders: %w", err)
	}

	var resp ListBizApplyOrdersResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CVM apply order list response: %w", err)
	}

	if !resp.Result || resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm CVM apply order list error (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil {
		return nil, nil
	}

	return resp.Data.Info, nil
}

// CreateCVMRecycleOrder 提交 CVM 回收工单，返回 recycle_order_id
func (c *hcmClient) CreateCVMRecycleOrder(
	ctx context.Context,
	bkBizID string,
	req *CreateCVMRecycleOrderReq,
) (*CreateCVMRecycleOrderResp, error) {
	url := fmt.Sprintf("%s/api/v1/woa/bizs/%s/task/create/recycle/order", c.config.APIURL, bkBizID)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal CVM recycle request: %w", err)
	}

	c.logger.Info("creating CVM recycle order",
		zap.String("url", url),
		zap.String("bk_biz_id", bkBizID),
		zap.Strings("asset_ids", req.AssetIDs),
	)

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create CVM recycle order: %w", err)
	}

	var resp CreateCVMRecycleOrderResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CVM recycle response: %w", err)
	}

	if resp.Code != 0 {
		return nil, fmt.Errorf("bk-hcm CVM recycle error (code=%d): %s", resp.Code, resp.Message)
	}

	if resp.Data == nil || resp.Data.OrderID == 0 {
		return nil, fmt.Errorf("bk-hcm CVM recycle returned empty order_id")
	}

	c.logger.Info("CVM recycle order created",
		zap.Int("recycle_order_id", resp.Data.OrderID),
	)

	return &resp, nil
}
