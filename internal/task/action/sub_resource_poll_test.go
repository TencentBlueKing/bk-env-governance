package action

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

// requestSubPlan 返回插件请求中 _platform.sub_plan 的各项。
func requestSubPlan(t *testing.T, req *plugin.ExecuteComponentRequest) []map[string]any {
	t.Helper()
	platformCtx, ok := req.Config.AsMap()[plugin.ConfigKeyPlatform].(map[string]any)
	require.True(t, ok)
	raw, _ := platformCtx["sub_plan"].([]any)
	ops := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		ops = append(ops, item.(map[string]any))
	}
	return ops
}

// 子资源工单进行中时平台携带工单号续查，工单完成后父组件成功。
func TestComponentInstanceAction_SubResources_PendingThenDone_ShouldPollUntilDone(t *testing.T) {
	f := newSubResourceFixture(t)
	plan := []map[string]any{
		subOp("create", "account", "app_a", "", "", map[string]any{"name": "app_a"}),
		subOp("create", "account", "app_b", "", "", map[string]any{"name": "app_b"}),
	}
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "create", "pending", map[string]any{
				"ticket": "T-100", "observed": map[string]any{"account_id": float64(501)},
			}),
			subResult("account", "app_b", "create", "done", nil),
		},
	})
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "create", "pending", map[string]any{"ticket": "T-100"}),
		},
	})
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "create", "done", map[string]any{
				"observed": map[string]any{"account_id": float64(501)},
			}),
		},
	})
	f.action.subPollTimeout = time.Second
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, f.action.Run(ctx, subTestParams(plan)))

	require.Len(t, f.plugin.requests, 3)
	for _, req := range f.plugin.requests[1:] {
		assert.Equal(t, ActionGet, req.Action, "create / update 的续查走 Get")
		ops := requestSubPlan(t, req)
		require.Len(t, ops, 1, "已完成的子资源不再下发")
		assert.Equal(t, "app_a", ops[0]["slot_key"])
		assert.Equal(t, "T-100", ops[0]["ticket"], "续查必须携带原工单号，不重复提单")
		assert.Equal(t, float64(501), ops[0]["observed"].(map[string]any)["account_id"])
	}
	assert.NotContains(t, f.plugin.requests[1].Config.AsMap(), plugin.OutputKeySubResults,
		"上一轮 _sub_results 不得回注进续查配置")

	for _, slot := range []string{"app_a", "app_b"} {
		row := f.row(t, "account", slot)
		require.NotNil(t, row)
		assert.Equal(t, storemodel.SubResourceStatusRunning, row.Status)
		assert.Nil(t, row.Pending)
	}
}

// 轮询超时仍未完成时父组件失败，工单号写回子资源行供重试续查。
func TestComponentInstanceAction_SubResources_PendingTimeout_ShouldKeepTicketForRetry(t *testing.T) {
	f := newSubResourceFixture(t)
	plan := []map[string]any{
		subOp("create", "account", "app_a", "", "", map[string]any{"name": "app_a"}),
	}
	pendingOutput := map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "create", "pending", map[string]any{"ticket": "T-100"}),
		},
	}
	for range 50 {
		f.respondWith(t, pendingOutput)
	}
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, subTestParams(plan))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "外部工单进行中")

	assert.Greater(t, len(f.plugin.requests), 1, "超时前应至少续查一轮")
	row := f.row(t, "account", "app_a")
	require.NotNil(t, row)
	assert.Equal(t, "T-100", decodeJSONMap(t, row.Pending)["ticket"])
}

// 删除动作的续查再次调用 Delete，子资源完成后继续销毁本体。
func TestComponentInstanceAction_SubResources_DeletePending_ShouldRepollWithDelete(t *testing.T) {
	f := newSubResourceFixture(t)
	f.seed(t, &storemodel.ComponentSubResource{
		SubType: "account", SlotKey: "app_a", PolicyKey: "account/app_a",
		Spec: storemodel.JSON(`{"name":"app_a"}`), Status: storemodel.SubResourceStatusRunning,
	})
	plan := []map[string]any{subOp("delete", "account", "app_a", "", "", nil)}
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "delete", "pending", map[string]any{"ticket": "T-del"}),
		},
	})
	f.respondWith(t, map[string]any{
		"status": map[string]any{"phase": "deleted"},
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "delete", "done", nil),
		},
	})
	f.action.subPollTimeout = time.Second
	params := subTestParams(plan)
	params.Action = ActionDelete
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, f.action.Run(ctx, params))

	require.Len(t, f.plugin.requests, 2)
	assert.Equal(t, ActionDelete, f.plugin.requests[1].Action)
	assert.Equal(t, "T-del", requestSubPlan(t, f.plugin.requests[1])[0]["ticket"])
	assert.Nil(t, f.row(t, "account", "app_a"))
}
