// Package component provides package functionality.
package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestComponentTemplate_Register verifies component templates can be registered.
func TestComponentTemplate_Register(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	resp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}

// TestComponentTemplate_SubResourceDeclarations 验证父子资源模型的模板声明（AC-001）：
// 声明 layer / subResourceTypes / policyContracts / specSchema 的模板注册后可原样读取；
// 未声明的存量模板注册与读取不受影响。
func TestComponentTemplate_SubResourceDeclarations(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Component.RegisterTemplate(
		ctx, spaceID, fixtures.NewComponentTemplateWithSubResourcesPayload(),
	)
	require.NoError(t, err)
	templateID := getString(t, getMap(t, createResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	getResp, err := client.Component.GetTemplate(ctx, templateID)
	require.NoError(t, err)
	tpl := getMap(t, getResp.JSON, "template")

	require.Equal(t, "resource", getString(t, tpl, "layer"))

	subTypes := getSlice(t, tpl, "subResourceTypes")
	require.Len(t, subTypes, 3)
	rs, ok := subTypes[2].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "rs", getString(t, rs, "name"))
	require.Equal(t, []interface{}{"target_group"}, getSlice(t, rs, "parentTypes"))

	contracts := getSlice(t, tpl, "policyContracts")
	require.Len(t, contracts, 2)
	listeners, ok := contracts[0].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "listeners", getString(t, listeners, "field"))
	require.Equal(t, []interface{}{"protocol", "port"}, getSlice(t, listeners, "uniqueBy"))
	require.Equal(t, "{protocol}-{port}", getString(t, listeners, "keyFormat"))

	managed := getMap(t, getMap(t, tpl, "instanceTypes"), "managed")
	vpc := getMap(t, getMap(t, getMap(t, managed, "specSchema"), "properties"), "cloud_vpc_id")
	require.Equal(t, "immutable", getString(t, vpc, "x-update"))

	legacyResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	legacyID := getString(t, getMap(t, legacyResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, legacyID)
	})
	legacyGet, err := client.Component.GetTemplate(ctx, legacyID)
	require.NoError(t, err)
	legacy := getMap(t, legacyGet.JSON, "template")
	require.Empty(t, legacy["layer"])
	require.Empty(t, legacy["subResourceTypes"])
	require.Empty(t, legacy["policyContracts"])
}

// TestComponentTemplate_InvalidSubResourceDeclarations 验证策略展开未声明的子资源类型时注册被拒绝。
func TestComponentTemplate_InvalidSubResourceDeclarations(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	payload := fixtures.NewComponentTemplateWithSubResourcesPayload()
	payload["subResourceTypes"] = []interface{}{
		map[string]interface{}{"name": "listener"},
	}
	resp, err := client.Component.RegisterTemplate(ctx, spaceID, payload)
	require.Error(t, err)
	if resp != nil {
		require.Contains(t, string(resp.Body), "模板声明校验失败")
	}
}

// builtinTemplateLayers 内置平台插件模板的目标层级映射（provider/componentType → layer）。
var builtinTemplateLayers = map[string]string{
	// 资源层 resource
	"system/cluster":   "resource",
	"local/cluster":    "resource",
	"system/namespace": "resource",
	"system/cvm":       "resource",
	"system/sandbox":   "resource",
	// 组件层 component
	"system/mysql":        "component",
	"dbm/mysql":           "component",
	"dbm/mysql_account":   "component",
	"dbm/redis":           "component",
	"dbm/kafka":           "component",
	"dbm/es":              "component",
	"system/etcd":         "component",
	"system/tcaplus":      "component",
	"system/cos":          "component",
	"system/clb":          "component",
	"system/target_group": "component",
	"system/listener":     "component",
	"system/gslb":         "component",
	"system/udns":         "component",
	"system/rainbow_env":  "component",
	"system/rainbow_app":  "component",
	// 应用层 application
	"system/binary_app":   "application",
	"system/helm_release": "application",
}

// TestComponentTemplate_BuiltinTemplatesDeclareLayer 验证内置平台插件注册到系统空间的模板均声明了非空 layer，
// 且层级取值符合资源/组件/应用三层划分（Story 139965893 AC-1）。
func TestComponentTemplate_BuiltinTemplatesDeclareLayer(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Component.ListTemplates(ctx, "-", 1, 200)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	templates := dbmGetSliceOptional(resp.JSON, "templates")
	require.NotNil(t, templates, "系统空间模板列表不应为空")

	found := map[string]string{}
	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		componentType := dbmGetStringOptional(tpl, "componentType")
		if componentType == "" {
			componentType = dbmGetStringOptional(tpl, "component_type")
		}
		key := provider + "/" + componentType
		wantLayer, isBuiltin := builtinTemplateLayers[key]
		if !isBuiltin {
			continue
		}
		gotLayer := dbmGetStringOptional(tpl, "layer")
		require.Equal(t, wantLayer, gotLayer, "内置模板 %s 的 layer 应为 %s", key, wantLayer)
		found[key] = gotLayer
	}

	// 核心常驻开启的内置模板必须在列表中出现且校验通过
	for _, mustExist := range []string{
		"system/cluster", "system/namespace", "system/mysql", "system/etcd", "system/helm_release",
		"dbm/mysql", "dbm/mysql_account", "dbm/redis", "dbm/kafka", "dbm/es",
	} {
		_, ok := found[mustExist]
		require.True(t, ok, "系统空间应已注册内置模板 %s", mustExist)
	}
}
