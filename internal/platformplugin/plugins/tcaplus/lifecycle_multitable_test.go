package tcaplus

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
)

const (
	multiTableSourceFile = "tables/game.xml"
	multiTableFileName   = "game"
)

var multiTableNames = []string{"tb_role", "tb_user"}

// multiTableState 构造一个 XML 文件定义两张表的已生效输出。
func multiTableState(packageSHA, schemaHash string) map[string]any {
	base := updateBaseState(packageSHA)
	base["last_apply"] = map[string]any{
		"action":         lifecycleActionUpdate,
		"package_sha256": packageSHA,
		"manifest_hash":  "manifest-old",
		"result":         "success",
	}
	states := make([]map[string]any, 0, len(multiTableNames))
	for _, name := range multiTableNames {
		states = append(states, map[string]any{
			"zone_id": 9001, "table_name": name, "format": "xml", "source_file": multiTableSourceFile,
			"schema_hash": schemaHash, "owned": true, "phase": phaseReady,
		})
	}
	base["tables_state"] = states
	return base
}

func multiTableManifest(packageSHA, fileSHA string) *bkrepo.Manifest {
	return &bkrepo.Manifest{
		PackageSHA256: packageSHA,
		ManifestHash:  "manifest-old",
		Tables: []bkrepo.TableFile{
			{Name: multiTableFileName, Format: "xml", SourceFile: multiTableSourceFile, SHA256: fileSHA},
		},
	}
}

func assertNoFileNamedTable(t *testing.T, out *TcaplusOutput) {
	t.Helper()
	for _, ts := range out.TablesState {
		assert.NotEqual(t, multiTableFileName, ts.TableName, "文件名不是表名，不应写入 tables_state")
	}
}

func TestUpdate_ChangedMultiTableFile_ShouldModifyByRealTableNames(t *testing.T) {
	// 测试场景：game.xml 定义 tb_user / tb_role，新版本包中 game.xml 内容变化，OMS 判定为兼容改表。
	// 前置条件：tables_state 两张表均记录 source_file=tables/game.xml。
	// 预期结果：兼容性检查与改表都按真实表名提交，附件沿用 game.xml 上传结果，状态按表记录。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: multiTableManifest("pkg-sha-v2", "game-sha-new")}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(multiTableState("pkg-sha-v1", "game-sha-old"), updateInputConfig(nil))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	require.Len(t, oms.uploadRequests, 1)
	assert.Equal(t, []string{multiTableFileName}, tableNamesFromFiles(oms.uploadRequests[0].Tables), "同一文件只上传一次")
	require.Len(t, oms.tdrRequests, 1)
	assert.ElementsMatch(t, multiTableNames, tableNamesFromFiles(oms.tdrRequests[0].Tables))
	require.Len(t, oms.modifyRequests, 1)
	assert.ElementsMatch(t, multiTableNames, tableNamesFromFiles(oms.modifyRequests[0].Tables))
	assert.NotEmpty(t, oms.modifyRequests[0].AttachmentIDs)
	out := res.(*TcaplusOutput)
	assertNoFileNamedTable(t, out)
	for _, name := range multiTableNames {
		ts := findState(t, out, name)
		assert.Equal(t, tableOperationModify, ts.Operation, name)
		assert.Equal(t, multiTableSourceFile, ts.SourceFile, name)
		assert.Equal(t, "game-sha-new", ts.SchemaHash, name)
	}
}

func TestUpdate_InvalidModifyMultiTableFile_KeepDataFalse_ShouldRebuildByRealTableNames(t *testing.T) {
	// 测试场景：game.xml 内容变化且 OMS 判定两张表均为不兼容改表，keep_data=false。
	// 预期结果：按真实表名提交 XML 重建，不出现以文件名命名的表。
	oms := newFakeOMSClient()
	oms.tdrResults[9001] = &TdrCheckResult{InvalidModifyTables: multiTableNames}
	resolver := &fakeResolver{manifest: multiTableManifest("pkg-sha-v2", "game-sha-new")}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := mergeMaps(multiTableState("pkg-sha-v1", "game-sha-old"), updateInputConfig(map[string]any{"keep_data": false}))

	res, err := plugin.Update(context.Background(), cfg)

	require.NoError(t, err)
	require.Len(t, oms.rebuildRequests, 1)
	assert.ElementsMatch(t, multiTableNames, tableNamesFromFiles(oms.rebuildRequests[0].Tables))
	assert.Empty(t, oms.modifyRequests)
	out := res.(*TcaplusOutput)
	assertNoFileNamedTable(t, out)
	for _, name := range multiTableNames {
		assert.Equal(t, tableOperationRebuild, findState(t, out, name).Operation, name)
	}
}

func TestCustomAction_RebuildMultiTableFile_ShouldUseRealTableNames(t *testing.T) {
	// 测试场景：对 game.xml（定义 tb_user / tb_role）已生效的组件执行重建。
	// 预期结果：按真实表名提交 XML 重建，tables_state 仍为两张真实表。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: multiTableManifest("pkg-sha-v1", "game-sha")}
	executor := newActionPlugin(t, oms, resolver)

	out, err := runAction(t, executor, "rebuild", actionConfig(multiTableState("pkg-sha-v1", "game-sha"), nil))

	require.NoError(t, err)
	require.Len(t, oms.rebuildRequests, 1)
	assert.ElementsMatch(t, multiTableNames, tableNamesFromFiles(oms.rebuildRequests[0].Tables))
	assertNoFileNamedTable(t, out)
	require.Len(t, out.TablesState, len(multiTableNames))
	for _, name := range multiTableNames {
		ts := findState(t, out, name)
		assert.Equal(t, tableOperationRebuild, ts.Operation, name)
		assert.Equal(t, multiTableSourceFile, ts.SourceFile, name)
	}
}
