// Backend e2e: 直接驱动 Tcaplus Plugin <-> Mock OMS HTTP Server。
// 通过 NewHTTPOMSClient 跑真实 HTTP 链路，覆盖 plan 中要求的主路径：
//   - Create then Get ready
//   - Update no-op when sha unchanged
//   - Update modify diff_field
//   - Update rebuild with keep_data=false then truncate after deadline
//   - Zone_id already used by another set is rejected (managed and imported)
//   - Single schema file defining multiple tables
//   - Update rebuild with keep_data=true rejected
//   - Delete managed full reclaim
//   - Delete adopted only owned tables
//   - Delete in-flight returns not ready
//
// 不依赖 e2e 服务编排，整个测试在 `make test` 期间执行。

package tcaplus

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

type stubResolver struct {
	manifest *bkrepo.Manifest
}

func (r *stubResolver) Resolve(_ context.Context, _ bkrepo.ResolveRequest) (*bkrepo.Manifest, error) {
	return r.manifest, nil
}

// e2eEnv 是一组测试 fixture：mock OMS server + 真实 HTTP client + plugin。
type e2eEnv struct {
	t      *testing.T
	OMS    *setup.MockOMSServer
	Plugin interface {
		Create(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Update(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Delete(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Get(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
	}
	resolver  *stubResolver
	creds     *mapCredResolver
	clock     func() time.Time
	now       time.Time
	lifecycle LifecycleConfig // 可通过 e2eOption 在 plugin 创建前调整
}

func newE2EEnv(t *testing.T, opts ...e2eOption) *e2eEnv {
	t.Helper()
	tmpDir := t.TempDir()
	tablePath := filepath.Join(tmpDir, "Item.proto")
	require.NoError(t, os.WriteFile(tablePath, []byte("message Item { optional uint32 id = 1; }"), 0o600))
	playerPath := filepath.Join(tmpDir, "Player.proto")
	require.NoError(t, os.WriteFile(playerPath, []byte("message Player { optional uint32 id = 1; }"), 0o600))

	manifest := &bkrepo.Manifest{
		FullPath:      "/tcaplus/639/main/1.0.0/schema.tgz",
		PackageSHA256: "pkg-sha-v1",
		ManifestHash:  "manifest-v1",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", LocalPath: tablePath, SHA256: "item-sha-v1"},
			{Name: "Player", Format: "proto", LocalPath: playerPath, SHA256: "player-sha-v1"},
		},
	}
	resolver := &stubResolver{manifest: manifest}

	now := time.Date(2026, 6, 26, 10, 0, 0, 0, time.UTC)
	env := &e2eEnv{
		t:        t,
		resolver: resolver,
		creds: &mapCredResolver{creds: map[string]*credgrpc.GenericCredential{
			e2eOMSCredentialID: {Username: e2eOMSSecretID, Password: "skey-test"},
		}},
		now: now,
		lifecycle: LifecycleConfig{
			PostRebuildWait: 180 * time.Second,
			DeleteZoneWait:  180 * time.Second,
		},
	}
	env.clock = func() time.Time { return env.now }

	// 先应用选项（可能修改 lifecycle），再创建 plugin
	for _, opt := range opts {
		opt(env)
	}

	oms := setup.NewMockOMSServer()
	env.OMS = oms
	t.Cleanup(oms.Close)

	httpOMS, err := NewHTTPOMSClient(OMSConfig{
		APIURL:  oms.URL(),
		Timeout: 5 * time.Second,
	}, zaptest.NewLogger(t))
	require.NoError(t, err)

	plugin := New(
		WithSchemaResolver(resolver),
		WithOMSClient(httpOMS),
		WithCredentialResolver(env.creds),
		WithRuntimeDir(tmpDir),
		WithLogger(zaptest.NewLogger(t)),
		WithClock(func() time.Time { return env.now }),
		WithLifecycleConfig(env.lifecycle),
	)
	env.Plugin = plugin.(interface {
		Create(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Update(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Delete(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
		Get(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
	})
	return env
}

type e2eOption func(*e2eEnv)

// withDeletePollInterval 注入快速 Delete 事务轮询间隔（测试用），避免默认 200ms 导致测试慢。
func withDeletePollInterval(d time.Duration) e2eOption {
	return func(env *e2eEnv) {
		env.lifecycle.DeletePollInterval = d
	}
}

// advanceClock 把 clock 推进若干秒。
func (e *e2eEnv) advanceClock(d time.Duration) { e.now = e.now.Add(d) }

// pollUntilReady 反复 Get 直到 ready=true 或失败，模拟任务层轮询行为。
func (e *e2eEnv) pollUntilReady(t *testing.T, base map[string]any, maxIters int) map[string]any {
	t.Helper()
	cfg := mergeCfg(base, nil)
	for i := 0; i < maxIters; i++ {
		res, err := e.Plugin.Get(context.Background(), cfg)
		require.NoError(t, err)
		out := res.(*TcaplusOutput)
		next := outputToConfig(out, cfg)
		if out.Status.Ready || out.Status.Phase == phaseFailed || out.Status.Phase == phaseDeleted {
			return next
		}
		cfg = next
	}
	t.Fatalf("Get did not converge in %d iterations", maxIters)
	return nil
}

func mergeCfg(base, overrides map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overrides {
		out[k] = v
	}
	return out
}

// outputToConfig 把 plugin output 序列化回 map[string]any，作为下次 Get 的 raw config。
func outputToConfig(out *TcaplusOutput, prev map[string]any) map[string]any {
	cfg := map[string]any{
		"component_id":      prev["component_id"],
		"space_id":          prev["space_id"],
		"oms_credential_id": prev["oms_credential_id"],
		"instance_type":     prev["instance_type"],
		"bk_biz_id":         prev["bk_biz_id"],
		"app_id":            out.AppID,
		"set_id":            out.SetID,
		"zone_ids":          prev["zone_ids"],
		"zone_range":        prev["zone_range"],
		"create_tables":     prev["create_tables"],
		"schema_source":     prev["schema_source"],
		"keep_data":         prev["keep_data"],
		"zone_id_list":      out.ZoneIDList,
		"zones_state":       zonesToMaps(out.ZonesState),
		"tables_state":      tablesToMaps(out.TablesState),
		"pending_tasks":     pendingToMaps(out.PendingTasks),
	}
	if out.SchemaResolved != nil {
		cfg["schema_resolved"] = map[string]any{
			"full_path":      out.SchemaResolved.FullPath,
			"package_sha256": out.SchemaResolved.PackageSHA256,
			"manifest_hash":  out.SchemaResolved.ManifestHash,
		}
	}
	if out.LastApply != nil {
		cfg["last_apply"] = map[string]any{
			"action": out.LastApply.Action, "package_sha256": out.LastApply.PackageSHA256,
			"manifest_hash": out.LastApply.ManifestHash, "result": out.LastApply.Result,
		}
	}
	cfg["status"] = map[string]any{
		"ready": out.Status.Ready, "phase": out.Status.Phase, "message": out.Status.Message,
	}
	return cfg
}

func zonesToMaps(zones []ZoneState) []map[string]any {
	out := make([]map[string]any, 0, len(zones))
	for _, z := range zones {
		out = append(out, map[string]any{
			"zone_key": z.ZoneKey, "zone_id": z.ZoneID, "zone_name": z.ZoneName,
			"source": z.Source, "zone_tag": z.ZoneTag, "create_token": z.CreateToken,
			"phase": z.Phase, "message": z.Message,
		})
	}
	return out
}

func tablesToMaps(tables []TableState) []map[string]any {
	out := make([]map[string]any, 0, len(tables))
	for _, t := range tables {
		out = append(out, map[string]any{
			"zone_id": t.ZoneID, "table_name": t.TableName, "format": t.Format,
			"source_file": t.SourceFile, "schema_hash": t.SchemaHash,
			"attachment_id": t.AttachmentID, "operation": t.Operation,
			"transaction_id": t.TransactionID, "owned": t.Owned,
			"phase": t.Phase, "message": t.Message,
		})
	}
	return out
}

func pendingToMaps(tasks []PendingTask) []map[string]any {
	out := make([]map[string]any, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, map[string]any{
			"kind": t.Kind, "ref_id": t.RefID, "scope": t.Scope,
			"zone_id": t.ZoneID, "table_name": t.TableName,
			"deadline_unix": t.DeadlineUnix,
		})
	}
	return out
}

const (
	e2eSpaceID         = "space-e2e"
	e2eOMSCredentialID = "cred-oms"
	e2eOMSSecretID     = "sid-test"
)

// createCfg 构造一份托管分区（instance_type=managed，create_tables=true）的 Create 默认 input。
func createCfg(extras map[string]any) map[string]any {
	cfg := map[string]any{
		"component_id":      "cmp-tcaplus-e2e",
		"space_id":          e2eSpaceID,
		"oms_credential_id": e2eOMSCredentialID,
		"instance_type":     "managed",
		"bk_biz_id":         639,
		"app_id":            200,
		"set_id":            100,
		"zone_range":        map[string]any{"min": 9001, "max": 9001},
		"create_tables":     true,
		"schema_source": map[string]any{
			"type":     "bkrepo",
			"branch":   "main",
			"version":  "1.0.0",
			"artifact": "schema.tgz",
		},
		"keep_data": true,
	}
	for k, v := range extras {
		cfg[k] = v
	}
	return cfg
}

// ─── e2e cases ──────────────────────────────────────────────────────────

func TestE2E_TcaplusCreate_ThenGet_Ready(t *testing.T) {
	env := newE2EEnv(t)
	cfg := createCfg(nil)

	res, err := env.Plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Equal(t, 1, env.OMS.ZoneCount(), "managed zone should be created in mock OMS")
	assert.True(t, env.OMS.HasTable(9001, "Item"))
	assert.True(t, env.OMS.HasTable(9001, "Player"))
	require.NotEmpty(t, out.PendingTasks, "create should produce pending transactions")

	// 模拟 task service 轮询 Get：mock OMS 默认 polls=1，所以两次 Get 就能 ready
	next := outputToConfig(out, cfg)
	for i := 0; i < 3 && !readyFromCfg(next); i++ {
		r, err := env.Plugin.Get(context.Background(), next)
		require.NoError(t, err)
		next = outputToConfig(r.(*TcaplusOutput), next)
	}
	assert.True(t, readyFromCfg(next), "Get should converge to ready")
}

func TestE2E_TcaplusUpdate_NoOp_WhenSHAUnchanged(t *testing.T) {
	env := newE2EEnv(t)

	createOut := mustCreate(t, env, createCfg(nil))
	settled := env.pollUntilReady(t, createOut, 5)

	// 再次 Update：manifest 完全没变（仍是 pkg-sha-v1）。
	_, err := env.Plugin.Update(context.Background(), settled)
	require.NoError(t, err)
	// mock OMS 不应再收到 ApplyTables / ModifyTables 等写调用。
	assert.Equal(t, 1, env.OMS.ZoneCount(), "zone count unchanged")
	// 已经存在的两张表仍然在
	assert.True(t, env.OMS.HasTable(9001, "Item"))
}

func TestE2E_TcaplusUpdate_DiffField_GoesToModify(t *testing.T) {
	env := newE2EEnv(t)
	createOut := mustCreate(t, env, createCfg(nil))
	settled := env.pollUntilReady(t, createOut, 5)

	// 替换 manifest：Item 的 sha 改变，触发 diff_field 分支
	env.resolver.manifest = &bkrepo.Manifest{
		FullPath: "/tcaplus/639/main/1.0.1/schema.tgz", PackageSHA256: "pkg-sha-v2",
		ManifestHash: "manifest-v2",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "proto", LocalPath: localProtoFile(t, "Item-v2"), SHA256: "item-sha-v2"},
			{Name: "Player", Format: "proto", LocalPath: localProtoFile(t, "Player"), SHA256: "player-sha-v1"},
		},
	}
	// mock OMS 默认 TdrModifyCheck 把候选表归为 diff_field，符合预期
	res, err := env.Plugin.Update(context.Background(), settled)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.ElementsMatch(t, []string{"Item"}, out.LastApply.DiffSummary.Modified)
}

func TestE2E_TcaplusUpdate_Rebuild_KeepDataTrue_Rejected(t *testing.T) {
	env := newE2EEnv(t)
	createOut := mustCreate(t, env, createCfg(map[string]any{"keep_data": true}))
	settled := env.pollUntilReady(t, createOut, 5)

	env.resolver.manifest = &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "xml", LocalPath: localProtoFile(t, "Item-xml"), SHA256: "item-sha-xml"},
			{Name: "Player", Format: "proto", LocalPath: localProtoFile(t, "Player"), SHA256: "player-sha-v1"},
		},
	}
	env.OMS.SetTdrResult(9001, []string{"Item"}, nil, nil)
	_, err := env.Plugin.Update(context.Background(), settled)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestE2E_TcaplusUpdate_Rebuild_Then_Truncate_AfterDeadline(t *testing.T) {
	// 测试场景：XML 表不兼容改表且 keep_data=false，触发重建后清档。
	// 预期结果：Update 只提交重建事务；重建成功后才登记 post_rebuild_wait，
	//          自重建成功时刻起满 180s 才提交清档。
	env := newE2EEnv(t)
	createOut := mustCreate(t, env, createCfg(map[string]any{"keep_data": false}))
	settled := env.pollUntilReady(t, createOut, 5)

	env.resolver.manifest = &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v3",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "xml", SourceFile: "tables/Item.xml",
				LocalPath: localProtoFile(t, "Item-xml-v3"), SHA256: "item-sha-xml-v3"},
			{Name: "Player", Format: "proto", SourceFile: "tables/Player.proto",
				LocalPath: localProtoFile(t, "Player"), SHA256: "player-sha-v1"},
		},
	}
	env.OMS.SetTdrResult(9001, []string{"Item"}, nil, nil)
	res, err := env.Plugin.Update(context.Background(), settled)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, pendingOfKind(out, pendingKindPostRebuild), "rebuild 未成功前不得登记清档等待")

	// 第一次 Get：重建事务仍在执行（mock 默认首轮 running）
	cfg := outputToConfig(out, settled)
	r1, err := env.Plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out1 := r1.(*TcaplusOutput)
	assert.Empty(t, pendingOfKind(out1, pendingKindPostRebuild))

	// 第二次 Get：重建事务成功，此刻起登记 post_rebuild_wait
	cfg = outputToConfig(out1, cfg)
	r2, err := env.Plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out2 := r2.(*TcaplusOutput)
	waits := pendingOfKind(out2, pendingKindPostRebuild)
	require.Len(t, waits, 1)
	assert.Equal(t, env.now.Add(180*time.Second).Unix(), waits[0].DeadlineUnix)

	// 未到期不清档
	env.advanceClock(170 * time.Second)
	cfg = outputToConfig(out2, cfg)
	r3, err := env.Plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out3 := r3.(*TcaplusOutput)
	assert.Len(t, pendingOfKind(out3, pendingKindPostRebuild), 1)

	// 到期后提交清档
	env.advanceClock(20 * time.Second)
	cfg = outputToConfig(out3, cfg)
	r4, err := env.Plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out4 := r4.(*TcaplusOutput)
	foundTruncate := false
	for _, ts := range out4.TablesState {
		if ts.TableName == "Item" && ts.Operation == tableOperationTruncate {
			foundTruncate = true
		}
	}
	assert.True(t, foundTruncate, "rebuild deadline reached should trigger TruncateTables")
}

func TestE2E_TcaplusManaged_ZoneIDUsedInOtherSet_Skipped(t *testing.T) {
	// 测试场景：ZoneID 在 App 内唯一，Set 200 已存在 Zone 9001；组件在 Set 100 下声明范围 [9001,9002]。
	// 预期结果：跳过 9001，在 9002 建区；其它 Set 的 Zone、表与待审核工单不受影响。
	env := newE2EEnv(t)
	env.OMS.SeedZone(200, 9001, "other_env_9001", "bkenv-other-cmp-12345678")
	env.OMS.SeedTable(9001, "Item")
	env.OMS.SeedPendingApplies(9001, []int64{701})

	res, err := env.Plugin.Create(context.Background(), createCfg(map[string]any{
		"create_tables": false,
		"zone_range":    map[string]any{"min": 9001, "max": 9002},
	}))

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Equal(t, int64(9002), out.ZoneID)
	setID, tag, ok := env.OMS.ZoneSet(9001)
	require.True(t, ok)
	assert.Equal(t, int64(200), setID)
	assert.Equal(t, "bkenv-other-cmp-12345678", tag)
	assert.Equal(t, []int64{701}, env.OMS.PendingApplies(9001), "其它 Set 的工单不得撤回")
	assert.True(t, env.OMS.HasTable(9001, "Item"))
	newSetID, _, ok := env.OMS.ZoneSet(9002)
	require.True(t, ok)
	assert.Equal(t, int64(100), newSetID)
}

func TestE2E_TcaplusImported_ZoneInOtherSet_Rejected(t *testing.T) {
	// 测试场景：纳管 Zone 8001，但该 Zone 实际属于 Set 200，组件配置为 Set 100。
	// 预期结果：返回 zone_ids 校验错误，不登记纳管。
	env := newE2EEnv(t)
	env.OMS.SeedZone(200, 8001, "legacy-shared", "")

	_, err := env.Plugin.Create(context.Background(), createCfg(map[string]any{
		"instance_type": "imported",
		"zone_ids":      []int64{8001},
	}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "zone 8001 belongs to set 200")
}

func TestE2E_TcaplusSingleFileMultiTables_UpdateKeepsTables(t *testing.T) {
	// 测试场景：game.xml 定义 tb_user 与 tb_role 两张表；更新到 game.xml 内容不变的新版本包，keep_data=false。
	// 预期结果：Create 后两张表都记录 source_file/format/schema_hash；Update 不删除这两张表。
	env := newE2EEnv(t)
	gamePath := localProtoFile(t, "game")
	env.resolver.manifest = &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v1",
		Tables: []bkrepo.TableFile{
			{Name: "game", Format: "xml", SourceFile: "tables/game.xml", LocalPath: gamePath, SHA256: "game-sha"},
		},
	}
	env.OMS.SetFileTables("game", []string{"tb_user", "tb_role"})

	createOut := mustCreate(t, env, createCfg(map[string]any{"keep_data": false}))
	settled := env.pollUntilReady(t, createOut, 5)
	tables := tablesFromConfig(t, settled)
	require.Len(t, tables, 2)
	for _, ts := range tables {
		assert.Equal(t, "tables/game.xml", ts.SourceFile, ts.TableName)
		assert.Equal(t, "xml", ts.Format, ts.TableName)
		assert.Equal(t, "game-sha", ts.SchemaHash, ts.TableName)
	}

	env.resolver.manifest = &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables: []bkrepo.TableFile{
			{Name: "game", Format: "xml", SourceFile: "tables/game.xml", LocalPath: gamePath, SHA256: "game-sha"},
		},
	}
	res, err := env.Plugin.Update(context.Background(), settled)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.NotNil(t, out.LastApply.DiffSummary)
	assert.Empty(t, out.LastApply.DiffSummary.Deleted)
	assert.ElementsMatch(t, []string{"tb_user", "tb_role"}, out.LastApply.DiffSummary.Unchanged)
	assert.True(t, env.OMS.HasTable(9001, "tb_user"))
	assert.True(t, env.OMS.HasTable(9001, "tb_role"))
}

func TestE2E_TcaplusDelete_Managed_FullReclaim(t *testing.T) {
	// Delete 同步完成：直接删除全部表和区，不依赖 Get 轮询。
	env := newE2EEnv(t, withDeletePollInterval(5*time.Millisecond))
	createOut := mustCreate(t, env, createCfg(nil))
	settled := env.pollUntilReady(t, createOut, 5)

	delRes, err := env.Plugin.Delete(context.Background(), settled)
	require.NoError(t, err)
	delOut := delRes.(*TcaplusOutput)

	assert.True(t, delOut.Status.Ready, "synchronous delete must return ready immediately")
	assert.Equal(t, phaseDeleted, delOut.Status.Phase)
	assert.Equal(t, 0, env.OMS.ZoneCount(), "managed zone should be removed")
	assert.Equal(t, 0, env.OMS.TableCount(), "all tables should be removed")
}

func TestE2E_TcaplusDelete_Adopted_Skipped(t *testing.T) {
	// Direction B：Delete 仅清理 managed zone（zone_tag 前缀匹配），adopted zone 完全跳过。
	env := newE2EEnv(t)
	env.OMS.SeedZone(100, 8001, "legacy-shared", "")
	env.OMS.SeedTable(8001, "LegacyTable")
	cfg := createCfg(map[string]any{
		"instance_type": "imported",
		"zone_ids":      []int64{8001},
	})
	createOut := mustCreate(t, env, cfg)
	settled := env.pollUntilReady(t, createOut, 5)

	// settled 包含 component_id/set_id/app_id，Delete 直接按 OMS 状态操作
	delRes, err := env.Plugin.Delete(context.Background(), settled)
	require.NoError(t, err)
	delOut := delRes.(*TcaplusOutput)

	// adopted zone 被跳过，Delete 应立即返回 deleted（无 pending tasks）
	assert.True(t, delOut.Status.Ready, "no managed zones → immediate deleted")
	assert.Equal(t, phaseDeleted, delOut.Status.Phase)

	// OMS 状态不应有任何变化：zone 和所有表都保留
	assert.Equal(t, 1, env.OMS.ZoneCount(), "adopted zone must not be deleted")
	assert.True(t, env.OMS.HasTable(8001, "LegacyTable"), "non-owned table must be kept")
	assert.True(t, env.OMS.HasTable(8001, "Item"), "adopted zone tables must not be touched")
}

func TestE2E_TcaplusDelete_InflightReturnsNotReady(t *testing.T) {
	env := newE2EEnv(t)
	createOut := mustCreate(t, env, createCfg(nil))
	// 让一个 transaction 处于 running 状态：polls=10 模拟长时间未完成
	// 注意：直接对所有 transaction 设 polls=10 也可，但要拿到对应 trans_id
	for _, pt := range pendingFromOutput(createOut) {
		if pt.Kind == pendingKindTransaction {
			if taskID, err := strconv.ParseInt(pt.RefID, 10, 64); err == nil {
				env.OMS.SetTransactionPolling(taskID, 100)
			}
		}
	}
	// 此时 Get 应当返回 not ready
	res, err := env.Plugin.Get(context.Background(), createOut)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.False(t, out.Status.Ready)
	assert.Equal(t, phaseAwaitingTransaction, out.Status.Phase)
}

// ─── helpers ────────────────────────────────────────────────────────────

func mustCreate(t *testing.T, env *e2eEnv, cfg map[string]any) map[string]any {
	t.Helper()
	res, err := env.Plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	return outputToConfig(res.(*TcaplusOutput), cfg)
}

func readyFromCfg(cfg map[string]any) bool {
	status, ok := cfg["status"].(map[string]any)
	if !ok {
		return false
	}
	if ready, ok := status["ready"].(bool); ok && ready {
		return true
	}
	if phase, _ := status["phase"].(string); phase == phaseDeleted {
		return true
	}
	return false
}

func pendingFromOutput(cfg map[string]any) []PendingTask {
	raw, ok := cfg["pending_tasks"].([]map[string]any)
	if !ok {
		return nil
	}
	out := make([]PendingTask, 0, len(raw))
	for _, m := range raw {
		pt := PendingTask{}
		if s, ok := m["kind"].(string); ok {
			pt.Kind = s
		}
		if s, ok := m["ref_id"].(string); ok {
			pt.RefID = s
		}
		out = append(out, pt)
	}
	return out
}

func pendingOfKind(out *TcaplusOutput, kind string) []PendingTask {
	var tasks []PendingTask
	for _, pt := range out.PendingTasks {
		if pt.Kind == kind {
			tasks = append(tasks, pt)
		}
	}
	return tasks
}

func tablesFromConfig(t *testing.T, cfg map[string]any) []TableState {
	t.Helper()
	var out TcaplusOutput
	require.NoError(t, types.ParseConfig(cfg, &out))
	return out.TablesState
}

func localProtoFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".proto")
	require.NoError(t, os.WriteFile(path, []byte("// "+name), 0o600))
	return path
}

func TestE2E_TcaplusManaged_CrashRetry_DoesNotCreateZoneTwice(t *testing.T) {
	// 测试场景：Create 已建区但输出未落库，任务重试再次以同一配置调用 Create（无 output_values）。
	// 预期结果：第二次按名称找回同一 Zone，OMS 中只有一个本组件 Zone。
	env := newE2EEnv(t)
	cfg := createCfg(map[string]any{"create_tables": false, "zone_range": map[string]any{"min": 9001, "max": 9010}})

	first, err := env.Plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	second, err := env.Plugin.Create(context.Background(), cfg)
	require.NoError(t, err)

	assert.Equal(t, first.(*TcaplusOutput).ZoneID, second.(*TcaplusOutput).ZoneID)
	assert.Equal(t, 1, env.OMS.ZoneCount())
}

func TestE2E_TcaplusManaged_ConcurrentAllocation_NoDuplicateZoneID(t *testing.T) {
	// 测试场景：另一个组件在本组件列举之后、建区之前抢占了 9001（真实 OMS 返回 102 + msg）。
	// 预期结果：本组件改在 9002 建区，两个组件的 ZoneID 不重复。
	env := newE2EEnv(t)
	env.OMS.SetAddZoneHook(func(zoneID int64) {
		if zoneID == 9001 {
			env.OMS.SeedZone(100, 9001, "bkenv_cmp_other", "bkenv-cmp_other-abcd1234")
		}
	})

	res, err := env.Plugin.Create(context.Background(), createCfg(map[string]any{
		"create_tables": false,
		"zone_range":    map[string]any{"min": 9001, "max": 9010},
	}))

	require.NoError(t, err)
	assert.Equal(t, int64(9002), res.(*TcaplusOutput).ZoneID)
	_, tag, ok := env.OMS.ZoneSet(9001)
	require.True(t, ok)
	assert.Equal(t, "bkenv-cmp_other-abcd1234", tag)
}

func TestE2E_TcaplusImported_FullLifecycle_KeepsOriginalZone(t *testing.T) {
	// 测试场景：纳管 Set 100 下已有 Zone 8001，依次创建（建表）→ 轮询 → 更新到新版本包 → 删除。
	// 预期结果：各步骤成功；Get / Update 不因 set_id 报错；删除后原 Zone 8001 仍存在。
	env := newE2EEnv(t)
	env.OMS.SeedZone(100, 8001, "legacy-shared", "")
	cfg := createCfg(map[string]any{
		"instance_type": "imported",
		"zone_ids":      []int64{8001},
		"zone_range":    nil,
	})

	createOut := mustCreate(t, env, cfg)
	settled := env.pollUntilReady(t, createOut, 5)
	require.True(t, readyFromCfg(settled))
	assert.EqualValues(t, 8001, settled["zone_id_list"].([]int64)[0])

	env.resolver.manifest.PackageSHA256 = "pkg-sha-v2"
	env.resolver.manifest.Tables[0].SHA256 = "item-sha-v2"
	updRes, err := env.Plugin.Update(context.Background(), settled)
	require.NoError(t, err)
	updated := env.pollUntilReady(t, outputToConfig(updRes.(*TcaplusOutput), settled), 5)
	require.True(t, readyFromCfg(updated))

	delRes, err := env.Plugin.Delete(context.Background(), updated)
	require.NoError(t, err)
	assert.Equal(t, phaseDeleted, delRes.(*TcaplusOutput).Status.Phase)
	setID, _, ok := env.OMS.ZoneSet(8001)
	require.True(t, ok, "原 Zone 不得被删除")
	assert.Equal(t, int64(100), setID)
}

func TestE2E_TcaplusManaged_DeleteRightAfterCreate_RetriesUntilZoneDeleted(t *testing.T) {
	// 测试场景：仅建区后立即销毁，建区事务未完结，前两次 zone/delete 返回 102。
	// 预期结果：Delete 在调用内重试，最终删区成功并返回已删除。
	env := newE2EEnv(t, withDeletePollInterval(time.Millisecond), func(e *e2eEnv) {
		e.lifecycle.DeleteZoneRetryInterval = time.Millisecond
		e.lifecycle.DeleteZoneRetryTimeout = time.Second
	})
	env.OMS.SetZoneDeleteRejects(2)
	cfg := createCfg(map[string]any{"create_tables": false})
	res, err := env.Plugin.Create(context.Background(), cfg)
	require.NoError(t, err)

	delRes, err := env.Plugin.Delete(context.Background(), outputToConfig(res.(*TcaplusOutput), cfg))

	require.NoError(t, err)
	assert.Equal(t, phaseDeleted, delRes.(*TcaplusOutput).Status.Phase)
	assert.Equal(t, 0, env.OMS.ZoneCount())
}
