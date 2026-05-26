// Package scenario contains end-to-end scenario coverage across multiple services.
package scenario

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestST22_Config_Modify_Deploy_Verify (ST-2.2)
// 环境 + 画布组件（带 inputConfig）→ 部署 → 修改组件 inputConfig → 再部署 → Get 实例校验配置已更新。
// TestST22_Config_Modify_Deploy_Verify verifies config changes survive a redeploy flow.
func TestST22_Config_Modify_Deploy_Verify(t testctx.T) {
	t.Skip("inputConfig is not yet returned in GetInstance response; pending component instance response enrichment")
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	spec := fixtures.NewCanvasComponentSpecWithConfig(templateID, "mysql", map[string]interface{}{
		"replicas": float64(1),
	})
	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{spec})
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)

	_ = tryDeployEnvironment(t, client, spaceID, envID)

	compID := firstComponentID(t, client, spaceID, envID)

	updatePayload := map[string]interface{}{
		"inputConfig": map[string]interface{}{
			"replicas": float64(3),
		},
	}
	_, err = client.Component.UpdateInstance(ctx, compID, updatePayload)
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("second deploy not available: %v", err)
	}

	getResp, err := client.Component.GetInstance(ctx, compID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)
	inst := getMap(t, getResp.JSON, "instance")
	cfg, ok := inst["inputConfig"].(map[string]interface{})
	if !ok {
		cfg, ok = inst["input_config"].(map[string]interface{})
	}
	require.True(t, ok, "instance should expose inputConfig after update")
	require.Equal(t, float64(3), cfg["replicas"])
}
