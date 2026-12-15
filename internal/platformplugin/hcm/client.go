// Package hcm provides a client for the bk-hcm (BlueKing Hybrid Cloud Management) API gateway.
package hcm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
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
	// GetBizCvm 查询业务下主机详情（按 HCM 主机 ID 精确查询，用于 CVM 导入纳管）
	GetBizCvm(ctx context.Context, bkBizID int64, cvmID string) (*CVMInfo, error)
	// ListBizCvms 查询业务下主机列表（按 cloud_id / 内网 IP 等条件反查，用于 CVM 导入纳管）
	ListBizCvms(ctx context.Context, bkBizID int64, req *ListBizCvmsReq) ([]CVMInfo, error)
	// GetApplication 查询申请状态
	GetApplication(ctx context.Context, applicationID string) (*ApplicationDetail, error)
	// BatchDeleteLoadBalancer 批量删除已交付的负载均衡实例
	BatchDeleteLoadBalancer(ctx context.Context, bkBizID int64, lbIDs []string) error
	// ListBizLoadBalancers 按业务查询负载均衡实例（支持 cloud_id 过滤）
	ListBizLoadBalancers(ctx context.Context, bkBizID int64, cloudIDs []string) ([]LoadBalancerInfo, error)
	// ListRegions 查询云区域列表（vendor 为空则使用配置默认 vendor）
	ListRegions(ctx context.Context, vendor string) ([]RegionInfo, error)
	// ListVpcs 查询 VPC 列表（支持按 region 过滤，供 CLB 表单联动使用）
	ListVpcs(ctx context.Context, req *ListVpcsReq) ([]VpcInfo, error)
	// ListSubnets 查询子网列表（支持按 region/vpc/zone 过滤）
	ListSubnets(ctx context.Context, req *ListSubnetsReq) ([]SubnetInfo, error)
	// ListZones 查询指定区域的可用区列表
	ListZones(ctx context.Context, region string) ([]ZoneInfo, error)
	// ListAccounts 按业务查询云账号列表
	ListAccounts(ctx context.Context, req *ListAccountsReq) ([]AccountInfo, error)
	// CreateCOSBucket 创建 COS Bucket（异步，返回 cloud_name）
	CreateCOSBucket(ctx context.Context, req *CreateCOSBucketReq) (string, error)
	// ListCOSBuckets 查询 COS Bucket 列表
	ListCOSBuckets(ctx context.Context, req *ListCOSBucketsReq) ([]COSBucketInfo, error)
	// DeleteCOSBucket 删除 COS Bucket
	DeleteCOSBucket(ctx context.Context, req *DeleteCOSBucketReq) error
	// CreateTargetGroup 创建目标组
	CreateTargetGroup(ctx context.Context, bkBizID int64, req *CreateTargetGroupReq) ([]string, error)
	// UpdateTargetGroup 更新目标组基础信息
	UpdateTargetGroup(ctx context.Context, bkBizID int64, targetGroupID string, req *UpdateTargetGroupReq) error
	// GetTargetGroup 查询目标组详情
	GetTargetGroup(ctx context.Context, bkBizID int64, targetGroupID string) (*TargetGroupDetail, error)
	// ListBizTargetGroups 查询业务下目标组列表
	ListBizTargetGroups(ctx context.Context, bkBizID int64, lbID string) ([]TargetGroupInfo, error)
	// BatchDeleteTargetGroup 批量删除目标组
	BatchDeleteTargetGroup(ctx context.Context, bkBizID int64, targetGroupIDs []string) error
	// BatchCreateTargetGroupRS 批量创建目标组 RS
	BatchCreateTargetGroupRS(ctx context.Context, bkBizID int64, req *BatchCreateTargetGroupRSReq) (string, error)
	// BatchDeleteRS 批量删除目标组 RS
	BatchDeleteRS(ctx context.Context, bkBizID int64, targetIDs []string) (string, error)
	// UpdateTargetGroupRSPort 批量更新目标组 RS 端口
	UpdateTargetGroupRSPort(ctx context.Context, bkBizID int64, targetGroupID string, req *UpdateRSPortReq) (string, error)
	// UpdateTargetGroupRSWeight 批量更新目标组 RS 权重
	UpdateTargetGroupRSWeight(ctx context.Context, bkBizID int64, req *UpdateRSWeightReq) (string, error)
	// CreateBizListener 创建监听器
	CreateBizListener(ctx context.Context, bkBizID int64, lbID string, req *CreateListenerReq) (string, error)
	// UpdateBizListener 更新监听器
	UpdateBizListener(ctx context.Context, bkBizID int64, listenerID string, req *UpdateListenerReq) error
	// GetBizListener 查询监听器详情
	GetBizListener(ctx context.Context, bkBizID int64, listenerID string) (*ListenerDetail, error)
	// ListBizListeners 查询指定负载均衡下监听器列表
	ListBizListeners(ctx context.Context, bkBizID int64, lbID string) ([]ListenerInfo, error)
	// BatchDeleteListener 批量删除监听器（异步，返回任务管理单 ID）
	BatchDeleteListener(ctx context.Context, bkBizID int64, listenerIDs []string) (string, error)
	// BatchCreateTCloudRules 批量创建腾讯云监听器规则
	BatchCreateTCloudRules(ctx context.Context, bkBizID int64, listenerID string, req *BatchCreateRulesReq) (string, error)
	// UpdateTCloudRule 更新腾讯云监听器规则
	UpdateTCloudRule(ctx context.Context, bkBizID int64, listenerID, ruleID string, req *UpdateRuleReq) error
	// ListTCloudBizListenerRules 查询腾讯云监听器规则列表
	ListTCloudBizListenerRules(ctx context.Context, bkBizID int64, listenerID string) ([]ListenerRuleInfo, error)
	// BatchDeleteTCloudURLRule 批量删除腾讯云监听器规则
	BatchDeleteTCloudURLRule(ctx context.Context, bkBizID int64, listenerID string, ruleIDs []string) error
	// UpdateTargetGroupHealthCheck 更新目标组健康检查
	UpdateTargetGroupHealthCheck(
		ctx context.Context, bkBizID int64, targetGroupID string, healthCheck map[string]any,
	) error
	// ListTaskManagementStates 批量查询任务管理单状态
	ListTaskManagementStates(ctx context.Context, bkBizID int64, ids []string) ([]TaskManagementState, error)
}

// loadBalancerDeleteTimeout 是删除 CLB 的请求超时。删除是同步接口，bk-hcm 要等云上删除完成才返回，
// 实测常超过 20s，通用超时余量不足；取值低于 CLB 插件 delete 动作超时（120s）。
const loadBalancerDeleteTimeout = 100 * time.Second

// hcmClient bk-hcm API 客户端实现
type hcmClient struct {
	config     *Config
	httpClient *http.Client
	// slowHTTPClient 用于 bk-hcm 同步执行云上操作、耗时较长的接口（如删除 CLB）
	slowHTTPClient *http.Client
	logger         *zap.Logger
}

type createListenerLogFields struct {
	BkBizID        int64  `json:"bk_biz_id"`
	LBID           string `json:"lb_id"`
	Name           string `json:"name,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Port           int    `json:"port,omitempty"`
	EndPort        int    `json:"end_port,omitempty"`
	Scheduler      string `json:"scheduler,omitempty"`
	SessionType    string `json:"session_type,omitempty"`
	SessionExpire  int    `json:"session_expire"`
	TargetGroupID  string `json:"target_group_id,omitempty"`
	Domain         string `json:"domain,omitempty"`
	URL            string `json:"url,omitempty"`
	SniSwitch      int    `json:"sni_switch,omitempty"`
	HasCertificate bool   `json:"has_certificate"`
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
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: cfg.Timeout,
		}, "hcm", logger),
		slowHTTPClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: max(cfg.Timeout, loadBalancerDeleteTimeout),
		}, "hcm", logger),
		logger: logger,
	}
}

// doRequest 执行 HTTP 请求的通用方法
// 自动添加 X-Bkapi-Authorization 认证头
func (c *hcmClient) doRequest(ctx context.Context, method, url string, body io.Reader) ([]byte, error) {
	return c.doRequestWith(ctx, c.httpClient, method, url, body)
}

// doRequestWith 使用指定的 HTTP 客户端执行请求（不同接口可使用不同超时）
func (c *hcmClient) doRequestWith(
	ctx context.Context,
	httpClient *http.Client,
	method, url string,
	body io.Reader,
) ([]byte, error) {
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

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	requestID := resp.Header.Get("X-Bkapi-Request-Id")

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
		return "", &APIError{Action: "API", Code: resp.Code, Message: resp.Message}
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
		return nil, &APIError{Action: "API", Code: resp.Code, Message: resp.Message}
	}

	if resp.Data == nil {
		return nil, fmt.Errorf("bk-hcm API returned empty application data")
	}

	return resp.Data, nil
}

// BatchDeleteLoadBalancer 批量删除已交付的负载均衡实例。
//
// 删除是幂等的：实例已不存在（bk-hcm 返回 2000003）视为已删除。上次请求超时但 bk-hcm 已删完时，
// 重试会走到这里，不能因此卡住组件回收。bk-hcm 批量删除中只要有一个实例不存在就整批拒绝，
// 此时逐个删除，确保仍存在的实例被删除。
func (c *hcmClient) BatchDeleteLoadBalancer(ctx context.Context, bkBizID int64, lbIDs []string) error {
	c.logger.Info("batch deleting load balancers",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("lb_ids", lbIDs),
	)

	err := c.deleteLoadBalancers(ctx, bkBizID, lbIDs)
	if IsRecordNotFound(err) && len(lbIDs) > 1 {
		err = nil
		for _, id := range lbIDs {
			if delErr := c.deleteLoadBalancers(ctx, bkBizID, []string{id}); delErr != nil && !IsRecordNotFound(delErr) {
				return delErr
			}
		}
	}
	if IsRecordNotFound(err) {
		c.logger.Info("load balancers already deleted, treating as success",
			zap.Int64("bk_biz_id", bkBizID),
			zap.Strings("lb_ids", lbIDs),
		)
		return nil
	}
	if err != nil {
		return err
	}

	c.logger.Info("load balancers deleted successfully",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Int("count", len(lbIDs)),
	)
	return nil
}

// deleteLoadBalancers 调用 bk-hcm 批量删除接口；删除同步等待云上完成，使用长超时客户端。
func (c *hcmClient) deleteLoadBalancers(ctx context.Context, bkBizID int64, lbIDs []string) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/load_balancers/batch",
		c.config.APIURL, bkBizID)

	body, err := json.Marshal(&BatchDeleteLoadBalancerReq{IDs: lbIDs})
	if err != nil {
		return fmt.Errorf("failed to marshal delete request: %w", err)
	}

	respBody, err := c.doRequestWith(ctx, c.slowHTTPClient, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to delete load balancers: %w", err)
	}

	var resp BatchDeleteLoadBalancerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal delete response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "batch delete", Code: resp.Code, Message: resp.Message}
	}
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
		return nil, &APIError{Action: "API", Code: resp.Code, Message: resp.Message}
	}

	var data hcmListData
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list data: %w", err)
	}

	return data.Details, nil
}

// doListAllRequest 执行带分页的 bk-hcm 列表查询，直到拉取完全部数据。
func (c *hcmClient) doListAllRequest(
	ctx context.Context,
	url string,
	filter *filterExpression,
) (json.RawMessage, error) {
	const pageLimit uint = 500

	allDetails := make([]json.RawMessage, 0)
	var start uint32

	for {
		reqBody := &listRequestBody{
			Filter: filter,
			Page: &listPage{
				Count: false,
				Start: start,
				Limit: pageLimit,
			},
		}

		body, err := json.Marshal(reqBody)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal paged list request: %w", err)
		}

		respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}

		var resp hcmListResp
		if err := json.Unmarshal(respBody, &resp); err != nil {
			return nil, fmt.Errorf("failed to unmarshal paged list response: %w", err)
		}
		if resp.Code != 0 {
			return nil, &APIError{Action: "API", Code: resp.Code, Message: resp.Message}
		}

		var data hcmListData
		if err := json.Unmarshal(resp.Data, &data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal paged list data: %w", err)
		}

		var pageItems []json.RawMessage
		if err := json.Unmarshal(data.Details, &pageItems); err != nil {
			return nil, fmt.Errorf("failed to unmarshal paged list details: %w", err)
		}

		allDetails = append(allDetails, pageItems...)
		if len(pageItems) < int(pageLimit) {
			break
		}
		start += uint32(len(pageItems))
	}

	merged, err := json.Marshal(allDetails)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal merged paged list details: %w", err)
	}
	return merged, nil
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
		return nil, &APIError{Action: "device apply list", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return nil, nil
	}
	return resp.Data.Info, nil
}

// GetBizCvm 查询业务下主机详情（get_biz_cvm，按 HCM 主机 ID 精确查询）。
// 用于 CVM 导入纳管场景（部署时查询回填输出值与真实状态）。
func (c *hcmClient) GetBizCvm(ctx context.Context, bkBizID int64, cvmID string) (*CVMInfo, error) {
	if cvmID == "" {
		return nil, fmt.Errorf("cvm id is required")
	}

	requestURL := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cvms/%s", c.config.APIURL, bkBizID, url.PathEscape(cvmID))

	c.logger.Info("getting biz cvm detail",
		zap.Int64("bk_biz_id", bkBizID),
		zap.String("cvm_id", cvmID),
	)

	respBody, err := c.doRequest(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get biz cvm: %w", err)
	}

	var resp getBizCvmResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal get biz cvm response: %w", err)
	}
	if resp.Code != 0 {
		return nil, &APIError{Action: "get cvm", Code: resp.Code, Message: resp.Message}
	}
	return resp.Data, nil
}

// ListBizCvms 查询业务下主机列表（list_biz_cvm，按 cloud_id / 内网 IP 等条件反查）。
// 内网 IP 存储为 JSON 数组字段，使用 json_contains 过滤。
func (c *hcmClient) ListBizCvms(ctx context.Context, bkBizID int64, req *ListBizCvmsReq) ([]CVMInfo, error) {
	if req == nil || (len(req.CloudIDs) == 0 && req.IP == "") {
		return nil, fmt.Errorf("at least one of cloud_ids or ip is required to list biz cvms")
	}

	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cvms/list", c.config.APIURL, bkBizID)

	rules := make([]filterRule, 0, 3)
	if len(req.CloudIDs) > 0 {
		rules = append(rules, filterRule{Field: "cloud_id", Op: "in", Value: req.CloudIDs})
	}
	if req.IP != "" {
		rules = append(rules, filterRule{Field: "private_ipv4_addresses", Op: "json_contains", Value: req.IP})
	}
	if req.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: req.AccountID})
	}

	c.logger.Info("listing biz cvms",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("cloud_ids", req.CloudIDs),
		zap.String("ip", req.IP),
	)

	details, err := c.doListRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list biz cvms: %w", err)
	}

	var cvms []CVMInfo
	if err := json.Unmarshal(details, &cvms); err != nil {
		return nil, fmt.Errorf("failed to unmarshal biz cvms: %w", err)
	}
	return cvms, nil
}

// supportedVendors 是 bk-hcm 支持的云厂商枚举，用于校验 vendor 参数，
// 防止用户可控的 vendor 被拼入请求 path 造成路径穿越/SSRF。
var supportedVendors = map[string]struct{}{
	"tcloud": {},
	// tcloud-ziyan 为腾讯自研云，是部署配置中的默认 vendor
	"tcloud-ziyan": {},
	"aws":          {},
	"azure":        {},
	"gcp":          {},
	"huawei":       {},
}

// ListRegions 查询云区域列表（vendor 为空则使用配置默认 vendor）
func (c *hcmClient) ListRegions(ctx context.Context, vendor string) ([]RegionInfo, error) {
	if vendor == "" {
		vendor = c.config.Vendor
	}
	if _, ok := supportedVendors[vendor]; !ok {
		return nil, fmt.Errorf("unsupported cloud vendor: %q", vendor)
	}
	reqURL := fmt.Sprintf("%s/api/v1/cloud/vendors/%s/regions/list",
		c.config.APIURL, vendor)

	c.logger.Debug("listing regions", zap.String("vendor", vendor))

	details, err := c.doListRequest(ctx, reqURL, buildFilter(nil))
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

// ListAccounts 按业务查询云账号列表
// URL: GET /api/v1/cloud/accounts/bizs/{bk_biz_id}?account_type=resource
func (c *hcmClient) ListAccounts(ctx context.Context, req *ListAccountsReq) ([]AccountInfo, error) {
	if req == nil {
		return nil, fmt.Errorf("list accounts: request is required")
	}

	reqURL := fmt.Sprintf("%s/api/v1/cloud/accounts/bizs/%d", c.config.APIURL, req.BkBizID)
	if req.AccountType != "" {
		query := url.Values{}
		query.Set("account_type", req.AccountType)
		reqURL = fmt.Sprintf("%s?%s", reqURL, query.Encode())
	}

	c.logger.Debug("listing accounts",
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("account_type", req.AccountType),
	)

	respBody, err := c.doRequest(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list accounts: %w", err)
	}

	var resp ListAccountsResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal accounts response: %w", err)
	}

	if !resp.Result {
		return nil, fmt.Errorf("bk-hcm list accounts failed (code=%d): %s", resp.Code, resp.Message)
	}

	return resp.Data, nil
}

// CreateCOSBucket 创建 COS Bucket（异步，返回 cloud_name）
//
// 路径规则（R-001）：显式非空且 account_id ≠ 配置默认账号 → 无业务路径；
// 空或等于默认 → 业务路径。空 account_id 在判定后回填 c.config.AccountID。
// 创建成功后 account_id 锁定复用平台 create_committed（UpdateInstance/SaveCanvas 拒绝改 InputConfig）。
func (c *hcmClient) CreateCOSBucket(ctx context.Context, req *CreateCOSBucketReq) (string, error) {
	originalAccountID := req.AccountID
	noBiz := c.useCOSNoBizPath(originalAccountID)
	if !noBiz && req.AccountID == "" {
		req.AccountID = c.config.AccountID
	}

	url := c.resolveCOSBucketURL(req.BkBizID, "create", originalAccountID)

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal COS create request: %w", err)
	}

	c.logger.Info("creating COS bucket",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("account_id", req.AccountID),
		zap.Bool("no_biz_path", noBiz),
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
	originalAccountID := req.AccountID
	noBiz := c.useCOSNoBizPath(originalAccountID)
	if !noBiz && req.AccountID == "" {
		req.AccountID = c.config.AccountID
	}

	url := c.resolveCOSBucketURL(req.BkBizID, "list", originalAccountID)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal COS list request: %w", err)
	}

	c.logger.Debug("listing COS buckets",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
		zap.Bool("no_biz_path", noBiz),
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
	originalAccountID := req.AccountID
	noBiz := c.useCOSNoBizPath(originalAccountID)
	if !noBiz && req.AccountID == "" {
		req.AccountID = c.config.AccountID
	}

	url := c.resolveCOSBucketURL(req.BkBizID, "delete", originalAccountID)

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal COS delete request: %w", err)
	}

	c.logger.Info("deleting COS bucket",
		zap.String("url", url),
		zap.Int64("bk_biz_id", req.BkBizID),
		zap.String("region", req.Region),
		zap.String("cloud_name", req.CloudName),
		zap.Bool("no_biz_path", noBiz),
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

// CreateTargetGroup 创建目标组。
func (c *hcmClient) CreateTargetGroup(ctx context.Context, bkBizID int64, req *CreateTargetGroupReq) ([]string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/create", c.config.APIURL, bkBizID)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal target group create request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create target group: %w", err)
	}

	var resp CreateTargetGroupResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal target group create response: %w", err)
	}
	if resp.Code != 0 {
		return nil, &APIError{Action: "target group create", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil || len(resp.Data.IDs) == 0 {
		return nil, fmt.Errorf("bk-hcm target group create returned empty ids")
	}
	return resp.Data.IDs, nil
}

// UpdateTargetGroup 更新目标组基础信息。
func (c *hcmClient) UpdateTargetGroup(
	ctx context.Context,
	bkBizID int64,
	targetGroupID string,
	req *UpdateTargetGroupReq,
) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/%s", c.config.APIURL, bkBizID, targetGroupID)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal target group update request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to update target group: %w", err)
	}

	var resp BatchDeleteTargetGroupResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal target group update response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "target group update", Code: resp.Code, Message: resp.Message}
	}
	return nil
}

// GetTargetGroup 查询目标组详情。
func (c *hcmClient) GetTargetGroup(
	ctx context.Context,
	bkBizID int64,
	targetGroupID string,
) (*TargetGroupDetail, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/%s", c.config.APIURL, bkBizID, targetGroupID)

	respBody, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get target group: %w", err)
	}

	var resp GetTargetGroupResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal target group get response: %w", err)
	}
	if resp.Code != 0 {
		return nil, &APIError{Action: "target group get", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return nil, fmt.Errorf("bk-hcm target group get returned empty data")
	}
	return resp.Data, nil
}

// ListBizTargetGroups 查询业务下目标组列表。
func (c *hcmClient) ListBizTargetGroups(ctx context.Context, bkBizID int64, lbID string) ([]TargetGroupInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/list", c.config.APIURL, bkBizID)

	var rules []filterRule
	if c.config.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: c.config.AccountID})
	}
	if lbID != "" {
		rules = append(rules, filterRule{Field: "lb_id", Op: "eq", Value: lbID})
	}

	details, err := c.doListAllRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list target groups: %w", err)
	}

	var targetGroups []TargetGroupInfo
	if err := json.Unmarshal(details, &targetGroups); err != nil {
		return nil, fmt.Errorf("failed to unmarshal target groups: %w", err)
	}
	return targetGroups, nil
}

// BatchDeleteTargetGroup 批量删除目标组。
func (c *hcmClient) BatchDeleteTargetGroup(ctx context.Context, bkBizID int64, targetGroupIDs []string) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/batch", c.config.APIURL, bkBizID)
	body, err := json.Marshal(&BatchDeleteTargetGroupReq{IDs: targetGroupIDs})
	if err != nil {
		return fmt.Errorf("failed to marshal target group delete request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to delete target groups: %w", err)
	}

	var resp BatchDeleteTargetGroupResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal target group delete response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "target group delete", Code: resp.Code, Message: resp.Message}
	}
	return nil
}

// BatchCreateTargetGroupRS 批量创建目标组 RS。
func (c *hcmClient) BatchCreateTargetGroupRS(
	ctx context.Context,
	bkBizID int64,
	req *BatchCreateTargetGroupRSReq,
) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/targets/create", c.config.APIURL, bkBizID)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal target group rs create request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create target group rs: %w", err)
	}

	var resp BatchCreateRSResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal target group rs create response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "target group rs create", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return "", nil
	}
	if resp.Data.TaskManagementID != "" {
		return resp.Data.TaskManagementID, nil
	}
	return resp.Data.FlowID, nil
}

// UpdateTargetGroupHealthCheck 更新目标组健康检查。
func (c *hcmClient) UpdateTargetGroupHealthCheck(
	ctx context.Context,
	bkBizID int64,
	targetGroupID string,
	healthCheck map[string]any,
) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/%s/health_check", c.config.APIURL, bkBizID, targetGroupID)
	body, err := json.Marshal(map[string]any{"health_check": healthCheck})
	if err != nil {
		return fmt.Errorf("failed to marshal target group health check request: %w", err)
	}
	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to update target group health check: %w", err)
	}
	var resp BatchDeleteRuleResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal target group health check response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "target group health check update", Code: resp.Code, Message: resp.Message}
	}
	return nil
}

// ListTaskManagementStates 批量查询任务管理单状态。
// 使用 task_managements/list：网关的 task_managements/state/list 未向业务应用开放。
func (c *hcmClient) ListTaskManagementStates(
	ctx context.Context,
	bkBizID int64,
	ids []string,
) ([]TaskManagementState, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/task_managements/list", c.config.APIURL, bkBizID)
	details, err := c.doListRequest(ctx, url, buildFilter([]filterRule{{Field: "id", Op: "in", Value: ids}}))
	if err != nil {
		return nil, fmt.Errorf("failed to list task management states: %w", err)
	}
	var states []TaskManagementState
	if err := json.Unmarshal(details, &states); err != nil {
		return nil, fmt.Errorf("failed to unmarshal task management states: %w", err)
	}
	return states, nil
}

// BatchDeleteRS 批量删除目标组 RS（业务路径要求真实用户认证，走 system 路径）。
func (c *hcmClient) BatchDeleteRS(ctx context.Context, bkBizID int64, targetIDs []string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/system/bizs/%d/target_groups/targets/batch", c.config.APIURL, bkBizID)
	body, err := json.Marshal(&BatchDeleteRSReq{
		AccountID: c.config.AccountID,
		TargetIDs: targetIDs,
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal target group rs delete request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to delete target group rs: %w", err)
	}

	var resp BatchDeleteRSResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal target group rs delete response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "target group rs delete", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return "", nil
	}
	return resp.Data.TaskManagementID, nil
}

// UpdateTargetGroupRSPort 批量更新目标组 RS 端口。
func (c *hcmClient) UpdateTargetGroupRSPort(
	ctx context.Context,
	bkBizID int64,
	targetGroupID string,
	req *UpdateRSPortReq,
) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/target_groups/%s/targets/port", c.config.APIURL, bkBizID, targetGroupID)
	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal target group rs port update request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to update target group rs port: %w", err)
	}

	var resp UpdateRSPortResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal target group rs port update response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "target group rs port update", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return "", nil
	}
	return resp.Data.FlowID, nil
}

// UpdateTargetGroupRSWeight 批量更新目标组 RS 权重。
func (c *hcmClient) UpdateTargetGroupRSWeight(
	ctx context.Context,
	bkBizID int64,
	req *UpdateRSWeightReq,
) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/targets/weight", c.config.APIURL, bkBizID)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal target group rs weight update request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to update target group rs weight: %w", err)
	}

	var resp UpdateRSWeightResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal target group rs weight update response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "target group rs weight update", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return "", nil
	}
	return resp.Data.TaskManagementID, nil
}

// CreateBizListener 创建监听器。
func (c *hcmClient) CreateBizListener(
	ctx context.Context,
	bkBizID int64,
	lbID string,
	req *CreateListenerReq,
) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/system/bizs/%d/load_balancers/%s/listeners/create", c.config.APIURL, bkBizID, lbID)
	req.AccountID = c.config.AccountID
	req.LBID = lbID
	c.logger.Info("hcm create listener request",
		zap.Any("debug", buildCreateListenerLogFields(bkBizID, lbID, req)),
	)

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("failed to marshal listener create request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create listener: %w", err)
	}

	var resp CreateListenerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal listener create response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "listener create", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil || len(resp.Data.IDs) == 0 || resp.Data.IDs[0] == "" {
		return "", fmt.Errorf("bk-hcm listener create returned empty ids")
	}
	return resp.Data.IDs[0], nil
}

func buildCreateListenerLogFields(bkBizID int64, lbID string, req *CreateListenerReq) createListenerLogFields {
	if req == nil {
		return createListenerLogFields{
			BkBizID: bkBizID,
			LBID:    lbID,
		}
	}
	return createListenerLogFields{
		BkBizID:        bkBizID,
		LBID:           lbID,
		Name:           req.Name,
		Protocol:       req.Protocol,
		Port:           req.Port,
		EndPort:        req.EndPort,
		Scheduler:      req.Scheduler,
		SessionType:    req.SessionType,
		SessionExpire:  req.SessionExpire,
		TargetGroupID:  req.TargetGroupID,
		Domain:         req.Domain,
		URL:            req.URL,
		SniSwitch:      req.SniSwitch,
		HasCertificate: req.Certificate != nil,
	}
}

// UpdateBizListener 更新监听器。
func (c *hcmClient) UpdateBizListener(
	ctx context.Context,
	bkBizID int64,
	listenerID string,
	req *UpdateListenerReq,
) error {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/listeners/%s", c.config.APIURL, bkBizID, listenerID)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal listener update request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to update listener: %w", err)
	}

	var resp BatchDeleteListenerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal listener update response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "listener update", Code: resp.Code, Message: resp.Message}
	}
	return nil
}

// GetBizListener 查询监听器详情。
func (c *hcmClient) GetBizListener(ctx context.Context, bkBizID int64, listenerID string) (*ListenerDetail, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/listeners/%s", c.config.APIURL, bkBizID, listenerID)

	respBody, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get listener: %w", err)
	}

	var resp GetListenerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal listener get response: %w", err)
	}
	if resp.Code != 0 {
		return nil, &APIError{Action: "listener get", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return nil, fmt.Errorf("bk-hcm listener get returned empty data")
	}
	return resp.Data, nil
}

// ListBizListeners 查询指定负载均衡下监听器列表。
func (c *hcmClient) ListBizListeners(ctx context.Context, bkBizID int64, lbID string) ([]ListenerInfo, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/bizs/%d/load_balancers/%s/listeners/list", c.config.APIURL, bkBizID, lbID)

	var rules []filterRule
	if c.config.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: c.config.AccountID})
	}

	details, err := c.doListAllRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list listeners: %w", err)
	}

	var listeners []ListenerInfo
	if err := json.Unmarshal(details, &listeners); err != nil {
		return nil, fmt.Errorf("failed to unmarshal listeners: %w", err)
	}
	return listeners, nil
}

// BatchDeleteListener 批量删除监听器。
func (c *hcmClient) BatchDeleteListener(ctx context.Context, bkBizID int64, listenerIDs []string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/cloud/system/bizs/%d/listeners/batch", c.config.APIURL, bkBizID)
	body, err := json.Marshal(&BatchDeleteListenerReq{
		AccountID: c.config.AccountID,
		IDs:       listenerIDs,
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal listener delete request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to delete listeners: %w", err)
	}

	var resp BatchDeleteListenerResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to unmarshal listener delete response: %w", err)
	}
	if resp.Code != 0 {
		return "", &APIError{Action: "listener delete", Code: resp.Code, Message: resp.Message}
	}
	if resp.Data == nil {
		return "", nil
	}
	return resp.Data.TaskManagementID, nil
}

// BatchCreateTCloudRules 创建腾讯云七层监听器规则。
// bk-hcm 规则创建接口每次只接受一条规则，且业务路径要求真实用户认证，因此走 system 路径逐条提交。
func (c *hcmClient) BatchCreateTCloudRules(
	ctx context.Context,
	bkBizID int64,
	listenerID string,
	req *BatchCreateRulesReq,
) (string, error) {
	url := fmt.Sprintf(
		"%s/api/v1/cloud/system/bizs/%d/vendors/%s/listeners/%s/rules/create",
		c.config.APIURL, bkBizID, c.config.Vendor, listenerID,
	)
	for _, rule := range req.Rules {
		body, err := json.Marshal(struct {
			AccountID string `json:"account_id"`
			CreateRuleItem
		}{AccountID: c.config.AccountID, CreateRuleItem: rule})
		if err != nil {
			return "", fmt.Errorf("failed to marshal listener rule create request: %w", err)
		}
		respBody, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return "", fmt.Errorf("failed to create listener rules: %w", err)
		}
		var resp BatchCreateRulesResp
		if err := json.Unmarshal(respBody, &resp); err != nil {
			return "", fmt.Errorf("failed to unmarshal listener rule create response: %w", err)
		}
		if resp.Code != 0 {
			return "", &APIError{Action: "listener rule create", Code: resp.Code, Message: resp.Message}
		}
	}
	return "", nil
}

// UpdateTCloudRule 更新腾讯云监听器规则。
func (c *hcmClient) UpdateTCloudRule(
	ctx context.Context,
	bkBizID int64,
	listenerID, ruleID string,
	req *UpdateRuleReq,
) error {
	url := fmt.Sprintf(
		"%s/api/v1/cloud/bizs/%d/vendors/%s/listeners/%s/rules/%s",
		c.config.APIURL, bkBizID, c.config.Vendor, listenerID, ruleID,
	)
	req.AccountID = c.config.AccountID

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal listener rule update request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to update listener rule: %w", err)
	}

	var resp BatchDeleteRuleResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal listener rule update response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "listener rule update", Code: resp.Code, Message: resp.Message}
	}
	return nil
}

// ListTCloudBizListenerRules 查询腾讯云监听器规则列表。
func (c *hcmClient) ListTCloudBizListenerRules(
	ctx context.Context,
	bkBizID int64,
	listenerID string,
) ([]ListenerRuleInfo, error) {
	url := fmt.Sprintf(
		"%s/api/v1/cloud/bizs/%d/vendors/%s/listeners/%s/rules/list",
		c.config.APIURL, bkBizID, c.config.Vendor, listenerID,
	)

	var rules []filterRule
	if c.config.AccountID != "" {
		rules = append(rules, filterRule{Field: "account_id", Op: "eq", Value: c.config.AccountID})
	}

	details, err := c.doListAllRequest(ctx, url, buildFilter(rules))
	if err != nil {
		return nil, fmt.Errorf("failed to list listener rules: %w", err)
	}

	var listenerRules []ListenerRuleInfo
	if err := json.Unmarshal(details, &listenerRules); err != nil {
		return nil, fmt.Errorf("failed to unmarshal listener rules: %w", err)
	}
	return listenerRules, nil
}

// BatchDeleteTCloudURLRule 批量删除腾讯云监听器规则。
func (c *hcmClient) BatchDeleteTCloudURLRule(
	ctx context.Context,
	bkBizID int64,
	listenerID string,
	ruleIDs []string,
) error {
	url := fmt.Sprintf(
		"%s/api/v1/cloud/bizs/%d/vendors/%s/listeners/%s/rules/batch",
		c.config.APIURL, bkBizID, c.config.Vendor, listenerID,
	)
	body, err := json.Marshal(&BatchDeleteRuleReq{IDs: ruleIDs})
	if err != nil {
		return fmt.Errorf("failed to marshal listener rule delete request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to delete listener rules: %w", err)
	}

	var resp BatchDeleteRuleResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal listener rule delete response: %w", err)
	}
	if resp.Code != 0 {
		return &APIError{Action: "listener rule delete", Code: resp.Code, Message: resp.Message}
	}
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
		return nil, &APIError{Action: "CVM apply", Code: resp.Code, Message: resp.Message}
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
		return nil, &APIError{Action: "CVM apply order list", Code: resp.Code, Message: resp.Message}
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
		return nil, &APIError{Action: "CVM recycle", Code: resp.Code, Message: resp.Message}
	}

	if resp.Data == nil || resp.Data.OrderID == 0 {
		return nil, fmt.Errorf("bk-hcm CVM recycle returned empty order_id")
	}

	c.logger.Info("CVM recycle order created",
		zap.Int("recycle_order_id", resp.Data.OrderID),
	)

	return &resp, nil
}
