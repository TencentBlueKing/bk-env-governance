package tcaplus

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestCreateManagedZonesSubmitsTables(t *testing.T) {
	// 测试场景：托管分区（instance_type=managed）创建新 Zone 并提交建表事务。
	// 前置条件：OMS 上目标 Zone 不存在。
	// 输入数据：zone_range=[9001,9001]，instance_type=managed。
	// 预期结果：OMS 上新建 Zone，ApplyTables 成功提交，ZonesState 中 source=managed。
	resolver := &fakeResolver{
		manifest: &bkrepo.Manifest{
			FullPath:      "/tcaplus/639/main/1.0.0/schema.tgz",
			PackageSHA256: "pkg-sha",
			ManifestHash:  "manifest-sha",
			Tables: []bkrepo.TableFile{
				{Name: "Item", Format: "proto", SourceFile: "tables/Item.proto", LocalPath: "/tmp/Item.proto", SHA256: "item-sha"},
				{Name: "Player", Format: "xml", SourceFile: "tables/Player.xml", LocalPath: "/tmp/Player.xml", SHA256: "player-sha"},
			},
		},
	}
	oms := &fakeOMSClient{
		zones: map[int64]*ZoneInfo{},
		applyResults: map[int64][]TableApplyResult{
			9001: {
				{TableName: "Item", SourceFile: "tables/Item.proto", AttachmentID: 101, TransactionID: "tr-9001-item"},
				{TableName: "Player", SourceFile: "tables/Player.xml", AttachmentID: 102, TransactionID: "tr-9001-player"},
			},
		},
	}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zaptest.NewLogger(t)))

	result, err := plugin.Create(context.Background(), map[string]interface{}{
		"component_id":  "cmp-tcaplus-001",
		"instance_type": "managed",
		"bk_biz_id":     639,
		"set_id":        100,
		"app_id":        200,
		"zone_range":    map[string]interface{}{"min": 9001, "max": 9001},
		"create_tables": true,
		"schema_source": map[string]interface{}{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.0",
			"artifact": "schema.tgz",
		},
	})
	require.NoError(t, err)

	output := result.(*TcaplusOutput)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, phaseAwaitingTransaction, output.Status.Phase)
	assert.Equal(t, []int64{9001}, output.ZoneIDList)
	require.NotNil(t, output.SchemaResolved)
	assert.Equal(t, "pkg-sha", output.SchemaResolved.PackageSHA256)
	require.Len(t, output.ZonesState, 1)
	assert.Equal(t, "managed", output.ZonesState[0].Source)
	require.Len(t, output.TablesState, 2)
	require.Len(t, output.PendingTasks, 2)
	assert.True(t, oms.createdZones[9001])
	assert.Len(t, oms.applyRequests, 1)
	require.Len(t, resolver.requests, 1)
	assert.Equal(t, 639, resolver.requests[0].BkBizID)
}

func TestCreateImportedZonesSubmitsTables(t *testing.T) {
	// 测试场景：纳管分区（instance_type=imported）纳管已存在 Zone 并提交建表事务。
	// 前置条件：OMS 上目标 Zone 已存在。
	// 输入数据：zone_ids=[8001]，instance_type=imported。
	// 预期结果：不调用 OMS AddZone，ApplyTables 成功提交，ZonesState 中 source=adopted。
	resolver := &fakeResolver{
		manifest: &bkrepo.Manifest{
			FullPath:      "/tcaplus/639/main/1.0.0/schema.tgz",
			PackageSHA256: "pkg-sha",
			ManifestHash:  "manifest-sha",
			Tables: []bkrepo.TableFile{
				{Name: "Item", Format: "proto", SourceFile: "tables/Item.proto", LocalPath: "/tmp/Item.proto", SHA256: "item-sha"},
				{Name: "Player", Format: "xml", SourceFile: "tables/Player.xml", LocalPath: "/tmp/Player.xml", SHA256: "player-sha"},
			},
		},
	}
	oms := &fakeOMSClient{
		zones: map[int64]*ZoneInfo{
			8001: {SetID: 100, ZoneID: 8001, ZoneName: "legacy-shared"},
		},
		applyResults: map[int64][]TableApplyResult{
			8001: {
				{TableName: "Item", SourceFile: "tables/Item.proto", AttachmentID: 201, TransactionID: "tr-8001-item"},
				{TableName: "Player", SourceFile: "tables/Player.xml", AttachmentID: 202, TransactionID: "tr-8001-player"},
			},
		},
	}
	plugin := New(WithSchemaResolver(resolver), WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zaptest.NewLogger(t)))

	result, err := plugin.Create(context.Background(), map[string]interface{}{
		"component_id":  "cmp-tcaplus-001",
		"instance_type": "imported",
		"bk_biz_id":     639,
		"set_id":        100,
		"app_id":        200,
		"zone_ids":      []int64{8001},
		"create_tables": true,
		"schema_source": map[string]interface{}{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.0",
			"artifact": "schema.tgz",
		},
	})
	require.NoError(t, err)

	output := result.(*TcaplusOutput)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, phaseAwaitingTransaction, output.Status.Phase)
	assert.Equal(t, []int64{8001}, output.ZoneIDList)
	require.Len(t, output.ZonesState, 1)
	assert.Equal(t, "adopted", output.ZonesState[0].Source)
	require.Len(t, output.TablesState, 2)
	require.Len(t, output.PendingTasks, 2)
	assert.False(t, oms.createdZones[8001])
	assert.Len(t, oms.applyRequests, 1)
}

func TestCreateRejectsManagedZoneRangeOccupied(t *testing.T) {
	// 测试场景：托管分区范围 [9001,9001] 内唯一的 ID 已被 App 内其他 Zone 占用。
	// 预期结果：Create 返回 ZONE_RANGE_EXHAUSTED，不建区。
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(&fakeOMSClient{
			zones: map[int64]*ZoneInfo{
				9001: {SetID: 100, ZoneID: 9001, ZoneName: "other"},
			},
		}),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validCreateConfig(nil))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "ZONE_RANGE_EXHAUSTED")
}

func TestCreateRejectsMissingAdoptedZone(t *testing.T) {
	// 测试场景：纳管分区的目标 Zone 在 OMS 上不存在。
	// 预期结果：Create 返回 ADOPTED_ZONE_NOT_FOUND 错误。
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(&fakeOMSClient{zones: map[int64]*ZoneInfo{}}),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validImportedCreateConfig(nil))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "ADOPTED_ZONE_NOT_FOUND")
}

func TestCreateImportedRequiresSetID(t *testing.T) {
	// 测试场景：纳管组件未填写 set_id（缺陷 #7：表单无 set_id，但 Get / Update / Delete 依赖它）。
	// 预期结果：Create 返回 set_id 参数错误，不查询、不登记纳管。
	oms := newFakeOMSClient()
	oms.ensureZone(8001, 100, "legacy-shared", "")
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validImportedCreateConfig(map[string]interface{}{"set_id": 0}))

	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "set_id")
	assert.Empty(t, oms.applyRequests)
}

func TestCreateRejectsAdoptedZoneTableConflict(t *testing.T) {
	// 测试场景：纳管分区的 Zone 内已存在与 schema 包同名的表。
	// 前置条件：OMS 上 adopted Zone 存在，且 Zone 内已有 Item 表。
	// 输入数据：schema 包包含 Item 表，instance_type=imported，zone_ids=[8001]。
	// 预期结果：Create 返回 TABLE_ALREADY_EXISTS，且不会提交 ApplyTables。
	oms := &fakeOMSClient{
		zones: map[int64]*ZoneInfo{
			8001: {SetID: 100, ZoneID: 8001, ZoneName: "legacy-shared"},
		},
		existingTables: map[int64][]TableInfo{
			8001: {{Name: "Item"}},
		},
	}
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validImportedCreateConfig(nil))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceExists, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "TABLE_ALREADY_EXISTS:8001/Item")
	assert.Empty(t, oms.applyRequests)
}

func TestCreateRejectsAdoptedTableListError_ShouldNotApplyTables(t *testing.T) {
	// 测试场景：查询 adopted Zone 已有表失败。
	// 前置条件：OMS 上 adopted Zone 存在，但 ListTables 返回错误。
	// 输入数据：instance_type=imported，zone_ids=[8001]。
	// 预期结果：Create 失败，不提交 ApplyTables。
	oms := &fakeOMSClient{
		zones: map[int64]*ZoneInfo{
			8001: {SetID: 100, ZoneID: 8001, ZoneName: "legacy-shared"},
		},
		listTablesErr: errors.New("unexpected table list response"),
	}
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validImportedCreateConfig(nil))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationFailed, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "query adopted tcaplus tables")
	assert.Empty(t, oms.applyRequests)
}

func TestCreateManagedZone_ShouldNotListExistingTables(t *testing.T) {
	// 测试场景：托管分区（instance_type=managed）创建新 Zone。
	// 前置条件：OMS 上目标 Zone 不存在。
	// 输入数据：zone_range=[9001,9001]，instance_type=managed。
	// 预期结果：Create 不查询 Zone 现有表，直接提交 ApplyTables。
	oms := &fakeOMSClient{zones: map[int64]*ZoneInfo{}}
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	)

	_, err := plugin.Create(context.Background(), validCreateConfig(nil))

	require.NoError(t, err)
	assert.Empty(t, oms.listTableCalls)
	assert.Len(t, oms.applyRequests, 1)
}

func TestGetPollsPendingTransactionsToReady(t *testing.T) {
	oms := &fakeOMSClient{
		transactionStatuses: map[string]TransactionStatus{
			"1": {TransactionID: "1", Phase: TransactionPhaseSucceeded},
			"2": {TransactionID: "2", Phase: TransactionPhaseSucceeded},
		},
	}
	plugin := New(WithSchemaResolver(&fakeResolver{manifest: validManifest()}), WithOMSClient(oms), WithRuntimeDir(t.TempDir()))

	result, err := plugin.Get(context.Background(), map[string]interface{}{
		"set_id":       100,
		"zone_id_list": []int64{9001},
		"tables_state": []map[string]interface{}{
			{"zone_id": 9001, "table_name": "Item", "transaction_id": "1", "phase": phaseAwaitingTransaction},
			{"zone_id": 9001, "table_name": "Player", "transaction_id": "2", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]interface{}{
			{"kind": "transaction", "ref_id": "1", "scope": "table", "zone_id": 9001, "table_name": "Item"},
			{"kind": "transaction", "ref_id": "2", "scope": "table", "zone_id": 9001, "table_name": "Player"},
		},
		"status": map[string]interface{}{"ready": false, "phase": phaseAwaitingTransaction},
	})
	require.NoError(t, err)

	output := result.(*TcaplusOutput)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, phaseReady, output.Status.Phase)
	assert.Empty(t, output.PendingTasks)
	require.Len(t, output.TablesState, 2)
	assert.Equal(t, phaseReady, output.TablesState[0].Phase)
	assert.Equal(t, phaseReady, output.TablesState[1].Phase)
}

// validCreateConfig 返回托管分区（instance_type=managed，create_tables=true）的默认合法 Create 配置。
func validCreateConfig(overrides map[string]interface{}) map[string]interface{} {
	cfg := map[string]interface{}{
		"component_id":  "cmp-tcaplus-001",
		"instance_type": "managed",
		"bk_biz_id":     639,
		"set_id":        100,
		"app_id":        200,
		"zone_range":    map[string]interface{}{"min": 9001, "max": 9001},
		"create_tables": true,
		"schema_source": map[string]interface{}{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.0",
			"artifact": "schema.tgz",
		},
	}
	for k, v := range overrides {
		cfg[k] = v
	}
	return cfg
}

// validImportedCreateConfig 返回纳管分区（instance_type=imported，create_tables=true）的默认合法 Create 配置。
func validImportedCreateConfig(overrides map[string]interface{}) map[string]interface{} {
	cfg := map[string]interface{}{
		"component_id":  "cmp-tcaplus-001",
		"instance_type": "imported",
		"bk_biz_id":     639,
		"set_id":        100,
		"app_id":        200,
		"zone_ids":      []int64{8001},
		"create_tables": true,
		"schema_source": map[string]interface{}{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.0",
			"artifact": "schema.tgz",
		},
	}
	for k, v := range overrides {
		cfg[k] = v
	}
	return cfg
}

func validManifest() *bkrepo.Manifest {
	return &bkrepo.Manifest{
		FullPath:      "/tcaplus/639/main/1.0.0/schema.tgz",
		PackageSHA256: "pkg-sha",
		ManifestHash:  "manifest-sha",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", SourceFile: "tables/Item.proto", LocalPath: "/tmp/Item.proto", SHA256: "item-sha"},
		},
	}
}

type fakeResolver struct {
	manifest *bkrepo.Manifest
	err      error
	requests []bkrepo.ResolveRequest
}

func (r *fakeResolver) Resolve(_ context.Context, req bkrepo.ResolveRequest) (*bkrepo.Manifest, error) {
	r.requests = append(r.requests, req)
	if r.err != nil {
		return nil, r.err
	}
	return r.manifest, nil
}

func TestCreate_SingleFileMultiTables_ShouldRecordSourceFile(t *testing.T) {
	// 测试场景：game.xml 定义 tb_user 与 tb_role 两张表并完成建表申请。
	// 预期结果：两张表的 source_file/format/schema_hash 均取自 game.xml。
	oms := newFakeOMSClient()
	oms.applyResults[9001] = []TableApplyResult{
		{TableName: "tb_user", SourceFile: "tables/game.xml", TransactionID: "1"},
		{TableName: "tb_role", SourceFile: "tables/game.xml", TransactionID: "2"},
	}
	manifest := &bkrepo.Manifest{
		PackageSHA256: "pkg-sha",
		Tables: []bkrepo.TableFile{
			{Name: "game", Format: "xml", SourceFile: "tables/game.xml", SHA256: "game-sha"},
		},
	}
	plugin := New(WithSchemaResolver(&fakeResolver{manifest: manifest}), WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()))

	res, err := plugin.Create(context.Background(), validCreateConfig(nil))

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, out.TablesState, 2)
	for _, ts := range out.TablesState {
		assert.Equal(t, "tables/game.xml", ts.SourceFile, ts.TableName)
		assert.Equal(t, "xml", ts.Format, ts.TableName)
		assert.Equal(t, "game-sha", ts.SchemaHash, ts.TableName)
	}
}
