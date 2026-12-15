package component

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestComponentDAG_OrderFromReferences 验证仅靠配置与策略引用（无画布连线）推导发布顺序
// mysql_main → app_svr → clb_main（AC-001）。
func TestComponentDAG_OrderFromReferences(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	plainResp, err := client.Component.RegisterTemplate(ctx, f.spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	plainID := getString(t, getMap(t, plainResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, plainID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, plainID, "published")
	require.NoError(t, err)

	create := func(templateID string, inputConfig, policies map[string]interface{}) (string, string) {
		payload := fixtures.NewComponentInstancePayload(templateID)
		if inputConfig != nil {
			payload["inputConfig"] = inputConfig
		}
		if policies != nil {
			payload["policies"] = policies
		}
		resp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
		require.NoError(t, err)
		inst := getMap(t, resp.JSON, "instance")
		return getString(t, inst, "name"), getString(t, inst, "componentId")
	}
	mysqlName, mysqlID := create(plainID, nil, nil)
	appName, appID := create(plainID, map[string]interface{}{"db": fmt.Sprintf("{{ .%s.host }}", mysqlName)}, nil)
	_, clbID := create(f.templateID, map[string]interface{}{"cloud_vpc_id": "vpc-1"}, map[string]interface{}{
		"rules": []interface{}{map[string]interface{}{
			"listener": "HTTP-80", "backends": fmt.Sprintf("{{ .%s.instances }}", appName),
		}},
	})

	resp, err := client.Environment.PreviewDeploy(ctx, f.spaceID, f.envID)
	require.NoError(t, err)
	levels := getSlice(t, resp.JSON, "deployOrder")
	require.Len(t, levels, 3)
	ids := make([][]interface{}, 0, len(levels))
	for _, raw := range levels {
		level, ok := raw.(map[string]interface{})
		require.True(t, ok)
		ids = append(ids, getSlice(t, level, "componentIds"))
	}
	require.Equal(t, []interface{}{mysqlID}, ids[0])
	require.Equal(t, []interface{}{appID}, ids[1])
	require.Equal(t, []interface{}{clbID}, ids[2])
}

// TestComponentDAG_CycleRejected 验证 app_web 引用 CLB 输出、同时 CLB 规则引用 app_web 运行端点时保存被拒绝（AC-002）。
func TestComponentDAG_CycleRejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	clbPayload := fixtures.NewComponentInstancePayload(f.templateID)
	clbPayload["inputConfig"] = map[string]interface{}{"cloud_vpc_id": "vpc-1"}
	clbResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, clbPayload)
	require.NoError(t, err)
	clb := getMap(t, clbResp.JSON, "instance")
	clbName, clbID := getString(t, clb, "name"), getString(t, clb, "componentId")

	plainResp, err := client.Component.RegisterTemplate(ctx, f.spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	plainID := getString(t, getMap(t, plainResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, plainID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, plainID, "published")
	require.NoError(t, err)
	appPayload := fixtures.NewComponentInstancePayload(plainID)
	appPayload["inputConfig"] = map[string]interface{}{"lb": fmt.Sprintf("{{ .%s.load_balancer_id }}", clbName)}
	appResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, appPayload)
	require.NoError(t, err)
	appName := getString(t, getMap(t, appResp.JSON, "instance"), "name")

	resp, err := client.Component.UpdateInstance(ctx, clbID, map[string]interface{}{
		"policies": map[string]interface{}{"rules": []interface{}{map[string]interface{}{
			"listener": "HTTP-80", "backends": fmt.Sprintf("{{ .%s.services }}", appName),
		}}},
	})
	require.Error(t, err)
	if resp != nil {
		require.Contains(t, string(resp.Body), "循环依赖")
	}
}

// TestComponentDAG_ExplicitDependencyAndReferenceCycleRejected 验证 app_web 显式依赖 CLB、
// 同时 CLB 规则引用 app_web 时保存被拒绝：显式依赖与配置引用合并后成环。
func TestComponentDAG_ExplicitDependencyAndReferenceCycleRejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	clbPayload := fixtures.NewComponentInstancePayload(f.templateID)
	clbPayload["inputConfig"] = map[string]interface{}{"cloud_vpc_id": "vpc-1"}
	clbResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, clbPayload)
	require.NoError(t, err)
	clb := getMap(t, clbResp.JSON, "instance")
	clbName, clbID := getString(t, clb, "name"), getString(t, clb, "componentId")

	plainResp, err := client.Component.RegisterTemplate(ctx, f.spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	plainID := getString(t, getMap(t, plainResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, plainID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, plainID, "published")
	require.NoError(t, err)
	appPayload := fixtures.NewComponentInstancePayload(plainID)
	appPayload["dependencies"] = []map[string]interface{}{
		{"componentId": clbID, "componentRef": clbName, "isRequired": true},
	}
	appResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, appPayload)
	require.NoError(t, err)
	appName := getString(t, getMap(t, appResp.JSON, "instance"), "name")

	resp, err := client.Component.UpdateInstance(ctx, clbID, map[string]interface{}{
		"policies": map[string]interface{}{"rules": []interface{}{map[string]interface{}{
			"listener": "HTTP-80", "backends": fmt.Sprintf("{{ .%s.instances }}", appName),
		}}},
	})
	require.Error(t, err)
	if resp != nil {
		require.Contains(t, string(resp.Body), "循环依赖")
	}
}
