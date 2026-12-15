package action

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

const errMissingSubResult = "插件未返回该子资源的执行结果"

// subResourceOutcome 是 SubPlan 中一项操作与其执行结果的配对。
type subResourceOutcome struct {
	op     plugin.SubOp
	result plugin.SubResult
}

func (o subResourceOutcome) succeeded() bool {
	return o.result.State == plugin.SubStateDone
}

func (o subResourceOutcome) summary() string {
	ident := o.op.SubType + "/" + o.op.SlotKey
	switch o.result.State {
	case plugin.SubStatePending:
		return fmt.Sprintf("%s 外部工单进行中（%s）", ident, o.result.Ticket)
	case plugin.SubStateFailed:
		return fmt.Sprintf("%s 执行失败：%s", ident, o.result.Error)
	default:
		return fmt.Sprintf("%s 返回未知状态 %q", ident, o.result.State)
	}
}

func subResourceKey(subType, slotKey string) string {
	return subType + "\x00" + slotKey
}

// WithSubResourceStore 注入子资源表存储；未注入时仍按子资源结果判定成功门槛，但不落库。
func (a *ComponentInstanceAction) WithSubResourceStore(
	store componentstore.ComponentSubResourceStore,
) *ComponentInstanceAction {
	a.subResourceStore = store
	return a
}

// WithTemplateStore 注入组件模板存储，用于读取策略契约并在执行前重算子资源计划。
func (a *ComponentInstanceAction) WithTemplateStore(
	store componentstore.ComponentTemplateStore,
) *ComponentInstanceAction {
	a.templateStore = store
	return a
}

// WithExpander 覆盖策略展开器；未设置时经插件客户端调用 _expand_sub_resources。
func (a *ComponentInstanceAction) WithExpander(expander subresource.Expander) *ComponentInstanceAction {
	a.expander = expander
	return a
}

// WithSecretCipher 注入策略 x-secret 字段解密服务。
func (a *ComponentInstanceAction) WithSecretCipher(cipher subresource.SecretCipher) *ComponentInstanceAction {
	a.secretCipher = cipher
	return a
}

// WithHostLocker 注入物理宿主级锁；未注入时不串行化同一宿主上的执行。
func (a *ComponentInstanceAction) WithHostLocker(locker lock.Locker) *ComponentInstanceAction {
	a.hostLocker = locker
	return a
}

// hostLockKeyPrefix 是物理宿主级锁的键前缀，空间级与环境级组件操作同一宿主时共用同一把锁。
const hostLockKeyPrefix = "sub-resource-host/"

// lockSubResourceHost 为声明了策略契约的组件按物理宿主加锁：外部系统（如 bk-hcm）不允许对同一台资源并发执行异步任务，
// 锁覆盖「规划与预占 → 提交外部操作 → 轮询 → 写回」。等锁期间任务排队，等待时间计入步骤超时。
func (a *ComponentInstanceAction) lockSubResourceHost(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
) (func(), error) {
	noop := func() {}
	if a.hostLocker == nil || a.templateStore == nil || inst == nil {
		return noop, nil
	}
	tpl, err := a.templateStore.GetByTemplateID(ctx.Context(), inst.TemplateID)
	if err != nil || !subresource.Applicable(tpl) {
		return noop, nil
	}
	key := hostLockKeyPrefix + subResourceHost(inst)
	if a.logger != nil {
		a.logger.Info("Waiting for sub resource host lock",
			zap.String("component_id", inst.ComponentID), zap.String("key", key))
	}
	unlock, err := a.hostLocker.Lock(ctx.Context(), key)
	if err != nil {
		return nil, fmt.Errorf("获取物理宿主锁 %s 失败：%w", key, err)
	}
	return unlock, nil
}

// planSubResources 在调用插件前，以本次任务解析后的配置重新展开策略并与子资源表比对，
// 将本体操作与 SubPlan 经 config["_platform"] 传给插件。模板未声明策略契约时不做任何处理。
func (a *ComponentInstanceAction) planSubResources(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
) error {
	if inst == nil || a.templateStore == nil {
		return nil
	}
	if _, planned := p.Config[plugin.ConfigKeyPlatform]; planned {
		return nil
	}
	switch p.Action {
	case ActionCreate, ActionUpdate, ActionDelete:
	default:
		return nil
	}
	result, err := a.computeSubResourcePlan(ctx, inst, p, p.Action)
	if err != nil || result == nil {
		return err
	}
	if err := attachPlatformContext(p, result); err != nil {
		return err
	}
	if a.logger != nil {
		a.logger.Info("Sub resource plan computed",
			zap.String("component_id", p.ComponentID),
			zap.String("base_op", result.BaseOp),
			zap.Int("sub_ops", len(result.SubPlan)),
		)
	}
	return nil
}

// replanUnchangedComponent 处理无草稿变化但声明了策略的组件：以生效配置和本次任务上游输出重新展开并比对，
// 子资源有差异时转为 update（本体 BaseOp=none）执行，无差异返回 false 由调用方跳过插件调用。
// 典型场景是上游应用本次换机后，引用其运行端点的 CLB 规则需要刷新后端。
func (a *ComponentInstanceAction) replanUnchangedComponent(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
) (bool, error) {
	if a.subResourceStore == nil || len(inst.InputConfig) == 0 {
		return false, nil
	}
	if p.Config == nil {
		p.Config = map[string]any{}
	}
	result, err := a.computeSubResourcePlan(ctx, inst, p, ActionUpdate)
	if err != nil || result == nil || len(result.SubPlan) == 0 {
		return false, err
	}
	if err := attachPlatformContext(p, result); err != nil {
		return false, err
	}
	p.Action = ActionUpdate
	if a.logger != nil {
		a.logger.Info("Unchanged component has sub resource changes, executing update",
			zap.String("component_id", p.ComponentID),
			zap.Int("sub_ops", len(result.SubPlan)),
		)
	}
	return true, nil
}

// computeSubResourcePlan 以本次任务解析后的配置展开策略并与子资源表比对；模板未声明策略契约时返回 (nil, nil)。
func (a *ComponentInstanceAction) computeSubResourcePlan(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	action string,
) (*subresource.Result, error) {
	if a.templateStore == nil {
		return nil, nil
	}
	tpl, err := a.templateStore.GetByTemplateID(ctx.Context(), inst.TemplateID)
	if err != nil || !subresource.Applicable(tpl) {
		return nil, nil
	}
	if a.subResourceStore == nil {
		return nil, errors.New("组件声明了策略契约，但未配置子资源存储")
	}
	expander := a.expander
	if expander == nil {
		expander = plugin.ClientExpander{Client: a.pluginClient}
	}
	planner := &subresource.Planner{Expander: expander, Store: a.subResourceStore}
	result, err := planner.Plan(ctx.Context(), subresource.Input{
		Instance: inst, Template: tpl, Action: action, Resolved: p.Config,
		PluginService: p.PluginService, Timeout: p.Timeout, HostComponentID: subResourceHost(inst),
	})
	if err != nil {
		return nil, fmt.Errorf("子资源规划失败：%w", err)
	}
	if err := reserveClaims(persistContext(ctx), a.subResourceStore, inst, result.SubPlan); err != nil {
		return nil, fmt.Errorf("子资源预占失败：%w", err)
	}
	return result, nil
}

// subResourceHost 返回组件子资源所在的物理宿主组件 ID：环境引用实例为其绑定的空间级公共组件，其余为自身。
func subResourceHost(inst *storemodel.ComponentInstance) string {
	if inst.IsReference() && inst.SourceComponentID != "" {
		return inst.SourceComponentID
	}
	return inst.ComponentID
}

// mergeReferenceSource 将环境引用实例所绑定空间级公共组件的基础配置与输出平铺合并到插件配置：
// 插件据此定位共享资源（如 CLB 实例 ID、业务 ID），策略展开读取其默认端口池。同名字段以源组件为准，
// 源组件的策略与状态输出不合并。
func (a *ComponentInstanceAction) mergeReferenceSource(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
) error {
	if inst == nil || !inst.IsReference() {
		return nil
	}
	if inst.SourceComponentID == "" {
		return fmt.Errorf("环境引用实例 %s 未绑定空间级公共组件", inst.ComponentID)
	}
	source, err := a.componentStore.GetByComponentID(ctx.Context(), inst.SourceComponentID)
	if err != nil || source == nil {
		return fmt.Errorf("读取环境引用实例绑定的空间级公共组件 %s 失败：%v", inst.SourceComponentID, err)
	}
	config, err := subresource.DecodeConfig(source.InputConfig)
	if err != nil {
		return fmt.Errorf("解析空间级公共组件 %s 的配置失败：%w", source.ComponentID, err)
	}
	outputs, err := subresource.DecodeConfig(source.OutputValues)
	if err != nil {
		return fmt.Errorf("解析空间级公共组件 %s 的输出失败：%w", source.ComponentID, err)
	}
	if p.Config == nil {
		p.Config = map[string]any{}
	}
	base, _ := subresource.SplitConfig(config)
	maps.Copy(p.Config, base)
	for k, v := range outputs {
		if k != subresource.ConfigKeyPolicies && k != referenceSkippedOutputStatus {
			p.Config[k] = v
		}
	}
	return nil
}

// referenceSkippedOutputStatus 是源组件自身的状态输出，不代表引用实例的状态。
const referenceSkippedOutputStatus = "status"

// subResourceOwnership 返回写回子资源时使用的物理宿主与策略归属组件 ID；未加载实例时均取任务参数中的组件 ID。
func subResourceOwnership(inst *storemodel.ComponentInstance, p *ComponentInstanceParams) (host, owner string) {
	if inst == nil {
		return p.ComponentID, p.ComponentID
	}
	return subResourceHost(inst), inst.ComponentID
}

// reserveClaims 在调用插件前为待新建且声明了独占值需求的子资源写入预占记录，并将分配结果回填到计划中。
// 唯一性由子资源表的 (parent_component_id, alloc_pool, alloc_value) 唯一索引保证；
// 已有预占记录（上次创建未完成）的子资源沿用原值。
func reserveClaims(
	ctx context.Context,
	store componentstore.ComponentSubResourceStore,
	inst *storemodel.ComponentInstance,
	plan []plugin.SubOp,
) error {
	for i := range plan {
		op := &plan[i]
		if op.Op != plugin.SubOpCreate || op.Claim == nil || op.AllocValue > 0 {
			continue
		}
		row := &storemodel.ComponentSubResource{
			ParentComponentID: subResourceHost(inst),
			OwnerComponentID:  inst.ComponentID,
			SubType:           op.SubType,
			SlotKey:           op.SlotKey,
			PolicyKey:         op.PolicyKey,
			AllocPool:         op.Claim.Pool,
			Status:            storemodel.SubResourceStatusCreating,
		}
		var err error
		if op.Claim.Value > 0 {
			err = store.ReserveFixed(ctx, row, op.Claim.Value)
		} else {
			err = store.Reserve(ctx, row, op.Claim.Min, op.Claim.Max)
		}
		if err != nil {
			return fmt.Errorf("%s/%s: %w", op.SubType, op.SlotKey, err)
		}
		op.AllocValue = *row.AllocValue
	}
	return nil
}

// attachPlatformContext 将计划写入 config["_platform"]，并从配置中移除 policies。
func attachPlatformContext(p *ComponentInstanceParams, result *subresource.Result) error {
	encoded, err := toMap(result.Context())
	if err != nil {
		return fmt.Errorf("编码执行上下文失败：%w", err)
	}
	p.Config[plugin.ConfigKeyPlatform] = encoded
	delete(p.Config, subresource.ConfigKeyPolicies)
	return nil
}

// matchSubResults 按 SubPlan 顺序为每项操作配对执行结果：缺失结果视为失败，计划外结果被忽略并返回其标识。
func matchSubResults(plan []plugin.SubOp, results []plugin.SubResult) ([]subResourceOutcome, []string) {
	byKey := make(map[string]plugin.SubResult, len(results))
	for _, r := range results {
		byKey[subResourceKey(r.SubType, r.SlotKey)] = r
	}

	outcomes := make([]subResourceOutcome, 0, len(plan))
	planned := make(map[string]struct{}, len(plan))
	for _, op := range plan {
		key := subResourceKey(op.SubType, op.SlotKey)
		planned[key] = struct{}{}
		result, ok := byKey[key]
		if !ok {
			result = plugin.SubResult{
				SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op,
				State: plugin.SubStateFailed, Error: errMissingSubResult,
			}
		}
		outcomes = append(outcomes, subResourceOutcome{op: op, result: result})
	}

	var ignored []string
	for _, r := range results {
		if _, ok := planned[subResourceKey(r.SubType, r.SlotKey)]; !ok {
			ignored = append(ignored, r.SubType+"/"+r.SlotKey)
		}
	}
	return outcomes, ignored
}

// applySubResourceResults 消费插件输出中的 _sub_results：写回子资源表，并在任一子资源未成功时
// 让父组件失败（持久化本体检查点、标记 failed、返回错误以阻断 RunAfter 提升 InputConfig 与下游）。
// 未携带 _platform.sub_plan 且未返回 _sub_results 的存量组件直接跳过。
func (a *ComponentInstanceAction) applySubResourceResults(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	resp *plugin.ExecuteComponentResponse,
) error {
	results, reported, err := plugin.TakeSubResults(resp.Output)
	if err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return err
	}
	platformCtx, err := plugin.PlatformContextFromConfig(p.Config)
	if err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return err
	}
	var plan []plugin.SubOp
	if platformCtx != nil {
		plan = platformCtx.SubPlan
	}
	if !reported && len(plan) == 0 {
		return a.clearSubResourcesAfterDelete(ctx, inst, p, platformCtx)
	}

	outcomes, ignored := matchSubResults(plan, results)
	if len(ignored) > 0 && a.logger != nil {
		a.logger.Warn("Ignored sub results not present in sub plan",
			zap.String("component_id", p.ComponentID),
			zap.Strings("sub_resources", ignored),
		)
	}

	if a.subResourceStore != nil {
		host, owner := subResourceOwnership(inst, p)
		if err := persistSubResourceOutcomes(
			persistContext(ctx), a.subResourceStore, host, owner, outcomes, time.Now(),
		); err != nil {
			reason := fmt.Sprintf("子资源结果写回失败：%v", err)
			a.markFailed(ctx, inst, p.ComponentID, reason)
			return errors.New(reason)
		}
	} else if a.logger != nil {
		a.logger.Warn("No subResourceStore configured, skipping sub resource persistence",
			zap.String("component_id", p.ComponentID),
		)
	}

	if err := mergePolicyOutputsIntoResponse(inst, resp, outcomes, time.Now()); err != nil {
		reason := fmt.Sprintf("策略输出写回失败：%v", err)
		a.markFailed(ctx, inst, p.ComponentID, reason)
		return errors.New(reason)
	}

	var failures []string
	for _, o := range outcomes {
		if !o.succeeded() {
			failures = append(failures, o.summary())
		}
	}
	if len(failures) == 0 {
		return a.clearSubResourcesAfterDelete(ctx, inst, p, platformCtx)
	}

	reason := fmt.Sprintf("子资源未全部成功（%d/%d）：%s", len(failures), len(outcomes), strings.Join(failures, "；"))
	a.persistPartialOutput(ctx, inst, p, resp)
	a.markFailed(ctx, inst, p.ComponentID, reason)
	return errors.New(reason)
}

// clearSubResourcesAfterDelete 在父组件删除成功后清理其归属的子资源记录；纳管组件删除时不调用外部接口，
// 也只依赖这里清理平台记录。仅对平台规划过的组件（携带 _platform）生效。
func (a *ComponentInstanceAction) clearSubResourcesAfterDelete(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	platformCtx *plugin.PlatformContext,
) error {
	if platformCtx == nil || p.Action != ActionDelete || a.subResourceStore == nil {
		return nil
	}
	host, owner := subResourceOwnership(inst, p)
	if err := a.subResourceStore.DeleteByOwner(persistContext(ctx), host, owner); err != nil {
		reason := fmt.Sprintf("清理子资源记录失败：%v", err)
		a.markFailed(ctx, inst, p.ComponentID, reason)
		return errors.New(reason)
	}
	return nil
}

// persistSubResourceOutcomes 按 SubPlan 顺序写回子资源表。SubPlan 新建自上而下排序，
// 因此同一批次内上级子资源总是先于下级落库，可直接解析 ParentSubID。
func persistSubResourceOutcomes(
	ctx context.Context,
	store componentstore.ComponentSubResourceStore,
	parentComponentID, ownerComponentID string,
	outcomes []subResourceOutcome,
	now time.Time,
) error {
	ids := make(map[string]string)
	for _, o := range outcomes {
		existing, err := store.GetBySlot(ctx, parentComponentID, o.op.SubType, o.op.SlotKey)
		if err != nil {
			return fmt.Errorf("get %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
		}

		if (o.result.State == plugin.SubStateDone && o.op.Op == plugin.SubOpDelete) || releasesReservedClaim(o, existing) {
			if existing != nil {
				if err := store.Delete(ctx, existing.ID); err != nil {
					return fmt.Errorf("delete %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
				}
			}
			continue
		}

		row := existing
		if row == nil {
			row = &storemodel.ComponentSubResource{
				ParentComponentID: parentComponentID,
				OwnerComponentID:  ownerComponentID,
				SubType:           o.op.SubType,
				SlotKey:           o.op.SlotKey,
			}
		}
		row.PolicyKey = o.op.PolicyKey
		parentSubID, err := resolveParentSubID(ctx, store, parentComponentID, o.op, ids)
		if err != nil {
			return err
		}
		row.ParentSubID = parentSubID
		if err := applySubResultToRow(row, o, now); err != nil {
			return err
		}

		if existing == nil {
			err = store.Create(ctx, row)
		} else {
			err = store.Update(ctx, row)
		}
		if err != nil {
			return fmt.Errorf("save %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
		}
		ids[subResourceKey(row.SubType, row.SlotKey)] = row.ID
	}
	return nil
}

// releasesReservedClaim 判断是否释放预占值：首次创建被插件明确判定失败，且该记录从未创建成功。
// 结果未知（插件未回报）或进行中时保留记录，重试沿用同一值。
func releasesReservedClaim(o subResourceOutcome, existing *storemodel.ComponentSubResource) bool {
	return existing != nil && existing.AllocValue != nil && len(existing.Spec) == 0 &&
		o.op.Op == plugin.SubOpCreate && o.result.State == plugin.SubStateFailed &&
		o.result.Error != errMissingSubResult
}

func resolveParentSubID(
	ctx context.Context,
	store componentstore.ComponentSubResourceStore,
	parentComponentID string,
	op plugin.SubOp,
	ids map[string]string,
) (string, error) {
	if op.ParentType == "" || op.ParentKey == "" {
		return "", nil
	}
	if id, ok := ids[subResourceKey(op.ParentType, op.ParentKey)]; ok {
		return id, nil
	}
	parent, err := store.GetBySlot(ctx, parentComponentID, op.ParentType, op.ParentKey)
	if err != nil {
		return "", fmt.Errorf("get parent %s/%s: %w", op.ParentType, op.ParentKey, err)
	}
	if parent == nil {
		return "", nil
	}
	return parent.ID, nil
}

// applySubResultToRow 按执行状态更新子资源行：
//   - done：Spec 更新为本次目标配置并作为新的比对基准，Status=running，清空 Pending；
//   - pending：记录工单，Spec 保持上次成功值（首次创建为空）；
//   - failed / 未知状态：保留原 Spec，Status=failed，记录错误。
func applySubResultToRow(row *storemodel.ComponentSubResource, o subResourceOutcome, now time.Time) error {
	if len(o.result.Observed) > 0 {
		observed, err := json.Marshal(o.result.Observed)
		if err != nil {
			return fmt.Errorf("marshal observed of %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
		}
		row.Observed = observed
	}

	switch o.result.State {
	case plugin.SubStateDone:
		spec := o.op.Spec
		if spec == nil {
			spec = map[string]any{}
		}
		data, err := json.Marshal(spec)
		if err != nil {
			return fmt.Errorf("marshal spec of %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
		}
		row.Spec = data
		row.Status = storemodel.SubResourceStatusRunning
		row.Pending = nil
		row.StatusMessage = ""
	case plugin.SubStatePending:
		pending := storemodel.SubResourcePending{
			Op: o.op.Op, Ticket: o.result.Ticket, Spec: o.op.Spec, StartedAt: now,
		}
		if prev := decodeSubResourcePending(row.Pending); prev != nil && prev.Ticket == pending.Ticket {
			pending.StartedAt = prev.StartedAt
		}
		data, err := json.Marshal(pending)
		if err != nil {
			return fmt.Errorf("marshal pending of %s/%s: %w", o.op.SubType, o.op.SlotKey, err)
		}
		row.Pending = data
		row.Status = pendingSubResourceStatus(o.op.Op)
		row.StatusMessage = ""
	default:
		row.Status = storemodel.SubResourceStatusFailed
		row.Pending = nil
		row.StatusMessage = o.result.Error
		if o.result.State != plugin.SubStateFailed {
			row.StatusMessage = fmt.Sprintf("未知执行状态 %q", o.result.State)
		}
	}
	return nil
}

func pendingSubResourceStatus(op string) string {
	switch op {
	case plugin.SubOpCreate:
		return storemodel.SubResourceStatusCreating
	case plugin.SubOpDelete:
		return storemodel.SubResourceStatusDeleting
	default:
		return storemodel.SubResourceStatusUpdating
	}
}

func decodeSubResourcePending(raw storemodel.JSON) *storemodel.SubResourcePending {
	if len(raw) == 0 {
		return nil
	}
	var p storemodel.SubResourcePending
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil
	}
	return &p
}

// secretCipherHint 提示解密失败的常见配置原因。
const secretCipherHint = "（请确认 task-server 与 environment-server 的 encrypt 配置一致，且不是 simple）"

// pluginRequestConfig 构造插件请求配置，在副本中解密 _platform.sub_plan 的密文字段。
func (a *ComponentInstanceAction) pluginRequestConfig(config map[string]any) (*structpb.Struct, error) {
	if _, ok := config[plugin.ConfigKeyPlatform]; !ok {
		return structpb.NewStruct(config)
	}
	platformCtx, err := plugin.PlatformContextFromConfig(config)
	if err != nil {
		return nil, err
	}
	revealed, err := a.revealedPlatformValue(platformCtx)
	if err != nil {
		return nil, err
	}
	reqConfig := maps.Clone(config)
	reqConfig[plugin.ConfigKeyPlatform] = revealed
	return structpb.NewStruct(reqConfig)
}

// revealedPlatformValue 解密并返回插件请求的 _platform 结构。
func (a *ComponentInstanceAction) revealedPlatformValue(platformCtx *plugin.PlatformContext) (map[string]any, error) {
	revealed, err := subresource.RevealPlatformContext(platformCtx, a.secretCipher)
	if err != nil {
		return nil, fmt.Errorf("解密子资源敏感字段失败：%w%s", err, secretCipherHint)
	}
	encoded, err := toMap(revealed)
	if err != nil {
		return nil, fmt.Errorf("编码执行上下文失败：%w", err)
	}
	return encoded, nil
}
