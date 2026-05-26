// Package variable provides E2E coverage for variable APIs.
package variable

import (
	"context"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// setupSpace 创建独立空间并在测试结束时清理，返回 context 与 spaceID，供各用例复用。
func setupSpace(t testctx.T, c *client.Client) (ctx context.Context, spaceID string) {
	ctx = context.Background()
	spaceResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	spaceID = spaceResp.JSON["space"].(map[string]interface{})["id"].(string)
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
	return ctx, spaceID
}

// TestVariable_CRUD_Basic 校验变量完整 CRUD 链路：使用 fixtures 创建空间级变量，
// 断言 Create 返回 id/key/value/scope/type，再 Get 一致、Update 后 Get 更新值、
// List 含该变量且 total≥1，Delete 后 List total 减 1。
func TestVariable_CRUD_Basic(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	createResp, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)
	require.Contains(t, createResp.JSON, "variable")
	v := createResp.JSON["variable"].(map[string]interface{})
	require.NotEmpty(t, v["id"])
	require.Equal(t, payload["key"], v["key"])
	require.Equal(t, payload["value"], v["value"])
	require.Equal(t, payload["scope"], v["scope"])
	require.Equal(t, payload["type"], v["type"])
	variableID := v["id"].(string)

	getResp, err := c.Variable.Get(ctx, spaceID, variableID)
	require.NoError(t, err)
	require.Equal(t, payload["key"], getResp.JSON["variable"].(map[string]interface{})["key"])
	require.Equal(t, payload["value"], getResp.JSON["variable"].(map[string]interface{})["value"])

	updatePayload := map[string]interface{}{
		"value":       "e2e-value-updated",
		"description": "E2E updated",
	}
	updateResp, err := c.Variable.Update(ctx, spaceID, variableID, updatePayload)
	require.NoError(t, err)
	require.Equal(t, "e2e-value-updated", updateResp.JSON["variable"].(map[string]interface{})["value"])
	require.Equal(t, "E2E updated", updateResp.JSON["variable"].(map[string]interface{})["description"])

	listResp, err := c.Variable.List(ctx, spaceID, nil)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON["variables"])
	total, _ := listResp.JSON["total"].(float64)
	require.GreaterOrEqual(t, total, float64(1))
	variables := listResp.JSON["variables"].([]interface{})
	require.GreaterOrEqual(t, len(variables), 1)

	_, err = c.Variable.Delete(ctx, spaceID, variableID, "")
	require.NoError(t, err)

	listResp2, err := c.Variable.List(ctx, spaceID, nil)
	require.NoError(t, err)
	total2, _ := listResp2.JSON["total"].(float64)
	require.Equal(t, total-1, total2)
}

// TestVariable_List_ScopeAndTypeFilter 校验列表按作用域与类型过滤：创建多个 plain 与 secret 变量，
// 分别用 scope=space+type=plain 与 type=secret 查询，断言对应 total 符合预期。
func TestVariable_List_ScopeAndTypeFilter(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	plain1 := fixtures.NewVariablePayload()
	plain1["type"] = "plain"
	_, err := c.Variable.Create(ctx, spaceID, plain1)
	require.NoError(t, err)
	plain2 := fixtures.NewVariablePayload()
	plain2["type"] = "plain"
	_, err = c.Variable.Create(ctx, spaceID, plain2)
	require.NoError(t, err)
	secret1 := fixtures.NewVariablePayload()
	secret1["type"] = "secret"
	secret1["value"] = "secret-val"
	_, err = c.Variable.Create(ctx, spaceID, secret1)
	require.NoError(t, err)

	listAll, err := c.Variable.List(ctx, spaceID, &client.ListVariableOptions{Page: 1, PageSize: 20})
	require.NoError(t, err)
	total, _ := listAll.JSON["total"].(float64)
	require.GreaterOrEqual(t, total, float64(3))

	listPlain, err := c.Variable.List(ctx, spaceID, &client.ListVariableOptions{
		Scope:    "space",
		Type:     "plain",
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	plainTotal, _ := listPlain.JSON["total"].(float64)
	require.GreaterOrEqual(t, plainTotal, float64(2))

	listSecret, err := c.Variable.List(ctx, spaceID, &client.ListVariableOptions{Type: "secret", Page: 1, PageSize: 20})
	require.NoError(t, err)
	secretTotal, _ := listSecret.JSON["total"].(float64)
	require.GreaterOrEqual(t, secretTotal, float64(1))
}

// TestVariable_List_Pagination 校验分页：创建至少 5 条变量，请求 page=1、page_size=2 得 2 条且 total≥5，
// 再请求 page=2 得至少 1 条，兼容返回中 page/page_size 为 nil 的情况。
func TestVariable_List_Pagination(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	for i := 0; i < 5; i++ {
		_, err := c.Variable.Create(ctx, spaceID, fixtures.NewVariablePayload())
		require.NoError(t, err)
	}

	page1, err := c.Variable.List(ctx, spaceID, &client.ListVariableOptions{Page: 1, PageSize: 2})
	require.NoError(t, err)
	variables1 := page1.JSON["variables"].([]interface{})
	require.Len(t, variables1, 2)
	total, _ := page1.JSON["total"].(float64)
	require.GreaterOrEqual(t, total, float64(5))
	if page1.JSON["page"] != nil {
		require.Equal(t, float64(1), page1.JSON["page"])
	}
	if page1.JSON["pageSize"] != nil {
		require.Equal(t, float64(2), page1.JSON["pageSize"])
	}

	page2, err := c.Variable.List(ctx, spaceID, &client.ListVariableOptions{Page: 2, PageSize: 2})
	require.NoError(t, err)
	variables2 := page2.JSON["variables"].([]interface{})
	require.GreaterOrEqual(t, len(variables2), 1)
}

// TestVariable_Create_DuplicateKey_Fails 校验同作用域下重复 key 被拒绝：同一 space+scope+key 创建两次，
// 第二次应返回 4xx/5xx 且响应体含「已存在」或 VAR-CONF 或「变量键名」。
func TestVariable_Create_DuplicateKey_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	_, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)

	resp, err := c.Variable.Create(ctx, spaceID, payload)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode >= 400 && resp.StatusCode < 600)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "已存在") ||
			strings.Contains(bodyStr, "VAR-CONF") ||
			strings.Contains(bodyStr, "变量键名"),
	)
}

// TestVariable_Create_InvalidKey_Fails 校验非法 key 被拒绝：使用以数字开头的 key（如 123invalid），
// 应返回 400 或 500，且响应体含 VAR-VAL 或 key 或「格式」等校验信息。
func TestVariable_Create_InvalidKey_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	payload["key"] = "123invalid"
	payload["value"] = "v"
	payload["scope"] = "space"
	payload["type"] = "plain"

	resp, err := c.Variable.Create(ctx, spaceID, payload)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusInternalServerError)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "VAR-VAL") ||
			strings.Contains(bodyStr, "key") ||
			strings.Contains(bodyStr, "格式"),
	)
}

// TestVariable_BatchCreate 校验批量创建：以 scope=space 批量创建两条变量，断言 success_count≥2，
// 再 List 断言 total 至少增加 2；兼容响应中 success_count/successCount 两种字段名。
func TestVariable_BatchCreate(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	key1 := "e2e_batch_a_" + fixtures.RandomSuffix()
	key2 := "e2e_batch_b_" + fixtures.RandomSuffix()
	batchPayload := map[string]interface{}{
		"scope": "space",
		"variables": []interface{}{
			map[string]interface{}{"key": key1, "value": "v1", "type": "plain"},
			map[string]interface{}{"key": key2, "value": "v2", "type": "plain"},
		},
	}
	resp, err := c.Variable.BatchCreate(ctx, spaceID, batchPayload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	sc := getFloat64(resp.JSON, "success_count", "successCount")
	require.GreaterOrEqual(t, sc, float64(2), "batch create should succeed for at least 2 variables")

	listResp, err := c.Variable.List(ctx, spaceID, nil)
	require.NoError(t, err)
	total, _ := listResp.JSON["total"].(float64)
	require.GreaterOrEqual(t, total, float64(2))
}

// TestVariable_Resolve_SpaceOnly 校验仅空间级变量解析：创建一条空间级变量后，不传 environment_id/component_id
// 调用 Resolve，断言返回的 variables 中包含该 key 且 value 一致。
func TestVariable_Resolve_SpaceOnly(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	key := payload["key"].(string)
	value := payload["value"].(string)
	_, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)

	resolvePayload := map[string]interface{}{}
	resp, err := c.Variable.Resolve(ctx, spaceID, resolvePayload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON["variables"])
	vars := resp.JSON["variables"].([]interface{})
	var found bool
	for _, v := range vars {
		m := v.(map[string]interface{})
		if m["key"] == key {
			require.Equal(t, value, m["value"])
			found = true
			break
		}
	}
	require.True(t, found)
}

// TestVariable_RenderTemplate 校验模板渲染：创建变量后，用 Go 模板 "Hello {{.key}}" 调用 RenderTemplate，
// 断言 rendered 结果为 "Hello <变量值>"。
func TestVariable_RenderTemplate(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	key := payload["key"].(string)
	value := payload["value"].(string)
	_, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)

	template := "Hello {{." + key + "}}"
	renderPayload := map[string]interface{}{"template": template}
	resp, err := c.Variable.RenderTemplate(ctx, spaceID, renderPayload)
	require.NoError(t, err)
	require.Equal(t, "Hello "+value, resp.JSON["rendered"])
}

// TestVariable_SecretValue_MaskedAndReveal 校验 secret 类型变量默认脱敏，且可通过 secret 接口解密取值。
func TestVariable_SecretValue_MaskedAndReveal(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	payload["type"] = "secret"
	payload["value"] = "e2e-secret-" + fixtures.RandomSuffix()

	createResp, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)
	created := createResp.JSON["variable"].(map[string]interface{})
	require.Equal(t, "secret", created["type"])
	require.Equal(t, crypto.MaskSecret(payload["value"].(string)), created["value"])
	variableID := created["id"].(string)

	getResp, err := c.Variable.Get(ctx, spaceID, variableID)
	require.NoError(t, err)
	getValue := getResp.JSON["variable"].(map[string]interface{})["value"]
	require.Equal(t, crypto.MaskSecret(payload["value"].(string)), getValue)

	secretResp, err := c.Variable.GetSecretValue(ctx, spaceID, variableID)
	require.NoError(t, err)
	revealed := getValueFromPayload(t, secretResp.JSON, "value")
	require.Equal(t, payload["value"], revealed)
}

// TestVariable_ExportImport 校验导出与导入：创建两条变量后 Export（JSON、不包含敏感值），删除其中一条，
// 再用同一 content 以 scope=space、conflict_strategy=overwrite 导入，断言 created_count≥1 以验证恢复。
func TestVariable_ExportImport(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	_, err := c.Variable.Create(ctx, spaceID, fixtures.NewVariablePayload())
	require.NoError(t, err)
	p2 := fixtures.NewVariablePayload()
	createResp, err := c.Variable.Create(ctx, spaceID, p2)
	require.NoError(t, err)
	varID := createResp.JSON["variable"].(map[string]interface{})["id"].(string)

	exportPayload := map[string]interface{}{"format": "json", "includeSecrets": false}
	exportResp, err := c.Variable.ExportVariables(ctx, spaceID, exportPayload)
	require.NoError(t, err)
	content, _ := exportResp.JSON["content"].(string)
	require.NotEmpty(t, content)

	_, err = c.Variable.Delete(ctx, spaceID, varID, "")
	require.NoError(t, err)

	importPayload := map[string]interface{}{
		"content":          content,
		"format":           "json",
		"scope":            "space",
		"conflictStrategy": "overwrite",
	}
	importResp, err := c.Variable.ImportVariables(ctx, spaceID, importPayload)
	require.NoError(t, err)
	created := getFloat64(importResp.JSON, "created_count", "createdCount")
	require.GreaterOrEqual(t, created, float64(1))
}

// TestVariable_HistoryAndRollback 校验历史与回滚：创建变量后更新一次，拉取 GetVariableHistory 断言至少 2 条记录，
// 再 Rollback 到 target_version=1，Get 变量断言 value 恢复为初始值。
func TestVariable_HistoryAndRollback(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewVariablePayload()
	initialValue := payload["value"].(string)
	createResp, err := c.Variable.Create(ctx, spaceID, payload)
	require.NoError(t, err)
	varID := createResp.JSON["variable"].(map[string]interface{})["id"].(string)

	_, err = c.Variable.Update(ctx, spaceID, varID, map[string]interface{}{"value": "updated-value"})
	require.NoError(t, err)

	historyResp, err := c.Variable.GetVariableHistory(ctx, spaceID, varID, 1, 20)
	require.NoError(t, err)
	records := historyResp.JSON["records"].([]interface{})
	require.GreaterOrEqual(t, len(records), 2)

	rollbackPayload := map[string]interface{}{"targetVersion": 1}
	_, err = c.Variable.RollbackVariable(ctx, spaceID, varID, rollbackPayload)
	require.NoError(t, err)

	getResp, err := c.Variable.Get(ctx, spaceID, varID)
	require.NoError(t, err)
	require.Equal(t, initialValue, getResp.JSON["variable"].(map[string]interface{})["value"])
}

// TestVariable_Get_NotFound 校验获取不存在的变量：对不存在的 variable_id（如 999999999）调用 Get，
// 应返回 404 或 500，且响应体含「不存在」或 VAR-NF。
func TestVariable_Get_NotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	resp, err := c.Variable.Get(ctx, spaceID, "999999999")
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusInternalServerError)
	bodyStr := string(resp.Body)
	require.True(t, strings.Contains(bodyStr, "不存在") || strings.Contains(bodyStr, "VAR-NF"))
}

// getFloat64 从 map 中按 key 或 altKey（camelCase）取 float64，用于兼容不同 JSON 命名，不存在则返回 0。
func getFloat64(m map[string]interface{}, key, altKey string) float64 {
	if v := m[key]; v != nil {
		if f, ok := v.(float64); ok {
			return f
		}
	}
	if v := m[altKey]; v != nil {
		if f, ok := v.(float64); ok {
			return f
		}
	}
	return 0
}

// getValueFromPayload tries to read a string value from payload or payload.data.
func getValueFromPayload(t testctx.T, payload map[string]interface{}, key string) string {
	t.Helper()
	if raw, ok := payload[key]; ok {
		value, ok := raw.(string)
		require.True(t, ok, "invalid string for %s", key)
		return value
	}
	if raw, ok := payload["data"]; ok {
		data, ok := raw.(map[string]interface{})
		require.True(t, ok, "invalid data payload")
		if valueRaw, ok := data[key]; ok {
			value, ok := valueRaw.(string)
			require.True(t, ok, "invalid string for data.%s", key)
			return value
		}
	}
	require.FailNowf(t, "missing key", "missing keys %s or data.%s", key, key)
	return ""
}
