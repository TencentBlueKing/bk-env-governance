package binaryapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func TestTemplate(t *testing.T) {
	p := New(testConfig(), nil)
	tmpl := p.Template()
	assert.Equal(t, "binary-app", tmpl.Name)
	assert.Equal(t, "binary_app", tmpl.ComponentType)
	assert.Equal(t, "application", tmpl.Layer)
	assert.Equal(t, plugin.CategoryApplication, tmpl.Category)
	assert.Equal(t, string(types.ProviderSystem), tmpl.Provider)

	def := tmpl.Application
	require.NotNil(t, def)
	assert.Equal(t, "binary", def.GetFlow())
	assert.Equal(t, []string{"cvm", "sandbox"}, def.GetCarrierTypes())
	assert.Equal(t, "instances", def.GetEndpointKind())
	assert.True(t, def.GetDynamicReleaseSteps())
	assert.Empty(t, def.GetReleaseSteps())

	lc := tmpl.InstanceTypes[types.InstanceTypeManaged].Lifecycle
	require.NotNil(t, lc.Create)
	require.NotNil(t, lc.Update)
	require.NotNil(t, lc.Delete)
	require.NotNil(t, lc.Get)

	schema := lc.Create.InputSchema
	assert.Equal(t, []string{"carrier", "package"}, schema["required"])
	props := schema["properties"].(map[string]any)
	for _, key := range []string{"carrier", "package", "config_templates", "deploy"} {
		assert.Contains(t, props, key)
	}
	carrier := props["carrier"].(map[string]any)["properties"].(map[string]any)
	for _, key := range []string{"type", "name"} {
		field := carrier[key].(map[string]any)
		assert.Equal(t, "immutable", field["x-update"])
		assert.Equal(t, "forbid", field["x-ref"])
	}
	pkg := props["package"].(map[string]any)["properties"].(map[string]any)
	for _, key := range []string{"source", "version", "target", "bkrepo", "host", "cfs"} {
		assert.Contains(t, pkg, key)
	}
	for _, key := range []string{"target", "bkrepo", "host", "cfs"} {
		reactions, ok := pkg[key].(map[string]any)["ui:reactions"].([]map[string]any)
		require.True(t, ok, "package.%s 应配置 ui:reactions 条件显隐", key)
		assert.Len(t, reactions, 2)
	}
	assert.Equal(t, "immutable", pkg["source"].(map[string]any)["x-update"])
	assert.NotContains(t, pkg["version"], "pattern", "version 可为 {{ }} 引用，由业务校验在渲染后检查")
	assert.Equal(t, "path", props["config_templates"].(map[string]any)["x-key"])
	deploy := props["deploy"].(map[string]any)["properties"].(map[string]any)
	assert.Equal(t, "name", deploy["scripts"].(map[string]any)["x-key"])
	seq := deploy["sequences"].(map[string]any)["properties"].(map[string]any)
	for _, key := range []string{"create", "update", "delete"} {
		assert.Contains(t, seq, key)
	}

	out := lc.Create.OutputSchema["properties"].(map[string]any)
	assert.Contains(t, out, "package_source")
	assert.Contains(t, out, "package_version")
}

func TestLifecycle(t *testing.T) {
	p := New(testConfig(), nil)
	ctx := context.Background()
	_, err := p.Create(ctx, map[string]any{})
	assert.Error(t, err)
	_, err = p.Update(ctx, map[string]any{})
	assert.Error(t, err)
	out, err := p.Delete(ctx, map[string]any{})
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{}, out)
	out, err = p.Get(ctx, map[string]any{})
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{}, out)
	_, ok := p.(pkgplugin.ReleaseStepExecutor)
	assert.True(t, ok)
}

func TestEnrichConfig(t *testing.T) {
	p := New(testConfig(), nil).(plugin.ConfigEnricher)
	config := map[string]any{"package": map[string]any{}}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator: " alice ", ComponentID: "comp-1",
		RequestContext: map[string]string{"space_id": "sp", "environment_id": "42", "component_name": "game_svr"},
	})
	assert.Equal(t, "alice", config[keyOperator])
	assert.Equal(t, "sp", config[keySpaceID])
	assert.Equal(t, "42", config[keyEnvironmentID])
	assert.Equal(t, "comp-1", config[keyComponentID])
	assert.Equal(t, "game_svr", config[keyComponentName])
	p.EnrichConfig(types.ActionCreate, nil, plugin.ActionContext{})
}
