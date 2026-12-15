package esdbm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func testSpecPresets() map[string]SpecPreset {
	return map[string]SpecPreset{
		"standard": {Name: "标准版", Description: "3 master + 2 hot"},
		"large":    {Name: "大规格", Description: "3 master + 6 hot"},
	}
}

func TestDBMESTemplate_DeclaresManagedOnlyLifecycle(t *testing.T) {
	tmpl := dbmESTemplate(testSpecPresets())
	require.NotNil(t, tmpl)
	assert.Equal(t, "es", tmpl.Name)
	assert.Equal(t, string(types.ComponentTypeES), tmpl.ComponentType)
	assert.Equal(t, string(types.ProviderDBM), tmpl.Provider)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v1.0.1", tmpl.Version)

	managed, ok := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.True(t, ok)
	require.NotNil(t, managed.Lifecycle)
	assert.NotNil(t, managed.Lifecycle.Create)
	assert.Nil(t, managed.Lifecycle.Update) // create-only：已部署集群锁定配置
	assert.NotNil(t, managed.Lifecycle.Delete)
	assert.NotNil(t, managed.Lifecycle.Get)
	assert.NotNil(t, managed.Lifecycle.HealthCheck)
}

func TestDBMESManagedInputSchema_Fields(t *testing.T) {
	schema := dbmESManagedInputSchema(testSpecPresets())
	props, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	for _, field := range []string{
		"bk_biz_id", "db_app_abbr", "cluster_name", "db_version", "spec", "spec_detail",
		"bk_cloud_id", "city_code", "master_spec_id", "master_count", "hot_spec_id", "hot_count",
		"cold_spec_id", "cold_count", "client_spec_id", "client_count", "remark",
	} {
		assert.Contains(t, props, field)
	}

	assert.Equal(t,
		[]interface{}{"bk_biz_id", "db_app_abbr", "cluster_name", "db_version", "spec"},
		schema["required"],
	)
	assert.Len(t, schema["ui:order"], len(props))

	remark := props["remark"].(map[string]interface{})
	assert.Equal(t, "string", remark["type"])
	assert.Equal(t, "申请备注", remark["title"])
	assert.Equal(t, float64(200), remark["maxLength"])
	assert.NotContains(t, remark, "ui:rules")
}

// TestDBMESManagedInputSchema_DefaultsMatchConstants 防止 schema JSON 中的字面量与 Go 侧默认值脱节。
func TestDBMESManagedInputSchema_DefaultsMatchConstants(t *testing.T) {
	props := dbmESManagedInputSchema(testSpecPresets())["properties"].(map[string]interface{})

	dbVersion := props["db_version"].(map[string]interface{})
	assert.Equal(t, defaultDBVersion, dbVersion["default"])
	require.Contains(t, dbVersion, "enum")
	assert.Contains(t, dbVersion["enum"], defaultDBVersion)

	assert.Equal(t, "", props["city_code"].(map[string]interface{})["default"])

	reactions := props["master_count"].(map[string]interface{})["ui:reactions"].([]interface{})
	require.Len(t, reactions, 2)
	for _, reaction := range reactions {
		state := reaction.(map[string]interface{})["then"].(map[string]interface{})["state"]
		assert.Contains(t, state.(map[string]interface{})["visible"], customSpecName)
	}
}

func TestDBMESManagedInputSchema_SpecOptions(t *testing.T) {
	tests := []struct {
		name        string
		specPresets map[string]SpecPreset
		wantEnum    []string
		wantDefault string
	}{
		{
			name:        "with presets",
			specPresets: testSpecPresets(),
			wantEnum:    []string{"large", "standard", customSpecName},
			wantDefault: "large",
		},
		{
			name:        "no presets falls back to custom",
			specPresets: nil,
			wantEnum:    []string{customSpecName},
			wantDefault: customSpecName,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			props := dbmESManagedInputSchema(tt.specPresets)["properties"].(map[string]interface{})
			spec := props["spec"].(map[string]interface{})
			assert.Equal(t, tt.wantEnum, spec["enum"])
			assert.Equal(t, tt.wantDefault, spec["default"])

			datasource := spec["ui:component"].(map[string]interface{})["datasource"]
			assert.Len(t, datasource, len(tt.wantEnum))

			detail := props["spec_detail"].(map[string]interface{})
			assert.Len(t, detail["ui:reactions"], 2)
		})
	}
}

func TestDBMESRuntimeAndOutputSchema(t *testing.T) {
	assert.Equal(t, map[string]interface{}{"type": "object"}, dbmESRuntimeSchema())

	outProps, ok := dbmESOutputSchema()["properties"].(map[string]interface{})
	require.True(t, ok)
	for _, field := range []string{
		"cluster_id", "domain", "port", "version", "bk_biz_id",
		"create_time", "ticket_id", "ticket_url", "remark", "status",
	} {
		assert.Contains(t, outProps, field)
	}
}
