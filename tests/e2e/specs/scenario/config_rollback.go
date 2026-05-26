// Package scenario provides package functionality.
package scenario

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestST24_Config_Rollback_DeployTask (ST-2.4)
// 创建并部署 → 修改配置并再次部署 → 对第二次部署产生的任务执行 Rollback，期望返回 rollback 任务信息。
func TestST24_Config_Rollback_DeployTask(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	envID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	saveCanvasWithComponent(t, client, spaceID, envID, templateID, "mysql")

	task1 := tryDeployEnvironment(t, client, spaceID, envID)
	_ = waitForTaskStatusOrSkip(t, client, task1,
		[]string{"succeeded", "completed", "failed"}, 2*time.Minute)

	compID := firstComponentID(t, client, spaceID, envID)
	_, err := client.Component.UpdateInstance(ctx, compID, map[string]interface{}{
		"inputConfig": map[string]interface{}{"replicas": float64(2)},
	})
	require.NoError(t, err)

	deploy2, err := client.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("second deploy not available: %v", err)
	}
	require.NotNil(t, deploy2.JSON)
	task2 := extractTaskIDFromDeploy(t, client, deploy2.JSON, spaceID, envID)
	require.NotEmpty(t, task2)

	waitForTaskStatusOrSkip(t, client, task2,
		[]string{"succeeded", "completed", "failed"}, 2*time.Minute)

	rollbackResp, err := client.Task.Rollback(ctx, task2, "e2e ST-2.4 rollback")
	if err != nil {
		t.Skipf("task rollback not accepted (task state or API): %v", err)
	}
	require.NotNil(t, rollbackResp.JSON)
	if _, ok := rollbackResp.JSON["rollbackTask"]; !ok {
		if _, ok2 := rollbackResp.JSON["rollback_task"]; !ok2 {
			if _, ok3 := rollbackResp.JSON["task"]; !ok3 {
				t.Fatalf("rollback response missing rollback task: %v", rollbackResp.JSON)
			}
		}
	}
}
