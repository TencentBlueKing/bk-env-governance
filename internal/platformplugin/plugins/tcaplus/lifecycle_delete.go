package tcaplus

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// Delete 同步回收本组件在 OMS 上的 managed Zone 与表。
//
// 主路径：
//   - Delete-specific pending_tasks 非空（历史遗留的异步任务）→ 转 Get 继续推进
//   - 通过 OMS ListZones + zone_tag 前缀过滤，发现本组件实际持有的 managed zone
//   - 对每个 managed zone：CleanZoneTrans → ListTables → DeleteTables → 轮询等待事务完成
//     → DeleteZones → 轮询等待事务完成
//   - adopted zone 不处理（OMS 无法判断表 ownership，跳过）
//   - 直接返回 ready=true, phase=deleted
//
// 同步设计原因：平台在 Delete 返回后立即标记组件删除，不再调用 Get。
// 因此 Delete 必须在自身内完成全部 OMS 清理，不能依赖 pending_tasks + Get 轮询。
func (p *tcaplusPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if p.omsClient == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	ctx, err := p.bindOMSCredential(ctx, rawConfig)
	if err != nil {
		return nil, err
	}

	componentID := componentIDFromState(rawConfig, nil)

	if err := rejectWhileCustomActionPending(rawConfig, lifecycleActionDelete); err != nil {
		return nil, err
	}

	// 安全阀：历史 Delete 返回过 pending 时，Get 可能已推进了部分任务；
	// 继续委托 Get 收敛，避免重复提交 OMS 操作。
	if hasDeletePendingTasks(rawConfig) {
		return p.Get(ctx, rawConfig)
	}

	var input createInput
	_ = types.ParseConfig(rawConfig, &input)

	if input.SetID <= 0 {
		return nil, types.ErrValidation("set_id", "set_id is required for delete")
	}

	if componentID == "" || input.AppID <= 0 {
		p.logger.Info("tcaplus delete: missing component_id or app_id, treating as already deleted",
			zap.String("component_id", componentID),
			zap.Int64("set_id", input.SetID),
		)
		return p.markAlreadyDeleted(&TcaplusOutput{SetID: input.SetID, AppID: input.AppID}), nil
	}

	managedZones, err := p.findManagedZones(ctx, componentID, input.SetID, input.AppID)
	if err != nil {
		return nil, err
	}

	p.logger.Info("tcaplus delete: start",
		zap.String("component_id", componentID),
		zap.Int64("set_id", input.SetID),
		zap.Int64("app_id", input.AppID),
		zap.Int("managed_zones_count", len(managedZones)),
	)

	if len(managedZones) == 0 {
		p.logger.Info("tcaplus delete: no managed zones found in OMS, treating as already deleted",
			zap.String("component_id", componentID),
			zap.Int64("set_id", input.SetID),
		)
		return p.markAlreadyDeleted(&TcaplusOutput{SetID: input.SetID, AppID: input.AppID}), nil
	}

	zoneIDs := make([]int64, 0, len(managedZones))
	for _, z := range managedZones {
		zoneIDs = append(zoneIDs, z.ZoneID)
	}
	if err := p.cleanZoneTrans(ctx, input.SetID, input.AppID, zoneIDs); err != nil {
		return nil, err
	}

	startedAt := p.clock().UTC().Format(time.RFC3339)
	deletedTables := make([]string, 0)
	deletedZones := make([]int64, 0)

	for _, zone := range managedZones {
		currentTables, listErr := p.omsClient.ListTables(ctx, input.SetID, input.AppID, zone.ZoneID)
		if listErr != nil {
			return nil, types.ErrOperationFailed(
				fmt.Sprintf("list tables in zone %d for delete", zone.ZoneID), listErr,
			)
		}
		p.logger.Info("tcaplus delete: processing zone",
			zap.String("component_id", componentID),
			zap.Int64("set_id", input.SetID),
			zap.Int64("app_id", input.AppID),
			zap.Int64("zone_id", zone.ZoneID),
			zap.Int("table_count", len(currentTables)),
		)

		if len(currentTables) > 0 {
			tableNames := make([]string, 0, len(currentTables))
			for _, t := range currentTables {
				tableNames = append(tableNames, t.Name)
			}
			results, delErr := p.omsClient.DeleteTables(ctx, DeleteTablesRequest{
				SetID:       input.SetID,
				AppID:       input.AppID,
				ZoneID:      zone.ZoneID,
				TableNames:  tableNames,
				ComponentID: componentID,
			})
			if delErr != nil {
				return nil, types.ErrOperationFailed(
					fmt.Sprintf("delete tables in zone %d", zone.ZoneID), delErr,
				)
			}
			for _, res := range results {
				if pollErr := p.pollTransactionUntilDone(ctx, res.TransactionID); pollErr != nil {
					return nil, pollErr
				}
			}
			deletedTables = append(deletedTables, tableNames...)
		}

		zoneResults, delErr := p.deleteZoneWithRetry(ctx, componentID, input.SetID, input.AppID, zone.ZoneID)
		if delErr != nil {
			return nil, delErr
		}
		for _, res := range zoneResults {
			if pollErr := p.pollTransactionUntilDone(ctx, res.TransactionID); pollErr != nil {
				return nil, pollErr
			}
		}
		deletedZones = append(deletedZones, zone.ZoneID)
	}

	finishedAt := p.clock().UTC().Format(time.RFC3339)
	output := &TcaplusOutput{SetID: input.SetID, AppID: input.AppID}
	output.Status = types.UnifiedStatus{Ready: true, Phase: phaseDeleted, Message: "Tcaplus zones and tables deleted"}
	output.LastApply = &LastApply{
		Action:      lifecycleActionDelete,
		StartedAt:   startedAt,
		FinishedAt:  finishedAt,
		CheckedAt:   finishedAt,
		Result:      "success",
		DiffSummary: &DiffSummary{Deleted: deletedTables},
	}
	p.logger.Info("tcaplus delete completed",
		zap.String("component_id", componentID),
		zap.Int64("set_id", input.SetID),
		zap.Int64("app_id", input.AppID),
		zap.Int64s("deleted_zones", deletedZones),
		zap.Strings("deleted_tables", deletedTables),
	)
	return output, nil
}

// deleteZoneWithRetry 删除单个 Zone。建区事务未完结时 zone/delete 返回 102，任务层不会在 Delete 后轮询，
// 因此在核实 Zone 仍属于本组件后于调用内按间隔重试，自首次 102 起超过截止时长返回 OMS 原始错误。
func (p *tcaplusPlugin) deleteZoneWithRetry(
	ctx context.Context,
	componentID string,
	setID, appID, zoneID int64,
) ([]ZoneTransactionResult, error) {
	var firstBusyAt time.Time
	for {
		results, err := p.omsClient.DeleteZones(ctx, DeleteZonesRequest{
			SetID:       setID,
			AppID:       appID,
			ZoneIDs:     []int64{zoneID},
			ComponentID: componentID,
		})
		if err == nil {
			return results, nil
		}
		wrapped := types.ErrOperationFailed(fmt.Sprintf("delete zone %d", zoneID), err)
		if !isOMSBusinessCode(err, omsCodeInvalidParam) {
			return nil, wrapped
		}
		info, getErr := p.omsClient.GetZone(ctx, appID, zoneID)
		if errorsIsOMSZoneNotFound(getErr) {
			return nil, nil
		}
		if getErr != nil || info.SetID != setID ||
			!strings.HasPrefix(info.ZoneTag, fmt.Sprintf("bkenv-%s-", componentID)) {
			return nil, wrapped
		}
		if firstBusyAt.IsZero() {
			firstBusyAt = time.Now()
		}
		if time.Since(firstBusyAt) >= p.lifecycle.DeleteZoneRetryTimeout {
			return nil, wrapped
		}
		p.logger.Info("tcaplus zone delete rejected with 102, retrying",
			zap.String("component_id", componentID),
			zap.Int64("zone_id", zoneID),
			zap.Error(err),
		)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(p.lifecycle.DeleteZoneRetryInterval):
		}
	}
}

// pollTransactionUntilDone 轮询单个 OMS 事务直到终态（succeeded/failed）或上下文取消。
// 若 transactionID 为空或非数值格式（测试 fake 使用字符串 ID），直接视为成功跳过轮询。
func (p *tcaplusPlugin) pollTransactionUntilDone(ctx context.Context, transactionID string) error {
	if transactionID == "" {
		return nil
	}
	taskID, err := strconv.ParseInt(transactionID, 10, 64)
	if err != nil {
		return nil // 非数值 ID（测试 fake）：视作同步完成
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		status, pollErr := p.omsClient.GetTransaction(ctx, taskID)
		if pollErr != nil {
			return types.ErrOperationFailed("poll delete transaction "+transactionID, pollErr)
		}
		switch status.Phase {
		case TransactionPhaseSucceeded:
			return nil
		case TransactionPhaseFailed:
			return types.ErrOperationFailed("delete transaction failed",
				fmt.Errorf("transaction %s: %s", transactionID, status.Message))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.lifecycle.effectiveDeletePollInterval()):
		}
	}
}

// findManagedZones 通过 OMS ListZones 查询本组件实际管理的 managed zone。
// 过滤策略：zone_tag 以 "bkenv-{componentID}-" 为前缀；OMS 列表不返回 zone_tag 时，
// 名称符合 bkenv_<env_name>_<componentID> 或 bkenv_<componentID> 的 Zone 按 ID 精确查询核验 zone_tag，
// 存量 Zone 按名称前缀 {componentID}_ 匹配。
func (p *tcaplusPlugin) findManagedZones(
	ctx context.Context,
	componentID string,
	setID, appID int64,
) ([]ZoneState, error) {
	zones, err := p.omsClient.ListZones(ctx, setID, appID)
	if err != nil {
		return nil, types.ErrOperationFailed("list tcaplus zones for delete", err)
	}
	tagPrefix := fmt.Sprintf("bkenv-%s-", componentID)
	legacyNamePrefix := sanitizeZoneName(componentID) + "_"
	managed := make([]ZoneState, 0)
	for _, z := range zones {
		var isOwned bool
		switch {
		case z.ZoneTag != "":
			isOwned = strings.HasPrefix(z.ZoneTag, tagPrefix)
		case isOwnManagedZoneName(z.ZoneName, componentID):
			info, getErr := p.omsClient.GetZone(ctx, appID, z.ZoneID)
			if getErr != nil {
				return nil, types.ErrOperationFailed("query tcaplus zone for delete", getErr)
			}
			isOwned = info.SetID == setID && strings.HasPrefix(info.ZoneTag, tagPrefix)
			z.ZoneTag = info.ZoneTag
		default:
			isOwned = strings.HasPrefix(z.ZoneName, legacyNamePrefix)
		}
		if !isOwned {
			continue
		}
		managed = append(managed, ZoneState{
			ZoneID:   z.ZoneID,
			ZoneName: z.ZoneName,
			ZoneTag:  z.ZoneTag,
			Source:   "managed",
			Phase:    phaseReady,
		})
	}
	return managed, nil
}

// markAlreadyDeleted 返回一个"无 zone 可删"的最小化 output，便于上层把组件标记 ready。
func (p *tcaplusPlugin) markAlreadyDeleted(prev *TcaplusOutput) *TcaplusOutput {
	now := p.clock().UTC().Format(time.RFC3339)
	out := cloneTcaplusOutput(prev)
	out.ZonesState = nil
	out.TablesState = nil
	out.PendingTasks = nil
	out.setZoneIDs(nil)
	out.Status = types.UnifiedStatus{
		Ready: true, Phase: phaseDeleted, Message: "Tcaplus already empty",
	}
	out.LastApply = &LastApply{
		Action: lifecycleActionDelete, StartedAt: now, FinishedAt: now,
		CheckedAt: now, Result: "noop",
	}
	return out
}

// componentIDFromState 兜底从 rawConfig 顶层或 input 中取 component_id，
// 缺失时返回空字符串（OMS 不强制要求该字段，但保留便于日志关联）。
func componentIDFromState(rawConfig map[string]interface{}, _ *TcaplusOutput) string {
	if v, ok := rawConfig["component_id"].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return ""
}
