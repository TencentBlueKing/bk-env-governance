package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestRainbowAppTemplate_DeclaresCreateOnlyLifecycle(t *testing.T) {
	tmpl := rainbowAppTemplate()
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

func TestRainbowAppCreateInputSchema_ExcludesAuthAndDeptFields(t *testing.T) {
	schema := rainbowAppCreateInputSchema()
	props, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	assert.Contains(t, props, "app_name")
	assert.Contains(t, props, "project_managers")
	assert.Contains(t, props, "description")
	assert.Contains(t, props, "pull_switch")
	assert.NotContains(t, props, "user_id")
	assert.NotContains(t, props, "user_key")
	assert.NotContains(t, props, "dept")

	required, ok := schema["required"].([]interface{})
	require.True(t, ok)
	assert.Equal(t, []interface{}{"app_name"}, required)

	managers, ok := props["project_managers"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "string", managers["type"])
	assert.Equal(t, "", managers["default"])
	assert.NotContains(t, managers, "items")
	assert.NotContains(t, managers, "ui:rules")
	assert.Equal(t, "选填。多个负责人用英文分号（;）分隔；未填写时，创建者即为负责人。", managers["description"])

	pullSwitch, ok := props["pull_switch"].(map[string]interface{})
	require.True(t, ok)
	enumVals, ok := pullSwitch["enum"].([]any)
	require.True(t, ok)
	assert.Equal(t, []any{pullSwitchOpen, pullSwitchClose}, enumVals)
	assert.Equal(t, pullSwitchOpen, pullSwitch["default"])
}

func TestRainbowAppTemplate_BuildsFromBuilder(t *testing.T) {
	tmpl := rainbowAppTemplate()
	assert.Equal(t, "rainbow-app", tmpl.Name)
	assert.Equal(t, "v1.0.2", tmpl.Version)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, string(types.ComponentTypeRainbowApp), tmpl.ComponentType)
	assert.Equal(t, string(types.ProviderSystem), tmpl.Provider)
	assert.Equal(t, plugin.CategoryMiddleware, tmpl.Category)
}
