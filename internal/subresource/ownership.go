package subresource

import (
	"fmt"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ConflictError 表示期望子资源与物理宿主上其他归属组件的子资源冲突，Conflicts 列出冲突资源与占用方。
type ConflictError struct {
	Reason    string
	Conflicts []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("子资源冲突：%s：%s", e.Reason, strings.Join(e.Conflicts, "、"))
}

// hostRows 是物理宿主名下的全部子资源，按当前实例是否为策略归属组件拆分。
type hostRows struct {
	own    []*model.ComponentSubResource
	others []*model.ComponentSubResource
}

func splitByOwner(rows []*model.ComponentSubResource, owner string) hostRows {
	var h hostRows
	for _, row := range rows {
		if row.Owner() == owner {
			h.own = append(h.own, row)
		} else {
			h.others = append(h.others, row)
		}
	}
	return h
}

// inherited 返回物理宿主自有且已生效的子资源，供其他归属组件只读引用；物理宿主为自身时无继承。
func (h hostRows) inherited(host, owner string) ([]plugin.InheritedSub, error) {
	if host == owner {
		return nil, nil
	}
	var out []plugin.InheritedSub
	for _, row := range h.others {
		if row.Owner() != host || row.Status != model.SubResourceStatusRunning {
			continue
		}
		sub, err := readOnlySub(row)
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

// references 沿父子关系向上收集计划项引用、但本次不在计划内的上级子资源（本归属记录或物理宿主公共记录）。
// 新建项按 ParentType/ParentKey 定位上级，其余项按自身记录的 ParentSubID 定位。
func (h hostRows) references(ops []plugin.SubOp, host string) ([]plugin.InheritedSub, error) {
	byKey := make(map[string]*model.ComponentSubResource, len(h.own))
	byID := make(map[string]*model.ComponentSubResource, len(h.own))
	index := func(row *model.ComponentSubResource) {
		byKey[subResourceKey(row.SubType, row.SlotKey)] = row
		if row.ID != "" {
			byID[row.ID] = row
		}
	}
	for _, row := range h.own {
		index(row)
	}
	for _, row := range h.others {
		if row.Owner() == host {
			index(row)
		}
	}
	planned := make(map[string]struct{}, len(ops))
	for _, op := range ops {
		planned[subResourceKey(op.SubType, op.SlotKey)] = struct{}{}
	}

	var out []plugin.InheritedSub
	added := map[string]struct{}{}
	for _, op := range ops {
		var parent *model.ComponentSubResource
		if op.ParentType != "" {
			parent = byKey[subResourceKey(op.ParentType, op.ParentKey)]
		} else if row := byKey[subResourceKey(op.SubType, op.SlotKey)]; row != nil {
			parent = byID[row.ParentSubID]
		}
		for parent != nil {
			key := subResourceKey(parent.SubType, parent.SlotKey)
			if _, inPlan := planned[key]; inPlan {
				break
			}
			if _, done := added[key]; !done {
				sub, err := readOnlySub(parent)
				if err != nil {
					return nil, err
				}
				out = append(out, sub)
				added[key] = struct{}{}
			}
			parent = byID[parent.ParentSubID]
		}
	}
	return out, nil
}

func readOnlySub(row *model.ComponentSubResource) (plugin.InheritedSub, error) {
	spec, observed, _, err := decodeRow(row)
	if err != nil {
		return plugin.InheritedSub{}, err
	}
	sub := plugin.InheritedSub{
		SubType: row.SubType, SlotKey: row.SlotKey, PolicyKey: row.PolicyKey, Spec: spec, Observed: observed,
	}
	if row.AllocValue != nil {
		sub.AllocValue = *row.AllocValue
	}
	return sub, nil
}

// checkConflicts 拦截期望子资源与其他归属组件的冲突：同一身份键已被占用，或指定值在同一分配池内已被占用。
// 由平台分配的值在执行前预占，规划阶段不判定。
func (h hostRows) checkConflicts(desired []plugin.DesiredSub) error {
	bySlot := make(map[string]*model.ComponentSubResource, len(h.others))
	byValue := make(map[string]*model.ComponentSubResource)
	for _, row := range h.others {
		bySlot[subResourceKey(row.SubType, row.SlotKey)] = row
		if row.AllocValue != nil {
			byValue[allocKey(row.AllocPool, *row.AllocValue)] = row
		}
	}
	var conflicts []string
	for _, s := range desired {
		ident := subIdent(s.SubType, s.SlotKey)
		if row, ok := bySlot[subResourceKey(s.SubType, s.SlotKey)]; ok {
			conflicts = append(conflicts, fmt.Sprintf("%s 已被组件 %s 占用", ident, row.Owner()))
			continue
		}
		if s.Claim == nil || s.Claim.Value == 0 {
			continue
		}
		key := allocKey(s.Claim.Pool, s.Claim.Value)
		if row, ok := byValue[key]; ok {
			conflicts = append(conflicts, fmt.Sprintf("%s 申请的 %s 已被组件 %s 的 %s 占用",
				ident, key, row.Owner(), subIdent(row.SubType, row.SlotKey)))
		}
	}
	if len(conflicts) > 0 {
		return &ConflictError{Reason: "与物理宿主上其他组件的子资源冲突", Conflicts: conflicts}
	}
	return nil
}

// checkReferencedDeletes 拒绝删除仍被其他归属组件子资源挂靠的子资源，如仍有环境规则挂载的公共七层监听器。
func (h hostRows) checkReferencedDeletes(ops []plugin.SubOp) error {
	ownByKey := make(map[string]*model.ComponentSubResource, len(h.own))
	for _, row := range h.own {
		ownByKey[subResourceKey(row.SubType, row.SlotKey)] = row
	}
	dependents := make(map[string][]string)
	for _, row := range h.others {
		if row.ParentSubID != "" {
			dependents[row.ParentSubID] = append(dependents[row.ParentSubID], row.Owner())
		}
	}
	var conflicts []string
	for _, op := range ops {
		if op.Op != plugin.SubOpDelete {
			continue
		}
		row := ownByKey[subResourceKey(op.SubType, op.SlotKey)]
		if row == nil || len(dependents[row.ID]) == 0 {
			continue
		}
		conflicts = append(conflicts, fmt.Sprintf("%s 仍被组件 %s 引用",
			subIdent(op.SubType, op.SlotKey), strings.Join(uniqueStrings(dependents[row.ID]), "、")))
	}
	if len(conflicts) > 0 {
		return &ConflictError{Reason: "子资源仍被其他组件引用，不能删除", Conflicts: conflicts}
	}
	return nil
}

// annotateClaims 将独占值需求与已预占值带入计划：Claim 取自本次展开，AllocValue 取自本归属已有记录。
func (h hostRows) annotateClaims(ops []plugin.SubOp, desired []plugin.DesiredSub) {
	claims := make(map[string]*plugin.Claim, len(desired))
	for _, s := range desired {
		if s.Claim != nil {
			claims[subResourceKey(s.SubType, s.SlotKey)] = s.Claim
		}
	}
	allocated := make(map[string]int)
	for _, row := range h.own {
		if row.AllocValue != nil {
			allocated[subResourceKey(row.SubType, row.SlotKey)] = *row.AllocValue
		}
	}
	for i := range ops {
		key := subResourceKey(ops[i].SubType, ops[i].SlotKey)
		ops[i].Claim = claims[key]
		ops[i].AllocValue = allocated[key]
	}
}

func inheritedKeys(inherited []plugin.InheritedSub) map[string]struct{} {
	keys := make(map[string]struct{}, len(inherited))
	for _, s := range inherited {
		keys[subResourceKey(s.SubType, s.SlotKey)] = struct{}{}
	}
	return keys
}

func allocKey(pool string, value int) string {
	return fmt.Sprintf("%s:%d", pool, value)
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
