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

// TestST11_Environment_CreateFromTemplate_InheritsTemplate (ST-1.1)
// 创建空间 → 注册并发布组件模板 → 注册并发布环境模板 → 从环境模板创建环境 → 校验 templateId/type 与模板一致。
func TestST11_Environment_CreateFromTemplate_InheritsTemplate(t testctx.T) {
	t.Skip("RegisterTemplate service not yet implemented (returns empty response stub)")
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceWithCleanup(t)

	compTplID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, compTplID)
	})

	envTplPayload := newEnvironmentTemplatePayload(compTplID)
	regResp, err := client.Environment.RegisterEnvironmentTemplate(ctx, spaceID, envTplPayload)
	require.NoError(t, err)
	require.NotNil(t, regResp.JSON)

	tpl := getMap(t, regResp.JSON, "template")
	envTplID := getString(t, tpl, "templateId")
	require.NotEmpty(t, envTplID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteEnvironmentTemplate(ctx, spaceID, envTplID, true)
	})

	_, err = client.Environment.PublishEnvironmentTemplate(ctx, spaceID, envTplID)
	require.NoError(t, err)

	fromTplPayload := map[string]interface{}{
		"name":        fmt.Sprintf("e2e-from-env-tpl-%s", fixtures.RandomSuffix()),
		"displayName": "E2E From Env Template",
		"description": "ST-1.1",
		"templateId":  envTplID,
		"autoDeploy":  false,
	}
	createResp, err := client.Environment.CreateFromTemplate(ctx, spaceID, fromTplPayload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	require.NotEmpty(t, envID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	require.Equal(t, envTplID, getString(t, env, "templateId"))
	if typ := getStringOptional(env, "type"); typ != "" {
		require.Equal(t, "template", typ)
	}
}
