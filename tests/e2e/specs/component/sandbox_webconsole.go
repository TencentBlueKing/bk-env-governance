// Package component provides package functionality.
package component

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestSandboxWebConsole_AuthAuditAndIsolation 覆盖沙箱实例 WebConsole 直连登录端到端链路：
//  1. 空间所有者通过网关申请临时会话：返回 200、Cache-Control: no-store 与有效终端地址，
//     且 BCS Mock 收到按空间隔离的命名空间 bkenv-sbx-{space_id}、主容器 main 与纯应用态凭证；
//  2. 空间只读成员 viewer 与仅授权同空间其他环境的 developer 请求均返回 403；
//  3. 传入不存在的 instanceName 返回 404；
//  4. 审计日志准确记录 console_login 成功与拒绝记录（带 environment_id label 且不含 console_url / session_id）。
func TestSandboxWebConsole_AuthAuditAndIsolation(t testctx.T) {
	_ = mock(t)
	extMock := setup.CurrentMockExtAPIServer()
	require.NotNil(t, extMock, "E2E 外部接口 Mock 未启动")
	wcStart := len(extMock.WebConsoleCalls())

	c, ctx := e2e.NewClient(), context.Background()
	spacePayload := fixtures.NewSpacePayload()
	spacePayload["bkBizId"] = 2001234
	spaceResp, err := c.Space.Create(ctx, spacePayload)
	require.NoError(t, err)
	spaceID := stringField(t, nested(t, spaceResp.JSON, "space"), "spaceId", "space_id")
	t.Cleanup(func() { _, _ = c.Space.Delete(context.Background(), spaceID, true) })

	env1Resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env1ID := stringField(t, nested(t, env1Resp.JSON, "environment"), "environmentId", "environment_id")
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(context.Background(), spaceID, env1ID, true) })

	env2Resp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env2ID := stringField(t, nested(t, env2Resp.JSON, "environment"), "environmentId", "environment_id")
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(context.Background(), spaceID, env2ID, true) })

	templates, err := c.Component.ListTemplates(ctx, "-", 1, 200)
	require.NoError(t, err)
	var templateID string
	for _, raw := range templates.JSON["templates"].([]any) {
		tpl := raw.(map[string]any)
		if tpl["provider"] == "system" && tpl["componentType"] == "sandbox" {
			templateID = stringField(t, tpl, "templateId", "template_id", "id")
			break
		}
	}
	require.NotEmpty(t, templateID)

	cfg := sandboxConfig(1)
	delete(cfg, "provider")
	delete(cfg, "component_type")
	delete(cfg, "instance_type")
	spec := fixtures.NewCanvasComponentSpecWithConfig(templateID, "sandbox_wc", cfg)
	spec["name"], spec["instanceType"], spec["provider"] = "sandbox_wc", "managed", "system"
	_, err = c.Environment.SaveCanvas(ctx, spaceID, env1ID, fixtures.NewSaveCanvasPayload([]map[string]any{spec}))
	require.NoError(t, err)

	listed, err := c.Component.ListInstancesByEnv(ctx, spaceID, env1ID, 1, 100)
	require.NoError(t, err)
	firstInst := listed.JSON["instances"].([]any)[0].(map[string]any)
	componentID := stringField(t, firstInst, "componentId", "component_id", "id")

	deployTask := environmentTask(t, c, ctx, spaceID, env1ID)
	waitTask(t, c, ctx, deployTask, "success")
	waitEnvironment(t, c, ctx, spaceID, env1ID, "running")

	instResp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	hosts := nested(t, nested(t, instResp.JSON, "instance"), "outputValues")["hosts"].([]any)
	require.Len(t, hosts, 1)
	host := hosts[0].(map[string]any)
	hostName := stringField(t, host, "name")
	hostIP := stringField(t, host, "ip")

	// 1. 合法申请：单实例可缺省 instanceName，返回短效链接与 Cache-Control: no-store
	wcResp, err := c.Component.CreateConsoleSession(ctx, spaceID, componentID, env1ID, "")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, wcResp.StatusCode)
	require.Contains(t, wcResp.Headers.Get("Cache-Control"), "no-store")
	consoleURL := stringField(t, wcResp.JSON, "consoleUrl")
	require.True(t, strings.HasPrefix(consoleURL, "https://bcs.example.com/"))
	require.Equal(t, hostName, stringField(t, wcResp.JSON, "instanceName"))
	require.Equal(t, hostIP, stringField(t, wcResp.JSON, "instanceIp"))

	calls := extMock.WebConsoleCalls()[wcStart:]
	require.Len(t, calls, 1)
	require.Equal(t, "e2e-bcs-project", calls[0].ProjectID)
	require.Equal(t, "BCS-K8S-E2E-SANDBOX", calls[0].ClusterID)
	require.Equal(t, "bkenv-sbx-"+strings.ToLower(spaceID), calls[0].Namespace)
	require.Equal(t, hostName+"-pod", calls[0].PodName)
	require.Equal(t, "main", calls[0].ContainerName)
	require.False(t, calls[0].HasUserCred, "调用 BCS create_web_console_sessions 须为纯应用态")
	require.EqualValues(t, 5, calls[0].SessionTimeout)
	require.EqualValues(t, 30, calls[0].ConnIdleTimeout)
	require.Empty(t, calls[0].Command)

	// 2. 越权验证：viewer 与仅授权 env2 的 developer 访问 env1 沙箱均被 403 拒绝
	viewerPayload := fixtures.NewMemberPayload("viewer", "space", nil)
	viewerPayload["userId"] = e2e.E2EViewerUserID
	_, err = c.Member.Add(ctx, spaceID, viewerPayload)
	require.NoError(t, err)

	env2DevPayload := fixtures.NewMemberPayload("developer", "environment", []string{env2ID})
	env2DevID := env2DevPayload["userId"].(string)
	_, err = c.Member.Add(ctx, spaceID, env2DevPayload)
	require.NoError(t, err)
	env2DevToken, err := middleware.GenerateAccessToken(e2e.E2EJWTConfig(), &bklogin.UserInfo{
		BkUID:       env2DevID,
		Username:    env2DevID,
		DisplayName: "Env2 Dev",
	})
	require.NoError(t, err)

	viewerCli := e2e.NewViewerClient().Component
	viewerResp, err := viewerCli.CreateConsoleSession(ctx, spaceID, componentID, env1ID, hostName)
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, viewerResp.StatusCode)

	crossEnvClient := client.New(e2e.BaseURL()).WithUser(env2DevID)
	crossEnvClient.BearerToken = env2DevToken
	crossEnvResp, err := crossEnvClient.Component.CreateConsoleSession(ctx, spaceID, componentID, env1ID, hostName)
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, crossEnvResp.StatusCode)

	// 3. 实例白名单校验：不存在的 instanceName 返回 404
	badInstResp, err := c.Component.CreateConsoleSession(ctx, spaceID, componentID, env1ID, "sbx-not-owned-0")
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, badInstResp.StatusCode)

	// 确认拒绝场景未触发任何新的 BCS 出网调用
	require.Len(t, extMock.WebConsoleCalls()[wcStart:], 1)

	// 4. 审计落库核验（含成功与拒绝，严禁落盘 consoleUrl 或 session_id）
	var hasSuccess, hasDenied bool
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		auditResp, err := c.Audit.ListLogs(ctx, spaceID)
		require.NoError(t, err)
		if logs, ok := auditResp.JSON["logs"].([]any); ok {
			hasSuccess, hasDenied = false, false
			for _, raw := range logs {
				entry, ok := raw.(map[string]any)
				if !ok || entry["action"] != "console_login" {
					continue
				}
				rawStr := string(auditResp.Body)
				require.NotContains(t, rawStr, "e2e-wc-session-")
				require.NotContains(t, rawStr, "bcs.example.com")
				labels, _ := entry["labels"].(map[string]any)
				require.Equal(t, env1ID, labels["environment_id"])
				switch entry["result"] {
				case "success":
					meta, _ := entry["metadata"].(map[string]any)
					require.Equal(t, "e2e-wc-req-1", meta["bcs_request_id"])
					hasSuccess = true
				case "denied":
					hasDenied = true
				}
			}
			if hasSuccess && hasDenied {
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	require.True(t, hasSuccess, "审计日志应包含 console_login 成功记录")
	require.True(t, hasDenied, "审计日志应包含 console_login 越权拒绝记录")

	// 5. 回收沙箱实例
	_, err = c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	deleteTask := environmentTask(t, c, ctx, spaceID, env1ID)
	waitTask(t, c, ctx, deleteTask, "success")
}
