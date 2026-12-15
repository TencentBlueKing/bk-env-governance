package subresource

import (
	"regexp"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
)

// NamespacePolicies 是模板引用中承载策略输出的保留命名空间（{{ .<组件名>.__policies.<策略类型>.<条目标识>.<字段> }}）。
const NamespacePolicies = "__policies"

// refPattern 提取 {{ }} 中以 .<组件名> 开头的字段路径引用。
var refPattern = regexp.MustCompile(`\{\{[^}]*?\.([A-Za-z_][A-Za-z0-9_]*)((?:\.[A-Za-z0-9_]+)*)[^}]*\}\}`)

// ReferencedComponents 返回值中所有 {{ .<组件名>.<字段> }} 引用的组件名（去重、保持出现顺序）。
func ReferencedComponents(v any) []string {
	var names []string
	seen := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case string:
			for _, m := range refPattern.FindAllStringSubmatch(t, -1) {
				if m[1] == depgraph.ReservedEnvNamespace {
					continue
				}
				if !seen[m[1]] {
					seen[m[1]] = true
					names = append(names, m[1])
				}
			}
		case map[string]any:
			for _, k := range sortedNames(t) {
				walk(t[k])
			}
		case []any:
			for _, item := range t {
				walk(item)
			}
		}
	}
	walk(v)
	return names
}

// InjectPolicyOutputsForRender 将 OutputValues.policies[policyKey].outputs 映射为只读引用上下文
// data["__policies"][<策略类型>][<条目标识>][<输出字段>]，供 {{ .<组件名>.__policies.<策略类型>.<条目标识>.<字段> }} 渲染。
func InjectPolicyOutputsForRender(data map[string]any) {
	if len(data) == 0 {
		return
	}
	rawPolicies, ok := data[ConfigKeyPolicies].(map[string]any)
	if !ok || len(rawPolicies) == 0 {
		return
	}

	ns, _ := data[NamespacePolicies].(map[string]any)
	for policyKey, rawState := range rawPolicies {
		stateMap, ok := rawState.(map[string]any)
		if !ok {
			continue
		}
		outputs, ok := stateMap["outputs"].(map[string]any)
		if !ok || len(outputs) == 0 {
			continue
		}
		policyField, itemID := parsePolicyKeyForRender(policyKey)
		if policyField == "" || itemID == "" {
			continue
		}
		if ns == nil {
			ns = make(map[string]any)
			data[NamespacePolicies] = ns
		}
		fieldMap, _ := ns[policyField].(map[string]any)
		if fieldMap == nil {
			fieldMap = make(map[string]any)
			ns[policyField] = fieldMap
		}
		copied := make(map[string]any, len(outputs))
		for k, v := range outputs {
			copied[k] = v
		}
		fieldMap[itemID] = copied
	}
}

func parsePolicyKeyForRender(policyKey string) (field, itemID string) {
	slash := strings.IndexByte(policyKey, '/')
	if slash <= 0 || slash >= len(policyKey)-1 {
		return "", ""
	}
	prefix := policyKey[:slash]
	itemID = policyKey[slash+1:]
	switch prefix {
	case "account":
		return "accounts", itemID
	default:
		if strings.HasSuffix(prefix, "s") {
			return prefix, itemID
		}
		return prefix + "s", itemID
	}
}
