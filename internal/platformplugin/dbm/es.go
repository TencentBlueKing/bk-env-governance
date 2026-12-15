package dbm

import (
	"context"
	"fmt"
	"strings"
)

// DBM ES 单据类型。
const (
	// TicketTypeESApply ES 集群部署单据。
	TicketTypeESApply TicketType = "ES_APPLY"
	// TicketTypeESDestroy ES 集群销毁单据。
	TicketTypeESDestroy TicketType = "ES_DESTROY"
	// TicketTypeESDisable ES 集群禁用单据。
	TicketTypeESDisable TicketType = "ES_DISABLE"
)

// CreateESParams 创建 ES 的请求参数（DBM API 原始结构）。
type CreateESParams struct {
	BkBizID           int            `json:"bk_biz_id"`
	TicketType        TicketType     `json:"ticket_type"`
	BkCloudID         int            `json:"bk_cloud_id"`
	DBAppAbbr         string         `json:"db_app_abbr"`
	ClusterName       string         `json:"cluster_name"`
	ClusterAlias      string         `json:"cluster_alias,omitempty"`
	DBVersion         string         `json:"db_version,omitempty"`
	HTTPPort          int            `json:"http_port,omitempty"`
	CityCode          string         `json:"city_code,omitempty"`
	IPSource          IPSource       `json:"ip_source,omitempty"`
	ResourceSpec      map[string]any `json:"resource_spec,omitempty"`
	Remark            string         `json:"remark,omitempty"`
	IgnoreDuplication bool           `json:"ignore_duplication,omitempty"`
	IdempotencyKey    string         `json:"idempotency_key,omitempty"`
}

// CreateES 提交 ES 集群创建工单。
func (c *HTTPClient) CreateES(ctx context.Context, params *CreateESParams, creator string) (string, error) {
	if err := validateCreateESParams(params); err != nil {
		return "", err
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	remark := params.Remark
	if remark == "" {
		remark = "ES集群部署"
	}
	payload := map[string]any{
		"bk_biz_id":   params.BkBizID,
		"ticket_type": TicketTypeESApply,
		"details": map[string]any{
			// 云区域 ID
			"bk_cloud_id": params.BkCloudID,
			// 业务英文缩写
			"db_app_abbr":   params.DBAppAbbr,
			"cluster_name":  params.ClusterName,
			"cluster_alias": params.ClusterAlias,
			// ES 版本号
			"db_version": params.DBVersion,
			// ES HTTP 端口，默认 9200
			"http_port": params.HTTPPort,
			// 城市代码，可空串
			"city_code": params.CityCode,
			// 主机来源：resource_pool（资源池）或 manual_input（手动录入）
			"ip_source": params.IPSource,
			// 资源池申请规格，ip_source 为 resource_pool 时必填（当前 ip_source 值限定为 resource_pool）。
			"resource_spec": params.ResourceSpec,
		},
		// 单据备注
		"remark": remark,
		// 是否忽略重复单据校验
		"ignore_duplication": params.IgnoreDuplication,
	}

	ticketID, err := c.submitTicket(ctx, payload, creator, "create es")
	if err != nil {
		return "", err
	}
	c.cacheCreateTicket(ticketID, ticketLookupMeta{
		bkBizID:           params.BkBizID,
		clusterType:       ClusterTypeES,
		destroyTicketType: TicketTypeESDestroy,
		idempotencyKey:    params.IdempotencyKey,
	})
	return ticketID, nil
}

// DeleteES 提交 ES 集群删除工单。
func (c *HTTPClient) DeleteES(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	if meta.destroyTicketType == "" {
		return "", fmt.Errorf("unsupported es cluster type for destroy: %s", meta.clusterType)
	}

	ticketID, err := c.submitClusterTicket(
		ctx, creator, meta, meta.destroyTicketType, clusterIDDetails(clusterID), "destroy es",
	)
	if err != nil {
		return "", err
	}
	c.cacheDeleteTicket(clusterID, ticketID)

	return ticketID, nil
}

// DisableES 提交 ES 集群禁用工单。
func (c *HTTPClient) DisableES(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	ticketType := disableTicketTypeFromClusterType(meta.clusterType)
	if ticketType == "" {
		return "", fmt.Errorf("unsupported es cluster type for disable: %s", meta.clusterType)
	}

	return c.submitClusterTicket(ctx, creator, meta, ticketType, clusterIDDetails(clusterID), "disable es")
}

func validateCreateESParams(params *CreateESParams) error {
	if params == nil {
		return fmt.Errorf("create params are required")
	}
	if params.BkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if strings.TrimSpace(params.ClusterName) == "" {
		return fmt.Errorf("cluster_name is required")
	}
	if strings.TrimSpace(params.DBAppAbbr) == "" {
		return fmt.Errorf("db_app_abbr is required")
	}
	return nil
}
