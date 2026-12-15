package component

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

type customAttrFixture struct {
	spaceID     string
	envID       string
	templateID  string
	componentID string
}

func setupCustomAttributesInstance(t testctx.T, attrs map[string]interface{}) customAttrFixture {
	t.Helper()
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := envResp.JSON["environment"].(map[string]interface{})
	envID := env["environmentId"].(string)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := templateResp.JSON["template"].(map[string]interface{})
	templateID := template["templateId"].(string)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	payload := fixtures.NewComponentInstancePayload(templateID)
	if attrs != nil {
		payload["customAttributes"] = attrs
	}
	createResp, err := client.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")
	require.NotEmpty(t, componentID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteInstance(ctx, componentID)
	})

	return customAttrFixture{
		spaceID:     spaceID,
		envID:       envID,
		templateID:  templateID,
		componentID: componentID,
	}
}

func instanceCustomAttributes(t testctx.T, inst map[string]interface{}) map[string]interface{} {
	t.Helper()
	raw, ok := inst["customAttributes"]
	if !ok {
		raw, ok = inst["custom_attributes"]
	}
	if !ok || raw == nil {
		return map[string]interface{}{}
	}
	typed, ok := raw.(map[string]interface{})
	require.True(t, ok, "customAttributes 应为对象")
	return typed
}

func instanceHasPendingChanges(inst map[string]interface{}) bool {
	v, ok := inst["hasPendingChanges"]
	if !ok {
		v = inst["has_pending_changes"]
	}
	b, _ := v.(bool)
	return b
}

// deployIntentSnapshot 汇总实例上与「是否待部署」相关的全部字段。
// 属性写入不得触碰其中任何一项，因此用整体相等来断言比单看 hasPendingChanges 更严格：
// lastEditedAt 会在配置被改写时刷新，是识别属性写入误入配置链路的关键信号。
func deployIntentSnapshot(inst map[string]interface{}) map[string]interface{} {
	pick := func(camel, snake string) interface{} {
		if v, ok := inst[camel]; ok {
			return v
		}
		return inst[snake]
	}
	return map[string]interface{}{
		"hasPendingChanges": instanceHasPendingChanges(inst),
		"pendingChangeType": pick("pendingChangeType", "pending_change_type"),
		"lastEditedAt":      pick("lastEditedAt", "last_edited_at"),
		"hookCount":         pick("hookCount", "hook_count"),
	}
}

func getInstanceMap(t testctx.T, componentID string) map[string]interface{} {
	t.Helper()
	resp, err := e2e.NewClient().Component.GetInstance(context.Background(), componentID)
	require.NoError(t, err)
	return getMap(t, resp.JSON, "instance")
}

// TestCustomAttributes_CreateVisibleInGetAndList AC-001/007：带属性创建后详情与列表可见。
func TestCustomAttributes_CreateVisibleInGetAndList(t testctx.T) {
	attrs := map[string]interface{}{"维护者": "张三", "env": "prod"}
	fx := setupCustomAttributesInstance(t, attrs)
	client := e2e.NewClient()
	ctx := context.Background()

	got := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, "张三", got["维护者"])
	require.Equal(t, "prod", got["env"])

	listResp, err := client.Component.ListInstancesByEnv(ctx, fx.spaceID, fx.envID, 1, 10)
	require.NoError(t, err)
	found := false
	for _, item := range getSlice(t, listResp.JSON, "instances") {
		inst, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if getString(t, inst, "componentId") != fx.componentID {
			continue
		}
		found = true
		listAttrs := instanceCustomAttributes(t, inst)
		require.Equal(t, "张三", listAttrs["维护者"])
		require.Equal(t, "prod", listAttrs["env"])
	}
	require.True(t, found, "ListInstances 应返回带属性的实例")
}

// TestCustomAttributes_AttrsOnlyDoesNotMarkPending AC-005：仅改属性不置 pending。
func TestCustomAttributes_AttrsOnlyDoesNotMarkPending(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"owner": "a"})
	before := getInstanceMap(t, fx.componentID)

	_, err := e2e.NewClient().Component.UpdateInstance(context.Background(), fx.componentID, map[string]interface{}{
		"customAttributes": map[string]interface{}{"owner": "b"},
	})
	require.NoError(t, err)

	after := getInstanceMap(t, fx.componentID)
	require.Equal(t, "b", instanceCustomAttributes(t, after)["owner"])
	require.Equal(t, deployIntentSnapshot(before), deployIntentSnapshot(after),
		"仅改属性不得改动任何与待部署相关的字段")
}

// TestCustomAttributes_InputUpdateStillPending AC-006：同时改 input 与属性时 pending 行为与仅改 input 一致。
// 用同一实例先做一次不带属性的更新取基线，再做一次同形状但额外带属性的更新，
// 两次之后的待部署状态必须一致——携带属性既不能额外置 pending，也不能抵消 input 该产生的 pending。
func TestCustomAttributes_InputUpdateStillPending(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"owner": "a"})
	client := e2e.NewClient()
	ctx := context.Background()

	_, err := client.Component.UpdateInstance(ctx, fx.componentID, map[string]interface{}{
		"description": "updated-without-attrs",
	})
	require.NoError(t, err)
	baseline := deployIntentSnapshot(getInstanceMap(t, fx.componentID))

	_, err = client.Component.UpdateInstance(ctx, fx.componentID, map[string]interface{}{
		"description":      "updated-with-attrs",
		"customAttributes": map[string]interface{}{"owner": "b"},
	})
	require.NoError(t, err)

	after := getInstanceMap(t, fx.componentID)
	require.Equal(t, "updated-with-attrs", getString(t, after, "description"))
	require.Equal(t, "b", instanceCustomAttributes(t, after)["owner"])
	require.Equal(t, baseline, deployIntentSnapshot(after),
		"请求中携带自定义属性不得改变该请求本应产生的待部署行为")
}

// TestCustomAttributes_DeleteOneAndClear AC-009/010：删除单条与清空。
func TestCustomAttributes_DeleteOneAndClear(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"keep": "1", "drop": "2"})
	client := e2e.NewClient()
	ctx := context.Background()

	_, err := client.Component.UpdateInstance(ctx, fx.componentID, map[string]interface{}{
		"customAttributes": map[string]interface{}{"keep": "1"},
	})
	require.NoError(t, err)
	got := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, "1", got["keep"])
	_, stillDrop := got["drop"]
	require.False(t, stillDrop, "已删除的属性不应再出现")

	_, err = client.Component.UpdateInstance(ctx, fx.componentID, map[string]interface{}{
		"customAttributes": map[string]interface{}{},
	})
	require.NoError(t, err)
	cleared := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, 0, len(cleared))
}

// TestCustomAttributes_LimitsRejected AC-011/012：条数上限与超长拒绝。
func TestCustomAttributes_LimitsRejected(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"ok": "v"})

	tooMany := map[string]interface{}{}
	for i := 0; i < 21; i++ {
		tooMany[fmt.Sprintf("k%02d", i)] = "v"
	}
	rejectCustomAttributes(t, fx.componentID, tooMany, "条数")
	rejectCustomAttributes(t, fx.componentID,
		map[string]interface{}{strings.Repeat("n", 65): "v"}, "属性名")
	rejectCustomAttributes(t, fx.componentID,
		map[string]interface{}{"n": strings.Repeat("v", 513)}, "值长度")

	kept := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, "v", kept["ok"], "非法更新不得改写已有属性")
}

// rejectCustomAttributes 断言一次非法属性更新被拒：返回 4xx，且响应体同时带上
// 错误码 CMP-VAL-014 与可区分具体原因的提示（spec 要求五类原因可辨）。
func rejectCustomAttributes(t testctx.T, componentID string, attrs map[string]interface{}, reasonHint string) {
	t.Helper()
	resp, err := e2e.NewClient().Component.UpdateInstance(context.Background(), componentID,
		map[string]interface{}{"customAttributes": attrs})
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode >= 400 && resp.StatusCode < 500,
		"非法属性应返回 4xx，got %d", resp.StatusCode)
	body := string(resp.Body)
	require.Contains(t, body, "CMP-VAL-014")
	require.Contains(t, body, reasonHint)
}

// TestCustomAttributes_OmittedFieldPreserves 字段缺失不改已有属性。
func TestCustomAttributes_OmittedFieldPreserves(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"owner": "keep-me"})
	_, err := e2e.NewClient().Component.UpdateInstance(context.Background(), fx.componentID, map[string]interface{}{
		"displayName": "renamed-only",
	})
	require.NoError(t, err)
	got := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, "keep-me", got["owner"])
}

// TestCustomAttributes_SameNameDoesNotBleedIntoInput AC-003/004 的 API 层隔离：
// 属性名与 input 同名时，属性列与 inputConfig 分离（插件 config 组装由 task 单测锁定）。
func TestCustomAttributes_SameNameDoesNotBleedIntoInput(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"host": "should-not-win"})
	inst := getInstanceMap(t, fx.componentID)
	attrs := instanceCustomAttributes(t, inst)
	require.Equal(t, "should-not-win", attrs["host"])

	rawInput := inst["inputConfig"]
	if rawInput == nil {
		rawInput = inst["input_config"]
	}
	if input, ok := rawInput.(map[string]interface{}); ok {
		_, leaked := input["host"]
		require.False(t, leaked, "customAttributes 不得泄漏进 inputConfig")
	}
}

// TestCustomAttributes_ViewerCannotWrite AC-015/016：只读身份不能写入属性。
func TestCustomAttributes_ViewerCannotWrite(t testctx.T) {
	fx := setupCustomAttributesInstance(t, map[string]interface{}{"owner": "orig"})
	client := e2e.NewClient()
	ctx := context.Background()

	memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	_, err := client.Member.Add(ctx, fx.spaceID, memberPayload)
	require.NoError(t, err)
	viewerID := ""
	if id, ok := memberPayload["userId"].(string); ok {
		viewerID = id
	}
	if viewerID == "" {
		if id, ok := memberPayload["user_id"].(string); ok {
			viewerID = id
		}
	}
	require.NotEmpty(t, viewerID)

	viewer := e2e.NewClient().WithUser(viewerID)
	_, err = viewer.Component.UpdateInstance(ctx, fx.componentID, map[string]interface{}{
		"customAttributes": map[string]interface{}{"owner": "hacked"},
	})
	require.Error(t, err)

	got := instanceCustomAttributes(t, getInstanceMap(t, fx.componentID))
	require.Equal(t, "orig", got["owner"])
}
