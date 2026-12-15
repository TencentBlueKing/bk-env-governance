// Package app provides the rainbow_app atomic component plugin.
package app

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func rainbowAppTemplate() *plugin.TemplateDefinition {
	meta := plugin.ComponentTemplateMeta{
		Name:          "rainbow-app",
		DisplayName:   "七彩石项目",
		Description:   "通过七彩石 Admin API 声明式创建七彩石项目，输出 app_id 供下游组件依赖引用。",
		Version:       "v1.0.2",
		Category:      plugin.CategoryMiddleware,
		ComponentType: types.ComponentTypeRainbowApp,
		Layer:         "component",
		Tags:          []string{"rainbow", "config", "app"},
	}

	return plugin.BuildTemplateDefinition(
		meta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管七彩石项目",
				Description: "创建并管理七彩石项目",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建七彩石项目",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    rainbowAppCreateInputSchema(),
						OutputSchema:   rainbowAppOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除七彩石项目",
						TimeoutSeconds: 30,
						RetryCount:     2,
						InputSchema:    rainbowAppIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询七彩石项目",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    rainbowAppIdentifierSchema(),
						OutputSchema:   rainbowAppOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "七彩石项目健康检查",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    rainbowAppIdentifierSchema(),
					},
				},
			},
		},
	)
}

func rainbowAppCreateInputSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowAppCreateInputSchemaJSON)
}

func rainbowAppIdentifierSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowAppIdentifierSchemaJSON)
}

func rainbowAppOutputSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowAppOutputSchemaJSON)
}
