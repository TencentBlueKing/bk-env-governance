package tcaplus

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	deleteTestComponentID = "cmp-tcaplus-001"
	deleteTestSetID       = int64(100)
	deleteTestAppID       = int64(200)
	deleteTestZoneID      = int64(9001)
)

// deleteBaseCfg 构造 Delete 调用所需的最小配置，component_id/set_id/app_id 均来自表单输入。
func deleteBaseCfg(extras map[string]any) map[string]any {
	base := map[string]any{
		"component_id": deleteTestComponentID,
		"set_id":       deleteTestSetID,
		"app_id":       deleteTestAppID,
	}
	for k, v := range extras {
		base[k] = v
	}
	return base
}

// seedManagedZone 向 fakeOMSClient 注入一个本组件 managed zone（zone_tag 按约定格式生成）。
func seedManagedZone(oms *fakeOMSClient, componentID string, setID, zoneID int64, tableNames []string) {
	tag := managedZoneTag(componentID, managedCreateToken(componentID, setID))
	oms.ensureZone(zoneID, setID, managedZoneName(componentID), tag)
	setExistingTableNames(oms, zoneID, tableNames)
}

func TestDelete_ManagedZone_SynchronouslyDeletesTablesAndZone(t *testing.T) {
	// 测试场景：Delete 同步执行 DeleteTables + DeleteZones，直接返回 ready=true。
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, []string{"Item", "Player"})

	plugin := New(
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()),
	)

	res, err := plugin.Delete(context.Background(), deleteBaseCfg(nil))
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	require.Len(t, oms.cleanCalls, 1)
	require.Len(t, oms.deleteRequests, 1)
	assert.ElementsMatch(t, []string{"Item", "Player"}, oms.deleteRequests[0].TableNames)
	require.Len(t, oms.deletedZones, 1)
	assert.ElementsMatch(t, []int64{deleteTestZoneID}, oms.deletedZones[0].ZoneIDs)

	// 同步 Delete：直接返回 deleted
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
	assert.Empty(t, out.PendingTasks)
	assert.Empty(t, out.ZonesState)
}

func TestDelete_AdoptedZone_Skipped(t *testing.T) {
	// 测试场景：adopted zone 不在本组件 managed zone 列表，Delete 直接标记 deleted，不触发任何 OMS 删除。
	oms := newFakeOMSClient()
	// 模拟 OMS 上有一个 adopted zone（zone_tag 不匹配本组件前缀）
	oms.ensureZone(8001, deleteTestSetID, "legacy-shared", "")
	setExistingTableNames(oms, 8001, []string{"LegacyTable", "OurTable"})

	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	res, err := plugin.Delete(context.Background(), deleteBaseCfg(nil))
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	assert.Empty(t, oms.deleteRequests, "adopted zone tables must not be deleted")
	assert.Empty(t, oms.deletedZones, "adopted zone must not be deleted")
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func TestDelete_NoManagedZonesInOMS_ReturnsDeleted(t *testing.T) {
	// 测试场景：OMS 中没有本组件的 managed zone（已回收或从未创建），直接标 deleted。
	oms := newFakeOMSClient()

	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	res, err := plugin.Delete(context.Background(), deleteBaseCfg(nil))
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	assert.Empty(t, oms.deleteRequests)
	assert.Empty(t, oms.cleanCalls)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func TestDelete_DeletePendingTasksDelegatesToGet(t *testing.T) {
	// 测试场景：rawConfig 中有 delete-specific pending_tasks 时，Delete 委托给 Get 轮询，不重复触发 OMS 删除。
	oms := newFakeOMSClient()
	oms.transactionStatuses["1"] = TransactionStatus{TransactionID: "1", Phase: TransactionPhaseSucceeded}

	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := deleteBaseCfg(map[string]any{
		"pending_tasks": []map[string]any{
			{"kind": pendingKindDeleteTransaction, "ref_id": "1", "zone_id": deleteTestZoneID, "table_name": "Item"},
		},
		"zones_state": []map[string]any{
			{
				"zone_key": "world-m0", "zone_id": deleteTestZoneID, "zone_name": "cmp_tcaplus_001_9001",
				"source": "managed", "phase": phaseDeleting,
			},
		},
		"tables_state": []map[string]any{
			{"zone_id": deleteTestZoneID, "table_name": "Item", "owned": true, "phase": phaseDeleting},
		},
	})

	res, err := plugin.Delete(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	assert.Empty(t, oms.cleanCalls, "delegation to Get must not trigger CleanZoneTrans")
	assert.Empty(t, out.PendingTasks)
}

func TestDelete_CreatePendingTasks_AreIgnored(t *testing.T) {
	// 测试场景：rawConfig 中仅有 Create 遗留的 kind=transaction pending_tasks 时，
	// Delete 不委托 Get，而是正常走 OMS 发现流程并同步删除。
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, []string{"Item"})

	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := deleteBaseCfg(map[string]any{
		// Create 产生的 pending_tasks 应被 hasDeletePendingTasks 忽略
		"pending_tasks": []map[string]any{
			{"kind": pendingKindTransaction, "ref_id": "999", "zone_id": deleteTestZoneID, "table_name": "Item"},
		},
	})

	res, err := plugin.Delete(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	assert.NotEmpty(t, oms.deleteRequests, "Delete must proceed with OMS deletion, not delegate to Get")
	assert.NotEmpty(t, oms.deletedZones, "Zone must be deleted synchronously")
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func TestDelete_AlreadyEmpty_ReturnsDeleted(t *testing.T) {
	oms := newFakeOMSClient()
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	// 无 component_id/app_id → 无法查 OMS → 标记 deleted
	cfg := map[string]any{"set_id": int64(100)}
	res, err := plugin.Delete(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.deleteRequests)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func TestDelete_RejectsMissingSetID(t *testing.T) {
	oms := newFakeOMSClient()
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	_, err := plugin.Delete(context.Background(), map[string]any{})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestDelete_ManagedZone_NoTables_StillDeletesZone(t *testing.T) {
	// 测试场景：managed zone 存在但无表时，Delete 跳过 DeleteTables，直接调用 DeleteZones。
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, nil)

	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	res, err := plugin.Delete(context.Background(), deleteBaseCfg(nil))
	require.NoError(t, err)
	out := res.(*TcaplusOutput)

	assert.Empty(t, oms.deleteRequests, "no tables to delete")
	require.Len(t, oms.deletedZones, 1, "zone must still be deleted")
	assert.ElementsMatch(t, []int64{deleteTestZoneID}, oms.deletedZones[0].ZoneIDs)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func newDeleteRetryPlugin(oms *fakeOMSClient, timeout time.Duration) interface {
	Delete(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
} {
	return New(
		WithOMSClient(oms),
		WithLogger(zap.NewNop()),
		WithLifecycleConfig(LifecycleConfig{
			DeletePollInterval:      time.Millisecond,
			DeleteZoneRetryInterval: time.Millisecond,
			DeleteZoneRetryTimeout:  timeout,
		}),
	).(interface {
		Delete(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
	})
}

func TestDelete_ZoneCreating102_ShouldRetryUntilDeleted(t *testing.T) {
	// 测试场景：刚建区即销毁，建区事务未完结，zone/delete 前两次返回 102。
	// 预期结果：Delete 核实 Zone 仍属于本组件后在调用内重试，第三次删区成功并返回已删除。
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, nil)
	busy := &OMSBusinessError{RawCode: 102, Message: "存在未完结的事务"}
	oms.deleteZoneErrs = []error{busy, busy}

	res, err := newDeleteRetryPlugin(oms, time.Second).Delete(context.Background(), deleteBaseCfg(nil))

	require.NoError(t, err)
	assert.Equal(t, phaseDeleted, res.(*TcaplusOutput).Status.Phase)
	require.Len(t, oms.deletedZones, 1)
	assert.Empty(t, oms.deleteZoneErrs)
}

func TestDelete_ZoneDelete102Persists_ShouldFailAfterTimeout(t *testing.T) {
	// 测试场景：zone/delete 持续返回 102，超过重试截止时间。
	// 预期结果：Delete 返回失败，错误包含 OMS 返回信息。
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, nil)
	busy := &OMSBusinessError{RawCode: 102, Message: "存在未完结的事务"}
	for i := 0; i < 1000; i++ {
		oms.deleteZoneErrs = append(oms.deleteZoneErrs, busy)
	}

	_, err := newDeleteRetryPlugin(oms, 20*time.Millisecond).Delete(context.Background(), deleteBaseCfg(nil))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "存在未完结的事务")
	assert.Empty(t, oms.deletedZones)
}

func TestDelete_ZoneDeleteOtherError_ShouldNotRetry(t *testing.T) {
	oms := newFakeOMSClient()
	seedManagedZone(oms, deleteTestComponentID, deleteTestSetID, deleteTestZoneID, nil)
	oms.deleteZoneErrs = []error{&OMSBusinessError{RawCode: 108, Message: "无权限"}, nil}

	_, err := newDeleteRetryPlugin(oms, time.Second).Delete(context.Background(), deleteBaseCfg(nil))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "无权限")
	assert.Len(t, oms.deleteZoneErrs, 1, "非 102 错误不重试")
}

func TestDelete_ListWithoutTag_FindsZoneByNewName(t *testing.T) {
	// 测试场景：真实 OMS 的 zone-list 不返回 zone_tag，本组件 Zone 名为 bkenv_<env_name>_<component_id> 或 bkenv_<component_id>；
	// 且 Delete 调用时未透传 environment_name。
	// 预期结果：按后缀匹配找到后用 GetZone 核验 zone_tag，删除该 Zone；同名但 tag 不属于本组件的 Zone 不删除。
	for _, envName := range []string{"", "qa-daily"} {
		t.Run("env="+envName, func(t *testing.T) {
			oms := newFakeOMSClient()
			tag := managedZoneTag(deleteTestComponentID, managedCreateToken(deleteTestComponentID, deleteTestSetID))
			oms.ensureZone(deleteTestZoneID, deleteTestSetID, managedZoneName(deleteTestComponentID, envName), tag)
			setExistingTableNames(oms, deleteTestZoneID, []string{"Item"})
			oms.listZonesWithoutTag = true

			res, err := newDeleteRetryPlugin(oms, time.Second).Delete(context.Background(), deleteBaseCfg(nil))

			require.NoError(t, err)
			assert.Equal(t, phaseDeleted, res.(*TcaplusOutput).Status.Phase)
			require.Len(t, oms.deletedZones, 1)
			assert.Equal(t, []int64{deleteTestZoneID}, oms.deletedZones[0].ZoneIDs)
		})
	}

	other := newFakeOMSClient()
	other.ensureZone(deleteTestZoneID, deleteTestSetID, managedZoneName(deleteTestComponentID, "qa-daily"), "manual-tag")
	other.listZonesWithoutTag = true
	_, err := newDeleteRetryPlugin(other, time.Second).Delete(context.Background(), deleteBaseCfg(nil))
	require.NoError(t, err)
	assert.Empty(t, other.deletedZones)
}
