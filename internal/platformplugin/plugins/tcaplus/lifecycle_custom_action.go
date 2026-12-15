package tcaplus

import (
	"context"
	"fmt"
	"sort"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// 模板声明的自定义动作名，同时作为 LastApply.Action 标识进行中的操作。
const (
	customActionTruncate = "truncate"
	customActionRebuild  = "rebuild"
)

// componentStatusRunning 对应平台组件状态 running，自定义动作只允许对运行中组件触发。
const componentStatusRunning = "running"

// ExecuteCustomAction 执行 Zone 级清档或重建，作用于组件全部 Zone，提交 OMS 事务后由 Get 推进至终态。
//
// 互斥与故障恢复以输出中的 pending_tasks 为准：
//   - 存在同名操作的 pending_tasks（任务重试或进程重启）：只委托 Get 推进，不重复提单；
//   - 存在其它操作或发布的 pending_tasks：拒绝执行。
//
// 两者均沿用 LastApply 中已生效的 package_sha256 / manifest_hash，保证后续无变更发布仍判定为 noop。
func (p *tcaplusPlugin) ExecuteCustomAction(
	ctx context.Context, action *pkgplugin.CustomActionContext, rawConfig map[string]any,
) (any, error) {
	if p.omsClient == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	ctx, err := p.bindOMSCredential(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	prev, err := parsePreviousOutput(rawConfig)
	if err != nil {
		return nil, err
	}
	if len(prev.PendingTasks) > 0 {
		if prev.LastApply != nil && prev.LastApply.Action == action.Name {
			return p.Get(ctx, rawConfig)
		}
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf(
			"tcaplus component has %d in-flight tasks of %q; retry after they finish",
			len(prev.PendingTasks), lastApplyAction(prev)))
	}
	switch action.Name {
	case customActionTruncate, customActionRebuild:
	default:
		return nil, types.ErrValidation("action", fmt.Sprintf("unsupported tcaplus custom action %q", action.Name))
	}
	if prev.SetID <= 0 || prev.AppID <= 0 || len(prev.ZonesState) == 0 {
		return nil, types.ErrPrerequisiteNotMet("tcaplus custom action requires zones created by a previous deploy")
	}
	if action.Name == customActionTruncate {
		return p.truncateZones(ctx, prev)
	}
	return p.rebuildZones(ctx, rawConfig, prev)
}

// truncateZones 对每个 Zone 内 tables_state 中未删除的表提交清档事务。
func (p *tcaplusPlugin) truncateZones(ctx context.Context, prev *TcaplusOutput) (*TcaplusOutput, error) {
	namesByZone := map[int64][]string{}
	total := 0
	for _, ts := range prev.TablesState {
		if ts.Phase == phaseDeleted {
			continue
		}
		namesByZone[ts.ZoneID] = append(namesByZone[ts.ZoneID], ts.TableName)
		total++
	}
	if total == 0 {
		return nil, types.ErrPrerequisiteNotMet("tcaplus component has no tables to truncate")
	}
	zoneIDs := stateZoneIDs(prev.ZonesState)
	if err := p.cleanZoneTrans(ctx, prev.SetID, prev.AppID, zoneIDs); err != nil {
		return nil, err
	}

	startedAt := p.clock().UTC().Format(time.RFC3339)
	out := cloneTcaplusOutput(prev)
	out.PendingTasks = nil
	for _, zoneID := range zoneIDs {
		names := namesByZone[zoneID]
		if len(names) == 0 {
			continue
		}
		results, err := p.omsClient.TruncateTables(ctx, TruncateTablesRequest{
			SetID: prev.SetID, AppID: prev.AppID, ZoneID: zoneID, TableNames: names,
		})
		if err != nil {
			return nil, types.ErrOperationFailed(fmt.Sprintf("truncate tcaplus tables in zone %d", zoneID), err)
		}
		for i := range out.TablesState {
			ts := &out.TablesState[i]
			if ts.ZoneID != zoneID || ts.Phase == phaseDeleted {
				continue
			}
			res, _ := findTableTransResult(results, ts.TableName)
			ts.Operation = tableOperationTruncate
			ts.TransactionID = res.TransactionID
			ts.Phase = transactionPhaseFromID(res.TransactionID)
			ts.Message = res.Message
			if res.TransactionID != "" {
				out.PendingTasks = append(out.PendingTasks, PendingTask{
					Kind: pendingKindTransaction, RefID: res.TransactionID,
					Scope: pendingScopeTable, ZoneID: zoneID, TableName: ts.TableName,
				})
			}
		}
	}
	p.finishCustomAction(out, prev, customActionTruncate, startedAt, nil)
	p.logger.Info("tcaplus truncate submitted",
		zap.Int64("set_id", out.SetID),
		zap.Int("table_count", total),
		zap.Int("pending_task_count", len(out.PendingTasks)),
	)
	return out, nil
}

// rebuildZones 按已发布的表结构来源重新拉包，sha256 与已生效版本一致时对包内全部表删表重建。
// 孤儿表（不在包内）不参与重建，保留原状态。
func (p *tcaplusPlugin) rebuildZones(
	ctx context.Context, rawConfig map[string]any, prev *TcaplusOutput,
) (*TcaplusOutput, error) {
	var input createInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}
	if !input.CreateTables || prev.SchemaResolved == nil || prev.SchemaResolved.PackageSHA256 == "" {
		return nil, types.ErrPrerequisiteNotMet("tcaplus rebuild requires an applied schema package")
	}
	if p.resolver == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus schema resolver is not configured")
	}
	input.SetID, input.AppID = prev.SetID, prev.AppID

	manifest, err := p.resolveSchema(ctx, input)
	if types.GetErrorCode(err) == types.ErrCodeOperationFailed {
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf("applied tcaplus schema package is unavailable: %v", err))
	}
	if err != nil {
		return nil, err
	}
	if manifest.PackageSHA256 != prev.SchemaResolved.PackageSHA256 {
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf(
			"tcaplus schema package changed (applied sha256 %s, resolved %s); deploy the new version instead of rebuild",
			prev.SchemaResolved.PackageSHA256, manifest.PackageSHA256))
	}
	if len(manifest.Tables) == 0 {
		return nil, types.ErrPrerequisiteNotMet("applied tcaplus schema package has no tables to rebuild")
	}
	zoneIDs := stateZoneIDs(prev.ZonesState)
	if err := p.cleanZoneTrans(ctx, prev.SetID, prev.AppID, zoneIDs); err != nil {
		return nil, err
	}

	startedAt := p.clock().UTC().Format(time.RFC3339)
	out := cloneTcaplusOutput(prev)
	out.PendingTasks = nil
	out.TablesState = nil
	diff := DiffSummary{}
	for _, zoneID := range zoneIDs {
		prevByName := map[string]TableState{}
		for _, ts := range prev.TablesState {
			if ts.ZoneID == zoneID {
				prevByName[ts.TableName] = ts
			}
		}
		attachments, err := p.omsClient.UploadAttachments(ctx, UploadAttachmentsRequest{
			SetID: prev.SetID, AppID: prev.AppID, ZoneID: zoneID, Tables: manifest.Tables,
		})
		if err != nil {
			return nil, types.ErrOperationFailed("upload tcaplus attachments", err)
		}
		zoneOut := &zoneUpdateOutput{}
		if err := p.submitRebuild(ctx, rebuildRequest{
			Input: input, ZoneID: zoneID, Tables: manifest.Tables,
			AttachmentMap: attachments, Prev: prevByName, Output: zoneOut, Diff: &diff,
		}); err != nil {
			return nil, err
		}
		rebuilt := map[string]struct{}{}
		for _, ts := range zoneOut.TableStates {
			rebuilt[ts.TableName] = struct{}{}
		}
		for _, ts := range prev.TablesState {
			if _, ok := rebuilt[ts.TableName]; ts.ZoneID == zoneID && !ok {
				out.TablesState = append(out.TablesState, ts)
			}
		}
		out.TablesState = append(out.TablesState, zoneOut.TableStates...)
		out.PendingTasks = append(out.PendingTasks, zoneOut.PendingTasks...)
	}
	sort.Slice(out.TablesState, func(i, j int) bool {
		if out.TablesState[i].ZoneID == out.TablesState[j].ZoneID {
			return out.TablesState[i].TableName < out.TablesState[j].TableName
		}
		return out.TablesState[i].ZoneID < out.TablesState[j].ZoneID
	})
	p.finishCustomAction(out, prev, customActionRebuild, startedAt, nonEmptyDiff(diff))
	p.logger.Info("tcaplus rebuild submitted",
		zap.Int64("set_id", out.SetID),
		zap.Strings("rebuilt_tables", diff.Rebuilt),
		zap.Int("pending_task_count", len(out.PendingTasks)),
	)
	return out, nil
}

// finishCustomAction 写入操作后的状态与 LastApply，沿用操作前已生效的版本标识。
func (p *tcaplusPlugin) finishCustomAction(
	out, prev *TcaplusOutput, action, startedAt string, diff *DiffSummary,
) {
	if len(out.PendingTasks) == 0 {
		out.Status = types.UnifiedStatus{Ready: true, Phase: phaseReady, Message: fmt.Sprintf("Tcaplus %s applied", action)}
	} else {
		out.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   phaseAwaitingTransaction,
			Message: fmt.Sprintf("waiting for %d Tcaplus %s transactions", len(out.PendingTasks), action),
		}
	}
	finishedAt := p.clock().UTC().Format(time.RFC3339)
	out.LastApply = &LastApply{
		Action:      action,
		StartedAt:   startedAt,
		FinishedAt:  finishedAt,
		CheckedAt:   finishedAt,
		Result:      applyResultFromStatus(out.Status),
		DiffSummary: diff,
	}
	if prev.LastApply != nil {
		out.LastApply.PackageSHA256 = prev.LastApply.PackageSHA256
		out.LastApply.ManifestHash = prev.LastApply.ManifestHash
	}
}

// rejectWhileCustomActionPending 在清档或重建事务未终态时拒绝 Update / Delete，
// 避免发布委托 Get 冒充成功，或销毁与进行中的操作交错。
func rejectWhileCustomActionPending(rawConfig map[string]any, lifecycle string) error {
	prev, err := parsePreviousOutput(rawConfig)
	if err != nil || len(prev.PendingTasks) == 0 || prev.LastApply == nil {
		return nil
	}
	switch prev.LastApply.Action {
	case customActionTruncate, customActionRebuild:
		return types.ErrPrerequisiteNotMet(fmt.Sprintf(
			"tcaplus %s is in progress (%d pending tasks); %s is rejected until it finishes",
			prev.LastApply.Action, len(prev.PendingTasks), lifecycle))
	}
	return nil
}

func lastApplyAction(out *TcaplusOutput) string {
	if out.LastApply == nil {
		return ""
	}
	return out.LastApply.Action
}
