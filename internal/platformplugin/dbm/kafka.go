package dbm

import (
	"context"
	"fmt"
)

// DBM Kafka 单据类型。
const (
	// TicketTypeKafkaApply Kafka 集群部署单据。
	TicketTypeKafkaApply TicketType = "KAFKA_APPLY"
	// TicketTypeKafkaDestroy Kafka 集群销毁单据。
	TicketTypeKafkaDestroy TicketType = "KAFKA_DESTROY"
	// TicketTypeKafkaDisable Kafka 集群禁用单据。
	TicketTypeKafkaDisable TicketType = "KAFKA_DISABLE"
)

// CreateKafkaParams 创建 Kafka 的请求参数（DBM API 原始结构）
type CreateKafkaParams struct {
	BkBizID           int            `json:"bk_biz_id"`
	TicketType        TicketType     `json:"ticket_type"`
	BkCloudID         int            `json:"bk_cloud_id"`
	DBAppAbbr         string         `json:"db_app_abbr"`
	ClusterName       string         `json:"cluster_name"`
	ClusterAlias      string         `json:"cluster_alias,omitempty"`
	CityCode          string         `json:"city_code,omitempty"`
	DBVersion         string         `json:"db_version,omitempty"`
	Port              int            `json:"port,omitempty"`
	ReplicationNum    int            `json:"replication_num,omitempty"`
	PartitionNum      int            `json:"partition_num,omitempty"`
	RetentionHours    int            `json:"retention_hours,omitempty"`
	RetentionBytes    int            `json:"retention_bytes,omitempty"`
	NoSecurity        int            `json:"no_security,omitempty"`
	IPSource          IPSource       `json:"ip_source,omitempty"`
	ResourceSpec      map[string]any `json:"resource_spec,omitempty"`
	Remark            string         `json:"remark,omitempty"`
	IgnoreDuplication bool           `json:"ignore_duplication,omitempty"`
	IdempotencyKey    string         `json:"idempotency_key,omitempty"`
}

// CreateKafka 提交 Kafka 集群创建工单。
func (c *HTTPClient) CreateKafka(ctx context.Context, params *CreateKafkaParams, creator string) (string, error) {
	if err := validateCreateKafkaParams(params); err != nil {
		return "", err
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	remark := params.Remark
	if remark == "" {
		remark = "Kafka集群部署"
	}

	details := map[string]any{
		"bk_cloud_id":     params.BkCloudID,
		"db_app_abbr":     params.DBAppAbbr,
		"cluster_name":    params.ClusterName,
		"cluster_alias":   params.ClusterAlias,
		"city_code":       params.CityCode,
		"db_version":      params.DBVersion,
		"port":            params.Port,
		"replication_num": params.ReplicationNum,
		"partition_num":   params.PartitionNum,
		"retention_hours": params.RetentionHours,
		"retention_bytes": params.RetentionBytes,
		"no_security":     params.NoSecurity,
		"ip_source":       params.IPSource,
		"resource_spec":   params.ResourceSpec,
	}

	payload := map[string]any{
		"bk_biz_id":          params.BkBizID,
		"ticket_type":        TicketTypeKafkaApply,
		"details":            details,
		"remark":             remark,
		"ignore_duplication": params.IgnoreDuplication,
	}

	ticketID, err := c.submitTicket(ctx, payload, creator, "create kafka")
	if err != nil {
		return "", err
	}
	c.cacheCreateTicket(ticketID, ticketLookupMeta{
		bkBizID:           params.BkBizID,
		clusterType:       ClusterTypeKafka,
		destroyTicketType: TicketTypeKafkaDestroy,
		idempotencyKey:    params.IdempotencyKey,
	})

	return ticketID, nil
}

// DeleteKafka 提交 Kafka 集群删除工单。
func (c *HTTPClient) DeleteKafka(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	if meta.destroyTicketType == "" {
		return "", fmt.Errorf("unsupported kafka cluster type for destroy: %s", meta.clusterType)
	}

	ticketID, err := c.submitClusterTicket(
		ctx, creator, meta, meta.destroyTicketType, clusterIDDetails(clusterID), "destroy kafka",
	)
	if err != nil {
		return "", err
	}
	c.cacheDeleteTicket(clusterID, ticketID)

	return ticketID, nil
}

// DisableKafka 提交 Kafka 集群下线工单。
func (c *HTTPClient) DisableKafka(ctx context.Context, clusterID string, creator string) (string, error) {
	meta, err := c.clusterTicketMeta(clusterID)
	if err != nil {
		return "", err
	}
	disableType := disableTicketTypeFromClusterType(meta.clusterType)
	if disableType == "" {
		return "", fmt.Errorf("unsupported kafka cluster type for disable: %s", meta.clusterType)
	}

	return c.submitClusterTicket(ctx, creator, meta, disableType, clusterIDDetails(clusterID), "disable kafka")
}

func validateCreateKafkaParams(params *CreateKafkaParams) error {
	if params == nil {
		return fmt.Errorf("create params are required")
	}
	if params.BkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if params.ClusterName == "" {
		return fmt.Errorf("cluster_name is required")
	}
	if params.DBAppAbbr == "" {
		return fmt.Errorf("db_app_abbr is required")
	}
	return nil
}
