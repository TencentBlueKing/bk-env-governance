package components

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// hookNamePattern 与后端 internal/hook/template 校验一致。
var hookNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// inputConfigStringFields 在 YAML/JSON 中常被解析为数字、但 schema 要求 string 的字段。
var inputConfigStringFields = []string{"bk_biz_id", "template_id"}

// normalizeHooksPayload 规范化 create/update 请求体中的 hooks：
// - 拒绝旧键 hookId/hook_id
// - 要求 name 且符合稳定标识正则
// - 将 bksops 等 inputConfig 中易被 YAML 解成数字的字段转为 string（避免 HOOK-VAL-001）
// hooks 缺省或空数组时不做变更（update 的清空语义由上层透传）。
func normalizeHooksPayload(body map[string]any) error {
	raw, ok := body["hooks"]
	if !ok || raw == nil {
		return nil
	}
	hooks, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("hooks must be an array")
	}
	for i, item := range hooks {
		hook, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("hooks[%d] must be an object", i)
		}
		if _, exists := hook["hookId"]; exists {
			return fmt.Errorf("hooks[%d]: legacy field hookId is not supported; use name", i)
		}
		if _, exists := hook["hook_id"]; exists {
			return fmt.Errorf("hooks[%d]: legacy field hook_id is not supported; use name", i)
		}
		name, _ := hook["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return fmt.Errorf("hooks[%d].name is required", i)
		}
		if !hookNamePattern.MatchString(name) {
			return fmt.Errorf("hooks[%d].name %q must match ^[a-z0-9][a-z0-9._-]{0,63}$", i, name)
		}
		hook["name"] = name
		// 展示名不再作为稳定标识；空 displayName 不发送，避免与 name 混淆。
		if dn, ok := hook["displayName"].(string); ok && strings.TrimSpace(dn) == "" {
			delete(hook, "displayName")
		}
		if ic, ok := hook["inputConfig"].(map[string]any); ok && ic != nil {
			coerceInputConfigStringFields(ic)
		}
		hooks[i] = hook
	}
	body["hooks"] = hooks
	return nil
}

func coerceInputConfigStringFields(ic map[string]any) {
	for _, key := range inputConfigStringFields {
		v, ok := ic[key]
		if !ok || v == nil {
			continue
		}
		switch n := v.(type) {
		case string:
			continue
		case float64:
			ic[key] = formatNumericString(n)
		case float32:
			ic[key] = formatNumericString(float64(n))
		case int:
			ic[key] = strconv.Itoa(n)
		case int32:
			ic[key] = strconv.FormatInt(int64(n), 10)
		case int64:
			ic[key] = strconv.FormatInt(n, 10)
		case uint64:
			ic[key] = strconv.FormatUint(n, 10)
		default:
			ic[key] = fmt.Sprint(v)
		}
	}
}

func formatNumericString(n float64) string {
	if n == float64(int64(n)) {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}
