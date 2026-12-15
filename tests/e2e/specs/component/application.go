package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

type applicationFixture struct {
	spaceID       string
	envID         string
	appTemplateID string
	carrierName   string
	otherName     string
}

// newApplicationFixture 准备载体组件（cvm 类型）、非载体组件（mysql 类型）与应用模板。
func newApplicationFixture(t testctx.T) *applicationFixture {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	envID := getString(t, getMap(t, envResp.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	registerTemplate := func(payload map[string]interface{}) string {
		resp, err := client.Component.RegisterTemplate(ctx, spaceID, payload)
		require.NoError(t, err)
		id := getString(t, getMap(t, resp.JSON, "template"), "templateId")
		t.Cleanup(func() {
			_, _ = client.Component.DeleteTemplate(ctx, id)
		})
		_, err = client.Component.SetTemplateStatus(ctx, id, "published")
		require.NoError(t, err)
		return id
	}
	createInstance := func(templateID string) string {
		payload := fixtures.NewComponentInstancePayload(templateID)
		resp, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.NoError(t, err)
		return getString(t, getMap(t, resp.JSON, "instance"), "name")
	}

	carrierTpl := fixtures.NewComponentTemplatePayload()
	carrierTpl["componentType"] = "cvm"
	carrierName := createInstance(registerTemplate(carrierTpl))
	otherName := createInstance(registerTemplate(fixtures.NewComponentTemplatePayload()))
	appTemplateID := registerTemplate(fixtures.NewApplicationTemplatePayload("cvm"))
	return &applicationFixture{
		spaceID: spaceID, envID: envID, appTemplateID: appTemplateID,
		carrierName: carrierName, otherName: otherName,
	}
}

// TestApplication_TemplateAndCarrier 验证应用模板注册后返回应用定义与运行端点结构，
// 创建应用实例时 carrier 指向类型匹配的载体可成功并读回（AC-001）。
func TestApplication_TemplateAndCarrier(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newApplicationFixture(t)

	tplResp, err := client.Component.GetTemplate(ctx, f.appTemplateID)
	require.NoError(t, err)
	tpl := getMap(t, tplResp.JSON, "template")
	require.Equal(t, "application", getString(t, tpl, "layer"))
	app := getMap(t, tpl, "application")
	require.Equal(t, "instances", getString(t, app, "endpointKind"))
	require.Len(t, getSlice(t, app, "releaseSteps"), 3)
	instancesSchema := getMap(t, getMap(t, getMap(t, tpl, "outputSchema"), "properties"), "instances")
	require.Equal(t, "array", getString(t, instancesSchema, "type"))

	payload := fixtures.NewComponentInstancePayload(f.appTemplateID)
	payload["inputConfig"] = map[string]interface{}{
		"carrier": map[string]interface{}{"type": "cvm", "name": f.carrierName},
	}
	resp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
	require.NoError(t, err)
	componentID := getString(t, getMap(t, resp.JSON, "instance"), "componentId")

	getResp, err := client.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	carrier := getMap(t, getMap(t, getMap(t, getResp.JSON, "instance"), "desiredConfig"), "carrier")
	require.Equal(t, f.carrierName, getString(t, carrier, "name"))
}

// TestApplication_InvalidCarrierRejected 验证 carrier 指向不存在或类型不匹配的组件时保存被拒绝（AC-002）。
func TestApplication_InvalidCarrierRejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newApplicationFixture(t)

	for _, ref := range []string{"notExistComponent", f.otherName} {
		payload := fixtures.NewComponentInstancePayload(f.appTemplateID)
		payload["inputConfig"] = map[string]interface{}{"carrier": map[string]interface{}{"type": "cvm", "name": ref}}
		resp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
		require.Error(t, err)
		if resp != nil {
			require.Contains(t, string(resp.Body), "部署载体校验失败")
		}
	}
}

// TestApplication_WithoutDefinitionSkipsCarrierAndExportsYAMLv2 验证未声明 ApplicationDefinition 的应用层模板
// （如 helm-release）允许注册，创建与更新实例不要求 carrier，且可通过 YAML v2 三段格式导出与导入（Story 139965893）。
func TestApplication_WithoutDefinitionSkipsCarrierAndExportsYAMLv2(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	envID := getString(t, getMap(t, envResp.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	helmTplPayload := fixtures.NewComponentTemplatePayload()
	helmTplPayload["componentType"] = "helm_release"
	helmTplPayload["category"] = "application"
	helmTplPayload["layer"] = "application"
	tplResp, err := client.Component.RegisterTemplate(ctx, spaceID, helmTplPayload)
	require.NoError(t, err)
	helmTpl := getMap(t, tplResp.JSON, "template")
	helmTemplateID := getString(t, helmTpl, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, helmTemplateID)
	})
	require.Equal(t, "application", getString(t, helmTpl, "layer"))
	require.Nil(t, helmTpl["application"])
	_, err = client.Component.SetTemplateStatus(ctx, helmTemplateID, "published")
	require.NoError(t, err)

	// 创建实例不填写 carrier 应通过
	instPayload := fixtures.NewComponentInstancePayload(helmTemplateID)
	instPayload["inputConfig"] = map[string]interface{}{
		"project_code": "demo-proj",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "demo-ns",
		"release_name": "demo-rel",
		"repository":   "public",
		"chart":        "nginx",
	}
	createResp, err := client.Component.CreateInstance(ctx, spaceID, envID, instPayload)
	require.NoError(t, err)
	inst := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, inst, "componentId")
	instName := getString(t, inst, "name")

	// 更新实例不填写 carrier 应通过
	_, err = client.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
		"inputConfig": map[string]interface{}{
			"project_code": "demo-proj",
			"cluster_id":   "BCS-K8S-00001",
			"namespace":    "demo-ns",
			"release_name": "demo-rel",
			"repository":   "public",
			"chart":        "nginx",
			"version":      "1.2.0",
		},
	})
	require.NoError(t, err)

	// 导出 YAML 默认走 version 2，实例位于 applications 段，修改环境名后可导入到新环境
	exportResp, err := client.Environment.ExportYAML(ctx, spaceID, envID)
	require.NoError(t, err)
	yamlText := getString(t, exportResp.JSON, "yamlContent")
	require.Contains(t, yamlText, `version: "2"`)
	require.Contains(t, yamlText, "applications:")
	require.Contains(t, yamlText, instName)

	applyResp, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlText,
		"dryRun":      true,
	})
	require.NoError(t, err)
	require.NotNil(t, applyResp.JSON)
}
