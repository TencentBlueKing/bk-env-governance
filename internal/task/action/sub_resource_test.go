package action

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

const (
	subTestComponentID = "cmp-clb-main"
	subTestRef         = "clb_main"
)

type subResourceFixture struct {
	action    *ComponentInstanceAction
	instStore *mockActionComponentStore
	subStore  componentstore.ComponentSubResourceStore
	plugin    *spyPluginClient
}

func newSubResourceFixture(t *testing.T) *subResourceFixture {
	t.Helper()
	instStore := newMockActionComponentStore()
	instStore.addInstance(&storemodel.ComponentInstance{
		ComponentID:       subTestComponentID,
		Name:              subTestRef,
		ComponentType:     "clb",
		InputConfig:       storemodel.JSON(`{"name":"clb-v1"}`),
		DesiredConfig:     storemodel.JSON(`{"name":"clb-v2"}`),
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		Status:            storemodel.StatusRunning,
	})
	db := testutil.SetupTestDB(t, &storemodel.ComponentSubResource{})
	subStore := componentstore.NewMySQLComponentSubResourceStore(db)
	spy := &spyPluginClient{}
	action := &ComponentInstanceAction{
		pluginClient:    spy,
		componentStore:  instStore,
		subPollInterval: time.Millisecond,
		subPollTimeout:  20 * time.Millisecond,
	}
	action.WithSubResourceStore(subStore)
	return &subResourceFixture{action: action, instStore: instStore, subStore: subStore, plugin: spy}
}

func (f *subResourceFixture) respondWith(t *testing.T, output map[string]any) {
	t.Helper()
	out, err := structpb.NewStruct(output)
	require.NoError(t, err)
	f.plugin.responses = append(f.plugin.responses, &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: true,
		Output:         out,
	})
}

func (f *subResourceFixture) seed(t *testing.T, sub *storemodel.ComponentSubResource) *storemodel.ComponentSubResource {
	t.Helper()
	sub.ParentComponentID = subTestComponentID
	require.NoError(t, f.subStore.Create(context.Background(), sub))
	return sub
}

func (f *subResourceFixture) row(t *testing.T, subType, slotKey string) *storemodel.ComponentSubResource {
	t.Helper()
	row, err := f.subStore.GetBySlot(context.Background(), subTestComponentID, subType, slotKey)
	require.NoError(t, err)
	return row
}

func subTestParams(plan []map[string]any) *ComponentInstanceParams {
	config := map[string]any{"name": "clb-v2"}
	if plan != nil {
		ops := make([]any, len(plan))
		for i, op := range plan {
			ops[i] = op
		}
		config[plugin.ConfigKeyPlatform] = map[string]any{"base_op": "update", "sub_plan": ops}
	}
	return &ComponentInstanceParams{
		InstanceID:    "inst-clb",
		ComponentID:   subTestComponentID,
		ComponentRef:  subTestRef,
		ComponentType: "clb",
		Action:        ActionUpdate,
		PluginService: "platform-plugin",
		Config:        config,
	}
}

func subOp(op, subType, slotKey, parentType, parentKey string, spec map[string]any) map[string]any {
	m := map[string]any{
		"op": op, "sub_type": subType, "slot_key": slotKey, "policy_key": "HTTP-80/default",
	}
	if parentType != "" {
		m["parent_type"] = parentType
		m["parent_key"] = parentKey
	}
	if spec != nil {
		m["spec"] = spec
	}
	return m
}

func subResult(subType, slotKey, op, state string, extra map[string]any) map[string]any {
	m := map[string]any{"sub_type": subType, "slot_key": slotKey, "op": op, "state": state}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func decodeJSONMap(t *testing.T, raw storemodel.JSON) map[string]any {
	t.Helper()
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	return m
}

// AC-004：本体与全部子资源 done，父组件成功并整体更新 InputConfig。
func TestComponentInstanceAction_SubResources_AllDone_PromotesInputConfig(t *testing.T) {
	f := newSubResourceFixture(t)
	plan := []map[string]any{
		subOp("create", "listener", "HTTP-80", "", "", map[string]any{"protocol": "HTTP", "port": float64(80)}),
		subOp("create", "target_group", "tg1", "listener", "HTTP-80", map[string]any{"name": "tg1"}),
		subOp("create", "rs", "tg1/ins-a:8080", "target_group", "tg1", map[string]any{"weight": float64(10)}),
	}
	f.respondWith(t, map[string]any{
		"load_balancer_id": "lb-1",
		plugin.OutputKeySubResults: []any{
			subResult("listener", "HTTP-80", "create", "done", map[string]any{"observed": map[string]any{"listener_id": "lbl-1"}}),
			subResult("target_group", "tg1", "create", "done", map[string]any{"observed": map[string]any{"tg_id": "tg-1"}}),
			subResult("rs", "tg1/ins-a:8080", "create", "done", nil),
		},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := subTestParams(plan)

	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	inst, err := f.instStore.GetByComponentID(context.Background(), subTestComponentID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"clb-v2"}`, string(inst.InputConfig))
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
	output := decodeJSONMap(t, inst.OutputValues)
	assert.Equal(t, "lb-1", output["load_balancer_id"])
	assert.NotContains(t, output, plugin.OutputKeySubResults)

	listener := f.row(t, "listener", "HTTP-80")
	require.NotNil(t, listener)
	assert.Equal(t, storemodel.SubResourceStatusRunning, listener.Status)
	assert.Empty(t, listener.ParentSubID)
	assert.Equal(t, "HTTP-80/default", listener.PolicyKey)
	assert.Equal(t, "lbl-1", decodeJSONMap(t, listener.Observed)["listener_id"])

	tg := f.row(t, "target_group", "tg1")
	require.NotNil(t, tg)
	assert.Equal(t, listener.ID, tg.ParentSubID)

	rs := f.row(t, "rs", "tg1/ins-a:8080")
	require.NotNil(t, rs)
	assert.Equal(t, tg.ID, rs.ParentSubID)
	assert.Equal(t, float64(10), decodeJSONMap(t, rs.Spec)["weight"])
	assert.Nil(t, rs.Pending)
}

// AC-003：本体成功、某个子资源 failed 时，成功项落库，失败项保留原 spec 并标 failed，
// 父组件失败且 InputConfig 不更新。
func TestComponentInstanceAction_SubResources_PartialFailure_FailsParentAndKeepsInputConfig(t *testing.T) {
	f := newSubResourceFixture(t)
	tg := f.seed(t, &storemodel.ComponentSubResource{
		SubType: "target_group", SlotKey: "tg1", PolicyKey: "HTTP-80/default",
		Spec: storemodel.JSON(`{"name":"tg1"}`), Status: storemodel.SubResourceStatusRunning,
	})
	f.seed(t, &storemodel.ComponentSubResource{
		SubType: "rs", SlotKey: "tg1/ins-a:8080", PolicyKey: "HTTP-80/default", ParentSubID: tg.ID,
		Spec: storemodel.JSON(`{"weight":10}`), Observed: storemodel.JSON(`{"rs_id":"rs-a"}`),
		Status: storemodel.SubResourceStatusRunning,
	})
	f.seed(t, &storemodel.ComponentSubResource{
		SubType: "rs", SlotKey: "tg1/ins-c:8080", PolicyKey: "HTTP-80/default", ParentSubID: tg.ID,
		Spec: storemodel.JSON(`{"weight":10}`), Status: storemodel.SubResourceStatusRunning,
	})

	plan := []map[string]any{
		subOp("delete", "rs", "tg1/ins-c:8080", "target_group", "tg1", nil),
		subOp("update", "rs", "tg1/ins-a:8080", "target_group", "tg1", map[string]any{"weight": float64(20)}),
		subOp("create", "rs", "tg1/ins-b:8080", "target_group", "tg1", map[string]any{"weight": float64(10)}),
	}
	f.respondWith(t, map[string]any{
		"load_balancer_id": "lb-1",
		plugin.OutputKeySubResults: []any{
			subResult("rs", "tg1/ins-c:8080", "delete", "done", nil),
			subResult("rs", "tg1/ins-a:8080", "update", "failed", map[string]any{"error": "weight out of range"}),
			subResult("rs", "tg1/ins-b:8080", "create", "done", map[string]any{"observed": map[string]any{"rs_id": "rs-b"}}),
		},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, subTestParams(plan))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tg1/ins-a:8080")

	inst, getErr := f.instStore.GetByComponentID(context.Background(), subTestComponentID)
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
	assert.Contains(t, inst.StatusMessage, "weight out of range")
	assert.JSONEq(t, `{"name":"clb-v1"}`, string(inst.InputConfig), "失败时 InputConfig 不得更新")
	assert.True(t, inst.HasPendingChanges, "失败时草稿保持待部署")
	output := decodeJSONMap(t, inst.OutputValues)
	assert.Equal(t, "lb-1", output["load_balancer_id"], "本体检查点应持久化供重试恢复")
	assert.NotContains(t, output, plugin.OutputKeySubResults)

	failed := f.row(t, "rs", "tg1/ins-a:8080")
	require.NotNil(t, failed)
	assert.Equal(t, storemodel.SubResourceStatusFailed, failed.Status)
	assert.Equal(t, "weight out of range", failed.StatusMessage)
	assert.Equal(t, float64(10), decodeJSONMap(t, failed.Spec)["weight"], "失败项保留原 spec")
	assert.Equal(t, "rs-a", decodeJSONMap(t, failed.Observed)["rs_id"])

	created := f.row(t, "rs", "tg1/ins-b:8080")
	require.NotNil(t, created)
	assert.Equal(t, storemodel.SubResourceStatusRunning, created.Status)
	assert.Equal(t, tg.ID, created.ParentSubID)

	assert.Nil(t, f.row(t, "rs", "tg1/ins-c:8080"), "删除成功应移除记录")
}

func TestComponentInstanceAction_SubResources_MissingResultCountsAsFailure(t *testing.T) {
	f := newSubResourceFixture(t)
	plan := []map[string]any{
		subOp("create", "account", "app_a", "", "", map[string]any{"name": "app_a"}),
		subOp("create", "account", "app_b", "", "", map[string]any{"name": "app_b"}),
	}
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{subResult("account", "app_a", "create", "done", nil)},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, subTestParams(plan))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "app_b")

	assert.NotNil(t, f.row(t, "account", "app_a"))
	missing := f.row(t, "account", "app_b")
	require.NotNil(t, missing)
	assert.Equal(t, storemodel.SubResourceStatusFailed, missing.Status)
	assert.Nil(t, missing.Spec, "首次创建未成功不得写入比对基准")
}

func TestComponentInstanceAction_SubResources_PendingRecordedAndParentNotSuccessful(t *testing.T) {
	f := newSubResourceFixture(t)
	plan := []map[string]any{
		subOp("create", "account", "app_a", "", "", map[string]any{"name": "app_a"}),
	}
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_a", "create", "pending", map[string]any{"ticket": "T-100"}),
		},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, subTestParams(plan))
	require.Error(t, err)

	row := f.row(t, "account", "app_a")
	require.NotNil(t, row)
	assert.Equal(t, storemodel.SubResourceStatusCreating, row.Status)
	assert.Nil(t, row.Spec)
	pending := decodeJSONMap(t, row.Pending)
	assert.Equal(t, "create", pending["op"])
	assert.Equal(t, "T-100", pending["ticket"])
	assert.Equal(t, "app_a", pending["spec"].(map[string]any)["name"])
	assert.NotEmpty(t, pending["started_at"])
}

func TestComponentInstanceAction_SubResources_PendingOnExistingKeepsSpecAndTicketStart(t *testing.T) {
	f := newSubResourceFixture(t)
	f.seed(t, &storemodel.ComponentSubResource{
		SubType: "account", SlotKey: "app_a", PolicyKey: "account/app_a",
		Spec:    storemodel.JSON(`{"grants":["select"]}`),
		Pending: storemodel.JSON(`{"op":"update","ticket":"T-1","started_at":"2026-10-01T00:00:00Z"}`),
		Status:  storemodel.SubResourceStatusUpdating,
	})
	f.seed(t, &storemodel.ComponentSubResource{
		SubType: "account", SlotKey: "app_b", PolicyKey: "account/app_b",
		Spec: storemodel.JSON(`{"grants":["select"]}`), Status: storemodel.SubResourceStatusRunning,
	})
	plan := []map[string]any{
		subOp("delete", "account", "app_b", "", "", nil),
		subOp("update", "account", "app_a", "", "", map[string]any{"grants": []any{"select", "insert"}}),
	}
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{
			subResult("account", "app_b", "delete", "pending", map[string]any{"ticket": "T-2"}),
			subResult("account", "app_a", "update", "pending", map[string]any{"ticket": "T-1"}),
		},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.Error(t, f.action.Run(ctx, subTestParams(plan)))

	updating := f.row(t, "account", "app_a")
	assert.Equal(t, storemodel.SubResourceStatusUpdating, updating.Status)
	assert.Equal(t, []any{"select"}, decodeJSONMap(t, updating.Spec)["grants"], "工单未完成前保留上次成功 spec")
	assert.Equal(t, "2026-10-01T00:00:00Z", decodeJSONMap(t, updating.Pending)["started_at"], "同一工单保留首次提单时间")

	deleting := f.row(t, "account", "app_b")
	require.NotNil(t, deleting, "删除工单未完成前保留记录")
	assert.Equal(t, storemodel.SubResourceStatusDeleting, deleting.Status)
	assert.Equal(t, "T-2", decodeJSONMap(t, deleting.Pending)["ticket"])
}

func TestComponentInstanceAction_SubResources_UnknownResultIgnored(t *testing.T) {
	f := newSubResourceFixture(t)
	f.respondWith(t, map[string]any{
		plugin.OutputKeySubResults: []any{subResult("account", "stray", "create", "done", nil)},
	})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := subTestParams(nil)

	require.NoError(t, f.action.Run(ctx, params))
	assert.Nil(t, f.row(t, "account", "stray"), "计划外结果不落库")
}

func TestComponentInstanceAction_SubResources_InvalidResultsFailParent(t *testing.T) {
	f := newSubResourceFixture(t)
	f.respondWith(t, map[string]any{plugin.OutputKeySubResults: "oops"})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, subTestParams(nil))
	require.Error(t, err)

	inst, getErr := f.instStore.GetByComponentID(context.Background(), subTestComponentID)
	require.NoError(t, getErr)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

// 向后兼容：未携带 _platform 与 _sub_results 的存量组件行为不变，不触碰子资源表。
func TestComponentInstanceAction_SubResources_LegacyComponentUnaffected(t *testing.T) {
	f := newSubResourceFixture(t)
	f.respondWith(t, map[string]any{"load_balancer_id": "lb-1"})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	params := subTestParams(nil)

	require.NoError(t, f.action.Run(ctx, params))
	require.NoError(t, f.action.RunAfter(ctx, params))

	inst, err := f.instStore.GetByComponentID(context.Background(), subTestComponentID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"clb-v2"}`, string(inst.InputConfig))
	rows, err := f.subStore.ListByParent(context.Background(), subTestComponentID)
	require.NoError(t, err)
	assert.Empty(t, rows)
}

// reverseCipher 是可逆的测试加密：密文为明文倒序。
type reverseCipher struct{}

func (reverseCipher) Encrypt(plaintext string) (string, string, error) {
	return reverseString(plaintext), "k1", nil
}

func (reverseCipher) Decrypt(ciphertext, _ string) (string, error) {
	return reverseString(ciphertext), nil
}

func reverseString(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func sealedAccountConfig(t *testing.T) (map[string]any, string) {
	t.Helper()
	sealed, err := subresource.Seal(reverseCipher{}, "Secr3t_Pwd")
	require.NoError(t, err)
	platformCtx, err := toMap(&plugin.PlatformContext{
		BaseOp: plugin.BaseOpNone,
		SubPlan: []plugin.SubOp{{
			Op: plugin.SubOpCreate, SubType: "account", SlotKey: "account/app_user",
			Spec: map[string]any{"name": "app_user", "password": sealed},
		}},
	})
	require.NoError(t, err)
	return map[string]any{"cluster_name": "c1", plugin.ConfigKeyPlatform: platformCtx}, sealed
}

func TestComponentInstanceAction_PluginRequestConfig_ShouldRevealCopyOnly(t *testing.T) {
	// 测试场景：发给插件的配置中密码为明文，p.Config（写回子资源表与任务快照的来源）仍为密文
	a := (&ComponentInstanceAction{}).WithSecretCipher(reverseCipher{})
	config, sealed := sealedAccountConfig(t)

	reqConfig, err := a.pluginRequestConfig(config)

	require.NoError(t, err)
	reqPlatform, err := plugin.PlatformContextFromConfig(reqConfig.AsMap())
	require.NoError(t, err)
	assert.Equal(t, "Secr3t_Pwd", reqPlatform.SubPlan[0].Spec["password"])
	assert.Equal(t, "c1", reqConfig.AsMap()["cluster_name"])

	origPlatform, err := plugin.PlatformContextFromConfig(config)
	require.NoError(t, err)
	assert.Equal(t, sealed, origPlatform.SubPlan[0].Spec["password"])
}

func TestComponentInstanceAction_PluginRequestConfig_MissingCipher_ShouldReturnError(t *testing.T) {
	// 测试场景：SubPlan 携带密文但未注入解密服务，执行失败并提示检查 encrypt 配置
	a := &ComponentInstanceAction{}
	config, _ := sealedAccountConfig(t)

	_, err := a.pluginRequestConfig(config)

	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "encrypt"))
}
