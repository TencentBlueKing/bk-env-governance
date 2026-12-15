package clb

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func TestExecute_Layer7CreateFromScratch_ThenRSConvergeAfterTask(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	plan := createPlan(t, http80, apiRule)

	results := run(p, plan)
	assert.Equal(t, map[string]string{
		"listener:" + lisSlot80:             "done",
		"rule:" + apiRuleSlot:               "done",
		"target_group:" + apiRuleSlot:       "done",
		"rs:" + apiRuleSlot + "/ins-a:8080": "pending",
		"rs:" + apiRuleSlot + "/ins-b:8080": "pending",
	}, states(results))
	// 监听器连同第一条规则与空目标组一并创建，规则不重复创建；两台后端合并为一个异步任务
	assert.Equal(t, []string{"create_tg", "create_listener:" + lisName80, "add_rs"}, f.calls)
	assert.Equal(t, map[string]any{"port": 80}, results[0].Outputs, "监听器输出实际端口")
	assert.NotEmpty(t, results[3].Ticket)
	assert.Equal(t, results[3].Ticket, results[4].Ticket)

	pendingPlan := nextRound(plan, results)
	results = run(p, pendingPlan)
	assert.Equal(t, []string{"pending", "pending"}, []string{results[0].State, results[1].State}, "任务执行中保持 pending")

	f.finishTasks(hcm.TaskManagementSuccess)
	results = run(p, pendingPlan)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	assert.Equal(t, []string{"create_tg", "create_listener:" + lisName80, "add_rs"}, f.calls, "收敛后不再重复提交")
	assert.Equal(t, []string{"ip-ins-a", "ip-ins-b"}, f.rsIPs, "添加 RS 时带上实例内网 IP")
}

func TestExecute_DynamicListenerUsesAllocatedPort(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		OwnerComponentID: "cmp-env-a",
		BaseSpec:         map[string]any{"default_port_range": map[string]any{"min": float64(10000), "max": float64(50000)}},
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", nil),
			rulePolicy("dirsvr/", map[string]any{"listener": "dirsvr"}),
		},
	})
	require.NoError(t, err)
	plan := []pkgplugin.SubOp{createOp(t, subs[0]), createOp(t, subs[1])}
	plan[0].AllocValue = 10007

	results := run(p, plan)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	require.Len(t, f.listeners, 1)
	assert.Equal(t, 10007, f.listeners[0].Port, "按平台预占的端口创建监听器")
	assert.Equal(t, "bkenv-cmp-env-a-dirsvr", f.listeners[0].Name)
	assert.Equal(t, map[string]any{"port": 10007}, results[0].Outputs)
	assert.Equal(t, f.listeners[0].ID, results[0].Observed["listener_id"])
}

func TestExecute_BackendNotInBiz_FailsRSWithoutSubmitting(t *testing.T) {
	f := newFakeHCM()
	f.noCVM = "ins-b"
	results := run(newPolicyPlugin(f), createPlan(t, http80, apiRule))

	for _, r := range results[3:] {
		assert.Equal(t, "failed", r.State, r.SlotKey)
		assert.Contains(t, r.Error, "ins-b")
	}
	assert.NotContains(t, f.calls, "add_rs")
}

func TestExecute_EniBackendsAddedByIP(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	plan := createPlan(t, tcp9000, rulePolicy("TCP-9000/", map[string]any{
		"listener": "TCP-9000", "backend_type": "IP", "backends": "10.0.0.8,10.0.0.9", "backend_port": float64(8201),
	}))

	results := run(p, plan)
	assert.Equal(t, "pending", results[2].State)
	assert.Zero(t, f.cvmQueries, "ENI 后端按 IP 挂载，不查询云服务器")

	f.finishTasks(hcm.TaskManagementSuccess)
	assert.Equal(t, []string{"ENI", "ENI"}, f.rsTypes)
	assert.Equal(t, []string{"10.0.0.8", "10.0.0.9"}, f.rsIPs)
	results = run(p, nextRound(plan, results))
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State},
		"按 IP 与端口识别已挂载的 ENI 后端")
}

// bk-hcm 异步任务部分成功（deliver_partial）后重试：已挂载的 ENI 后端识别为 done，
// 只重新提交缺失的后端，避免整批被 bk-hcm 以 "has exist" 拒绝。
func TestExecute_EniBackendRetryAfterPartialDelivery_OnlySubmitsMissing(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	plan := createPlan(t, tcp9000, rulePolicy("TCP-9000/", map[string]any{
		"listener": "TCP-9000", "backend_type": "IP", "backends": "10.0.0.8,10.0.0.9", "backend_port": float64(8201),
	}))
	results := run(p, plan)
	f.finishTasks(hcm.TaskManagementSuccess)

	// 模拟第二台后端在云上未挂上：从目标组中移除
	for _, tg := range f.tgs {
		tg.TargetList = slices.DeleteFunc(tg.TargetList, func(t hcm.TargetGroupTarget) bool { return t.IP == "10.0.0.9" })
	}
	f.rsIPs, f.calls = nil, nil

	retry := make([]pkgplugin.SubOp, 0, 2)
	for i, r := range results {
		if r.SubType == subRS {
			retry = append(retry, plan[i])
		}
	}
	results = run(p, retry)
	assert.Equal(t, map[string]string{
		"rs:" + retry[0].SlotKey: "done",
		"rs:" + retry[1].SlotKey: "pending",
	}, states(results), "已挂载的后端直接收敛，缺失的后端重新提交")
	assert.Equal(t, []string{"add_rs"}, f.calls)

	f.finishTasks(hcm.TaskManagementSuccess)
	assert.Equal(t, []string{"10.0.0.9"}, f.rsIPs, "只提交缺失的后端")
	results = run(p, nextRound(retry, results))
	assert.Equal(t, "done", results[0].State)
}

func TestExecute_SecondLayer7RuleOnExistingListener(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.calls = nil

	webRule := rulePolicy("HTTP-80/a.com/web", map[string]any{
		"listener": "HTTP-80", "domain": "a.com", "path": "/web", "scheduler": "IP_HASH",
	})
	subs, err := expand(t, http80, webRule)
	require.NoError(t, err)
	plan := []pkgplugin.SubOp{createOp(t, subs[1]), createOp(t, subs[2])}

	results := run(p, plan, ref80)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	assert.Equal(t, []string{"create_tg", "create_rule:a.com/web"}, f.calls)
}

func TestExecute_RuleOnInheritedListenerLocatesByObservedID(t *testing.T) {
	f := newFakeHCM()
	f.listeners = []hcm.ListenerInfo{{ID: "lbl-shared", Name: "bkenv-cmp-shared-HTTPS-443", Protocol: "HTTPS", Port: 443}}
	inherited := pkgplugin.InheritedSub{
		SubType: subListener, SlotKey: "cmp-shared/HTTPS-443", AllocValue: 443,
		Spec: map[string]any{"protocol": "HTTPS", "port": float64(443)}, Observed: map[string]any{"listener_id": "lbl-shared"},
	}
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		OwnerComponentID:   "cmp-env-a",
		InheritedResources: []pkgplugin.InheritedSub{inherited},
		Policies: []pkgplugin.ResolvedPolicy{rulePolicy("HTTPS-443/a.example.com/", map[string]any{
			"listener": "HTTPS-443", "domain": "a.example.com", "path": "/",
		})},
	})
	require.NoError(t, err)
	plan := []pkgplugin.SubOp{createOp(t, subs[0]), createOp(t, subs[1])}

	results := run(newPolicyPlugin(f), plan, inherited)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	assert.Equal(t, []string{"create_tg", "create_rule:a.example.com/"}, f.calls)
	assert.Len(t, f.rules["lbl-shared"], 1)
}

func TestExecute_Layer4CreateUsesRuleSchedulerAndBindsTargetGroupToListener(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	plan := createPlan(t, tcp9000, rulePolicy("TCP-9000/", map[string]any{
		"listener": "TCP-9000", "scheduler": "LEAST_CONN", "backends": "ins-a", "backend_port": float64(9000),
		"health_check": map[string]any{"health_switch": float64(1)},
	}))

	results := run(p, plan)
	assert.Equal(t, "done", results[1].State)
	require.Len(t, f.listeners, 1)
	assert.Equal(t, "LEAST_CONN", f.listeners[0].Scheduler)
	assert.NotEmpty(t, f.listeners[0].TargetGroupID)
	assert.NotContains(t, f.calls, "health_check:"+f.listeners[0].TargetGroupID, "新建目标组创建时已带健康检查")
}

func TestExecute_ListenerWithoutRuleFails(t *testing.T) {
	f := newFakeHCM()
	plan := []pkgplugin.SubOp{{
		Op: pkgplugin.SubOpCreate, SubType: subListener, SlotKey: lisSlot80, AllocValue: 80,
		Spec: listenerApplied("HTTP", 80),
	}}
	results := run(newPolicyPlugin(f), plan)
	assert.Equal(t, "failed", results[0].State)
	assert.Contains(t, results[0].Error, "至少配置一条规则")
}

func TestExecute_ListenerCreateFailure_DiscardsTargetGroupAndFailsChildren(t *testing.T) {
	f := newFakeHCM()
	f.failNext = "create_listener:" + lisName80
	results := run(newPolicyPlugin(f), createPlan(t, http80, apiRule))

	assert.Equal(t, "failed", results[0].State)
	for _, r := range results[1:] {
		assert.Equal(t, "failed", r.State, r.SlotKey)
		assert.Contains(t, r.Error, "上级子资源")
	}
	assert.Empty(t, f.tgs, "监听器创建失败时清理已建的空目标组")
}

func TestExecute_BackendChange_DeleteFirstThenCreateThenWeight(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.finishTasks(hcm.TaskManagementSuccess)
	f.calls = nil

	tgSlot := apiRuleSlot
	rs := func(inst string, weight int) map[string]any {
		return map[string]any{"cloud_inst_id": inst, "port": float64(8080), "weight": float64(weight)}
	}
	plan := []pkgplugin.SubOp{
		deleteOp(subRS, tgSlot+"/ins-a:8080", rs("ins-a", 10)),
		{Op: pkgplugin.SubOpCreate, SubType: subRS, SlotKey: tgSlot + "/ins-c:8080", ParentKey: tgSlot, Spec: rs("ins-c", 10)},
		{Op: pkgplugin.SubOpUpdate, SubType: subRS, SlotKey: tgSlot + "/ins-b:8080", ParentKey: tgSlot,
			Spec: rs("ins-b", 30), Applied: rs("ins-b", 10)},
	}

	results := run(p, plan, ref80)
	assert.Equal(t, []string{"pending", "pending", "pending"}, []string{results[0].State, results[1].State, results[2].State})
	assert.NotEmpty(t, results[0].Ticket)
	assert.Empty(t, results[1].Ticket, "同一 CLB 每轮只提交一个异步任务")
	assert.Equal(t, []string{"delete_rs"}, f.calls)

	round := plan
	for _, want := range []string{"add_rs", "weight_rs:30", ""} {
		round = nextRound(round, results)
		f.finishTasks(hcm.TaskManagementSuccess)
		results = run(p, round, ref80)
		if want != "" {
			assert.Equal(t, want, f.calls[len(f.calls)-1])
		}
	}
	assert.Equal(t, map[string]string{"rs:" + tgSlot + "/ins-b:8080": "done"}, states(results))
	assert.Equal(t, []string{"delete_rs", "add_rs", "weight_rs:30"}, f.calls)
	assert.Equal(t, []string{"ins-b:30", "ins-c:10"}, targetsOf(f))
}

func TestExecute_FailedTaskFailsItsOps(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	plan := createPlan(t, http80, apiRule)
	results := run(p, plan)
	f.finishTasks(hcm.TaskManagementFailed)

	results = run(p, nextRound(plan, results))
	assert.Equal(t, []string{"failed", "failed"}, []string{results[0].State, results[1].State})
	assert.Contains(t, results[0].Error, "failed")
}

func rsApplied(inst string, port, weight int) map[string]any {
	return map[string]any{"cloud_inst_id": inst, "port": float64(port), "weight": float64(weight)}
}

func TestExecute_DeleteRuleKeepsListener_RemovesBackendsFirst(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.finishTasks(hcm.TaskManagementSuccess)
	f.calls = nil

	plan := []pkgplugin.SubOp{
		deleteOp(subRS, apiRuleSlot+"/ins-a:8080", rsApplied("ins-a", 8080, 10)),
		deleteOp(subRS, apiRuleSlot+"/ins-b:8080", rsApplied("ins-b", 8080, 10)),
		deleteOp(subTargetGroup, apiRuleSlot, nil),
		deleteOp(subRule, apiRuleSlot, nil),
	}
	results := run(p, plan, ref80)
	assert.Equal(t, map[string]string{
		"rs:" + apiRuleSlot + "/ins-a:8080": "pending",
		"rs:" + apiRuleSlot + "/ins-b:8080": "pending",
		"target_group:" + apiRuleSlot:       "pending",
		"rule:" + apiRuleSlot:               "pending",
	}, states(results))
	assert.Equal(t, []string{"delete_rs"}, f.calls, "bk-hcm 拒绝删除仍挂有后端的规则，先摘除 RS")

	f.finishTasks(hcm.TaskManagementSuccess)
	results = run(p, nextRound(plan, results), ref80)
	for _, r := range results {
		assert.Equal(t, "done", r.State, r.SubType+":"+r.SlotKey)
	}
	assert.Equal(t, []string{"delete_rs", "delete_rule", "delete_tg"}, f.calls)
	assert.Len(t, f.listeners, 1)
	assert.Empty(t, f.tgs)
}

func TestExecute_DeleteListener_BackendRemovalFailedFailsListener(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.finishTasks(hcm.TaskManagementSuccess)

	plan := []pkgplugin.SubOp{
		deleteOp(subRS, apiRuleSlot+"/ins-a:8080", rsApplied("ins-a", 8080, 10)),
		deleteOp(subListener, lisSlot80, listenerApplied("HTTP", 80)),
	}
	results := run(p, plan)
	f.finishTasks(hcm.TaskManagementFailed)
	results = run(p, nextRound(plan, results))
	assert.Equal(t, []string{"failed", "failed"}, []string{results[0].State, results[1].State})
	assert.Contains(t, results[1].Error, "摘除失败")
	assert.Len(t, f.listeners, 1)
}

func TestExecute_AsyncTaskSubmittedDefersOtherDeletesInSameRound(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	tcpRule := rulePolicy("TCP-9000/", map[string]any{
		"listener": "TCP-9000", "backends": "ins-a", "backend_port": float64(9000),
	})
	httpRule := rulePolicy("HTTP-80/a.com/", map[string]any{"listener": "HTTP-80", "domain": "a.com", "path": "/"})
	run(p, createPlan(t, http80, tcp9000, httpRule, tcpRule))
	f.finishTasks(hcm.TaskManagementSuccess)
	f.calls = nil

	// HTTP-80 下没有后端，可直接删除；但同一 CLB 上刚提交了 TCP-9000 的 RS 摘除任务，CLB 被锁定
	plan := []pkgplugin.SubOp{
		deleteOp(subRS, lisSlot9000+"/default/ins-a:9000", rsApplied("ins-a", 9000, 10)),
		deleteOp(subListener, lisSlot9000, listenerApplied("TCP", 9000)),
		deleteOp(subListener, lisSlot80, listenerApplied("HTTP", 80)),
	}
	results := run(p, plan)
	assert.Equal(t, []string{"pending", "pending", "pending"}, []string{results[0].State, results[1].State, results[2].State})
	assert.Equal(t, []string{"delete_rs"}, f.calls, "提交异步任务后本轮不再变更该 CLB")
}

func TestExecute_LoadBalancerLockedKeepsPending(t *testing.T) {
	f := newFakeHCM()
	f.lockedNext = "create_listener:" + lisName80
	results := run(newPolicyPlugin(f), createPlan(t, http80, apiRule))
	assert.Equal(t, "pending", results[0].State)
	assert.Contains(t, results[0].Error, "稍后重试")
	for _, r := range results[1:] {
		assert.Equal(t, "pending", r.State, r.SlotKey)
	}
}

func TestExecute_DeleteLayer4RuleKeepsListener_ClearsTargetsAndRetainsTargetGroup(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, tcp9000, rulePolicy("TCP-9000/", map[string]any{
		"listener": "TCP-9000", "backends": "ins-a", "backend_port": float64(9000),
	})))
	f.finishTasks(hcm.TaskManagementSuccess)

	f.calls = nil
	plan := []pkgplugin.SubOp{
		deleteOp(subRS, lisSlot9000+"/default/ins-a:9000", rsApplied("ins-a", 9000, 10)),
		deleteOp(subTargetGroup, lisSlot9000+"/default", nil),
	}
	results := run(p, plan, ref9000)
	assert.Equal(t, []string{"pending", "pending"}, []string{results[0].State, results[1].State})
	assert.Equal(t, results[0].Ticket, results[1].Ticket, "RS 与清空目标组合并为一次摘除")
	assert.Equal(t, []string{"delete_rs"}, f.calls)

	f.finishTasks(hcm.TaskManagementSuccess)
	results = run(p, nextRound(plan, results), ref9000)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	assert.Len(t, f.tgs, 1, "四层监听器必须绑定目标组，目标组保留")
	for _, tg := range f.tgs {
		assert.Empty(t, tg.TargetList)
	}
}

func TestExecute_UpdateRuleSchedulerAndTargetGroupHealthCheck(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.calls = nil

	results := run(p, []pkgplugin.SubOp{
		{Op: pkgplugin.SubOpUpdate, SubType: subRule, SlotKey: apiRuleSlot, ParentKey: lisSlot80,
			Spec: map[string]any{"domain": "a.com", "path": "/api", "scheduler": "IP_HASH"}},
		{Op: pkgplugin.SubOpUpdate, SubType: subTargetGroup, SlotKey: apiRuleSlot, ParentKey: apiRuleSlot,
			Spec: map[string]any{"protocol": "HTTP", "health_check": map[string]any{"health_switch": float64(0)}}},
	}, ref80)
	assert.Equal(t, []string{"done", "done"}, []string{results[0].State, results[1].State})
	assert.Equal(t, "update_rule:IP_HASH", f.calls[0])
	assert.Contains(t, f.calls[1], "health_check:")
}

// 创建后写回前中断：云上已有平台命名的监听器与同身份规则，重试时重绑，不重复创建。
func TestExecute_RebindsPlatformCreatedResources(t *testing.T) {
	f := newFakeHCM()
	f.tgs["tg-old"] = &hcm.TargetGroupDetail{ID: "tg-old", TargetList: []hcm.TargetGroupTarget{
		{ID: "t-1", CloudInstID: "ins-a", Port: 8080, Weight: 10},
		{ID: "t-2", CloudInstID: "ins-b", Port: 8080, Weight: 10},
	}}
	f.listeners = []hcm.ListenerInfo{{ID: "lbl-old", Name: lisName80, Protocol: "HTTP", Port: 80}}
	f.rules["lbl-old"] = []hcm.ListenerRuleInfo{{ID: "rule-old", Domain: "a.com", URL: "/api", Scheduler: "WRR", TargetGroupID: "tg-old"}}

	results := run(newPolicyPlugin(f), createPlan(t, http80, apiRule))
	for _, r := range results {
		assert.Equal(t, "done", r.State, r.SubType+":"+r.SlotKey)
	}
	assert.Empty(t, f.calls, "平台创建的资源按名称与身份键重绑")
}

func TestExecute_RefusesToAdoptForeignListener(t *testing.T) {
	f := newFakeHCM()
	f.listeners = []hcm.ListenerInfo{{ID: "lbl-manual", Name: "manual-80", Protocol: "HTTP", Port: 80}}

	results := run(newPolicyPlugin(f), createPlan(t, http80, apiRule))
	assert.Equal(t, "failed", results[0].State)
	assert.Contains(t, results[0].Error, "非平台创建")
	assert.Empty(t, f.calls, "不接管、不重复创建")
}

func TestExecute_LocatesListenerByObservedIDFirst(t *testing.T) {
	f := newFakeHCM()
	f.listeners = []hcm.ListenerInfo{{ID: "lbl-1", Name: "renamed-in-console", Protocol: "HTTP", Port: 80}}
	op := deleteOp(subListener, lisSlot80, listenerApplied("HTTP", 80))
	op.Observed = map[string]any{"listener_id": "lbl-1"}

	results := run(newPolicyPlugin(f), []pkgplugin.SubOp{op})
	assert.Equal(t, "pending", results[0].State)
	assert.Contains(t, f.calls, "delete_listener")
}

func TestExecute_LoadBalancerGone(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	results := p.executeSubPlan(context.Background(), 100, "lb-missing", []pkgplugin.SubOp{
		deleteOp(subListener, lisSlot80, listenerApplied("HTTP", 80)),
		createPlan(t, http80, apiRule)[1],
	}, nil)
	assert.Equal(t, []string{"done", "failed"}, []string{results[0].State, results[1].State})
}

func TestDelete_ManagedReclaimsSubResourcesBeforeLoadBalancer(t *testing.T) {
	f := newFakeHCM()
	p := newPolicyPlugin(f)
	run(p, createPlan(t, http80, apiRule))
	f.finishTasks(hcm.TaskManagementSuccess)

	plan := []pkgplugin.SubOp{
		deleteOp(subRS, apiRuleSlot+"/ins-a:8080", rsApplied("ins-a", 8080, 10)),
		deleteOp(subRS, apiRuleSlot+"/ins-b:8080", rsApplied("ins-b", 8080, 10)),
		deleteOp(subRule, apiRuleSlot, nil),
		deleteOp(subListener, lisSlot80, listenerApplied("HTTP", 80)),
	}
	deleteRound := func(plan []pkgplugin.SubOp) *types.CLBOutput {
		out, err := p.Delete(context.Background(), map[string]any{
			"bk_biz_id": float64(100), "hcm_lb_id": "lb-1", "load_balancer_id": "lb-cloud",
			pkgplugin.ConfigKeyPlatform: map[string]any{"base_op": "delete", "sub_plan": toAnySlice(t, plan)},
		})
		require.NoError(t, err)
		return out.(*types.CLBOutput)
	}

	clbOut := deleteRound(plan)
	assert.Empty(t, f.deletedLB, "后端摘除完成前不删除 CLB")
	f.finishTasks(hcm.TaskManagementSuccess)
	round2 := nextRound(plan, clbOut.SubResults)
	clbOut = deleteRound(round2)
	assert.Equal(t, "pending", clbOut.SubResults[len(clbOut.SubResults)-1].State, "监听器删除为异步任务")
	assert.Empty(t, f.deletedLB)
	f.finishTasks(hcm.TaskManagementSuccess)
	clbOut = deleteRound(nextRound(round2, clbOut.SubResults))
	for _, r := range clbOut.SubResults {
		assert.Equal(t, "done", r.State)
	}
	assert.Equal(t, []string{"lb-1"}, f.deletedLB)
	assert.Empty(t, f.listeners)
	assert.Empty(t, f.tgs)
}

func TestUpdate_RejectsBaseConfigChange(t *testing.T) {
	_, err := newPolicyPlugin(newFakeHCM()).Update(context.Background(), map[string]any{
		pkgplugin.ConfigKeyPlatform: map[string]any{"base_op": "update", "changed_paths": []any{"name"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持修改 CLB 基础配置")
}

func TestUpdate_DefaultPortRangeChangeOnlyRunsSubPlan(t *testing.T) {
	f := newFakeHCM()
	plan := createPlan(t, http80, apiRule)
	out, err := newPolicyPlugin(f).Update(context.Background(), map[string]any{
		"instance_type": "imported", "bk_biz_id": float64(100), "load_balancer_id": "lb-cloud",
		pkgplugin.ConfigKeyPlatform: map[string]any{
			"base_op": "update", "changed_paths": []any{"default_port_range"}, "sub_plan": toAnySlice(t, plan),
		},
	})
	require.NoError(t, err, "默认端口池只影响平台侧分配，不修改云上 CLB")
	assert.Len(t, out.(*types.CLBOutput).SubResults, len(plan))
}

func TestUpdate_ImportedRunsSubPlan(t *testing.T) {
	f := newFakeHCM()
	plan := createPlan(t, http80, apiRule)
	out, err := newPolicyPlugin(f).Update(context.Background(), map[string]any{
		"instance_type": "imported", "bk_biz_id": float64(100), "load_balancer_id": "lb-cloud",
		pkgplugin.ConfigKeyPlatform: map[string]any{"base_op": "none", "sub_plan": toAnySlice(t, plan)},
	})
	require.NoError(t, err)
	assert.Len(t, out.(*types.CLBOutput).SubResults, len(plan))
	assert.Len(t, f.listeners, 1)
}
