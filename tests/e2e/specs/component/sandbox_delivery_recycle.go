// Package component provides package functionality.
package component

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const sandboxImage = "mirrors.tencent.com/tencentos/tencentos4-gnome:latest"

func sandboxConfig(replicas int) map[string]any {
	return map[string]any{"provider": "system", "component_type": "sandbox", "instance_type": "managed",
		"replicas": replicas, "runtime": "cube", "spec": map[string]any{"cpu": 2, "memory": "4Gi"},
		"image": sandboxImage, "root_disk": map[string]any{"size": "30Gi"}, "data_disks": []any{}, "volumes": []any{}}
}

func sandboxContext(space, env string) map[string]string {
	return map[string]string{"space_id": space, "environment_id": env, "business_id": "2001234",
		"created_by": "sandbox-e2e-operator"}
}

// execute 通过实际 HTTP 网关进入 plugin-server，再由平台插件调用模拟的外部系统。
func execute(t testctx.T, action, component string, config map[string]any, actx map[string]string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	resp, err := e2e.NewClient().Plugin.Execute(ctx, map[string]any{
		"pluginService": "platform-plugin", "action": action, "componentType": "sandbox", "componentId": component,
		"instanceType": "managed", "provider": "system", "config": config, "context": actx,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.False(t, strings.Contains(string(resp.Body), setup.SandboxE2EPassword), "网关输出不能包含初始密码")
	return resp.JSON
}

func nested(t testctx.T, data map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := data[key].(map[string]any)
	require.True(t, ok, "缺少对象字段 %s: %v", key, data)
	return value
}

func success(t testctx.T, result map[string]any) {
	t.Helper()
	require.Equal(t, true, result["success"], "插件执行失败: %v", result)
}

func pollReady(t testctx.T, component string, config map[string]any, actx map[string]string) map[string]any {
	t.Helper()
	var result map[string]any
	for i := 0; i < 30; i++ {
		result = execute(t, "get", component, config, actx)
		success(t, result)
		if result["componentReady"] == true {
			return result
		}
	}
	require.Failf(t, "沙箱交付未就绪", "最后响应: %v", result)
	return nil
}

func assertDelivered(t testctx.T, result map[string]any, count int) []string {
	t.Helper()
	success(t, result)
	require.Equal(t, true, result["componentReady"])
	require.Equal(t, "Running", result["componentPhase"])
	output := nested(t, result, "output")
	hosts, ok := output["hosts"].([]any)
	require.True(t, ok)
	require.Len(t, hosts, count)
	ips := []string{}
	seen := map[string]bool{}
	for _, raw := range hosts {
		host, ok := raw.(map[string]any)
		require.True(t, ok)
		ip, ok := host["ip"].(string)
		require.True(t, ok)
		asset, err := txcmdb.AssetIDForIP(ip)
		require.NoError(t, err)
		require.False(t, seen[ip], "副本 IP 必须不同")
		seen[ip] = true
		require.Equal(t, asset, host["asset_id"])
		require.Equal(t, true, host["ready"])
		require.Equal(t, "installed", host["agent_status"])
		require.NotEmpty(t, host["task_id"])
		require.NotEmpty(t, host["task_url"])
		for _, hidden := range []string{"cluster_id", "namespace", "node", "password"} {
			_, exists := host[hidden]
			require.False(t, exists)
		}
		ips = append(ips, ip)
	}
	require.Len(t, output["ips"], count)
	return ips
}

func recycle(t testctx.T, component string, config map[string]any, actx map[string]string) {
	t.Helper()
	result := execute(t, "delete", component, config, actx)
	success(t, result)
	if result["componentPhase"] != "Deleted" {
		output := nested(t, result, "output")
		require.Equal(t, "delete", output["sandbox_operation"])
		// 删除动作输出作为下一轮查询配置，避免普通 get 错判回收完成。
		config["output_values"] = output
		for i := 0; i < 20; i++ {
			result = execute(t, "get", component, config, actx)
			success(t, result)
			if result["componentPhase"] == "Deleted" {
				break
			}
		}
	}
	require.Equal(t, "Deleted", result["componentPhase"])
	require.Equal(t, false, nested(t, nested(t, result, "output"), "status")["ready"])
	delete(config, "output_values")
}

func mock(t testctx.T) *setup.MockSandboxServer {
	t.Helper()
	m := setup.CurrentMockSandboxServer()
	require.NotNil(t, m, "本用例要求本地 HTTP 模拟环境，不允许跳过")
	t.Cleanup(func() { m.SetPodReadiness(true); m.SetSOPSFailure(false); m.SetSOPSFailures(0); m.SetPVCExpandDelay(0) })
	return m
}

func countCalls(calls []setup.SandboxCall, action string) int {
	count := 0
	for _, call := range calls {
		if call.Action == action {
			count++
		}
	}
	return count
}

func assertRecycleOrder(t testctx.T, calls []setup.SandboxCall, ip string) {
	t.Helper()
	positions := map[string]int{}
	for i, call := range calls {
		if call.IP == ip {
			if _, seen := positions[call.Action]; !seen {
				positions[call.Action] = i
			}
		}
	}
	previous := -1
	for _, action := range []string{"cmdb.unbind", "cmdb.delete", "bkcc.stale", "bkcc.empty", "cr.delete"} {
		index, exists := positions[action]
		require.True(t, exists, "IP %s 缺少动作 %s", ip, action)
		require.Less(t, previous, index, "必须先内部解绑/删除，再等待 BKCC 清空，最后删除 CR")
		previous = index
	}
}

// TestSandboxDeliveryRecycle 验证批量交付、扩缩容与同空间隔离回收。
func TestSandboxDeliveryRecycle(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	space := fmt.Sprintf("e2e-sandbox-%d", time.Now().UnixNano())
	a, b := "cmp-sbx-a-"+space, "cmp-sbx-b-"+space
	configA, configB := sandboxConfig(2), sandboxConfig(1)
	ctxA, ctxB := sandboxContext(space, "env-a"), sandboxContext(space, "env-b")
	success(t, execute(t, "create", a, configA, ctxA))
	firstIPs := assertDelivered(t, pollReady(t, a, configA, ctxA), 2)
	success(t, execute(t, "create", b, configB, ctxB))
	bIPs := assertDelivered(t, pollReady(t, b, configB, ctxB), 1)
	calls := m.Calls()[start:]
	expectedNS := "bkenv-sbx-" + space
	require.Equal(t, 1, countCalls(calls, "namespace.create"), "同空间首个组件创建托管命名空间，后续组件复用")
	require.NotEqual(t, -1, callIndex(calls, "namespace.create", expectedNS, ""), "应创建空间隔离命名空间 %s", expectedNS)
	require.Equal(t, 3, countCalls(calls, "sops.create_task"))
	for _, call := range calls {
		if call.Action == "cmdb.add" {
			require.EqualValues(t, 307206041, call.Body["businessLevel3Id"])
			require.EqualValues(t, 3, call.Body["maintenanceDepartmentId"])
			require.Equal(t, "PARENT-E2E-ASSET", call.Body["parentServerAssetId"])
			require.Equal(t, "创建docker虚拟机", call.Body["memo"])
			require.Equal(t, "DV2-4-30-0", call.Body["containerModel"])
			require.Equal(t, "Ubuntu", call.Body["osName"])
			require.Equal(t, "6.6", call.Body["osKernelVersion"])
		}
		if strings.HasPrefix(call.Action, "cmdb.") && call.Operator != "" ||
			strings.HasPrefix(call.Action, "bkcc.") || strings.HasPrefix(call.Action, "sops.") {
			require.Equal(t, "sandbox-e2e-operator", call.Operator)
		}
		if call.Action == "sops.create_task" {
			require.Equal(t, "project", call.Scope)
			require.Equal(t, map[string]string{"${ip_list}": call.IP, "${password}": "[REDACTED]",
				"${bk_biz_id}": "2001234", "${biz_cc_id}": "2001234"}, call.Constants)
		}
	}
	configA["replicas"] = 3
	success(t, execute(t, "update", a, configA, ctxA))
	scaledIPs := assertDelivered(t, pollReady(t, a, configA, ctxA), 3)
	require.Equal(t, firstIPs, scaledIPs[:2], "扩容保持已有副本 IP")
	require.Equal(t, 4, countCalls(m.Calls()[start:], "sops.create_task"), "已有副本不得重复建单")
	configA["spec"] = map[string]any{"cpu": 3, "memory": "6Gi"}
	success(t, execute(t, "update", a, configA, ctxA))
	assertDelivered(t, pollReady(t, a, configA, ctxA), 3)
	require.Equal(t, 4, countCalls(m.Calls()[start:], "sops.create_task"), "规格更新续跑已有任务")
	configA["replicas"] = 1
	success(t, execute(t, "update", a, configA, ctxA))
	assertDelivered(t, pollReady(t, a, configA, ctxA), 1)
	for _, ip := range scaledIPs[1:] {
		assertRecycleOrder(t, m.Calls()[start:], ip)
	}
	recycle(t, a, configA, ctxA)
	require.Equal(t, 0, countCalls(m.Calls()[start:], "namespace.delete"), "同空间仍有其他组件时不得回收命名空间")
	assertDelivered(t, execute(t, "get", b, configB, ctxB), 1)
	recycle(t, b, configB, ctxB)
	for _, ip := range append(scaledIPs, bIPs...) {
		assertRecycleOrder(t, m.Calls()[start:], ip)
	}
	require.Equal(t, 1, countCalls(m.Calls()[start:], "namespace.delete"), "同空间全部组件清空后应回收托管命名空间")
	require.NotEqual(t, -1, callIndex(m.Calls()[start:], "namespace.delete", expectedNS, ""))
	i, p, c, n := m.Counts()
	require.Equal(t, []int{0, 0, 0, 0}, []int{i, p, c, n})
}

// TestSandboxPodReadiness 验证 Pod 未调度到母机时不登记资产。
func TestSandboxPodReadiness(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	space := fmt.Sprintf("e2e-pod-%d", time.Now().UnixNano())
	component := "cmp-" + space
	config, actx := sandboxConfig(1), sandboxContext(space, "env-pod")
	m.SetPodReadiness(false)
	created := execute(t, "create", component, config, actx)
	success(t, created)
	require.Equal(t, false, created["componentReady"])
	for i := 0; i < 3; i++ {
		success(t, execute(t, "get", component, config, actx))
	}
	require.Equal(t, 0, countCalls(m.Calls()[start:], "cmdb.add"), "Pod 未调度到母机时不登记资产")
	m.SetPodReadiness(true)
	assertDelivered(t, pollReady(t, component, config, actx), 1)
	recycle(t, component, config, actx)
}

// TestSandboxSOPSTransientFailureAutoRetry 验证 SOPS 偶发失败时在原失败任务上自动重试节点并完成交付。
func TestSandboxSOPSTransientFailureAutoRetry(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	space := fmt.Sprintf("e2e-sops-flaky-%d", time.Now().UnixNano())
	component := "cmp-" + space
	config, actx := sandboxConfig(1), sandboxContext(space, "env-sops-flaky")
	m.SetSOPSFailures(2)
	success(t, execute(t, "create", component, config, actx))
	assertDelivered(t, pollReady(t, component, config, actx), 1)
	require.Equal(t, 1, countCalls(m.Calls()[start:], "sops.create_task"), "偶发失败应在原任务上重试，不新建任务记录")
	require.Equal(t, 2, countCalls(m.Calls()[start:], "sops.operate_node"), "前两次执行失败后在原任务上重试失败节点 2 次")
	require.Equal(t, 1, countCalls(m.Calls()[start:], "cmdb.add"), "自动重试不能重复创建固资")
	recycle(t, component, config, actx)
}

// TestSandboxSOPSFailureRetry 验证 SOPS 自动重试耗尽后保留现场，重新部署仍在原失败任务上重试恢复。
func TestSandboxSOPSFailureRetry(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	space := fmt.Sprintf("e2e-sops-%d", time.Now().UnixNano())
	component := "cmp-" + space
	config, actx := sandboxConfig(1), sandboxContext(space, "env-sops")
	m.SetSOPSFailure(true)
	success(t, execute(t, "create", component, config, actx))
	var failed map[string]any
	for i := 0; i < 40; i++ {
		failed = execute(t, "get", component, config, actx)
		if failed["success"] == false {
			break
		}
	}
	require.Equal(t, false, failed["success"])
	require.Equal(t, "Failed", failed["componentPhase"])
	require.Equal(t, false, failed["componentReady"])
	hosts := nested(t, failed, "output")["hosts"].([]any)
	require.Equal(t, "failed", hosts[0].(map[string]any)["agent_status"])
	failedTaskID := hosts[0].(map[string]any)["task_id"]
	require.NotEmpty(t, failedTaskID)
	i, p, c, n := m.Counts()
	require.Equal(t, []int{1, 1, 1, 1}, []int{i, p, c, n}, "任务失败应保留现场")
	require.Equal(t, 1, countCalls(m.Calls()[start:], "sops.create_task"), "自动重试不得新建标准运维任务记录")
	require.Equal(t, 3, countCalls(m.Calls()[start:], "sops.operate_node"), "在原失败任务上自动重试失败节点 3 次")
	m.SetSOPSFailure(false)
	success(t, execute(t, "create", component, config, actx))
	recovered := pollReady(t, component, config, actx)
	assertDelivered(t, recovered, 1)
	recoveredHosts := nested(t, recovered, "output")["hosts"].([]any)
	require.Equal(t, failedTaskID, recoveredHosts[0].(map[string]any)["task_id"], "失败后重新部署复用原标准运维任务重试")
	require.Equal(t, 1, countCalls(m.Calls()[start:], "cmdb.add"), "重试不能重复创建固资")
	require.Equal(t, 1, countCalls(m.Calls()[start:], "sops.create_task"), "重新部署仍不新建标准运维任务记录")
	require.Equal(t, 4, countCalls(m.Calls()[start:], "sops.operate_node"))
	recycle(t, component, config, actx)
}

// TestSandboxContextRequired 验证缺少业务上下文时在创建 CR 前拒绝。
func TestSandboxContextRequired(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	for _, key := range []string{"business_id"} {
		actx := sandboxContext("e2e-invalid-context", "env-invalid")
		delete(actx, key)
		result := execute(t, "create", "cmp-invalid-"+key, sandboxConfig(1), actx)
		require.Equal(t, false, result["success"])
		require.Equal(t, "VALIDATION_ERROR", result["errorCode"])
	}
	require.Equal(t, 0, countCalls(m.Calls()[start:], "cr.create"))
	raw, err := json.Marshal(m.Calls()[start:])
	require.NoError(t, err)
	require.False(t, strings.Contains(string(raw), setup.SandboxE2EPassword))
}
