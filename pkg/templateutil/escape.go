// Package templateutil provides utilities for template delimiter escaping/unescaping.
// This is needed to prevent FastFlow's native renderParams from corrupting
// user-defined template expressions like {{ .mysql.host }} before our custom
// templateengine can process them in RunBefore.
package templateutil

import "strings"

// EscapeTemplateDelimiters escapes {{ and }} delimiters in all string values
// within a map, preventing FastFlow renderParams from processing them.
// FastFlow detects templates via strings.Contains(v, "{{"). The escaped strings
// \{\{ ... \}\} will not contain the literal "{{" substring, so FastFlow skips them.
//
// 遍历范围覆盖 map[string]any / []any / map[string]string / []string：前两者与
// FastFlow value.MapValue.WalkString 的下钻范围一致；后两者在内存态不会被引擎扫描，
// 但 params 经引擎持久化 JSON 往返后会退化成前两者，因此必须同等转义。
func EscapeTemplateDelimiters(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	result := make(map[string]any, len(m))
	for k, v := range m {
		result[k] = escapeValue(v)
	}
	return result
}

// UnescapeTemplateDelimiters reverts the escaped delimiters back to {{ and }}.
// Called in RunBefore just before templateengine.RenderMap processes the values.
func UnescapeTemplateDelimiters(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	result := make(map[string]any, len(m))
	for k, v := range m {
		result[k] = unescapeValue(v)
	}
	return result
}

// EscapeStringMap 转义 map[string]string 的全部值，返回同类型 map。
// 用于 step params 中的 context 这类强类型字段：转义后仍需能被
// mapstructure 解码回 map[string]string。
func EscapeStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	result := make(map[string]string, len(m))
	for k, v := range m {
		result[k] = EscapeString(v)
	}
	return result
}

// UnescapeStringMap 还原 map[string]string 的全部值，返回同类型 map。
func UnescapeStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	result := make(map[string]string, len(m))
	for k, v := range m {
		result[k] = UnescapeString(v)
	}
	return result
}

// EscapeString 转义单个字符串中的模板分隔符。
func EscapeString(s string) string {
	s = strings.ReplaceAll(s, "{{", `\{\{`)
	return strings.ReplaceAll(s, "}}", `\}\}`)
}

// UnescapeString 还原单个字符串中被转义的模板分隔符。
func UnescapeString(s string) string {
	s = strings.ReplaceAll(s, `\{\{`, "{{")
	return strings.ReplaceAll(s, `\}\}`, "}}")
}

// EscapeValue 递归转义模板分隔符，并保持输入值类型。
func EscapeValue(v any) any {
	return escapeValue(v)
}

// UnescapeValue 递归还原模板分隔符，并保持输入值类型。
func UnescapeValue(v any) any {
	return unescapeValue(v)
}

func escapeValue(v any) any {
	switch val := v.(type) {
	case string:
		return EscapeString(val)
	case map[string]any:
		return EscapeTemplateDelimiters(val)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			result[i] = escapeValue(item)
		}
		return result
	case map[string]string:
		return EscapeStringMap(val)
	case []string:
		result := make([]string, len(val))
		for i, item := range val {
			result[i] = EscapeString(item)
		}
		return result
	default:
		return v
	}
}

func unescapeValue(v any) any {
	switch val := v.(type) {
	case string:
		return UnescapeString(val)
	case map[string]any:
		return UnescapeTemplateDelimiters(val)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			result[i] = unescapeValue(item)
		}
		return result
	case map[string]string:
		return UnescapeStringMap(val)
	case []string:
		result := make([]string, len(val))
		for i, item := range val {
			result[i] = UnescapeString(item)
		}
		return result
	default:
		return v
	}
}
