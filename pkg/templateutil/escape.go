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

func escapeValue(v any) any {
	switch val := v.(type) {
	case string:
		s := strings.ReplaceAll(val, "{{", `\{\{`)
		s = strings.ReplaceAll(s, "}}", `\}\}`)
		return s
	case map[string]any:
		return EscapeTemplateDelimiters(val)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			result[i] = escapeValue(item)
		}
		return result
	default:
		return v
	}
}

func unescapeValue(v any) any {
	switch val := v.(type) {
	case string:
		s := strings.ReplaceAll(val, `\{\{`, "{{")
		s = strings.ReplaceAll(s, `\}\}`, "}}")
		return s
	case map[string]any:
		return UnescapeTemplateDelimiters(val)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			result[i] = unescapeValue(item)
		}
		return result
	default:
		return v
	}
}
