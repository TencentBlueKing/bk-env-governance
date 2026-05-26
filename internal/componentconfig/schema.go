// Package componentconfig provides helpers for component input schema resolution.
package componentconfig

import (
	"encoding/json"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ResolveInputSchema 从组件模板解析实例类型的 input JSON Schema。
// InstanceTypes JSON 使用 proto json tag 的 camelCase：
// committed=false 读 lifecycle.create.inputSchema，
// committed=true 读 lifecycle.update.inputSchema。
func ResolveInputSchema(
	template *model.ComponentTemplate,
	instanceType string,
	committed bool,
) (map[string]any, error) {
	if template == nil {
		return nil, nil
	}

	// 优先从 InstanceTypes 中查找指定 instanceType 的 schema
	if len(template.InstanceTypes) > 0 && instanceType != "" {
		var instanceTypes map[string]any
		if err := json.Unmarshal(template.InstanceTypes, &instanceTypes); err != nil {
			return nil, err
		}
		if itData, ok := instanceTypes[instanceType]; ok {
			if itMap, ok := itData.(map[string]any); ok {
				if lifecycle, ok := itMap["lifecycle"].(map[string]any); ok {
					actionKey := "create"
					if committed {
						actionKey = "update"
					}
					if actionData, ok := lifecycle[actionKey].(map[string]any); ok {
						if inputSchema, ok := actionData["inputSchema"].(map[string]any); ok && len(inputSchema) > 0 {
							return inputSchema, nil
						}
					}
				}
			}
		}
	}

	if committed {
		return nil, nil
	}

	// 回退到 template.InputSchema
	if len(template.InputSchema) > 0 {
		var schema map[string]any
		if err := json.Unmarshal(template.InputSchema, &schema); err != nil {
			return nil, err
		}
		return schema, nil
	}

	return nil, nil
}

// FilterSchemaFields returns only fields declared in schema.properties.
func FilterSchemaFields(data map[string]any, schema map[string]any) map[string]any {
	allowed := schemaProperties(schema)
	filtered := make(map[string]any, len(allowed))
	for key, val := range data {
		if _, ok := allowed[key]; ok {
			filtered[key] = val
		}
	}
	return filtered
}

// MergeSchemaFields overlays fields declared in schema.properties onto base JSON.
func MergeSchemaFields(base model.JSON, data map[string]any, schema map[string]any) (model.JSON, error) {
	merged, err := decodeObject(base)
	if err != nil {
		return nil, err
	}
	for key, val := range FilterSchemaFields(data, schema) {
		merged[key] = val
	}
	bytes, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	return model.JSON(bytes), nil
}

func schemaProperties(schema map[string]any) map[string]struct{} {
	properties, _ := schema["properties"].(map[string]any)
	allowed := make(map[string]struct{}, len(properties))
	for key := range properties {
		allowed[key] = struct{}{}
	}
	return allowed
}

func decodeObject(raw model.JSON) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		return map[string]any{}, nil
	}
	return data, nil
}
