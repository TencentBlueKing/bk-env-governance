// Package plugin provides package functionality.
package plugin

import (
	"context"
	"encoding/json"
	"os"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// 默认 E2E 的 plugin-server 未配置 CMDB（见 configs/plugin-server.yaml），
// 对应 CMDB 接口应返回 HTTP 503。若你在自定义环境中写入了真实 cmdb 并期望成功响应，
// 可设置 E2E_PLUGIN_RESOURCES_EXTERNAL=1 以跳过「未配置应 503」的用例。
func skipIfExternalPluginResourcesConfigured(t testctx.T) {
	t.Helper()
	if os.Getenv("E2E_PLUGIN_RESOURCES_EXTERNAL") == "1" {
		t.Skip("E2E_PLUGIN_RESOURCES_EXTERNAL=1: skipping tests that expect CMDB to be unset")
	}
}

// jsonInt extracts an integer from decoded JSON (float64 / json.Number / int).
func jsonInt(t testctx.T, v interface{}) int64 {
	t.Helper()
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case json.Number:
		n, err := x.Int64()
		require.NoError(t, err)
		return n
	default:
		require.FailNowf(t, "unexpected numeric type", "%T", v)
		return 0
	}
}

// TestPluginResource_CommonCountries_Gateway 经 Gateway 拉取国家静态表：与 design 一致 58 条。
func TestPluginResource_CommonCountries_Gateway(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCommonCountries(ctx)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Equal(t, 200, resp.StatusCode)

	total := jsonInt(t, resp.JSON["total"])
	require.Equal(t, int64(58), total)

	countries, ok := resp.JSON["countries"].([]interface{})
	require.True(t, ok, "countries must be array")
	require.Len(t, countries, 58)
}

// TestPluginResource_CommonProvinces_China_Gateway 中国省份 33 条。
func TestPluginResource_CommonProvinces_China_Gateway(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCommonProvinces(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	require.Equal(t, int64(33), jsonInt(t, resp.JSON["total"]))
	provinces, ok := resp.JSON["provinces"].([]interface{})
	require.True(t, ok)
	require.Len(t, provinces, 33)
}

// TestPluginResource_CommonProvinces_NonChina_Gateway 非中国仅返回默认一条「默认」。
func TestPluginResource_CommonProvinces_NonChina_Gateway(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCommonProvinces(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	require.Equal(t, int64(1), jsonInt(t, resp.JSON["total"]))
	provinces, ok := resp.JSON["provinces"].([]interface{})
	require.True(t, ok)
	require.Len(t, provinces, 1)
	first, ok := provinces[0].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "默认", getStringAny(t, first, "name"))
}

// TestPluginResource_CommonISPs_Gateway 运营商静态表 38 条。
func TestPluginResource_CommonISPs_Gateway(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCommonISPs(ctx)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	require.Equal(t, int64(38), jsonInt(t, resp.JSON["total"]))
	isps, ok := resp.JSON["isps"].([]interface{})
	require.True(t, ok)
	require.Len(t, isps, 38)
}

// TestPluginResource_CmdbBusinessGroups_ServiceUnavailable_WhenCMDBNotConfigured 默认 E2E 未配置 CMDB 时应返回 503。
// 若当前环境已接入真实 CMDB（本接口返回 200），则自动跳过本用例，避免与本地 Docker 配置冲突。
func TestPluginResource_CmdbBusinessGroups_ServiceUnavailable_WhenCMDBNotConfigured(t testctx.T) {
	skipIfExternalPluginResourcesConfigured(t)
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCmdbBusinessGroups(ctx)
	if err == nil && resp != nil && resp.StatusCode == 200 {
		t.Skip("CMDB is configured (business-groups returned 200); unset CMDB or use default E2E config to assert 503")
	}
	require.Error(t, err)
	require.NotNil(t, resp)
	require.Equal(t, 503, resp.StatusCode, "codes.Unavailable → HTTP 503")
}

// requireExternalPluginResources 仅当 E2E_PLUGIN_RESOURCES_EXTERNAL=1 时运行（plugin-server 已配置真实 CMDB）。
// 用法：E2E_BASE_URL=http://127.0.0.1:8080 E2E_PLUGIN_RESOURCES_EXTERNAL=1 E2E_LABEL_FILTER='service:plugin' make test-e2e
func requireExternalPluginResources(t testctx.T) {
	t.Helper()
	if os.Getenv("E2E_PLUGIN_RESOURCES_EXTERNAL") != "1" {
		t.Skip("set E2E_PLUGIN_RESOURCES_EXTERNAL=1 to run CMDB integration success-path tests")
	}
}

// cmdbSearchName 返回 CMDB 搜索用名称；可通过 E2E_PLUGIN_RESOURCES_CMDB_KEYWORD 覆盖（不同环境数据不同）。
func cmdbSearchName() string {
	if k := os.Getenv("E2E_PLUGIN_RESOURCES_CMDB_KEYWORD"); k != "" {
		return k
	}
	return "技术"
}

func requireJSONArrayKey(t testctx.T, payload map[string]interface{}, key string) []interface{} {
	t.Helper()
	raw, ok := payload[key]
	require.True(t, ok, "missing %q", key)
	arr, ok := raw.([]interface{})
	require.True(t, ok, "%q must be array", key)
	return arr
}

// TestPluginResource_CmdbBusinessGroups_Gateway_ExternalOK 真实 CMDB：BG 全量列表。
func TestPluginResource_CmdbBusinessGroups_Gateway_ExternalOK(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.ListCmdbBusinessGroups(ctx)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	groups := requireJSONArrayKey(t, resp.JSON, "groups")
	require.GreaterOrEqual(t, len(groups), 1, "expect at least one BG from CMDB")
	require.Equal(t, int64(len(groups)), jsonInt(t, resp.JSON["total"]))
}

// TestPluginResource_CmdbBusinessDepartments_Gateway_ExternalOK 真实 CMDB：业务部门搜索。
func TestPluginResource_CmdbBusinessDepartments_Gateway_ExternalOK(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.SearchCmdbBusinessDepartments(ctx, cmdbSearchName())
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	depts := requireJSONArrayKey(t, resp.JSON, "departments")
	require.Equal(t, int64(len(depts)), jsonInt(t, resp.JSON["total"]))
}

// TestPluginResource_CmdbOperationProducts_Gateway_ExternalOK 真实 CMDB：运营产品（无必填过滤时拉全量）。
func TestPluginResource_CmdbOperationProducts_Gateway_ExternalOK(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.SearchCmdbOperationProducts(ctx)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	products := requireJSONArrayKey(t, resp.JSON, "products")
	require.GreaterOrEqual(t, len(products), 1, "expect CMDB to return at least one operation product")
	require.Equal(t, int64(len(products)), jsonInt(t, resp.JSON["total"]))
}

// TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK 真实 CMDB：一级业务搜索（带名称过滤）。
func TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	kw := cmdbSearchName()
	resp, err := c.Plugin.SearchCmdbBusinessLevel1(ctx, kw)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	biz := requireJSONArrayKey(t, resp.JSON, "businesses")
	require.Equal(t, int64(len(biz)), jsonInt(t, resp.JSON["total"]))
}

// TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK_NoFilter 真实 CMDB：一级业务无过滤，仅默认分页。
func TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK_NoFilter(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Plugin.SearchCmdbBusinessLevel1(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	biz := requireJSONArrayKey(t, resp.JSON, "businesses")
	require.GreaterOrEqual(t, len(biz), 1, "expect CMDB to return at least one level-1 business when unfiltered")
	require.Equal(t, int64(len(biz)), jsonInt(t, resp.JSON["total"]))
}

// TestPluginResource_CmdbBusinessLevel2_Gateway_ExternalOK 真实 CMDB：二级业务搜索（使用名称过滤）。
func TestPluginResource_CmdbBusinessLevel2_Gateway_ExternalOK(t testctx.T) {
	requireExternalPluginResources(t)
	c := e2e.NewClient()
	ctx := context.Background()

	kw := cmdbSearchName()
	resp, err := c.Plugin.SearchCmdbBusinessLevel2(ctx, kw)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.NotNil(t, resp.JSON)

	biz := requireJSONArrayKey(t, resp.JSON, "businesses")
	require.Equal(t, int64(len(biz)), jsonInt(t, resp.JSON["total"]))
}
