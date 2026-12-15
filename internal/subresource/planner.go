package subresource

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Expander 调用组件插件展开策略。
type Expander interface {
	Expand(ctx context.Context, target plugin.ExpandTarget, req *plugin.ExpandRequest) (*plugin.ExpandResult, error)
}

// SubResourceLister 读取物理宿主组件名下的全部子资源记录。
type SubResourceLister interface {
	ListByParent(ctx context.Context, parentComponentID string) ([]*model.ComponentSubResource, error)
}

// Planner 串联「解析 → 展开 → 校验 → 比对 → 排序」，供确认前预览与任务执行前重算共用。
type Planner struct {
	Expander Expander
	Store    SubResourceLister
}

// Input 是单个组件的规划输入。
type Input struct {
	Instance *model.ComponentInstance
	Template *model.ComponentTemplate
	// Action 为本次插件动作：create / update / delete
	Action string
	// Resolved 为已解析引用的草稿配置（内存工作副本），用于策略展开；为空时取 DesiredConfig
	Resolved map[string]any
	// PluginService 为插件路由目标
	PluginService string
	// Timeout 为展开调用超时（秒）
	Timeout int32
	// HostComponentID 为持有云资源的物理宿主组件 ID；为空时即实例自身
	HostComponentID string
}

// Host 返回物理宿主组件 ID。
func (in Input) Host() string {
	if in.HostComponentID != "" {
		return in.HostComponentID
	}
	return in.Instance.ComponentID
}

// Result 是单个组件的规划结果。
type Result struct {
	BaseOp       string
	ChangedPaths []string
	AppliedSpec  map[string]any
	SubPlan      []plugin.SubOp
	// References 为计划项的上级子资源中本次不变更的部分
	References []plugin.InheritedSub
}

// Context 转换为经 config["_platform"] 传给插件的执行上下文。
func (r *Result) Context() *plugin.PlatformContext {
	if r == nil {
		return nil
	}
	return &plugin.PlatformContext{
		BaseOp:       r.BaseOp,
		AppliedSpec:  r.AppliedSpec,
		ChangedPaths: r.ChangedPaths,
		SubPlan:      r.SubPlan,
		References:   r.References,
	}
}

// Applicable 判断组件是否需要子资源规划：模板声明了策略契约。
func Applicable(tpl *model.ComponentTemplate) bool {
	return tpl != nil && len(tpl.PolicyContracts) > 0
}

// Plan 生成组件的本体操作与子资源计划；模板未声明策略契约时返回 (nil, nil)，保持存量组件行为不变。
//
// 子资源按物理宿主查询整台资源的全部记录，只有本实例归属的记录参与增删改比对；其他归属组件的记录
// 用于拦截身份键与固定端口冲突，物理宿主自有且已生效的记录作为只读继承资源传给插件。
func (p *Planner) Plan(ctx context.Context, in Input) (*Result, error) {
	if in.Instance == nil || !Applicable(in.Template) {
		return nil, nil
	}
	d, err := FromTemplate(in.Template, in.Instance.InstanceType)
	if err != nil {
		return nil, err
	}
	applied, err := DecodeConfig(in.Instance.InputConfig)
	if err != nil {
		return nil, fmt.Errorf("解析生效配置失败: %w", err)
	}
	desired, err := DecodeConfig(in.Instance.DesiredConfig)
	if err != nil {
		return nil, fmt.Errorf("解析草稿配置失败: %w", err)
	}
	if len(in.Instance.DesiredConfig) == 0 {
		desired = applied
	}
	appliedBase, _ := SplitConfig(applied)

	if p.Store == nil {
		return nil, fmt.Errorf("子资源存储未配置")
	}
	owner, host := in.Instance.ComponentID, in.Host()
	rows, err := p.Store.ListByParent(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("读取子资源记录失败: %w", err)
	}
	existing := splitByOwner(rows, owner)

	if in.Action == plugin.BaseOpDelete {
		result := &Result{BaseOp: plugin.BaseOpDelete, AppliedSpec: appliedBase}
		if in.Instance.InstanceType == model.InstanceTypeImported {
			return result, nil
		}
		if result.SubPlan, err = PlanSubResources(d, nil, existing.own); err != nil {
			return nil, err
		}
		if err := existing.checkReferencedDeletes(result.SubPlan); err != nil {
			return nil, err
		}
		existing.annotateClaims(result.SubPlan, nil)
		result.References, err = existing.references(result.SubPlan, host)
		return result, err
	}
	inherited, err := existing.inherited(host, owner)
	if err != nil {
		return nil, err
	}

	baseOp, changed, err := ComputeBaseOp(d.SpecSchema, applied, desired, in.Action)
	if err != nil {
		return nil, err
	}

	resolved := in.Resolved
	if resolved == nil {
		resolved = desired
	}
	resolvedBase, policies := SplitConfig(resolved)
	items, err := d.ResolvePolicies(policies)
	if err != nil {
		return nil, err
	}
	if p.Expander == nil {
		return nil, fmt.Errorf("策略展开器未配置")
	}
	req := &plugin.ExpandRequest{
		InstanceType:       in.Instance.InstanceType,
		TemplateVersion:    in.Template.Version,
		BaseSpec:           resolvedBase,
		Policies:           make([]plugin.ResolvedPolicy, 0, len(items)),
		OwnerComponentID:   owner,
		InheritedResources: inherited,
	}
	for _, it := range items {
		req.Policies = append(req.Policies, plugin.ResolvedPolicy{
			Field: it.contract.GetField(), Key: it.key, Item: it.item,
		})
	}
	expanded, err := p.Expander.Expand(ctx, plugin.ExpandTarget{
		PluginService: in.PluginService,
		Provider:      in.Instance.Provider,
		ComponentType: in.Instance.ComponentType,
		ComponentID:   in.Instance.ComponentID,
		Timeout:       in.Timeout,
	}, req)
	if err != nil {
		return nil, err
	}
	if err := ValidateExpansion(d, items, expanded.Resources, inherited...); err != nil {
		return nil, err
	}
	if err := existing.checkConflicts(expanded.Resources); err != nil {
		return nil, err
	}
	subPlan, err := PlanSubResources(d, expanded.Resources, existing.own)
	if err != nil {
		return nil, err
	}
	if err := existing.checkReferencedDeletes(subPlan); err != nil {
		return nil, err
	}
	existing.annotateClaims(subPlan, expanded.Resources)
	references, err := existing.references(subPlan, host)
	if err != nil {
		return nil, err
	}
	return &Result{
		BaseOp: baseOp, ChangedPaths: changed, AppliedSpec: appliedBase, SubPlan: subPlan, References: references,
	}, nil
}
