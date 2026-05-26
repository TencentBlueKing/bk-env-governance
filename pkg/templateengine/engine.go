// Package templateengine 提供基于 Go Template + Sprout 的模板渲染引擎。
// 该引擎用于渲染组件配置中的变量引用，支持 Helm 风格的模板语法。
// 使用 sprigin 兼容包保持与 Helm/Sprig 完全一致的函数名称。
package templateengine

import (
	"bytes"
	"fmt"
	"regexp"
	"text/template"
)

// varRefPattern 匹配模板中的变量引用: {{ .VAR_NAME }} 或 {{ .component.field }}
var varRefPattern = regexp.MustCompile(`\{\{\s*\.([a-zA-Z_][a-zA-Z0-9_\.]*)\s*(?:\|[^}]*)?\}\}`)

// Engine 是基于 Go Template + Sprout 的模板渲染引擎。
// 使用 sprigin 提供与 Helm/Sprig 兼容的函数名称（如 b64enc, upper, lower 等）。
type Engine struct {
	funcMap template.FuncMap
}

// New 创建一个新的模板引擎实例，加载 Sprout/Sprig 兼容的所有函数。
// 支持的函数包括：b64enc, b64dec, upper, lower, trim, quote, toJson, default 等 100+ 函数。
func New() *Engine {
	return &Engine{
		funcMap: SafeFuncMap(),
	}
}

// FuncMap 返回引擎的函数映射，可用于外部集成。
func (e *Engine) FuncMap() template.FuncMap {
	return e.funcMap
}

// Render 使用给定的数据渲染模板字符串。
// tmplStr: Go Template 语法的模板字符串，如 "{{ .mysql.host }}"
// data: 模板数据，通常是 map[string]any 格式
// 返回渲染后的字符串或错误。
func (e *Engine) Render(tmplStr string, data map[string]any) (string, error) {
	tmpl, err := template.New("render").Funcs(e.funcMap).Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("模板语法错误: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("模板渲染失败: %w", err)
	}

	return buf.String(), nil
}

// RenderWithMissingKeyError 渲染模板，当引用的变量不存在时返回错误。
// 这对于校验配置完整性非常有用。
func (e *Engine) RenderWithMissingKeyError(tmplStr string, data map[string]any) (string, error) {
	tmpl, err := template.New("render").
		Funcs(e.funcMap).
		Option("missingkey=error").
		Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("模板语法错误: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("模板渲染失败: %w", err)
	}

	return buf.String(), nil
}

// Validate 校验模板语法是否正确，不执行渲染。
func (e *Engine) Validate(tmplStr string) error {
	_, err := template.New("validate").Funcs(e.funcMap).Parse(tmplStr)
	if err != nil {
		return fmt.Errorf("模板语法错误: %w", err)
	}
	return nil
}

// ExtractVarRefs 从模板字符串中提取所有变量引用。
// 返回去重后的变量名列表，如 ["mysql.host", "redis.port"]。
func (e *Engine) ExtractVarRefs(tmplStr string) []string {
	matches := varRefPattern.FindAllStringSubmatch(tmplStr, -1)
	seen := make(map[string]bool)
	var result []string

	for _, match := range matches {
		if len(match) > 1 {
			varName := match[1]
			if !seen[varName] {
				seen[varName] = true
				result = append(result, varName)
			}
		}
	}

	return result
}

// RenderMap 批量渲染 map 中的所有字符串值。
// 递归处理嵌套的 map 和 slice。
func (e *Engine) RenderMap(input map[string]any, data map[string]any) (map[string]any, error) {
	result := make(map[string]any)
	for k, v := range input {
		rendered, err := e.renderValue(v, data)
		if err != nil {
			return nil, fmt.Errorf("渲染字段 %q 失败: %w", k, err)
		}
		result[k] = rendered
	}
	return result, nil
}

// RenderMapWithMissingKeyError 批量渲染 map 中的所有字符串值。
// 当模板引用的变量或字段不存在时返回错误。
func (e *Engine) RenderMapWithMissingKeyError(input map[string]any, data map[string]any) (map[string]any, error) {
	result := make(map[string]any)
	for k, v := range input {
		rendered, err := e.renderValueWithMissingKeyError(v, data)
		if err != nil {
			return nil, fmt.Errorf("渲染字段 %q 失败: %w", k, err)
		}
		result[k] = rendered
	}
	return result, nil
}

// renderValue 递归渲染值，处理字符串、map 和 slice。
func (e *Engine) renderValue(v any, data map[string]any) (any, error) {
	switch val := v.(type) {
	case string:
		// 只有包含模板语法的字符串才需要渲染
		if containsTemplate(val) {
			return e.Render(val, data)
		}
		return val, nil
	case map[string]any:
		return e.RenderMap(val, data)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			rendered, err := e.renderValue(item, data)
			if err != nil {
				return nil, fmt.Errorf("渲染索引 %d 失败: %w", i, err)
			}
			result[i] = rendered
		}
		return result, nil
	default:
		// 非字符串类型直接返回
		return v, nil
	}
}

func (e *Engine) renderValueWithMissingKeyError(v any, data map[string]any) (any, error) {
	switch val := v.(type) {
	case string:
		if containsTemplate(val) {
			return e.RenderWithMissingKeyError(val, data)
		}
		return val, nil
	case map[string]any:
		return e.RenderMapWithMissingKeyError(val, data)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			rendered, err := e.renderValueWithMissingKeyError(item, data)
			if err != nil {
				return nil, fmt.Errorf("渲染索引 %d 失败: %w", i, err)
			}
			result[i] = rendered
		}
		return result, nil
	default:
		return v, nil
	}
}

// containsTemplate 检查字符串是否包含 Go Template 语法。
func containsTemplate(s string) bool {
	return regexp.MustCompile(`\{\{.*\}\}`).MatchString(s)
}
