package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// policyFixture 准备空间、环境与已发布的声明了策略契约的模板。
type policyFixture struct {
	spaceID    string
	envID      string
	templateID string
}

func newPolicyFixture(t testctx.T) *policyFixture {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	envID := getString(t, getMap(t, envResp.JSON, "environment"), "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	tplResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplateWithSubResourcesPayload())
	require.NoError(t, err)
	templateID := getString(t, getMap(t, tplResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)
	return &policyFixture{spaceID: spaceID, envID: envID, templateID: templateID}
}

func listenerPolicies(ports ...int) map[string]interface{} {
	items := make([]interface{}, 0, len(ports))
	for _, port := range ports {
		items = append(items, map[string]interface{}{"protocol": "HTTP", "port": port})
	}
	return map[string]interface{}{"listeners": items}
}

// TestComponentPolicies_RoundTrip 验证 inputConfig 与 policies 同级提交，保存再读取结构一致（AC-006），
// 且仅修改策略时按 specVersion 乐观锁递增版本并拒绝过期版本。
func TestComponentPolicies_RoundTrip(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	payload := fixtures.NewComponentInstancePayload(f.templateID)
	payload["inputConfig"] = map[string]interface{}{"cloud_vpc_id": "vpc-1"}
	payload["policies"] = listenerPolicies(80, 443)
	createResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")

	getResp, err := client.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	got := getMap(t, getResp.JSON, "instance")
	policies := getMap(t, got, "policies")
	require.Len(t, getSlice(t, policies, "listeners"), 2)
	desired := getMap(t, got, "desiredConfig")
	require.Equal(t, "vpc-1", getString(t, desired, "cloud_vpc_id"))
	_, nested := desired["policies"]
	require.False(t, nested)
	version := got["specVersion"]

	updateResp, err := client.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
		"policies":    listenerPolicies(80),
		"specVersion": version,
	})
	require.NoError(t, err)
	updated := getMap(t, updateResp.JSON, "instance")
	require.Len(t, getSlice(t, getMap(t, updated, "policies"), "listeners"), 1)
	require.NotEqual(t, version, updated["specVersion"])

	_, err = client.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
		"policies":    listenerPolicies(8080),
		"specVersion": version,
	})
	require.Error(t, err)
}

// TestComponentPolicies_UniqueConflict 验证同一策略列表内唯一键重复时保存被拒绝（AC-001）。
func TestComponentPolicies_UniqueConflict(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	payload := fixtures.NewComponentInstancePayload(f.templateID)
	payload["inputConfig"] = map[string]interface{}{"cloud_vpc_id": "vpc-1"}
	payload["policies"] = listenerPolicies(80, 80)
	resp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
	require.Error(t, err)
	if resp != nil {
		require.Contains(t, string(resp.Body), "草稿校验失败")
	}
}

// TestComponentPolicies_DiscardUndeployedRejected 验证未部署过的组件没有生效配置可恢复，放弃草稿被拒绝。
func TestComponentPolicies_DiscardUndeployedRejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	payload := fixtures.NewComponentInstancePayload(f.templateID)
	payload["policies"] = listenerPolicies(80)
	createResp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
	require.NoError(t, err)
	componentID := getString(t, getMap(t, createResp.JSON, "instance"), "componentId")

	_, err = client.Component.DiscardDraft(ctx, componentID, map[string]interface{}{})
	require.Error(t, err)
}
