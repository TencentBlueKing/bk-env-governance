package component

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	clbPolicyCloudID = "lb-e2epolicy"
	clbPolicyHCMID   = "hcm-lb-e2e-policy"
	// RS 变更每轮提交一个异步任务，子资源续查间隔为 10s，需留出多轮余量
	clbPolicyDeployTimeout = 90 * time.Second
)

// TestCLB_Policies_ImportedLifecycle 验证 CLB 监听器与规则策略：在导入的 CLB 上声明七层与四层规则并发布，
// 修改后端（换机、改权重），最后清空策略回收全部监听器与目标组。
func TestCLB_Policies_ImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	// 本地进程模式由 StartServices 提供 Mock HCM；外部环境才需要重连 Docker 中的 platform-plugin
	mock := setup.CurrentMockHCmServer()
	if mock == nil {
		startMockHCmForDocker(t)
		mock = mockHCmServerInstance
	}
	require.NotNil(t, mock, "mock HCM server must be running")
	mock.SeedCLBInstance(setup.MockCLBInstance{
		ID: clbPolicyHCMID, CloudID: clbPolicyCloudID, Name: "policy-clb", Region: "ap-guangzhou", Status: "running",
	})
	targetGroupsBefore := mock.CLBTargetGroupCount()
	// 添加 RS 时插件按实例 ID 反查内网 IP
	for i, id := range []string{"ins-aaa", "ins-bbb", "ins-ccc", "ins-legacy01"} {
		mock.SeedCVMInstance(setup.MockCVMInstance{
			ID: "hcm-" + id, CloudID: id, Region: "ap-guangzhou", Status: "RUNNING", PrivateIPv4: fmt.Sprintf("10.0.0.%d", i+1),
		})
	}

	templateID := clbPolicyTemplateID(t, c, ctx)
	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)

	listeners := []interface{}{
		map[string]interface{}{"protocol": "HTTP", "port": 80},
		map[string]interface{}{"protocol": "TCP", "port": 9000},
	}
	policies := func(httpBackends interface{}) map[string]interface{} {
		return map[string]interface{}{
			"listeners": listeners,
			"rules": []interface{}{
				map[string]interface{}{
					"listener": "HTTP-80", "domain": "order.example.com", "path": "/api",
					"backends": httpBackends, "backend_port": 8080,
				},
				map[string]interface{}{
					"listener": "TCP-9000",
					"backends": []interface{}{map[string]interface{}{"cloud_inst_id": "ins-legacy01", "port": 9000}},
				},
			},
		}
	}

	// 导入实例只能经画布创建，画布不携带策略，创建后再写入策略
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		importedCanvasSpec(templateID, "e2eClbPolicy", "clbpolicy", map[string]interface{}{
			"bk_biz_id": importedBkBizID, "load_balancer_id": clbPolicyCloudID,
		}),
	)
	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, "e2eClbPolicy")
	require.NotEmpty(t, componentID)

	t.Run("CreateListenersAndRules", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
			"policies": policies("ins-aaa,ins-bbb"),
		})
		require.NoError(t, err)
		clbPolicyDeploy(t, c, ctx, spaceID, envID)

		lis := mock.CLBListeners(clbPolicyHCMID)
		require.Len(t, lis, 2)
		httpLis, tcpLis := clbPolicyListener(t, lis, "HTTP"), clbPolicyListener(t, lis, "TCP")
		assert.Equal(t, "bkenv-"+componentID+"-HTTP-80", httpLis.Name, "平台创建的监听器以归属组件命名，用于识别与防误接管")
		require.Len(t, httpLis.Rules, 1)
		assert.Equal(t, "order.example.com", httpLis.Rules[0].Domain)
		assert.Equal(t, "/api", httpLis.Rules[0].URL)
		assert.Equal(t, []string{"ins-aaa:8080:10", "ins-bbb:8080:10"},
			clbPolicyTargets(mock, httpLis.Rules[0].TargetGroupID))
		assert.Equal(t, []string{"ins-legacy01:9000:10"}, clbPolicyTargets(mock, tcpLis.TargetGroupID))

		policiesOut := dbmGetMap(t, dbmExtractOutputValues(t, c, componentID), "policies")
		for _, key := range []string{"listener/HTTP-80", "listener/TCP-9000", "HTTP-80/order.example.com/api", "TCP-9000/"} {
			state, ok := dbmGetMapOptional(policiesOut, key)
			require.True(t, ok, "policy state %s should exist", key)
			assert.Equal(t, "effective", dbmGetStringOptional(state, "status"), key)
		}
		assert.Equal(t, 80, clbListenerPortOutput(t, policiesOut, "HTTP-80"))
	})

	t.Run("ReplaceBackendAndChangeWeight", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
			"policies": policies([]interface{}{
				map[string]interface{}{"cloud_inst_id": "ins-bbb", "weight": 30},
				map[string]interface{}{"cloud_inst_id": "ins-ccc"},
			}),
		})
		require.NoError(t, err)
		clbPolicyDeploy(t, c, ctx, spaceID, envID)

		httpLis := clbPolicyListener(t, mock.CLBListeners(clbPolicyHCMID), "HTTP")
		assert.Equal(t, []string{"ins-bbb:8080:30", "ins-ccc:8080:10"},
			clbPolicyTargets(mock, httpLis.Rules[0].TargetGroupID))
	})

	t.Run("ClearPolicies", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
			"policies": map[string]interface{}{},
		})
		require.NoError(t, err)
		clbPolicyDeploy(t, c, ctx, spaceID, envID)

		assert.Empty(t, mock.CLBListeners(clbPolicyHCMID), "clearing policies should delete all listeners")
		assert.Equal(t, targetGroupsBefore, mock.CLBTargetGroupCount(),
			"target groups of deleted listeners should be cleaned up")
		if policiesOut, ok := dbmGetMapOptional(dbmExtractOutputValues(t, c, componentID), "policies"); ok {
			assert.Empty(t, policiesOut)
		}
	})
}

// clbPolicyTemplateID 返回由 platform-plugin 注册、声明了策略契约的 CLB 模板。
func clbPolicyTemplateID(t testctx.T, c *client.Client, ctx context.Context) string {
	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	require.NoError(t, err)
	for _, raw := range cvmGetSlice(resp.JSON, "templates") {
		tpl, _ := raw.(map[string]interface{})
		if cvmGetStringOptional(tpl, "name") != "clb" {
			continue
		}
		id := cvmGetStringOptional(tpl, "templateId")
		detail, err := c.Component.GetTemplate(ctx, id)
		require.NoError(t, err)
		if len(dbmGetSliceOptional(dbmGetMap(t, detail.JSON, "template"), "policyContracts")) > 0 {
			return id
		}
	}
	t.Fatal("CLB template with policyContracts must be registered by platform-plugin")
	return ""
}

func clbPolicyDeploy(t testctx.T, c *client.Client, ctx context.Context, spaceID, envID string) {
	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	taskID := dbmExtractTaskIDFromDeploy(t, c, resp.JSON, spaceID, envID)
	require.NotEmpty(t, taskID)
	dbmWaitForTaskSuccess(t, c, taskID, clbPolicyDeployTimeout)
}

func clbPolicyListener(t testctx.T, listeners []setup.MockCLBListener, protocol string) setup.MockCLBListener {
	for _, l := range listeners {
		if l.Protocol == protocol {
			return l
		}
	}
	t.Fatalf("listener with protocol %s not found", protocol)
	return setup.MockCLBListener{}
}

// clbPolicyTargets 以排序后的 "实例:端口:权重" 形式返回目标组后端，便于断言；ENI 后端以 IP 代替实例 ID。
func clbPolicyTargets(mock *setup.MockHCmServer, targetGroupID string) []string {
	out := []string{}
	for _, t := range mock.CLBTargets(targetGroupID) {
		identity := t.CloudInstID
		if t.InstType == "ENI" {
			identity = "ENI/" + t.IP
		}
		out = append(out, fmt.Sprintf("%s:%d:%d", identity, t.Port, t.Weight))
	}
	sort.Strings(out)
	return out
}

// clbListenerPortOutput 返回组件输出中监听器策略的 port 输出（policies["listener/<key>"].outputs.port）。
func clbListenerPortOutput(t testctx.T, policiesOut map[string]interface{}, key string) int {
	t.Helper()
	state, ok := dbmGetMapOptional(policiesOut, "listener/"+key)
	require.True(t, ok, "listener policy %s should exist", key)
	outputs, ok := dbmGetMapOptional(state, "outputs")
	require.True(t, ok, "listener policy %s should output port", key)
	port, ok := outputs["port"].(float64)
	require.True(t, ok, "listener policy %s port should be a number, got %v", key, outputs["port"])
	return int(port)
}
