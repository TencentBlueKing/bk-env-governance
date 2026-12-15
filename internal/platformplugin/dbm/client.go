// Package dbm 定义 DBM 客户端接口和数据结构。
package dbm

import (
	"context"
	"errors"
	"strings"
)

var (
	// ErrTicketNotFound 表示指定工单不存在，可通过 errors.Is 判断。
	ErrTicketNotFound = errors.New("dbm: ticket not found")
	// ErrClusterNotFound 表示指定集群不存在，可通过 errors.Is 判断。
	ErrClusterNotFound = errors.New("dbm: cluster not found")
)

// 以下接口按 DBM 资源类型隔离能力边界：各插件只依赖自己需要的接口，
// 新增资源类型不会波及既有插件及其测试替身。
// creator 参数用于设置 HTTP 请求头 X-Bkapi-Authorization 中的 bk_username，
// 表示工单的实际操作人，由 handler 层从组件创建人/编辑人注入到 inputConfig 后传入。

// TicketQuerier DBM 工单查询能力，与资源类型无关，所有 DBM 插件共用。
type TicketQuerier interface {
	// GetCreateTicketIDByIdempotencyKey 按幂等键查询已有创建工单 ID。
	GetCreateTicketIDByIdempotencyKey(ctx context.Context, idempotencyKey string) (string, error)
	// GetDeleteTicketIDByClusterID 按集群 ID 查询已有删除工单 ID。
	GetDeleteTicketIDByClusterID(ctx context.Context, clusterID string) (string, error)
	// GetTicketStatus 获取工单状态
	GetTicketStatus(ctx context.Context, ticketID string) (*TicketStatus, error)
}

// ClusterQuerier DBM 集群查询能力，与资源类型无关，所有 DBM 插件共用。
type ClusterQuerier interface {
	// GetClusterInfo 获取集群信息
	GetClusterInfo(ctx context.Context, clusterID string) (*ClusterInfo, error)
	// FindClusterByName 按业务 ID 和集群类型查找集群。
	// 调用 filter_clusters 接口，在结果中匹配 cluster_name == name 的集群。
	FindClusterByName(ctx context.Context, bkBizID int, name string, clusterType ClusterType) (*ClusterInfo, error)
}

// MySQLClient DBM MySQL 插件依赖的能力边界。
type MySQLClient interface {
	TicketQuerier
	ClusterQuerier
	// FindMySQLCluster 按业务、集群名与 DB 模块定位唯一 MySQL 集群。
	FindMySQLCluster(
		ctx context.Context, bkBizID int, clusterName string, clusterType ClusterType, dbModuleID int,
	) (*ClusterInfo, error)
	// CreateMySQL 提交创建 MySQL 工单，返回工单 ID
	CreateMySQL(ctx context.Context, params *CreateMySQLParams, creator string) (ticketID string, err error)
	// DeleteMySQL 提交删除 MySQL 工单，返回工单 ID。
	// 当前删除接口仅使用 clusterID，若后续 API 需要更多字段再引入参数对象。
	DeleteMySQL(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
	// DisableMySQL 提交禁用 MySQL 工单，返回工单 ID。
	// DBM 要求 online 状态的集群必须先 DISABLE 再 DESTROY。
	DisableMySQL(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
}

// RedisClient DBM Redis 插件依赖的能力边界。
type RedisClient interface {
	TicketQuerier
	ClusterQuerier
	// CreateRedis 提交创建 Redis 工单，返回工单 ID
	CreateRedis(ctx context.Context, params *CreateRedisParams, creator string) (ticketID string, err error)
	// DeleteRedis 提交删除 Redis 工单，返回工单 ID。
	DeleteRedis(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
	// DisableRedis 提交禁用 Redis 工单，返回工单 ID。
	DisableRedis(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
}

// KafkaClient DBM Kafka 插件依赖的能力边界。
type KafkaClient interface {
	TicketQuerier
	ClusterQuerier
	// CreateKafka 提交创建 Kafka 工单，返回工单 ID
	CreateKafka(ctx context.Context, params *CreateKafkaParams, creator string) (ticketID string, err error)
	// DeleteKafka 提交删除 Kafka 工单，返回工单 ID。
	DeleteKafka(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
	// DisableKafka 提交禁用 Kafka 工单，返回工单 ID。
	DisableKafka(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
}

// ESClient DBM ES 插件依赖的能力边界。
type ESClient interface {
	TicketQuerier
	ClusterQuerier
	// CreateES 提交创建 ES 工单，返回工单 ID。
	CreateES(ctx context.Context, params *CreateESParams, creator string) (ticketID string, err error)
	// DeleteES 提交删除 ES 工单，返回工单 ID。
	DeleteES(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
	// DisableES 提交禁用 ES 工单，返回工单 ID。
	DisableES(ctx context.Context, clusterID string, creator string) (ticketID string, err error)
}

// DBMClient 完整 DBM 客户端契约，为 HTTPClient 的实现断言与插件注册入口提供统一类型。
// 插件不应直接依赖它，而应依赖上述按资源类型隔离的接口。
type DBMClient interface {
	MySQLClient
	RedisClient
	KafkaClient
	ESClient
}

// AccountClient MySQL 账号授权插件使用的客户端抽象。
// 它只描述账号/授权/机器授权与工单查询能力，独立于 DBMClient，
// 从而复用同一份 *HTTPClient 实现而不影响 mysql/redis/kafka/es 插件的接口。
type AccountClient interface {
	// CreateAccount 创建账号，返回账号 ID；账号已存在返回 ErrAccountExists。
	CreateAccount(ctx context.Context, params *CreateAccountParams, creator string) (accountID int, err error)
	// AddAccountRule 创建授权规则。
	AddAccountRule(ctx context.Context, params *AddAccountRuleParams, creator string) error
	// ListAccountRules 查询账号授权规则清单。
	ListAccountRules(ctx context.Context, bkBizID int, accountType, user string) ([]AccountRule, error)
	// DeleteAccountRuleTicket 提交删除授权规则单据（MYSQL_ACCOUNT_RULE_CHANGE），返回工单 ID。
	DeleteAccountRuleTicket(
		ctx context.Context, params *DeleteAccountRuleParams, creator string,
	) (ticketID string, err error)
	// DeleteAccount 删除账号。
	DeleteAccount(ctx context.Context, bkBizID, accountID int, accountType, creator string) error
	// PreCheckAuthorizeRules 权限前置检查（pre_check_rules），返回 authorize_uid。
	PreCheckAuthorizeRules(
		ctx context.Context, params *AuthorizePreCheckParams, creator string,
	) (*AuthorizePreCheckResult, error)
	// AuthorizeRulesTicket 提交机器授权单据（MYSQL_AUTHORIZE_RULES），返回工单 ID。
	AuthorizeRulesTicket(ctx context.Context, params *AuthorizeRulesParams, creator string) (ticketID string, err error)
	// GetTicketStatus 查询工单状态（复用 mysqldbm 工单轮询范式）。
	GetTicketStatus(ctx context.Context, ticketID string) (*TicketStatus, error)
	// GetCreateTicketIDByIdempotencyKey 按幂等键查询已提交工单 ID（机器授权工单重入恢复）。
	GetCreateTicketIDByIdempotencyKey(ctx context.Context, idempotencyKey string) (string, error)
}

// TicketType DBM 单据类型。
type TicketType string

// ClusterType DBM 集群类型。
type ClusterType string

// DBM 集群类型，取值由 DBM 侧定义，此处只枚举本平台已接入的类型；
// DBM 新增类型时需同步补充常量与 knownClusterTypes，否则工单类型推导会退化为空值。
const (
	// ClusterTypeTenDBHA MySQL 高可用集群。
	ClusterTypeTenDBHA ClusterType = "tendbha"
	// ClusterTypeTenDBSingle MySQL 单节点集群。
	ClusterTypeTenDBSingle ClusterType = "tendbsingle"
	// ClusterTypeTwemproxyRedisInstance Redis 集群（Twemproxy + TendisCache）。
	ClusterTypeTwemproxyRedisInstance ClusterType = "TwemproxyRedisInstance"
	// ClusterTypeTwemproxyTendisSSDInstance Redis 集群（Twemproxy + TendisSSD）。
	ClusterTypeTwemproxyTendisSSDInstance ClusterType = "TwemproxyTendisSSDInstance"
	// ClusterTypePredixyRedisCluster Redis 集群（Predixy + RedisCluster）。
	ClusterTypePredixyRedisCluster ClusterType = "PredixyRedisCluster"
	// ClusterTypePredixyTendisplusCluster Redis 集群（Predixy + Tendisplus）。
	ClusterTypePredixyTendisplusCluster ClusterType = "PredixyTendisplusCluster"
	// ClusterTypeRedisInstance Redis 主从实例。
	ClusterTypeRedisInstance ClusterType = "RedisInstance"
	// ClusterTypeKafka Kafka 集群。
	ClusterTypeKafka ClusterType = "kafka"
	// ClusterTypeES ES 集群。
	ClusterTypeES ClusterType = "es"
)

// knownClusterTypes 已接入的集群类型集合，供 canonical 归一大小写。
var knownClusterTypes = []ClusterType{
	ClusterTypeTenDBHA,
	ClusterTypeTenDBSingle,
	ClusterTypeTwemproxyRedisInstance,
	ClusterTypeTwemproxyTendisSSDInstance,
	ClusterTypePredixyRedisCluster,
	ClusterTypePredixyTendisplusCluster,
	ClusterTypeRedisInstance,
	ClusterTypeKafka,
	ClusterTypeES,
}

// canonical 把 DBM 返回值归一到已知集群类型常量：DBM 各接口的 cluster_type 大小写并不统一，
// 直接与常量比较会漏判。未知类型原样返回。
func (t ClusterType) canonical() ClusterType {
	for _, known := range knownClusterTypes {
		if strings.EqualFold(string(known), string(t)) {
			return known
		}
	}
	return t
}

// IPSource 主机来源。
type IPSource string

const (
	// IPSourceResourcePool 资源池申请主机。
	IPSourceResourcePool IPSource = "resource_pool"
)

// TicketStatus 工单状态信息
type TicketStatus struct {
	// TicketID 工单 ID
	TicketID string `json:"ticket_id"`
	// Status 工单状态
	Status string `json:"status"`
	// Message 状态描述
	Message string `json:"message,omitempty"`
}

// ClusterInfo DBM 集群信息
type ClusterInfo struct {
	// ClusterID DBM 集群 ID
	ClusterID string `json:"cluster_id"`
	// Domain 访问域名
	Domain string `json:"domain"`
	// Port 访问端口
	Port int32 `json:"port"`
	// Version 集群版本
	Version string `json:"version"`
	// Status 集群状态
	Status string `json:"status"`
	// BkBizID 所属业务 ID
	BkBizID int `json:"bk_biz_id"`
	// CreateTime 创建时间
	CreateTime string `json:"create_time"`
	// ClusterType 集群类型
	ClusterType ClusterType `json:"cluster_type"`
}

// DBM 工单状态常量。
const (
	// TicketStatusPending 工单待处理
	TicketStatusPending = "pending"
	// TicketStatusRunning 工单处理中
	TicketStatusRunning = "running"
	// TicketStatusSucceeded 工单执行成功
	TicketStatusSucceeded = "succeeded"
	// TicketStatusFailed 工单执行失败
	TicketStatusFailed = "failed"
	// TicketStatusTerminated 工单被终止（REVOKED/TERMINATED，人为取消）
	TicketStatusTerminated = "terminated"
)
