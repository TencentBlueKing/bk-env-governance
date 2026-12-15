package subresource

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ValidationError 是保存草稿静态校验失败，Path 指向违规字段。
type ValidationError struct {
	Path   string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Path, e.Reason)
}

func violation(path, format string, args ...any) error {
	return &ValidationError{Path: path, Reason: fmt.Sprintf(format, args...)}
}

// ValidateDraft 对草稿配置做静态校验：
//   - 策略列表须在模板中声明，条目须为对象；
//   - 同一策略列表内 uniqueBy 组合值不重复；
//   - x-ref: forbid、x-update: immutable 字段及策略唯一键字段不得包含 {{ }} 引用；
//   - applied 非空（已有生效配置）时，x-update: immutable 字段不得修改。
//
// 未声明 specSchema 与策略契约的存量模板仅检查是否误写了 policies。
func ValidateDraft(d *Declarations, desired, applied map[string]any) error {
	base, policies := SplitConfig(desired)
	if err := validatePolicies(d, policies); err != nil {
		return err
	}
	if d == nil || d.SpecSchema == nil {
		return nil
	}
	if err := checkForbiddenRefs("inputConfig", d.SpecSchema, base, nil); err != nil {
		return err
	}
	if len(applied) == 0 {
		return nil
	}
	appliedBase, _ := SplitConfig(applied)
	return checkImmutable("inputConfig", d.SpecSchema, base, appliedBase)
}

// ValidateDraftConfig 解析模板声明与 JSON 配置后执行 ValidateDraft；applied 为空表示尚未生效过。
// 校验不通过返回 *ValidationError，其余错误为模板或配置数据损坏。
func ValidateDraftConfig(tpl *model.ComponentTemplate, instanceType string, desired, applied model.JSON) error {
	d, err := FromTemplate(tpl, instanceType)
	if err != nil {
		return err
	}
	desiredMap, err := DecodeConfig(desired)
	if err != nil {
		return fmt.Errorf("解析草稿配置失败: %w", err)
	}
	appliedMap, err := DecodeConfig(applied)
	if err != nil {
		return fmt.Errorf("解析生效配置失败: %w", err)
	}
	return ValidateDraft(d, desiredMap, appliedMap)
}

func validatePolicies(d *Declarations, policies map[string]any) error {
	for _, field := range sortedNames(policies) {
		if d == nil || d.Contract(field) == nil {
			return violation("policies."+field, "策略列表未在组件模板中声明")
		}
	}
	if d == nil {
		return nil
	}
	for _, c := range d.Contracts {
		items, err := PolicyItems(policies, c.GetField())
		if err != nil {
			return violation("policies."+c.GetField(), "%v", err)
		}
		itemSchema := c.GetItemSchema().AsMap()
		seen := make(map[string]int, len(items))
		for i, item := range items {
			path := fmt.Sprintf("policies.%s[%d]", c.GetField(), i)
			if err := checkForbiddenRefs(path, itemSchema, item, c.GetUniqueBy()); err != nil {
				return err
			}
			tuple := uniqueTuple(c.GetUniqueBy(), item)
			if prev, dup := seen[tuple]; dup {
				return violation(path, "与 policies.%s[%d] 唯一键 (%s) 冲突：%s",
					c.GetField(), prev, strings.Join(c.GetUniqueBy(), ", "), tuple)
			}
			seen[tuple] = i
		}
	}
	return nil
}

func uniqueTuple(fields []string, item map[string]any) string {
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		parts = append(parts, f+"="+valueString(item[f]))
	}
	return strings.Join(parts, ", ")
}

// checkForbiddenRefs 递归检查禁止引用的字段；extra 为额外按禁止引用处理的顶层字段（如策略唯一键）。
func checkForbiddenRefs(path string, schema map[string]any, data map[string]any, extra []string) error {
	props := schemaProperties(schema)
	allowExtra, hasAdditional := schema["additionalProperties"].(bool)
	strictProps := hasAdditional && !allowExtra && len(props) > 0
	for _, name := range sortedNames(data) {
		value := data[name]
		def, declared := props[name]
		fieldPath := path + "." + name
		if strictProps && !declared {
			return violation(fieldPath, "不允许填写未声明字段 %q", name)
		}
		forbid := slices.Contains(extra, name) ||
			def[annotationRef] == refModeForbid ||
			def[annotationUpdate] == updateModeImmutable
		if forbid && containsRef(value) {
			return violation(fieldPath, "该字段不能填写 {{ }} 引用表达式")
		}
		if nested, ok := value.(map[string]any); ok && def != nil {
			if err := checkForbiddenRefs(fieldPath, def, nested, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func containsRef(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.Contains(t, "{{")
	case map[string]any:
		for _, item := range t {
			if containsRef(item) {
				return true
			}
		}
	case []any:
		for _, item := range t {
			if containsRef(item) {
				return true
			}
		}
	}
	return false
}

// checkImmutable 递归比较 immutable 字段：生效配置中已有的值不得被修改或移除。
func checkImmutable(path string, schema map[string]any, desired, applied map[string]any) error {
	props := schemaProperties(schema)
	for _, name := range sortedNames(props) {
		def := props[name]
		fieldPath := path + "." + name
		oldValue, hadOld := applied[name]
		newValue := desired[name]
		if def[annotationUpdate] == updateModeImmutable {
			if hadOld && !valuesEqual(oldValue, newValue) {
				return violation(fieldPath, "该字段创建后不可修改（x-update: immutable）")
			}
			continue
		}
		oldNested, ok1 := oldValue.(map[string]any)
		newNested, ok2 := newValue.(map[string]any)
		if ok1 && ok2 {
			if err := checkImmutable(fieldPath, def, newNested, oldNested); err != nil {
				return err
			}
		}
	}
	return nil
}

func valuesEqual(a, b any) bool {
	return reflect.DeepEqual(normalize(a), normalize(b))
}

// normalize 统一数值类型，避免 int 与 float64 的表示差异影响比较。
func normalize(v any) any {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = normalize(item)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = normalize(item)
		}
		return out
	default:
		return v
	}
}
