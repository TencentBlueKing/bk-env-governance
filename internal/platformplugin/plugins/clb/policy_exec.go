package clb

import (
	"context"
	"crypto/sha1" //nolint:gosec // 仅用于生成稳定的目标组名称
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

const (
	sessionTypeNormal = "NORMAL"
	defaultSlotSuffix = "/default"
)

// policyRun 是一轮 SubPlan 执行的上下文。
//
// 云上资源识别：
//   - 监听器优先按上一轮记录的 listener_id 定位；没有记录时按「协议 + 平台预占的端口」查找，云上名称为
//     bkenv-<owner_component_id>-<监听器键> 时视为本实例创建并重绑，名称不符判定为平台以外的改动，返回冲突、不接管；
//   - 规则按「监听器 + 域名 + 路径」查找，规则身份键已由本实例在平台侧独占，云上同身份规则视为本实例创建；
//   - 后端按实例 ID（INSTANCE）或 IP（IP）加端口查找。
//
// bk-hcm 的约束决定了执行方式：
//   - 监听器与七层规则创建时必须绑定目标组，目标组随监听器 / 规则一并创建（先建空目标组），目标组子资源只做接管；
//   - RS 变更是异步任务且会锁定整个 CLB，同步操作先执行，每轮最多提交一个 RS 异步任务，任务结束前其余操作保持 pending。
type policyRun struct {
	p       *clbPlugin
	bizID   int64
	lb      hcm.LoadBalancerInfo
	order   []pkgplugin.SubOp
	plan    map[string]pkgplugin.SubOp
	refs    map[string]pkgplugin.InheritedSub
	results map[string]pkgplugin.SubResult

	listeners  []hcm.ListenerInfo
	listLoaded bool
	rules      map[string][]hcm.ListenerRuleInfo
	tgs        map[string]*hcm.TargetGroupDetail
	createdTGs map[string]bool
	// busy 本轮已向 CLB 提交异步任务：任务执行期间 CLB 被锁定，其余变更顺延到下一轮
	busy bool
}

// rsChange 是待提交给 bk-hcm 的单个 RS 异步变更。
type rsChange struct {
	op        pkgplugin.SubOp
	kind      string // delete | create | weight
	tgID      string
	targetIDs []string
	spec      rsSpec
}

// executeSubPlan 按 SubPlan 执行 CLB 子资源操作并返回逐项结果；单项失败不中断其他无依赖项。
// refs 是计划项引用但本次不变更的上级子资源，用于定位其云上资源。
func (p *clbPlugin) executeSubPlan(
	ctx context.Context,
	bizID int64,
	lbCloudID string,
	plan []pkgplugin.SubOp,
	refs []pkgplugin.InheritedSub,
) []pkgplugin.SubResult {
	r := &policyRun{
		p: p, bizID: bizID, order: plan,
		plan:       make(map[string]pkgplugin.SubOp, len(plan)),
		refs:       make(map[string]pkgplugin.InheritedSub, len(refs)),
		results:    make(map[string]pkgplugin.SubResult, len(plan)),
		rules:      map[string][]hcm.ListenerRuleInfo{},
		tgs:        map[string]*hcm.TargetGroupDetail{},
		createdTGs: map[string]bool{},
	}
	for _, op := range plan {
		r.plan[subKey(op.SubType, op.SlotKey)] = op
	}
	for _, ref := range refs {
		r.refs[subKey(ref.SubType, ref.SlotKey)] = ref
	}

	lbs, err := p.hcmClient.ListBizLoadBalancers(ctx, bizID, []string{lbCloudID})
	if err != nil {
		return r.failAll(fmt.Sprintf("查询 CLB %s 失败: %v", lbCloudID, err))
	}
	if len(lbs) == 0 {
		for _, op := range plan {
			if op.Op == pkgplugin.SubOpDelete {
				r.set(op, done(op, nil))
			} else {
				r.set(op, failed(op, fmt.Sprintf("CLB %s 不存在", lbCloudID)))
			}
		}
		return r.collect()
	}
	r.lb = lbs[0]

	if r.awaitTickets(ctx) {
		return r.collect()
	}
	var asyncOps, deletes []pkgplugin.SubOp
	for _, op := range plan {
		if _, ok := r.results[subKey(op.SubType, op.SlotKey)]; ok || r.coveredByParentDelete(op) {
			continue
		}
		switch {
		case op.SubType == subRS || (op.SubType == subTargetGroup && op.Op == pkgplugin.SubOpDelete):
			asyncOps = append(asyncOps, op)
		case op.Op == pkgplugin.SubOpDelete:
			deletes = append(deletes, op)
		default:
			r.set(op, r.execSync(ctx, op))
		}
	}
	r.execAsync(ctx, asyncOps)
	for _, op := range deletes {
		if res, blocked := r.blockedByRSDelete(op); blocked {
			r.set(op, res)
			continue
		}
		if r.busy {
			r.set(op, pending(op, "", "等待 CLB 上的 bk-hcm 异步任务完成"))
			continue
		}
		r.set(op, r.execSync(ctx, op))
	}
	r.resolveCovered()
	return r.collect()
}

// awaitTickets 查询上一轮提交的异步任务：仍在执行时全部操作保持 pending 并返回 true；
// 任务失败的操作直接判失败，任务成功的操作继续按实际状态复核。
func (r *policyRun) awaitTickets(ctx context.Context) bool {
	var ids []string
	for _, op := range r.order {
		if op.Ticket != "" && !slices.Contains(ids, op.Ticket) {
			ids = append(ids, op.Ticket)
		}
	}
	if len(ids) == 0 {
		return false
	}
	states, err := r.p.hcmClient.ListTaskManagementStates(ctx, r.bizID, ids)
	if err != nil {
		r.waitAll(fmt.Sprintf("查询 bk-hcm 异步任务状态失败: %v", err))
		return true
	}
	stateByID := make(map[string]string, len(states))
	for _, s := range states {
		stateByID[s.ID] = s.State
	}
	running := false
	for _, op := range r.order {
		if op.Ticket == "" {
			continue
		}
		switch state := stateByID[op.Ticket]; state {
		case hcm.TaskManagementSuccess:
		case hcm.TaskManagementFailed, hcm.TaskManagementDeliverPartial, hcm.TaskManagementCancel:
			r.set(op, failed(op, fmt.Sprintf("bk-hcm 异步任务 %s 状态为 %s", op.Ticket, state)))
		default:
			running = true
		}
	}
	if running {
		r.waitAll("等待 CLB 上的 bk-hcm 异步任务完成")
	}
	return running
}

func (r *policyRun) execSync(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	if op.Op == pkgplugin.SubOpRecreate {
		return failed(op, "CLB 子资源不支持重建")
	}
	if op.Op == pkgplugin.SubOpDelete {
		switch op.SubType {
		case subListener:
			return r.deleteListener(ctx, op)
		case subRule:
			return r.deleteRule(ctx, op)
		}
		return failed(op, fmt.Sprintf("unsupported sub_type %q for clb", op.SubType))
	}
	if blocked, ok := r.blockedByParent(op); ok {
		return blocked
	}
	switch op.SubType {
	case subListener:
		return r.upsertListener(ctx, op)
	case subRule:
		return r.upsertRule(ctx, op)
	case subTargetGroup:
		return r.upsertTargetGroup(ctx, op)
	}
	return failed(op, fmt.Sprintf("unsupported sub_type %q for clb", op.SubType))
}

func (r *policyRun) upsertListener(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	var spec listenerSpec
	if err := decodeSubMap(op.Spec, &spec); err != nil {
		return failed(op, err.Error())
	}
	lis, err := r.findListener(ctx, op.SlotKey)
	if err != nil {
		return failed(op, err.Error())
	}
	if lis == nil {
		return r.createListener(ctx, op, spec)
	}
	if op.Op == pkgplugin.SubOpUpdate && spec.Certificate != nil {
		err := r.p.hcmClient.UpdateBizListener(ctx, r.bizID, lis.ID, &hcm.UpdateListenerReq{
			Name: lis.Name, Extension: &hcm.UpdateListenerExtReq{Certificate: spec.Certificate},
		})
		if err != nil {
			return hcmFailed(op, err, fmt.Sprintf("更新监听器 %s 证书失败", op.SlotKey))
		}
	}
	return listenerDone(op, lis)
}

// createListener 以该监听器下第一条新建规则的目标组（七层还有域名与路径）、按平台预占的端口创建监听器。
func (r *policyRun) createListener(ctx context.Context, op pkgplugin.SubOp, spec listenerSpec) pkgplugin.SubResult {
	target, _ := r.listenerTarget(op.SlotKey)
	if target.port == 0 {
		return failed(op, fmt.Sprintf("监听器 %s 尚未分配端口", op.SlotKey))
	}
	tgOp, rule, ok := r.firstRuleOf(op.SlotKey, spec.Protocol)
	if !ok {
		return failed(op, fmt.Sprintf("bk-hcm 创建监听器时必须绑定目标组，请为监听器 %s 至少配置一条规则", op.SlotKey))
	}
	var tgSpec targetGroupSpec
	if err := decodeSubMap(tgOp.Spec, &tgSpec); err != nil {
		return failed(op, err.Error())
	}
	tgID, err := r.createTargetGroup(ctx, tgOp.SlotKey, tgSpec, target.port)
	if err != nil {
		return failed(op, err.Error())
	}
	req := &hcm.CreateListenerReq{
		Name:          listenerName(op.SlotKey),
		Protocol:      spec.Protocol,
		Port:          target.port,
		Scheduler:     tgSpec.Scheduler,
		SessionType:   sessionTypeNormal,
		TargetGroupID: tgID,
		Certificate:   spec.Certificate,
	}
	if isLayer7(spec.Protocol) {
		req.Domain, req.URL, req.Scheduler = rule.Domain, rule.Path, rule.Scheduler
	}
	if _, err := r.p.hcmClient.CreateBizListener(ctx, r.bizID, r.lb.ID, req); err != nil {
		r.discardTargetGroups(ctx, tgID)
		return hcmFailed(op, err, fmt.Sprintf("创建监听器 %s 失败", op.SlotKey))
	}
	r.listLoaded = false
	lis, err := r.findListener(ctx, op.SlotKey)
	if err != nil || lis == nil {
		return pending(op, "", "监听器已提交创建，等待 bk-hcm 同步")
	}
	return listenerDone(op, lis)
}

// listenerDone 返回监听器成功结果，并输出实际端口供下游引用。
func listenerDone(op pkgplugin.SubOp, lis *hcm.ListenerInfo) pkgplugin.SubResult {
	res := done(op, map[string]any{"listener_id": lis.ID, "cloud_id": lis.CloudID})
	res.Outputs = map[string]any{fieldPort: lis.Port}
	return res
}

// firstRuleOf 返回监听器下第一条新建规则的目标组操作；七层时一并返回规则配置。
func (r *policyRun) firstRuleOf(listenerSlot, protocol string) (pkgplugin.SubOp, ruleSpec, bool) {
	for _, op := range r.order {
		if op.Op != pkgplugin.SubOpCreate {
			continue
		}
		if !isLayer7(protocol) && op.SubType == subTargetGroup && op.SlotKey == listenerSlot+defaultSlotSuffix {
			return op, ruleSpec{}, true
		}
		if isLayer7(protocol) && op.SubType == subRule && op.ParentKey == listenerSlot {
			tgOp, ok := r.plan[subKey(subTargetGroup, op.SlotKey)]
			var rule ruleSpec
			if !ok || decodeSubMap(op.Spec, &rule) != nil {
				continue
			}
			return tgOp, rule, true
		}
	}
	return pkgplugin.SubOp{}, ruleSpec{}, false
}

func (r *policyRun) upsertRule(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	var spec ruleSpec
	if err := decodeSubMap(op.Spec, &spec); err != nil {
		return failed(op, err.Error())
	}
	lis, rule, err := r.findRule(ctx, op.SlotKey)
	if err != nil {
		return failed(op, err.Error())
	}
	if lis == nil {
		return failed(op, "上级监听器在 CLB 上不存在")
	}
	if rule == nil {
		return r.createRule(ctx, op, lis, spec)
	}
	if op.Op == pkgplugin.SubOpUpdate && rule.Scheduler != spec.Scheduler {
		err := r.p.hcmClient.UpdateTCloudRule(ctx, r.bizID, lis.ID, rule.ID, &hcm.UpdateRuleReq{Scheduler: spec.Scheduler})
		if err != nil {
			return hcmFailed(op, err, fmt.Sprintf("更新规则 %s 失败", op.SlotKey))
		}
	}
	return done(op, map[string]any{"rule_id": rule.ID, "cloud_id": rule.CloudID})
}

func (r *policyRun) createRule(
	ctx context.Context,
	op pkgplugin.SubOp,
	lis *hcm.ListenerInfo,
	spec ruleSpec,
) pkgplugin.SubResult {
	tgOp, ok := r.plan[subKey(subTargetGroup, op.SlotKey)]
	if !ok {
		return failed(op, "规则在 CLB 上不存在且缺少目标组配置，请重新发布")
	}
	var tgSpec targetGroupSpec
	if err := decodeSubMap(tgOp.Spec, &tgSpec); err != nil {
		return failed(op, err.Error())
	}
	tgID, err := r.createTargetGroup(ctx, tgOp.SlotKey, tgSpec, lis.Port)
	if err != nil {
		return failed(op, err.Error())
	}
	_, err = r.p.hcmClient.BatchCreateTCloudRules(ctx, r.bizID, lis.ID, &hcm.BatchCreateRulesReq{
		Rules: []hcm.CreateRuleItem{{
			URL: spec.Path, Domains: []string{spec.Domain}, TargetGroupID: tgID, Scheduler: spec.Scheduler,
		}},
	})
	if err != nil {
		r.discardTargetGroups(ctx, tgID)
		return hcmFailed(op, err, fmt.Sprintf("创建规则 %s 失败", op.SlotKey))
	}
	delete(r.rules, lis.ID)
	_, rule, err := r.findRule(ctx, op.SlotKey)
	if err != nil || rule == nil {
		return pending(op, "", "规则已提交创建，等待 bk-hcm 同步")
	}
	return done(op, map[string]any{"rule_id": rule.ID, "cloud_id": rule.CloudID})
}

// upsertTargetGroup 接管随监听器 / 规则创建或已绑定的目标组，按需更新健康检查。
func (r *policyRun) upsertTargetGroup(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	var spec targetGroupSpec
	if err := decodeSubMap(op.Spec, &spec); err != nil {
		return failed(op, err.Error())
	}
	tgID, err := r.targetGroupID(ctx, op.SlotKey)
	if err != nil {
		return failed(op, err.Error())
	}
	if tgID == "" {
		return failed(op, "上级规则或监听器未绑定目标组")
	}
	needHealthCheck := op.Op == pkgplugin.SubOpUpdate || !r.createdTGs[op.SlotKey]
	if len(spec.HealthCheck) > 0 && needHealthCheck {
		if err := r.p.hcmClient.UpdateTargetGroupHealthCheck(ctx, r.bizID, tgID, spec.HealthCheck); err != nil {
			return hcmFailed(op, err, "更新目标组健康检查失败")
		}
	}
	return done(op, map[string]any{"target_group_id": tgID})
}

// deleteListener 删除监听器（云上随之删除其规则与后端绑定），再清理绑定的目标组。
func (r *policyRun) deleteListener(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	lis, err := r.findListener(ctx, op.SlotKey)
	if err != nil {
		return failed(op, err.Error())
	}
	if lis == nil {
		return done(op, nil)
	}
	tgIDs := []string{lis.TargetGroupID}
	if isLayer7(lis.Protocol) {
		rules, err := r.listRules(ctx, lis.ID)
		if err != nil {
			return failed(op, err.Error())
		}
		for _, rule := range rules {
			tgIDs = append(tgIDs, rule.TargetGroupID)
		}
	}
	ticket, err := r.p.hcmClient.BatchDeleteListener(ctx, r.bizID, []string{lis.ID})
	if err != nil {
		return hcmFailed(op, err, fmt.Sprintf("删除监听器 %s 失败", op.SlotKey))
	}
	r.listLoaded = false
	r.discardTargetGroups(ctx, tgIDs...)
	if ticket != "" {
		r.busy = true
		return pending(op, ticket, "")
	}
	return done(op, nil)
}

func (r *policyRun) deleteRule(ctx context.Context, op pkgplugin.SubOp) pkgplugin.SubResult {
	lis, rule, err := r.findRule(ctx, op.SlotKey)
	if err != nil {
		return failed(op, err.Error())
	}
	if rule == nil {
		return done(op, nil)
	}
	if err := r.p.hcmClient.BatchDeleteTCloudURLRule(ctx, r.bizID, lis.ID, []string{rule.ID}); err != nil {
		return hcmFailed(op, err, fmt.Sprintf("删除规则 %s 失败", op.SlotKey))
	}
	delete(r.rules, lis.ID)
	r.discardTargetGroups(ctx, rule.TargetGroupID)
	return done(op, nil)
}

// execAsync 对比 RS 实际状态后，本轮只提交一类 RS 异步变更（删除优先，其次新增，最后按权重值逐个修改）。
// 删除目标组只出现在保留监听器的四层规则上：bk-hcm 四层监听器必须绑定目标组，因此只清空后端、保留目标组。
func (r *policyRun) execAsync(ctx context.Context, ops []pkgplugin.SubOp) {
	var changes []rsChange
	for _, op := range ops {
		if op.Op == pkgplugin.SubOpRecreate {
			r.set(op, failed(op, "CLB 子资源不支持重建"))
			continue
		}
		if op.Op != pkgplugin.SubOpDelete {
			if blocked, ok := r.blockedByParent(op); ok {
				r.set(op, blocked)
				continue
			}
		}
		change, result := r.planRSChange(ctx, op)
		if result != nil {
			r.set(op, *result)
			continue
		}
		changes = append(changes, change)
	}
	if len(changes) == 0 {
		return
	}

	batch := pickRSBatch(changes)
	ticket, err := r.submitRSBatch(ctx, batch)
	r.busy = r.busy || (err == nil && ticket != "")
	for _, c := range changes {
		switch {
		case !slices.ContainsFunc(batch, func(b rsChange) bool { return b.op.SlotKey == c.op.SlotKey }):
			r.set(c.op, pending(c.op, "", "等待同一 CLB 上的 bk-hcm 异步任务完成"))
		case err != nil:
			r.set(c.op, hcmFailed(c.op, err, "提交 bk-hcm RS 变更失败"))
		default:
			r.set(c.op, pending(c.op, ticket, ""))
		}
	}
}

// planRSChange 对比实际状态：已收敛时返回结果，否则返回待提交的变更。
func (r *policyRun) planRSChange(ctx context.Context, op pkgplugin.SubOp) (rsChange, *pkgplugin.SubResult) {
	tgSlot := op.SlotKey
	if op.SubType == subRS {
		_, tgSlot = parentOf(op.SubType, op.SlotKey)
	}
	tgID, err := r.targetGroupID(ctx, tgSlot)
	if err != nil {
		res := failed(op, err.Error())
		return rsChange{}, &res
	}
	if tgID == "" {
		if op.Op == pkgplugin.SubOpDelete {
			res := done(op, nil)
			return rsChange{}, &res
		}
		res := failed(op, "上级目标组不存在")
		return rsChange{}, &res
	}
	tg, err := r.targetGroup(ctx, tgID)
	if err != nil {
		res := failed(op, err.Error())
		return rsChange{}, &res
	}

	if op.SubType == subTargetGroup {
		var ids []string
		for _, t := range tg.TargetList {
			ids = append(ids, t.ID)
		}
		if len(ids) == 0 {
			res := done(op, map[string]any{"target_group_id": tgID, "retained": true})
			return rsChange{}, &res
		}
		return rsChange{op: op, kind: "delete", tgID: tgID, targetIDs: ids}, nil
	}

	var spec rsSpec
	source := op.Spec
	if op.Op == pkgplugin.SubOpDelete {
		source = op.Applied
	}
	if err := decodeSubMap(source, &spec); err != nil {
		res := failed(op, err.Error())
		return rsChange{}, &res
	}
	idx := slices.IndexFunc(tg.TargetList, func(t hcm.TargetGroupTarget) bool { return matchTarget(t, spec) })
	switch {
	case op.Op == pkgplugin.SubOpDelete && idx < 0:
		res := done(op, nil)
		return rsChange{}, &res
	case op.Op == pkgplugin.SubOpDelete:
		return rsChange{op: op, kind: "delete", tgID: tgID, targetIDs: []string{tg.TargetList[idx].ID}}, nil
	case idx < 0:
		return rsChange{op: op, kind: "create", tgID: tgID, spec: spec}, nil
	case tg.TargetList[idx].Weight != spec.Weight:
		return rsChange{op: op, kind: "weight", tgID: tgID, targetIDs: []string{tg.TargetList[idx].ID}, spec: spec}, nil
	}
	res := done(op, map[string]any{"target_id": tg.TargetList[idx].ID})
	return rsChange{}, &res
}

// pickRSBatch 选出本轮提交的一批同类变更：删除 > 新增 > 同一权重值的修改。
func pickRSBatch(changes []rsChange) []rsChange {
	for _, kind := range []string{"delete", "create"} {
		var batch []rsChange
		for _, c := range changes {
			if c.kind == kind {
				batch = append(batch, c)
			}
		}
		if len(batch) > 0 {
			return batch
		}
	}
	weight := changes[0].spec.Weight
	var batch []rsChange
	for _, c := range changes {
		if c.spec.Weight == weight {
			batch = append(batch, c)
		}
	}
	return batch
}

func (r *policyRun) submitRSBatch(ctx context.Context, batch []rsChange) (string, error) {
	var ids []string
	for _, c := range batch {
		for _, id := range c.targetIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	switch batch[0].kind {
	case "delete":
		return r.p.hcmClient.BatchDeleteRS(ctx, r.bizID, ids)
	case "weight":
		return r.p.hcmClient.UpdateTargetGroupRSWeight(ctx, r.bizID, &hcm.UpdateRSWeightReq{
			TargetIDs: ids, NewWeight: batch[0].spec.Weight,
		})
	}
	ips, err := r.instanceIPs(ctx, batch)
	if err != nil {
		return "", err
	}
	var groups []hcm.CreateRSTargetGroup
	for _, c := range batch {
		target := hcm.CreateRSTarget{
			InstType: hcmInstTypeCVM, CloudInstID: c.spec.CloudInstID, IP: ips[c.spec.CloudInstID],
			Port: c.spec.Port, Weight: c.spec.Weight,
		}
		if c.spec.isIP() {
			target = hcm.CreateRSTarget{InstType: hcmInstTypeENI, IP: c.spec.IP, Port: c.spec.Port, Weight: c.spec.Weight}
		}
		i := slices.IndexFunc(groups, func(g hcm.CreateRSTargetGroup) bool { return g.TargetGroupID == c.tgID })
		if i < 0 {
			groups = append(groups, hcm.CreateRSTargetGroup{TargetGroupID: c.tgID})
			i = len(groups) - 1
		}
		groups[i].Targets = append(groups[i].Targets, target)
	}
	return r.p.hcmClient.BatchCreateTargetGroupRS(ctx, r.bizID, &hcm.BatchCreateTargetGroupRSReq{TargetGroups: groups})
}

// matchTarget 判断云上后端是否为该子资源：实例后端按实例 ID，IP 后端按 IP，再比对端口。
// bk-hcm 对 ENI 后端只回填 ip，private_ip_address 为空，两处都需比对。
func matchTarget(t hcm.TargetGroupTarget, spec rsSpec) bool {
	if t.Port != spec.Port {
		return false
	}
	if spec.isIP() {
		return t.IP == spec.IP || slices.Contains(t.PrivateIPAddress, spec.IP)
	}
	return t.CloudInstID == spec.CloudInstID
}

// instanceIPs 查询待添加 CVM 后端的内网 IP：bk-hcm 添加 RS 时要求同时提供实例 ID 与 IP。
func (r *policyRun) instanceIPs(ctx context.Context, batch []rsChange) (map[string]string, error) {
	var ids []string
	for _, c := range batch {
		if !c.spec.isIP() && !slices.Contains(ids, c.spec.CloudInstID) {
			ids = append(ids, c.spec.CloudInstID)
		}
	}
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	cvms, err := r.p.hcmClient.ListBizCvms(ctx, r.bizID, &hcm.ListBizCvmsReq{CloudIDs: ids})
	if err != nil {
		return nil, fmt.Errorf("查询后端实例内网 IP 失败: %w", err)
	}
	ips := make(map[string]string, len(cvms))
	for _, cvm := range cvms {
		if len(cvm.PrivateIPv4Addresses) > 0 {
			ips[cvm.CloudID] = cvm.PrivateIPv4Addresses[0]
		}
	}
	for _, id := range ids {
		if ips[id] == "" {
			return nil, fmt.Errorf("后端实例 %s 不在业务 %d 下或没有内网 IP", id, r.bizID)
		}
	}
	return ips, nil
}

// ==================== 父子关系 ====================

// parentOf 按身份键格式推导上级子资源：rule → listener；七层 target_group → rule、四层 → listener；rs → target_group。
// 监听器身份键为 {owner}/{监听器键}；七层规则为 {监听器}/{domain}{path}，四层目标组为 {监听器}/default。
func parentOf(subType, slot string) (string, string) {
	switch subType {
	case subRule:
		return subListener, listenerOf(slot)
	case subTargetGroup:
		if parts := strings.Split(slot, "/"); len(parts) == 3 && "/"+parts[2] == defaultSlotSuffix {
			return subListener, strings.TrimSuffix(slot, defaultSlotSuffix)
		}
		return subRule, slot
	case subRS:
		return subTargetGroup, slot[:strings.LastIndex(slot, "/")]
	}
	return "", ""
}

// listenerOf 返回规则 / 目标组身份键所属的监听器身份键（前两段）。
func listenerOf(slot string) string {
	parts := strings.SplitN(slot, "/", 3)
	if len(parts) < 2 {
		return slot
	}
	return parts[0] + "/" + parts[1]
}

// listenerName 是平台创建监听器时使用的云上名称，用于在缺少 listener_id 记录时识别本实例创建的监听器。
func listenerName(slot string) string {
	return "bkenv-" + strings.Replace(slot, "/", "-", 1)
}

// blockedByParent 上级子资源在本轮计划中且尚未完成时，返回本项的等待或失败结果。
func (r *policyRun) blockedByParent(op pkgplugin.SubOp) (pkgplugin.SubResult, bool) {
	parentType, parentSlot := parentOf(op.SubType, op.SlotKey)
	if _, inPlan := r.plan[subKey(parentType, parentSlot)]; !inPlan {
		return pkgplugin.SubResult{}, false
	}
	res, ok := r.results[subKey(parentType, parentSlot)]
	switch {
	case ok && res.State == pkgplugin.SubStateDone:
		return pkgplugin.SubResult{}, false
	case ok && res.State == pkgplugin.SubStateFailed:
		return failed(op, fmt.Sprintf("上级子资源 %s/%s 执行失败", parentType, parentSlot)), true
	}
	return pending(op, "", fmt.Sprintf("等待上级子资源 %s/%s 完成", parentType, parentSlot)), true
}

// blockedByRSDelete 删除监听器 / 规则前，其下本轮删除的 RS 须先摘除完成：bk-hcm 拒绝删除仍挂有非零权重后端的监听器与规则。
func (r *policyRun) blockedByRSDelete(op pkgplugin.SubOp) (pkgplugin.SubResult, bool) {
	for _, child := range r.order {
		if child.SubType != subRS || child.Op != pkgplugin.SubOpDelete || !r.isDescendant(child, op) {
			continue
		}
		switch res := r.results[subKey(child.SubType, child.SlotKey)]; res.State {
		case pkgplugin.SubStateDone:
		case pkgplugin.SubStateFailed:
			return failed(op, fmt.Sprintf("后端 %s 摘除失败", child.SlotKey)), true
		default:
			return pending(op, "", "等待后端摘除完成"), true
		}
	}
	return pkgplugin.SubResult{}, false
}

func (r *policyRun) isDescendant(op, ancestor pkgplugin.SubOp) bool {
	for t, s := parentOf(op.SubType, op.SlotKey); t != ""; t, s = parentOf(t, s) {
		if t == ancestor.SubType && s == ancestor.SlotKey {
			return true
		}
	}
	return false
}

// coveredByParentDelete 上级子资源在本轮一并删除时，本项随上级删除完成，不单独调用 bk-hcm；
// RS 除外，须先摘除后才能删除上级监听器 / 规则。
func (r *policyRun) coveredByParentDelete(op pkgplugin.SubOp) bool {
	if op.Op != pkgplugin.SubOpDelete || op.SubType == subRS {
		return false
	}
	parent, ok := r.plan[subKey(parentOf(op.SubType, op.SlotKey))]
	return ok && parent.Op == pkgplugin.SubOpDelete
}

// resolveCovered 被上级删除覆盖的子资源沿用最上层删除操作的结果。
func (r *policyRun) resolveCovered() {
	for _, op := range r.order {
		if !r.coveredByParentDelete(op) {
			continue
		}
		root := op
		for r.coveredByParentDelete(root) {
			root = r.plan[subKey(parentOf(root.SubType, root.SlotKey))]
		}
		res := r.results[subKey(root.SubType, root.SlotKey)]
		r.set(op, pkgplugin.SubResult{
			SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op, State: res.State, Error: res.Error,
		})
	}
}

// ==================== bk-hcm 查找 ====================

// listenerTarget 是定位云上监听器所需的信息。
type listenerTarget struct {
	protocol string
	port     int
	id       string
}

// listenerTarget 从计划项或只读引用中取监听器的协议、端口（平台预占端口优先）与上一轮记录的 listener_id。
func (r *policyRun) listenerTarget(slot string) (listenerTarget, bool) {
	var spec, observed map[string]any
	allocated := 0
	if op, ok := r.plan[subKey(subListener, slot)]; ok {
		spec, observed, allocated = op.Spec, op.Observed, op.AllocValue
		if op.Op == pkgplugin.SubOpDelete {
			spec = op.Applied
		}
	} else if ref, ok := r.refs[subKey(subListener, slot)]; ok {
		spec, observed, allocated = ref.Spec, ref.Observed, ref.AllocValue
	} else {
		return listenerTarget{}, false
	}
	var ls listenerSpec
	_ = decodeSubMap(spec, &ls)
	target := listenerTarget{protocol: ls.Protocol, port: ls.Port}
	if allocated > 0 {
		target.port = allocated
	}
	target.id, _ = observed["listener_id"].(string)
	return target, true
}

// findListener 定位监听器：先按 listener_id，再按「协议 + 端口」且云上名称为平台命名；同端口的外部监听器返回冲突。
// 续查轮的计划只含未完成项，上级监听器不在计划与引用中时按平台命名查找。
func (r *policyRun) findListener(ctx context.Context, slot string) (*hcm.ListenerInfo, error) {
	if !r.listLoaded {
		listeners, err := r.p.hcmClient.ListBizListeners(ctx, r.bizID, r.lb.ID)
		if err != nil {
			return nil, fmt.Errorf("查询 CLB 监听器失败: %w", err)
		}
		r.listeners, r.listLoaded = listeners, true
	}
	target, ok := r.listenerTarget(slot)
	if !ok {
		for i := range r.listeners {
			if r.listeners[i].Name == listenerName(slot) {
				return &r.listeners[i], nil
			}
		}
		return nil, nil
	}
	if target.id != "" {
		for i := range r.listeners {
			if r.listeners[i].ID == target.id {
				return &r.listeners[i], nil
			}
		}
	}
	if target.port == 0 {
		return nil, nil
	}
	for i := range r.listeners {
		lis := &r.listeners[i]
		if lis.Protocol != target.protocol || lis.Port != target.port {
			continue
		}
		if lis.Name != listenerName(slot) {
			return nil, fmt.Errorf("CLB 上已存在非平台创建的监听器 %s（%s:%d），平台不接管，请核查云上配置",
				lis.Name, lis.Protocol, lis.Port)
		}
		return lis, nil
	}
	return nil, nil
}

func (r *policyRun) listRules(ctx context.Context, listenerID string) ([]hcm.ListenerRuleInfo, error) {
	if rules, ok := r.rules[listenerID]; ok {
		return rules, nil
	}
	rules, err := r.p.hcmClient.ListTCloudBizListenerRules(ctx, r.bizID, listenerID)
	if err != nil {
		return nil, fmt.Errorf("查询监听器规则失败: %w", err)
	}
	r.rules[listenerID] = rules
	return rules, nil
}

// findRule 按规则身份键 {listener}/{domain}{path} 查找监听器与规则；监听器不存在时两者均为 nil。
func (r *policyRun) findRule(ctx context.Context, slot string) (*hcm.ListenerInfo, *hcm.ListenerRuleInfo, error) {
	lisSlot := listenerOf(slot)
	rest := strings.TrimPrefix(slot, lisSlot+"/")
	lis, err := r.findListener(ctx, lisSlot)
	if err != nil || lis == nil {
		return nil, nil, err
	}
	rules, err := r.listRules(ctx, lis.ID)
	if err != nil {
		return lis, nil, err
	}
	sep := strings.Index(rest, "/")
	if sep < 0 {
		return lis, nil, nil
	}
	domain, path := rest[:sep], rest[sep:]
	for i := range rules {
		if rules[i].Domain == domain && rules[i].URL == path {
			return lis, &rules[i], nil
		}
	}
	return lis, nil, nil
}

// targetGroupID 返回目标组绑定所在的规则（七层）或监听器（四层）上的目标组 ID；未找到时返回空串。
func (r *policyRun) targetGroupID(ctx context.Context, tgSlot string) (string, error) {
	parentType, parentSlot := parentOf(subTargetGroup, tgSlot)
	if parentType == subListener {
		lis, err := r.findListener(ctx, parentSlot)
		if err != nil || lis == nil {
			return "", err
		}
		return lis.TargetGroupID, nil
	}
	_, rule, err := r.findRule(ctx, parentSlot)
	if err != nil || rule == nil {
		return "", err
	}
	return rule.TargetGroupID, nil
}

func (r *policyRun) targetGroup(ctx context.Context, id string) (*hcm.TargetGroupDetail, error) {
	if tg, ok := r.tgs[id]; ok {
		return tg, nil
	}
	tg, err := r.p.hcmClient.GetTargetGroup(ctx, r.bizID, id)
	if err != nil {
		return nil, fmt.Errorf("查询目标组 %s 失败: %w", id, err)
	}
	r.tgs[id] = tg
	return tg, nil
}

// createTargetGroup 创建空目标组：空目标组绑定监听器 / 规则时 bk-hcm 不产生异步任务，后端由 rs 子资源再添加。
func (r *policyRun) createTargetGroup(
	ctx context.Context,
	slot string,
	spec targetGroupSpec,
	port int,
) (string, error) {
	sum := sha1.Sum([]byte(r.lb.CloudID + "/" + slot)) //nolint:gosec // 仅用于生成稳定名称
	ids, err := r.p.hcmClient.CreateTargetGroup(ctx, r.bizID, &hcm.CreateTargetGroupReq{
		Name:        "bkenv-" + hex.EncodeToString(sum[:])[:12],
		Protocol:    spec.Protocol,
		Port:        port,
		Region:      r.lb.Region,
		CloudVpcID:  r.lb.CloudVpcID,
		Memo:        "bk-env " + slot,
		HealthCheck: spec.HealthCheck,
	})
	if err != nil || len(ids) == 0 {
		return "", fmt.Errorf("创建目标组失败: %v", err)
	}
	r.createdTGs[slot] = true
	return ids[0], nil
}

// discardTargetGroups 尽力删除不再绑定的目标组（bk-hcm 目标组仅为平台侧记录），失败只记日志。
func (r *policyRun) discardTargetGroups(ctx context.Context, ids ...string) {
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == "" })
	if len(ids) == 0 {
		return
	}
	if err := r.p.hcmClient.BatchDeleteTargetGroup(ctx, r.bizID, ids); err != nil {
		r.p.logger.Warn("failed to delete unbound target groups", zap.Strings("ids", ids), zap.Error(err))
	}
}

// ==================== 结果 ====================

func (r *policyRun) set(op pkgplugin.SubOp, res pkgplugin.SubResult) {
	r.results[subKey(op.SubType, op.SlotKey)] = res
}

func (r *policyRun) failAll(msg string) []pkgplugin.SubResult {
	for _, op := range r.order {
		r.set(op, failed(op, msg))
	}
	return r.collect()
}

func (r *policyRun) waitAll(msg string) {
	for _, op := range r.order {
		if _, ok := r.results[subKey(op.SubType, op.SlotKey)]; !ok {
			r.set(op, pending(op, op.Ticket, msg))
		}
	}
}

func (r *policyRun) collect() []pkgplugin.SubResult {
	out := make([]pkgplugin.SubResult, 0, len(r.order))
	for _, op := range r.order {
		out = append(out, r.results[subKey(op.SubType, op.SlotKey)])
	}
	return out
}

func done(op pkgplugin.SubOp, observed map[string]any) pkgplugin.SubResult {
	return pkgplugin.SubResult{
		SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op, State: pkgplugin.SubStateDone, Observed: observed,
	}
}

func pending(op pkgplugin.SubOp, ticket, msg string) pkgplugin.SubResult {
	return pkgplugin.SubResult{
		SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op, State: pkgplugin.SubStatePending, Ticket: ticket, Error: msg,
	}
}

// hcmFailed 将 bk-hcm 变更调用的错误转为结果：CLB 被其他异步任务锁定时保持 pending，下一轮重试。
func hcmFailed(op pkgplugin.SubOp, err error, msg string) pkgplugin.SubResult {
	if hcm.IsResourceProcessing(err) {
		return pending(op, "", "CLB 上有进行中的 bk-hcm 任务，稍后重试")
	}
	return failed(op, fmt.Sprintf("%s: %v", msg, err))
}

func failed(op pkgplugin.SubOp, msg string) pkgplugin.SubResult {
	return pkgplugin.SubResult{
		SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op, State: pkgplugin.SubStateFailed, Error: msg,
	}
}

func subKey(subType, slot string) string {
	return subType + "\x00" + slot
}

// decodeSubMap 将平台回传的子资源配置解码为结构体；空 map 保持零值。
func decodeSubMap(m map[string]any, dst any) error {
	if len(m) == 0 {
		return nil
	}
	return types.ParseConfig(m, dst)
}
