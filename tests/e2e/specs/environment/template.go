package environment

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestEnvironment_TemplateLifecycle 覆盖同空间模板从注册、预检到实例化和导出的流程。
func TestEnvironment_TemplateLifecycle(t testctx.T) {
	t.Helper()
	api := e2e.NewClient()
	ctx := context.Background()
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = api.Space.Delete(ctx, spaceID, true)
	})
	componentPayload := fixtures.NewComponentTemplatePayload()
	componentPayload["layer"] = "component"
	componentPayload["instanceTypes"] = map[string]any{
		"imported": map[string]any{
			"specSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"appValue":   map[string]any{"type": "string", "x-secret": true},
					"capacity":   map[string]any{"type": "integer"},
					"legacyText": map[string]any{"type": "string"},
					"envName":    map[string]any{"type": "string"},
				},
			},
		},
	}
	componentName, _ := componentPayload["name"].(string)
	registeredComponent, err := api.Component.RegisterTemplate(ctx, spaceID, componentPayload)
	require.NoError(t, err)
	componentID := getString(t, getMap(t, registeredComponent.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = api.Component.DeleteTemplate(ctx, componentID)
	})
	_, err = api.Component.SetTemplateStatus(ctx, componentID, "published")
	require.NoError(t, err)

	register, err := api.Environment.RegisterEnvironmentTemplate(ctx, spaceID, map[string]any{
		"name": "e2e-blueprint", "displayName": "环境模板", "description": "blueprint-description",
		"version": "1.0.0",
		"manifestYaml": fmt.Sprintf(`version: "2"
kind: Environment
metadata: {}
resources: []
components:
  - name: app_main
    provider: system
    componentRef: %s
    instanceType: imported
    inputConfig:
      appValue: '{{ templateVar "title" }}'
      capacity: '{{ templateVar "capacity" }}'
      legacyText: '${var.title}'
      envName: '{{ .__env.name }}'
applications: []
`, componentName),
		"variables": []map[string]any{
			{"name": "title", "type": "string", "required": true, "sensitive": true},
			{"name": "capacity", "type": "number", "defaultValue": "4"},
		},
	})
	require.NoError(t, err)
	tpl := getMap(t, register.JSON, "template")
	tplID := getString(t, tpl, "templateId")
	require.Equal(t, float64(1), tpl["componentCount"])

	// SaaS 工作台使用相同的 spaceId 路径、查询参数和模板详情结构。
	list, err := api.Environment.ListTemplates(ctx, spaceID, url.Values{
		"page": {"1"}, "pageSize": {"10"}, "enabled": {"true"}, "keyword": {"blueprint-description"},
	})
	require.NoError(t, err)
	require.Equal(t, float64(1), list.JSON["total"])
	detail, err := api.Environment.GetTemplate(ctx, spaceID, tplID)
	require.NoError(t, err)
	require.Contains(t, getString(t, getMap(t, detail.JSON, "template"), "manifestYaml"), `{{ templateVar "title" }}`)
	otherSpaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = api.Space.Delete(ctx, otherSpaceID, true)
	})
	crossSpace, err := api.Environment.GetTemplate(ctx, otherSpaceID, tplID)
	require.Error(t, err)
	require.NotNil(t, crossSpace)
	require.Equal(t, http.StatusNotFound, crossSpace.StatusCode)
	updated, err := api.Environment.UpdateTemplate(ctx, spaceID, tplID, map[string]any{
		"version": "1.0.1", "description": "updated",
	})
	require.NoError(t, err)
	require.Equal(t, "1.0.1", getString(t, getMap(t, updated.JSON, "template"), "version"))

	_, err = api.Environment.SetTemplateEnabled(ctx, spaceID, tplID, false)
	require.NoError(t, err)
	list, err = api.Environment.ListTemplates(ctx, spaceID, url.Values{"enabled": {"false"}})
	require.NoError(t, err)
	require.Equal(t, float64(1), list.JSON["total"])
	name := "template-e2e-" + fixtures.RandomSuffix()
	payload := map[string]any{
		"name": name, "displayName": "从模板创建", "templateId": tplID, "templateVersion": "1.0.1",
		"variables": map[string]string{"title": "sensitive-e2e-title"}, "dryRun": true, "autoDeploy": true,
	}
	disabled, err := api.Environment.CreateFromTemplate(ctx, spaceID, payload)
	require.Error(t, err)
	require.NotNil(t, disabled)
	require.Equal(t, http.StatusPreconditionFailed, disabled.StatusCode)
	_, err = api.Environment.SetTemplateEnabled(ctx, spaceID, tplID, true)
	require.NoError(t, err)
	dryRun, err := api.Environment.CreateFromTemplate(ctx, spaceID, payload)
	require.NoError(t, err)
	require.Equal(t, true, dryRun.JSON["dryRun"])
	require.Equal(t, float64(1), getMap(t, dryRun.JSON, "summary")["create"])
	previewYAML := getString(t, dryRun.JSON, "renderedYaml")
	require.Contains(t, previewYAML, "app_main")
	require.Contains(t, previewYAML, "capacity: 4")
	require.Contains(t, previewYAML, "${var.title}")
	require.Contains(t, previewYAML, "{{ .__env.name }}")
	require.False(t, strings.Contains(previewYAML, "templateVar"))
	require.False(t, strings.Contains(string(dryRun.Body), "sensitive-e2e-title"))
	require.Nil(t, dryRun.JSON["environment"])
	detail, err = api.Environment.GetTemplate(ctx, spaceID, tplID)
	require.NoError(t, err)
	require.Equal(t, float64(0), getMap(t, detail.JSON, "template")["usageCount"])

	// 两个同名真实请求最多有一个创建环境，且兼容显式 deploy=false 覆盖 autoDeploy。
	payload["dryRun"], payload["deploy"] = false, false
	type result struct {
		response *client.Response
		err      error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			response, err := api.Environment.CreateFromTemplate(ctx, spaceID, payload)
			results <- result{response, err}
		}()
	}
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	require.NoError(t, first.err)
	require.Error(t, second.err)
	require.NotNil(t, second.response)
	require.Equal(t, http.StatusConflict, second.response.StatusCode)
	env := getMap(t, first.response.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = api.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})
	require.Equal(t, "template", getString(t, env, "type"))
	require.Equal(t, tplID, getString(t, env, "templateId"))
	require.Equal(t, "1.0.1", getString(t, env, "templateVersion"))
	taskID, _ := first.response.JSON["taskId"].(string)
	require.Empty(t, taskID)
	detail, err = api.Environment.GetTemplate(ctx, spaceID, tplID)
	require.NoError(t, err)
	require.Equal(t, float64(1), getMap(t, detail.JSON, "template")["usageCount"])

	saved, err := api.Environment.SaveAsTemplate(ctx, spaceID, envID, map[string]any{
		"name": "e2e-copied-template", "displayName": "另存模板", "version": "1.0.0", "extractVariables": true,
	})
	require.NoError(t, err)
	savedTemplate := getMap(t, saved.JSON, "template")
	require.Equal(t, float64(1), savedTemplate["componentCount"])
	savedYAML := getString(t, savedTemplate, "manifestYaml")
	require.False(t, strings.Contains(savedYAML, name))
	require.False(t, strings.Contains(savedYAML, "sensitive-e2e-title"))
	require.Contains(t, savedYAML, "${var.title}")
	_, err = api.Environment.DeleteEnvironmentTemplate(ctx, spaceID, getString(t, savedTemplate, "templateId"), false)
	require.NoError(t, err)
	used, err := api.Environment.DeleteEnvironmentTemplate(ctx, spaceID, tplID, true)
	require.Error(t, err)
	require.NotNil(t, used)
	require.Equal(t, http.StatusPreconditionFailed, used.StatusCode)
}
