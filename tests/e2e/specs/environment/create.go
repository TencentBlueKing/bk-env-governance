// Package environment provides package functionality.
package environment

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestEnvironment_Create_List verifies environments can be created and listed.
func TestEnvironment_Create_List(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	// 默认可选设置直接创建未部署的环境，供向导跳转详情。
	envID := getString(t, getMap(t, createResp.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})
	detail, err := client.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	require.Equal(t, "undeployed", getString(t, getMap(t, detail.JSON, "environment"), "status"))

	listResp, err := client.Environment.List(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
}
