// Package scenario provides package functionality.
package scenario

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestST13_Environment_Clone_MatchesSource (ST-1.3)
// 源环境 + 画布组件 → 克隆 → 校验克隆环境与源环境的组件数量一致。
func TestST13_Environment_Clone_MatchesSource(t testctx.T) {
	t.Skip("CloneEnvironment service not yet implemented (returns empty response stub)")
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)
	srcEnvID := createEnvironmentWithCleanup(t, spaceID)

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	saveCanvasWithComponent(t, client, spaceID, srcEnvID, templateID, "mysql")

	srcCount := instanceCount(t, client, spaceID, srcEnvID)
	require.GreaterOrEqual(t, srcCount, 1)

	clonePayload := map[string]interface{}{
		"sourceEnvId": srcEnvID,
		"name":        fmt.Sprintf("e2e-clone-%s", fixtures.RandomSuffix()),
		"displayName": "E2E Cloned Environment",
		"description": "ST-1.3",
		"cloneData":   false,
		"autoDeploy":  false,
	}
	cloneResp, err := client.Environment.Clone(ctx, spaceID, clonePayload)
	require.NoError(t, err)
	require.NotNil(t, cloneResp.JSON)

	cloned := getMap(t, cloneResp.JSON, "environment")
	clonedID := getString(t, cloned, "environmentId")
	require.NotEmpty(t, clonedID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, clonedID, true)
	})

	dstCount := instanceCount(t, client, spaceID, clonedID)
	require.Equal(
		t,
		srcCount,
		dstCount,
		"cloned environment should carry the same number of component instances as source",
	)

	if typ := getStringOptional(cloned, "type"); typ != "" {
		require.Equal(t, "cloned", typ)
	}
}
