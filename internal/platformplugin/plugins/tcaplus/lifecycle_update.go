package tcaplus

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// Update 按"新版本表结构包"对 Tcaplus Zone 内的表做幂等变更。
//
// 主路径：
//   - pending_tasks 非空 → 转 Get（让上一次的事务先收敛，避免堆积）
//   - create_tables=false → noop（仅建区组件创建后无可更新内容）
//   - sha256 与 LastApply.PackageSHA256 一致且无失败表 → noop，仅刷 CheckedAt 与 status
//   - 否则：CleanZoneTrans → diff Zone 表 → 上传 attachment → TdrModifyCheck 分类
//     → ModifyTables / RebuildTables / Apply 新表 / Delete 删除表 / orphan 标记
//
// 不在本函数 sleep 等待 rebuild 完成；rebuild 事务成功后由 Get 登记
// pending_tasks(kind=post_rebuild_wait)，满 ≥180s 后接力发起 TruncateTables。
func (p *tcaplusPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if p.resolver == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus schema resolver is not configured")
	}
	if p.omsClient == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	ctx, err := p.bindOMSCredential(ctx, rawConfig)
	if err != nil {
		return nil, err
	}

	if err := rejectWhileCustomActionPending(rawConfig, lifecycleActionUpdate); err != nil {
		return nil, err
	}
	// 有未终态事务时一律先 Get：避免叠加新 Update 撞上"上一次还卡着"的工单。
	if len(readPendingTasks(rawConfig)) > 0 {
		return p.Get(ctx, rawConfig)
	}

	var input createInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}

	// prevOutput 必须先解析，set_id / app_id 以历史输出为准（Update 不要求用户重新填写）
	prevOutput, err := parsePreviousOutput(rawConfig)
	if err != nil {
		return nil, err
	}
	if len(prevOutput.ZonesState) == 0 {
		return nil, types.ErrPrerequisiteNotMet(
			"tcaplus update requires existing zones_state from previous create/update",
		)
	}

	// 用 prevOutput 回填 set_id / app_id，避免前端未传时校验失败
	if input.SetID <= 0 {
		input.SetID = prevOutput.SetID
	}
	if input.AppID <= 0 {
		input.AppID = prevOutput.AppID
	}

	if err := validateUpdateInput(input); err != nil {
		return nil, err
	}
	if !input.CreateTables {
		return p.noopUpdate(prevOutput, nil), nil
	}

	manifest, err := p.resolveSchema(ctx, input)
	if err != nil {
		return nil, err
	}

	// SHA 一致即视为 noop：让上层重试不变成 OMS 写入。存在表结构失败的表时需重新提交，不视为 noop。
	if prevOutput.LastApply != nil &&
		prevOutput.LastApply.PackageSHA256 != "" &&
		prevOutput.LastApply.PackageSHA256 == manifest.PackageSHA256 &&
		!hasSchemaFailedTables(prevOutput) {
		return p.noopUpdate(prevOutput, manifest), nil
	}

	if err := p.cleanZoneTrans(ctx, input.SetID, input.AppID, stateZoneIDs(prevOutput.ZonesState)); err != nil {
		return nil, err
	}

	startedAt := p.clock().UTC().Format(time.RFC3339)
	output := &TcaplusOutput{
		SetID:          input.SetID,
		AppID:          input.AppID,
		SchemaResolved: manifestToSchemaResolved(manifest),
		ZonesState:     cloneZonesState(prevOutput.ZonesState),
	}
	output.setZoneIDs(stateZoneIDs(prevOutput.ZonesState))
	diffSummary := DiffSummary{}
	for _, zone := range output.ZonesState {
		zoneOutput, zoneDiff, applyErr := p.applyZoneUpdate(ctx, zoneUpdateRequest{
			Input:    input,
			Zone:     zone,
			Manifest: manifest,
			Prev:     prevOutput.TablesState,
		})
		if applyErr != nil {
			return nil, applyErr
		}
		output.TablesState = append(output.TablesState, zoneOutput.TableStates...)
		output.PendingTasks = append(output.PendingTasks, zoneOutput.PendingTasks...)
		mergeDiff(&diffSummary, zoneDiff)
	}
	sort.Slice(output.TablesState, func(i, j int) bool {
		if output.TablesState[i].ZoneID == output.TablesState[j].ZoneID {
			return output.TablesState[i].TableName < output.TablesState[j].TableName
		}
		return output.TablesState[i].ZoneID < output.TablesState[j].ZoneID
	})

	finishedAt := p.clock().UTC().Format(time.RFC3339)
	if len(output.PendingTasks) == 0 {
		output.Status = types.UnifiedStatus{Ready: true, Phase: phaseReady, Message: "Tcaplus update applied"}
	} else {
		output.Status = types.UnifiedStatus{
			Ready: false,
			Phase: phaseAwaitingTransaction,
			Message: fmt.Sprintf("waiting for %d Tcaplus update transactions",
				len(output.PendingTasks)),
		}
	}
	output.LastApply = &LastApply{
		Action:        lifecycleActionUpdate,
		PackageSHA256: manifest.PackageSHA256,
		ManifestHash:  manifest.ManifestHash,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		CheckedAt:     finishedAt,
		Result:        applyResultFromStatus(output.Status),
		DiffSummary:   nonEmptyDiff(diffSummary),
	}

	p.logger.Info("tcaplus update submitted",
		zap.String("component_id", input.ComponentID),
		zap.Int64("set_id", input.SetID),
		zap.Int("zone_count", len(output.ZonesState)),
		zap.Int("table_state_count", len(output.TablesState)),
		zap.Int("pending_task_count", len(output.PendingTasks)),
		zap.Strings("modified_tables", diffSummary.Modified),
		zap.Strings("rebuilt_tables", diffSummary.Rebuilt),
		zap.Strings("added_tables", diffSummary.Added),
		zap.Strings("deleted_tables", diffSummary.Deleted),
		zap.Strings("orphaned_tables", diffSummary.Orphaned),
	)
	return output, nil
}

// noopUpdate 构造一个仅刷新 CheckedAt / status 的 output。
// manifest 为 nil 表示仅建区组件（create_tables=false），没有表结构包。
func (p *tcaplusPlugin) noopUpdate(prev *TcaplusOutput, manifest *bkrepo.Manifest) *TcaplusOutput {
	out := cloneTcaplusOutput(prev)
	out.setZoneIDs(stateZoneIDs(out.ZonesState))
	for i := range out.TablesState {
		if ts := &out.TablesState[i]; ts.Phase == phaseFailed && ts.Operation == tableOperationTruncate {
			ts.Phase = phaseReady
		}
	}
	if out.LastApply == nil {
		out.LastApply = &LastApply{Action: lifecycleActionUpdate}
	}
	message := "Tcaplus zones unchanged (tables skipped)"
	if manifest != nil {
		out.SchemaResolved = manifestToSchemaResolved(manifest)
		if out.LastApply.PackageSHA256 == "" {
			out.LastApply.PackageSHA256 = manifest.PackageSHA256
		}
		message = "Tcaplus schema package unchanged"
	}
	out.LastApply.CheckedAt = p.clock().UTC().Format(time.RFC3339)
	out.LastApply.Result = "noop"
	out.Status = types.UnifiedStatus{Ready: true, Phase: phaseReady, Message: message}
	p.logger.Info("tcaplus update noop", zap.String("message", message))
	return out
}

type zoneUpdateRequest struct {
	Input    createInput
	Zone     ZoneState
	Manifest *bkrepo.Manifest
	Prev     []TableState
}

type zoneUpdateOutput struct {
	TableStates  []TableState
	PendingTasks []PendingTask
}

// applyZoneUpdate 处理单个 Zone 的更新流程，按计划 #### Update 节落地分发逻辑。
func (p *tcaplusPlugin) applyZoneUpdate(
	ctx context.Context,
	req zoneUpdateRequest,
) (*zoneUpdateOutput, *DiffSummary, error) {
	now := p.clock().UTC().Format(time.RFC3339)
	prevByName := map[string]TableState{}
	for _, ts := range req.Prev {
		if ts.ZoneID == req.Zone.ZoneID {
			prevByName[ts.TableName] = ts
		}
	}
	manifestByName := map[string]bkrepo.TableFile{}
	for _, f := range req.Manifest.Tables {
		manifestByName[f.Name] = f
	}

	// 支持 1-文件-N-表：在 prev state 中按 SourceFile 建立反查索引。
	// 当 bkrepo 文件名与 OMS 表名不一致时（如一个 TDR 文件定义多张表），
	// 可用 SourceFile 将 prev state 与 manifest 文件关联。
	prevBySourceFile := map[string][]TableState{} // sourceFile → 该文件下所有表的 prev state
	manifestSourceFiles := map[string]bool{}
	for _, ts := range prevByName {
		if ts.SourceFile != "" {
			prevBySourceFile[ts.SourceFile] = append(prevBySourceFile[ts.SourceFile], ts)
		}
	}
	for _, f := range req.Manifest.Tables {
		if f.SourceFile != "" {
			manifestSourceFiles[f.SourceFile] = true
		}
	}

	// 新增（manifest 有，prev state 无） / 已存在（双方都有） / 删除（prev 有，manifest 无）
	// 匹配优先级：① 直接名称匹配（1:1 约定）② SourceFile 匹配（1-文件-N-表场景）
	var newTables, existingTables []bkrepo.TableFile
	for _, f := range req.Manifest.Tables {
		_, nameMatch := prevByName[f.Name]
		_, sourceMatch := prevBySourceFile[f.SourceFile]
		if nameMatch || sourceMatch {
			existingTables = append(existingTables, f)
		} else {
			newTables = append(newTables, f)
		}
	}
	var removedNames []string
	for name, ts := range prevByName {
		inManifestByName := manifestByName[name].Name != ""
		inManifestBySource := ts.SourceFile != "" && manifestSourceFiles[ts.SourceFile]
		if !inManifestByName && !inManifestBySource {
			removedNames = append(removedNames, name)
		}
	}
	sort.Strings(removedNames)

	output := &zoneUpdateOutput{}
	diff := &DiffSummary{}

	newTableNames := make([]string, 0, len(newTables))
	for _, f := range newTables {
		newTableNames = append(newTableNames, f.Name)
	}
	p.logger.Info("tcaplus zone update plan",
		zap.Int64("zone_id", req.Zone.ZoneID),
		zap.Int("new_tables", len(newTables)),
		zap.Int("existing_tables", len(existingTables)),
		zap.Strings("removed_tables", removedNames),
		zap.Strings("added_files", newTableNames),
	)

	// 现有表分类：sha256 与 prev 一致且未失败则 unchanged；否则上传 attachment 后做 TdrModifyCheck
	// 对于 1-文件-N-表：该 SourceFile 下的 prev state 须全部未失败，并比较其 SchemaHash。
	var unchangedTables, candidateTables []bkrepo.TableFile
	for _, f := range existingTables {
		prevStates := prevBySourceFile[f.SourceFile]
		if ts, ok := prevByName[f.Name]; ok {
			prevStates = []TableState{ts}
		}
		if prevUnchanged(prevStates, f.SHA256) {
			unchangedTables = append(unchangedTables, f)
		} else {
			candidateTables = append(candidateTables, f)
		}
	}
	for _, f := range unchangedTables {
		if ts, ok := prevByName[f.Name]; ok {
			// 1:1 直接复制 prev state
			output.TableStates = append(output.TableStates, TableState{
				ZoneID:     req.Zone.ZoneID,
				TableName:  f.Name,
				Format:     f.Format,
				SourceFile: f.SourceFile,
				SchemaHash: f.SHA256,
				Owned:      true,
				Operation:  tableOperationNoop,
				Phase:      phaseReady,
				Message:    ts.Message,
			})
			diff.Unchanged = append(diff.Unchanged, f.Name)
		} else {
			// 1-文件-N-表：为 SourceFile 下每张表复制 prev state
			for _, ts := range prevBySourceFile[f.SourceFile] {
				restored := ts
				restored.Format = f.Format
				restored.SchemaHash = f.SHA256
				restored.Operation = tableOperationNoop
				restored.Phase = phaseReady
				output.TableStates = append(output.TableStates, restored)
				diff.Unchanged = append(diff.Unchanged, ts.TableName)
			}
		}
	}

	// 分类后调度
	if len(candidateTables) > 0 {
		attachmentMap, err := p.omsClient.UploadAttachments(ctx, UploadAttachmentsRequest{
			SetID:  req.Input.SetID,
			AppID:  req.Input.AppID,
			ZoneID: req.Zone.ZoneID,
			Tables: candidateTables,
		})
		if err != nil {
			return nil, nil, types.ErrOperationFailed("upload tcaplus attachments", err)
		}
		candidateTables, attachmentMap = expandTablesBySourceFile(candidateTables, prevByName, attachmentMap)
		checkRes, checkErr := p.omsClient.TdrModifyCheck(ctx, TdrModifyCheckRequest{
			SetID:         req.Input.SetID,
			AppID:         req.Input.AppID,
			ZoneID:        req.Zone.ZoneID,
			Tables:        candidateTables,
			AttachmentIDs: attachmentMap,
			ComponentID:   req.Input.ComponentID,
		})
		if checkErr != nil {
			return nil, nil, types.ErrOperationFailed("tdr modify check tcaplus tables", checkErr)
		}
		buckets := classifyCandidateTables(candidateTables, checkRes)
		if err := p.applyTableBuckets(ctx, applyBucketsRequest{
			Input:         req.Input,
			Zone:          req.Zone,
			Buckets:       buckets,
			AttachmentMap: attachmentMap,
			Prev:          prevByName,
			Now:           now,
			Output:        output,
			Diff:          diff,
		}); err != nil {
			return nil, nil, err
		}
	}

	if len(newTables) > 0 {
		// ApplyTables 内部已包含 UploadAttachments，无需在此重复上传。
		applyRes, applyErr := p.omsClient.ApplyTables(ctx, ApplyTablesRequest{
			SetID:          req.Input.SetID,
			AppID:          req.Input.AppID,
			ZoneID:         req.Zone.ZoneID,
			Tables:         newTables,
			PackageSHA256:  req.Manifest.PackageSHA256,
			ManifestHash:   req.Manifest.ManifestHash,
			ComponentID:    req.Input.ComponentID,
			SchemaFullPath: req.Manifest.FullPath,
		})
		if applyErr != nil {
			return nil, nil, types.ErrOperationFailed("apply new tcaplus tables", applyErr)
		}
		if err := appendAppliedTables(output, req.Zone.ZoneID, newTables, applyRes,
			tableOperationCreate, &diff.Added); err != nil {
			return nil, nil, err
		}
	}

	// `now` 字段当前只在删除/orphan 路径未用，但保留参数便于后续扩展（DiffSummary.OrphanedAt 等）
	_ = now

	// 删除：按 keep_data 选择 orphan 还是 DeleteTables
	if len(removedNames) > 0 {
		if req.Input.KeepData {
			for _, name := range removedNames {
				prev := prevByName[name]
				prev.Phase = phaseOrphaned
				prev.Operation = tableOperationNoop
				prev.Message = "kept because keep_data=true; removed from manifest"
				output.TableStates = append(output.TableStates, prev)
				diff.Orphaned = append(diff.Orphaned, name)
			}
		} else {
			// 删表事务沿用 kind=transaction，成功后按 operation=delete 从 tables_state 移除。
			// 不复用 delete_transaction：Delete 会把该 kind 视为自身遗留任务并委托 Get，导致销毁被跳过。
			delRes, err := p.omsClient.DeleteTables(ctx, DeleteTablesRequest{
				SetID:       req.Input.SetID,
				AppID:       req.Input.AppID,
				ZoneID:      req.Zone.ZoneID,
				TableNames:  removedNames,
				ComponentID: req.Input.ComponentID,
			})
			if err != nil {
				return nil, nil, types.ErrOperationFailed("delete removed tcaplus tables", err)
			}
			for _, name := range removedNames {
				prev := prevByName[name]
				res, _ := findTableTransResult(delRes, name)
				prev.Operation = tableOperationDelete
				prev.TransactionID = res.TransactionID
				prev.Phase = transactionPhaseFromID(res.TransactionID)
				prev.Message = res.Message
				output.TableStates = append(output.TableStates, prev)
				if res.TransactionID != "" {
					output.PendingTasks = append(output.PendingTasks, PendingTask{
						Kind:      pendingKindTransaction,
						RefID:     res.TransactionID,
						Scope:     "table",
						ZoneID:    req.Zone.ZoneID,
						TableName: name,
					})
				}
				diff.Deleted = append(diff.Deleted, name)
			}
		}
	}

	return output, diff, nil
}

// candidateBuckets 是 TdrModifyCheck 结果按 manifest 还原后的三类候选表。
type candidateBuckets struct {
	DiffField     []bkrepo.TableFile
	InvalidModify []bkrepo.TableFile
	OnlyFile      []bkrepo.TableFile
}

// classifyCandidateTables 把 TdrCheckResult 的字符串名映射回 manifest 的 TableFile，
// 缺失的表保留在 OnlyFile 兜底（OMS 旧返回某些场景仅声明 "diff_field"，不声明 only_file）。
func classifyCandidateTables(candidates []bkrepo.TableFile, res *TdrCheckResult) candidateBuckets {
	byName := make(map[string]bkrepo.TableFile, len(candidates))
	for _, t := range candidates {
		byName[t.Name] = t
	}
	out := candidateBuckets{}
	used := map[string]struct{}{}
	collect := func(names []string, sink *[]bkrepo.TableFile) {
		for _, name := range names {
			tf, ok := byName[name]
			if !ok {
				continue
			}
			if _, already := used[name]; already {
				continue
			}
			used[name] = struct{}{}
			*sink = append(*sink, tf)
		}
	}
	collect(res.DiffFieldTables, &out.DiffField)
	collect(res.InvalidModifyTables, &out.InvalidModify)
	collect(res.OnlyFileTables, &out.OnlyFile)
	// 未被三类覆盖的候选表退化为 DiffField，让 OMS ModifyTables 自己再校验一次
	for _, t := range candidates {
		if _, ok := used[t.Name]; ok {
			continue
		}
		out.DiffField = append(out.DiffField, t)
	}
	return out
}

type applyBucketsRequest struct {
	Input         createInput
	Zone          ZoneState
	Buckets       candidateBuckets
	AttachmentMap map[string]int64
	Prev          map[string]TableState
	Now           string
	Output        *zoneUpdateOutput
	Diff          *DiffSummary
}

// applyTableBuckets 根据 TdrModifyCheck 分类调用 Modify / Rebuild / Apply。
//
// keep_data 校验：
//   - InvalidModify + keep_data=true → 立刻拒绝（VALIDATION_ERROR）
//   - InvalidModify + keep_data=false：XML → RebuildTables（重建成功后由 Get 登记清档等待）；
//     Proto → DeleteTables + ApplyTables（OMS 限制 proto 表 invalid modify 不能就地 rebuild）
//   - DiffField → ModifyTables
//   - OnlyFile → ApplyTables（追加新表）
func (p *tcaplusPlugin) applyTableBuckets(
	ctx context.Context,
	req applyBucketsRequest,
) error {
	zoneID := req.Zone.ZoneID
	if len(req.Buckets.DiffField) > 0 {
		res, err := p.omsClient.ModifyTables(ctx, TableMutationRequest{
			SetID:         req.Input.SetID,
			AppID:         req.Input.AppID,
			ZoneID:        zoneID,
			Tables:        req.Buckets.DiffField,
			AttachmentIDs: subsetAttachments(req.AttachmentMap, req.Buckets.DiffField),
			ComponentID:   req.Input.ComponentID,
		})
		if err != nil {
			return types.ErrOperationFailed("modify tcaplus tables", err)
		}
		p.appendMutationStates(zoneID, req.Buckets.DiffField, res, tableOperationModify,
			req.AttachmentMap, req.Prev, req.Output, req.Diff, &req.Diff.Modified)
	}
	if len(req.Buckets.InvalidModify) > 0 {
		if req.Input.KeepData {
			names := tableNamesFromFiles(req.Buckets.InvalidModify)
			return types.ErrValidation(
				"keep_data",
				fmt.Sprintf("invalid_modify tables %v require keep_data=false to rebuild/recreate", names),
			)
		}
		if err := p.submitRebuild(ctx, rebuildRequest{
			Input:         req.Input,
			ZoneID:        zoneID,
			Tables:        req.Buckets.InvalidModify,
			AttachmentMap: req.AttachmentMap,
			Prev:          req.Prev,
			Output:        req.Output,
			Diff:          req.Diff,
		}); err != nil {
			return err
		}
	}
	if len(req.Buckets.OnlyFile) > 0 {
		onlyFileTables := req.Buckets.OnlyFile
		applyRes, err := p.omsClient.ApplyTables(ctx, ApplyTablesRequest{
			SetID:          req.Input.SetID,
			AppID:          req.Input.AppID,
			ZoneID:         zoneID,
			Tables:         onlyFileTables,
			ComponentID:    req.Input.ComponentID,
			SchemaFullPath: "",
		})
		if err != nil {
			return types.ErrOperationFailed("apply only_file tcaplus tables", err)
		}
		if err := appendAppliedTables(req.Output, zoneID, onlyFileTables, applyRes,
			tableOperationCreate, &req.Diff.Added); err != nil {
			return err
		}
	}
	return nil
}

type rebuildRequest struct {
	Input         createInput
	ZoneID        int64
	Tables        []bkrepo.TableFile
	AttachmentMap map[string]int64
	Prev          map[string]TableState
	Output        *zoneUpdateOutput
	Diff          *DiffSummary
}

// submitRebuild 提交单个 Zone 内表的删表重建，供 Update 的不兼容改表与 rebuild 动作共用。
// XML 表走 RebuildTables，重建事务成功后由 Get 登记清档等待；
// Proto 表先 DeleteTables 再 ApplyTables（OMS 限制 proto 表不能就地 rebuild）。
func (p *tcaplusPlugin) submitRebuild(ctx context.Context, req rebuildRequest) error {
	zoneID := req.ZoneID
	tables, attachments := expandTablesBySourceFile(req.Tables, req.Prev, req.AttachmentMap)
	xmlTables, protoTables := splitByFormat(tables)
	if len(xmlTables) > 0 {
		res, err := p.omsClient.RebuildTables(ctx, TableMutationRequest{
			SetID:         req.Input.SetID,
			AppID:         req.Input.AppID,
			ZoneID:        zoneID,
			Tables:        xmlTables,
			AttachmentIDs: subsetAttachments(attachments, xmlTables),
			ComponentID:   req.Input.ComponentID,
		})
		if err != nil {
			return types.ErrOperationFailed("rebuild tcaplus tables", err)
		}
		p.appendMutationStates(zoneID, xmlTables, res, tableOperationRebuild,
			attachments, req.Prev, req.Output, req.Diff, &req.Diff.Rebuilt)
	}
	if len(protoTables) > 0 {
		delRes, err := p.omsClient.DeleteTables(ctx, DeleteTablesRequest{
			SetID:       req.Input.SetID,
			AppID:       req.Input.AppID,
			ZoneID:      zoneID,
			TableNames:  tableNamesFromFiles(protoTables),
			ComponentID: req.Input.ComponentID,
		})
		if err != nil {
			return types.ErrOperationFailed("delete tcaplus tables for proto recreate", err)
		}
		// SkipExistenceCheck=true：Delete 是异步事务，调 Apply 时表仍存在于 OMS，
		// 不能做幂等检查（会错误跳过建表）。OMS 会在 delete 任务完成后执行 apply 任务。
		// ApplyTables 按文件解析出表，同一文件只提交一次。
		protoFiles := uniqueBySourceFile(protoTables)
		applyRes, err := p.omsClient.ApplyTables(ctx, ApplyTablesRequest{
			SetID:              req.Input.SetID,
			AppID:              req.Input.AppID,
			ZoneID:             zoneID,
			Tables:             protoFiles,
			PackageSHA256:      "",
			ManifestHash:       "",
			ComponentID:        req.Input.ComponentID,
			SchemaFullPath:     "",
			SkipExistenceCheck: true,
		})
		if err != nil {
			return types.ErrOperationFailed("re-apply tcaplus tables after delete", err)
		}
		// 同一张表会产生两个事务：delete 与 apply；都进入 pending_tasks。
		for _, delResult := range delRes {
			if delResult.TransactionID != "" {
				req.Output.PendingTasks = append(req.Output.PendingTasks, PendingTask{
					Kind: pendingKindTransaction, RefID: delResult.TransactionID,
					Scope: pendingScopeTable, ZoneID: zoneID, TableName: delResult.TableName,
				})
			}
		}
		if err := appendAppliedTables(req.Output, zoneID, protoFiles, applyRes,
			tableOperationRebuild, &req.Diff.Rebuilt); err != nil {
			return err
		}
	}
	return nil
}

// appendAppliedTables 把 ApplyTables 结果写入 zone 输出，并把实际表名追加到 diffSink。
func appendAppliedTables(
	output *zoneUpdateOutput,
	zoneID int64,
	files []bkrepo.TableFile,
	results []TableApplyResult,
	operation string,
	diffSink *[]string,
) error {
	states, pending, err := buildTableApplyState(zoneID, files, results, operation)
	if err != nil {
		return types.ErrInternal(err)
	}
	output.TableStates = append(output.TableStates, states...)
	output.PendingTasks = append(output.PendingTasks, pending...)
	for _, ts := range states {
		*diffSink = append(*diffSink, ts.TableName)
	}
	return nil
}

// prevUnchanged 判断一个表结构文件对应的历史表是否无需变更：存在历史记录、无表结构失败且摘要一致。
func prevUnchanged(prevStates []TableState, sha256 string) bool {
	if len(prevStates) == 0 {
		return false
	}
	for _, ts := range prevStates {
		if isSchemaFailed(ts) || ts.SchemaHash == "" || ts.SchemaHash != sha256 {
			return false
		}
	}
	return true
}

// isSchemaFailed 判断表是否处于表结构类操作失败：清档失败不改变表结构，发布时按未变更处理并恢复就绪。
func isSchemaFailed(ts TableState) bool {
	return ts.Phase == phaseFailed && ts.Operation != tableOperationTruncate
}

func hasSchemaFailedTables(output *TcaplusOutput) bool {
	for _, ts := range output.TablesState {
		if isSchemaFailed(ts) {
			return true
		}
	}
	return false
}

// appendMutationStates 把 ModifyTables / RebuildTables 的返回值统一写入 TablesState/PendingTasks。
func (p *tcaplusPlugin) appendMutationStates(
	zoneID int64,
	tables []bkrepo.TableFile,
	results []TableTransactionResult,
	operation string,
	attachments map[string]int64,
	prev map[string]TableState,
	output *zoneUpdateOutput,
	_ *DiffSummary,
	diffSink *[]string,
) {
	for _, t := range tables {
		res, _ := findTableTransResult(results, t.Name)
		_, owned := prev[t.Name]
		// 已存在表更新后保持原 Owned 属性；未知表（理论不会发生）按 true 处理。
		ownedFlag := true
		if owned {
			ownedFlag = prev[t.Name].Owned || ownedFlag
		}
		output.TableStates = append(output.TableStates, TableState{
			ZoneID:        zoneID,
			TableName:     t.Name,
			Format:        t.Format,
			SourceFile:    t.SourceFile,
			SchemaHash:    t.SHA256,
			AttachmentID:  attachments[t.Name],
			Operation:     operation,
			TransactionID: res.TransactionID,
			Owned:         ownedFlag,
			Phase:         transactionPhaseFromID(res.TransactionID),
			Message:       res.Message,
		})
		if res.TransactionID != "" {
			output.PendingTasks = append(output.PendingTasks, PendingTask{
				Kind:      pendingKindTransaction,
				RefID:     res.TransactionID,
				Scope:     "table",
				ZoneID:    zoneID,
				TableName: t.Name,
			})
		}
		*diffSink = append(*diffSink, t.Name)
	}
}

// expandTablesBySourceFile 把表结构文件展开为文件内已生效的表，供按表名提交的 OMS 接口使用。
// 一个文件可定义多张表且表名可与文件名不同：未按表名命中 prev 的文件，按 prev 中同一 source_file
// 的现役表展开，每张表沿用该文件的附件；按表名命中或无历史记录的文件保持原样。
func expandTablesBySourceFile(
	files []bkrepo.TableFile, prev map[string]TableState, attachments map[string]int64,
) ([]bkrepo.TableFile, map[string]int64) {
	namesBySource := map[string][]string{}
	for name, ts := range prev {
		if ts.SourceFile == "" || ts.Phase == phaseDeleted || ts.Phase == phaseOrphaned {
			continue
		}
		namesBySource[ts.SourceFile] = append(namesBySource[ts.SourceFile], name)
	}
	outFiles := make([]bkrepo.TableFile, 0, len(files))
	outAttachments := make(map[string]int64, len(attachments))
	for _, f := range files {
		names := []string{f.Name}
		if _, ok := prev[f.Name]; !ok && len(namesBySource[f.SourceFile]) > 0 {
			names = append([]string(nil), namesBySource[f.SourceFile]...)
			sort.Strings(names)
		}
		for _, name := range names {
			table := f
			table.Name = name
			outFiles = append(outFiles, table)
			if id, ok := attachments[f.Name]; ok {
				outAttachments[name] = id
			}
		}
	}
	return outFiles, outAttachments
}

// uniqueBySourceFile 按来源文件去重，供按文件解析表的 ApplyTables 使用。
func uniqueBySourceFile(tables []bkrepo.TableFile) []bkrepo.TableFile {
	seen := make(map[string]struct{}, len(tables))
	out := make([]bkrepo.TableFile, 0, len(tables))
	for _, t := range tables {
		key := t.SourceFile
		if key == "" {
			key = t.Name
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func subsetAttachments(all map[string]int64, tables []bkrepo.TableFile) map[string]int64 {
	out := make(map[string]int64, len(tables))
	for _, t := range tables {
		if id, ok := all[t.Name]; ok {
			out[t.Name] = id
		}
	}
	return out
}

func splitByFormat(tables []bkrepo.TableFile) (xmls, protos []bkrepo.TableFile) {
	for _, t := range tables {
		switch strings.ToLower(t.Format) {
		case "xml":
			xmls = append(xmls, t)
		case "proto":
			protos = append(protos, t)
		default:
			// 未知格式按 XML 保守处理（多数 TDR 表为 XML）
			xmls = append(xmls, t)
		}
	}
	return xmls, protos
}

func findTableTransResult(results []TableTransactionResult, name string) (TableTransactionResult, bool) {
	for _, r := range results {
		if r.TableName == name {
			return r, true
		}
	}
	return TableTransactionResult{}, false
}

func transactionPhaseFromID(id string) string {
	if id == "" {
		return phaseReady
	}
	return phaseAwaitingTransaction
}

// parsePreviousOutput 从 rawConfig 解析历史 state，rawConfig 顶层与 output_values 嵌套都兼容。
func parsePreviousOutput(rawConfig map[string]interface{}) (*TcaplusOutput, error) {
	var out TcaplusOutput
	if err := types.ParseConfig(rawConfig, &out); err != nil {
		return nil, err
	}
	if len(out.ZonesState) == 0 {
		if nested, ok := rawConfig["output_values"].(map[string]interface{}); ok && len(nested) > 0 {
			var nestedOut TcaplusOutput
			if err := types.ParseConfig(nested, &nestedOut); err != nil {
				return nil, err
			}
			if len(nestedOut.ZonesState) > 0 {
				return &nestedOut, nil
			}
		}
	}
	return &out, nil
}

func cloneZonesState(in []ZoneState) []ZoneState {
	out := make([]ZoneState, len(in))
	copy(out, in)
	return out
}

func cloneTcaplusOutput(in *TcaplusOutput) *TcaplusOutput {
	cp := *in
	cp.ZonesState = cloneZonesState(in.ZonesState)
	cp.TablesState = append([]TableState{}, in.TablesState...)
	cp.PendingTasks = append([]PendingTask{}, in.PendingTasks...)
	if in.LastApply != nil {
		la := *in.LastApply
		cp.LastApply = &la
	}
	return &cp
}

func mergeDiff(into *DiffSummary, add *DiffSummary) {
	if add == nil {
		return
	}
	into.Added = append(into.Added, add.Added...)
	into.Modified = append(into.Modified, add.Modified...)
	into.Rebuilt = append(into.Rebuilt, add.Rebuilt...)
	into.Deleted = append(into.Deleted, add.Deleted...)
	into.Orphaned = append(into.Orphaned, add.Orphaned...)
	into.Unchanged = append(into.Unchanged, add.Unchanged...)
}

func nonEmptyDiff(d DiffSummary) *DiffSummary {
	if len(d.Added) == 0 && len(d.Modified) == 0 && len(d.Rebuilt) == 0 &&
		len(d.Deleted) == 0 && len(d.Orphaned) == 0 && len(d.Unchanged) == 0 {
		return nil
	}
	return &d
}
