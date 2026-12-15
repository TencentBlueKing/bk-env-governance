package tcaplus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// actionBaseState 构造"已生效"输出：Item 为现役表，Legacy 为 keep_data 保留的孤儿表，Gone 已删除。
func actionBaseState() map[string]any {
	base := updateBaseState("pkg-sha-v1")
	base["last_apply"] = map[string]any{
		"action":         lifecycleActionUpdate,
		"package_sha256": "pkg-sha-v1",
		"manifest_hash":  "manifest-old",
		"result":         "success",
	}
	base["tables_state"] = []map[string]any{
		{"zone_id": 9001, "table_name": "Item", "format": "xml", "schema_hash": "item-sha", "owned": true, "phase": phaseReady},
		{"zone_id": 9001, "table_name": "Legacy", "format": "xml", "owned": true, "phase": phaseOrphaned},
		{"zone_id": 9001, "table_name": "Gone", "format": "xml", "owned": true, "phase": phaseDeleted},
	}
	return base
}

// actionConfig 模拟任务层下发的配置：已发布 InputConfig 之上按 Get 规则平铺已有输出。
func actionConfig(state map[string]any, extra map[string]any) map[string]any {
	return mergeMaps(updateInputConfig(extra), state)
}

func newActionPlugin(t *testing.T, oms *fakeOMSClient, resolver *fakeResolver) pkgplugin.CustomActionExecutor {
	t.Helper()
	p := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	executor, ok := p.(pkgplugin.CustomActionExecutor)
	require.True(t, ok, "tcaplus 插件须实现 CustomActionExecutor")
	return executor
}

func runAction(
	t *testing.T, executor pkgplugin.CustomActionExecutor, name string, cfg map[string]any,
) (*TcaplusOutput, error) {
	t.Helper()
	res, err := executor.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{Name: name}, cfg)
	if err != nil {
		return nil, err
	}
	out, ok := res.(*TcaplusOutput)
	require.True(t, ok)
	return out, nil
}

func xmlManifest(sha string) *bkrepo.Manifest {
	return &bkrepo.Manifest{
		PackageSHA256: sha,
		ManifestHash:  "manifest-old",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "xml", SHA256: "item-sha"}},
	}
}

func TestCustomAction_TruncateSubmitsAllUndeletedTables(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: xmlManifest("pkg-sha-v1")}
	executor := newActionPlugin(t, oms, resolver)

	out, err := runAction(t, executor, "truncate", actionConfig(actionBaseState(), nil))
	require.NoError(t, err)

	require.Len(t, oms.truncateRequests, 1)
	assert.Equal(t, int64(9001), oms.truncateRequests[0].ZoneID)
	assert.ElementsMatch(t, []string{"Item", "Legacy"}, oms.truncateRequests[0].TableNames)
	assert.Empty(t, resolver.requests, "清档不拉取表结构包")

	assert.Len(t, out.PendingTasks, 2)
	for _, pt := range out.PendingTasks {
		assert.Equal(t, pendingKindTransaction, pt.Kind)
	}
	assert.False(t, out.Status.Ready)
	require.NotNil(t, out.LastApply)
	assert.Equal(t, "truncate", out.LastApply.Action)
	assert.Equal(t, "pkg-sha-v1", out.LastApply.PackageSHA256, "沿用已生效版本标识")
	assert.Equal(t, "manifest-old", out.LastApply.ManifestHash)
	require.NotNil(t, out.SchemaResolved)
	assert.Equal(t, "pkg-sha-v1", out.SchemaResolved.PackageSHA256)
}

func TestCustomAction_TruncateCoversAllZones(t *testing.T) {
	state := actionBaseState()
	zones := state["zones_state"].([]map[string]any)
	second := map[string]any{}
	for k, v := range zones[0] {
		second[k] = v
	}
	second["zone_id"], second["zone_key"] = 9002, "world-m1"
	state["zones_state"] = append(zones, second)
	state["zone_id_list"] = []int64{9001, 9002}
	state["tables_state"] = append(state["tables_state"].([]map[string]any),
		map[string]any{"zone_id": 9002, "table_name": "Item", "format": "xml", "owned": true, "phase": phaseReady})
	oms := newFakeOMSClient()
	executor := newActionPlugin(t, oms, &fakeResolver{manifest: xmlManifest("pkg-sha-v1")})

	out, err := runAction(t, executor, "truncate", actionConfig(state, nil))
	require.NoError(t, err)

	byZone := map[int64][]string{}
	for _, req := range oms.truncateRequests {
		byZone[req.ZoneID] = append(byZone[req.ZoneID], req.TableNames...)
	}
	assert.ElementsMatch(t, []string{"Item", "Legacy"}, byZone[9001])
	assert.ElementsMatch(t, []string{"Item"}, byZone[9002])
	assert.Len(t, out.PendingTasks, 3)
}

func TestCustomAction_TruncateThenNoopUpdate(t *testing.T) {
	oms := newFakeOMSClient()
	oms.truncateResults[9001] = []TableTransactionResult{
		{TableName: "Item", TransactionID: "101"}, {TableName: "Legacy", TransactionID: "102"},
	}
	resolver := &fakeResolver{manifest: xmlManifest("pkg-sha-v1")}
	executor := newActionPlugin(t, oms, resolver)
	p := executor.(*tcaplusPlugin)

	out, err := runAction(t, executor, "truncate", actionConfig(actionBaseState(), nil))
	require.NoError(t, err)
	for _, pt := range out.PendingTasks {
		oms.transactionStatuses[pt.RefID] = TransactionStatus{TransactionID: pt.RefID, Phase: TransactionPhaseSucceeded}
	}

	state := toMap(t, out)
	res, err := p.Get(context.Background(), actionConfig(state, nil))
	require.NoError(t, err)
	got := res.(*TcaplusOutput)
	assert.True(t, got.Status.Ready)
	assert.Empty(t, got.PendingTasks)
	assert.Equal(t, "truncate", got.LastApply.Action)
	assert.Equal(t, "success", got.LastApply.Result)

	oms.cleanCalls = nil
	res, err = p.Update(context.Background(), actionConfig(toMap(t, got), nil))
	require.NoError(t, err)
	assert.Equal(t, "noop", res.(*TcaplusOutput).LastApply.Result, "清档后无变更发布应判定为 noop")
	assert.Empty(t, oms.cleanCalls)
	assert.Empty(t, oms.modifyRequests)
}

func TestGet_PartialFailureWaitsForInFlightTransactions(t *testing.T) {
	oms := newFakeOMSClient()
	oms.truncateResults[9001] = []TableTransactionResult{
		{TableName: "Item", TransactionID: "101"}, {TableName: "Legacy", TransactionID: "102"},
	}
	executor := newActionPlugin(t, oms, &fakeResolver{manifest: xmlManifest("pkg-sha-v1")})
	p := executor.(*tcaplusPlugin)
	out, err := runAction(t, executor, "truncate", actionConfig(actionBaseState(), nil))
	require.NoError(t, err)

	oms.transactionStatuses["101"] = TransactionStatus{TransactionID: "101", Phase: TransactionPhaseFailed, Message: "boom"}
	oms.transactionStatuses["102"] = TransactionStatus{TransactionID: "102", Phase: TransactionPhaseRunning}
	res, err := p.Get(context.Background(), actionConfig(toMap(t, out), nil))
	require.NoError(t, err)
	got := res.(*TcaplusOutput)
	assert.Equal(t, phaseAwaitingTransaction, got.Status.Phase, "仍有在途事务时不提前报告失败，避免残留 pending_tasks")
	assert.Len(t, got.PendingTasks, 1)

	oms.transactionStatuses["102"] = TransactionStatus{TransactionID: "102", Phase: TransactionPhaseSucceeded}
	res, err = p.Get(context.Background(), actionConfig(toMap(t, got), nil))
	require.NoError(t, err)
	got = res.(*TcaplusOutput)
	assert.Equal(t, phaseFailed, got.Status.Phase)
	assert.Empty(t, got.PendingTasks)
	assert.Contains(t, got.Status.Message, "boom")
}

func TestUpdate_AfterFailedTruncateSamePackageIsNoop(t *testing.T) {
	oms := newFakeOMSClient()
	p := New(WithSchemaResolver(&fakeResolver{manifest: xmlManifest("pkg-sha-v1")}), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	state := actionBaseState()
	state["tables_state"] = []map[string]any{
		{"zone_id": 9001, "table_name": "Item", "format": "xml", "schema_hash": "item-sha", "owned": true,
			"operation": tableOperationTruncate, "phase": phaseFailed, "message": "truncate failed"},
	}
	state["last_apply"] = map[string]any{"action": "truncate", "package_sha256": "pkg-sha-v1", "result": "failed"}
	state["status"] = map[string]any{"ready": false, "phase": phaseFailed}

	res, err := p.Update(context.Background(), mergeMaps(updateInputConfig(nil), map[string]any{"output_values": state}))
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Equal(t, "noop", out.LastApply.Result, "清档失败不改变表结构，同版本发布不应改表")
	assert.Empty(t, oms.cleanCalls)
	assert.Empty(t, oms.tdrRequests)
	assert.Empty(t, oms.modifyRequests)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseReady, findState(t, out, "Item").Phase)
}

func TestCustomAction_RebuildXMLWithMatchingPackage(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: xmlManifest("pkg-sha-v1")}
	executor := newActionPlugin(t, oms, resolver)

	out, err := runAction(t, executor, "rebuild", actionConfig(actionBaseState(), map[string]any{"keep_data": true}))
	require.NoError(t, err)

	require.Len(t, resolver.requests, 1)
	require.Len(t, oms.uploadRequests, 1)
	require.Len(t, oms.rebuildRequests, 1)
	assert.Equal(t, []string{"Item"}, tableNamesFromFiles(oms.rebuildRequests[0].Tables), "孤儿表不在包内，不参与重建")
	assert.Empty(t, oms.tdrRequests, "手动重建不做兼容性检查")

	require.Len(t, out.PendingTasks, 1)
	assert.Equal(t, pendingKindTransaction, out.PendingTasks[0].Kind)
	item := findState(t, out, "Item")
	assert.Equal(t, tableOperationRebuild, item.Operation)
	assert.Equal(t, phaseOrphaned, findState(t, out, "Legacy").Phase, "未参与重建的表保持原状态")
	assert.Equal(t, "rebuild", out.LastApply.Action)
	assert.Equal(t, "pkg-sha-v1", out.LastApply.PackageSHA256)
	assert.Equal(t, "manifest-old", out.LastApply.ManifestHash)
}

func TestCustomAction_RebuildProtoDeletesThenApplies(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v1",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "proto", SHA256: "item-sha"}},
	}}
	executor := newActionPlugin(t, oms, resolver)

	_, err := runAction(t, executor, "rebuild", actionConfig(actionBaseState(), nil))
	require.NoError(t, err)
	require.Len(t, oms.deleteRequests, 1)
	assert.Equal(t, []string{"Item"}, oms.deleteRequests[0].TableNames)
	require.Len(t, oms.applyRequests, 1)
	assert.True(t, oms.applyRequests[0].SkipExistenceCheck)
	assert.Empty(t, oms.rebuildRequests)
}

func TestCustomAction_RebuildRejectsMismatchedOrMissingPackage(t *testing.T) {
	cases := map[string]*fakeResolver{
		"sha 不一致": {manifest: xmlManifest("pkg-sha-v2")},
		"包不存在":    {err: errors.New("artifact not found")},
	}
	for name, resolver := range cases {
		t.Run(name, func(t *testing.T) {
			oms := newFakeOMSClient()
			executor := newActionPlugin(t, oms, resolver)

			_, err := runAction(t, executor, "rebuild", actionConfig(actionBaseState(), nil))
			require.Error(t, err)
			assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
			assert.Empty(t, oms.uploadRequests)
			assert.Empty(t, oms.rebuildRequests)
			assert.Empty(t, oms.deleteRequests)
			assert.Empty(t, oms.cleanCalls)
		})
	}
}

func pendingState(action string) map[string]any {
	state := actionBaseState()
	state["pending_tasks"] = []map[string]any{{"kind": pendingKindTransaction, "ref_id": "1", "zone_id": 9001, "table_name": "Item"}}
	state["last_apply"] = map[string]any{"action": action, "package_sha256": "pkg-sha-v1"}
	state["status"] = map[string]any{"ready": false, "phase": phaseAwaitingTransaction}
	return state
}

func TestCustomAction_SameNamePendingOnlyAdvances(t *testing.T) {
	oms := newFakeOMSClient()
	oms.transactionStatuses["1"] = TransactionStatus{TransactionID: "1", Phase: TransactionPhaseRunning}
	executor := newActionPlugin(t, oms, &fakeResolver{manifest: xmlManifest("pkg-sha-v1")})

	out, err := runAction(t, executor, "truncate", actionConfig(pendingState("truncate"), nil))
	require.NoError(t, err)
	assert.Empty(t, oms.truncateRequests, "重试不重复提交清档事务")
	assert.Len(t, out.PendingTasks, 1)
	assert.False(t, out.Status.Ready)
}

func TestCustomAction_OtherPendingRejected(t *testing.T) {
	for _, prev := range []string{"rebuild", lifecycleActionUpdate} {
		t.Run(prev, func(t *testing.T) {
			oms := newFakeOMSClient()
			executor := newActionPlugin(t, oms, &fakeResolver{manifest: xmlManifest("pkg-sha-v1")})

			_, err := runAction(t, executor, "truncate", actionConfig(pendingState(prev), nil))
			require.Error(t, err)
			assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
			assert.Empty(t, oms.truncateRequests)
		})
	}
}

func TestCustomAction_UnknownActionRejected(t *testing.T) {
	executor := newActionPlugin(t, newFakeOMSClient(), &fakeResolver{})
	_, err := runAction(t, executor, "import-user", actionConfig(actionBaseState(), nil))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestCustomAction_NoTablesRejected(t *testing.T) {
	state := actionBaseState()
	state["tables_state"] = []map[string]any{}
	for _, name := range []string{"truncate", "rebuild"} {
		t.Run(name, func(t *testing.T) {
			oms := newFakeOMSClient()
			executor := newActionPlugin(t, oms, &fakeResolver{manifest: xmlManifest("pkg-sha-v1")})
			_, err := runAction(t, executor, name, actionConfig(state, map[string]any{"create_tables": false}))
			require.Error(t, err)
			assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
			assert.Empty(t, oms.truncateRequests)
			assert.Empty(t, oms.rebuildRequests)
		})
	}
}

func TestUpdateAndDelete_RejectedWhileOperationPending(t *testing.T) {
	for _, action := range []string{"truncate", "rebuild"} {
		t.Run(action, func(t *testing.T) {
			oms := newFakeOMSClient()
			oms.transactionStatuses["1"] = TransactionStatus{TransactionID: "1", Phase: TransactionPhaseRunning}
			p := New(WithSchemaResolver(&fakeResolver{manifest: xmlManifest("pkg-sha-v2")}), WithOMSClient(oms),
				WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

			_, err := p.Update(context.Background(), actionConfig(pendingState(action), nil))
			require.Error(t, err, "操作进行中发布不得委托 Get 冒充成功")
			assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
			assert.Contains(t, err.Error(), action)

			_, err = p.Delete(context.Background(), actionConfig(pendingState(action), nil))
			require.Error(t, err)
			assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
			assert.Empty(t, oms.deleteRequests)
			assert.Empty(t, oms.deletedZones)
		})
	}
}

// toMap 模拟任务层持久化输出后再下发：经 JSON 往返得到与生产一致的 map 结构。
func toMap(t *testing.T, out *TcaplusOutput) map[string]any {
	t.Helper()
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	return m
}

func TestUpdate_RejectedWhileOperationPending_NestedOutputValues(t *testing.T) {
	oms := newFakeOMSClient()
	p := New(WithSchemaResolver(&fakeResolver{manifest: xmlManifest("pkg-sha-v2")}), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	// 任务层下发给 Update 的配置只把已有输出放在 output_values 下，不平铺到顶层
	cfg := mergeMaps(updateInputConfig(nil), map[string]any{"output_values": pendingState("truncate")})
	_, err := p.Update(context.Background(), cfg)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
	assert.Empty(t, oms.cleanCalls)
	assert.Empty(t, oms.modifyRequests)
}

func findState(t *testing.T, out *TcaplusOutput, name string) TableState {
	t.Helper()
	for _, ts := range out.TablesState {
		if ts.TableName == name {
			return ts
		}
	}
	t.Fatalf("table %s not found in tables_state", name)
	return TableState{}
}
