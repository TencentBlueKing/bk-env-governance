package dbm

import (
	"context"
	"fmt"
)

// DBM Redis 单据类型。
const (
	// TicketTypeRedisClusterApply Redis 集群部署单据。
	TicketTypeRedisClusterApply TicketType = "REDIS_CLUSTER_APPLY"
	// TicketTypeRedisInsApply Redis 主从节点部署单据。
	TicketTypeRedisInsApply TicketType = "REDIS_INS_APPLY"
	// TicketTypeRedisDestroy Redis 集群删除单据（含 Proxy 层）。
	TicketTypeRedisDestroy TicketType = "REDIS_DESTROY"
	// TicketTypeRedisInstanceDestroy Redis 主从实例删除单据。
	TicketTypeRedisInstanceDestroy TicketType = "REDIS_INSTANCE_DESTROY"
	// TicketTypeRedisProxyClose Redis 集群禁用单据（含 Proxy 层）。
	TicketTypeRedisProxyClose TicketType = "REDIS_PROXY_CLOSE"
	// TicketTypeRedisClose Redis 主从实例禁用单据。
	TicketTypeRedisClose TicketType = "REDIS_CLOSE"
)

// CreateRedisParams 创建 Redis 的请求参数
type CreateRedisParams struct {
	BkBizID                int            `json:"bk_biz_id"`
	TicketType             TicketType     `json:"ticket_type"`
	BkCloudID              int            `json:"bk_cloud_id"`
	DBAppAbbr              string         `json:"db_app_abbr"`
	ClusterName            string         `json:"cluster_name"`
	ClusterAlias           string         `json:"cluster_alias,omitempty"`
	ClusterType            ClusterType    `json:"cluster_type"`
	DBVersion              string         `json:"db_version,omitempty"`
	ProxyPort              int            `json:"proxy_port,omitempty"`
	ProxyPwd               string         `json:"proxy_pwd,omitempty"`
	CityCode               string         `json:"city_code,omitempty"`
	DisasterToleranceLevel string         `json:"disaster_tolerance_level,omitempty"`
	ClusterShardNum        int            `json:"cluster_shard_num,omitempty"`
	IPSource               IPSource       `json:"ip_source,omitempty"`
	ResourceSpec           map[string]any `json:"resource_spec,omitempty"`
	Port                   int            `json:"port,omitempty"`
	AppendApply            bool           `json:"append_apply,omitempty"`
	Infos                  []RedisInsInfo `json:"infos,omitempty"`
	Remark                 string         `json:"remark,omitempty"`
	IgnoreDuplication      bool           `json:"ignore_duplication,omitempty"`
	RequestConfig          map[string]any `json:"config,omitempty"`
	IdempotencyKey         string         `json:"idempotency_key,omitempty"`
}

// RedisInsInfo Redis 主从实例信息
type RedisInsInfo struct {
	ClusterName string `json:"cluster_name"`
	Databases   int    `json:"databases"`
}

// CreateRedis 提交创建 Redis 工单，返回工单 ID。
func (c *HTTPClient) CreateRedis(ctx context.Context, params *CreateRedisParams, creator string) (string, error) {
	if err := validateCreateRedisParams(params); err != nil {
		return "", err
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	var details map[string]any
	switch params.TicketType {
	case TicketTypeRedisClusterApply:
		details = map[string]any{
			"bk_cloud_id":              params.BkCloudID,
			"db_app_abbr":              params.DBAppAbbr,
			"cluster_name":             params.ClusterName,
			"cluster_alias":            params.ClusterAlias,
			"cluster_type":             params.ClusterType,
			"db_version":               params.DBVersion,
			"proxy_port":               params.ProxyPort,
			"proxy_pwd":                params.ProxyPwd,
			"city_code":                params.CityCode,
			"disaster_tolerance_level": params.DisasterToleranceLevel,
			"cluster_shard_num":        params.ClusterShardNum,
			"ip_source":                params.IPSource,
			"resource_spec":            params.ResourceSpec,
		}
	case TicketTypeRedisInsApply:
		details = map[string]any{
			"bk_cloud_id":              params.BkCloudID,
			"db_app_abbr":              params.DBAppAbbr,
			"cluster_type":             params.ClusterType,
			"db_version":               params.DBVersion,
			"port":                     params.Port,
			"city_code":                params.CityCode,
			"disaster_tolerance_level": params.DisasterToleranceLevel,
			"append_apply":             params.AppendApply,
			"ip_source":                params.IPSource,
			"infos":                    params.Infos,
			"resource_spec":            params.ResourceSpec,
		}
	}

	payload := map[string]any{
		"bk_biz_id":          params.BkBizID,
		"ticket_type":        params.TicketType,
		"details":            details,
		"remark":             params.Remark,
		"ignore_duplication": params.IgnoreDuplication,
	}
	if params.RequestConfig != nil {
		payload["config"] = params.RequestConfig
	}

	ticketID, err := c.submitTicket(ctx, payload, creator, "create redis")
	if err != nil {
		return "", err
	}
	c.cacheCreateTicket(ticketID, ticketLookupMeta{
		bkBizID:           params.BkBizID,
		clusterType:       params.ClusterType,
		destroyTicketType: destroyTicketTypeFromClusterType(params.ClusterType),
		idempotencyKey:    params.IdempotencyKey,
	})

	return ticketID, nil
}

// DeleteRedis 提交删除 Redis 工单，返回工单 ID。
func (c *HTTPClient) DeleteRedis(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	if meta.destroyTicketType == "" {
		return "", fmt.Errorf("unsupported redis cluster type for destroy: %s", meta.clusterType)
	}

	ticketID, err := c.submitClusterTicket(
		ctx, creator, meta, meta.destroyTicketType, clusterIDDetails(clusterID), "destroy redis",
	)
	if err != nil {
		return "", err
	}
	c.cacheDeleteTicket(clusterID, ticketID)

	return ticketID, nil
}

// DisableRedis 提交禁用 Redis 工单，返回工单 ID。
func (c *HTTPClient) DisableRedis(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	disableType := disableTicketTypeFromClusterType(meta.clusterType)
	if disableType == "" {
		return "", fmt.Errorf("unsupported redis cluster type for disable: %s", meta.clusterType)
	}

	return c.submitClusterTicket(ctx, creator, meta, disableType, clusterIDDetails(clusterID), "disable redis")
}

func validateCreateRedisParams(params *CreateRedisParams) error {
	if params == nil {
		return fmt.Errorf("create params are required")
	}
	if params.BkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if params.ClusterType == "" {
		return fmt.Errorf("cluster_type is required")
	}
	if params.DBVersion == "" {
		return fmt.Errorf("db_version is required")
	}
	if params.IPSource == "" {
		return fmt.Errorf("ip_source is required")
	}
	if len(params.ResourceSpec) == 0 {
		return fmt.Errorf("resource_spec is required")
	}

	switch params.TicketType {
	case TicketTypeRedisClusterApply:
		if params.ClusterName == "" {
			return fmt.Errorf("cluster_name is required for %s", params.TicketType)
		}
		if params.ProxyPort <= 0 {
			return fmt.Errorf("proxy_port must be greater than 0 for %s", params.TicketType)
		}
		if params.ClusterShardNum <= 0 {
			return fmt.Errorf("cluster_shard_num must be greater than 0 for %s", params.TicketType)
		}
		if _, ok := params.ResourceSpec["backend_group"]; !ok {
			return fmt.Errorf("resource_spec.backend_group is required for %s", params.TicketType)
		}
		if _, ok := params.ResourceSpec["proxy"]; !ok {
			return fmt.Errorf("resource_spec.proxy is required for %s", params.TicketType)
		}
	case TicketTypeRedisInsApply:
		if len(params.Infos) == 0 {
			return fmt.Errorf("infos is required for %s", params.TicketType)
		}
	default:
		return fmt.Errorf("unsupported ticket type: %s", params.TicketType)
	}
	return nil
}
