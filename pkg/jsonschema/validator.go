// Package jsonschema provides package functionality.
package jsonschema

import (
	"fmt"
	"math"
	"regexp"
)

// ValidateSchema 校验 Schema 自身结构合法性（是否符合 JSON Schema 基本结构）。
// 检查 type 字段是否为合法值，properties 是否为对象等。
func ValidateSchema(schema map[string]any) *ValidationResult {
	result := NewValidResult()
	if len(schema) == 0 {
		return result
	}
	validateSchemaNode("", schema, result)
	return result
}

// validateSchemaNode 递归校验 schema 节点的结构合法性。
func validateSchemaNode(path string, schema map[string]any, result *ValidationResult) {
	// 校验 type 字段
	if t, ok := schema["type"]; ok {
		typeStr, isStr := t.(string)
		if !isStr {
			result.AddError(path, "type 字段必须为字符串")
			return
		}
		validTypes := map[string]bool{
			"string": true, "number": true, "integer": true,
			"boolean": true, schemaTypeObject: true, "array": true, "null": true,
		}
		if !validTypes[typeStr] {
			result.AddError(path, fmt.Sprintf("不支持的类型: %s", typeStr))
			return
		}

		// 校验 object 类型的 properties
		if typeStr == schemaTypeObject {
			if props, ok := schema["properties"]; ok {
				propsMap, isMap := props.(map[string]any)
				if !isMap {
					result.AddError(path, "properties 必须为对象")
				} else {
					for propName, propDef := range propsMap {
						propSchema, isMap := propDef.(map[string]any)
						if !isMap {
							result.AddError(joinPath(path, propName), "属性定义必须为对象")
							continue
						}
						validateSchemaNode(joinPath(path, propName), propSchema, result)
					}
				}
			}
			// 校验 additionalProperties
			if ap, ok := schema["additionalProperties"]; ok {
				switch v := ap.(type) {
				case bool:
					// ok
				case map[string]any:
					validateSchemaNode(joinPath(path, "additionalProperties"), v, result)
				default:
					result.AddError(path, "additionalProperties 必须为 bool 或 schema 对象")
				}
			}
		}

		// 校验 array 类型的 items
		if typeStr == "array" {
			if items, ok := schema["items"]; ok {
				itemsSchema, isMap := items.(map[string]any)
				if !isMap {
					result.AddError(path, "items 必须为 schema 对象")
				} else {
					validateSchemaNode(joinPath(path, "items"), itemsSchema, result)
				}
			}
		}
	}

	// 校验 required 字段
	if req, ok := schema["required"]; ok {
		reqSlice, isSlice := req.([]any)
		if !isSlice {
			result.AddError(path, "required 必须为字符串数组")
		} else {
			for i, item := range reqSlice {
				if _, isStr := item.(string); !isStr {
					result.AddError(path, fmt.Sprintf("required[%d] 必须为字符串", i))
				}
			}
		}
	}

	// 校验 enum 字段
	if e, ok := schema["enum"]; ok {
		if _, isSlice := e.([]any); !isSlice {
			result.AddError(path, "enum 必须为数组")
		}
	}
}

// ValidateData 使用 JSON Schema 校验数据。
// schema: JSON Schema 定义（通常为 type=object 的根 schema）
// data: 待校验的数据
func ValidateData(schema map[string]any, data map[string]any) *ValidationResult {
	result := NewValidResult()

	// 空 schema 不做任何校验
	if len(schema) == 0 {
		return result
	}

	// 如果 data 为 nil，视为空对象
	if data == nil {
		data = make(map[string]any)
	}

	validateValue("", schema, data, result)
	return result
}

// validateValue 递归校验单个值是否符合 schema。
func validateValue(path string, schema map[string]any, value any, result *ValidationResult) {
	if len(schema) == 0 {
		return
	}

	expectedType := ""
	if t, ok := schema["type"].(string); ok {
		expectedType = t
	}

	// 处理 null 值
	if value == nil {
		if expectedType != "" && expectedType != "null" {
			result.AddError(path, fmt.Sprintf("值不能为 null，期望类型 %s", expectedType))
		}
		return
	}

	// 校验 enum
	if enumValues, ok := schema["enum"].([]any); ok {
		if !isInEnum(value, enumValues) {
			result.AddError(path, fmt.Sprintf("值 %v 不在允许的枚举范围内", value))
		}
	}

	// 按类型分派校验
	switch expectedType {
	case "string":
		validateString(path, schema, value, result)
	case "number":
		validateNumber(path, schema, value, result)
	case "integer":
		validateInteger(path, schema, value, result)
	case "boolean":
		validateBoolean(path, value, result)
	case schemaTypeObject:
		validateObject(path, schema, value, result)
	case "array":
		validateArray(path, schema, value, result)
	case "null":
		if value != nil {
			result.AddError(path, "期望 null 值")
		}
	case "":
		// 没有显式指定 type，但如果有 properties 或 required，隐式按 object 处理
		if _, hasProps := schema["properties"]; hasProps {
			validateObject(path, schema, value, result)
		} else if _, hasReq := schema["required"]; hasReq {
			validateObject(path, schema, value, result)
		}
		// 否则只做 enum 等通用校验（已在上面处理）
	default:
		result.AddError(path, fmt.Sprintf("不支持的类型: %s", expectedType))
	}
}

// validateString 校验字符串类型值。
func validateString(path string, schema map[string]any, value any, result *ValidationResult) {
	str, ok := value.(string)
	if !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 string，实际为 %T", value))
		return
	}

	// minLength
	if minLen, ok := toFloat64(schema["minLength"]); ok {
		if float64(len(str)) < minLen {
			result.AddError(path, fmt.Sprintf("字符串长度不能小于 %d", int(minLen)))
		}
	}

	// maxLength
	if maxLen, ok := toFloat64(schema["maxLength"]); ok {
		if float64(len(str)) > maxLen {
			result.AddError(path, fmt.Sprintf("字符串长度不能大于 %d", int(maxLen)))
		}
	}

	// pattern
	if pattern, ok := schema["pattern"].(string); ok && pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			result.AddError(path, fmt.Sprintf("正则表达式编译失败: %s", pattern))
		} else if !re.MatchString(str) {
			result.AddError(path, fmt.Sprintf("字符串不匹配正则: %s", pattern))
		}
	}

	// format（仅做标记性校验，不做严格格式校验）
	// password、email、uri、date-time 等均视为 string，此处不做额外约束
}

// validateNumber 校验数值类型值。
func validateNumber(path string, schema map[string]any, value any, result *ValidationResult) {
	num, ok := toFloat64(value)
	if !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 number，实际为 %T", value))
		return
	}

	validateNumericConstraints(path, schema, num, result)
}

// validateInteger 校验整数类型值。
func validateInteger(path string, schema map[string]any, value any, result *ValidationResult) {
	num, ok := toFloat64(value)
	if !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 integer，实际为 %T", value))
		return
	}

	// 检查是否为整数
	if num != math.Trunc(num) {
		result.AddError(path, fmt.Sprintf("期望整数，实际为 %v", value))
		return
	}

	validateNumericConstraints(path, schema, num, result)
}

// validateNumericConstraints 校验数值约束（minimum/maximum）。
func validateNumericConstraints(path string, schema map[string]any, num float64, result *ValidationResult) {
	if min, ok := toFloat64(schema["minimum"]); ok {
		if num < min {
			result.AddError(path, fmt.Sprintf("值 %v 不能小于 %v", num, min))
		}
	}
	if max, ok := toFloat64(schema["maximum"]); ok {
		if num > max {
			result.AddError(path, fmt.Sprintf("值 %v 不能大于 %v", num, max))
		}
	}
}

// validateBoolean 校验布尔类型值。
func validateBoolean(path string, value any, result *ValidationResult) {
	if _, ok := value.(bool); !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 boolean，实际为 %T", value))
	}
}

// validateObject 校验对象类型值（含嵌套对象和 map/字典）。
func validateObject(path string, schema map[string]any, value any, result *ValidationResult) {
	obj, ok := value.(map[string]any)
	if !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 object，实际为 %T", value))
		return
	}

	var properties map[string]any
	if p, ok := schema["properties"].(map[string]any); ok {
		properties = p
	}

	// 校验 required 字段
	if required, ok := schema["required"].([]any); ok {
		for _, r := range required {
			fieldName, isStr := r.(string)
			if !isStr {
				continue
			}
			if _, exists := obj[fieldName]; !exists {
				result.AddError(joinPath(path, fieldName), "缺少必填字段")
			}
		}
	}

	// 校验每个字段
	for fieldName, fieldValue := range obj {
		fieldPath := joinPath(path, fieldName)

		// 如果字段在 properties 中定义，递归校验
		if properties != nil {
			if propDef, exists := properties[fieldName]; exists {
				propSchema, isMap := propDef.(map[string]any)
				if isMap {
					validateValue(fieldPath, propSchema, fieldValue, result)
				}
				continue
			}
		}

		// 字段不在 properties 中 → 检查 additionalProperties
		ap := schema["additionalProperties"]
		switch v := ap.(type) {
		case bool:
			if !v {
				result.AddError(fieldPath, "未知字段")
			}
		case map[string]any:
			// additionalProperties 为 sub-schema，用它校验额外字段的值
			validateValue(fieldPath, v, fieldValue, result)
		default:
			// 未声明 additionalProperties 且 properties 存在 → 默认不允许额外属性
			if properties != nil {
				result.AddError(fieldPath, "未知字段")
			}
		}
	}

	// 校验 properties 中定义但未在 required 中标记的字段（如果出现在数据中已在上面处理）
	// 这里不需要额外处理
}

// validateArray 校验数组类型值。
func validateArray(path string, schema map[string]any, value any, result *ValidationResult) {
	arr, ok := toSlice(value)
	if !ok {
		result.AddError(path, fmt.Sprintf("类型错误，期望 array，实际为 %T", value))
		return
	}

	// minItems
	if minItems, ok := toFloat64(schema["minItems"]); ok {
		if float64(len(arr)) < minItems {
			result.AddError(path, fmt.Sprintf("数组元素数量不能少于 %d", int(minItems)))
		}
	}

	// maxItems
	if maxItems, ok := toFloat64(schema["maxItems"]); ok {
		if float64(len(arr)) > maxItems {
			result.AddError(path, fmt.Sprintf("数组元素数量不能多于 %d", int(maxItems)))
		}
	}

	// items schema → 递归校验每个元素
	if itemsSchema, ok := schema["items"].(map[string]any); ok {
		for i, item := range arr {
			validateValue(indexPath(path, i), itemsSchema, item, result)
		}
	}
}

// ==================== 辅助函数 ====================

// toFloat64 将数值类型转换为 float64。
func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// toSlice 将数组类型转换为 []any。
func toSlice(v any) ([]any, bool) {
	switch arr := v.(type) {
	case []any:
		return arr, true
	case []string:
		result := make([]any, len(arr))
		for i, s := range arr {
			result[i] = s
		}
		return result, true
	case []int:
		result := make([]any, len(arr))
		for i, n := range arr {
			result[i] = n
		}
		return result, true
	case []float64:
		result := make([]any, len(arr))
		for i, f := range arr {
			result[i] = f
		}
		return result, true
	case []map[string]any:
		result := make([]any, len(arr))
		for i, m := range arr {
			result[i] = m
		}
		return result, true
	default:
		return nil, false
	}
}

// isInEnum 检查值是否在枚举列表中。
func isInEnum(value any, enumValues []any) bool {
	for _, e := range enumValues {
		if fmt.Sprintf("%v", value) == fmt.Sprintf("%v", e) {
			return true
		}
	}
	return false
}
