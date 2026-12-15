// Package environment provides package functionality.
package environment

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestSaveCanvas_ExternalDependencyFidelity 覆盖「编排保存依赖保真」：
// 指向空间公共组件的外部依赖在页面二次保存（画布不表达该依赖）后仍原样保留。
func TestSaveCanvas_ExternalDependencyFidelity(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	spec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "app", []map[string]interface{}{
		{
			"componentId":  "cmp-shared-clb",
			"componentRef": "shared_clb",
			"isRequired":   true,
		},
	})
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(
		[]map[string]interface{}{spec},
	))
	require.NoError(t, err)

	// 取回实例 ID，模拟页面加载后重新提交画布（外部依赖不在画布连线上）。
	listResp, err := client.Component.ListInstances(ctx, spaceID, envID, 1, 20)
	require.NoError(t, err)
	instances, ok := listResp.JSON["instances"].([]interface{})
	require.True(t, ok, "响应缺少 instances")
	require.Len(t, instances, 1)
	instance := instances[0].(map[string]interface{})
	componentID := instance["componentId"].(string)

	updatedSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "app", nil)
	updatedSpec["componentId"] = componentID
	updatedSpec["name"] = spec["name"]
	updatedSpec["displayName"] = "E2E Canvas Component Updated"
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(
		[]map[string]interface{}{updatedSpec},
	))
	require.NoError(t, err)

	listResp, err = client.Component.ListInstances(ctx, spaceID, envID, 1, 20)
	require.NoError(t, err)
	instances = listResp.JSON["instances"].([]interface{})
	require.Len(t, instances, 1)
	deps, ok := instances[0].(map[string]interface{})["dependencies"].([]interface{})
	require.True(t, ok, "组件未返回 dependencies")
	require.Len(t, deps, 1, "外部依赖应在二次保存后保留")
	dep := deps[0].(map[string]interface{})
	require.Equal(t, "shared_clb", dep["componentRef"])
}
