package tcaplus

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestGet_PostRebuildWait_BeforeDeadline_Carries(t *testing.T) {
	// 测试场景：rebuild 后等待 deadline 的任务，时钟未到 deadline -> 保留任务，不调 Truncate。
	oms := newFakeOMSClient()
	deadlineTime := time.Date(2026, 6, 26, 12, 3, 0, 0, time.UTC) // 12:00 + 180s
	now := deadlineTime.Add(-1 * time.Second)
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()), WithClock(func() time.Time { return now }))

	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseReady},
		},
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "operation": tableOperationRebuild, "phase": phaseReady},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindPostRebuild, "zone_id": 9001, "table_name": "Item", "deadline_unix": deadlineTime.Unix()},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.truncateRequests, "before deadline should not call Truncate")
	require.Len(t, out.PendingTasks, 1)
	assert.Equal(t, pendingKindPostRebuild, out.PendingTasks[0].Kind)
}

func TestGet_PostRebuildWait_AfterDeadline_TriggersTruncate(t *testing.T) {
	oms := newFakeOMSClient()
	deadlineTime := time.Date(2026, 6, 26, 12, 3, 0, 0, time.UTC)
	now := deadlineTime.Add(1 * time.Second)
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()), WithClock(func() time.Time { return now }))

	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseReady},
		},
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "operation": tableOperationRebuild, "phase": phaseReady},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindPostRebuild, "zone_id": 9001, "table_name": "Item", "deadline_unix": deadlineTime.Unix()},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.truncateRequests, 1, "after deadline should call TruncateTables")
	assert.ElementsMatch(t, []string{"Item"}, oms.truncateRequests[0].TableNames)
	// post_rebuild_wait 已收掉，应当只留 truncate 事务 pending
	var hasTxn, hasWait bool
	for _, pt := range out.PendingTasks {
		switch pt.Kind {
		case pendingKindTransaction:
			hasTxn = true
		case pendingKindPostRebuild:
			hasWait = true
		}
	}
	assert.True(t, hasTxn, "expected truncate transaction pending")
	assert.False(t, hasWait, "post_rebuild_wait should be consumed")
}

func TestGet_DeleteWaitZone_AfterDeadline_DeletesZone(t *testing.T) {
	oms := newFakeOMSClient()
	deadlineTime := time.Date(2026, 6, 26, 12, 3, 0, 0, time.UTC)
	now := deadlineTime.Add(1 * time.Second)
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()), WithClock(func() time.Time { return now }))

	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseDeleting},
		},
		// 表都已经标记 deleted，模拟 owned 表事务都终态后留下的空 zone
		"tables_state": []map[string]any{},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindDeleteWaitZone, "zone_id": 9001, "deadline_unix": deadlineTime.Unix()},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.deletedZones, 1)
	assert.ElementsMatch(t, []int64{9001}, oms.deletedZones[0].ZoneIDs)
	assert.Empty(t, out.ZonesState)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseDeleted, out.Status.Phase)
}

func TestGet_DeleteWaitZone_TablesStillPresent_HoldsTask(t *testing.T) {
	// 测试场景：deadline 到，但还有未完成的表（phase != deleted/orphaned） -> 保留 wait 任务。
	oms := newFakeOMSClient()
	deadlineTime := time.Date(2026, 6, 26, 12, 3, 0, 0, time.UTC)
	now := deadlineTime.Add(1 * time.Second)
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()), WithClock(func() time.Time { return now }))

	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseDeleting},
		},
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "operation": tableOperationDelete, "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindDeleteWaitZone, "zone_id": 9001, "deadline_unix": deadlineTime.Unix()},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, oms.deletedZones, "should not delete zone while tables still pending")
	require.Len(t, out.PendingTasks, 1)
	assert.Equal(t, pendingKindDeleteWaitZone, out.PendingTasks[0].Kind)
}

func TestGet_DriftDetected_MarksZonePhase(t *testing.T) {
	// 测试场景：无 pending、tables_state 期望 [Item]，但 OMS 实际有 [Item, Strange] -> zone phase=drift。
	oms := newFakeOMSClient()
	setExistingTableNames(oms, 9001, []string{"Item", "Strange"})
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseReady},
		},
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "phase": phaseReady},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, out.ZonesState, 1)
	assert.Equal(t, phaseDrift, out.ZonesState[0].Phase)
	assert.Contains(t, out.ZonesState[0].Message, "Strange")
}

func TestGet_TransactionSucceededRemovesDeletedTable(t *testing.T) {
	// 测试场景：DeleteTables 事务终态后，对应行应从 tables_state 移除。
	oms := newFakeOMSClient()
	oms.transactionStatuses["1"] = TransactionStatus{
		TransactionID: "1", Phase: TransactionPhaseSucceeded,
	}
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := map[string]any{
		"set_id": 100,
		"zones_state": []map[string]any{
			{"zone_id": 9001, "source": "managed", "phase": phaseReady},
		},
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "operation": tableOperationDelete,
				"transaction_id": "1", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindDeleteTransaction, "ref_id": "1", "zone_id": 9001, "table_name": "Item"},
		},
	}
	res, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, out.PendingTasks)
	assert.Empty(t, out.TablesState, "delete-succeeded tables should be removed from state")
}

func TestGet_RebuildTransactionSucceeded_ShouldRegisterPostRebuildWait(t *testing.T) {
	// 测试场景：XML 表重建事务成功。
	// 预期结果：此刻起登记 post_rebuild_wait，deadline = now + PostRebuildWait；不立即清档。
	oms := newFakeOMSClient()
	oms.transactionStatuses["31"] = TransactionStatus{TransactionID: "31", Phase: TransactionPhaseSucceeded}
	now := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()),
		WithClock(func() time.Time { return now }),
		WithLifecycleConfig(LifecycleConfig{PostRebuildWait: 180 * time.Second}))

	res, err := plugin.Get(context.Background(), map[string]any{
		"set_id": 100,
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "format": "xml", "operation": tableOperationRebuild,
				"transaction_id": "31", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindTransaction, "ref_id": "31", "zone_id": 9001, "table_name": "Item"},
		},
	})

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, out.PendingTasks, 1)
	assert.Equal(t, pendingKindPostRebuild, out.PendingTasks[0].Kind)
	assert.Equal(t, now.Add(180*time.Second).Unix(), out.PendingTasks[0].DeadlineUnix)
	assert.Empty(t, oms.truncateRequests)
	assert.False(t, out.Status.Ready)
}

func TestGet_RebuildTransactionFailed_ShouldNotTruncate(t *testing.T) {
	// 测试场景：XML 表重建事务失败。
	// 预期结果：不登记清档等待、不清档，组件状态为失败。
	oms := newFakeOMSClient()
	oms.transactionStatuses["32"] = TransactionStatus{
		TransactionID: "32", Phase: TransactionPhaseFailed, Message: "rebuild failed",
	}
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	res, err := plugin.Get(context.Background(), map[string]any{
		"set_id": 100,
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "format": "xml", "operation": tableOperationRebuild,
				"transaction_id": "32", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindTransaction, "ref_id": "32", "zone_id": 9001, "table_name": "Item"},
		},
	})

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, out.PendingTasks)
	assert.Empty(t, oms.truncateRequests)
	assert.Equal(t, phaseFailed, out.Status.Phase)
}

func TestGet_ProtoRecreateSucceeded_ShouldNotRegisterPostRebuildWait(t *testing.T) {
	// 测试场景：proto 表先删后建（operation=rebuild, format=proto）的事务成功。
	// 预期结果：proto 路径不需要清档，不登记 post_rebuild_wait。
	oms := newFakeOMSClient()
	oms.transactionStatuses["33"] = TransactionStatus{TransactionID: "33", Phase: TransactionPhaseSucceeded}
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))

	res, err := plugin.Get(context.Background(), map[string]any{
		"set_id": 100,
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "format": "proto", "operation": tableOperationRebuild,
				"transaction_id": "33", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindTransaction, "ref_id": "33", "zone_id": 9001, "table_name": "Item"},
		},
	})

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.Empty(t, out.PendingTasks)
}

func TestGet_FailedTableInState_ShouldStayFailed(t *testing.T) {
	// 测试场景：上一轮 Get 已把事务失败写入 tables_state 并移出 pending_tasks，再次 Get。
	// 预期结果：组件仍为失败，消息包含该表失败原因。
	oms := newFakeOMSClient()
	oms.transactionStatuses["34"] = TransactionStatus{
		TransactionID: "34", Phase: TransactionPhaseFailed, Message: "schema invalid",
	}
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
	cfg := map[string]any{
		"set_id": 100,
		"tables_state": []map[string]any{
			{"zone_id": 9001, "table_name": "Item", "transaction_id": "34", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]any{
			{"kind": pendingKindTransaction, "ref_id": "34", "zone_id": 9001, "table_name": "Item"},
		},
	}
	first, err := plugin.Get(context.Background(), cfg)
	require.NoError(t, err)
	firstOut := first.(*TcaplusOutput)
	require.Equal(t, phaseFailed, firstOut.Status.Phase)

	second, err := plugin.Get(context.Background(), map[string]any{
		"set_id":        firstOut.SetID,
		"tables_state":  firstOut.TablesState,
		"pending_tasks": firstOut.PendingTasks,
	})

	require.NoError(t, err)
	out := second.(*TcaplusOutput)
	assert.False(t, out.Status.Ready)
	assert.Equal(t, phaseFailed, out.Status.Phase)
	assert.Contains(t, out.Status.Message, "schema invalid")
}

func TestGet_LegacyOutputWithoutZoneID_ShouldBackfill(t *testing.T) {
	// 测试场景：存量组件输出只有 zone_id_list / zones_state，没有单值 zone_id。
	// 预期结果：Get 按 zones_state 回填 zone_id，游戏服可直接引用。
	plugin := New(WithOMSClient(newFakeOMSClient()), WithRuntimeDir(t.TempDir()))

	res, err := plugin.Get(context.Background(), map[string]interface{}{
		"set_id":       100,
		"app_id":       200,
		"zone_id_list": []int64{9001},
		"zones_state": []map[string]interface{}{
			{"zone_key": "world-m0", "zone_id": 9001, "source": "managed", "phase": phaseReady},
		},
		"status": map[string]interface{}{"ready": true, "phase": phaseReady},
	})

	require.NoError(t, err)
	assert.Equal(t, int64(9001), res.(*TcaplusOutput).ZoneID)
}

func TestGet_TablesReady_ShouldPromoteCreatingZone(t *testing.T) {
	// 测试场景：托管 Zone 建区后仍为 creating，全部建表事务成功。
	// 预期结果：Get 把 Zone 推进为 ready（缺陷 #8）。
	oms := newFakeOMSClient()
	oms.transactionStatuses["1"] = TransactionStatus{TransactionID: "1", Phase: TransactionPhaseSucceeded}
	setExistingTableNames(oms, 9001, []string{"Item"})
	plugin := New(WithOMSClient(oms), WithRuntimeDir(t.TempDir()))

	res, err := plugin.Get(context.Background(), map[string]interface{}{
		"set_id": 100, "app_id": 200, "zone_id": 9001, "zone_id_list": []int64{9001},
		"zones_state": []map[string]interface{}{
			{"zone_key": "world-m0", "zone_id": 9001, "source": "managed", "phase": phaseCreating},
		},
		"tables_state": []map[string]interface{}{
			{"zone_id": 9001, "table_name": "Item", "transaction_id": "1", "phase": phaseAwaitingTransaction},
		},
		"pending_tasks": []map[string]interface{}{
			{"kind": "transaction", "ref_id": "1", "scope": "table", "zone_id": 9001, "table_name": "Item"},
		},
	})

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	assert.True(t, out.Status.Ready)
	assert.Equal(t, phaseReady, out.ZonesState[0].Phase)
}
