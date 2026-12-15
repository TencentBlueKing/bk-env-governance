package tcaplus

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// updateBaseState 构造一个典型的"Create 已完成"output_values，供 Update 测试复用。
func updateBaseState(packageSHA string) map[string]any {
	return map[string]any{
		"set_id":       100,
		"app_id":       200,
		"zone_id_list": []int64{9001},
		"schema_resolved": map[string]any{
			"package_sha256": packageSHA,
			"manifest_hash":  "manifest-old",
		},
		"zones_state": []map[string]any{
			{
				"zone_key":     "world-m0",
				"zone_id":      9001,
				"zone_name":    "cmp-9001",
				"source":       "managed",
				"create_token": "deadbeef",
				"zone_tag":     "bkenv-cmp-tcaplus-001-deadbeef",
				"phase":        phaseReady,
			},
		},
		"tables_state": []map[string]any{
			{
				"zone_id":     9001,
				"table_name":  "Item",
				"format":      "proto",
				"schema_hash": "item-sha-old",
				"owned":       true,
				"phase":       phaseReady,
			},
		},
		"last_apply": map[string]any{
			"action":         lifecycleActionCreate,
			"package_sha256": packageSHA,
		},
		"status": map[string]any{"ready": true, "phase": phaseReady},
	}
}

func updateInputConfig(extra map[string]any) map[string]any {
	cfg := map[string]any{
		"component_id":  "cmp-tcaplus-001",
		"instance_type": "managed",
		"bk_biz_id":     639,
		"set_id":        100,
		"app_id":        200,
		"create_tables": true,
		"schema_source": map[string]any{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.1",
			"artifact": "schema.tgz",
		},
		"keep_data": true,
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

func mergeMaps(maps ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func TestUpdate_SHAUnchangedIsNoop(t *testing.T) {
	// 测试场景：再次 Update 但 schema 包 sha256 不变。
	// 预期结果：只刷 CheckedAt，不发起 Clean/Modify/Apply 等 OMS 写。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		FullPath:      "/tcaplus/639/main/1.0.1/schema.tgz",
		PackageSHA256: "pkg-sha-v1",
		ManifestHash:  "manifest-new",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", SHA256: "item-sha-old"},
		},
	}}
	plugin := New(
		WithSchemaResolver(resolver),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()),
	)
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(nil))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.cleanCalls, "noop must not call CleanZoneTrans")
	assert.Empty(t, oms.modifyRequests, "noop must not call ModifyTables")
	require.NotNil(t, out.LastApply)
	assert.Equal(t, "noop", out.LastApply.Result)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, int64(9001), out.ZoneID, "存量输出缺少 zone_id 时按 zones_state 补齐")
}

func TestUpdate_DiffFieldGoesToModifyTables(t *testing.T) {
	// 测试场景：新表与旧表 sha 不一致，TdrModifyCheck 返回 diff_field。
	// 预期结果：调用 ModifyTables；tables_state 标记 modify；pending_tasks 包含事务。
	oms := newFakeOMSClient()
	oms.tdrResults[9001] = &TdrCheckResult{DiffFieldTables: []string{"Item"}}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "proto", SHA256: "item-sha-new"}},
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(nil))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.cleanCalls, 1)
	require.Len(t, oms.modifyRequests, 1)
	assert.Equal(t, int64(9001), oms.modifyRequests[0].ZoneID)
	require.Len(t, out.TablesState, 1)
	assert.Equal(t, tableOperationModify, out.TablesState[0].Operation)
	assert.Equal(t, int64(9001), out.ZoneID)
	assert.Equal(t, phaseAwaitingTransaction, out.TablesState[0].Phase)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Item"}, out.LastApply.DiffSummary.Modified)
}

func TestUpdate_InvalidModifyXMLWithKeepDataTrueRejected(t *testing.T) {
	// 测试场景：XML 表被 TdrModifyCheck 判定为 invalid_modify，且 keep_data=true。
	// 预期结果：返回 VALIDATION_ERROR，OMS 不会被实际写入。
	oms := newFakeOMSClient()
	oms.tdrResults[9001] = &TdrCheckResult{InvalidModifyTables: []string{"Item"}}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "xml", SHA256: "item-sha-new"}},
	}}
	base := updateBaseState("pkg-sha-v1")
	base["tables_state"] = []map[string]any{{
		"zone_id": 9001, "table_name": "Item", "format": "xml",
		"schema_hash": "item-sha-old", "owned": true, "phase": phaseReady,
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(base, updateInputConfig(map[string]any{"keep_data": true}))
	_, err := plugin.Update(context.Background(), cfg)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "keep_data")
	assert.Empty(t, oms.rebuildRequests)
}

func TestUpdate_InvalidModifyXMLWithKeepDataFalse_Rebuilds(t *testing.T) {
	// 测试场景：XML invalid_modify + keep_data=false → RebuildTables。
	// 预期结果：只登记重建事务；post_rebuild_wait 须等重建事务成功后由 Get 登记。
	oms := newFakeOMSClient()
	oms.tdrResults[9001] = &TdrCheckResult{InvalidModifyTables: []string{"Item"}}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "xml", SHA256: "item-sha-new"}},
	}}
	base := updateBaseState("pkg-sha-v1")
	base["tables_state"] = []map[string]any{{
		"zone_id": 9001, "table_name": "Item", "format": "xml",
		"schema_hash": "item-sha-old", "owned": true, "phase": phaseReady,
	}}
	now := time.Date(2026, 6, 26, 10, 0, 0, 0, time.UTC)
	plugin := New(
		WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()),
		WithClock(func() time.Time { return now }),
		WithLifecycleConfig(LifecycleConfig{PostRebuildWait: 180 * time.Second}),
	)
	cfg := mergeMaps(base, updateInputConfig(map[string]any{"keep_data": false}))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.rebuildRequests, 1)
	require.NotEmpty(t, out.PendingTasks)
	var rebuildWait, txn int
	for _, pt := range out.PendingTasks {
		switch pt.Kind {
		case pendingKindPostRebuild:
			rebuildWait++
		case pendingKindTransaction:
			txn++
		}
	}
	assert.Equal(t, 0, rebuildWait, "post_rebuild_wait must not be registered before rebuild succeeds")
	assert.Equal(t, 1, txn, "expected one rebuild transaction")
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Item"}, out.LastApply.DiffSummary.Rebuilt)
}

func TestUpdate_NewTablesGoesToApply(t *testing.T) {
	// 测试场景：manifest 新增 Player 表；预期 ApplyTables 调用并 diff.added 包含 Player。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", SHA256: "item-sha-old"},
			{Name: "Player", Format: "proto", SHA256: "player-sha-new"},
		},
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(nil))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.applyRequests, 1)
	assert.Equal(t, "Player", oms.applyRequests[0].Tables[0].Name)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Player"}, out.LastApply.DiffSummary.Added)
}

func TestUpdate_RemovedTableKeepDataTrueIsOrphaned(t *testing.T) {
	// 测试场景：manifest 不再包含 Item，keep_data=true。
	// 预期结果：state 把 Item 标记为 orphaned，不调 DeleteTables。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{},
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(map[string]any{"keep_data": true}))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.deleteRequests)
	require.Len(t, out.TablesState, 1)
	assert.Equal(t, phaseOrphaned, out.TablesState[0].Phase)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Item"}, out.LastApply.DiffSummary.Orphaned)
}

func TestUpdate_RemovedTableKeepDataFalseGoesToDelete(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{},
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(map[string]any{"keep_data": false}))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.deleteRequests, 1)
	assert.ElementsMatch(t, []string{"Item"}, oms.deleteRequests[0].TableNames)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Item"}, out.LastApply.DiffSummary.Deleted)
}

func TestUpdate_PendingTasksDelegatesToGet(t *testing.T) {
	// 测试场景：上一次的事务还未结束（pending_tasks 非空），Update 应直接走 Get。
	oms := newFakeOMSClient()
	oms.transactionStatuses["1"] = TransactionStatus{TransactionID: "1", Phase: TransactionPhaseSucceeded}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{PackageSHA256: "pkg-sha-v1"}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	base := updateBaseState("pkg-sha-v1")
	base["pending_tasks"] = []map[string]any{{"kind": "transaction", "ref_id": "1", "zone_id": 9001, "table_name": "Item"}}
	cfg := mergeMaps(base, updateInputConfig(nil))
	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.cleanCalls, "delegating to Get must not trigger Clean")
	assert.Empty(t, out.PendingTasks)
}

func TestUpdate_SingleFileMultiTablesUnchanged_KeepDataFalse_ShouldNotDelete(t *testing.T) {
	// 测试场景：game.xml 定义 tb_user/tb_role，新版本包中 game.xml 内容不变，keep_data=false。
	// 前置条件：tables_state 两张表均记录 source_file=tables/game.xml。
	// 预期结果：两张表判为 unchanged，不调用 DeleteTables 与 TdrModifyCheck。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables: []bkrepo.TableFile{
			{Name: "game", Format: "xml", SourceFile: "tables/game.xml", SHA256: "game-sha"},
		},
	}}
	base := updateBaseState("pkg-sha-v1")
	base["tables_state"] = []map[string]any{
		{"zone_id": 9001, "table_name": "tb_user", "format": "xml", "source_file": "tables/game.xml",
			"schema_hash": "game-sha", "owned": true, "phase": phaseReady},
		{"zone_id": 9001, "table_name": "tb_role", "format": "xml", "source_file": "tables/game.xml",
			"schema_hash": "game-sha", "owned": true, "phase": phaseReady},
	}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(base, updateInputConfig(map[string]any{"keep_data": false}))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.deleteRequests)
	assert.Empty(t, oms.tdrRequests)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"tb_user", "tb_role"}, out.LastApply.DiffSummary.Unchanged)
	assert.Empty(t, out.PendingTasks)
}

func TestUpdate_NewTablesFromMultiTableFile_ShouldRecordSourceFile(t *testing.T) {
	// 测试场景：Update 新增文件 game.xml，OMS 解析出 tb_user/tb_role 两张表。
	// 预期结果：两张新表都写入 source_file/format/schema_hash。
	oms := newFakeOMSClient()
	oms.applyResults[9001] = []TableApplyResult{
		{TableName: "tb_user", SourceFile: "tables/game.xml", TransactionID: "11"},
		{TableName: "tb_role", SourceFile: "tables/game.xml", TransactionID: "12"},
	}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", SourceFile: "tables/Item.proto", SHA256: "item-sha-old"},
			{Name: "game", Format: "xml", SourceFile: "tables/game.xml", SHA256: "game-sha"},
		},
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(nil))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	byName := map[string]TableState{}
	for _, ts := range out.TablesState {
		byName[ts.TableName] = ts
	}
	for _, name := range []string{"tb_user", "tb_role"} {
		ts, ok := byName[name]
		require.True(t, ok, name)
		assert.Equal(t, "tables/game.xml", ts.SourceFile, name)
		assert.Equal(t, "xml", ts.Format, name)
		assert.Equal(t, "game-sha", ts.SchemaHash, name)
	}
}

func TestUpdate_RemovedTableDeleteSucceeded_ShouldRemoveFromState(t *testing.T) {
	// 测试场景：keep_data=false 删除包中已移除的 Item，删除事务随后成功。
	// 预期结果：Get 推进后 tables_state 不再包含 Item。
	oms := newFakeOMSClient()
	oms.deleteResults[9001] = []TableTransactionResult{{TableName: "Item", TransactionID: "21"}}
	oms.transactionStatuses["21"] = TransactionStatus{TransactionID: "21", Phase: TransactionPhaseSucceeded}
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{PackageSHA256: "pkg-sha-v2"}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(map[string]any{"keep_data": false}))

	res, err := plugin.Update(context.Background(), cfg)
	require.NoError(t, err)
	updated := res.(*TcaplusOutput)
	require.Len(t, updated.PendingTasks, 1)

	got, err := plugin.Get(context.Background(), map[string]any{
		"set_id":        updated.SetID,
		"app_id":        updated.AppID,
		"tables_state":  updated.TablesState,
		"pending_tasks": updated.PendingTasks,
	})

	require.NoError(t, err)
	out := got.(*TcaplusOutput)
	assert.Empty(t, out.PendingTasks)
	assert.Empty(t, out.TablesState, "deleted table should be removed from tables_state")
}

func TestUpdate_FailedTableWithSamePackage_ShouldResubmit(t *testing.T) {
	// 测试场景：上一次 Update 中 Item 改表失败，再次以同一表结构包发布。
	// 预期结果：不判为 noop，Item 重新提交改表，覆盖失败状态。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "proto", SHA256: "item-sha-new"}},
	}}
	base := updateBaseState("pkg-sha-v2")
	base["tables_state"] = []map[string]any{{
		"zone_id": 9001, "table_name": "Item", "format": "proto", "operation": tableOperationModify,
		"schema_hash": "item-sha-new", "owned": true, "phase": phaseFailed, "message": "modify failed",
	}}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(base, updateInputConfig(nil))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.modifyRequests, 1)
	require.Len(t, out.TablesState, 1)
	assert.NotEqual(t, phaseFailed, out.TablesState[0].Phase)
}

func TestUpdate_CreateTablesFalse_ShouldNoopWithoutSchemaSource(t *testing.T) {
	// 测试场景：仅建区组件（create_tables=false）触发 Update，未提供 schema_source。
	// 预期结果：返回 noop 且就绪，不解析表结构包、不调用 OMS。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{}
	base := updateBaseState("")
	delete(base, "tables_state")
	delete(base, "schema_resolved")
	cfg := mergeMaps(base, updateInputConfig(map[string]any{"create_tables": false}))
	delete(cfg, "schema_source")
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.True(t, out.Status.Ready)
	require.NotNil(t, out.LastApply)
	assert.Equal(t, "noop", out.LastApply.Result)
	assert.Empty(t, resolver.requests, "must not resolve schema package")
	assert.Empty(t, oms.cleanCalls)
	assert.Empty(t, oms.applyRequests)
}
