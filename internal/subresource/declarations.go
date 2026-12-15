// Package subresource 实现父子资源模型的平台侧通用能力：策略声明解析、保存草稿静态校验、
// 插件展开结果校验、本体操作判定与子资源比对排序。插件只负责纯计算展开与按计划执行，
// 比对基准统一取自 component_sub_resources 表。
package subresource

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ConfigKeyPolicies 是策略在 DesiredConfig / InputConfig 中的保留字段名；对外 API 与 YAML 中 policies 与 inputConfig 同级。
const ConfigKeyPolicies = "policies"

// reservedConfigKeys 是配置中由平台管理的保留字段，不属于组件基础配置。
var reservedConfigKeys = []string{"hooks", ConfigKeyPolicies, plugin.ConfigKeyPlatform}

// 配置结构字段注解。
const (
	annotationUpdate = "x-update"
	annotationRef    = "x-ref"

	updateModeRecreate  = "recreate"
	updateModeImmutable = "immutable"
	updateModeObserved  = "observed"
	refModeForbid       = "forbid"
)

// Declarations 是模板中与父子资源模型相关的声明，按实例类型解析出基础配置结构。
type Declarations struct {
	Contracts  []*componentpb.PolicyContractDefinition
	SubTypes   map[string]*componentpb.SubResourceTypeDefinition
	SpecSchema map[string]any
}

// FromTemplate 解析模板声明；instanceType 为空时按 managed 处理。
func FromTemplate(tpl *model.ComponentTemplate, instanceType string) (*Declarations, error) {
	d := &Declarations{SubTypes: map[string]*componentpb.SubResourceTypeDefinition{}}
	if tpl == nil {
		return d, nil
	}
	if len(tpl.PolicyContracts) > 0 {
		if err := json.Unmarshal(tpl.PolicyContracts, &d.Contracts); err != nil {
			return nil, fmt.Errorf("解析模板策略契约失败: %w", err)
		}
	}
	if len(tpl.SubResourceTypes) > 0 {
		var types []*componentpb.SubResourceTypeDefinition
		if err := json.Unmarshal(tpl.SubResourceTypes, &types); err != nil {
			return nil, fmt.Errorf("解析模板子资源类型失败: %w", err)
		}
		for _, t := range types {
			if t != nil {
				d.SubTypes[t.GetName()] = t
			}
		}
	}
	if len(tpl.InstanceTypes) > 0 {
		var instanceTypes map[string]*componentpb.InstanceTypeDefinition
		if err := json.Unmarshal(tpl.InstanceTypes, &instanceTypes); err != nil {
			return nil, fmt.Errorf("解析模板实例类型失败: %w", err)
		}
		if instanceType == "" {
			instanceType = model.InstanceTypeManaged
		}
		if def := instanceTypes[instanceType]; def != nil && def.GetSpecSchema() != nil {
			d.SpecSchema = def.GetSpecSchema().AsMap()
		}
	}
	return d, nil
}

// Contract 按策略列表字段名查找契约。
func (d *Declarations) Contract(field string) *componentpb.PolicyContractDefinition {
	for _, c := range d.Contracts {
		if c.GetField() == field {
			return c
		}
	}
	return nil
}

// SplitConfig 将配置拆分为基础配置与策略；返回值均为浅拷贝，基础配置不含平台保留字段。
func SplitConfig(config map[string]any) (base map[string]any, policies map[string]any) {
	base = make(map[string]any, len(config))
	for k, v := range config {
		base[k] = v
	}
	for _, k := range reservedConfigKeys {
		delete(base, k)
	}
	if raw, ok := config[ConfigKeyPolicies].(map[string]any); ok {
		policies = raw
	}
	return base, policies
}

// RejectReservedKeys 拒绝基础配置中出现 policies 或 _platform；hooks 由调用方单独校验。
func RejectReservedKeys(inputConfig map[string]any) error {
	for _, k := range []string{ConfigKeyPolicies, plugin.ConfigKeyPlatform} {
		if _, exists := inputConfig[k]; exists {
			return fmt.Errorf("inputConfig.%s is not allowed; declare it alongside inputConfig", k)
		}
	}
	return nil
}

// DecodeConfig 解码 JSON 配置列，空值返回空 map。
func DecodeConfig(raw model.JSON) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// PolicyItems 返回某策略列表的条目；字段缺失返回空，条目不是对象时报错。
func PolicyItems(policies map[string]any, field string) ([]map[string]any, error) {
	raw, ok := policies[field]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("policies.%s 必须为数组", field)
	}
	items := make([]map[string]any, 0, len(list))
	for i, v := range list {
		item, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("policies.%s[%d] 必须为对象", field, i)
		}
		items = append(items, item)
	}
	return items, nil
}

// PolicyKey 按契约 keyFormat 生成条目 key：{字段} 替换为条目字段值；未声明 keyFormat 时以唯一键值用 "-" 连接。
// keyFormat 可用 "|" 分隔多个备选格式，取第一个引用字段全部非空的格式，如 "listener/{name}|listener/{protocol}-{port}"。
func PolicyKey(c *componentpb.PolicyContractDefinition, item map[string]any) string {
	format := c.GetKeyFormat()
	if format == "" {
		parts := make([]string, 0, len(c.GetUniqueBy()))
		for _, f := range c.GetUniqueBy() {
			parts = append(parts, valueString(item[f]))
		}
		return strings.Join(parts, "-")
	}
	alternatives := strings.Split(format, "|")
	for _, alt := range alternatives {
		if key, complete := renderKeyFormat(alt, item); complete {
			return key
		}
	}
	key, _ := renderKeyFormat(alternatives[len(alternatives)-1], item)
	return key
}

// renderKeyFormat 渲染单个 key 格式，complete 表示引用的字段均非空。
func renderKeyFormat(format string, item map[string]any) (string, bool) {
	var b strings.Builder
	complete := true
	for i := 0; i < len(format); i++ {
		if format[i] == '{' {
			if end := strings.IndexByte(format[i:], '}'); end > 0 {
				v := valueString(item[format[i+1:i+end]])
				complete = complete && v != ""
				b.WriteString(v)
				i += end
				continue
			}
		}
		b.WriteByte(format[i])
	}
	return b.String(), complete
}

// ResolvePolicies 将策略按契约顺序展平为带 key 的条目列表。
func (d *Declarations) ResolvePolicies(policies map[string]any) ([]resolvedItem, error) {
	var out []resolvedItem
	for _, c := range d.Contracts {
		items, err := PolicyItems(policies, c.GetField())
		if err != nil {
			return nil, err
		}
		for i, item := range items {
			out = append(out, resolvedItem{contract: c, index: i, key: PolicyKey(c, item), item: item})
		}
	}
	return out, nil
}

type resolvedItem struct {
	contract *componentpb.PolicyContractDefinition
	index    int
	key      string
	item     map[string]any
}

// typeDepth 返回子资源类型在父子层级中的深度（顶层为 0），用于排序。
func (d *Declarations) typeDepth(subType string) int {
	seen := map[string]bool{}
	var depth func(string) int
	depth = func(name string) int {
		if seen[name] {
			return 0
		}
		seen[name] = true
		def := d.SubTypes[name]
		max := 0
		for _, p := range def.GetParentTypes() {
			if v := depth(p) + 1; v > max {
				max = v
			}
		}
		seen[name] = false
		return max
	}
	return depth(subType)
}

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%v", t)
	default:
		data, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(data)
	}
}

// schemaProperties 返回 schema.properties 中的字段定义。
func schemaProperties(schema map[string]any) map[string]map[string]any {
	props, _ := schema["properties"].(map[string]any)
	out := make(map[string]map[string]any, len(props))
	for name, raw := range props {
		if def, ok := raw.(map[string]any); ok {
			out[name] = def
		}
	}
	return out
}

func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
