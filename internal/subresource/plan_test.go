package subresource_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type memStore struct {
	rows []*model.ComponentSubResource
}

func (m *memStore) ListByParent(_ context.Context, _ string) ([]*model.ComponentSubResource, error) {
	return m.rows, nil
}

func mustJSON(t *testing.T, v any) model.JSON {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return data
}

func decls(t *testing.T) *subresource.Declarations {
	t.Helper()
	d, err := subresource.FromTemplate(testplugin.Template(), model.InstanceTypeManaged)
	require.NoError(t, err)
	return d
}

func baseConfig(policies map[string]any) map[string]any {
	return map[string]any{"region": "ap-guangzhou", "bandwidth": float64(100), "policies": policies}
}

func TestValidateDraft_UniqueByConflict(t *testing.T) {
	// AC-001：两条 HTTP:80 监听器在保存草稿时被拒绝
	desired := baseConfig(map[string]any{"listeners": []any{
		map[string]any{"protocol": "HTTP", "port": float64(80)},
		map[string]any{"protocol": "HTTP", "port": float64(80)},
	}})
	err := subresource.ValidateDraft(decls(t), desired, nil)
	var verr *subresource.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "policies.listeners[1]", verr.Path)
	assert.Contains(t, verr.Reason, "唯一键")
}

func TestValidateDraft_ImmutableField(t *testing.T) {
	// AC-002：immutable 字段修改被拒绝
	applied := baseConfig(nil)
	desired := baseConfig(nil)
	desired["region"] = "ap-shanghai"
	err := subresource.ValidateDraft(decls(t), desired, applied)
	var verr *subresource.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "inputConfig.region", verr.Path)
	assert.Contains(t, verr.Reason, "创建后不可修改")

	// 首次创建（无生效配置）时不受限制
	require.NoError(t, subresource.ValidateDraft(decls(t), desired, nil))
}

func TestValidateDraft_ForbiddenRefs(t *testing.T) {
	desired := baseConfig(map[string]any{"listeners": []any{
		map[string]any{"protocol": "{{ .app.protocol }}", "port": float64(80)},
	}})
	err := subresource.ValidateDraft(decls(t), desired, nil)
	var verr *subresource.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "policies.listeners[0].protocol", verr.Path)

	desired = baseConfig(nil)
	desired["region"] = "{{ .net.region }}"
	err = subresource.ValidateDraft(decls(t), desired, nil)
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "inputConfig.region", verr.Path)
}

func TestValidateDraft_UndeclaredPolicy(t *testing.T) {
	err := subresource.ValidateDraft(decls(t), baseConfig(map[string]any{"accounts": []any{}}), nil)
	var verr *subresource.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "policies.accounts", verr.Path)

	// 存量模板未声明策略时同样拒绝写入 policies
	err = subresource.ValidateDraft(&subresource.Declarations{}, baseConfig(map[string]any{"x": []any{}}), nil)
	require.ErrorAs(t, err, &verr)
}

func rule(backends ...string) map[string]any {
	list := make([]any, 0, len(backends))
	for _, b := range backends {
		list = append(list, map[string]any{"cloud_inst_id": b})
	}
	return map[string]any{"listener": "HTTP-80", "backends": list, "backend_port": float64(8080)}
}

func existingRow(t *testing.T, subType, slot, policyKey string, spec map[string]any) *model.ComponentSubResource {
	return &model.ComponentSubResource{
		ParentComponentID: "cmp-1", SubType: subType, SlotKey: slot, PolicyKey: policyKey,
		Spec: mustJSON(t, spec), Status: model.SubResourceStatusRunning,
	}
}

func TestPlanner_DiffBackends(t *testing.T) {
	// AC-003：已有 ins-a / ins-b，展开出 ins-b / ins-c → 删除 ins-a、跳过 ins-b、创建 ins-c，BaseOp=none
	policies := map[string]any{
		"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}},
		"rules":     []any{rule("ins-b", "ins-c")},
	}
	cfg := baseConfig(policies)
	inst := &model.ComponentInstance{
		ComponentID: "cmp-1", ComponentType: testplugin.ComponentType, InstanceType: model.InstanceTypeManaged,
		InputConfig: mustJSON(t, cfg), DesiredConfig: mustJSON(t, cfg), HasPendingChanges: true,
	}
	rsSpec := func(id string) map[string]any {
		return map[string]any{"cloud_inst_id": id, "port": float64(8080), "weight": nil}
	}
	store := &memStore{rows: []*model.ComponentSubResource{
		existingRow(t, "listener", "HTTP-80", "HTTP-80", map[string]any{"protocol": "HTTP", "port": float64(80)}),
		existingRow(t, "target_group", "HTTP-80/default", "HTTP-80/default", map[string]any{"listener": "HTTP-80"}),
		existingRow(t, "rs", "HTTP-80/default/ins-a:8080", "HTTP-80/default", rsSpec("ins-a")),
		existingRow(t, "rs", "HTTP-80/default/ins-b:8080", "HTTP-80/default", rsSpec("ins-b")),
	}}
	planner := &subresource.Planner{Expander: subresource.LocalExpander{Impl: &testplugin.Plugin{}}, Store: store}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpUpdate,
	})
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpNone, result.BaseOp)
	require.Len(t, result.SubPlan, 2)
	assert.Equal(t, plugin.SubOpDelete, result.SubPlan[0].Op)
	assert.Equal(t, "HTTP-80/default/ins-a:8080", result.SubPlan[0].SlotKey)
	assert.Equal(t, plugin.SubOpCreate, result.SubPlan[1].Op)
	assert.Equal(t, "HTTP-80/default/ins-c:8080", result.SubPlan[1].SlotKey)
	assert.Equal(t, "target_group", result.SubPlan[1].ParentType)
}

func TestPlanner_OrderAndClear(t *testing.T) {
	cfg := baseConfig(map[string]any{
		"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}},
		"rules":     []any{rule("ins-a")},
	})
	inst := &model.ComponentInstance{
		ComponentID: "cmp-1", ComponentType: testplugin.ComponentType,
		DesiredConfig: mustJSON(t, cfg), HasPendingChanges: true,
	}
	planner := &subresource.Planner{Expander: subresource.LocalExpander{Impl: &testplugin.Plugin{}}, Store: &memStore{}}
	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate,
	})
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpCreate, result.BaseOp)
	var order []string
	for _, op := range result.SubPlan {
		order = append(order, op.Op+":"+op.SubType)
	}
	// 新建自上而下
	assert.Equal(t, []string{"create:listener", "create:target_group", "create:rs"}, order)

	// 清空全部策略 → 自下而上删除
	rows := []*model.ComponentSubResource{
		existingRow(t, "listener", "HTTP-80", "HTTP-80", map[string]any{}),
		existingRow(t, "rs", "HTTP-80/default/ins-a:8080", "HTTP-80/default", map[string]any{}),
		existingRow(t, "target_group", "HTTP-80/default", "HTTP-80/default", map[string]any{}),
	}
	cleared := baseConfig(nil)
	inst.InputConfig = mustJSON(t, cfg)
	inst.DesiredConfig = mustJSON(t, cleared)
	planner.Store = &memStore{rows: rows}
	result, err = planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpUpdate,
	})
	require.NoError(t, err)
	order = nil
	for _, op := range result.SubPlan {
		order = append(order, op.Op+":"+op.SubType)
	}
	assert.Equal(t, []string{"delete:rs", "delete:target_group", "delete:listener"}, order)
}

func TestPlanSubResources_RecreateAndUpdate(t *testing.T) {
	d := decls(t)
	rows := []*model.ComponentSubResource{
		existingRow(t, "listener", "L", "L", map[string]any{"protocol": "HTTP", "port": float64(80)}),
		existingRow(t, "rs", "R", "P", map[string]any{"weight": float64(10)}),
	}
	ops, err := subresource.PlanSubResources(d, []plugin.DesiredSub{
		{SubType: "listener", SlotKey: "L", PolicyKey: "L", Spec: map[string]any{"protocol": "HTTPS", "port": float64(80)}},
		{SubType: "rs", SlotKey: "R", PolicyKey: "P", Spec: map[string]any{"weight": float64(20)}},
	}, rows)
	require.NoError(t, err)
	require.Len(t, ops, 2)
	assert.Equal(t, plugin.SubOpRecreate, ops[0].Op)
	assert.Equal(t, map[string]any{"protocol": "HTTP", "port": float64(80)}, ops[0].Applied)
	assert.Equal(t, plugin.SubOpUpdate, ops[1].Op)
}

type dupExpander struct{}

func (dupExpander) Expand(context.Context, plugin.ExpandTarget, *plugin.ExpandRequest) (*plugin.ExpandResult, error) {
	return &plugin.ExpandResult{Resources: []plugin.DesiredSub{
		{SubType: "listener", SlotKey: "HTTP-80", PolicyKey: "HTTP-80"},
		{SubType: "listener", SlotKey: "HTTP-80", PolicyKey: "HTTP-80"},
	}}, nil
}

func TestPlanner_DuplicateExpansionRejected(t *testing.T) {
	// AC-004：插件返回重复 (sub_type, slot_key) → 计划生成失败并给出冲突项
	cfg := baseConfig(map[string]any{"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}}})
	inst := &model.ComponentInstance{ComponentID: "cmp-1", DesiredConfig: mustJSON(t, cfg)}
	planner := &subresource.Planner{Expander: dupExpander{}, Store: &memStore{}}
	_, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate,
	})
	var eerr *subresource.ExpansionError
	require.True(t, errors.As(err, &eerr))
	assert.Equal(t, []string{"listener/HTTP-80"}, eerr.Conflicts)
}

func TestValidateExpansion_Rules(t *testing.T) {
	cfg := baseConfig(map[string]any{"listeners": []any{map[string]any{"protocol": "HTTP", "port": float64(80)}}})
	inst := &model.ComponentInstance{ComponentID: "cmp-1", DesiredConfig: mustJSON(t, cfg)}
	cases := map[string][]plugin.DesiredSub{
		"未知 policy_key": {{SubType: "listener", SlotKey: "x", PolicyKey: "nope"}},
		"未声明类型":         {{SubType: "unknown", SlotKey: "x", PolicyKey: "HTTP-80"}},
		"契约外类型":         {{SubType: "target_group", SlotKey: "x", PolicyKey: "HTTP-80", ParentType: "listener", ParentKey: "x"}},
		"缺少上级":          {{SubType: "rs", SlotKey: "x", PolicyKey: "HTTP-80"}},
	}
	for name, subs := range cases {
		t.Run(name, func(t *testing.T) {
			planner := &subresource.Planner{Expander: fixedExpander(subs), Store: &memStore{}}
			_, err := planner.Plan(context.Background(), subresource.Input{
				Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate,
			})
			var eerr *subresource.ExpansionError
			require.ErrorAs(t, err, &eerr)
		})
	}
}

type fixedExpander []plugin.DesiredSub

func (f fixedExpander) Expand(context.Context, plugin.ExpandTarget, *plugin.ExpandRequest) (*plugin.ExpandResult, error) {
	return &plugin.ExpandResult{Resources: f}, nil
}

func TestComputeBaseOp(t *testing.T) {
	d := decls(t)
	applied := map[string]any{"region": "gz", "bandwidth": float64(100), "vip": "1.1.1.1"}
	op, changed, err := subresource.ComputeBaseOp(d.SpecSchema, applied,
		map[string]any{"region": "gz", "bandwidth": float64(200), "vip": "2.2.2.2"}, plugin.BaseOpUpdate)
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpUpdate, op)
	assert.Equal(t, []string{"bandwidth"}, changed)

	op, _, err = subresource.ComputeBaseOp(d.SpecSchema, applied, applied, plugin.BaseOpUpdate)
	require.NoError(t, err)
	assert.Equal(t, plugin.BaseOpNone, op)

	_, _, err = subresource.ComputeBaseOp(d.SpecSchema, applied,
		map[string]any{"region": "sh", "bandwidth": float64(100)}, plugin.BaseOpUpdate)
	require.Error(t, err)
}

func TestPlanner_NotApplicableForLegacyTemplate(t *testing.T) {
	planner := &subresource.Planner{}
	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: &model.ComponentInstance{}, Template: &model.ComponentTemplate{}, Action: plugin.BaseOpCreate,
	})
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestPolicyKey(t *testing.T) {
	d := decls(t)
	assert.Equal(t, "HTTP-80", subresource.PolicyKey(d.Contract("listeners"),
		map[string]any{"protocol": "HTTP", "port": float64(80)}))
	assert.Equal(t, "TCP-9000/default", subresource.PolicyKey(d.Contract("rules"),
		map[string]any{"listener": "TCP-9000"}))
}
