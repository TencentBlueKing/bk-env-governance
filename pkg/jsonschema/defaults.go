// Package jsonschema provides package functionality.
package jsonschema

const schemaTypeObject = "object"

// ApplyDefaults 根据 Schema 中定义的 default 值填充缺失字段。
// 返回填充默认值后的新 map（不会修改原始 data）。
// 仅处理 type=object 的顶层和嵌套对象，不处理数组元素的默认值。
func ApplyDefaults(schema map[string]any, data map[string]any) map[string]any {
	if len(schema) == 0 {
		return data
	}

	// 复制一份 data，避免修改原始数据
	result := make(map[string]any, len(data))
	for k, v := range data {
		result[k] = v
	}

	applyObjectDefaults(schema, result)
	return result
}

// applyObjectDefaults 递归处理 object 类型的默认值填充。
func applyObjectDefaults(schema map[string]any, data map[string]any) {
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		return
	}

	for propName, propDef := range properties {
		propSchema, isMap := propDef.(map[string]any)
		if !isMap {
			continue
		}

		_, exists := data[propName]

		// 如果字段不存在，尝试填充默认值
		if !exists {
			if defaultVal, hasDefault := propSchema["default"]; hasDefault {
				data[propName] = defaultVal
			}
			continue
		}

		// 如果字段存在且为 object 类型，递归处理嵌套对象的默认值
		propType := ""
		if pt, ok := propSchema["type"].(string); ok {
			propType = pt
		}
		if propType == schemaTypeObject {
			if nestedObj, isObj := data[propName].(map[string]any); isObj {
				applyObjectDefaults(propSchema, nestedObj)
			}
		}
	}
}
