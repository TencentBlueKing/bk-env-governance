package mysqldbm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

const (
	defaultPollInterval           = 10 * time.Second
	defaultPollTimeout            = 1800 * time.Second
	defaultSpecName               = "standard"
	defaultCity                   = "default"
	fieldCity                     = "city"
	fieldSubZoneIDs               = "sub_zone_ids"
	defaultDisasterToleranceLevel = "NONE"
	disasterCrossSubzone          = "CROS_SUBZONE"
	disasterSameSubzone           = "SAME_SUBZONE"
	disasterCrossRack             = "CROSS_RACK"
)

type dbmMySQLPlugin struct {
	*plugin.BasePlugin
	dbmClient     dbm.MySQLClient
	accountClient dbm.AccountClient
	logger        *zap.Logger
	pollInterval  time.Duration
	pollTimeout   time.Duration
	ticketHost    string
	specPresets   map[string]SpecPreset
	defaults      Defaults
}

// SpecPreset holds resource_spec per deployment mode.
type SpecPreset struct {
	Single map[string]any `mapstructure:"single"`
	HA     map[string]any `mapstructure:"ha"`
}

// Defaults holds default values for fields not exposed in the user InputSchema.
type Defaults struct {
	ClusterCount           int    `mapstructure:"cluster_count"`
	InstNum                int    `mapstructure:"inst_num"`
	Charset                string `mapstructure:"charset"`
	IPSource               string `mapstructure:"ip_source"`
	IgnoreDuplication      bool   `mapstructure:"ignore_duplication"`
	DisasterToleranceLevel string `mapstructure:"disaster_tolerance_level"`
	StartMySQLPortSingle   int    `mapstructure:"start_mysql_port_single"`
	StartMySQLPortHA       int    `mapstructure:"start_mysql_port_ha"`
	StartProxyPort         int    `mapstructure:"start_proxy_port"`
}

type managedCreateInput struct {
	ComponentID string `json:"component_id"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
	types.DBMMySQLConfig
}

type managedRuntimeInput struct {
	ComponentID    string `json:"component_id"`
	ClusterID      string `json:"cluster_id"`
	BkBizID        int    `json:"bk_biz_id"`
	ClusterName    string `json:"cluster_name"`
	ClusterType    string `json:"cluster_type"`
	DBModuleID     int    `json:"db_module_id"`
	DeploymentMode string `json:"deployment_mode"`
	Creator        string `json:"creator,omitempty" mapstructure:"creator"`
}

// Option configures a dbmMySQLPlugin.
type Option func(*dbmMySQLPlugin)

// WithPollInterval sets the polling interval for ticket status checks.
func WithPollInterval(d time.Duration) Option {
	return func(p *dbmMySQLPlugin) { p.pollInterval = d }
}

// WithPollTimeout sets the maximum duration to poll for ticket completion.
func WithPollTimeout(d time.Duration) Option {
	return func(p *dbmMySQLPlugin) { p.pollTimeout = d }
}

// WithTicketHost sets the DBM ticket host for building ticket detail URLs.
func WithTicketHost(host string) Option {
	return func(p *dbmMySQLPlugin) { p.ticketHost = strings.TrimRight(host, "/") }
}

// WithSpecPresets injects spec preset mappings from config.
func WithSpecPresets(presets map[string]SpecPreset) Option {
	return func(p *dbmMySQLPlugin) { p.specPresets = presets }
}

// WithDefaults injects default values from config.
func WithDefaults(d Defaults) Option {
	return func(p *dbmMySQLPlugin) { p.defaults = d }
}

// WithAccountClient injects the DBM account client used by account policy execution.
func WithAccountClient(ac dbm.AccountClient) Option {
	return func(p *dbmMySQLPlugin) { p.accountClient = ac }
}

// New 创建 DBM MySQL 插件实例。
func New(dbmClient dbm.MySQLClient, logger *zap.Logger, opts ...Option) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}

	tmpl := dbmMySQLTemplate()
	p := &dbmMySQLPlugin{
		BasePlugin:   plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeMySQL, tmpl),
		dbmClient:    dbmClient,
		logger:       logger,
		pollInterval: defaultPollInterval,
		pollTimeout:  defaultPollTimeout,
		defaults: Defaults{
			ClusterCount:           1,
			InstNum:                1,
			Charset:                "utf8mb4",
			IPSource:               "resource_pool",
			DisasterToleranceLevel: defaultDisasterToleranceLevel,
			StartMySQLPortSingle:   20000,
			StartMySQLPortHA:       30000,
			StartProxyPort:         50000,
		},
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *dbmMySQLPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	plugin.EnrichDBMCreator(action, config, actx)
}

// Create 创建或导入 DBM MySQL 集群；若携带 _platform 且集群已就绪，则同时按 SubPlan 执行账号操作。
func (p *dbmMySQLPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.withSubPlan(ctx, rawConfig, pc, p.getImported)
	}
	return p.withSubPlan(ctx, rawConfig, pc, p.createManaged)
}

// Update 仅支持 base_op=none：查询集群后执行子资源计划，不支持修改集群基础配置。
func (p *dbmMySQLPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	if pc == nil || (pc.BaseOp != pkgplugin.BaseOpNone && pc.BaseOp != "") {
		return nil, types.ErrValidation("base_op", "不支持修改集群基础配置")
	}
	return p.withSubPlan(ctx, rawConfig, pc, p.getCluster)
}

// Delete 删除或解除纳管 DBM MySQL 集群。
// 纳管实例删除不调用 DBM；托管实例若携带 SubPlan，先回收全部账号再提交集群销毁单据。
func (p *dbmMySQLPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return nil, nil
	}
	var subPlan []pkgplugin.SubOp
	if pc != nil {
		subPlan = pc.SubPlan
	}
	return p.deleteManaged(ctx, rawConfig, subPlan)
}

// Get 获取 DBM MySQL 集群信息；若携带 _platform 且集群已就绪，则执行或恢复 pending 的账号操作。
func (p *dbmMySQLPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	return p.withSubPlan(ctx, rawConfig, pc, p.getCluster)
}

func (p *dbmMySQLPlugin) getCluster(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if getInstanceType(rawConfig) == string(types.InstanceTypeImported) {
		return p.getImported(ctx, rawConfig)
	}
	return p.getManaged(ctx, rawConfig)
}

// withSubPlan 执行集群操作；携带 SubPlan 且集群已就绪时，再按 SubPlan 执行账号操作。
func (p *dbmMySQLPlugin) withSubPlan(
	ctx context.Context,
	rawConfig map[string]interface{},
	pc *pkgplugin.PlatformContext,
	clusterOp func(context.Context, map[string]interface{}) (interface{}, error),
) (interface{}, error) {
	output, err := clusterOp(ctx, rawConfig)
	if err != nil || pc == nil || len(pc.SubPlan) == 0 {
		return output, err
	}
	if out, ok := output.(*types.DBMMySQLOutput); ok && out != nil && out.Status.Ready {
		out.SubResults = p.executeAccountSubPlan(ctx, rawConfig, out, pc.SubPlan)
	}
	return output, nil
}

func platformContext(rawConfig map[string]interface{}) (*pkgplugin.PlatformContext, error) {
	pc, err := pkgplugin.PlatformContextFromConfig(rawConfig)
	if err != nil {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyPlatform, err.Error())
	}
	return pc, nil
}

// HealthCheck 检查 DBM MySQL 集群健康状态。
func (p *dbmMySQLPlugin) HealthCheck(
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

// mysqlClusterType derives the DBM cluster_type from deployment mode.
func mysqlClusterType(deploymentMode string) dbm.ClusterType {
	if deploymentMode == "ha" {
		return dbm.ClusterTypeTenDBHA
	}
	return dbm.ClusterTypeTenDBSingle
}

func (p *dbmMySQLPlugin) createManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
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
	if input.DBModuleID == 0 {
		return nil, types.ErrValidation("db_module_id", "db_module_id is required")
	}
	if input.ClusterName == "" {
		return nil, types.ErrValidation("cluster_name", "cluster_name is required")
	}
	if input.Port != 0 && (input.Port < 1024 || input.Port > 65535) {
		return nil, types.ErrValidation("port", "port must be between 1024 and 65535")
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
			existingInfo, findErr := p.dbmClient.FindMySQLCluster(
				ctx,
				input.BkBizID,
				input.ClusterName,
				mysqlClusterType(input.DeploymentMode),
				input.DBModuleID,
			)
			if findErr == nil && existingInfo != nil {
				p.logger.Info("found existing cluster via db module lookup (idempotency recovery)",
					zap.String("component_id", input.ComponentID),
					zap.String("cluster_id", existingInfo.ClusterID),
					zap.String("cluster_name", input.ClusterName),
					zap.Int("db_module_id", input.DBModuleID),
				)
				return toOutput(existingInfo, "", ""), nil
			}

			ticketID, err = p.dbmClient.CreateMySQL(ctx, params, input.Creator)
			if err != nil {
				return nil, types.ErrInternal(fmt.Errorf("failed to create dbm mysql cluster: %w", err))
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

// lookupCreateTicketID 查找创建工单 ID：优先取配置顶层 ticket_id，其次按幂等键查询。
// 幂等键索引是 platform-plugin 的进程内缓存，重启或多副本时必然查不到；配置里的
// ticket_id 由任务层从 output_values 回注，是跨进程可靠的来源，因此必须优先。
func (p *dbmMySQLPlugin) lookupCreateTicketID(
	ctx context.Context, rawConfig map[string]interface{}, componentID string,
) (string, error) {
	if ticketID, ok := rawConfig["ticket_id"].(string); ok && strings.TrimSpace(ticketID) != "" {
		return strings.TrimSpace(ticketID), nil
	}
	if strings.TrimSpace(componentID) == "" {
		return "", dbm.ErrTicketNotFound
	}
	return p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, componentID)
}

// recoverTicket checks a ticket_id from a previous failed execution.
// Returns the ticket_id if it should be polled, or empty string if a new ticket is needed.
//   - terminated (REVOKED/TERMINATED): ticket was manually cancelled → create new ticket
//   - failed: genuine failure → return ticket_id so pollTicket re-reports the error
//   - succeeded/running/pending: resume polling
func (p *dbmMySQLPlugin) recoverTicket(ctx context.Context, ticketID, componentID string) string {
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
func (p *dbmMySQLPlugin) ticketPendingOutput(ticketID string, bkBizID int, pollErr error) *types.DBMMySQLOutput {
	message := fmt.Sprintf("DBM ticket %s pending approval", ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM ticket %s pending: %s", ticketID, pollErr.Error())
	}
	if tURL := p.ticketURL(ticketID); tURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}
	return &types.DBMMySQLOutput{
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

// translateConfig converts user-friendly DBMMySQLConfig to DBM API CreateMySQLParams.
func (p *dbmMySQLPlugin) translateConfig(input *managedCreateInput) (*dbm.CreateMySQLParams, error) {
	isHA := input.DeploymentMode == "ha"

	ticketType := dbm.TicketTypeMySQLSingleApply
	if isHA {
		ticketType = dbm.TicketTypeMySQLHAApply
	}

	specName := input.Spec
	if specName == "" {
		specName = defaultSpecName
	}
	resourceSpec, err := p.resolveResourceSpec(specName, input.DeploymentMode)
	if err != nil {
		return nil, err
	}

	city := input.City
	if city == "" {
		city = defaultCity
	}

	disasterToleranceLevel, err := resolveDisasterToleranceLevel(
		input.DisasterToleranceLevel,
		p.defaults.DisasterToleranceLevel,
	)
	if err != nil {
		return nil, err
	}
	if err := validateSubZoneIDs(disasterToleranceLevel, input.SubZoneIDs); err != nil {
		return nil, err
	}

	setLocationInResourceSpec(resourceSpec, city, input.SubZoneIDs, disasterToleranceLevel)

	startMySQLPort := p.defaults.StartMySQLPortSingle
	startProxyPort := 0
	if isHA {
		startMySQLPort = p.defaults.StartMySQLPortHA
		startProxyPort = p.defaults.StartProxyPort
		if input.MySQLPort != 0 {
			if input.MySQLPort < 1024 || input.MySQLPort > 65535 {
				return nil, types.ErrValidation("mysql_port", "mysql_port must be between 1024 and 65535")
			}
			startMySQLPort = input.MySQLPort
		}
	}
	if input.Port > 0 {
		if isHA {
			startProxyPort = input.Port
		} else {
			startMySQLPort = input.Port
		}
	}

	return &dbm.CreateMySQLParams{
		BkBizID:                input.BkBizID,
		TicketType:             ticketType,
		BkCloudID:              input.BkCloudID,
		DBModuleID:             input.DBModuleID,
		CityCode:               city,
		ClusterCount:           p.defaults.ClusterCount,
		InstNum:                p.defaults.InstNum,
		IPSource:               dbm.IPSource(p.defaults.IPSource),
		ResourceSpec:           resourceSpec,
		Domains:                []dbm.DomainKey{{Key: input.ClusterName}},
		StartMySQLPort:         startMySQLPort,
		StartProxyPort:         startProxyPort,
		DisasterToleranceLevel: disasterToleranceLevel,
		IgnoreDuplication:      p.defaults.IgnoreDuplication,
		Charset:                p.defaults.Charset,
		IdempotencyKey:         input.ComponentID,
	}, nil
}

func (p *dbmMySQLPlugin) resolveResourceSpec(specName, deploymentMode string) (map[string]any, error) {
	if len(p.specPresets) == 0 {
		return nil, types.ErrValidation("spec", "no spec_presets configured")
	}

	preset, ok := p.specPresets[specName]
	if !ok {
		available := make([]string, 0, len(p.specPresets))
		for k := range p.specPresets {
			available = append(available, k)
		}
		return nil, types.ErrValidation("spec", fmt.Sprintf("unknown spec %q, available: %v", specName, available))
	}

	var raw map[string]any
	if deploymentMode == "ha" {
		raw = preset.HA
	} else {
		raw = preset.Single
	}

	if len(raw) == 0 {
		return nil, types.ErrValidation(
			"spec",
			fmt.Sprintf("spec %q has no config for deployment_mode %q", specName, deploymentMode),
		)
	}

	return cloneResourceSpec(raw), nil
}

// cloneResourceSpec 浅拷贝顶层角色组，避免建单时改写共享 spec_presets。
func cloneResourceSpec(raw map[string]any) map[string]any {
	result := make(map[string]any, len(raw))
	for k, v := range raw {
		group, ok := v.(map[string]any)
		if !ok {
			result[k] = v
			continue
		}
		copied := make(map[string]any, len(group))
		for gk, gv := range group {
			copied[gk] = gv
		}
		result[k] = copied
	}
	return result
}

// setLocationInResourceSpec 为 resource_spec 中每个角色组合并写入 city、sub_zone_ids 与 affinity。
// affinity 缺省取顶层 disaster_tolerance_level；preset 里已写的值优先。
// 未指定园区时写入空数组，由 DBM 按 affinity 分配。
func setLocationInResourceSpec(spec map[string]any, city string, subZoneIDs []int, affinity string) {
	zones := make([]any, 0, len(subZoneIDs))
	for _, id := range subZoneIDs {
		zones = append(zones, id)
	}
	for _, key := range []string{"backend", "backend_group", "proxy"} {
		group, ok := spec[key]
		if !ok {
			continue
		}
		groupMap, ok := group.(map[string]any)
		if !ok {
			continue
		}
		if affinity != "" {
			if _, has := groupMap["affinity"]; !has {
				groupMap["affinity"] = affinity
			}
		}
		groupMap["location_spec"] = map[string]any{
			fieldCity:       city,
			fieldSubZoneIDs: zones,
		}
	}
}

func resolveDisasterToleranceLevel(userValue, defaultValue string) (string, error) {
	level := strings.TrimSpace(userValue)
	if level == "" {
		level = strings.TrimSpace(defaultValue)
	}
	if level == "" {
		level = defaultDisasterToleranceLevel
	}
	switch level {
	case defaultDisasterToleranceLevel, disasterCrossSubzone, disasterSameSubzone, disasterCrossRack:
		return level, nil
	default:
		return "", types.ErrValidation(
			"disaster_tolerance_level",
			fmt.Sprintf("unsupported disaster_tolerance_level %q", level),
		)
	}
}

func validateSubZoneIDs(disasterToleranceLevel string, subZoneIDs []int) error {
	if disasterToleranceLevel == disasterSameSubzone && len(subZoneIDs) == 0 {
		return types.ErrValidation("sub_zone_ids", "sub_zone_ids is required for specified-zone disaster tolerance")
	}
	for _, id := range subZoneIDs {
		if id <= 0 {
			return types.ErrValidation("sub_zone_ids", "sub_zone_ids must contain positive integers")
		}
	}
	return nil
}

// deleteManaged 携带 SubPlan 时先回收账号，账号全部回收完成后再销毁集群；集群已不存在时仅回收账号。
func (p *dbmMySQLPlugin) deleteManaged(
	ctx context.Context,
	rawConfig map[string]interface{},
	subPlan []pkgplugin.SubOp,
) (interface{}, error) {
	ticketID, info, err := p.resolveManagedCluster(ctx, rawConfig)
	var pluginErr *types.PluginError
	clusterGone := errors.As(err, &pluginErr) && pluginErr.Code == types.ErrCodeResourceNotFound
	if err != nil && !clusterGone {
		return nil, err
	}

	if clusterGone {
		if len(subPlan) == 0 {
			return nil, nil
		}
		return &types.DBMMySQLOutput{
			Status: types.UnifiedStatus{
				Ready:   true,
				Phase:   "deleted",
				Message: "DBM MySQL 集群不存在，已处理账号回收",
			},
			SubResults: p.executeAccountSubPlan(ctx, rawConfig, nil, subPlan),
		}, nil
	}

	var subResults []pkgplugin.SubResult
	if len(subPlan) > 0 {
		clusterOut := toOutput(info, ticketID, p.ticketURL(ticketID))
		subResults = p.executeAccountSubPlan(ctx, rawConfig, clusterOut, subPlan)
		if slices.ContainsFunc(subResults, func(r pkgplugin.SubResult) bool { return r.State != pkgplugin.SubStateDone }) {
			clusterOut.SubResults = subResults
			return clusterOut, nil
		}
	}

	out, err := p.destroyCluster(ctx, extractCreator(rawConfig), ticketID, info)
	if out == nil && (err != nil || len(subResults) == 0) {
		return nil, err
	}
	if out == nil {
		out = p.deleteCompletedOutput(info, "", "")
	}
	out.SubResults = subResults
	return out, err
}

// destroyCluster 下线并销毁集群；集群已不存在时返回 nil 输出。
func (p *dbmMySQLPlugin) destroyCluster(
	ctx context.Context,
	creator string,
	ticketID string,
	info *dbm.ClusterInfo,
) (*types.DBMMySQLOutput, error) {
	// BUG-9 fix: DBM requires online clusters to be disabled before destroy.
	// Check cluster phase and submit DISABLE ticket first if needed.
	var (
		disableTicketID string
		disableErr      error
	)
	if isOnlinePhase(info.Status) {
		p.logger.Info("cluster is online, disabling before destroy",
			zap.String("cluster_id", info.ClusterID),
			zap.String("phase", info.Status),
		)
		disableTicketID, disableErr = p.dbmClient.DisableMySQL(ctx, info.ClusterID, creator)
		if disableErr != nil {
			if isAlreadyOfflineDisableError(disableErr) {
				p.logger.Info("cluster disable skipped because dbm reports it is already offline",
					zap.String("cluster_id", info.ClusterID),
					zap.Error(disableErr),
				)
			} else {
				return nil, types.ErrInternal(
					fmt.Errorf("failed to disable dbm mysql cluster %s before destroy: %w", info.ClusterID, disableErr),
				)
			}
		}
		if disableTicketID != "" {
			if _, pollErr := p.pollTicket(ctx, disableTicketID); pollErr != nil {
				return p.deletePendingOutput(info, disableTicketID, "", pollErr), pollErr
			}
			p.logger.Info("cluster disabled successfully, proceeding to destroy",
				zap.String("cluster_id", info.ClusterID),
				zap.String("disable_ticket_id", disableTicketID),
			)
		} else if disableErr == nil {
			p.logger.Info("cluster disabled successfully, proceeding to destroy",
				zap.String("cluster_id", info.ClusterID),
			)
		}
	}

	deleteTicketID, err := p.dbmClient.GetDeleteTicketIDByClusterID(ctx, info.ClusterID)
	switch {
	case err == nil:
	case errors.Is(err, dbm.ErrTicketNotFound):
		deleteTicketID, err = p.dbmClient.DeleteMySQL(ctx, info.ClusterID, creator)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return nil, nil
			}
			return nil, types.ErrInternal(
				fmt.Errorf("failed to delete dbm mysql cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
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
			fmt.Errorf("failed to confirm deletion for dbm mysql cluster %s from ticket %s: %w", info.ClusterID, ticketID, err),
		)
		return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
	}

	wrappedErr := types.ErrInternal(
		fmt.Errorf("dbm mysql cluster %s still exists after delete ticket %s succeeded", info.ClusterID, deleteTicketID),
	)
	return p.deletePendingOutput(info, disableTicketID, deleteTicketID, wrappedErr), wrappedErr
}

func (p *dbmMySQLPlugin) getManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// Before querying the cluster, check if the create ticket has succeeded.
	// Pending 工单不得按 cluster_name 回退，避免同名集群误绑。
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
func (p *dbmMySQLPlugin) checkCreateTicketPending(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.DBMMySQLOutput, error) {
	componentID, _ := rawConfig["component_id"].(string)
	ticketID, err := p.lookupCreateTicketID(ctx, rawConfig, componentID)
	switch {
	case errors.Is(err, dbm.ErrTicketNotFound):
		// 不在创建流程中，可以直接查集群
		return nil, nil
	case err != nil:
		return nil, types.ErrInternal(fmt.Errorf("failed to query create ticket for component %s: %w", componentID, err))
	case ticketID == "":
		return nil, nil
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
		// Ticket succeeded, safe to query cluster
		return nil, nil
	case dbm.TicketStatusFailed:
		return nil, types.ErrOperationFailed(
			"create dbm mysql cluster",
			fmt.Errorf("dbm ticket %s failed: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	case dbm.TicketStatusTerminated:
		return nil, types.ErrOperationFailed(
			"create dbm mysql cluster",
			fmt.Errorf("dbm ticket %s was terminated: %s (ticket: %s)", ticketID, status.Message, p.ticketURL(ticketID)),
		)
	default:
		// Pending/running — return not-ready, wait for ticket to complete
		bkBizID, _ := rawConfig["bk_biz_id"].(int)
		return p.ticketPendingOutput(ticketID, bkBizID, nil), nil
	}
}

func (p *dbmMySQLPlugin) getImported(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	info, ticketID, err := p.resolveImportedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}

	return toOutput(info, ticketID, p.ticketURL(ticketID)), nil
}

func (p *dbmMySQLPlugin) resolveManagedCluster(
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

	ticketID, ticketErr := p.lookupCreateTicketID(ctx, rawConfig, config.ComponentID)
	if errors.Is(ticketErr, dbm.ErrTicketNotFound) {
		ticketID = ""
		ticketErr = nil
	}
	if ticketErr != nil {
		return "", nil, types.ErrInternal(
			fmt.Errorf("failed to query create ticket for component %s: %w", config.ComponentID, ticketErr),
		)
	}

	if config.ClusterID != "" {
		info, err := p.getClusterInfo(ctx, config.ClusterID)
		if err != nil {
			return "", nil, err
		}
		return ticketID, info, nil
	}

	if config.BkBizID > 0 && config.ClusterName != "" {
		clusterType := dbm.ClusterType(config.ClusterType)
		if clusterType == "" {
			clusterType = mysqlClusterType(config.DeploymentMode)
		}
		info, err := p.dbmClient.FindMySQLCluster(
			ctx, config.BkBizID, config.ClusterName, clusterType, config.DBModuleID,
		)
		if err != nil {
			if errors.Is(err, dbm.ErrClusterNotFound) {
				return "", nil, types.ErrResourceNotFound("DBMMySQL", config.ComponentID, "")
			}
			return "", nil, types.ErrInternal(
				fmt.Errorf("failed to find cluster by cluster_name for component %s: %w", config.ComponentID, err),
			)
		}
		return ticketID, info, nil
	}

	return "", nil, types.ErrResourceNotFound(
		"DBMMySQL",
		config.ComponentID,
		"cluster_id or (bk_biz_id + cluster_name) required",
	)
}

func (p *dbmMySQLPlugin) resolveImportedCluster(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*dbm.ClusterInfo, string, error) {
	var config types.DBMMySQLImportConfig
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

func (p *dbmMySQLPlugin) getClusterInfo(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
	info, err := p.dbmClient.GetClusterInfo(ctx, clusterID)
	if err != nil {
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return nil, types.ErrResourceNotFound("DBMMySQL", clusterID, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get dbm mysql cluster info for %s: %w", clusterID, err))
	}

	return info, nil
}

func (p *dbmMySQLPlugin) ticketURL(ticketID string) string {
	if ticketID == "" || p.ticketHost == "" {
		return ""
	}
	return p.ticketHost + "/ticket/" + ticketID
}

func (p *dbmMySQLPlugin) pollTicket(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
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
	case "available", "running", "ready", "normal":
		return true
	default:
		return false
	}
}

// isOnlinePhase checks if a cluster is in an online/active phase that requires
// DISABLE before DESTROY per DBM API requirements.
func isOnlinePhase(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "online", "running", "available", "normal", "ready":
		return true
	default:
		return false
	}
}

func isAlreadyOfflineDisableError(err error) bool {
	if err == nil {
		return false
	}

	normalized := strings.ToLower(strings.Join(strings.Fields(err.Error()), ""))
	return strings.Contains(normalized, "offline--->offlineisinvalid")
}

func toOutput(info *dbm.ClusterInfo, ticketID, tURL string) *types.DBMMySQLOutput {
	ready := isHealthyClusterStatus(info.Status)
	message := fmt.Sprintf("DBM MySQL cluster status is %s", info.Status)
	if ready {
		message = fmt.Sprintf("DBM MySQL cluster is healthy: %s", info.Status)
	}

	if tURL != "" && !ready {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}

	return &types.DBMMySQLOutput{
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

func (p *dbmMySQLPlugin) deletePendingOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string, pollErr error,
) *types.DBMMySQLOutput {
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

	message := fmt.Sprintf("DBM MySQL %s单据 %s 处理中", action, ticketID)
	if pollErr != nil {
		message = fmt.Sprintf("DBM MySQL %s单据 %s 处理中: %s", action, ticketID, pollErr.Error())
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

func (p *dbmMySQLPlugin) deleteCompletedOutput(
	info *dbm.ClusterInfo, disableTicketID, deleteTicketID string,
) *types.DBMMySQLOutput {
	output := toOutput(info, deleteTicketID, p.ticketURL(deleteTicketID))
	output.DisableTicketID = disableTicketID
	output.DisableTicketURL = p.ticketURL(disableTicketID)
	output.DeleteTicketID = deleteTicketID
	output.DeleteTicketURL = p.ticketURL(deleteTicketID)
	output.Status = types.UnifiedStatus{
		Ready:   true,
		Phase:   "deleted",
		Message: fmt.Sprintf("DBM MySQL 集群已删除 (ticket: %s)", output.DeleteTicketURL),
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
		Message: fmt.Sprintf("DBM MySQL cluster status is %s", info.Status),
		Details: map[string]string{
			"cluster_id": info.ClusterID,
			"domain":     info.Domain,
			"phase":      info.Status,
		},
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
