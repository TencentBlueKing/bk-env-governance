// Package credential provides E2E coverage for credential APIs.
package credential

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// setupSpace 创建 E2E 用空间并在测试结束时清理，返回 ctx 与 spaceID。
func setupSpace(t testctx.T, c *client.Client) (ctx context.Context, spaceID string) {
	ctx = context.Background()
	spaceResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	spaceID = spaceResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceID, true)
	})
	return ctx, spaceID
}

// setupTwoSpaces 创建两个空间并在测试结束时清理，返回 ctx、spaceAID、spaceBID。
func setupTwoSpaces(t testctx.T, c *client.Client) (ctx context.Context, spaceAID, spaceBID string) {
	ctx = context.Background()
	spaceAResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	spaceAID = spaceAResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
	spaceBResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	spaceBID = spaceBResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
	t.Cleanup(func() {
		_, _ = c.Space.Delete(ctx, spaceAID, true)
		_, _ = c.Space.Delete(ctx, spaceBID, true)
	})
	return ctx, spaceAID, spaceBID
}

// getFloat64 从 map 中按 key 或 altKey（camelCase）取 float64，不存在则返回 0。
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

// getCredString 从 credential 对象取字符串，兼容 snake_case 与 camelCase。
func getCredString(m map[string]interface{}, key, altKey string) string {
	if v := m[key]; v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	if v := m[altKey]; v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// fmtCredID 将 id（可能为 string 或 float64）转为 string。
func fmtCredID(id interface{}) string {
	if id == nil {
		return ""
	}
	if s, ok := id.(string); ok {
		return s
	}
	if f, ok := id.(float64); ok {
		return fmt.Sprintf("%.0f", f)
	}
	return ""
}

// TestCredential_CRUD_Basic 校验凭证完整 CRUD：使用 fixture 创建 → Get 校验字段 → Update 显示名/描述 → List 含本条 → Delete 后 List 总数减一。
func TestCredential_CRUD_Basic(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewCredentialPayload()
	createResp, err := c.Credential.Create(ctx, spaceID, payload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)
	require.Contains(t, createResp.JSON, "credential")
	cred := createResp.JSON["credential"].(map[string]interface{})
	require.NotEmpty(t, getCredString(cred, "id", "id"))
	require.Equal(t, payload["name"], getCredString(cred, "name", "name"))
	require.Equal(t, payload["displayName"], getCredString(cred, "display_name", "displayName"))
	require.Equal(t, payload["type"], getCredString(cred, "type", "type"))
	require.Equal(t, "active", getCredString(cred, "status", "status"))
	credentialID := fmtCredID(cred["id"])

	getResp, err := c.Credential.Get(ctx, spaceID, credentialID)
	require.NoError(t, err)
	gc := getResp.JSON["credential"].(map[string]interface{})
	require.Equal(t, payload["name"], getCredString(gc, "name", "name"))
	require.Equal(t, payload["displayName"], getCredString(gc, "display_name", "displayName"))

	updatePayload := map[string]interface{}{
		"displayName": "E2E Credential Updated",
		"description": "E2E updated",
	}
	updateResp, err := c.Credential.Update(ctx, spaceID, credentialID, updatePayload)
	require.NoError(t, err)
	uc := updateResp.JSON["credential"].(map[string]interface{})
	require.Equal(t, "E2E Credential Updated", getCredString(uc, "display_name", "displayName"))
	require.Equal(t, "E2E updated", getCredString(uc, "description", "description"))

	listResp, err := c.Credential.List(ctx, spaceID, nil)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON["credentials"])
	total := getFloat64(listResp.JSON, "total", "total")
	require.GreaterOrEqual(t, total, float64(1))
	credentials := listResp.JSON["credentials"].([]interface{})
	require.GreaterOrEqual(t, len(credentials), 1)

	_, err = c.Credential.Delete(ctx, spaceID, credentialID, false)
	require.NoError(t, err)

	listResp2, err := c.Credential.List(ctx, spaceID, nil)
	require.NoError(t, err)
	total2 := getFloat64(listResp2.JSON, "total", "total")
	require.Equal(t, total-1, total2)
}

// TestCredential_List_Pagination 校验列表分页：创建 5 条凭证，请求 page=1&page_size=2 得到 2 条且 total≥5，第二页至少 1 条。
func TestCredential_List_Pagination(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	for i := 0; i < 5; i++ {
		_, err := c.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
		require.NoError(t, err)
	}

	page1, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{Page: 1, PageSize: 2})
	require.NoError(t, err)
	creds1 := page1.JSON["credentials"].([]interface{})
	require.Len(t, creds1, 2)
	total := getFloat64(page1.JSON, "total", "total")
	require.GreaterOrEqual(t, total, float64(5))
	if page1.JSON["page"] != nil {
		require.Equal(t, float64(1), page1.JSON["page"])
	}
	if page1.JSON["pageSize"] != nil {
		require.Equal(t, float64(2), page1.JSON["pageSize"])
	}

	page2, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{Page: 2, PageSize: 2})
	require.NoError(t, err)
	creds2 := page2.JSON["credentials"].([]interface{})
	require.GreaterOrEqual(t, len(creds2), 1)
}

// TestCredential_List_TypeAndStatusFilter verifies filtering by type and status.
func TestCredential_List_TypeAndStatusFilter(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	_, err := c.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	p2 := fixtures.NewCredentialPayload()
	createResp, err := c.Credential.Create(ctx, spaceID, p2)
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])
	_, err = c.Credential.Disable(ctx, spaceID, credID)
	require.NoError(t, err)

	listAll, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{Page: 1, PageSize: 20})
	require.NoError(t, err)
	totalAll := getFloat64(listAll.JSON, "total", "total")
	require.GreaterOrEqual(t, totalAll, float64(2))

	listActive, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{
		Type:     "generic",
		Status:   "active",
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	activeTotal := getFloat64(listActive.JSON, "total", "total")
	require.GreaterOrEqual(t, activeTotal, float64(1))

	listDisabled, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{
		Status:   "disabled",
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	disabledTotal := getFloat64(listDisabled.JSON, "total", "total")
	require.GreaterOrEqual(t, disabledTotal, float64(1))
}

// TestCredential_List_KeywordFilter 校验关键字过滤：以某条凭证唯一的 name 作为 keyword，List 只命中该条。
func TestCredential_List_KeywordFilter(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	target := fixtures.NewCredentialPayload()
	_, err := c.Credential.Create(ctx, spaceID, target)
	require.NoError(t, err)
	_, err = c.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
	require.NoError(t, err)

	targetName := target["name"].(string)
	listResp, err := c.Credential.List(ctx, spaceID, &client.ListCredentialOptions{
		Keyword: targetName, Page: 1, PageSize: 20,
	})
	require.NoError(t, err)
	total := getFloat64(listResp.JSON, "total", "total")
	require.Equal(t, float64(1), total)
	credentials := listResp.JSON["credentials"].([]interface{})
	require.Len(t, credentials, 1)
	require.Equal(t, targetName, getCredString(credentials[0].(map[string]interface{}), "name", "name"))
}

// TestCredential_Create_Rainbow_DuplicateActive_Fails 校验 rainbow 单例：同空间已有 active rainbow 时拒绝创建第二条。
func TestCredential_Create_Rainbow_DuplicateActive_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	first := fixtures.NewRainbowCredentialPayload()
	_, err := c.Credential.Create(ctx, spaceID, first)
	require.NoError(t, err)

	second := fixtures.NewRainbowCredentialPayload()
	resp, err := c.Credential.Create(ctx, spaceID, second)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode >= 400 && resp.StatusCode < 600)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "CRD-CONF-003") ||
			strings.Contains(bodyStr, "有效凭证") ||
			strings.Contains(bodyStr, "CONF"),
	)
}

// TestCredential_Create_DuplicateName_Fails 校验同名凭证创建失败：同一空间内用相同 name 创建两次，第二次应返回 4xx 且错误信息含「已存在」或相关标识。
func TestCredential_Create_DuplicateName_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewCredentialPayload()
	_, err := c.Credential.Create(ctx, spaceID, payload)
	require.NoError(t, err)

	resp, err := c.Credential.Create(ctx, spaceID, payload)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode >= 400 && resp.StatusCode < 600)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "已存在") ||
			strings.Contains(bodyStr, "name") ||
			strings.Contains(bodyStr, "CRED"),
	)
}

// TestCredential_Get_NotFound 校验获取不存在的凭证：对不存在的 credential_id 调用 Get，应返回 404 或 5xx 且错误信息含「不存在」。
func TestCredential_Get_NotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	resp, err := c.Credential.Get(ctx, spaceID, "999999999")
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusInternalServerError)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "不存在") ||
			strings.Contains(bodyStr, "CRED") ||
			strings.Contains(bodyStr, "not found"),
	)
}

// TestCredential_Create_InvalidName_Fails verifies invalid credential names are rejected.
func TestCredential_Create_InvalidName_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	tests := []struct {
		name string
		cred string
	}{
		{"empty name", ""},
		{"too short", "a"},
		{"starts with number", "1invalid"},
		{"contains uppercase", "Invalid-Name"},
		{"contains underscore", "invalid_name"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t testctx.T) {
			payload := fixtures.NewCredentialPayload()
			payload["name"] = tc.cred
			if tc.cred == "" {
				payload["name"] = ""
			}
			resp, err := c.Credential.Create(ctx, spaceID, payload)
			require.Error(t, err)
			require.NotNil(t, resp)
			require.True(t, resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusInternalServerError)
			bodyStr := string(resp.Body)
			require.True(
				t,
				strings.Contains(bodyStr, "name") ||
					strings.Contains(bodyStr, "CRED") ||
					strings.Contains(bodyStr, "格式"),
			)
		})
	}
}

// TestCredential_Enable_Rainbow_DuplicateActive_Fails 校验 rainbow 单例：启用第二条时若已有 active rainbow 则拒绝。
func TestCredential_Enable_Rainbow_DuplicateActive_Fails(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	first := fixtures.NewRainbowCredentialPayload()
	createA, err := c.Credential.Create(ctx, spaceID, first)
	require.NoError(t, err)
	credAID := fmtCredID(createA.JSON["credential"].(map[string]interface{})["id"])

	_, err = c.Credential.Disable(ctx, spaceID, credAID)
	require.NoError(t, err)

	second := fixtures.NewRainbowCredentialPayload()
	createB, err := c.Credential.Create(ctx, spaceID, second)
	require.NoError(t, err)
	credBID := fmtCredID(createB.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Enable(ctx, spaceID, credAID)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode >= 400 && resp.StatusCode < 600)
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "CRD-CONF-003") ||
			strings.Contains(bodyStr, "有效凭证") ||
			strings.Contains(bodyStr, "CONF"),
	)

	getB, err := c.Credential.Get(ctx, spaceID, credBID)
	require.NoError(t, err)
	require.Equal(
		t,
		"active",
		getCredString(getB.JSON["credential"].(map[string]interface{}), "status", "status"),
	)
}

// TestCredential_Enable_Disable 校验启用/禁用：创建凭证后 Disable，Get 断言 status=disabled；再 Enable，Get 断言 status=active。
func TestCredential_Enable_Disable(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	createResp, err := c.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := createResp.JSON["credential"].(map[string]interface{})["id"].(string)

	_, err = c.Credential.Disable(ctx, spaceID, credID)
	require.NoError(t, err)
	getResp, err := c.Credential.Get(ctx, spaceID, credID)
	require.NoError(t, err)
	require.Equal(t, "disabled", getCredString(getResp.JSON["credential"].(map[string]interface{}), "status", "status"))

	_, err = c.Credential.Enable(ctx, spaceID, credID)
	require.NoError(t, err)
	getResp2, err := c.Credential.Get(ctx, spaceID, credID)
	require.NoError(t, err)
	require.Equal(t, "active", getCredString(getResp2.JSON["credential"].(map[string]interface{}), "status", "status"))
}

// TestCredential_ListCredentialTypes 校验凭证类型列表：调用 ListCredentialTypes 得到至少一条类型，且包含 migrate 种子中的 generic。
func TestCredential_ListCredentialTypes(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Credential.ListCredentialTypes(ctx, "")
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Contains(t, resp.JSON, "types")
	types := resp.JSON["types"].([]interface{})
	require.GreaterOrEqual(t, len(types), 1)
	var foundGeneric bool
	for _, typ := range types {
		m := typ.(map[string]interface{})
		code, _ := m["code"].(string)
		if code == "generic" {
			foundGeneric = true
			break
		}
	}
	require.True(t, foundGeneric, "expected credential type 'generic' from migrate seed")
}

// ==================== 跨空间隔离（SpaceID 校验）E2E ====================
// 校验：使用空间 A 的 credential_id 在空间 B 的上下文中请求时，网关/服务返回 404，防止跨空间越权。

// TestCredential_CrossSpace_Get_ReturnsNotFound verifies cross-space reads are rejected.
func TestCredential_CrossSpace_Get_ReturnsNotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceAID, spaceBID := setupTwoSpaces(t, c)

	createResp, err := c.Credential.Create(ctx, spaceAID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Get(ctx, spaceBID, credID)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && resp.StatusCode < 600))
	bodyStr := string(resp.Body)
	require.True(
		t,
		strings.Contains(bodyStr, "不存在") ||
			strings.Contains(bodyStr, "not found") ||
			strings.Contains(bodyStr, "CRED"),
	)

	getInA, err := c.Credential.Get(ctx, spaceAID, credID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, getInA.StatusCode)
}

// TestCredential_CrossSpace_Update_ReturnsNotFound verifies cross-space updates are rejected.
func TestCredential_CrossSpace_Update_ReturnsNotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceAID, spaceBID := setupTwoSpaces(t, c)

	createResp, err := c.Credential.Create(ctx, spaceAID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Update(ctx, spaceBID, credID, map[string]interface{}{"description": "hack"})
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && resp.StatusCode < 600))
}

// TestCredential_CrossSpace_Delete_ReturnsNotFound verifies cross-space deletes are rejected.
func TestCredential_CrossSpace_Delete_ReturnsNotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceAID, spaceBID := setupTwoSpaces(t, c)

	createResp, err := c.Credential.Create(ctx, spaceAID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Delete(ctx, spaceBID, credID, false)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && resp.StatusCode < 600))

	getResp, err := c.Credential.Get(ctx, spaceAID, credID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, getResp.StatusCode)
}

// TestCredential_CrossSpace_Enable_ReturnsNotFound verifies cross-space enables are rejected.
func TestCredential_CrossSpace_Enable_ReturnsNotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceAID, spaceBID := setupTwoSpaces(t, c)

	createResp, err := c.Credential.Create(ctx, spaceAID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Enable(ctx, spaceBID, credID)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && resp.StatusCode < 600))
}

// TestCredential_CrossSpace_Disable_ReturnsNotFound verifies cross-space disables are rejected.
func TestCredential_CrossSpace_Disable_ReturnsNotFound(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceAID, spaceBID := setupTwoSpaces(t, c)

	createResp, err := c.Credential.Create(ctx, spaceAID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])

	resp, err := c.Credential.Disable(ctx, spaceBID, credID)
	require.Error(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && resp.StatusCode < 600))
}

// TestCredential_Create_WithoutDisplayName 显示名称为选填，不填时以凭证名称展示。
func TestCredential_Create_WithoutDisplayName(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	payload := fixtures.NewCredentialPayload()
	delete(payload, "displayName")
	createResp, err := c.Credential.Create(ctx, spaceID, payload)
	require.NoError(t, err)
	cred := createResp.JSON["credential"].(map[string]interface{})
	require.Equal(t, payload["name"], cred["name"])
	require.Empty(t, cred["displayName"])
}

// TestCredential_SM4_CreateVerify exercises SM4 encrypt path configured in E2E
// environment-server: create → Verify（服务端解密校验，明文不经网关返回）。
func TestCredential_SM4_CreateVerify(t testctx.T) {
	c := e2e.NewClient()
	ctx, spaceID := setupSpace(t, c)

	createResp, err := c.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	cred := createResp.JSON["credential"].(map[string]interface{})
	credentialID := fmtCredID(cred["id"])
	require.NotEmpty(t, credentialID)

	verifyResp, err := c.Credential.Verify(ctx, spaceID, credentialID)
	require.NoError(t, err)
	require.NotNil(t, verifyResp.JSON)
	valid, _ := verifyResp.JSON["valid"].(bool)
	require.True(t, valid, "verify should succeed for SM4-encrypted credential")
}
