package env

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestRainbowEnvTemplate_DeclaresCreateOnlyLifecycle(t *testing.T) {
	tmpl := rainbowEnvTemplate()
	require.NotNil(t, tmpl)
	managed, ok := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.True(t, ok)
	require.NotNil(t, managed.Lifecycle)

	assert.NotNil(t, managed.Lifecycle.Create)
	assert.Nil(t, managed.Lifecycle.Update) // create-only：已部署实例锁定配置
	assert.NotNil(t, managed.Lifecycle.Delete)
	assert.NotNil(t, managed.Lifecycle.Get)
	assert.NotNil(t, managed.Lifecycle.HealthCheck)
}

func TestRainbowEnvCreateInputSchema_Fields(t *testing.T) {
	schema := rainbowEnvCreateInputSchema()
	props, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	assert.Contains(t, props, "app_id")
	assert.Contains(t, props, "env_name")
	assert.Contains(t, props, "env_type")
	assert.Contains(t, props, "env_desc")
	assert.NotContains(t, props, "user_id")
	assert.NotContains(t, props, "user_key")

	required, ok := schema["required"].([]interface{})
	require.True(t, ok)
	assert.Equal(t, []interface{}{"app_id", "env_name", "env_type"}, required)

	envType, ok := props["env_type"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, []interface{}{"DEVELOPMENT", "TESTING", "STAGING", "PRODUCTION"}, envType["enum"])
}

func TestRainbowEnvIdentifierAndOutputSchema(t *testing.T) {
	idSchema := rainbowEnvIdentifierSchema()
	idProps, ok := idSchema["properties"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, idProps, "app_id")
	assert.Contains(t, idProps, "env_name")

	outSchema := rainbowEnvOutputSchema()
	outProps, ok := outSchema["properties"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, outProps, "app_id")
	assert.Contains(t, outProps, "env_name")
	assert.Contains(t, outProps, "env_type")
	assert.Contains(t, outProps, "env_desc")
	assert.Contains(t, outProps, "status")
}

func TestRainbowEnvTemplate_BuildsFromBuilder(t *testing.T) {
	tmpl := rainbowEnvTemplate()
	assert.Equal(t, "rainbow-env", tmpl.Name)
	assert.Equal(t, "v1.0.1", tmpl.Version)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, string(types.ComponentTypeRainbowEnv), tmpl.ComponentType)
	assert.Equal(t, string(types.ProviderSystem), tmpl.Provider)
	assert.Equal(t, plugin.CategoryMiddleware, tmpl.Category)
}
