package dbm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrMySQLClusterAmbiguous 表示按集群名与 DB 模块命中了多个 MySQL 集群，禁止取第一条。
var ErrMySQLClusterAmbiguous = errors.New("dbm: multiple mysql clusters match")

// DBM MySQL 单据类型。
const (
	// TicketTypeMySQLSingleApply MySQL 单节点部署单据。
	TicketTypeMySQLSingleApply TicketType = "MYSQL_SINGLE_APPLY"
	// TicketTypeMySQLHAApply MySQL 高可用部署单据。
	TicketTypeMySQLHAApply TicketType = "MYSQL_HA_APPLY"
	// TicketTypeMySQLSingleDestroy MySQL 单节点删除单据。
	TicketTypeMySQLSingleDestroy TicketType = "MYSQL_SINGLE_DESTROY"
	// TicketTypeMySQLHADestroy MySQL 高可用删除单据。
	TicketTypeMySQLHADestroy TicketType = "MYSQL_HA_DESTROY"
	// TicketTypeMySQLSingleDisable MySQL 单节点禁用单据。
	TicketTypeMySQLSingleDisable TicketType = "MYSQL_SINGLE_DISABLE"
	// TicketTypeMySQLHADisable MySQL 高可用禁用单据。
	TicketTypeMySQLHADisable TicketType = "MYSQL_HA_DISABLE"
)

// DomainKey 域名关键字配置。
type DomainKey struct {
	Key string `json:"key"`
}

// CreateMySQLParams 创建 MySQL 的请求参数
type CreateMySQLParams struct {
	// BkBizID 蓝鲸业务 ID
	BkBizID int `json:"bk_biz_id"`
	// TicketType 建单类型
	TicketType TicketType `json:"ticket_type"`
	// BkCloudID 云区域 ID
	BkCloudID int `json:"bk_cloud_id"`
	// DBModuleID 数据库模块 ID
	DBModuleID int `json:"db_module_id,omitempty"`
	// CityCode 城市编码
	CityCode string `json:"city_code,omitempty"`
	// Spec 机器规格
	Spec string `json:"spec,omitempty"`
	// ClusterCount 集群数量
	ClusterCount int `json:"cluster_count,omitempty"`
	// InstNum 每组机器数量
	InstNum int `json:"inst_num,omitempty"`
	// IPSource 主机来源
	IPSource IPSource `json:"ip_source,omitempty"`
	// ResourceSpec 资源规格
	ResourceSpec map[string]any `json:"resource_spec,omitempty"`
	// Domains 域名关键字
	Domains []DomainKey `json:"domains,omitempty"`
	// StartMySQLPort MySQL 起始端口
	StartMySQLPort int `json:"start_mysql_port,omitempty"`
	// StartProxyPort Proxy 起始端口
	StartProxyPort int `json:"start_proxy_port,omitempty"`
	// DisasterToleranceLevel 容灾级别
	DisasterToleranceLevel string `json:"disaster_tolerance_level,omitempty"`
	// Remark 单据备注
	Remark string `json:"remark,omitempty"`
	// IgnoreDuplication 是否忽略重复校验
	IgnoreDuplication bool `json:"ignore_duplication,omitempty"`
	// RequestConfig 单据配置
	RequestConfig map[string]any `json:"config,omitempty"`
	// DBVersion MySQL 版本（用于输出展示，建单接口不直接下发）
	DBVersion string `json:"db_version,omitempty"`
	// Charset 字符集（用于输出展示，建单接口不直接下发）
	Charset string `json:"charset,omitempty"`
	// IdempotencyKey 幂等键，通常由上层 instance_id 派生或提供
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type createTicketRequest struct {
	BkBizID           int                 `json:"bk_biz_id"`
	TicketType        TicketType          `json:"ticket_type"`
	Details           createTicketDetails `json:"details"`
	Remark            string              `json:"remark,omitempty"`
	IgnoreDuplication bool                `json:"ignore_duplication"`
	Config            map[string]any      `json:"config,omitempty"`
}

type createTicketDetails struct {
	BkCloudID              int            `json:"bk_cloud_id"`
	CityCode               string         `json:"city_code,omitempty"`
	Spec                   string         `json:"spec,omitempty"`
	DBModuleID             int            `json:"db_module_id"`
	ClusterCount           int            `json:"cluster_count"`
	InstNum                int            `json:"inst_num,omitempty"`
	IPSource               IPSource       `json:"ip_source"`
	ResourceSpec           map[string]any `json:"resource_spec"`
	Domains                []DomainKey    `json:"domains"`
	StartMySQLPort         int            `json:"start_mysql_port,omitempty"`
	StartProxyPort         int            `json:"start_proxy_port,omitempty"`
	DisasterToleranceLevel string         `json:"disaster_tolerance_level,omitempty"`
}

// CreateMySQL 调用 DBM 建单接口创建 MySQL 部署单据。
func (c *HTTPClient) CreateMySQL(ctx context.Context, params *CreateMySQLParams, creator string) (string, error) {
	if err := validateCreateMySQLParams(params); err != nil {
		return "", err
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	payload := createTicketRequest{
		BkBizID:    params.BkBizID,
		TicketType: params.TicketType,
		Details: createTicketDetails{
			BkCloudID:              params.BkCloudID,
			CityCode:               params.CityCode,
			Spec:                   params.Spec,
			DBModuleID:             params.DBModuleID,
			ClusterCount:           params.ClusterCount,
			InstNum:                params.InstNum,
			IPSource:               params.IPSource,
			ResourceSpec:           params.ResourceSpec,
			Domains:                params.Domains,
			StartMySQLPort:         params.StartMySQLPort,
			StartProxyPort:         params.StartProxyPort,
			DisasterToleranceLevel: params.DisasterToleranceLevel,
		},
		Remark:            params.Remark,
		IgnoreDuplication: params.IgnoreDuplication,
		Config:            params.RequestConfig,
	}

	ticketID, err := c.submitTicket(ctx, payload, creator, "create mysql")
	if err != nil {
		return "", err
	}
	c.cacheCreateTicket(ticketID, ticketLookupMeta{
		bkBizID:           params.BkBizID,
		clusterType:       clusterTypeFromTicketType(params.TicketType),
		destroyTicketType: destroyTicketTypeFromTicketType(params.TicketType),
		idempotencyKey:    params.IdempotencyKey,
	})

	return ticketID, nil
}

// DeleteMySQL 提交 MySQL 集群删除工单。
func (c *HTTPClient) DeleteMySQL(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	if meta.destroyTicketType == "" {
		return "", fmt.Errorf("unsupported mysql cluster type for destroy: %s", meta.clusterType)
	}

	ticketID, err := c.submitClusterTicket(
		ctx, creator, meta, meta.destroyTicketType, clusterIDsDetails(clusterID), "destroy mysql",
	)
	if err != nil {
		return "", err
	}
	c.cacheDeleteTicket(clusterID, ticketID)

	return ticketID, nil
}

// DisableMySQL 提交禁用 MySQL 工单，返回工单 ID。
func (c *HTTPClient) DisableMySQL(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	disableTicketType := disableTicketTypeFromClusterType(meta.clusterType)
	if disableTicketType == "" {
		return "", fmt.Errorf("unsupported mysql cluster type for disable: %s", meta.clusterType)
	}

	return c.submitClusterTicket(
		ctx, creator, meta, disableTicketType, clusterIDsDetails(clusterID), "disable mysql",
	)
}

func validateCreateMySQLParams(params *CreateMySQLParams) error {
	if params == nil {
		return fmt.Errorf("create params are required")
	}
	if params.BkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if params.DBModuleID == 0 {
		return fmt.Errorf("db_module_id is required")
	}
	if params.ClusterCount < 1 {
		return fmt.Errorf("cluster_count must be greater than 0")
	}
	if params.IPSource == "" {
		return fmt.Errorf("ip_source is required")
	}
	if len(params.ResourceSpec) == 0 {
		return fmt.Errorf("resource_spec is required")
	}
	if len(params.Domains) == 0 {
		return fmt.Errorf("domains is required")
	}

	switch params.TicketType {
	case TicketTypeMySQLSingleApply:
		if _, ok := params.ResourceSpec["backend"]; !ok {
			return fmt.Errorf("resource_spec.backend is required for %s", params.TicketType)
		}
	case TicketTypeMySQLHAApply:
		if _, ok := params.ResourceSpec["backend_group"]; !ok {
			return fmt.Errorf("resource_spec.backend_group is required for %s", params.TicketType)
		}
		if _, ok := params.ResourceSpec["proxy"]; !ok {
			return fmt.Errorf("resource_spec.proxy is required for %s", params.TicketType)
		}
	default:
		return fmt.Errorf("unsupported ticket type: %s", params.TicketType)
	}
	return nil
}

func clusterTypeFromTicketType(ticketType TicketType) ClusterType {
	switch ticketType {
	case TicketTypeMySQLHAApply, TicketTypeMySQLHADestroy:
		return ClusterTypeTenDBHA
	case TicketTypeMySQLSingleApply, TicketTypeMySQLSingleDestroy:
		return ClusterTypeTenDBSingle
	default:
		return ""
	}
}

func destroyTicketTypeFromTicketType(ticketType TicketType) TicketType {
	switch ticketType {
	case TicketTypeMySQLHAApply:
		return TicketTypeMySQLHADestroy
	case TicketTypeMySQLSingleApply:
		return TicketTypeMySQLSingleDestroy
	default:
		return ""
	}
}

// ---------- 集群反查 ----------

// FindMySQLCluster 按业务、集群名与 DB 模块定位唯一 MySQL 集群。
//
// MySQL 不能像 ES / Kafka / Redis 那样只比对 cluster_name：那几类建单时直接提交
// details.cluster_name，DBM 原样存下，调用方传入的名字与 item.ClusterName 精确相等；
// 而 MySQL 建单提交的是 details.domains[].key（见本文件 createTicketDetails，压根没有
// cluster_name 字段），DBM 把 key 原样存为 cluster_name，再按 db_module_id 补上域名前缀
// 拼成 master_domain "{模块前缀}.{key}.{业务缩写}.db"。
//
// 于是同一环境下所有 MySQL 组件的 cluster_name 完全相同（实测 LOL 业务 next3 环境下
// 各组件的 cluster_name 都是 next3，next2 环境更是有 38 个集群同名），只按 cluster_name
// 匹配必然多命中并把组件绑到别的组件的集群上。
//
// db_module_id 是这批集群唯一互不相同的字段（分片环境一库一模块），且建单时本就由组件
// 配置下发，用它做判别键不需要改动用户侧配置契约。
func (c *HTTPClient) FindMySQLCluster(
	ctx context.Context,
	bkBizID int,
	clusterName string,
	clusterType ClusterType,
	dbModuleID int,
) (*ClusterInfo, error) {
	if strings.TrimSpace(clusterName) == "" {
		return nil, fmt.Errorf("cluster name is required")
	}
	if bkBizID == 0 {
		return nil, fmt.Errorf("bk_biz_id is required")
	}
	if strings.TrimSpace(string(clusterType)) == "" {
		return nil, fmt.Errorf("cluster_type is required")
	}
	// 不接受缺省：没有 db_module_id 就只剩同名集群可比，宁可报错也不能猜。
	if dbModuleID <= 0 {
		return nil, fmt.Errorf("db_module_id is required")
	}

	// 与 FindClusterByName 同样刻意不下发 name 过滤（DBM 侧是模糊匹配），
	// limit=-1 不分页，避免新建集群落在首页之外导致轮询查不到。
	items, err := c.callFilterClusters(ctx, map[string]string{
		queryBkBizID:     strconv.Itoa(bkBizID),
		queryClusterType: string(clusterType),
		"limit":          allClustersLimit,
		"offset":         "0",
	})
	if err != nil {
		return nil, err
	}

	return c.pickMySQLClusterByModuleID(items, bkBizID, clusterName, dbModuleID)
}

// pickMySQLClusterByModuleID 在 filter_clusters 结果中按 (cluster_name, db_module_id) 定位唯一集群。
//
// 先用 db_module_id 收敛候选，再比对名字。名字比对同时接受两种形态：
//   - item.ClusterName 等于 clusterName：本仓建单产生的集群，key 就是分片名；
//   - master_domain 以 "{clusterName}." 开头：DBA 手工建单时把模块前缀写进了 key
//     （共用字符集模块的存量集群多为此形态），此时 cluster_name 只是 key 的最后一段。
//
// 名字比对大小写不敏感：实测存量域名中存在 shdb.PAAS.lol.db、Lagrangedb.next2.lol.db
// 这类大写写法，而域名本身不区分大小写，区分大小写会漏匹配并触发重复建单。
//
// (cluster_name, db_module_id) 并非全局唯一（老环境共用字符集模块，实测 global + 650
// 对应 24 个集群），因此命中多条时一律报错并列出候选域名，不取第一条。
func (c *HTTPClient) pickMySQLClusterByModuleID(
	items []filterClustersItem,
	bkBizID int,
	clusterName string,
	dbModuleID int,
) (*ClusterInfo, error) {
	name := strings.TrimSpace(clusterName)
	prefix := name + "."

	var matched []filterClustersItem
	for _, item := range items {
		if item.DBModuleID != dbModuleID {
			continue
		}
		if strings.EqualFold(item.ClusterName, name) || hasPrefixFold(item.MasterDomain, prefix) {
			matched = append(matched, item)
		}
	}

	switch len(matched) {
	case 0:
		return nil, fmt.Errorf(
			"%w: bk_biz_id=%d cluster_name=%s db_module_id=%d",
			ErrClusterNotFound, bkBizID, clusterName, dbModuleID,
		)
	case 1:
		return c.cacheAndReturnClusterInfo(matched[0]), nil
	default:
		return nil, fmt.Errorf(
			"%w: bk_biz_id=%d cluster_name=%s db_module_id=%d matches=%d candidates=%s",
			ErrMySQLClusterAmbiguous, bkBizID, clusterName, dbModuleID,
			len(matched), joinMasterDomains(matched),
		)
	}
}

// hasPrefixFold 判断 s 是否以 prefix 开头，忽略大小写。
func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// joinMasterDomains 把候选集群的主域名拼成可读列表，多命中时写进错误信息便于定位。
func joinMasterDomains(items []filterClustersItem) string {
	domains := make([]string, 0, len(items))
	for _, item := range items {
		domains = append(domains, item.MasterDomain)
	}
	return strings.Join(domains, ",")
}
