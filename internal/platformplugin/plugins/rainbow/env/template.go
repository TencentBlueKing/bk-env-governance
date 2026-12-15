// Package env provides the rainbow_env atomic component plugin.
package env

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func rainbowEnvTemplate() *plugin.TemplateDefinition {
	meta := plugin.ComponentTemplateMeta{
		Name:          "rainbow-env",
		DisplayName:   "七彩石环境",
		Description:   "在指定七彩石项目下创建子环境，输出 app_id/env_name/env_type 信息。",
		Version:       "v1.0.1",
		Category:      plugin.CategoryMiddleware,
		ComponentType: types.ComponentTypeRainbowEnv,
		Layer:         "component",
		Tags:          []string{"rainbow", "config", "env"},
	}

	return plugin.BuildTemplateDefinition(
		meta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管七彩石环境",
				Description: "在七彩石项目下创建并管理子环境",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建七彩石环境",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    rainbowEnvCreateInputSchema(),
						OutputSchema:   rainbowEnvOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除七彩石环境",
						TimeoutSeconds: 30,
						RetryCount:     2,
						InputSchema:    rainbowEnvIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询七彩石环境",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    rainbowEnvIdentifierSchema(),
						OutputSchema:   rainbowEnvOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "七彩石环境健康检查",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    rainbowEnvIdentifierSchema(),
					},
				},
			},
		},
	)
}

func rainbowEnvCreateInputSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowEnvCreateInputSchemaJSON)
}

func rainbowEnvIdentifierSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowEnvIdentifierSchemaJSON)
}

func rainbowEnvOutputSchema() map[string]interface{} {
	return plugin.MustSchema(rainbowEnvOutputSchemaJSON)
}
