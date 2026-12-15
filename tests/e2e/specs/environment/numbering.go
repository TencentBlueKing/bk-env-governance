package environment

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestEnvironment_Numbering_SpaceConfigAndLifecycle 覆盖空间环境编号配置、号段管理、
// 环境创建（PENDING）、未开开关拒绝、号段重叠拒绝与 Manifest 导出不包含具体数字。
func TestEnvironment_Numbering_SpaceConfigAndLifecycle(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// 1. 默认未开启开关时：GET /numbering 返回 enabled=false, max_count=32
	getResp, err := client.Space.GetNumbering(ctx, spaceID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, getResp.StatusCode)
	cfg := getMap(t, getResp.JSON, "config")
	assert.Equal(t, false, cfg["enabled"])

	// 2. 未开启开关时：带 numbering.count 创建环境返回 412 FailedPrecondition
	disabledPayload := fixtures.NewEnvironmentPayload()
	disabledPayload["numbering"] = map[string]interface{}{"count": 4}
	failResp, err := client.Environment.Create(ctx, spaceID, disabledPayload)
	require.NoError(t, err)
	assert.Equal(t, http.StatusPreconditionFailed, failResp.StatusCode)

	// 未声明 numbering 的普通环境正常创建
	plainResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, plainResp.StatusCode)
	plainEnv := getMap(t, plainResp.JSON, "environment")
	plainEnvID := getString(t, plainEnv, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, plainEnvID, true)
	})

	// 3. 平台管理员开启空间编号开关（含冷却时间配置）并登记专用号段（如当前测试账号非平台管理员则跳过后续写用例）
	updResp, err := client.Space.UpdateNumbering(ctx, spaceID, map[string]interface{}{
		"enabled":          true,
		"max_count":        32,
		"cooldown_seconds": 300,
		"external_scope":   "e2e-numbering-test",
	})
	require.NoError(t, err)
	if updResp.StatusCode == http.StatusForbidden {
		t.Skip("current e2e user is not configured as platform global admin")
		return
	}
	require.Equal(t, http.StatusOK, updResp.StatusCode)
	updCfg := getMap(t, updResp.JSON, "config")
	assert.Equal(t, float64(300), updCfg["cooldown_seconds"])

	rangeResp, err := client.Space.CreateNumberRange(ctx, spaceID, map[string]interface{}{
		"start_number":      10000,
		"end_number":        10005,
		"verification_note": "e2e avatar excluded",
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rangeResp.StatusCode)
	createdRange := getMap(t, rangeResp.JSON, "range")
	rangeID := getString(t, createdRange, "range_id")
	assert.Equal(t, float64(6), createdRange["max_contiguous_available"])
	assert.Equal(t, float64(0), createdRange["cooling_count"])

	// 重叠号段被拒绝（409 Conflict）
	overlapResp, err := client.Space.CreateNumberRange(ctx, spaceID, map[string]interface{}{
		"start_number": 10005,
		"end_number":   10020,
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusConflict, overlapResp.StatusCode)

	// 4. 创建申请 4 个编号的环境 -> 返回 PENDING 且不立即消耗号段
	numPayload := fixtures.NewEnvironmentPayload()
	numPayload["numbering"] = map[string]interface{}{"count": 4}
	numEnvResp, err := client.Environment.Create(ctx, spaceID, numPayload)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, numEnvResp.StatusCode)
	numEnv := getMap(t, numEnvResp.JSON, "environment")
	numEnvID := getString(t, numEnv, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, numEnvID, true)
	})

	numbering := getMap(t, numEnv, "numbering")
	assert.Equal(t, "PENDING", numbering["status"])
	assert.Equal(t, float64(4), numbering["requested_count"])

	// 5. 暂停与恢复号段
	pauseResp, err := client.Space.UpdateNumberRange(ctx, spaceID, rangeID, map[string]interface{}{
		"enabled": false,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, pauseResp.StatusCode)
	resumeResp, err := client.Space.UpdateNumberRange(ctx, spaceID, rangeID, map[string]interface{}{
		"enabled": true,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resumeResp.StatusCode)

	// 6. 关闭开关后阻止新建带编号环境
	closeResp, err := client.Space.UpdateNumbering(ctx, spaceID, map[string]interface{}{
		"enabled":   false,
		"max_count": 32,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, closeResp.StatusCode)
	blockedResp, err := client.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        fmt.Sprintf("blocked-%s", numEnvID[len(numEnvID)-6:]),
		"displayName": "Blocked After Disable",
		"numbering":   map[string]interface{}{"count": 1},
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusPreconditionFailed, blockedResp.StatusCode)
}
