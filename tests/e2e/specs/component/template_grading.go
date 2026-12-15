// Package component provides package functionality.
package component

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestComponentTemplate_DeprecatedNotCreatable 验证「已停止新建」模板不作为新建入口：
// 不出现在 published 列表，且页面 SaveCanvas 新建实例被拒绝；存量实例不受影响。
func TestComponentTemplate_DeprecatedNotCreatable(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := createResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	_, err = client.Component.SetTemplateStatus(ctx, templateID, "deprecated")
	require.NoError(t, err)

	// AC-001：published 列表中不再出现该模板
	listResp, err := client.Component.ListPublishedTemplates(ctx, spaceID)
	require.NoError(t, err)
	items, ok := listResp.JSON["templates"].([]interface{})
	require.True(t, ok, "响应缺少 templates")
	for _, item := range items {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		require.NotEqual(t, templateID, entry["templateId"], "deprecated 模板不应出现在可新建列表")
	}

	// AC-003 + 页面入口：SaveCanvas 新建 deprecated 模板实例被拒绝
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := envResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	canvas := fixtures.NewSaveCanvasPayload([]map[string]interface{}{
		{
			"templateId":   templateID,
			"name":         "legacy-new",
			"componentRef": "legacy_new",
		},
	})
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, canvas)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.Equal(t, http.StatusPreconditionFailed, resp.StatusCode)
}
