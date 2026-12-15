package clb

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// fakeHCM 是内存版 bk-hcm：监听器、规则、目标组同步生效；RS 变更生成 running 任务，finishTasks 后才生效。
type fakeHCM struct {
	hcm.Client
	seq        int
	listeners  []hcm.ListenerInfo
	rules      map[string][]hcm.ListenerRuleInfo
	tgs        map[string]*hcm.TargetGroupDetail
	tasks      map[string]string
	applies    map[string]func()
	calls      []string
	deletedLB  []string
	failNext   string
	rsIPs      []string
	rsTypes    []string
	cvmQueries int
	noCVM      string
	lockedNext string
}

func newFakeHCM() *fakeHCM {
	return &fakeHCM{
		rules: map[string][]hcm.ListenerRuleInfo{}, tgs: map[string]*hcm.TargetGroupDetail{},
		tasks: map[string]string{}, applies: map[string]func(){},
	}
}

func (f *fakeHCM) id(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%d", prefix, f.seq)
}

func (f *fakeHCM) record(call string) error {
	f.calls = append(f.calls, call)
	if f.failNext == call {
		f.failNext = ""
		return fmt.Errorf("%s failed", call)
	}
	if f.lockedNext == call {
		f.lockedNext = ""
		return &hcm.APIError{Action: call, Code: hcm.CodeResourceProcessing, Message: "resID: lb-1 is processing"}
	}
	return nil
}

func (f *fakeHCM) task(apply func()) string {
	id := f.id("task")
	f.tasks[id], f.applies[id] = clbPhaseRunning, apply
	return id
}

func (f *fakeHCM) finishTasks(state string) {
	for id, s := range f.tasks {
		if s == clbPhaseRunning {
			if state == hcm.TaskManagementSuccess {
				f.applies[id]()
			}
			f.tasks[id] = state
		}
	}
}

func (f *fakeHCM) ListBizLoadBalancers(_ context.Context, _ int64, ids []string) ([]hcm.LoadBalancerInfo, error) {
	if len(ids) == 1 && ids[0] == "lb-cloud" {
		return []hcm.LoadBalancerInfo{{ID: "lb-1", CloudID: "lb-cloud", Region: "ap-guangzhou", CloudVpcID: "vpc-1"}}, nil
	}
	return nil, nil
}

func (f *fakeHCM) BatchDeleteLoadBalancer(_ context.Context, _ int64, ids []string) error {
	f.deletedLB = append(f.deletedLB, ids...)
	return nil
}

func (f *fakeHCM) ListBizListeners(context.Context, int64, string) ([]hcm.ListenerInfo, error) {
	return slices.Clone(f.listeners), nil
}

func (f *fakeHCM) CreateBizListener(_ context.Context, _ int64, _ string, req *hcm.CreateListenerReq) (string, error) {
	if err := f.record("create_listener:" + req.Name); err != nil {
		return "", err
	}
	lis := hcm.ListenerInfo{
		ID: f.id("lbl"), CloudID: f.id("lbl-cloud"), Name: req.Name, Protocol: req.Protocol, Port: req.Port,
		Scheduler: req.Scheduler,
	}
	if isLayer7(req.Protocol) {
		f.rules[lis.ID] = append(f.rules[lis.ID], hcm.ListenerRuleInfo{
			ID: f.id("rule"), Domain: req.Domain, URL: req.URL, Scheduler: req.Scheduler, TargetGroupID: req.TargetGroupID,
		})
	} else {
		lis.TargetGroupID = req.TargetGroupID
	}
	f.listeners = append(f.listeners, lis)
	return lis.CloudID, nil
}

func (f *fakeHCM) UpdateBizListener(_ context.Context, _ int64, id string, _ *hcm.UpdateListenerReq) error {
	return f.record("update_listener:" + id)
}

// hasWeightedTargets 模拟 bk-hcm 约束：仍挂有非零权重后端的监听器 / 规则不允许删除。
func (f *fakeHCM) hasWeightedTargets(tgIDs ...string) bool {
	for _, id := range tgIDs {
		if tg, ok := f.tgs[id]; ok && slices.ContainsFunc(tg.TargetList, func(t hcm.TargetGroupTarget) bool { return t.Weight != 0 }) {
			return true
		}
	}
	return false
}

func (f *fakeHCM) BatchDeleteListener(_ context.Context, _ int64, ids []string) (string, error) {
	if err := f.record("delete_listener"); err != nil {
		return "", err
	}
	for _, l := range f.listeners {
		if !slices.Contains(ids, l.ID) {
			continue
		}
		tgIDs := []string{l.TargetGroupID}
		for _, rule := range f.rules[l.ID] {
			tgIDs = append(tgIDs, rule.TargetGroupID)
		}
		if f.hasWeightedTargets(tgIDs...) {
			return "", fmt.Errorf("listener %s has targets with non-zero weight", l.ID)
		}
	}
	return f.task(func() {
		f.listeners = slices.DeleteFunc(f.listeners, func(l hcm.ListenerInfo) bool { return slices.Contains(ids, l.ID) })
	}), nil
}

func (f *fakeHCM) ListTCloudBizListenerRules(_ context.Context, _ int64, lisID string) ([]hcm.ListenerRuleInfo, error) {
	return slices.Clone(f.rules[lisID]), nil
}

func (f *fakeHCM) BatchCreateTCloudRules(
	_ context.Context, _ int64, lisID string, req *hcm.BatchCreateRulesReq,
) (string, error) {
	r := req.Rules[0]
	if err := f.record("create_rule:" + r.Domains[0] + r.URL); err != nil {
		return "", err
	}
	f.rules[lisID] = append(f.rules[lisID], hcm.ListenerRuleInfo{
		ID: f.id("rule"), Domain: r.Domains[0], URL: r.URL, Scheduler: r.Scheduler, TargetGroupID: r.TargetGroupID,
	})
	return "", nil
}

func (f *fakeHCM) UpdateTCloudRule(_ context.Context, _ int64, lisID, ruleID string, req *hcm.UpdateRuleReq) error {
	_ = f.record("update_rule:" + req.Scheduler)
	for i := range f.rules[lisID] {
		if f.rules[lisID][i].ID == ruleID {
			f.rules[lisID][i].Scheduler = req.Scheduler
		}
	}
	return nil
}

func (f *fakeHCM) BatchDeleteTCloudURLRule(_ context.Context, _ int64, lisID string, ids []string) error {
	_ = f.record("delete_rule")
	for _, rule := range f.rules[lisID] {
		if slices.Contains(ids, rule.ID) && f.hasWeightedTargets(rule.TargetGroupID) {
			return fmt.Errorf("rule %s has targets with non-zero weight", rule.ID)
		}
	}
	f.rules[lisID] = slices.DeleteFunc(f.rules[lisID], func(r hcm.ListenerRuleInfo) bool { return slices.Contains(ids, r.ID) })
	return nil
}

func (f *fakeHCM) CreateTargetGroup(_ context.Context, _ int64, req *hcm.CreateTargetGroupReq) ([]string, error) {
	_ = f.record("create_tg")
	id := f.id("tg")
	f.tgs[id] = &hcm.TargetGroupDetail{ID: id, Name: req.Name, Protocol: req.Protocol, Port: req.Port}
	return []string{id}, nil
}

func (f *fakeHCM) GetTargetGroup(_ context.Context, _ int64, id string) (*hcm.TargetGroupDetail, error) {
	tg, ok := f.tgs[id]
	if !ok {
		return nil, fmt.Errorf("target group %s not found", id)
	}
	cp := *tg
	cp.TargetList = slices.Clone(tg.TargetList)
	return &cp, nil
}

func (f *fakeHCM) BatchDeleteTargetGroup(_ context.Context, _ int64, ids []string) error {
	_ = f.record("delete_tg")
	for _, id := range ids {
		delete(f.tgs, id)
	}
	return nil
}

func (f *fakeHCM) UpdateTargetGroupHealthCheck(_ context.Context, _ int64, id string, _ map[string]any) error {
	return f.record("health_check:" + id)
}

func (f *fakeHCM) BatchCreateTargetGroupRS(_ context.Context, _ int64, req *hcm.BatchCreateTargetGroupRSReq) (string, error) {
	if err := f.record("add_rs"); err != nil {
		return "", err
	}
	return f.task(func() {
		for _, g := range req.TargetGroups {
			for _, t := range g.Targets {
				f.rsIPs = append(f.rsIPs, t.IP)
				f.rsTypes = append(f.rsTypes, t.InstType)
				target := hcm.TargetGroupTarget{
					ID: f.id("target"), CloudInstID: t.CloudInstID, InstType: t.InstType, IP: t.IP, Port: t.Port, Weight: t.Weight,
				}
				// 与线上 bk-hcm 一致：ENI 后端只回填 ip，private_ip_address 为空；CVM 后端两者都有
				if t.InstType != hcmInstTypeENI {
					target.PrivateIPAddress = []string{t.IP}
				}
				f.tgs[g.TargetGroupID].TargetList = append(f.tgs[g.TargetGroupID].TargetList, target)
			}
		}
	}), nil
}

func (f *fakeHCM) BatchDeleteRS(_ context.Context, _ int64, ids []string) (string, error) {
	_ = f.record("delete_rs")
	return f.task(func() {
		for _, tg := range f.tgs {
			tg.TargetList = slices.DeleteFunc(tg.TargetList, func(t hcm.TargetGroupTarget) bool { return slices.Contains(ids, t.ID) })
		}
	}), nil
}

func (f *fakeHCM) UpdateTargetGroupRSWeight(_ context.Context, _ int64, req *hcm.UpdateRSWeightReq) (string, error) {
	_ = f.record(fmt.Sprintf("weight_rs:%d", req.NewWeight))
	return f.task(func() {
		for _, tg := range f.tgs {
			for i := range tg.TargetList {
				if slices.Contains(req.TargetIDs, tg.TargetList[i].ID) {
					tg.TargetList[i].Weight = req.NewWeight
				}
			}
		}
	}), nil
}

func (f *fakeHCM) ListBizCvms(_ context.Context, _ int64, req *hcm.ListBizCvmsReq) ([]hcm.CVMInfo, error) {
	f.cvmQueries++
	var out []hcm.CVMInfo
	for _, id := range req.CloudIDs {
		if id != f.noCVM {
			out = append(out, hcm.CVMInfo{CloudID: id, PrivateIPv4Addresses: []string{"ip-" + id}})
		}
	}
	return out, nil
}

func (f *fakeHCM) ListTaskManagementStates(_ context.Context, _ int64, ids []string) ([]hcm.TaskManagementState, error) {
	out := make([]hcm.TaskManagementState, 0, len(ids))
	for _, id := range ids {
		out = append(out, hcm.TaskManagementState{ID: id, State: f.tasks[id]})
	}
	return out, nil
}

// ==================== 测试辅助 ====================

func newPolicyPlugin(f *fakeHCM) *clbPlugin {
	return New(f, zap.NewNop()).(*clbPlugin)
}

// createOp 模拟平台新建计划项：声明了端口需求的子资源带上平台预占的端口。
func createOp(t *testing.T, sub pkgplugin.DesiredSub) pkgplugin.SubOp {
	t.Helper()
	op := pkgplugin.SubOp{
		Op: pkgplugin.SubOpCreate, SubType: sub.SubType, SlotKey: sub.SlotKey,
		ParentType: sub.ParentType, ParentKey: sub.ParentKey, PolicyKey: sub.PolicyKey, Spec: sub.Spec, Claim: sub.Claim,
	}
	if sub.Claim != nil {
		op.AllocValue = sub.Claim.Value
		if op.AllocValue == 0 {
			op.AllocValue = sub.Claim.Min
		}
	}
	return op
}

func createPlan(t *testing.T, policies ...pkgplugin.ResolvedPolicy) []pkgplugin.SubOp {
	t.Helper()
	subs, err := expand(t, policies...)
	require.NoError(t, err)
	plan := make([]pkgplugin.SubOp, 0, len(subs))
	for _, s := range subs {
		plan = append(plan, createOp(t, s))
	}
	return plan
}

func deleteOp(subType, slot string, applied map[string]any) pkgplugin.SubOp {
	return pkgplugin.SubOp{Op: pkgplugin.SubOpDelete, SubType: subType, SlotKey: slot, Applied: applied}
}

func states(results []pkgplugin.SubResult) map[string]string {
	out := make(map[string]string, len(results))
	for _, r := range results {
		out[r.SubType+":"+r.SlotKey] = r.State
	}
	return out
}

// nextRound 模拟平台续查：只带上仍为 pending 的计划项及其工单号。
func nextRound(plan []pkgplugin.SubOp, results []pkgplugin.SubResult) []pkgplugin.SubOp {
	var next []pkgplugin.SubOp
	for i, r := range results {
		if r.State == pkgplugin.SubStatePending {
			op := plan[i]
			op.Ticket = r.Ticket
			next = append(next, op)
		}
	}
	return next
}

func run(p *clbPlugin, plan []pkgplugin.SubOp, refs ...pkgplugin.InheritedSub) []pkgplugin.SubResult {
	return p.executeSubPlan(context.Background(), 100, "lb-cloud", plan, refs)
}

// refListener 模拟平台传入的、本次不变更的监听器只读引用。
func refListener(slot, protocol string, port int) pkgplugin.InheritedSub {
	return pkgplugin.InheritedSub{
		SubType: subListener, SlotKey: slot, AllocValue: port,
		Spec: map[string]any{"protocol": protocol, "port": float64(port)},
	}
}

func listenerApplied(protocol string, port int) map[string]any {
	return map[string]any{"protocol": protocol, "port": float64(port)}
}

const (
	lisSlot80   = "cmp-clb/HTTP-80"
	lisName80   = "bkenv-cmp-clb-HTTP-80"
	lisSlot9000 = "cmp-clb/TCP-9000"
	apiRuleKey  = "HTTP-80/a.com/api"
	apiRuleSlot = "cmp-clb/" + apiRuleKey
)

var (
	http80  = listenerPolicy("HTTP", 80, nil)
	tcp9000 = listenerPolicy("TCP", 9000, nil)
	apiRule = rulePolicy(apiRuleKey, map[string]any{
		"listener": "HTTP-80", "domain": "a.com", "path": "/api", "backends": "ins-a,ins-b", "backend_port": float64(8080),
	})
	ref80   = refListener(lisSlot80, "HTTP", 80)
	ref9000 = refListener(lisSlot9000, "TCP", 9000)
)

func targetsOf(f *fakeHCM) []string {
	var out []string
	for _, tg := range f.tgs {
		for _, target := range tg.TargetList {
			out = append(out, fmt.Sprintf("%s:%d", target.CloudInstID, target.Weight))
		}
	}
	slices.Sort(out)
	return out
}

func toAnySlice(t *testing.T, plan []pkgplugin.SubOp) []any {
	t.Helper()
	out := make([]any, 0, len(plan))
	for _, op := range plan {
		out = append(out, toSpecMap(op))
	}
	return out
}
