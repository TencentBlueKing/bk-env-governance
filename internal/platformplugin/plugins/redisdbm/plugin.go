package redisdbm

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
	defaultPollInterval           = 10 * time.Second
	defaultPollTimeout            = 1800 * time.Second
	defaultSpecName               = "standard"
	defaultCity                   = "default"
	defaultDBVersion              = "Redis-6"
	deploymentModeCluster         = "cluster"
	defaultDisasterToleranceLevel = "CROS_SUBZONE"
	// defaultDatabases 主从模式 databases 默认值（用户未传时）。
	defaultDatabases = 2
	minDatabases     = 2
	maxDatabases     = 16
)

type dbmRedisPlugin struct {
	*plugin.BasePlugin
	dbmClient    dbm.RedisClient
	logger       *zap.Logger
	pollInterval time.Duration
	pollTimeout  time.Duration
	ticketHost   string
	specPresets  map[string]SpecPreset
	defaults     Defaults
}

// SpecPreset holds resource_spec per deployment mode.
type SpecPreset struct {
	MasterSlave ModeSpec `mapstructure:"master_slave"`
	Cluster     ModeSpec `mapstructure:"cluster"`
}

// ModeSpec holds one deployment mode's resource spec and form description.
//
// Name 用于前端「规格」下拉的显示名（label），不会与 Description 拼接。
// Description 仅作为「规格说明」展示，独立于 Name。
// databases 已移出预设，由用户 InputConfig 提供。
type ModeSpec struct {
	Name         string         `mapstructure:"name"`
	Description  string         `mapstructure:"description"`
	BackendGroup map[string]any `mapstructure:"backend_group"`
	Proxy        map[string]any `mapstructure:"proxy"`
}

// Defaults holds default values for fields not exposed in the user InputSchema.
type Defaults struct {
	DBVersion              string `mapstructure:"db_version"`
	IPSource               string `mapstructure:"ip_source"`
	DisasterToleranceLevel string `mapstructure:"disaster_tolerance_level"`
	ProxyPort              int    `mapstructure:"proxy_port"`
	Port                   int    `mapstructure:"port"`
	IgnoreDuplication      bool   `mapstructure:"ignore_duplication"`
}

type managedCreateInput struct {
	ComponentID string `json:"component_id"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
	types.DBMRedisConfig
}

type managedRuntimeInput struct {
	ComponentID    string `json:"component_id"`
	ClusterID      string `json:"cluster_id"`
	BkBizID        int    `json:"bk_biz_id"`
	ClusterName    string `json:"cluster_name"`
	ClusterType    string `json:"cluster_type"`
	DeploymentMode string `json:"deployment_mode"`
	Creator        string `json:"creator,omitempty" mapstructure:"creator"`
}

// Option configures a dbmRedisPlugin.
type Option func(*dbmRedisPlugin)

// WithPollInterval sets the polling interval for ticket status checks.
func WithPollInterval(d time.Duration) Option {
	return func(p *dbmRedisPlugin) { p.pollInterval = d }
}

// WithPollTimeout sets the maximum duration to poll for ticket completion.
func WithPollTimeout(d time.Duration) Option {
	return func(p *dbmRedisPlugin) { p.pollTimeout = d }
}

// WithTicketHost sets the DBM ticket host for building ticket detail URLs.
func WithTicketHost(host string) Option {
	return func(p *dbmRedisPlugin) { p.ticketHost = strings.TrimRight(host, "/") }
}

// WithSpecPresets injects spec preset mappings from config.
func WithSpecPresets(presets map[string]SpecPreset) Option {
	return func(p *dbmRedisPlugin) { p.specPresets = presets }
}

// WithDefaults injects default values from config.
func WithDefaults(d Defaults) Option {
	return func(p *dbmRedisPlugin) { p.defaults = d }
}

// New 创建 DBM Redis 插件实例。
func New(dbmClient dbm.RedisClient, logger *zap.Logger, opts ...Option) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}

	p := &dbmRedisPlugin{
		dbmClient:    dbmClient,
		logger:       logger,
		pollInterval: defaultPollInterval,
		pollTimeout:  defaultPollTimeout,
	}
	for _, o := range opts {
		o(p)
	}
	p.BasePlugin = plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeRedis, dbmRedisTemplate(p.specPresets))
	return p
}

func (p *dbmRedisPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	plugin.EnrichDBMCreator(action, config, actx)
}

// Create 创建或导入 DBM Redis 集群。
func (p *dbmRedisPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.getImported(ctx, rawConfig)
	}
	return p.createManaged(ctx, rawConfig)
}

// Delete 删除或解除纳管 DBM Redis 集群。
func (p *dbmRedisPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return nil, nil
	}
	return p.deleteManaged(ctx, rawConfig)
}

// Get 获取 DBM Redis 集群信息。
func (p *dbmRedisPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.getImported(ctx, rawConfig)
	}
	return p.getManaged(ctx, rawConfig)
}

// HealthCheck 检查 DBM Redis 集群健康状态。
func (p *dbmRedisPlugin) HealthCheck(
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

// redisClusterType derives the DBM cluster_type from deployment mode.
func redisClusterType(deploymentMode string) dbm.ClusterType {
	if deploymentMode == deploymentModeCluster {
		return dbm.ClusterTypeTwemproxyRedisInstance
	}
	return dbm.ClusterTypeRedisInstance
}

func (p *dbmRedisPlugin) createManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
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
	if input.DeploymentMode == "" {
		return nil, types.ErrValidation("deployment_mode", "deployment_mode is required")
	}
	if input.ClusterName == "" {
		return nil, types.ErrValidation("cluster_name", "cluster_name is required")
	}
	if len([]rune(strings.TrimSpace(input.Remark))) > 200 {
		return nil, types.ErrValidation("remark", "remark must be at most 200 characters")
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
				ctx,
				input.BkBizID,
				input.ClusterName,
				redisClusterType(input.DeploymentMode),
			)
			if findErr == nil && existingInfo != nil {
				p.logger.Info("found existing cluster via name lookup (idempotency recovery)",
					zap.String("component_id", input.ComponentID),
					zap.String("cluster_id", existingInfo.ClusterID),
					zap.String("cluster_name", input.ClusterName),
				)
				return toOutput(existingInfo, "", ""), nil
			}

			ticketID, err = p.dbmClient.CreateRedis(ctx, params, input.Creator)
			if err != nil {
				return nil, types.ErrInternal(fmt.Errorf("failed to create dbm redis cluster: %w", err))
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
	output := p.ticketPendingOutput(ticketID, input.BkBizID, nil)
	output.Remark = input.Remark
	return output, nil
}

// recoverTicket checks a ticket_id from a previous failed execution.
// Returns the ticket_id if it should be polled, or empty string if a new ticket is needed.
//   - terminated (REVOKED/TERMINATED): ticket was manually cancelled → create new ticket
//   - failed: genuine failure → return ticket_id so pollTicket re-reports the error
//   - succeeded/running/pending: resume polling
func (p *dbmRedisPlugin) recoverTicket(ctx context.Context, ticketID, componentID string) string {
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
func (p *dbmRedisPlugin) ticketPendingOutput(ticketID string, bkBizID int, pollErr error) *types.DBMRedisOutput {
	message := fmt.Sprintf("DBM ticket %s pending approval", ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM ticket %s pending: %s", ticketID, pollErr.Error())
	}
	if tURL := p.ticketURL(ticketID); tURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}
	return &types.DBMRedisOutput{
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

// translateConfig converts user-friendly DBMRedisConfig to DBM API CreateRedisParams.
func (p *dbmRedisPlugin) translateConfig(input *managedCreateInput) (*dbm.CreateRedisParams, error) {
	isCluster := input.DeploymentMode == deploymentModeCluster

	var ticketType dbm.TicketType
	var clusterType dbm.ClusterType
	if isCluster {
		ticketType = "REDIS_CLUSTER_APPLY"
		clusterType = dbm.ClusterTypeTwemproxyRedisInstance
	} else {
		ticketType = "REDIS_INS_APPLY"
		clusterType = dbm.ClusterTypeRedisInstance
	}

	specName := input.Spec
	if specName == "" {
		specName = defaultSpecName
	}
	modeSpec, err := p.resolveModeSpec(specName, input.DeploymentMode)
	if err != nil {
		return nil, err
	}
	resourceSpec := modeSpec.resourceSpec()

	city := input.CityCode
	if city == "" {
		city = defaultCity
	}

	dbVersion := input.DBVersion
	if dbVersion == "" {
		dbVersion = defaultDBVersion
	}

	proxyPort := p.defaults.ProxyPort
	if proxyPort == 0 {
		proxyPort = 50000
	}

	ipSource := p.defaults.IPSource
	if ipSource == "" {
		ipSource = "resource_pool"
	}

	// disaster_tolerance_level 用户不填时优先取平台配置默认值，
	// 极端场景下回退到 CROS_SUBZONE（跨园区，园区由 DBM 随机分配 sub_zone_ids）。
	disasterToleranceLevel := strings.TrimSpace(input.DisasterToleranceLevel)
	if disasterToleranceLevel == "" {
		disasterToleranceLevel = p.defaults.DisasterToleranceLevel
	}
	if disasterToleranceLevel == "" {
		disasterToleranceLevel = defaultDisasterToleranceLevel
	}

	enrichResourceSpec(resourceSpec, city, disasterToleranceLevel)

	// cluster_shard_num 仅对 cluster 模式生效；用户传入值优先，缺省时回退到 4。
	// master_slave 模式（REDIS_INS_APPLY）不携带该字段，避免误导 DBM 或触发校验歧义。
	var clusterShardNum int
	if isCluster {
		clusterShardNum = input.ClusterShardNum
		if clusterShardNum <= 0 {
			clusterShardNum = 4
		}
	}

	params := &dbm.CreateRedisParams{
		BkBizID:                input.BkBizID,
		TicketType:             ticketType,
		BkCloudID:              input.BkCloudID,
		DBAppAbbr:              input.DBAppAbbr,
		ClusterName:            input.ClusterName,
		ClusterAlias:           input.ClusterName,
		ClusterType:            clusterType,
		DBVersion:              dbVersion,
		ProxyPort:              proxyPort,
		ProxyPwd:               input.ProxyPwd,
		CityCode:               city,
		DisasterToleranceLevel: disasterToleranceLevel,
		ClusterShardNum:        clusterShardNum,
		IPSource:               dbm.IPSource(ipSource),
		ResourceSpec:           resourceSpec,
		Remark:                 input.Remark,
		IgnoreDuplication:      p.defaults.IgnoreDuplication,
		// 对齐 DBM 建单表单：即便当前平台不使用该字段，也要携带空 map，
		// 避免 DBM 侧对 nil 与 {} 做差异化解析。
		RequestConfig:  map[string]any{},
		IdempotencyKey: input.ComponentID,
	}

	if !isCluster {
		databases := input.Databases
		if databases == 0 {
			databases = defaultDatabases
		}
		if databases < minDatabases || databases > maxDatabases {
			return nil, types.ErrValidation(
				"databases",
				fmt.Sprintf("databases 须在 %d–%d 范围内（当前=%d）", minDatabases, maxDatabases, databases),
			)
		}
		params.Port = p.defaults.Port
		params.Infos = []dbm.RedisInsInfo{{
			ClusterName: input.ClusterName,
			Databases:   databases,
		}}
	}

	return params, nil
}

func (p *dbmRedisPlugin) resolveModeSpec(specName, deploymentMode string) (ModeSpec, error) {
	if len(p.specPresets) == 0 {
		return ModeSpec{}, types.ErrValidation("spec", "no redis_spec_presets configured")
	}

	preset, ok := p.specPresets[specName]
	if !ok {
		available := make([]string, 0, len(p.specPresets))
		for k := range p.specPresets {
			available = append(available, k)
		}
		return ModeSpec{}, types.ErrValidation("spec", fmt.Sprintf("unknown spec %q, available: %v", specName, available))
	}

	var modeSpec ModeSpec
	if deploymentMode == deploymentModeCluster {
		modeSpec = preset.Cluster
	} else {
		modeSpec = preset.MasterSlave
	}

	if len(modeSpec.resourceSpec()) == 0 {
		return ModeSpec{}, types.ErrValidation("spec",
			fmt.Sprintf("spec %q has no config for deployment_mode %q", specName, deploymentMode))
	}

	return modeSpec, nil
}

// enrichResourceSpec 为 resource_spec 中每个角色组补齐 DBM 建单必需字段：
//
//   - affinity           : 缺省时取顶层 disaster_tolerance_level（用户在 preset 里
//     显式配置的值优先），确保 DBM 侧能确定跨机房/跨园区策略。
//   - location_spec.city : 使用 CLI 传入的 city；不再覆盖已有 sub_zone_ids。
//   - location_spec.sub_zone_ids : 缺省 []（由 DBM 按 affinity 随机分配），若
//     preset 中已配置具体子园区列表则保留。
//
// 函数遍历 resource_spec 中所有已配置的角色组（backend_group、proxy 或未来新增
// 的 sentinel 等），未配置的角色静默跳过，天然兼容不同规格：master_slave 只有
// backend_group、cluster 同时含 backend_group 和 proxy。
func enrichResourceSpec(spec map[string]any, city, affinity string) {
	for _, group := range spec {
		groupMap, ok := group.(map[string]any)
		if !ok {
			continue
		}

		if affinity != "" {
			if _, has := groupMap["affinity"]; !has {
				groupMap["affinity"] = affinity
			}
		}

		var subZoneIDs any = []any{}
		if existing, ok := groupMap["location_spec"].(map[string]any); ok {
			if v, ok := existing["sub_zone_ids"]; ok {
				subZoneIDs = v
			}
		}
		groupMap["location_spec"] = map[string]any{
			"city":         city,
			"sub_zone_ids": subZoneIDs,
		}
	}
}

func (m ModeSpec) resourceSpec() map[string]any {
	result := make(map[string]any, 2)
	if len(m.BackendGroup) > 0 {
		backendGroup := make(map[string]any, len(m.BackendGroup))
		for k, v := range m.BackendGroup {
			backendGroup[k] = v
		}
		result["backend_group"] = backendGroup
	}
	if len(m.Proxy) > 0 {
		proxy := make(map[string]any, len(m.Proxy))
		for k, v := range m.Proxy {
			proxy[k] = v
		}
		result["proxy"] = proxy
	}
	return result
}

func (p *dbmRedisPlugin) deleteManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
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
		disableTicketID, disableErr = p.dbmClient.DisableRedis(ctx, info.ClusterID, creator)
		if disableErr != nil {
			return nil, types.ErrInternal(
				fmt.Errorf("failed to disable dbm redis cluster %s before destroy: %w", info.ClusterID, disableErr),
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
		deleteTicketID, err = p.dbmClient.DeleteRedis(ctx, info.ClusterID, creator)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return nil, nil
			}
			return nil, types.ErrInternal(
				fmt.Errorf("failed to delete dbm redis cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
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
			fmt.Errorf("failed to confirm deletion for dbm redis cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
		)
		return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
	}

	wrappedErr := types.ErrInternal(
		fmt.Errorf("dbm redis cluster %s still exists after delete ticket %s succeeded", info.ClusterID, deleteTicketID),
	)
	return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
}

func (p *dbmRedisPlugin) getManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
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
func (p *dbmRedisPlugin) checkCreateTicketPending(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.DBMRedisOutput, error) {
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
			"create dbm redis cluster",
			fmt.Errorf("dbm ticket %s failed: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	case dbm.TicketStatusTerminated:
		return nil, types.ErrOperationFailed(
			"create dbm redis cluster",
			fmt.Errorf("dbm ticket %s was terminated: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	default:
		bkBizID, _ := rawConfig["bk_biz_id"].(int)
		return p.ticketPendingOutput(ticketID, bkBizID, nil), nil
	}
}

func (p *dbmRedisPlugin) getImported(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	info, ticketID, err := p.resolveImportedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	return toOutput(info, ticketID, p.ticketURL(ticketID)), nil
}

func (p *dbmRedisPlugin) resolveManagedCluster(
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
			clusterType = redisClusterType(config.DeploymentMode)
		}
		info, err := p.dbmClient.FindClusterByName(ctx, config.BkBizID, config.ClusterName, clusterType)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return "", nil, types.ErrResourceNotFound("DBMRedis", config.ComponentID, "")
			}
			return "", nil, types.ErrInternal(
				fmt.Errorf("failed to find cluster by name for component %s: %w", config.ComponentID, err),
			)
		}
		return ticketID, info, nil
	}

	return "", nil, types.ErrResourceNotFound(
		"DBMRedis",
		config.ComponentID,
		"cluster_id or (bk_biz_id + cluster_name) required",
	)
}

func (p *dbmRedisPlugin) resolveImportedCluster(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*dbm.ClusterInfo, string, error) {
	var config types.DBMRedisImportConfig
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

func (p *dbmRedisPlugin) getClusterInfo(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
	info, err := p.dbmClient.GetClusterInfo(ctx, clusterID)
	if err != nil {
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return nil, types.ErrResourceNotFound("DBMRedis", clusterID, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get dbm redis cluster info for %s: %w", clusterID, err))
	}
	return info, nil
}

func (p *dbmRedisPlugin) ticketURL(ticketID string) string {
	if ticketID == "" || p.ticketHost == "" {
		return ""
	}
	return p.ticketHost + "/ticket/" + ticketID
}

func (p *dbmRedisPlugin) pollTicket(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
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

func toOutput(info *dbm.ClusterInfo, ticketID, tURL string) *types.DBMRedisOutput {
	ready := isHealthyClusterStatus(info.Status)
	message := fmt.Sprintf("DBM Redis cluster status is %s", info.Status)
	if ready {
		message = fmt.Sprintf("DBM Redis cluster is healthy: %s", info.Status)
	}

	if tURL != "" && !ready {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}

	return &types.DBMRedisOutput{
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

func (p *dbmRedisPlugin) deletePendingOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string, pollErr error,
) *types.DBMRedisOutput {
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

	message := fmt.Sprintf("DBM Redis %s单据 %s 处理中", action, ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM Redis %s单据 %s 处理中: %s", action, ticketID, pollErr.Error())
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

func (p *dbmRedisPlugin) deleteCompletedOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string,
) *types.DBMRedisOutput {
	output := toOutput(info, deleteTicketID, p.ticketURL(deleteTicketID))
	output.DisableTicketID = disableTicketID
	output.DisableTicketURL = p.ticketURL(disableTicketID)
	output.DeleteTicketID = deleteTicketID
	output.DeleteTicketURL = p.ticketURL(deleteTicketID)
	output.Status = types.UnifiedStatus{
		Ready:   true,
		Phase:   "deleted",
		Message: fmt.Sprintf("DBM Redis 集群已删除 (ticket: %s)", output.DeleteTicketURL),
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
		Message: fmt.Sprintf("DBM Redis cluster status is %s", info.Status),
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
