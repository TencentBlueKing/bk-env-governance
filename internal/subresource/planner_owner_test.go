package subresource_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// recordingExpander 返回固定的期望子资源并记录收到的展开请求。
type recordingExpander struct {
	subs []plugin.DesiredSub
	got  *plugin.ExpandRequest
}

func (r *recordingExpander) Expand(
	_ context.Context,
	_ plugin.ExpandTarget,
	req *plugin.ExpandRequest,
) (*plugin.ExpandResult, error) {
	r.got = req
	return &plugin.ExpandResult{Resources: r.subs}, nil
}

type hostStore struct {
	rows  []*model.ComponentSubResource
	asked string
}

func (h *hostStore) ListByParent(_ context.Context, parentComponentID string) ([]*model.ComponentSubResource, error) {
	h.asked = parentComponentID
	return h.rows, nil
}

func intPtr(v int) *int { return &v }

func hostRow(
	t *testing.T,
	id, owner, subType, slot, policyKey string,
	spec map[string]any,
) *model.ComponentSubResource {
	return &model.ComponentSubResource{
		ID: id, ParentComponentID: "cmp-clb", OwnerComponentID: owner,
		SubType: subType, SlotKey: slot, PolicyKey: policyKey,
		Spec: mustJSON(t, spec), Status: model.SubResourceStatusRunning,
	}
}

func instanceWith(t *testing.T, id string, policies map[string]any) *model.ComponentInstance {
	cfg := baseConfig(policies)
	return &model.ComponentInstance{
		ComponentID: id, ComponentType: testplugin.ComponentType, InstanceType: model.InstanceTypeManaged,
		InputConfig: mustJSON(t, cfg), DesiredConfig: mustJSON(t, cfg), HasPendingChanges: true,
	}
}

var listenerSpec80 = map[string]any{"protocol": "HTTP", "port": float64(80)}

func TestPlanner_OnlyOwnRowsAreDiffBase(t *testing.T) {
	inst := instanceWith(t, "cmp-clb", map[string]any{"listeners": []any{listenerSpec80}})
	store := &hostStore{rows: []*model.ComponentSubResource{
		hostRow(t, "s1", "cmp-clb", "listener", "cmp-clb/HTTP-80", "HTTP-80", listenerSpec80),
		hostRow(t, "s2", "cmp-env-a", "listener", "cmp-env-a/dirsvr", "listener/dirsvr", map[string]any{"protocol": "TCP"}),
	}}
	exp := &recordingExpander{subs: []plugin.DesiredSub{
		{SubType: "listener", SlotKey: "cmp-clb/HTTP-80", PolicyKey: "HTTP-80", Spec: listenerSpec80},
	}}
	planner := &subresource.Planner{Expander: exp, Store: store}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpUpdate,
	})
	require.NoError(t, err)
	assert.Empty(t, result.SubPlan, "其他归属组件的子资源不参与删除比对")
	assert.Equal(t, "cmp-clb", store.asked)
	require.NotNil(t, exp.got)
	assert.Equal(t, "cmp-clb", exp.got.OwnerComponentID)
	assert.Empty(t, exp.got.InheritedResources, "物理宿主为自身时不注入继承资源")
}

func TestPlanner_DeleteOnlyRemovesOwnRows(t *testing.T) {
	inst := instanceWith(t, "cmp-env-a", nil)
	rows := []*model.ComponentSubResource{
		hostRow(t, "s1", "cmp-clb", "listener", "cmp-clb/HTTP-80", "HTTP-80", listenerSpec80),
		hostRow(t, "s2", "cmp-env-a", "listener", "cmp-env-a/dirsvr", "listener/dirsvr", map[string]any{"protocol": "TCP"}),
	}
	rows[1].AllocValue = intPtr(10001)
	planner := &subresource.Planner{Expander: &recordingExpander{}, Store: &hostStore{rows: rows}}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpDelete, HostComponentID: "cmp-clb",
	})
	require.NoError(t, err)
	require.Len(t, result.SubPlan, 1)
	assert.Equal(t, plugin.SubOpDelete, result.SubPlan[0].Op)
	assert.Equal(t, "cmp-env-a/dirsvr", result.SubPlan[0].SlotKey)
	assert.Equal(t, 10001, result.SubPlan[0].AllocValue)
}

func TestPlanner_InheritsRunningHostResources(t *testing.T) {
	inst := instanceWith(t, "cmp-env-a", map[string]any{"rules": []any{
		map[string]any{"listener": "HTTPS-443"},
	}})
	hostListener := hostRow(t, "s1", "cmp-clb", "listener", "cmp-clb/HTTPS-443", "listener/HTTPS-443",
		map[string]any{"protocol": "HTTPS", "port": float64(443)})
	hostListener.AllocValue = intPtr(443)
	hostListener.Observed = mustJSON(t, map[string]any{"listener_id": "lbl-443"})
	creating := hostRow(t, "s2", "cmp-clb", "listener", "cmp-clb/HTTP-80", "listener/HTTP-80", listenerSpec80)
	creating.Status = model.SubResourceStatusCreating
	otherEnv := hostRow(t, "s3", "cmp-env-b", "listener", "cmp-env-b/dirsvr", "listener/dirsvr",
		map[string]any{"protocol": "TCP"})
	store := &hostStore{rows: []*model.ComponentSubResource{hostListener, creating, otherEnv}}
	exp := &recordingExpander{subs: []plugin.DesiredSub{{
		SubType: "target_group", SlotKey: "cmp-clb/HTTPS-443/default", PolicyKey: "HTTPS-443/default",
		ParentType: "listener", ParentKey: "cmp-clb/HTTPS-443", Spec: map[string]any{},
	}}}
	planner := &subresource.Planner{Expander: exp, Store: store}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate, HostComponentID: "cmp-clb",
	})
	require.NoError(t, err)
	assert.Equal(t, "cmp-clb", store.asked, "按物理宿主查询整台 CLB 的子资源")
	assert.Equal(t, "cmp-env-a", exp.got.OwnerComponentID)
	require.Len(t, exp.got.InheritedResources, 1, "只继承物理宿主自有且已生效的子资源")
	inherited := exp.got.InheritedResources[0]
	assert.Equal(t, "cmp-clb/HTTPS-443", inherited.SlotKey)
	assert.Equal(t, 443, inherited.AllocValue)
	assert.Equal(t, "lbl-443", inherited.Observed["listener_id"])

	require.Len(t, result.SubPlan, 1)
	assert.Equal(t, plugin.SubOpCreate, result.SubPlan[0].Op)
	assert.Equal(t, "cmp-clb/HTTPS-443", result.SubPlan[0].ParentKey)
	assert.Equal(t, exp.got.InheritedResources, result.Context().References,
		"挂在公共监听器下的新建项把该监听器作为只读引用传给插件")
}

func TestPlanner_ReferencesUnchangedOwnAncestors(t *testing.T) {
	inst := instanceWith(t, "cmp-clb", map[string]any{
		"listeners": []any{listenerSpec80},
		"rules":     []any{map[string]any{"listener": "HTTP-80"}},
	})
	listener := hostRow(t, "sub-l", "cmp-clb", "listener", "cmp-clb/HTTP-80", "HTTP-80", listenerSpec80)
	listener.AllocValue = intPtr(80)
	tg := hostRow(t, "sub-tg", "cmp-clb", "target_group", "cmp-clb/HTTP-80/default", "HTTP-80/default", map[string]any{})
	tg.ParentSubID = "sub-l"
	oldRS := hostRow(t, "sub-rs", "cmp-clb", "rs", "cmp-clb/HTTP-80/default/ins-a:8080", "HTTP-80/default",
		map[string]any{"cloud_inst_id": "ins-a"})
	oldRS.ParentSubID = "sub-tg"
	exp := &recordingExpander{subs: []plugin.DesiredSub{
		{SubType: "listener", SlotKey: "cmp-clb/HTTP-80", PolicyKey: "HTTP-80", Spec: listenerSpec80},
		{SubType: "target_group", SlotKey: "cmp-clb/HTTP-80/default", PolicyKey: "HTTP-80/default",
			ParentType: "listener", ParentKey: "cmp-clb/HTTP-80", Spec: map[string]any{}},
	}}
	planner := &subresource.Planner{
		Expander: exp, Store: &hostStore{rows: []*model.ComponentSubResource{listener, tg, oldRS}},
	}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpUpdate,
	})
	require.NoError(t, err)
	require.Len(t, result.SubPlan, 1)
	assert.Equal(t, plugin.SubOpDelete, result.SubPlan[0].Op)
	var refs []string
	for _, r := range result.References {
		refs = append(refs, r.SubType+"/"+r.SlotKey)
	}
	assert.Equal(t, []string{"target_group/cmp-clb/HTTP-80/default", "listener/cmp-clb/HTTP-80"}, refs,
		"只删除后端时，插件需要定位其所属目标组与监听器")
	assert.Equal(t, 80, result.References[1].AllocValue)
}

func TestPlanner_CrossOwnerSlotConflict(t *testing.T) {
	inst := instanceWith(t, "cmp-env-b", map[string]any{"rules": []any{
		map[string]any{"listener": "HTTPS-443"},
	}})
	hostListener := hostRow(t, "s1", "cmp-clb", "listener", "cmp-clb/HTTPS-443", "listener/HTTPS-443",
		map[string]any{"protocol": "HTTPS", "port": float64(443)})
	taken := hostRow(t, "s2", "cmp-env-a", "target_group", "cmp-clb/HTTPS-443/default", "HTTPS-443/default",
		map[string]any{})
	exp := &recordingExpander{subs: []plugin.DesiredSub{{
		SubType: "target_group", SlotKey: "cmp-clb/HTTPS-443/default", PolicyKey: "HTTPS-443/default",
		ParentType: "listener", ParentKey: "cmp-clb/HTTPS-443", Spec: map[string]any{},
	}}}
	planner := &subresource.Planner{Expander: exp, Store: &hostStore{rows: []*model.ComponentSubResource{hostListener, taken}}}

	_, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate, HostComponentID: "cmp-clb",
	})
	var conflict *subresource.ConflictError
	require.True(t, errors.As(err, &conflict), "got %v", err)
	require.Len(t, conflict.Conflicts, 1)
	assert.Contains(t, conflict.Conflicts[0], "target_group/cmp-clb/HTTPS-443/default")
	assert.Contains(t, conflict.Conflicts[0], "cmp-env-a")
}

func TestPlanner_CrossOwnerFixedPortConflict(t *testing.T) {
	inst := instanceWith(t, "cmp-env-b", map[string]any{"listeners": []any{listenerSpec80}})
	taken := hostRow(t, "s1", "cmp-env-a", "listener", "cmp-env-a/web", "listener/web", listenerSpec80)
	taken.AllocValue, taken.AllocPool = intPtr(80), "port/tcp"
	listener := func(claim *plugin.Claim) []plugin.DesiredSub {
		return []plugin.DesiredSub{{
			SubType: "listener", SlotKey: "cmp-env-b/HTTP-80", PolicyKey: "HTTP-80", Spec: listenerSpec80, Claim: claim,
		}}
	}
	input := subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpCreate, HostComponentID: "cmp-clb",
	}
	store := &hostStore{rows: []*model.ComponentSubResource{taken}}

	planner := &subresource.Planner{
		Expander: &recordingExpander{subs: listener(&plugin.Claim{Pool: "port/tcp", Value: 80})},
		Store:    store,
	}
	_, err := planner.Plan(context.Background(), input)
	var conflict *subresource.ConflictError
	require.True(t, errors.As(err, &conflict), "got %v", err)
	assert.Contains(t, conflict.Conflicts[0], "port/tcp:80")
	assert.Contains(t, conflict.Conflicts[0], "cmp-env-a")

	// 不同分配池不冲突
	planner.Expander = &recordingExpander{subs: listener(&plugin.Claim{Pool: "port/udp", Value: 80})}
	_, err = planner.Plan(context.Background(), input)
	require.NoError(t, err)

	// 动态端口在执行前预占，规划阶段不判冲突
	planner.Expander = &recordingExpander{subs: listener(&plugin.Claim{Pool: "port/tcp", Min: 80, Max: 90})}
	result, err := planner.Plan(context.Background(), input)
	require.NoError(t, err)
	require.Len(t, result.SubPlan, 1)
	assert.Equal(t, &plugin.Claim{Pool: "port/tcp", Min: 80, Max: 90}, result.SubPlan[0].Claim)
	assert.Zero(t, result.SubPlan[0].AllocValue)
}

func TestPlanner_ReservedPortCarriedToOps(t *testing.T) {
	inst := instanceWith(t, "cmp-env-a", map[string]any{"listeners": []any{listenerSpec80}})
	reserved := hostRow(t, "s1", "cmp-env-a", "listener", "cmp-env-a/HTTP-80", "HTTP-80", nil)
	reserved.Spec, reserved.Status = nil, model.SubResourceStatusCreating
	reserved.AllocValue, reserved.AllocPool = intPtr(10003), "port/tcp"
	claim := &plugin.Claim{Pool: "port/tcp", Min: 10000, Max: 10010}
	exp := &recordingExpander{subs: []plugin.DesiredSub{{
		SubType: "listener", SlotKey: "cmp-env-a/HTTP-80", PolicyKey: "HTTP-80", Spec: listenerSpec80, Claim: claim,
	}}}
	planner := &subresource.Planner{Expander: exp, Store: &hostStore{rows: []*model.ComponentSubResource{reserved}}}

	result, err := planner.Plan(context.Background(), subresource.Input{
		Instance: inst, Template: testplugin.Template(), Action: plugin.BaseOpUpdate, HostComponentID: "cmp-clb",
	})
	require.NoError(t, err)
	require.Len(t, result.SubPlan, 1)
	assert.Equal(t, plugin.SubOpCreate, result.SubPlan[0].Op, "预占后尚未创建成功的记录继续按新建执行")
	assert.Equal(t, 10003, result.SubPlan[0].AllocValue, "重试沿用已预占的端口")
	assert.Equal(t, claim, result.SubPlan[0].Claim)
}

func TestPlanner_ReferencedHostResourceCannotBeDeleted(t *testing.T) {
	inst := instanceWith(t, "cmp-clb", nil)
	hostListener := hostRow(t, "sub-l", "cmp-clb", "listener", "cmp-clb/HTTPS-443", "listener/HTTPS-443",
		map[string]any{"protocol": "HTTPS", "port": float64(443)})
	envRule := hostRow(t, "sub-r", "cmp-env-a", "target_group", "cmp-clb/HTTPS-443/default", "HTTPS-443/default",
		map[string]any{})
	envRule.ParentSubID = "sub-l"
	planner := &subresource.Planner{
		Expander: &recordingExpander{},
		Store:    &hostStore{rows: []*model.ComponentSubResource{hostListener, envRule}},
	}

	for _, action := range []string{plugin.BaseOpUpdate, plugin.BaseOpDelete} {
		_, err := planner.Plan(context.Background(), subresource.Input{
			Instance: inst, Template: testplugin.Template(), Action: action,
		})
		var conflict *subresource.ConflictError
		require.True(t, errors.As(err, &conflict), "%s: got %v", action, err)
		assert.Contains(t, conflict.Conflicts[0], "listener/cmp-clb/HTTPS-443")
		assert.Contains(t, conflict.Conflicts[0], "cmp-env-a")
	}
}

func TestPolicyKey_Alternatives(t *testing.T) {
	d := decls(t)
	c := d.Contract("listeners")
	c.KeyFormat = "listener/{name}|listener/{protocol}-{port}"
	assert.Equal(t, "listener/dirsvr", subresource.PolicyKey(c, map[string]any{"name": "dirsvr", "protocol": "TCP"}))
	assert.Equal(t, "listener/HTTPS-443", subresource.PolicyKey(c,
		map[string]any{"protocol": "HTTPS", "port": float64(443)}))
	assert.Equal(t, "listener/HTTPS-443", subresource.PolicyKey(c,
		map[string]any{"name": "", "protocol": "HTTPS", "port": float64(443)}))
}
