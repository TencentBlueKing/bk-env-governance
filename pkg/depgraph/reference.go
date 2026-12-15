// Package depgraph provides package functionality.
package depgraph

import (
	"regexp"
	"strings"
	"text/template"

	"github.com/Tencent/bk-env-governance/pkg/templateengine"
)

// varRefPattern 匹配模板中的变量引用: {{ .VAR_NAME }} 或 {{ .component.field }}
var varRefPattern = regexp.MustCompile(`\{\{\s*\.([a-zA-Z_][a-zA-Z0-9_\.]*)\s*(?:\|[^}]*)?\}\}`)

// templatePattern 检查字符串是否包含模板语法
var templatePattern = regexp.MustCompile(`\{\{.*\}\}`)

// ReferenceValidator 变量引用校验器
type ReferenceValidator struct {
	funcMap template.FuncMap
}

// NewReferenceValidator 创建变量引用校验器
func NewReferenceValidator() *ReferenceValidator {
	return &ReferenceValidator{
		funcMap: templateengine.SafeFuncMap(),
	}
}

// ExtractRefs 从模板字符串中提取所有变量引用
// 返回引用的根节点名（如 {{ .mysql.host }} 返回 "mysql"）
func (v *ReferenceValidator) ExtractRefs(tmplStr string) []string {
	matches := varRefPattern.FindAllStringSubmatch(tmplStr, -1)
	seen := make(map[string]bool)
	var result []string

	for _, match := range matches {
		if len(match) > 1 {
			varName := match[1]
			// 提取根节点名（第一个点之前的部分）
			rootRef := strings.Split(varName, ".")[0]
			if rootRef != "" && !seen[rootRef] {
				seen[rootRef] = true
				result = append(result, rootRef)
			}
		}
	}

	return result
}

// ExtractRefsFromConfig 从配置 map 中递归提取所有变量引用
func (v *ReferenceValidator) ExtractRefsFromConfig(config map[string]any) []string {
	seen := make(map[string]bool)
	var result []string

	v.extractRefsFromValue(config, seen, &result)
	return result
}

// extractRefsFromValue 递归提取值中的变量引用
func (rv *ReferenceValidator) extractRefsFromValue(value any, seen map[string]bool, result *[]string) {
	switch val := value.(type) {
	case string:
		if templatePattern.MatchString(val) {
			refs := rv.ExtractRefs(val)
			for _, ref := range refs {
				if !seen[ref] {
					seen[ref] = true
					*result = append(*result, ref)
				}
			}
		}
	case map[string]any:
		for _, item := range val {
			rv.extractRefsFromValue(item, seen, result)
		}
	case []any:
		for _, item := range val {
			rv.extractRefsFromValue(item, seen, result)
		}
	}
}

// ValidateSyntax 校验模板语法是否正确
func (v *ReferenceValidator) ValidateSyntax(tmplStr string) error {
	_, err := template.New("validate").Funcs(v.funcMap).Parse(tmplStr)
	return err
}

// ValidateConfigSyntax 校验配置中所有模板的语法
func (v *ReferenceValidator) ValidateConfigSyntax(config map[string]any) *ValidationResult {
	result := NewValidationResult()
	v.validateConfigSyntaxRecursive(config, "", result)
	return result
}

// validateConfigSyntaxRecursive 递归校验配置中的模板语法
func (v *ReferenceValidator) validateConfigSyntaxRecursive(value any, path string, result *ValidationResult) {
	switch val := value.(type) {
	case string:
		if templatePattern.MatchString(val) {
			if err := v.ValidateSyntax(val); err != nil {
				result.AddError(NewRefSyntaxError(val, err))
			}
		}
	case map[string]any:
		for k, item := range val {
			newPath := k
			if path != "" {
				newPath = path + "." + k
			}
			v.validateConfigSyntaxRecursive(item, newPath, result)
		}
	case []any:
		for i, item := range val {
			newPath := path + "[" + string(rune('0'+i)) + "]"
			v.validateConfigSyntaxRecursive(item, newPath, result)
		}
	}
}

// ValidateReferences 校验配置中的变量引用是否都在声明的依赖中
// config: 输入配置（可能包含 {{ .mysql.host }} 这样的引用）
// declaredRefs: 在 dependencies 中声明的 ref 列表
// nodeID: 可选，当前组件名/标识，用于错误信息定位
func (v *ReferenceValidator) ValidateReferences(
	config map[string]any,
	declaredRefs []string,
	nodeID ...string,
) *ValidationResult {
	result := NewValidationResult()

	// 1. 先校验语法
	syntaxResult := v.ValidateConfigSyntax(config)
	result.Merge(syntaxResult)
	if !syntaxResult.IsValid {
		return result
	}

	// 2. 提取所有引用
	usedRefs := v.ExtractRefsFromConfig(config)

	// 3. 构建声明的引用集合
	declaredSet := make(map[string]bool)
	for _, ref := range declaredRefs {
		declaredSet[ref] = true
	}

	// 4. 检查是否有未声明的引用
	var missingRefs []string
	for _, ref := range usedRefs {
		// 跳过内置变量（如 env, space, self）
		if isBuiltinRef(ref) {
			continue
		}
		if !declaredSet[ref] {
			missingRefs = append(missingRefs, ref)
		}
	}

	if len(missingRefs) > 0 {
		nid := ""
		if len(nodeID) > 0 {
			nid = nodeID[0]
		}
		result.AddError(NewRefNodeNotFoundError(nid, missingRefs))
	}

	return result
}

// ValidateReferencesWithDeps 校验配置中的变量引用是否都在依赖列表中声明
// config: 输入配置
// dependencies: 依赖列表
// nodeID: 可选，当前组件名/标识，用于错误信息定位
func (v *ReferenceValidator) ValidateReferencesWithDeps(
	config map[string]any,
	dependencies []Dependency,
	nodeID ...string,
) *ValidationResult {
	declaredRefs := make([]string, 0, len(dependencies))
	for _, dep := range dependencies {
		if ref := dep.GetRef(); ref != "" {
			declaredRefs = append(declaredRefs, ref)
		}
	}
	return v.ValidateReferences(config, declaredRefs, nodeID...)
}

// isBuiltinRef 检查是否为内置引用变量。
// 内置变量不需要在 dependencies 中声明。
// 注意：`.self.*` 语法不受支持，宿主组件自引用应使用 {{ .宿主组件名.字段 }} 形式。
func isBuiltinRef(ref string) bool {
	builtins := map[string]bool{
		"env":                true, // 环境变量
		"space":              true, // 空间变量
		ReservedEnvNamespace: true, // 环境内置只读属性（.__env 基础元数据与编号）
	}
	return builtins[ref]
}

// GetUsedRefs 获取配置中使用的所有引用（排除内置引用）
func (v *ReferenceValidator) GetUsedRefs(config map[string]any) []string {
	allRefs := v.ExtractRefsFromConfig(config)
	var result []string
	for _, ref := range allRefs {
		if !isBuiltinRef(ref) {
			result = append(result, ref)
		}
	}
	return result
}
