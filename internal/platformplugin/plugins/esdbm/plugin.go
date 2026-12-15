// Package esdbm 提供 DBM Elasticsearch 组件插件实现。
package esdbm

import (
	"context"
	"errors"
	"fmt"
	"sort"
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
	defaultDBVersion    = "7.14.2"
	customSpecName      = "__custom__"
	// maxPollErrors 轮询工单状态时允许的连续失败次数。
	maxPollErrors = 3
)

var supportedDBVersions = map[string]struct{}{
	"7.10.2": {},
	"7.14.2": {},
	"8.15.1": {},
	"9.4.3":  {},
}

type dbmESPlugin struct {
	*plugin.BasePlugin
	dbmClient    dbm.ESClient
	logger       *zap.Logger
	pollInterval time.Duration
	pollTimeout  time.Duration
	ticketHost   string
	specPresets  map[string]SpecPreset
	defaults     Defaults
}

// SpecPreset 描述 ES 各节点角色的资源规格。
type SpecPreset struct {
	Name        string
	Description string
	Master      map[string]any
	Hot         map[string]any
	Cold        map[string]any
	Client      map[string]any
}

// Defaults 描述不在 InputSchema 中暴露的默认值。
type Defaults struct {
	HTTPPort          int
	IPSource          string
	IgnoreDuplication bool
}

type managedCreateInput struct {
	ComponentID string `json:"component_id"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
	types.DBMESConfig
}

type managedRuntimeInput struct {
	ComponentID string `json:"component_id"`
	ClusterID   string `json:"cluster_id"`
	BkBizID     int    `json:"bk_biz_id"`
	ClusterName string `json:"cluster_name"`
	Creator     string `json:"creator,omitempty" mapstructure:"creator"`
}

// Option 配置 ES 插件。
type Option func(*dbmESPlugin)

// WithPollInterval 设置 DBM 工单状态轮询间隔。
func WithPollInterval(d time.Duration) Option {
	return func(p *dbmESPlugin) { p.pollInterval = d }
}

// WithPollTimeout 设置 DBM 工单状态轮询超时时间。
func WithPollTimeout(d time.Duration) Option {
	return func(p *dbmESPlugin) { p.pollTimeout = d }
}

// WithTicketHost 设置用于拼接工单详情链接的 DBM 基础地址。
func WithTicketHost(host string) Option {
	return func(p *dbmESPlugin) { p.ticketHost = strings.TrimRight(host, "/") }
}

// WithSpecPresets 设置 ES 资源规格预设。
func WithSpecPresets(presets map[string]SpecPreset) Option {
	return func(p *dbmESPlugin) { p.specPresets = presets }
}

// WithDefaults 设置 ES 建单默认值。
func WithDefaults(defaults Defaults) Option {
	return func(p *dbmESPlugin) { p.defaults = defaults }
}

// New 创建 DBM ES 插件。
func New(dbmClient dbm.ESClient, logger *zap.Logger, opts ...Option) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}
	p := &dbmESPlugin{
		dbmClient:    dbmClient,
		logger:       logger,
		pollInterval: defaultPollInterval,
		pollTimeout:  defaultPollTimeout,
		defaults: Defaults{
			HTTPPort: 9200,
			IPSource: "resource_pool",
		},
	}
	for _, opt := range opts {
		opt(p)
	}
	p.BasePlugin = plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeES, dbmESTemplate(p.specPresets))
	return p
}

func (p *dbmESPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	plugin.EnrichDBMCreator(action, config, actx)
}

func (p *dbmESPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var input managedCreateInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}
	if err := validateCreateInput(&input); err != nil {
		return nil, err
	}

	ticketID := ""
	if previous, _ := rawConfig["ticket_id"].(string); previous != "" {
		ticketID = p.recoverTicket(ctx, previous)
	}
	if ticketID == "" {
		params, err := p.buildCreateESParams(&input)
		if err != nil {
			return nil, err
		}
		ticketID, err = p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, input.ComponentID)
		switch {
		case err == nil:
		case errors.Is(err, dbm.ErrTicketNotFound):
			existing, findErr := p.dbmClient.FindClusterByName(
				ctx, input.BkBizID, input.ClusterName, dbm.ClusterTypeES,
			)
			if findErr == nil && existing != nil {
				p.logger.Info("found existing es cluster via name lookup (idempotency recovery)",
					zap.String("component_id", input.ComponentID),
					zap.String("cluster_id", existing.ClusterID),
					zap.String("cluster_name", input.ClusterName),
				)
				return toOutput(existing, "", ""), nil
			}
			ticketID, err = p.dbmClient.CreateES(ctx, params, input.Creator)
			if err != nil {
				return nil, types.ErrInternal(fmt.Errorf("failed to create dbm es cluster: %w", err))
			}
		default:
			return nil, types.ErrInternal(fmt.Errorf("failed to query create ticket by idempotency key: %w", err))
		}
	}
	p.logger.Info("DBM ES ticket ready, returning for action-layer polling",
		zap.String("component_id", input.ComponentID),
		zap.String("ticket_id", ticketID),
		zap.String("ticket_url", p.ticketURL(ticketID)),
	)
	output := p.ticketPendingOutput(ticketID, input.BkBizID)
	output.Remark = input.Remark
	return output, nil
}

func validateCreateInput(input *managedCreateInput) error {
	switch {
	case input.ComponentID == "":
		return types.ErrValidation("component_id", "component_id is required")
	case input.BkBizID == 0:
		return types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	case strings.TrimSpace(input.ClusterName) == "":
		return types.ErrValidation("cluster_name", "cluster_name is required")
	case strings.TrimSpace(input.DBAppAbbr) == "":
		return types.ErrValidation("db_app_abbr", "db_app_abbr is required")
	}
	if input.DBVersion != "" {
		if _, ok := supportedDBVersions[input.DBVersion]; !ok {
			return types.ErrValidation("db_version", "unsupported db_version")
		}
	}
	return nil
}

func (p *dbmESPlugin) buildCreateESParams(input *managedCreateInput) (*dbm.CreateESParams, error) {
	resourceSpec, err := p.resolveResourceSpec(input)
	if err != nil {
		return nil, err
	}
	setCityInResourceSpec(resourceSpec, input.CityCode)
	version := input.DBVersion
	if version == "" {
		version = defaultDBVersion
	}
	return &dbm.CreateESParams{
		BkBizID:           input.BkBizID,
		TicketType:        dbm.TicketTypeESApply,
		BkCloudID:         input.BkCloudID,
		DBAppAbbr:         input.DBAppAbbr,
		ClusterName:       input.ClusterName,
		ClusterAlias:      input.ClusterName,
		DBVersion:         version,
		HTTPPort:          p.defaults.HTTPPort,
		CityCode:          input.CityCode,
		IPSource:          dbm.IPSource(p.defaults.IPSource),
		ResourceSpec:      resourceSpec,
		Remark:            input.Remark,
		IgnoreDuplication: p.defaults.IgnoreDuplication,
		IdempotencyKey:    input.ComponentID,
	}, nil
}

func (p *dbmESPlugin) resolveResourceSpec(input *managedCreateInput) (map[string]any, error) {
	if input.Spec == customSpecName {
		spec, err := buildCustomResourceSpec(input)
		if err != nil {
			return nil, err
		}
		if err := validateESResourceSpec(spec); err != nil {
			return nil, err
		}
		return spec, nil
	}
	if len(p.specPresets) == 0 {
		return nil, types.ErrValidation("spec", "no es spec_presets configured")
	}
	specName := input.Spec
	if specName == "" {
		specName = firstPresetName(p.specPresets)
	}
	preset, ok := p.specPresets[specName]
	if !ok {
		names := make([]string, 0, len(p.specPresets))
		for name := range p.specPresets {
			names = append(names, name)
		}
		sort.Strings(names)
		return nil, types.ErrValidation("spec", fmt.Sprintf("unknown spec %q, available: %v", specName, names))
	}
	spec := map[string]any{}
	addRole(spec, "master", preset.Master)
	addRole(spec, "hot", preset.Hot)
	addRole(spec, "cold", preset.Cold)
	addRole(spec, "client", preset.Client)
	if err := validateESResourceSpec(spec); err != nil {
		return nil, err
	}
	return spec, nil
}

func buildCustomResourceSpec(input *managedCreateInput) (map[string]any, error) {
	spec := map[string]any{}
	roles := []struct {
		name   string
		specID int
		count  int
	}{
		{name: "master", specID: input.MasterSpecID, count: input.MasterCount},
		{name: "hot", specID: input.HotSpecID, count: input.HotCount},
		{name: "cold", specID: input.ColdSpecID, count: input.ColdCount},
		{name: "client", specID: input.ClientSpecID, count: input.ClientCount},
	}
	for _, role := range roles {
		if role.count <= 0 {
			continue
		}
		if role.specID <= 0 {
			return nil, types.ErrValidation(role.name+"_spec_id", role.name+"_spec_id is required when count > 0")
		}
		spec[role.name] = map[string]any{"spec_id": role.specID, "count": role.count}
	}
	return spec, nil
}

func validateESResourceSpec(spec map[string]any) error {
	masterCount := roleCount(spec, "master")
	if masterCount < 3 || masterCount%2 == 0 {
		return types.ErrValidation("master", "master count must be at least 3 and odd")
	}
	if roleCount(spec, "hot")+roleCount(spec, "cold") < 1 {
		return types.ErrValidation("hot/cold", "at least one hot or cold node is required")
	}
	return nil
}

func addRole(target map[string]any, name string, role map[string]any) {
	if len(role) == 0 || intValue(role["count"]) <= 0 {
		return
	}
	clone := make(map[string]any, len(role))
	for key, value := range role {
		clone[key] = value
	}
	target[name] = clone
}

func roleCount(spec map[string]any, role string) int {
	value, ok := spec[role].(map[string]any)
	if !ok {
		return 0
	}
	return intValue(value["count"])
}

func intValue(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func setCityInResourceSpec(spec map[string]any, city string) {
	for _, role := range []string{"master", "hot", "cold", "client"} {
		if group, ok := spec[role].(map[string]any); ok {
			group["location_spec"] = map[string]any{"city": city, "sub_zone_ids": []any{}}
		}
	}
}

func firstPresetName(presets map[string]SpecPreset) string {
	names := make([]string, 0, len(presets))
	for name := range presets {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// recoverTicket 复用上一次执行残留的 ticket_id：已被人工撤单（TERMINATED）或状态不可知时
// 返回空串，让调用方走幂等键查询/重新建单。
func (p *dbmESPlugin) recoverTicket(ctx context.Context, ticketID string) string {
	status, err := p.dbmClient.GetTicketStatus(ctx, ticketID)
	if err != nil {
		p.logger.Warn("failed to check previous es ticket status, falling back to idempotency lookup",
			zap.String("ticket_id", ticketID), zap.Error(err))
		return ""
	}
	if status.Status == dbm.TicketStatusTerminated {
		p.logger.Info("previous es ticket was terminated, will create a new one",
			zap.String("ticket_id", ticketID), zap.String("message", status.Message))
		return ""
	}
	return ticketID
}

func (p *dbmESPlugin) ticketPendingOutput(ticketID string, bkBizID int) *types.DBMESOutput {
	return &types.DBMESOutput{
		TicketID:  ticketID,
		TicketURL: p.ticketURL(ticketID),
		BkBizID:   bkBizID,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "creating",
			Message: fmt.Sprintf("DBM ticket %s pending approval", ticketID),
		},
	}
}

func (p *dbmESPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	creator := extractCreator(rawConfig)
	_, info, err := p.resolveManagedCluster(ctx, rawConfig)
	if err != nil {
		var pluginErr *types.PluginError
		if errors.As(err, &pluginErr) && pluginErr.Code == types.ErrCodeResourceNotFound {
			return nil, nil
		}
		return nil, err
	}

	disableTicketID := ""
	if isOnlinePhase(info.Status) {
		p.logger.Info("es cluster is online, disabling before destroy",
			zap.String("cluster_id", info.ClusterID), zap.String("phase", info.Status))
		disableTicketID, err = p.dbmClient.DisableES(ctx, info.ClusterID, creator)
		if err != nil {
			return nil, types.ErrOperationFailed("disable dbm es cluster", err)
		}
		if _, err = p.pollTicket(ctx, disableTicketID); err != nil {
			return p.deleteOutput(info, disableTicketID, "", false), err
		}
	}

	deleteTicketID, err := p.dbmClient.GetDeleteTicketIDByClusterID(ctx, info.ClusterID)
	if errors.Is(err, dbm.ErrTicketNotFound) {
		deleteTicketID, err = p.dbmClient.DeleteES(ctx, info.ClusterID, creator)
	}
	if err != nil {
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return nil, nil
		}
		return nil, types.ErrOperationFailed("delete dbm es cluster", err)
	}
	if _, err = p.pollTicket(ctx, deleteTicketID); err != nil {
		return p.deleteOutput(info, disableTicketID, deleteTicketID, false), err
	}
	if _, err = p.dbmClient.GetClusterInfo(ctx, info.ClusterID); errors.Is(err, dbm.ErrClusterNotFound) {
		p.logger.Info("es cluster deleted",
			zap.String("cluster_id", info.ClusterID), zap.String("delete_ticket_id", deleteTicketID))
		return p.deleteOutput(info, disableTicketID, deleteTicketID, true), nil
	}
	if err != nil {
		confirmErr := types.ErrInternal(fmt.Errorf("failed to confirm dbm es deletion: %w", err))
		return p.deleteOutput(info, disableTicketID, deleteTicketID, false), confirmErr
	}
	stillExistsErr := types.ErrOperationFailed(
		"delete dbm es cluster",
		fmt.Errorf("cluster %s still exists after delete ticket %s", info.ClusterID, deleteTicketID),
	)
	return p.deleteOutput(info, disableTicketID, deleteTicketID, false), stillExistsErr
}

func (p *dbmESPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pending, err := p.checkCreateTicketPending(ctx, rawConfig)
	if err != nil || pending != nil {
		return pending, err
	}
	ticketID, info, err := p.resolveManagedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	return toOutput(info, ticketID, p.ticketURL(ticketID)), nil
}

func (p *dbmESPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	_, info, err := p.resolveManagedCluster(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	healthy := isOnlinePhase(info.Status)
	status := "unhealthy"
	if healthy {
		status = "healthy"
	}
	return &types.HealthCheckResult{
		Healthy: healthy,
		Status:  status,
		Message: fmt.Sprintf("DBM ES cluster status is %s", info.Status),
		Details: map[string]string{"cluster_id": info.ClusterID, "domain": info.Domain, "phase": info.Status},
	}, nil
}

func (p *dbmESPlugin) checkCreateTicketPending(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.DBMESOutput, error) {
	componentID, _ := rawConfig["component_id"].(string)
	if componentID == "" {
		return nil, nil
	}
	ticketID, err := p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, componentID)
	if errors.Is(err, dbm.ErrTicketNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, types.ErrInternal(err)
	}
	status, err := p.dbmClient.GetTicketStatus(ctx, ticketID)
	if errors.Is(err, dbm.ErrTicketNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, types.ErrInternal(err)
	}
	switch status.Status {
	case dbm.TicketStatusSucceeded:
		return nil, nil
	case dbm.TicketStatusFailed, dbm.TicketStatusTerminated:
		return nil, types.ErrOperationFailed(
			"create dbm es cluster",
			fmt.Errorf("dbm ticket %s failed: %s", ticketID, status.Message),
		)
	default:
		bkBizID := intValue(rawConfig["bk_biz_id"])
		return p.ticketPendingOutput(ticketID, bkBizID), nil
	}
}

func (p *dbmESPlugin) resolveManagedCluster(
	ctx context.Context,
	rawConfig map[string]interface{},
) (string, *dbm.ClusterInfo, error) {
	var input managedRuntimeInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return "", nil, err
	}
	if input.ComponentID == "" {
		return "", nil, types.ErrValidation("component_id", "component_id is required")
	}
	ticketID, _ := p.dbmClient.GetCreateTicketIDByIdempotencyKey(ctx, input.ComponentID)
	if input.ClusterID != "" {
		info, err := p.getClusterInfo(ctx, input.ClusterID)
		return ticketID, info, err
	}
	if input.BkBizID > 0 && input.ClusterName != "" {
		info, err := p.dbmClient.FindClusterByName(ctx, input.BkBizID, input.ClusterName, dbm.ClusterTypeES)
		if errors.Is(err, dbm.ErrClusterNotFound) {
			return "", nil, types.ErrResourceNotFound("DBMES", input.ComponentID, "")
		}
		if err != nil {
			return "", nil, types.ErrInternal(err)
		}
		return ticketID, info, nil
	}
	return "", nil, types.ErrResourceNotFound(
		"DBMES", input.ComponentID, "cluster_id or (bk_biz_id + cluster_name) required",
	)
}

func (p *dbmESPlugin) getClusterInfo(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
	info, err := p.dbmClient.GetClusterInfo(ctx, clusterID)
	if errors.Is(err, dbm.ErrClusterNotFound) {
		return nil, types.ErrResourceNotFound("DBMES", clusterID, "")
	}
	if err != nil {
		return nil, types.ErrInternal(err)
	}
	return info, nil
}

func (p *dbmESPlugin) pollTicket(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
	p.logger.Info("waiting for DBM ES ticket",
		zap.String("ticket_id", ticketID), zap.String("ticket_url", p.ticketURL(ticketID)))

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
			// 工单不存在是确定性错误，直接返回；其余错误按瞬时故障处理，
			// 连续失败达到 maxPollErrors 才放弃，避免单次网络抖动中断长达 30 分钟的轮询。
			if errors.Is(err, dbm.ErrTicketNotFound) {
				return nil, types.ErrResourceNotFound("DBMTicket", ticketID, "")
			}
			consecutiveErrors++
			if consecutiveErrors >= maxPollErrors {
				return nil, types.ErrInternal(
					fmt.Errorf("failed to poll dbm ticket %s after %d attempts: %w", ticketID, consecutiveErrors, err),
				)
			}
			p.logger.Warn("failed to poll dbm es ticket, retrying",
				zap.String("ticket_id", ticketID), zap.Int("attempt", consecutiveErrors), zap.Error(err))
			if err := sleepContext(ctx, p.pollInterval); err != nil {
				return nil, err
			}
			continue
		}
		consecutiveErrors = 0
		switch status.Status {
		case dbm.TicketStatusSucceeded:
			return status, nil
		case dbm.TicketStatusFailed, dbm.TicketStatusTerminated:
			return nil, types.ErrOperationFailed(
				"poll dbm ticket",
				fmt.Errorf("dbm ticket %s failed: %s", ticketID, status.Message),
			)
		default:
			if err := sleepContext(ctx, p.pollInterval); err != nil {
				return nil, err
			}
		}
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

func (p *dbmESPlugin) ticketURL(ticketID string) string {
	if ticketID == "" || p.ticketHost == "" {
		return ""
	}
	return p.ticketHost + "/ticket/" + ticketID
}

func toOutput(info *dbm.ClusterInfo, ticketID, ticketURL string) *types.DBMESOutput {
	ready := isOnlinePhase(info.Status)
	return &types.DBMESOutput{
		ClusterID: info.ClusterID, Domain: info.Domain, Port: info.Port, Version: info.Version,
		BkBizID: info.BkBizID, CreateTime: info.CreateTime, TicketID: ticketID, TicketURL: ticketURL,
		Status: types.UnifiedStatus{
			Ready: ready, Phase: info.Status,
			Message: fmt.Sprintf("DBM ES cluster status is %s", info.Status),
		},
	}
}

func (p *dbmESPlugin) deleteOutput(
	info *dbm.ClusterInfo,
	disableTicketID string,
	deleteTicketID string,
	completed bool,
) *types.DBMESOutput {
	output := toOutput(info, deleteTicketID, p.ticketURL(deleteTicketID))
	output.DisableTicketID = disableTicketID
	output.DisableTicketURL = p.ticketURL(disableTicketID)
	output.DeleteTicketID = deleteTicketID
	output.DeleteTicketURL = p.ticketURL(deleteTicketID)
	// 销毁单据还没建出来时（例如禁用阶段失败），回退成禁用单据，保证前端仍能拿到可追溯的工单链接。
	if output.TicketID == "" {
		output.TicketID = disableTicketID
		output.TicketURL = p.ticketURL(disableTicketID)
	}
	output.Status.Ready = completed
	switch {
	case completed:
		output.Status.Phase = "deleted"
		output.Status.Message = fmt.Sprintf("DBM ES 集群已删除（单据 %s）", deleteTicketID)
	case deleteTicketID == "":
		output.Status.Phase = "disabling"
		output.Status.Message = fmt.Sprintf("DBM ES 禁用单据 %s 处理中", disableTicketID)
	default:
		output.Status.Phase = "deleting"
		output.Status.Message = fmt.Sprintf("DBM ES 删除单据 %s 处理中", deleteTicketID)
	}
	return output
}

func extractCreator(rawConfig map[string]interface{}) string {
	creator, _ := rawConfig["creator"].(string)
	return creator
}

// isOnlinePhase 判断集群是否处于对外提供服务的状态：既用于 ready/healthy 判定，
// 也用于删除前判断是否需要先提交禁用单据。
func isOnlinePhase(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "online", "available", "running":
		return true
	default:
		return false
	}
}
