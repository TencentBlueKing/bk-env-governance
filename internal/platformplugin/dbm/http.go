package dbm

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/samber/lo"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	defaultHTTPClientTimeout = 30 * time.Second
	// allClustersLimit 为 filter_clusters 的全量查询标记，DBM 侧以 -1 表示不分页。
	allClustersLimit = "-1"
	queryBkBizID     = "bk_biz_id"
	queryClusterType = "cluster_type"
)

// HTTPClient 是 DBM HTTP 客户端实现，各资源类型的建单能力分散在同包的 mysql/redis/kafka/es 文件中。
type HTTPClient struct {
	apiURL      string
	appCode     string
	appSecret   string
	bkUsername  string
	client      *resty.Client
	mu          sync.RWMutex
	createByKey map[string]string
	createMeta  map[string]ticketLookupMeta
	deleteByKey map[string]string
	deleteMeta  map[string]string
	clusterMeta map[string]clusterLookupMeta
}

var _ DBMClient = (*HTTPClient)(nil)

type ticketLookupMeta struct {
	bkBizID           int
	clusterType       ClusterType
	destroyTicketType TicketType
	idempotencyKey    string
}

type clusterLookupMeta struct {
	bkBizID           int
	clusterType       ClusterType
	destroyTicketType TicketType
}

// dbmEnvelope DBM 网关统一响应外层结构，业务负载由 T 特化。
type dbmEnvelope[T any] struct {
	Code    int    `json:"code"`
	Result  bool   `json:"result"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

// errorResponse 网关在非 2xx 状态下返回的错误体。
type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		System  string `json:"system"`
	} `json:"error"`
}

type ticketIDData struct {
	ID int `json:"id"`
}

type ticketDetailData struct {
	ID            int    `json:"id"`
	Status        string `json:"status"`
	StatusDisplay string `json:"status_display"`
}

// callDBM 执行一次 DBM 网关调用，统一处理传输错误、网关错误体与 code/result 业务错误。
// action 用于拼装可定位问题的错误信息。
func callDBM[T any](
	ctx context.Context,
	c *HTTPClient,
	req *resty.Request,
	method string,
	path string,
	action string,
) (T, error) {
	var body dbmEnvelope[T]
	var apiErr errorResponse

	resp, err := req.
		SetContext(httplog.WithAction(ctx, action)).
		SetResult(&body).
		SetError(&apiErr).
		Execute(method, path)
	if err != nil {
		return body.Data, fmt.Errorf("execute %s request: %w", action, err)
	}
	if !resp.IsSuccess() {
		if apiErr.Error.Code != "" {
			return body.Data, fmt.Errorf("dbm %s failed: [%s] %s", action, apiErr.Error.Code, apiErr.Error.Message)
		}
		return body.Data, fmt.Errorf("dbm %s failed: status=%d body=%s", action, resp.StatusCode(), resp.String())
	}
	if body.Code != 0 || !body.Result {
		if body.Message != "" {
			return body.Data, fmt.Errorf("dbm %s failed: %s", action, body.Message)
		}
		return body.Data, fmt.Errorf("dbm %s failed: code=%d", action, body.Code)
	}
	return body.Data, nil
}

// NewHTTPClientWithAppAuth 创建使用网关应用鉴权的 DBM HTTP 客户端。
// 可选传入 timeout，未指定时默认 30s。
func NewHTTPClientWithAppAuth(apiURL, appCode, appSecret, bkUsername string, timeout ...time.Duration) *HTTPClient {
	clientTimeout := defaultHTTPClientTimeout
	if len(timeout) > 0 && timeout[0] > 0 {
		clientTimeout = timeout[0]
	}

	baseURL := strings.TrimRight(apiURL, "/")

	return &HTTPClient{
		apiURL:     baseURL,
		appCode:    appCode,
		appSecret:  appSecret,
		bkUsername: bkUsername,
		client: resty.New().
			SetBaseURL(baseURL).
			SetTimeout(clientTimeout).
			SetHeader("Content-Type", "application/json"),
		createByKey: make(map[string]string),
		createMeta:  make(map[string]ticketLookupMeta),
		deleteByKey: make(map[string]string),
		deleteMeta:  make(map[string]string),
		clusterMeta: make(map[string]clusterLookupMeta),
	}
}

// WithLogger 注入结构化日志，使 DBM 的请求 URL、请求体与响应体进入日志。
func (c *HTTPClient) WithLogger(logger *zap.Logger) *HTTPClient {
	if c == nil {
		return nil
	}
	httplog.WrapHTTPClient(c.client.GetClient(), "dbm", logger)
	return c
}

// requireAuth 校验调用 DBM 所需的网关地址与应用鉴权配置。
func (c *HTTPClient) requireAuth() error {
	if c.apiURL == "" {
		return fmt.Errorf("dbm api_url is required")
	}
	if c.appCode == "" || c.appSecret == "" {
		return fmt.Errorf("dbm auth is required")
	}
	return nil
}

// authedRequest 构造已带网关鉴权头的请求。username 非空时覆盖默认操作人，用于标记工单实际提交者。
func (c *HTTPClient) authedRequest(username string) *resty.Request {
	authPayload := map[string]string{
		"bk_app_code":   c.appCode,
		"bk_app_secret": c.appSecret,
		"bk_username":   lo.CoalesceOrEmpty(username, c.bkUsername),
	}
	raw, _ := json.Marshal(authPayload)
	return c.client.R().SetHeader("X-Bkapi-Authorization", string(raw))
}

// submitTicket 提交任意 DBM 工单并返回工单 ID，action 用于拼装可定位问题的错误信息。
func (c *HTTPClient) submitTicket(
	ctx context.Context,
	payload any,
	creator string,
	action string,
) (string, error) {
	data, err := callDBM[ticketIDData](
		ctx, c, c.authedRequest(creator).SetBody(payload), resty.MethodPost, "/tickets/", action+" ticket",
	)
	if err != nil {
		return "", err
	}
	if data.ID == 0 {
		return "", fmt.Errorf("dbm %s ticket response missing id", action)
	}
	return strconv.Itoa(data.ID), nil
}

// submitClusterTicket 提交针对既有集群的生命周期工单（销毁/禁用）。
// bk_biz_id 与集群类型无法从 clusterID 反查，只能取自建单或查询集群时缓存的 meta。
func (c *HTTPClient) submitClusterTicket(
	ctx context.Context,
	creator string,
	meta clusterLookupMeta,
	ticketType TicketType,
	details map[string]any,
	action string,
) (string, error) {
	payload := map[string]any{
		"bk_biz_id":   meta.bkBizID,
		"ticket_type": ticketType,
		"details":     details,
	}
	return c.submitTicket(ctx, payload, creator, action)
}

// clusterIDDetails 组装以 cluster_id 标量寻址集群的工单 details，Redis/Kafka/ES 单据使用该形态。
func clusterIDDetails(clusterID string) map[string]any {
	return map[string]any{
		"cluster_id": mustAtoi(clusterID),
		"force":      false,
	}
}

// clusterIDsDetails 组装以 cluster_ids 数组寻址集群的工单 details，MySQL 单据使用该形态。
func clusterIDsDetails(clusterID string) map[string]any {
	return map[string]any{
		"cluster_ids": []int{mustAtoi(clusterID)},
		"force":       false,
	}
}

// GetCreateTicketIDByIdempotencyKey 返回指定幂等键缓存的建单 ticket ID。
func (c *HTTPClient) GetCreateTicketIDByIdempotencyKey(_ context.Context, idempotencyKey string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	ticketID, ok := c.createByKey[idempotencyKey]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrTicketNotFound, idempotencyKey)
	}
	return ticketID, nil
}

// GetDeleteTicketIDByClusterID 返回指定集群缓存的删单 ticket ID。
func (c *HTTPClient) GetDeleteTicketIDByClusterID(_ context.Context, clusterID string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	ticketID, ok := c.deleteByKey[clusterID]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrTicketNotFound, clusterID)
	}
	return ticketID, nil
}

// GetTicketStatus 查询 DBM 工单状态。
func (c *HTTPClient) GetTicketStatus(ctx context.Context, ticketID string) (*TicketStatus, error) {
	if strings.TrimSpace(ticketID) == "" {
		return nil, fmt.Errorf("ticket id is required")
	}
	if err := c.requireAuth(); err != nil {
		return nil, err
	}

	data, err := callDBM[ticketDetailData](
		ctx,
		c,
		c.authedRequest("").SetQueryParam("is_reviewed", "0"),
		resty.MethodGet,
		fmt.Sprintf("/tickets/%s/", ticketID),
		"retrieve ticket",
	)
	if err != nil {
		return nil, err
	}

	ticketStatus := &TicketStatus{
		TicketID: strconv.Itoa(data.ID),
		Status:   mapTicketStatus(data.Status),
		Message:  lo.CoalesceOrEmpty(data.StatusDisplay, data.Status),
	}

	c.updateTicketCaches(ticketStatus)

	return ticketStatus, nil
}

func mapTicketStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SUCCEEDED":
		return TicketStatusSucceeded
	case "FAILED":
		return TicketStatusFailed
	case "REVOKED", "TERMINATED":
		return TicketStatusTerminated
	default:
		return TicketStatusRunning
	}
}

// cacheCreateTicket 记录建单结果：幂等键用于重复请求收敛，
// meta 中的集群类型与销毁单据类型供后续删除/禁用工单还原上下文。
func (c *HTTPClient) cacheCreateTicket(ticketID string, meta ticketLookupMeta) {
	if strings.TrimSpace(ticketID) == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.createMeta[ticketID] = meta
	if meta.idempotencyKey != "" {
		c.createByKey[meta.idempotencyKey] = ticketID
	}
}

// cacheDeleteTicket 记录删单结果，供按集群 ID 查询在途删除工单。
func (c *HTTPClient) cacheDeleteTicket(clusterID string, ticketID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.deleteByKey[clusterID] = ticketID
	c.deleteMeta[ticketID] = clusterID
}

func (c *HTTPClient) updateTicketCaches(status *TicketStatus) {
	if status == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	isTerminal := status.Status == TicketStatusFailed || status.Status == TicketStatusTerminated

	if meta, ok := c.createMeta[status.TicketID]; ok {
		if isTerminal && meta.idempotencyKey != "" {
			delete(c.createByKey, meta.idempotencyKey)
		}
		if isTerminal {
			delete(c.createMeta, status.TicketID)
		}
	}

	if clusterID, ok := c.deleteMeta[status.TicketID]; ok {
		if status.Status == TicketStatusSucceeded || isTerminal {
			delete(c.deleteMeta, status.TicketID)
			delete(c.deleteByKey, clusterID)
		}
	}
}

type filterClustersItem struct {
	ID                int                `json:"id"`
	Status            string             `json:"status"`
	Phase             string             `json:"phase"`
	ClusterName       string             `json:"cluster_name"`
	DBModuleID        int                `json:"db_module_id"`
	ClusterAccessPort int                `json:"cluster_access_port"`
	MasterDomain      string             `json:"master_domain"`
	SlaveDomain       string             `json:"slave_domain"`
	BkBizID           int                `json:"bk_biz_id"`
	MajorVersion      string             `json:"major_version"`
	CreateAt          string             `json:"create_at"`
	ClusterType       ClusterType        `json:"cluster_type"`
	ClusterEntry      []clusterEntryItem `json:"cluster_entry"`
}

type clusterEntryItem struct {
	Entry string `json:"entry"`
	Role  string `json:"role"`
}

func (c *HTTPClient) callFilterClusters(
	ctx context.Context,
	query map[string]string,
) ([]filterClustersItem, error) {
	if err := c.requireAuth(); err != nil {
		return nil, err
	}

	return callDBM[[]filterClustersItem](
		ctx,
		c,
		c.authedRequest("").SetQueryParams(query),
		resty.MethodGet,
		"/dbbase/filter_clusters/",
		"filter clusters",
	)
}

func (c *HTTPClient) cacheAndReturnClusterInfo(item filterClustersItem) *ClusterInfo {
	clusterID := strconv.Itoa(item.ID)
	c.cacheClusterLookupMeta(clusterID, clusterLookupMeta{
		bkBizID:           item.BkBizID,
		clusterType:       item.ClusterType,
		destroyTicketType: destroyTicketTypeFromClusterType(item.ClusterType),
	})
	domain := lo.CoalesceOrEmpty(
		item.MasterDomain,
		findClusterEntry(item.ClusterEntry, "master_entry"),
		item.SlaveDomain,
	)
	return &ClusterInfo{
		ClusterID:   clusterID,
		Domain:      domain,
		Port:        int32(item.ClusterAccessPort),
		Version:     item.MajorVersion,
		Status:      lo.CoalesceOrEmpty(item.Status, item.Phase),
		BkBizID:     item.BkBizID,
		CreateTime:  item.CreateAt,
		ClusterType: item.ClusterType,
	}
}

// GetClusterInfo 查询指定集群的详情。
func (c *HTTPClient) GetClusterInfo(ctx context.Context, clusterID string) (*ClusterInfo, error) {
	if strings.TrimSpace(clusterID) == "" {
		return nil, fmt.Errorf("cluster id is required")
	}

	items, err := c.callFilterClusters(ctx, map[string]string{
		"cluster_ids": clusterID,
		"limit":       "200",
		"offset":      "0",
	})
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		if strconv.Itoa(item.ID) != clusterID {
			continue
		}
		return c.cacheAndReturnClusterInfo(item), nil
	}

	return nil, fmt.Errorf("%w: %s", ErrClusterNotFound, clusterID)
}

// FindClusterByName 按业务、名称和集群类型查询集群。
func (c *HTTPClient) FindClusterByName(
	ctx context.Context,
	bkBizID int,
	name string,
	clusterType ClusterType,
) (*ClusterInfo, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("cluster name is required")
	}
	if bkBizID == 0 {
		return nil, fmt.Errorf("bk_biz_id is required")
	}
	if strings.TrimSpace(string(clusterType)) == "" {
		return nil, fmt.Errorf("cluster_type is required")
	}

	// 刻意不下发 name 过滤：DBM 侧 name 是对 cluster_name / cluster_alias 的模糊匹配，
	// 与此处的精确查找语义不一致，一律取全量后在本地精确比对。
	// limit 取 -1 表示不分页：业务下同类型集群数量可能远超单页容量，
	// 写死分页会让新建集群落在首页之外，导致轮询永远查不到集群。
	items, err := c.callFilterClusters(ctx, map[string]string{
		queryBkBizID:     strconv.Itoa(bkBizID),
		queryClusterType: string(clusterType),
		"limit":          allClustersLimit,
		"offset":         "0",
	})
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		if item.ClusterName == name {
			return c.cacheAndReturnClusterInfo(item), nil
		}
	}

	return nil, fmt.Errorf("%w: bk_biz_id=%d cluster_name=%s", ErrClusterNotFound, bkBizID, name)
}

func findClusterEntry(entries []clusterEntryItem, role string) string {
	for _, entry := range entries {
		if entry.Role == role && strings.TrimSpace(entry.Entry) != "" {
			return entry.Entry
		}
	}
	return ""
}

func (c *HTTPClient) getClusterLookupMeta(clusterID string) (clusterLookupMeta, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	meta, ok := c.clusterMeta[clusterID]
	return meta, ok
}

func (c *HTTPClient) cacheClusterLookupMeta(clusterID string, meta clusterLookupMeta) {
	if strings.TrimSpace(clusterID) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clusterMeta[clusterID] = meta
}

// clusterTicketMeta 校验入参与鉴权配置，并取出集群缓存的查询元数据。
// 集群未被本进程建单或查询过时返回 ErrClusterNotFound，调用方据此走重新查询集群的补偿路径。
func (c *HTTPClient) clusterTicketMeta(clusterID string) (clusterLookupMeta, error) {
	if strings.TrimSpace(clusterID) == "" {
		return clusterLookupMeta{}, fmt.Errorf("cluster id is required")
	}
	if err := c.requireAuth(); err != nil {
		return clusterLookupMeta{}, err
	}
	meta, ok := c.getClusterLookupMeta(clusterID)
	if !ok {
		return clusterLookupMeta{}, fmt.Errorf(
			"%w: missing cached lookup metadata for cluster %s", ErrClusterNotFound, clusterID,
		)
	}
	return meta, nil
}

func destroyTicketTypeFromClusterType(clusterType ClusterType) TicketType {
	switch clusterType.canonical() {
	case ClusterTypeTenDBHA:
		return TicketTypeMySQLHADestroy
	case ClusterTypeTenDBSingle, "":
		return TicketTypeMySQLSingleDestroy
	case ClusterTypeTwemproxyRedisInstance, ClusterTypeTwemproxyTendisSSDInstance,
		ClusterTypePredixyRedisCluster, ClusterTypePredixyTendisplusCluster:
		return TicketTypeRedisDestroy
	case ClusterTypeRedisInstance:
		return TicketTypeRedisInstanceDestroy
	case ClusterTypeKafka:
		return TicketTypeKafkaDestroy
	case ClusterTypeES:
		return TicketTypeESDestroy
	default:
		return ""
	}
}

func disableTicketTypeFromClusterType(clusterType ClusterType) TicketType {
	switch clusterType.canonical() {
	case ClusterTypeTenDBHA:
		return TicketTypeMySQLHADisable
	case ClusterTypeTenDBSingle, "":
		return TicketTypeMySQLSingleDisable
	case ClusterTypeTwemproxyRedisInstance, ClusterTypeTwemproxyTendisSSDInstance,
		ClusterTypePredixyRedisCluster, ClusterTypePredixyTendisplusCluster:
		return TicketTypeRedisProxyClose
	case ClusterTypeRedisInstance:
		return TicketTypeRedisClose
	case ClusterTypeKafka:
		return TicketTypeKafkaDisable
	case ClusterTypeES:
		return TicketTypeESDisable
	default:
		return ""
	}
}

func mustAtoi(value string) int {
	number, err := strconv.Atoi(value)
	if err == nil {
		return number
	}
	return 0
}
