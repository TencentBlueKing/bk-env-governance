package component

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const clbManagedDeleteTimeout = 90 * time.Second

// TestCLBManaged_DeleteAlreadyGoneSucceeds 覆盖托管 CLB 删除幂等：
// 部署交付 CLB → 云上实例已不存在（上次删除请求超时，但 bk-hcm 已删完）→ 删除组件，
// bk-hcm 返回 2000003（资源不存在）须视为删除成功，不能让组件卡在删除失败。
func TestCLBManaged_DeleteAlreadyGoneSucceeds(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	mock := setup.CurrentMockHCmServer()
	if mock == nil {
		startMockHCmForDocker(t)
		mock = mockHCmServerInstance
	}
	require.NotNil(t, mock, "mock HCM server must be running")

	templateID := clbPolicyTemplateID(t, c, ctx)
	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, map[string]interface{}{
		"templateId":   templateID,
		"name":         "e2eClbManaged",
		"componentRef": "clbmanaged",
		"displayName":  "E2E 托管 CLB",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":          importedBkBizID,
			"region":             "ap-guangzhou",
			"load_balancer_type": "INTERNAL",
			"cloud_vpc_id":       "vpc-e2e-managed",
			"cloud_subnet_id":    "subnet-e2e-managed",
			"name":               fmt.Sprintf("e2e-managed-%s", fixtures.RandomSuffix()[:8]),
		},
	})
	require.NoError(t, err)
	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, "e2eClbManaged")
	require.NotEmpty(t, componentID, "managed CLB component must exist: %v", resp.JSON)

	clbPolicyDeploy(t, c, ctx, spaceID, envID)
	output := dbmExtractOutputValues(t, c, componentID)
	cloudID := dbmGetStringOptional(output, "load_balancer_id")
	require.NotEmpty(t, cloudID, "deployed CLB should output load_balancer_id")
	require.True(t, mock.CLBInstanceExists(cloudID))

	mock.RemoveCLBInstance(cloudID)

	_, err = c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	deleteTaskID := cvmGetStringOptional(deployResp.JSON, "deleteTaskId")
	require.NotEmpty(t, deleteTaskID, "发布须返回删除任务 ID")
	dbmWaitForTaskSuccess(t, c, deleteTaskID, clbManagedDeleteTimeout)
	require.Equal(t, []string{"hcm-" + cloudID}, mock.LastCLBDeletedIDs(), "删除须调用 bk-hcm 删除接口")
}
