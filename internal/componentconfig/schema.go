// Package componentconfig provides helpers for component input schema resolution.
package componentconfig

import (
	"encoding/json"

	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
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
// readOnly 字段若出现在提交数据中会保留，供校验使用；合并写路径另见 writableSchemaProperties。
func FilterSchemaFields(data map[string]any, schema map[string]any) map[string]any {
	return filterByProperties(data, schemaProperties(schema))
}

// BackfillReadOnlyFields 用 baseline 中的值补齐 schema 里标记为 readOnly 且提交数据缺失的字段。
// 用于已部署实例更新校验：前端可能不回传锁定字段，但 update schema 仍可能将其列为 required。
func BackfillReadOnlyFields(data map[string]any, baseline model.JSON, schema map[string]any) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	base, err := decodeObject(baseline)
	if err != nil || len(base) == 0 {
		return data
	}
	properties, _ := schema["properties"].(map[string]any)
	for key, property := range properties {
		definition, ok := property.(map[string]any)
		if !ok {
			continue
		}
		readOnly, _ := definition["readOnly"].(bool)
		if !readOnly {
			continue
		}
		if _, exists := data[key]; exists {
			continue
		}
		if value, ok := base[key]; ok {
			data[key] = value
		}
	}
	return data
}

// MergeSchemaFields overlays fields declared in schema.properties onto base JSON.
func MergeSchemaFields(base model.JSON, data map[string]any, schema map[string]any) (model.JSON, error) {
	merged, err := mergeSchemaFields(base, data, schema)
	if err != nil {
		return nil, err
	}
	bytes, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	return model.JSON(bytes), nil
}

// MergeSchemaFieldsReplacingLifecycleHooks overlays schema fields and replaces hooks with the submitted snapshot.
func MergeSchemaFieldsReplacingLifecycleHooks(
	base model.JSON, data map[string]any, schema map[string]any,
) (model.JSON, error) {
	return mergeSchemaFieldsWithLifecycleHooks(base, data, schema, true)
}

// MergeSchemaFieldsPreservingLifecycleHooks overlays schema fields and updates hooks only when submitted.
func MergeSchemaFieldsPreservingLifecycleHooks(
	base model.JSON, data map[string]any, schema map[string]any,
) (model.JSON, error) {
	return mergeSchemaFieldsWithLifecycleHooks(base, data, schema, false)
}

// HasResourceConfigChanged compares component resource config while ignoring lifecycle hooks.
func HasResourceConfigChanged(current, desired model.JSON) (bool, error) {
	currentWithoutHooks, err := removeHooksField(current)
	if err != nil {
		return false, err
	}
	desiredWithoutHooks, err := removeHooksField(desired)
	if err != nil {
		return false, err
	}
	return !jsonutil.SemanticEqual(currentWithoutHooks, desiredWithoutHooks), nil
}

// DecodeObject decodes a JSON object, treating empty input as an empty object.
func DecodeObject(raw model.JSON) (map[string]any, error) {
	return decodeObject(raw)
}

func mergeSchemaFieldsWithLifecycleHooks(
	base model.JSON, data map[string]any, schema map[string]any, replaceHooks bool,
) (model.JSON, error) {
	merged, err := mergeSchemaFields(base, data, schema)
	if err != nil {
		return nil, err
	}
	if hooks, ok := data["hooks"]; ok {
		merged["hooks"] = hooks
	} else if replaceHooks {
		delete(merged, "hooks")
	}
	bytes, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	return model.JSON(bytes), nil
}

func mergeSchemaFields(base model.JSON, data map[string]any, schema map[string]any) (map[string]any, error) {
	merged, err := decodeObject(base)
	if err != nil {
		return nil, err
	}
	// 合并只覆盖可写字段；readOnly 始终保留 baseline，避免被提交值覆盖。
	for key, val := range filterByProperties(data, writableSchemaProperties(schema)) {
		merged[key] = val
	}
	return merged, nil
}

func filterByProperties(data map[string]any, allowed map[string]struct{}) map[string]any {
	filtered := make(map[string]any, len(allowed))
	for key, val := range data {
		if _, ok := allowed[key]; ok {
			filtered[key] = val
		}
	}
	return filtered
}

func schemaProperties(schema map[string]any) map[string]struct{} {
	properties, _ := schema["properties"].(map[string]any)
	allowed := make(map[string]struct{}, len(properties))
	for key := range properties {
		allowed[key] = struct{}{}
	}
	return allowed
}

func writableSchemaProperties(schema map[string]any) map[string]struct{} {
	properties, _ := schema["properties"].(map[string]any)
	allowed := make(map[string]struct{}, len(properties))
	for key, property := range properties {
		if definition, ok := property.(map[string]any); ok {
			if readOnly, _ := definition["readOnly"].(bool); readOnly {
				continue
			}
		}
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

func removeHooksField(raw model.JSON) (model.JSON, error) {
	data, err := decodeObject(raw)
	if err != nil {
		return nil, err
	}
	delete(data, "hooks")
	bytes, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return model.JSON(bytes), nil
}
