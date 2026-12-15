package subresource

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ExpansionError 表示插件展开结果不合法，Conflicts 列出冲突项。
type ExpansionError struct {
	Reason    string
	Conflicts []string
}

func (e *ExpansionError) Error() string {
	if len(e.Conflicts) == 0 {
		return "插件展开结果不合法：" + e.Reason
	}
	return fmt.Sprintf("插件展开结果不合法：%s：%s", e.Reason, strings.Join(e.Conflicts, "、"))
}

func subIdent(subType, slotKey string) string {
	return subType + "/" + slotKey
}

// ValidateExpansion 校验插件返回的期望子资源集合：
//   - (sub_type, slot_key) 唯一；
//   - sub_type 已在模板中声明，且属于来源策略契约声明展开的子资源类型；
//   - policy_key 必须来自本次提交的策略条目；
//   - 上级引用指向本次结果或物理宿主继承资源中存在的子资源，且上级类型在 parentTypes 中声明；
//     未声明上级类型的子资源不得携带上级引用。
func ValidateExpansion(
	d *Declarations,
	items []resolvedItem,
	subs []plugin.DesiredSub,
	inherited ...plugin.InheritedSub,
) error {
	contractByKey := make(map[string]string, len(items))
	for _, it := range items {
		contractByKey[it.key] = it.contract.GetField()
	}
	parents := inheritedKeys(inherited)
	seen := make(map[string]struct{}, len(subs))
	var dups []string
	for _, s := range subs {
		key := subResourceKey(s.SubType, s.SlotKey)
		if _, ok := seen[key]; ok {
			dups = append(dups, subIdent(s.SubType, s.SlotKey))
		}
		seen[key] = struct{}{}
	}
	if len(dups) > 0 {
		return &ExpansionError{Reason: "(sub_type, slot_key) 重复", Conflicts: dups}
	}

	for _, s := range subs {
		ident := subIdent(s.SubType, s.SlotKey)
		if s.SubType == "" || s.SlotKey == "" {
			return &ExpansionError{Reason: "sub_type 与 slot_key 不能为空", Conflicts: []string{ident}}
		}
		def, ok := d.SubTypes[s.SubType]
		if !ok {
			return &ExpansionError{Reason: "子资源类型未在模板中声明", Conflicts: []string{ident}}
		}
		field, ok := contractByKey[s.PolicyKey]
		if !ok {
			return &ExpansionError{
				Reason: fmt.Sprintf("policy_key %q 不是本次提交的策略条目", s.PolicyKey), Conflicts: []string{ident},
			}
		}
		if !slices.Contains(d.Contract(field).GetSubResourceTypes(), s.SubType) {
			return &ExpansionError{
				Reason: fmt.Sprintf("策略 %s 未声明展开子资源类型 %s", field, s.SubType), Conflicts: []string{ident},
			}
		}
		if s.ParentType == "" && s.ParentKey == "" {
			if len(def.GetParentTypes()) > 0 {
				return &ExpansionError{Reason: "子资源缺少上级引用", Conflicts: []string{ident}}
			}
			continue
		}
		if !slices.Contains(def.GetParentTypes(), s.ParentType) {
			return &ExpansionError{
				Reason: fmt.Sprintf("上级类型 %q 未在 parentTypes 中声明", s.ParentType), Conflicts: []string{ident},
			}
		}
		parentKey := subResourceKey(s.ParentType, s.ParentKey)
		_, inResult := seen[parentKey]
		if _, inHost := parents[parentKey]; !inResult && !inHost {
			return &ExpansionError{
				Reason:    fmt.Sprintf("上级子资源 %s 不在展开结果中", subIdent(s.ParentType, s.ParentKey)),
				Conflicts: []string{ident},
			}
		}
	}
	return nil
}

// ComputeBaseOp 比较草稿与生效配置的基础部分，按 specSchema 的 x-update 注解得出本体操作。
// action 为 create / delete 时直接返回对应操作；observed 字段不参与比较；immutable 字段变化返回错误。
func ComputeBaseOp(schema map[string]any, applied, desired map[string]any, action string) (string, []string, error) {
	switch action {
	case plugin.BaseOpCreate:
		return plugin.BaseOpCreate, nil, nil
	case plugin.BaseOpDelete:
		return plugin.BaseOpDelete, nil, nil
	}
	appliedBase, _ := SplitConfig(applied)
	desiredBase, _ := SplitConfig(desired)
	changed, recreate, err := diffBySchema("inputConfig", schema, appliedBase, desiredBase)
	if err != nil {
		return "", nil, err
	}
	switch {
	case len(changed) == 0:
		return plugin.BaseOpNone, nil, nil
	case recreate:
		return plugin.BaseOpRecreate, changed, nil
	default:
		return plugin.BaseOpUpdate, changed, nil
	}
}

// PlanSubResources 以子资源表中的 Spec 为唯一基准，与期望集合按 (sub_type, slot_key) 比对生成 SubPlan：
//   - 表中无记录或从未成功（Spec 为空）→ create；
//   - Spec 一致 → 跳过；不一致 → 变化字段含 x-update: recreate 时 recreate，否则 update；immutable 字段变化返回错误；
//   - 表中有记录而本次不再需要 → delete。
//
// 排序：先按层级自下而上删除，再按层级自上而下新建/更新；同层按 (sub_type, slot_key) 稳定排序。
func PlanSubResources(
	d *Declarations,
	desired []plugin.DesiredSub,
	existing []*model.ComponentSubResource,
) ([]plugin.SubOp, error) {
	byKey := make(map[string]*model.ComponentSubResource, len(existing))
	for _, row := range existing {
		byKey[subResourceKey(row.SubType, row.SlotKey)] = row
	}

	var upserts, deletes []plugin.SubOp
	wanted := make(map[string]struct{}, len(desired))
	for _, s := range desired {
		key := subResourceKey(s.SubType, s.SlotKey)
		wanted[key] = struct{}{}
		op := plugin.SubOp{
			SubType: s.SubType, SlotKey: s.SlotKey,
			ParentType: s.ParentType, ParentKey: s.ParentKey,
			PolicyKey: s.PolicyKey, Spec: s.Spec,
		}
		row := byKey[key]
		applied, observed, ticket, err := decodeRow(row)
		if err != nil {
			return nil, err
		}
		if row == nil || len(row.Spec) == 0 {
			op.Op = plugin.SubOpCreate
			op.Ticket = ticket
			op.Observed = observed
			upserts = append(upserts, op)
			continue
		}
		mode, err := subResourceUpdateMode(d, s.SubType, applied, s.Spec)
		if err != nil {
			return nil, err
		}
		if mode == "" && ticket == "" {
			continue
		}
		if mode == "" {
			mode = plugin.SubOpUpdate
		}
		op.Op = mode
		op.Ticket = ticket
		op.Applied = applied
		op.Observed = observed
		upserts = append(upserts, op)
	}

	for _, row := range existing {
		if _, ok := wanted[subResourceKey(row.SubType, row.SlotKey)]; ok {
			continue
		}
		applied, observed, ticket, err := decodeRow(row)
		if err != nil {
			return nil, err
		}
		deletes = append(deletes, plugin.SubOp{
			Op: plugin.SubOpDelete, SubType: row.SubType, SlotKey: row.SlotKey,
			PolicyKey: row.PolicyKey, Ticket: ticket, Applied: applied, Observed: observed,
		})
	}

	sortOps(d, deletes, true)
	sortOps(d, upserts, false)
	return append(deletes, upserts...), nil
}

func subResourceUpdateMode(d *Declarations, subType string, applied, desired map[string]any) (string, error) {
	if valuesEqual(applied, desired) {
		return "", nil
	}
	var schema map[string]any
	if def := d.SubTypes[subType]; def != nil && def.GetSpecSchema() != nil {
		schema = def.GetSpecSchema().AsMap()
	}
	changed, recreate, err := diffBySchema(subType, schema, applied, desired)
	switch {
	case err != nil:
		return "", err
	case len(changed) == 0:
		return "", nil
	case recreate:
		return plugin.SubOpRecreate, nil
	default:
		return plugin.SubOpUpdate, nil
	}
}

// diffBySchema 按 schema 顶层字段的 x-update 注解比较两份配置：observed 字段忽略，immutable 字段变化返回错误，
// 返回变化的字段名（有序）以及是否存在 recreate 字段变化。
func diffBySchema(path string, schema, applied, desired map[string]any) ([]string, bool, error) {
	props := schemaProperties(schema)
	names := make(map[string]struct{}, len(applied)+len(desired))
	for k := range applied {
		names[k] = struct{}{}
	}
	for k := range desired {
		names[k] = struct{}{}
	}
	var changed []string
	recreate := false
	for _, name := range sortedNames(names) {
		mode, _ := props[name][annotationUpdate].(string)
		if mode == updateModeObserved || valuesEqual(applied[name], desired[name]) {
			continue
		}
		if mode == updateModeImmutable {
			return nil, false, violation(path+"."+name, "该字段创建后不可修改（x-update: immutable）")
		}
		changed = append(changed, name)
		recreate = recreate || mode == updateModeRecreate
	}
	return changed, recreate, nil
}

func decodeRow(row *model.ComponentSubResource) (spec, observed map[string]any, ticket string, err error) {
	if row == nil {
		return nil, nil, "", nil
	}
	if len(row.Spec) > 0 {
		if err := json.Unmarshal(row.Spec, &spec); err != nil {
			return nil, nil, "", fmt.Errorf("解析子资源 %s 的 spec 失败: %w", subIdent(row.SubType, row.SlotKey), err)
		}
	}
	if len(row.Observed) > 0 {
		if err := json.Unmarshal(row.Observed, &observed); err != nil {
			return nil, nil, "", fmt.Errorf("解析子资源 %s 的 observed 失败: %w", subIdent(row.SubType, row.SlotKey), err)
		}
	}
	if len(row.Pending) > 0 {
		var pending model.SubResourcePending
		if err := json.Unmarshal(row.Pending, &pending); err == nil && pending.Ticket != "" {
			ticket = pending.Ticket
		}
	}
	return spec, observed, ticket, nil
}

func sortOps(d *Declarations, ops []plugin.SubOp, bottomUp bool) {
	sort.SliceStable(ops, func(i, j int) bool {
		di, dj := d.typeDepth(ops[i].SubType), d.typeDepth(ops[j].SubType)
		if di != dj {
			if bottomUp {
				return di > dj
			}
			return di < dj
		}
		if ops[i].SubType != ops[j].SubType {
			return ops[i].SubType < ops[j].SubType
		}
		return ops[i].SlotKey < ops[j].SlotKey
	})
}

func subResourceKey(subType, slotKey string) string {
	return subType + "\x00" + slotKey
}
