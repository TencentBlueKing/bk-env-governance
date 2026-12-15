package esdbm

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var dbmESMeta = plugin.ComponentTemplateMeta{
	Name:          "es",
	DisplayName:   "DBM ES",
	Description:   "基于蓝鲸 DBM 的 Elasticsearch 集群，仅支持托管创建。",
	Version:       "v1.0.1",
	Category:      plugin.CategoryMiddleware,
	ComponentType: types.ComponentTypeES,
	Layer:         "component",
	Tags:          []string{"es", "elasticsearch", "search", "dbm", "middleware"},
}

func dbmESTemplate(specPresets map[string]SpecPreset) *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		dbmESMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderDBM},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 ES",
				Description: "通过 DBM 创建并全生命周期管理 Elasticsearch 集群",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newManagedCreateAction(specPresets),
					Delete:      newManagedDeleteAction(),
					Get:         newManagedGetAction(),
					HealthCheck: newManagedHealthCheckAction(),
				},
			},
		},
	)
}

func newManagedCreateAction(specPresets map[string]SpecPreset) *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "通过 DBM 创建新的 ES 集群",
		TimeoutSeconds: 1900,
		RetryCount:     3,
		InputSchema:    dbmESManagedInputSchema(specPresets),
		OutputSchema:   dbmESOutputSchema(),
	}
}

func dbmESManagedInputSchema(specPresets map[string]SpecPreset) map[string]interface{} {
	schema := plugin.MustSchema(dbmESManagedInputSchemaJSON)
	properties := schema["properties"].(map[string]interface{})
	properties["bk_biz_id"] = plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID")
	properties["spec"] = esSpecField(specPresets)
	properties["spec_detail"] = esSpecDetailField(specPresets)
	for _, role := range []string{"master", "hot", "cold", "client"} {
		properties[role+"_spec_id"] = customIntegerField(role + " 规格 ID")
		properties[role+"_count"] = customIntegerField(role + " 节点数")
	}
	return schema
}

func esSpecField(specPresets map[string]SpecPreset) map[string]interface{} {
	return map[string]interface{}{
		"type": "string", "title": "规格",
		"enum":         esSpecEnum(specPresets),
		"default":      esDefaultSpec(specPresets),
		"ui:component": map[string]interface{}{"name": "select", "datasource": esSpecDatasource(specPresets)},
	}
}

func esSpecDetailField(specPresets map[string]SpecPreset) map[string]interface{} {
	details := mustJSON(esSpecDetails(specPresets))
	return map[string]interface{}{
		"type": "string", "title": "规格说明",
		"ui:component": map[string]interface{}{"disabled": true},
		"ui:reactions": []map[string]interface{}{
			{
				"source": []string{"spec"},
				"then": map[string]interface{}{"state": map[string]interface{}{
					"value": fmt.Sprintf("{{ (%s)[$dep[0].value] || '' }}", details),
				}},
			},
			{
				"lifetime": "init",
				"then": map[string]interface{}{"state": map[string]interface{}{
					"value": fmt.Sprintf("{{ (%s)[$rootData.spec || '%s'] || '' }}", details, esDefaultSpec(specPresets)),
				}},
			},
		},
	}
}

// customIntegerField 构造仅在 spec == "__custom__" 时展示的自定义规格字段。
func customIntegerField(title string) map[string]interface{} {
	field := plugin.MustSchema(dbmESCustomSpecFieldSchemaJSON)
	field["title"] = title
	return field
}

func esSpecEnum(specPresets map[string]SpecPreset) []string {
	names := make([]string, 0, len(specPresets)+1)
	for name := range specPresets {
		names = append(names, name)
	}
	sort.Strings(names)
	return append(names, customSpecName)
}

func esDefaultSpec(specPresets map[string]SpecPreset) string {
	names := esSpecEnum(specPresets)
	if len(names) == 1 {
		return customSpecName
	}
	return names[0]
}

func esSpecDatasource(specPresets map[string]SpecPreset) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(specPresets)+1)
	for _, key := range esSpecEnum(specPresets) {
		if key == customSpecName {
			result = append(result, map[string]interface{}{"label": "自定义（手动填写规格）", "value": key})
			continue
		}
		label := specPresets[key].Name
		if label == "" {
			label = key
		}
		result = append(result, map[string]interface{}{"label": label, "value": key})
	}
	return result
}

func esSpecDetails(specPresets map[string]SpecPreset) map[string]string {
	result := map[string]string{customSpecName: "自定义（手动填写各角色规格）"}
	for key, preset := range specPresets {
		result[key] = preset.Description
	}
	return result
}

func mustJSON(value interface{}) string {
	bytes, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(bytes)
}

func newManagedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action: string(types.ActionDelete), Description: "删除 DBM ES 集群",
		TimeoutSeconds: 1900, RetryCount: 3, InputSchema: dbmESRuntimeSchema(),
	}
}

func newManagedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action: string(types.ActionGet), Description: "获取 DBM ES 集群状态",
		TimeoutSeconds: 30, RetryCount: 1, InputSchema: dbmESRuntimeSchema(), OutputSchema: dbmESOutputSchema(),
	}
}

func newManagedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action: string(types.ActionHealthCheck), Description: "检查 DBM ES 集群健康状态",
		TimeoutSeconds: 30, RetryCount: 1, InputSchema: dbmESRuntimeSchema(),
	}
}

func dbmESRuntimeSchema() map[string]interface{} {
	return plugin.MustSchema(dbmESRuntimeSchemaJSON)
}

func dbmESOutputSchema() map[string]interface{} {
	return plugin.MustSchema(dbmESOutputSchemaJSON)
}
