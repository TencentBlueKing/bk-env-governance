// Package kafkadbm 提供 DBM Kafka 组件插件实现。
package kafkadbm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	defaultPollInterval = 10 * time.Second
	defaultPollTimeout  = 1800 * time.Second
	defaultCity         = "default"
	defaultDBVersion    = "2.4.0"
	// defaultBrokerCount Broker 节点数默认值（代码写死，不进平台配置）。
	defaultBrokerCount = 2
	// defaultZookeeperCount ZK 节点数默认值（平台配置未设置时兜底）。
	defaultZookeeperCount = 3
)

type dbmKafkaPlugin struct {
	*plugin.BasePlugin
	dbmClient    dbm.KafkaClient
	logger       *zap.Logger
	pollInterval time.Duration
	pollTimeout  time.Duration
	ticketHost   string
	defaults     Defaults
}

// Defaults holds default values for fields not exposed in the user InputSchema.
type Defaults struct {
	Port              int    `mapstructure:"port"`
	IPSource          string `mapstructure:"ip_source"`
	ReplicationNum    int    `mapstructure:"replication_num"`
	PartitionNum      int    `mapstructure:"partition_num"`
	RetentionHours    int    `mapstructure:"retention_hours"`
	RetentionBytes    int    `mapstructure:"retention_bytes"`
	NoSecurity        int    `mapstructure:"no_security"`
	IgnoreDuplication bool   `mapstructure:"ignore_duplication"`
	// ZookeeperCount ZK 节点数（平台配置强制注入，默认 3）。
	ZookeeperCount int `mapstructure:"zookeeper_count"`
}

type managedCreateInput struct {
	ComponentID string `json:"component_id"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
	types.DBMKafkaConfig
}

type managedRuntimeInput struct {
	ComponentID string `json:"component_id"`
	ClusterID   string `json:"cluster_id"`
	BkBizID     int    `json:"bk_biz_id"`
	ClusterName string `json:"cluster_name"`
	ClusterType string `json:"cluster_type"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
}

// Option configures a dbmKafkaPlugin.
type Option func(*dbmKafkaPlugin)

// WithPollInterval 配置 DBM 工单轮询间隔。
func WithPollInterval(d time.Duration) Option {
	return func(p *dbmKafkaPlugin) { p.pollInterval = d }
}

// WithPollTimeout 配置 DBM 工单轮询超时时间。
func WithPollTimeout(d time.Duration) Option {
	return func(p *dbmKafkaPlugin) { p.pollTimeout = d }
}

// WithTicketHost 配置工单详情页地址前缀。
func WithTicketHost(host string) Option {
	return func(p *dbmKafkaPlugin) { p.ticketHost = strings.TrimRight(host, "/") }
}

// WithDefaults 配置 Kafka 插件默认参数。
func WithDefaults(d Defaults) Option {
	return func(p *dbmKafkaPlugin) { p.defaults = d }
}

// New creates a new DBM Kafka plugin instance.
func New(dbmClient dbm.KafkaClient, logger *zap.Logger, opts ...Option) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}

	p := &dbmKafkaPlugin{
		dbmClient:    dbmClient,
		logger:       logger,
		pollInterval: defaultPollInterval,
		pollTimeout:  defaultPollTimeout,
		defaults: Defaults{
			Port:           9200,
			IPSource:       "resource_pool",
			ReplicationNum: 2,
			PartitionNum:   4,
			RetentionHours: 168,
			RetentionBytes: -1,
			ZookeeperCount: defaultZookeeperCount,
		},
	}
	for _, o := range opts {
		o(p)
	}
	if p.defaults.ZookeeperCount <= 0 {
		p.defaults.ZookeeperCount = defaultZookeeperCount
	}
	p.BasePlugin = plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeKafka, dbmKafkaTemplate())
	return p
}

func (p *dbmKafkaPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	plugin.EnrichDBMCreator(action, config, actx)
}

func (p *dbmKafkaPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.getImported(ctx, rawConfig)
	}
	return p.createManaged(ctx, rawConfig)
}

func (p *dbmKafkaPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return nil, nil
	}
	return p.deleteManaged(ctx, rawConfig)
}

func (p *dbmKafkaPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.getImported(ctx, rawConfig)
	}
	return p.getManaged(ctx, rawConfig)
}

func (p *dbmKafkaPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var (
		info *dbm.ClusterInfo
		err  error
	)

	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		info, _, err = p.resolveImportedCluster(ctx, rawConfig)
	} else {
		_, info, err = p.resolveManagedCluster(ctx, rawConfig)
	}
	if err != nil {
		return nil, err
	}

	return toHealthCheckResult(info), nil
}

func (p *dbmKafkaPlugin) createManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var input managedCreateInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}

	if input.ComponentID == "" {
		return nil, types.ErrValidation("component_id", "component_id is required")
	}
	if input.BkBizID == 0 {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}
	if input.ClusterName == "" {
		return nil, types.ErrValidation("cluster_name", "cluster_name is required")
	}
	if input.DBAppAbbr == "" {
		return nil, types.ErrValidation("db_app_abbr", "db_app_abbr is required")
	}

	// Recover ticket_id from previous output (persisted on failure for retry).
	var ticketID string
	if prevTicketID, _ := rawConfig["ticket_id"].(string); prevTicketID != "" {
		ticketID = p.recoverTicket(ctx, prevTicketID, input.ComponentID)
	}

	if ticketID == "" {
		params, err := p.translateConfig(&input)
		if err != nil {
			return nil, err
		}

		ticketID, err = p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, input.ComponentID)
		switch {
		case err == nil:
		case errors.Is(err, dbm.ErrTicketNotFound):
			existingInfo, findErr := p.dbmClient.FindClusterByName(
				ctx, input.BkBizID, input.ClusterName, dbm.ClusterTypeKafka,
			)
			if findErr == nil && existingInfo != nil {
				p.logger.Info("found existing cluster via name lookup (idempotency recovery)",
					zap.String("component_id", input.ComponentID),
					zap.String("cluster_id", existingInfo.ClusterID),
					zap.String("cluster_name", input.ClusterName),
				)
				return toOutput(existingInfo, "", ""), nil
			}

			ticketID, err = p.dbmClient.CreateKafka(ctx, params, input.Creator)
			if err != nil {
				return nil, types.ErrInternal(fmt.Errorf("failed to create dbm kafka cluster: %w", err))
			}
		default:
			return nil, types.ErrInternal(fmt.Errorf("failed to query create ticket by idempotency key: %w", err))
		}
	}

	// Return immediately with ticket info (ComponentReady=false).
	// Task action layer will poll via Get until the cluster is ready,
	// while outputValues is persisted so the frontend can display the ticket URL.
	p.logger.Info("DBM ticket created, returning for action-layer polling",
		zap.String("ticket_id", ticketID),
		zap.String("ticket_url", p.ticketURL(ticketID)),
		zap.String("component_id", input.ComponentID),
	)
	return p.ticketPendingOutput(ticketID, input.BkBizID, nil), nil
}

// recoverTicket checks a ticket_id from a previous failed execution.
// Returns the ticket_id if it should be polled, or empty string if a new ticket is needed.
//   - terminated (REVOKED/TERMINATED): ticket was manually cancelled → create new ticket
//   - failed: genuine failure → return ticket_id so pollTicket re-reports the error
//   - succeeded/running/pending: resume polling
func (p *dbmKafkaPlugin) recoverTicket(ctx context.Context, ticketID, componentID string) string {
	p.logger.Info("recovering ticket from previous output",
		zap.String("ticket_id", ticketID),
		zap.String("component_id", componentID),
	)

	status, err := p.dbmClient.GetTicketStatus(ctx, ticketID)
	if err != nil {
		p.logger.Warn("failed to check previous ticket status, falling back to idempotency lookup",
			zap.String("ticket_id", ticketID),
			zap.Error(err),
		)
		return ""
	}

	switch status.Status {
	case dbm.TicketStatusTerminated:
		p.logger.Info("previous ticket was terminated, will create new ticket",
			zap.String("ticket_id", ticketID),
			zap.String("message", status.Message),
		)
		return ""
	default:
		p.logger.Info("resuming previous ticket",
			zap.String("ticket_id", ticketID),
			zap.String("status", status.Status),
		)
		return ticketID
	}
}

// ticketPendingOutput builds a partial output with ticket info.
// Used both for immediate return after ticket creation and for persistence on poll failure.
func (p *dbmKafkaPlugin) ticketPendingOutput(ticketID string, bkBizID int, pollErr error) *types.DBMKafkaOutput {
	message := fmt.Sprintf("DBM ticket %s pending approval", ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM ticket %s pending: %s", ticketID, pollErr.Error())
	}
	if tURL := p.ticketURL(ticketID); tURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}
	return &types.DBMKafkaOutput{
		TicketID:  ticketID,
		TicketURL: p.ticketURL(ticketID),
		BkBizID:   bkBizID,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "creating",
			Message: message,
		},
	}
}

func (p *dbmKafkaPlugin) translateConfig(input *managedCreateInput) (*dbm.CreateKafkaParams, error) {
	// 破坏性兼容：拒绝旧字段 spec（仅 managed Create / translateConfig）。
	if strings.TrimSpace(input.Spec) != "" {
		return nil, types.ErrValidation(
			"spec",
			"已取消规格预设，请改用 zookeeper_spec_id / broker_spec_id / broker_count",
		)
	}
	if input.ZookeeperSpecID <= 0 {
		return nil, types.ErrValidation("zookeeper_spec_id", "zookeeper_spec_id is required and must be a positive integer")
	}
	if input.BrokerSpecID <= 0 {
		return nil, types.ErrValidation("broker_spec_id", "broker_spec_id is required and must be a positive integer")
	}

	city := input.CityCode
	if city == "" {
		city = defaultCity
	}

	dbVersion := input.DBVersion
	if dbVersion == "" {
		dbVersion = defaultDBVersion
	}

	replicationNum := input.ReplicationNum
	if replicationNum == 0 {
		replicationNum = p.defaults.ReplicationNum
	}
	partitionNum := input.PartitionNum
	if partitionNum == 0 {
		partitionNum = p.defaults.PartitionNum
	}
	retentionHours := input.RetentionHours
	if retentionHours == 0 {
		retentionHours = p.defaults.RetentionHours
	}
	retentionBytes := input.RetentionBytes
	if retentionBytes == 0 {
		retentionBytes = p.defaults.RetentionBytes
	}

	brokerCount := input.BrokerCount
	if brokerCount == 0 {
		brokerCount = defaultBrokerCount
	}
	if brokerCount < replicationNum {
		return nil, types.ErrValidation(
			"broker_count",
			fmt.Sprintf("Broker 节点数必须 ≥ 副本数（当前 broker_count=%d, replication_num=%d）", brokerCount, replicationNum),
		)
	}

	zkCount := p.defaults.ZookeeperCount
	if zkCount <= 0 {
		zkCount = defaultZookeeperCount
	}

	resourceSpec := map[string]any{
		"zookeeper": map[string]any{
			"spec_id": input.ZookeeperSpecID,
			"count":   zkCount,
		},
		"broker": map[string]any{
			"spec_id": input.BrokerSpecID,
			"count":   brokerCount,
		},
	}
	setCityInResourceSpec(resourceSpec, city)

	return &dbm.CreateKafkaParams{
		BkBizID:           input.BkBizID,
		TicketType:        dbm.TicketTypeKafkaApply,
		BkCloudID:         input.BkCloudID,
		DBAppAbbr:         input.DBAppAbbr,
		ClusterName:       input.ClusterName,
		ClusterAlias:      input.ClusterName,
		CityCode:          city,
		DBVersion:         dbVersion,
		Port:              p.defaults.Port,
		ReplicationNum:    replicationNum,
		PartitionNum:      partitionNum,
		RetentionHours:    retentionHours,
		RetentionBytes:    retentionBytes,
		NoSecurity:        input.NoSecurity,
		IPSource:          dbm.IPSource(p.defaults.IPSource),
		ResourceSpec:      resourceSpec,
		Remark:            "Kafka集群部署",
		IgnoreDuplication: p.defaults.IgnoreDuplication,
		IdempotencyKey:    input.ComponentID,
	}, nil
}

// setCityInResourceSpec 为 resource_spec 中每个角色组设置 location_spec.city。
func setCityInResourceSpec(spec map[string]any, city string) {
	for _, key := range []string{"zookeeper", "broker"} {
		group, ok := spec[key]
		if !ok {
			continue
		}
		groupMap, ok := group.(map[string]any)
		if !ok {
			continue
		}
		groupMap["location_spec"] = map[string]any{"city": city}
	}
}

func (p *dbmKafkaPlugin) deleteManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	creator := extractCreator(rawConfig)

	ticketID, info, err := p.resolveManagedCluster(ctx, rawConfig)
	if err != nil {
		var pluginErr *types.PluginError
		if errors.As(err, &pluginErr) && pluginErr.Code == types.ErrCodeResourceNotFound {
			return nil, nil
		}
		return nil, err
	}

	var (
		disableTicketID string
		disableErr      error
	)
	if isOnlinePhase(info.Status) {
		p.logger.Info("cluster is online, disabling before destroy",
			zap.String("cluster_id", info.ClusterID),
			zap.String("phase", info.Status),
		)
		disableTicketID, disableErr = p.dbmClient.DisableKafka(ctx, info.ClusterID, creator)
		if disableErr != nil {
			return nil, types.ErrInternal(
				fmt.Errorf("failed to disable dbm kafka cluster %s before destroy: %w", info.ClusterID, disableErr),
			)
		}
		if _, pollErr := p.pollTicket(ctx, disableTicketID); pollErr != nil {
			return p.deletePendingOutput(info, disableTicketID, "", pollErr), pollErr
		}
		p.logger.Info("cluster disabled successfully, proceeding to destroy",
			zap.String("cluster_id", info.ClusterID),
			zap.String("disable_ticket_id", disableTicketID),
		)
	}

	deleteTicketID, err := p.dbmClient.GetDeleteTicketIDByClusterID(ctx, info.ClusterID)
	switch {
	case err == nil:
	case errors.Is(err, dbm.ErrTicketNotFound):
		deleteTicketID, err = p.dbmClient.DeleteKafka(ctx, info.ClusterID, creator)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return nil, nil
			}
			return nil, types.ErrInternal(
				fmt.Errorf("failed to delete dbm kafka cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
			)
		}
	default:
		return nil, types.ErrInternal(
			fmt.Errorf("failed to query delete ticket by cluster id %s from ticket %s: %w", info.ClusterID, ticketID, err),
		)
	}

	_, err = p.pollTicket(ctx, deleteTicketID)
	if err != nil {
		return p.deletePendingOutput(info, disableTicketID, deleteTicketID, err), err
	}

	_, err = p.dbmClient.GetClusterInfo(ctx, info.ClusterID)
	if err != nil {
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return p.deleteCompletedOutput(info, disableTicketID, deleteTicketID), nil
		}
		wrappedErr := types.ErrInternal(
			fmt.Errorf("failed to confirm deletion for dbm kafka cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
		)
		return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
	}

	wrappedErr := types.ErrInternal(
		fmt.Errorf("dbm kafka cluster %s still exists after delete ticket %s succeeded", info.ClusterID, deleteTicketID),
	)
	return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
}

func (p *dbmKafkaPlugin) getManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// Before querying the cluster, check if the create ticket has succeeded.
	// This prevents FindClusterByName from matching a wrong cluster type
	// while the ticket is still pending.
	pendingOutput, err := p.checkCreateTicketPending(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	if pendingOutput != nil {
		return pendingOutput, nil
	}

	ticketID, info, err := p.resolveManagedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	return toOutput(info, ticketID, p.ticketURL(ticketID)), nil
}

// checkCreateTicketPending checks whether the create ticket is still pending/running.
// Returns a pending output if the ticket has not succeeded yet, nil if it's safe to
// proceed with cluster lookup, or an error on ticket failure.
func (p *dbmKafkaPlugin) checkCreateTicketPending(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.DBMKafkaOutput, error) {
	componentID, _ := rawConfig["component_id"].(string)
	if componentID == "" {
		return nil, nil
	}

	ticketID, err := p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, componentID)
	if err != nil {
		if errors.Is(err, dbm.ErrTicketNotFound) {
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to query create ticket for component %s: %w", componentID, err))
	}

	status, err := p.dbmClient.GetTicketStatus(ctx, ticketID)
	if err != nil {
		if errors.Is(err, dbm.ErrTicketNotFound) {
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get create ticket status %s: %w", ticketID, err))
	}

	switch status.Status {
	case dbm.TicketStatusSucceeded:
		return nil, nil
	case dbm.TicketStatusFailed:
		return nil, types.ErrOperationFailed(
			"create dbm kafka cluster",
			fmt.Errorf("dbm ticket %s failed: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	case dbm.TicketStatusTerminated:
		return nil, types.ErrOperationFailed(
			"create dbm kafka cluster",
			fmt.Errorf("dbm ticket %s was terminated: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	default:
		bkBizID, _ := rawConfig["bk_biz_id"].(int)
		return p.ticketPendingOutput(ticketID, bkBizID, nil), nil
	}
}

func (p *dbmKafkaPlugin) getImported(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	info, ticketID, err := p.resolveImportedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	return toOutput(info, ticketID, p.ticketURL(ticketID)), nil
}

func (p *dbmKafkaPlugin) resolveManagedCluster(
	ctx context.Context,
	rawConfig map[string]interface{},
) (string, *dbm.ClusterInfo, error) {
	var config managedRuntimeInput
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return "", nil, err
	}
	if config.ComponentID == "" {
		return "", nil, types.ErrValidation("component_id", "component_id is required")
	}

	if config.ClusterID != "" {
		ticketID, _ := p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, config.ComponentID)
		info, err := p.getClusterInfo(ctx, config.ClusterID)
		if err != nil {
			return "", nil, err
		}
		return ticketID, info, nil
	}

	if config.BkBizID > 0 && config.ClusterName != "" {
		ticketID, _ := p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, config.ComponentID)
		clusterType := dbm.ClusterType(config.ClusterType)
		if clusterType == "" {
			clusterType = dbm.ClusterTypeKafka
		}
		info, err := p.dbmClient.FindClusterByName(ctx, config.BkBizID, config.ClusterName, clusterType)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return "", nil, types.ErrResourceNotFound("DBMKafka", config.ComponentID, "")
			}
			return "", nil, types.ErrInternal(
				fmt.Errorf("failed to find cluster by name for component %s: %w", config.ComponentID, err),
			)
		}
		return ticketID, info, nil
	}

	return "", nil, types.ErrResourceNotFound(
		"DBMKafka",
		config.ComponentID,
		"cluster_id or (bk_biz_id + cluster_name) required",
	)
}

func (p *dbmKafkaPlugin) resolveImportedCluster(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*dbm.ClusterInfo, string, error) {
	var config types.DBMKafkaImportConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, "", err
	}
	if config.ClusterID == "" {
		return nil, "", types.ErrValidation("cluster_id", "cluster_id is required")
	}

	info, err := p.getClusterInfo(ctx, config.ClusterID)
	if err != nil {
		return nil, "", err
	}
	if err := validateImportedClusterBiz(config.ClusterID, config.BkBizID, info.BkBizID); err != nil {
		return nil, "", err
	}

	return info, "", nil
}

// validateImportedClusterBiz 校验导入集群的归属业务：bk_biz_id 缺失（存量实例）时跳过，
// 非零且与集群实际归属不一致时拒绝导入，防止跨业务纳管。
func validateImportedClusterBiz(clusterID string, bkBizID, clusterBkBizID int) error {
	if bkBizID <= 0 {
		return nil
	}
	if clusterBkBizID != bkBizID {
		return types.ErrValidation(
			"bk_biz_id",
			fmt.Sprintf("cluster %s belongs to biz %d, not current biz %d", clusterID, clusterBkBizID, bkBizID),
		)
	}
	return nil
}

func (p *dbmKafkaPlugin) getClusterInfo(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
	info, err := p.dbmClient.GetClusterInfo(ctx, clusterID)
	if err != nil {
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return nil, types.ErrResourceNotFound("DBMKafka", clusterID, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get dbm kafka cluster info for %s: %w", clusterID, err))
	}
	return info, nil
}

func (p *dbmKafkaPlugin) ticketURL(ticketID string) string {
	if ticketID == "" || p.ticketHost == "" {
		return ""
	}
	return p.ticketHost + "/ticket/" + ticketID
}

func (p *dbmKafkaPlugin) pollTicket(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
	p.logger.Info("waiting for DBM ticket",
		zap.String("ticket_id", ticketID),
		zap.String("ticket_url", p.ticketURL(ticketID)),
	)

	deadline := time.Now().Add(p.pollTimeout)
	consecutiveErrors := 0

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, types.ErrOperationTimeout("poll dbm ticket", p.pollTimeout.String())
		}

		status, err := p.dbmClient.GetTicketStatus(ctx, ticketID)
		if err != nil {
			if errors.Is(err, dbm.ErrTicketNotFound) {
				return nil, types.ErrResourceNotFound("DBMTicket", ticketID, "")
			}
			consecutiveErrors++
			if consecutiveErrors >= 3 {
				return nil, types.ErrInternal(
					fmt.Errorf("failed to poll dbm ticket %s after %d attempts: %w", ticketID, consecutiveErrors, err),
				)
			}
			if err := sleepContext(ctx, p.pollInterval); err != nil {
				return nil, err
			}
			continue
		}

		consecutiveErrors = 0
		switch status.Status {
		case dbm.TicketStatusSucceeded:
			return status, nil
		case dbm.TicketStatusFailed:
			return nil, types.ErrOperationFailed(
				"poll dbm ticket",
				fmt.Errorf("dbm ticket %s failed: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
			)
		case dbm.TicketStatusTerminated:
			return nil, types.ErrOperationFailed(
				"poll dbm ticket",
				fmt.Errorf("dbm ticket %s was terminated: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
			)
		case dbm.TicketStatusPending, dbm.TicketStatusRunning, "":
			if err := sleepContext(ctx, p.pollInterval); err != nil {
				return nil, err
			}
		default:
			if err := sleepContext(ctx, p.pollInterval); err != nil {
				return nil, err
			}
		}
	}
}

func toOutput(info *dbm.ClusterInfo, ticketID, tURL string) *types.DBMKafkaOutput {
	ready := isHealthyClusterStatus(info.Status)
	message := fmt.Sprintf("DBM Kafka cluster status is %s", info.Status)
	if ready {
		message = fmt.Sprintf("DBM Kafka cluster is healthy: %s", info.Status)
	}

	if tURL != "" && !ready {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}

	return &types.DBMKafkaOutput{
		ClusterID:  info.ClusterID,
		Domain:     info.Domain,
		Port:       info.Port,
		Version:    info.Version,
		BkBizID:    info.BkBizID,
		CreateTime: info.CreateTime,
		TicketID:   ticketID,
		TicketURL:  tURL,
		Status: types.UnifiedStatus{
			Ready:   ready,
			Phase:   info.Status,
			Message: message,
		},
	}
}

func (p *dbmKafkaPlugin) deletePendingOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string, pollErr error,
) *types.DBMKafkaOutput {
	output := toOutput(info, deleteTicketID, p.ticketURL(deleteTicketID))
	output.DisableTicketID = disableTicketID
	output.DisableTicketURL = p.ticketURL(disableTicketID)
	output.DeleteTicketID = deleteTicketID
	output.DeleteTicketURL = p.ticketURL(deleteTicketID)
	if output.TicketID == "" {
		output.TicketID = disableTicketID
		output.TicketURL = p.ticketURL(disableTicketID)
	}

	ticketID := deleteTicketID
	ticketURL := output.DeleteTicketURL
	phase := "deleting"
	action := "删除"
	if ticketID == "" {
		ticketID = disableTicketID
		ticketURL = output.DisableTicketURL
		phase = "disabling"
		action = "禁用"
	}

	message := fmt.Sprintf("DBM Kafka %s单据 %s 处理中", action, ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM Kafka %s单据 %s 处理中: %s", action, ticketID, pollErr.Error())
	}
	if ticketURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, ticketURL)
	}

	output.Status = types.UnifiedStatus{
		Ready:   false,
		Phase:   phase,
		Message: message,
	}
	return output
}

func (p *dbmKafkaPlugin) deleteCompletedOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string,
) *types.DBMKafkaOutput {
	output := toOutput(info, deleteTicketID, p.ticketURL(deleteTicketID))
	output.DisableTicketID = disableTicketID
	output.DisableTicketURL = p.ticketURL(disableTicketID)
	output.DeleteTicketID = deleteTicketID
	output.DeleteTicketURL = p.ticketURL(deleteTicketID)
	output.Status = types.UnifiedStatus{
		Ready:   true,
		Phase:   "deleted",
		Message: fmt.Sprintf("DBM Kafka 集群已删除 (ticket: %s)", output.DeleteTicketURL),
	}
	return output
}

func toHealthCheckResult(info *dbm.ClusterInfo) *types.HealthCheckResult {
	healthy := isHealthyClusterStatus(info.Status)
	status := "unhealthy"
	if healthy {
		status = "healthy"
	}

	return &types.HealthCheckResult{
		Healthy: healthy,
		Status:  status,
		Message: fmt.Sprintf("DBM Kafka cluster status is %s", info.Status),
		Details: map[string]string{
			"cluster_id": info.ClusterID,
			"domain":     info.Domain,
			"phase":      info.Status,
		},
	}
}

func getInstanceType(rawConfig map[string]interface{}) string {
	if rawConfig == nil {
		return ""
	}
	value, ok := rawConfig["instance_type"]
	if !ok {
		return ""
	}
	instanceType, _ := value.(string)
	return instanceType
}

// extractCreator 从 rawConfig 中提取 handler 注入的 creator 字段，
// 用于 DBM HTTP 请求头 X-Bkapi-Authorization 中的 bk_username。
func extractCreator(rawConfig map[string]interface{}) string {
	if rawConfig == nil {
		return ""
	}
	value, ok := rawConfig["creator"]
	if !ok {
		return ""
	}
	creator, _ := value.(string)
	return creator
}

func isHealthyClusterStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "available", "running", "ready", "normal", "online":
		return true
	default:
		return false
	}
}

func isOnlinePhase(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "online", "running", "available", "normal", "ready":
		return true
	default:
		return false
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
