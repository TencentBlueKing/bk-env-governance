package tcaplus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// SchemaResolver 约束 Tcaplus 只依赖表结构解析能力，避免耦合具体 bkrepo 实现。
type SchemaResolver interface {
	Resolve(ctx context.Context, req bkrepo.ResolveRequest) (*bkrepo.Manifest, error)
}

// LifecycleConfig 控制 Update/Delete/Get 的 deadline 与轮询节奏，由 platform-plugin 配置注入。
type LifecycleConfig struct {
	// PostRebuildWait 是 rebuild 事务进入终态后再触发 TruncateTables 的最小等待时长，默认 180s。
	PostRebuildWait time.Duration
	// DeleteZoneWait 已废弃：Delete 现已改为同步模式，不再依赖 deadline 触发区删除。
	// 保留字段用于向后兼容（Get 仍处理历史 delete_wait_zone pending tasks）。
	DeleteZoneWait time.Duration
	// DeletePollInterval 是 Delete 内部轮询 OMS 事务状态的间隔，默认 200ms。
	// 测试中可设为较小值（如 5ms）以加快测试速度。
	DeletePollInterval time.Duration
	// DeleteZoneRetryInterval 是建区事务未完结（zone/delete 返回 102）时 Delete 内重试删区的间隔，默认 10s。
	DeleteZoneRetryInterval time.Duration
	// DeleteZoneRetryTimeout 是自首次 102 起重试删区的截止时长，默认 5 分钟。
	DeleteZoneRetryTimeout time.Duration
}

func (c LifecycleConfig) normalized() LifecycleConfig {
	out := c
	if out.PostRebuildWait <= 0 {
		out.PostRebuildWait = 180 * time.Second
	}
	if out.DeleteZoneWait <= 0 {
		out.DeleteZoneWait = 180 * time.Second
	}
	if out.DeleteZoneRetryInterval <= 0 {
		out.DeleteZoneRetryInterval = 10 * time.Second
	}
	if out.DeleteZoneRetryTimeout <= 0 {
		out.DeleteZoneRetryTimeout = 5 * time.Minute
	}
	return out
}

func (c LifecycleConfig) effectiveDeletePollInterval() time.Duration {
	if c.DeletePollInterval > 0 {
		return c.DeletePollInterval
	}
	return 200 * time.Millisecond
}

type tcaplusPlugin struct {
	*plugin.BasePlugin
	resolver     SchemaResolver
	credResolver CredentialResolver
	omsClient    OMSClient
	runtimeDir   string
	logger       *zap.Logger
	lifecycle    LifecycleConfig
	nowFunc      func() time.Time
}

// Option 配置 Tcaplus 插件依赖。
type Option func(*tcaplusPlugin)

// WithSchemaResolver 注入表结构解析器。
func WithSchemaResolver(resolver SchemaResolver) Option {
	return func(p *tcaplusPlugin) { p.resolver = resolver }
}

// WithOMSClient 注入 Tcaplus OMS 客户端。
func WithOMSClient(client OMSClient) Option {
	return func(p *tcaplusPlugin) { p.omsClient = client }
}

// WithRuntimeDir 注入运行期临时目录根路径。
func WithRuntimeDir(runtimeDir string) Option {
	return func(p *tcaplusPlugin) { p.runtimeDir = runtimeDir }
}

// WithLogger 注入日志实例。
func WithLogger(logger *zap.Logger) Option {
	return func(p *tcaplusPlugin) { p.logger = logger }
}

// WithLifecycleConfig 注入生命周期 deadline 配置。
func WithLifecycleConfig(cfg LifecycleConfig) Option {
	return func(p *tcaplusPlugin) { p.lifecycle = cfg.normalized() }
}

// WithClock 注入可控时钟，方便测试模拟 deadline 推进。
func WithClock(now func() time.Time) Option {
	return func(p *tcaplusPlugin) {
		if now != nil {
			p.nowFunc = now
		}
	}
}

// New 创建 Tcaplus 插件实例。
func New(opts ...Option) plugin.Plugin {
	tmpl := tcaplusTemplate()
	p := &tcaplusPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeTcaplus, tmpl),
		lifecycle:  LifecycleConfig{}.normalized(),
	}
	for _, opt := range opts {
		opt(p)
	}
	if p.logger == nil {
		p.logger = zap.NewNop()
	}
	if p.nowFunc == nil {
		p.nowFunc = time.Now
	}
	return p
}

func (p *tcaplusPlugin) clock() time.Time {
	return p.nowFunc()
}

type createInput struct {
	ComponentID string `json:"component_id"`
	// InstanceType 区分托管（managed）或纳管（imported）实例类型，由任务层从组件配置注入。
	// managed  → 本组件在 OMS 上新建 ZoneIDs 中的各 Zone
	// imported → 本组件纳管 OMS 上已存在的 ZoneIDs 中的各 Zone
	InstanceType string `json:"instance_type"`
	BkBizID      int    `json:"bk_biz_id"`
	SetID        int64  `json:"set_id"`
	// SpaceID 由 EnrichConfig 从请求上下文注入，用于按 ID 解析空间级 bkrepo 凭证。
	SpaceID string `json:"space_id"`
	// EnvironmentName 由 EnrichConfig 从请求上下文注入，用于派生可读的托管 Zone 名称。
	EnvironmentName string `json:"environment_name"`
	// AppID 是业务在 Tcaplus OMS 上的 App ID（即 ProjectInfo），所有 OMS 写操作均需携带。
	AppID int64 `json:"app_id"`
	// ZoneIDs 是纳管模式下要纳管的已有 Zone ID 列表；托管模式不接受该字段。
	ZoneIDs []int64 `json:"zone_ids"`
	// ZoneRange 是托管模式的 ZoneID 分配范围，只在首次创建时生效。
	ZoneRange *zoneRange `json:"zone_range"`
	// CreateTables 控制是否在 Zone 创建完成后解析 bkrepo 制品并提交建表事务。
	// 为 false 时仅创建/纳管 Zone，schema_source 可不填写。
	CreateTables bool              `json:"create_tables"`
	SchemaSource inputSchemaSource `json:"schema_source"`
	KeepData     bool              `json:"keep_data"`
	OutputValues map[string]any    `json:"output_values,omitempty"`
}

type inputSchemaSource struct {
	Type string `json:"type"`
	// CredentialID / Project / Repo 同时填写时访问业务自己的 bkrepo 仓库，同时为空时使用平台配置。
	CredentialID string `json:"credential_id"`
	Project      string `json:"project"`
	Repo         string `json:"repo"`
	Branch       string `json:"branch"`
	Version      string `json:"version"`
	Artifact     string `json:"artifact"`
}

// Create 校验/创建 Zone；当 create_tables=true 时额外解析 bkrepo 制品并提交建表事务。
func (p *tcaplusPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if p.omsClient == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	ctx, err := p.bindOMSCredential(ctx, rawConfig)
	if err != nil {
		return nil, err
	}

	if len(readPendingTasks(rawConfig)) > 0 {
		return p.Get(ctx, rawConfig)
	}

	var input createInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}
	prev, err := parsePreviousOutput(rawConfig)
	if err != nil {
		return nil, err
	}
	// 任务重试或 Get 续跑时输出已记录托管 Zone：沿用，不重新分配。
	var reusedZones []ZoneState
	if input.InstanceType != string(types.InstanceTypeImported) && len(prev.ZonesState) > 0 {
		reusedZones = cloneZonesState(prev.ZonesState)
	}
	if err := validateCreateInput(input, reusedZones != nil); err != nil {
		return nil, err
	}

	// 先拉包：凭证或表结构包不可用时不在 OMS 上建区。
	var manifest *bkrepo.Manifest
	if input.CreateTables {
		if manifest, err = p.resolveSchema(ctx, input); err != nil {
			return nil, err
		}
	}

	zones := reusedZones
	if zones == nil {
		zones, err = p.ensureZones(ctx, input)
		if err != nil {
			return nil, err
		}
	}

	// 写表前对每个目标 Zone 调一次 CleanZoneTrans 消化残留工单/卡住事务（Zone 归属已在 ensureZones 核验）。
	// 这是 avatar 现网验证过最关键的一步，未做这一步 OMS 会因为"上一次的工单还卡着"拒绝新申请。
	if err := p.cleanZoneTrans(ctx, input.SetID, input.AppID, zoneIDs(zones)); err != nil {
		return nil, err
	}

	startedAt := p.clock().UTC().Format(time.RFC3339)
	output := &TcaplusOutput{
		SetID:      input.SetID,
		AppID:      input.AppID,
		ZonesState: zones,
	}
	output.setZoneIDs(zoneIDs(zones))

	// create_tables=false 时仅创建/纳管 Zone，直接返回 Ready 状态，不解析制品、不建表。
	if !input.CreateTables {
		markZonesReady(output.ZonesState, startedAt)
		output.Status = types.UnifiedStatus{
			Ready:   true,
			Phase:   phaseReady,
			Message: "Tcaplus zones are ready (tables skipped)",
		}
		finishedAt := p.clock().UTC().Format(time.RFC3339)
		output.LastApply = &LastApply{
			Action:     lifecycleActionCreate,
			StartedAt:  startedAt,
			FinishedAt: finishedAt,
			CheckedAt:  finishedAt,
			Result:     "success",
		}
		p.logger.Info("tcaplus create zones only (create_tables=false)",
			zap.String("component_id", input.ComponentID),
			zap.Int("bk_biz_id", input.BkBizID),
			zap.Int64("set_id", input.SetID),
			zap.Int("zone_count", len(output.ZonesState)),
		)
		return output, nil
	}

	// create_tables=true：提交建表事务。
	if err := p.rejectAdoptedTableConflicts(ctx, input.SetID, input.AppID, zones, manifest.Tables); err != nil {
		return nil, err
	}

	output.SchemaResolved = manifestToSchemaResolved(manifest)
	output.Status = types.UnifiedStatus{
		Ready:   false,
		Phase:   phaseApplying,
		Message: "Tcaplus table apply submitted",
	}
	for _, zone := range zones {
		results, applyErr := p.omsClient.ApplyTables(ctx, ApplyTablesRequest{
			SetID:          input.SetID,
			AppID:          input.AppID,
			ZoneID:         zone.ZoneID,
			Tables:         manifest.Tables,
			PackageSHA256:  manifest.PackageSHA256,
			ManifestHash:   manifest.ManifestHash,
			ComponentID:    input.ComponentID,
			SchemaFullPath: manifest.FullPath,
		})
		if applyErr != nil {
			return nil, types.ErrOperationFailed("apply tcaplus tables", applyErr)
		}
		tableStates, pendingTasks, buildErr := buildTableApplyState(
			zone.ZoneID, manifest.Tables, results, tableOperationCreate,
		)
		if buildErr != nil {
			return nil, types.ErrInternal(buildErr)
		}
		output.TablesState = append(output.TablesState, tableStates...)
		output.PendingTasks = append(output.PendingTasks, pendingTasks...)
	}
	if len(output.PendingTasks) == 0 {
		markZonesReady(output.ZonesState, startedAt)
		output.Status = types.UnifiedStatus{Ready: true, Phase: phaseReady, Message: "Tcaplus zones and tables are ready"}
	} else {
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   phaseAwaitingTransaction,
			Message: fmt.Sprintf("waiting for %d Tcaplus table transactions", len(output.PendingTasks)),
		}
	}
	finishedAt := p.clock().UTC().Format(time.RFC3339)
	output.LastApply = &LastApply{
		Action:        lifecycleActionCreate,
		PackageSHA256: manifest.PackageSHA256,
		ManifestHash:  manifest.ManifestHash,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		CheckedAt:     finishedAt,
		Result:        applyResultFromStatus(output.Status),
	}

	p.logger.Info("tcaplus create submitted",
		zap.String("component_id", input.ComponentID),
		zap.Int("bk_biz_id", input.BkBizID),
		zap.Int64("set_id", input.SetID),
		zap.Int("zone_count", len(output.ZonesState)),
		zap.Int("table_state_count", len(output.TablesState)),
		zap.Int("pending_task_count", len(output.PendingTasks)),
	)
	return output, nil
}

// Get 推进已提交的 Tcaplus 异步事务，并完成 drift 检测与 deadline 接力。
//
// 处理顺序：
//  1. 事务类 pending_task：调 GetTransaction，按 succeeded / failed / running 推进 tables_state
//  2. post_rebuild_wait：deadline 到期后对该 zone 内 rebuilt 表触发 TruncateTables
//  3. delete_wait_zone：deadline 到期且 zone 内所有表都已删除，触发 BatchDeleteZones
//  4. 当全部事务都终态且 zones_state 还在时，对每个 zone 调 ListTables 与 state 对账，
//     差异以 phase=drift 写回（仅日志，不自动修复）
//
// 不在函数内 sleep；任何未到期 deadline 都保留在 pending_tasks 让上层定时再轮询。
func (p *tcaplusPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if p.omsClient == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	ctx, err := p.bindOMSCredential(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	var output TcaplusOutput
	if err := types.ParseConfig(rawConfig, &output); err != nil {
		return nil, err
	}
	if output.SetID <= 0 {
		return nil, types.ErrValidation("set_id", "set_id is required")
	}
	if output.ZoneID == 0 && len(output.ZonesState) > 0 {
		output.setZoneIDs(stateZoneIDs(output.ZonesState))
	}

	remaining := make([]PendingTask, 0, len(output.PendingTasks))
	for _, task := range output.PendingTasks {
		switch task.Kind {
		case pendingKindTransaction, pendingKindDeleteTransaction:
			carry, txnErr := p.advanceTransaction(ctx, &output, task)
			if txnErr != nil {
				return nil, txnErr
			}
			if carry != nil {
				remaining = append(remaining, *carry)
			}
		case pendingKindPostRebuild:
			carry, postErr := p.advancePostRebuildWait(ctx, &output, task)
			if postErr != nil {
				return nil, postErr
			}
			if carry != nil {
				remaining = append(remaining, *carry)
			}
		case pendingKindDeleteWaitZone, pendingKindZoneDeletion:
			carry, delErr := p.advanceZoneDeletion(ctx, &output, task)
			if delErr != nil {
				return nil, delErr
			}
			if carry != nil {
				remaining = append(remaining, *carry)
			}
		default:
			remaining = append(remaining, task)
		}
	}
	output.PendingTasks = remaining

	// 失败以 tables_state 为准：失败任务已移出 pending_tasks，后续轮询仍须持续报告失败，
	// 直到该表被 Create 重试或 Update 重新提交覆盖。
	failedMessages := failedTableMessages(&output)

	// 全部事务终态后才做 drift 对账；正在轮询中的 zone 不去再读 OMS 列表，避免额外抖动。
	if len(output.PendingTasks) == 0 && len(failedMessages) == 0 {
		if err := p.detectDrift(ctx, &output); err != nil {
			return nil, err
		}
	}

	// 在途事务优先于失败：失败即终止编排层轮询，若此时仍有在途事务，残留的 pending_tasks 将无人推进，
	// 并持续阻塞后续发布、销毁与自定义动作。
	switch {
	case len(output.PendingTasks) > 0:
		message := fmt.Sprintf("waiting for %d Tcaplus tasks", len(output.PendingTasks))
		if len(failedMessages) > 0 {
			message += "; failed: " + strings.Join(failedMessages, "; ")
		}
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   phaseAwaitingTransaction,
			Message: message,
		}
	case len(failedMessages) > 0:
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   phaseFailed,
			Message: strings.Join(failedMessages, "; "),
		}
	case len(output.ZonesState) == 0 && len(output.TablesState) == 0:
		output.Status = types.UnifiedStatus{
			Ready:   true,
			Phase:   phaseDeleted,
			Message: "Tcaplus zones and tables deleted",
		}
	default:
		markZonesReady(output.ZonesState, p.clock().UTC().Format(time.RFC3339))
		output.Status = types.UnifiedStatus{
			Ready:   true,
			Phase:   phaseReady,
			Message: "Tcaplus zones and tables are ready",
		}
	}
	if output.LastApply != nil {
		output.LastApply.CheckedAt = p.clock().UTC().Format(time.RFC3339)
		output.LastApply.Result = applyResultFromStatus(output.Status)
	}
	return &output, nil
}

// advanceTransaction 推进单个 OMS 事务，返回需继续保留的 pending 任务。
// 事务成功时：
//   - 删表事务（kind=delete_transaction 或表 operation=delete）从 tables_state 移除该行；
//   - XML 表重建事务登记 post_rebuild_wait，自此刻起等待后清档；
//   - 其余更新 phase 为 ready。
//
// 事务失败时写入 tables_state.phase=failed，由 Get 统一汇总为组件失败。
func (p *tcaplusPlugin) advanceTransaction(
	ctx context.Context,
	output *TcaplusOutput,
	task PendingTask,
) (*PendingTask, error) {
	taskID, parseErr := strconv.ParseInt(strings.TrimSpace(task.RefID), 10, 64)
	if parseErr != nil || taskID <= 0 {
		return nil, types.ErrInternal(fmt.Errorf("invalid task_id in pending task RefID %q: %w", task.RefID, parseErr))
	}
	status, err := p.omsClient.GetTransaction(ctx, taskID)
	if err != nil {
		return nil, types.ErrOperationFailed("query tcaplus transaction", err)
	}
	table := findTableState(output, task)
	switch status.Phase {
	case TransactionPhaseSucceeded:
		isDelete := task.Kind == pendingKindDeleteTransaction ||
			(table != nil && table.Operation == tableOperationDelete)
		if isDelete {
			for i, ts := range output.TablesState {
				if ts.ZoneID == task.ZoneID && ts.TableName == task.TableName {
					output.TablesState = append(output.TablesState[:i], output.TablesState[i+1:]...)
					break
				}
			}
			p.logger.Info("tcaplus table deleted",
				zap.Int64("set_id", output.SetID),
				zap.Int64("zone_id", task.ZoneID),
				zap.String("table", task.TableName),
				zap.String("task_id", task.RefID),
			)
			return nil, nil
		}
		markTableState(output, task, phaseReady, status.Message)
		p.logger.Info("tcaplus table transaction succeeded",
			zap.Int64("set_id", output.SetID),
			zap.Int64("zone_id", task.ZoneID),
			zap.String("table", task.TableName),
			zap.String("task_id", task.RefID),
		)
		// proto 表先删后建无需清档；XML 表（含未知格式，与 splitByFormat 一致）重建成功后才开始计时。
		if table != nil && table.Operation == tableOperationRebuild && !strings.EqualFold(table.Format, "proto") {
			return &PendingTask{
				Kind:         pendingKindPostRebuild,
				Scope:        "table",
				ZoneID:       task.ZoneID,
				TableName:    task.TableName,
				DeadlineUnix: p.clock().Add(p.lifecycle.PostRebuildWait).Unix(),
			}, nil
		}
		return nil, nil
	case TransactionPhaseFailed:
		p.logger.Info("tcaplus table transaction failed",
			zap.Int64("set_id", output.SetID),
			zap.Int64("zone_id", task.ZoneID),
			zap.String("table", task.TableName),
			zap.String("task_id", task.RefID),
			zap.String("message", status.Message),
		)
		markTableState(output, task, phaseFailed, status.Message)
		return nil, nil
	default:
		copy := task
		return &copy, nil
	}
}

// advancePostRebuildWait 处理 rebuild 后等待 deadline 的任务：deadline 已到则触发 TruncateTables。
func (p *tcaplusPlugin) advancePostRebuildWait(
	ctx context.Context,
	output *TcaplusOutput,
	task PendingTask,
) (*PendingTask, error) {
	if task.DeadlineUnix > 0 && p.clock().Unix() < task.DeadlineUnix {
		copy := task
		return &copy, nil
	}
	results, err := p.omsClient.TruncateTables(ctx, TruncateTablesRequest{
		SetID:      output.SetID,
		AppID:      output.AppID,
		ZoneID:     task.ZoneID,
		TableNames: []string{task.TableName},
	})
	if err != nil {
		return nil, types.ErrOperationFailed(
			fmt.Sprintf("truncate tcaplus table %s after rebuild", task.TableName), err,
		)
	}
	res, _ := findTableTransResult(results, task.TableName)
	if res.TransactionID != "" {
		// 把 truncate 转成 transaction pending，等下一次 Get 推进。
		// 顺便更新 tables_state 的 operation/transaction 字段。
		for i := range output.TablesState {
			ts := &output.TablesState[i]
			if ts.ZoneID == task.ZoneID && ts.TableName == task.TableName {
				ts.Operation = tableOperationTruncate
				ts.TransactionID = res.TransactionID
				ts.Phase = phaseAwaitingTransaction
				ts.Message = res.Message
				break
			}
		}
		return &PendingTask{
			Kind: pendingKindTransaction, RefID: res.TransactionID,
			Scope: "table", ZoneID: task.ZoneID, TableName: task.TableName,
		}, nil
	}
	return nil, nil
}

// advanceZoneDeletion 处理 managed Zone delete 后等待 deadline 的任务：
// deadline 到期且 zone 内 owned 表已无剩余 -> 调 DeleteZones；否则保留 pending。
func (p *tcaplusPlugin) advanceZoneDeletion(
	ctx context.Context,
	output *TcaplusOutput,
	task PendingTask,
) (*PendingTask, error) {
	if task.DeadlineUnix > 0 && p.clock().Unix() < task.DeadlineUnix {
		copy := task
		return &copy, nil
	}
	// zone 内是否还有 owned 表
	stillBusy := false
	for _, ts := range output.TablesState {
		if ts.ZoneID == task.ZoneID && ts.Phase != phaseDeleted && ts.Phase != phaseOrphaned {
			stillBusy = true
			break
		}
	}
	if stillBusy {
		copy := task
		return &copy, nil
	}
	if _, err := p.omsClient.DeleteZones(ctx, DeleteZonesRequest{
		SetID:   output.SetID,
		AppID:   output.AppID,
		ZoneIDs: []int64{task.ZoneID},
	}); err != nil {
		return nil, types.ErrOperationFailed(
			fmt.Sprintf("delete tcaplus zone %d", task.ZoneID), err,
		)
	}
	// 从 zones_state 移除已删除的 zone，并清空该 zone 的 tables_state。
	newZones := make([]ZoneState, 0, len(output.ZonesState))
	for _, z := range output.ZonesState {
		if z.ZoneID == task.ZoneID {
			continue
		}
		newZones = append(newZones, z)
	}
	output.ZonesState = newZones
	newTables := make([]TableState, 0, len(output.TablesState))
	for _, ts := range output.TablesState {
		if ts.ZoneID == task.ZoneID {
			continue
		}
		newTables = append(newTables, ts)
	}
	output.TablesState = newTables
	p.logger.Info("tcaplus zone deleted via Get deadline",
		zap.Int64("set_id", output.SetID), zap.Int64("zone_id", task.ZoneID))
	return nil, nil
}

// detectDrift 对账：管理中的 zone 应有的表 vs OMS 实际列表，差异以 phase=drift 写回，仅日志告警。
func (p *tcaplusPlugin) detectDrift(ctx context.Context, output *TcaplusOutput) error {
	if len(output.ZonesState) == 0 {
		return nil
	}
	desiredByZone := make(map[int64]map[string]struct{}, len(output.ZonesState))
	for _, ts := range output.TablesState {
		if _, ok := desiredByZone[ts.ZoneID]; !ok {
			desiredByZone[ts.ZoneID] = map[string]struct{}{}
		}
		desiredByZone[ts.ZoneID][ts.TableName] = struct{}{}
	}
	for i := range output.ZonesState {
		zone := &output.ZonesState[i]
		if zone.Phase == phaseDeleting {
			continue
		}
		tables, err := p.omsClient.ListTables(ctx, output.SetID, output.AppID, zone.ZoneID)
		if err != nil {
			// drift 是只读对账，失败不阻塞 Get；只记录日志并退出对账。
			p.logger.Warn("tcaplus drift list tables failed",
				zap.Int64("set_id", output.SetID), zap.Int64("zone_id", zone.ZoneID), zap.Error(err))
			return nil
		}
		desired := desiredByZone[zone.ZoneID]
		actual := map[string]struct{}{}
		for _, t := range tables {
			actual[t.Name] = struct{}{}
		}
		extras := make([]string, 0)
		missing := make([]string, 0)
		for name := range actual {
			if _, ok := desired[name]; !ok {
				extras = append(extras, name)
			}
		}
		for name := range desired {
			if _, ok := actual[name]; !ok {
				missing = append(missing, name)
			}
		}
		if len(extras) > 0 || len(missing) > 0 {
			sort.Strings(extras)
			sort.Strings(missing)
			zone.Phase = phaseDrift
			zone.Message = fmt.Sprintf("drift detected: extras=%v missing=%v", extras, missing)
			p.logger.Warn("tcaplus zone drift detected",
				zap.Int64("set_id", output.SetID), zap.Int64("zone_id", zone.ZoneID),
				zap.Strings("extras", extras), zap.Strings("missing", missing))
		}
	}
	return nil
}

// Update / Delete 实现位于 lifecycle_update.go 与 lifecycle_delete.go。

// HealthCheck 基于当前输出状态给出健康结果。
func (p *tcaplusPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	result, err := p.Get(ctx, rawConfig)
	if err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}
	output := result.(*TcaplusOutput)
	status := "unhealthy"
	if output.Status.Ready {
		status = "healthy"
	}
	return &types.HealthCheckResult{
		Healthy: output.Status.Ready,
		Status:  status,
		Message: output.Status.Message,
	}, nil
}

// validateUpdateInput 校验 Update 动作所需的最小字段集。
//
// 与 validateCreateInput 的区别：
//   - 不校验 zone_ids（Update 从 prevOutput.ZonesState 取，无需用户传入）
//   - 不校验 instance_type（set_id 由调用方从 prevOutput 回填后再校验）
//   - schema_source 仅在 create_tables=true 时必填（仅建区组件的 Update 为 noop）
func validateUpdateInput(input createInput) error {
	if strings.TrimSpace(input.ComponentID) == "" {
		return types.ErrValidation("component_id", "component_id is required")
	}
	if strings.Contains(input.ComponentID, "/") || strings.Contains(input.ComponentID, "\\") {
		return types.ErrValidation("component_id", "component_id must not contain path separators")
	}
	if input.BkBizID <= 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id must be positive")
	}
	if input.AppID <= 0 {
		return types.ErrValidation("app_id", "app_id must be positive")
	}
	if input.SetID <= 0 {
		return types.ErrValidation("set_id", "set_id must be positive")
	}
	if input.CreateTables &&
		(input.SchemaSource.Branch == "" || input.SchemaSource.Version == "" || input.SchemaSource.Artifact == "") {
		return types.ErrValidation("schema_source", "branch, version and artifact are required for update")
	}
	return nil
}

// validateCreateInput 校验 Create 入参；reusingZones=true 表示沿用输出中的 Zone，不再校验 Zone 声明。
func validateCreateInput(input createInput, reusingZones bool) error {
	if strings.TrimSpace(input.ComponentID) == "" {
		return types.ErrValidation("component_id", "component_id is required")
	}
	if strings.Contains(input.ComponentID, "/") || strings.Contains(input.ComponentID, "\\") {
		return types.ErrValidation("component_id", "component_id must not contain path separators")
	}
	if input.BkBizID <= 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id must be positive")
	}
	if input.SetID <= 0 {
		return types.ErrValidation("set_id", "set_id must be positive")
	}
	if input.AppID <= 0 {
		return types.ErrValidation("app_id", "app_id must be positive")
	}
	if input.InstanceType != "" &&
		input.InstanceType != string(types.InstanceTypeManaged) &&
		input.InstanceType != string(types.InstanceTypeImported) {
		return types.ErrValidation("instance_type", "instance_type must be managed or imported")
	}
	switch {
	case input.InstanceType == string(types.InstanceTypeImported):
		if len(input.ZoneIDs) == 0 {
			return types.ErrValidation("zone_ids", "zone_ids cannot be empty")
		}
	case reusingZones:
	case len(input.ZoneIDs) > 0:
		return types.ErrValidation("zone_ids", "managed zones are allocated from zone_range; zone_ids is not supported")
	default:
		if err := validateZoneRange(input.ZoneRange); err != nil {
			return err
		}
	}
	// schema_source 仅在 create_tables=true 时为必填。
	if input.CreateTables {
		if input.SchemaSource.Type != "" && input.SchemaSource.Type != "bkrepo" {
			return types.ErrValidation("schema_source.type", "only bkrepo is supported")
		}
		if input.SchemaSource.Branch == "" || input.SchemaSource.Version == "" || input.SchemaSource.Artifact == "" {
			return types.ErrValidation("schema_source", "branch, version and artifact are required when create_tables=true")
		}
		if err := validateBusinessRepo(input.SchemaSource); err != nil {
			return err
		}
	}
	return nil
}

func (p *tcaplusPlugin) ensureZones(ctx context.Context, input createInput) ([]ZoneState, error) {
	now := p.clock().UTC().Format(time.RFC3339)
	zones := make([]ZoneState, 0, len(input.ZoneIDs))

	// InstanceTypeImported（纳管分区）：不在 OMS 上新建 Zone，只记录为 adopted；
	// 调 GetZone 校验 Zone 在 OMS 上存在且属于该 Set，防止误配。
	if input.InstanceType == string(types.InstanceTypeImported) {
		for i, zoneID := range input.ZoneIDs {
			existing, err := p.omsClient.GetZone(ctx, input.AppID, zoneID)
			if errorsIsOMSZoneNotFound(err) {
				return nil, types.ErrResourceNotFound("tcaplus_zone", fmt.Sprintf("ADOPTED_ZONE_NOT_FOUND:%d", zoneID), "")
			}
			if err != nil {
				return nil, types.ErrOperationFailed("query adopted tcaplus zone", err)
			}
			if existing.SetID != input.SetID {
				return nil, types.ErrValidation("zone_ids",
					fmt.Sprintf("zone %d belongs to set %d, not set %d", zoneID, existing.SetID, input.SetID))
			}
			zoneName := existing.ZoneName
			zones = append(zones, ZoneState{
				ZoneKey:        fmt.Sprintf("world-a%d", i),
				ZoneID:         zoneID,
				ZoneName:       zoneName,
				Source:         "adopted",
				Phase:          phaseReady,
				LastModifiedAt: now,
			})
		}
		return zones, nil
	}

	zone, err := p.allocateManagedZone(ctx, input)
	if err != nil {
		return nil, err
	}
	return []ZoneState{zone}, nil
}

func (p *tcaplusPlugin) rejectAdoptedTableConflicts(
	ctx context.Context,
	setID int64,
	appID int64,
	zones []ZoneState,
	tables []bkrepo.TableFile,
) error {
	tableNames := make(map[string]struct{}, len(tables))
	for _, table := range tables {
		tableNames[table.Name] = struct{}{}
	}
	for _, zone := range zones {
		if zone.Source != "adopted" {
			continue
		}
		existingTables, err := p.omsClient.ListTables(ctx, setID, appID, zone.ZoneID)
		if err != nil {
			return types.ErrOperationFailed("query adopted tcaplus tables", err)
		}
		for _, existing := range existingTables {
			if _, ok := tableNames[existing.Name]; ok {
				return types.ErrResourceExists(
					"tcaplus_table",
					fmt.Sprintf("TABLE_ALREADY_EXISTS:%d/%s", zone.ZoneID, existing.Name),
					"table already exists in the adopted zone; remove it from the schema package "+
						"or drop it in Tcaplus OMS before create",
				)
			}
		}
	}
	return nil
}

// buildTableApplyState 将 ApplyTables 结果转换为 TableState 列表。
// 表名以 OMS 返回的 TableApplyResult.TableName 为准；来源文件、格式与文件摘要按
// TableApplyResult.SourceFile 从 tables 中取，使「一个文件定义多张表」时每张表都能关联回文件。
func buildTableApplyState(
	zoneID int64,
	tables []bkrepo.TableFile,
	results []TableApplyResult,
	operation string,
) ([]TableState, []PendingTask, error) {
	fileBySource := make(map[string]bkrepo.TableFile, len(tables))
	for _, t := range tables {
		fileBySource[t.SourceFile] = t
	}
	states := make([]TableState, 0, len(results))
	pending := make([]PendingTask, 0, len(results))
	for _, result := range results {
		file, ok := fileBySource[result.SourceFile]
		if !ok {
			return nil, nil, fmt.Errorf("tcaplus table %s source file %q not found in schema package",
				result.TableName, result.SourceFile)
		}
		if result.TransactionID != "" {
			pending = append(pending, PendingTask{
				Kind:      pendingKindTransaction,
				RefID:     result.TransactionID,
				Scope:     "table",
				ZoneID:    zoneID,
				TableName: result.TableName,
			})
		}
		states = append(states, TableState{
			ZoneID:        zoneID,
			TableName:     result.TableName,
			Format:        file.Format,
			SourceFile:    file.SourceFile,
			SchemaHash:    file.SHA256,
			AttachmentID:  result.AttachmentID,
			Operation:     operation,
			TransactionID: result.TransactionID,
			Owned:         true,
			Phase:         transactionPhaseFromID(result.TransactionID),
			Message:       result.Message,
		})
	}
	sort.Slice(states, func(i, j int) bool {
		if states[i].ZoneID == states[j].ZoneID {
			return states[i].TableName < states[j].TableName
		}
		return states[i].ZoneID < states[j].ZoneID
	})
	return states, pending, nil
}

func manifestToSchemaResolved(manifest *bkrepo.Manifest) *SchemaResolved {
	tables := make([]SchemaResolvedTable, 0, len(manifest.Tables))
	for _, table := range manifest.Tables {
		tables = append(tables, SchemaResolvedTable{
			Name:       table.Name,
			Format:     table.Format,
			SourceFile: table.SourceFile,
			SHA256:     table.SHA256,
			Size:       table.Size,
		})
	}
	return &SchemaResolved{
		FullPath:      manifest.FullPath,
		PackageSHA256: manifest.PackageSHA256,
		ManifestHash:  manifest.ManifestHash,
		Tables:        tables,
	}
}

func zoneIDs(zones []ZoneState) []int64 {
	ids := make([]int64, 0, len(zones))
	for _, zone := range zones {
		ids = append(ids, zone.ZoneID)
	}
	return ids
}

func findTableState(output *TcaplusOutput, task PendingTask) *TableState {
	for i := range output.TablesState {
		if output.TablesState[i].ZoneID == task.ZoneID && output.TablesState[i].TableName == task.TableName {
			return &output.TablesState[i]
		}
	}
	return nil
}

// failedTableMessages 汇总 tables_state 中 phase=failed 的表，格式为 "zone_id/table: message"。
func failedTableMessages(output *TcaplusOutput) []string {
	msgs := make([]string, 0)
	for _, ts := range output.TablesState {
		if ts.Phase == phaseFailed {
			msgs = append(msgs, fmt.Sprintf("%d/%s: %s", ts.ZoneID, ts.TableName, ts.Message))
		}
	}
	return msgs
}

func markTableState(output *TcaplusOutput, task PendingTask, phase string, message string) {
	for i := range output.TablesState {
		if output.TablesState[i].ZoneID == task.ZoneID && output.TablesState[i].TableName == task.TableName {
			output.TablesState[i].Phase = phase
			output.TablesState[i].Message = message
			return
		}
	}
}

// managedCreateToken 派生 managed Zone 的稳定指纹，作为 CreateToken 写入 state，
// 同时拼到 OMS zone_tag 作为重试识别依据。不含 zone_id：先分配再建区时，崩溃恢复需在不知道 ID 时识别自己的 Zone。
func managedCreateToken(componentID string, setID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", componentID, setID)))
	return hex.EncodeToString(sum[:])[:8]
}

// managedZoneTag 把 CreateToken 拼成业务可读的 zone_tag，配合 GetZone.ZoneTag 校验。
func managedZoneTag(componentID string, createToken string) string {
	return fmt.Sprintf("bkenv-%s-%s", componentID, createToken)
}

func readPendingTasks(rawConfig map[string]interface{}) []PendingTask {
	var output TcaplusOutput
	if err := types.ParseConfig(rawConfig, &output); err != nil {
		return nil
	}
	return output.PendingTasks
}

// hasDeletePendingTasks 判断 rawConfig 中是否存在 Delete 自身产生的 pending tasks。
// Delete 委托 Get 只应针对这三种 kind；Create/Update 产生的 "transaction" kind 不在其中，
// 不应触发委托（这些旧任务可能因平台存储合并而残留在 rawConfig 中）。
func hasDeletePendingTasks(rawConfig map[string]interface{}) bool {
	for _, t := range readPendingTasks(rawConfig) {
		switch t.Kind {
		case pendingKindDeleteTransaction, pendingKindDeleteWaitZone, pendingKindZoneDeletion:
			return true
		}
	}
	return false
}

// applyResultFromStatus 把 status.ready / phase 映射到 LastApply.Result。
func applyResultFromStatus(status types.UnifiedStatus) string {
	switch {
	case status.Ready && status.Phase == phaseReady:
		return "success"
	case status.Phase == phaseFailed:
		return "failed"
	default:
		return "pending"
	}
}

// sanitizeZoneName 把区名中 OMS 不允许的特殊字符（如 `-`）替换为下划线，
// 确保符合 OMS zone_name 校验规则（仅允许字母、数字、下划线、中文）。
func sanitizeZoneName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '_',
			r > 127: // 中文等多字节字符
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// setZoneIDs 写入 zone_id_list 与单值 zone_id（取第一个 Zone，托管组件只有一个 Zone）。
func (o *TcaplusOutput) setZoneIDs(ids []int64) {
	o.ZoneIDList = ids
	o.ZoneID = 0
	if len(ids) > 0 {
		o.ZoneID = ids[0]
	}
}

// markZonesReady 把仍处于 creating 的 Zone 推进为 ready。
func markZonesReady(zones []ZoneState, at string) {
	for i := range zones {
		if zones[i].Phase == phaseCreating {
			zones[i].Phase = phaseReady
			zones[i].LastModifiedAt = at
		}
	}
}
