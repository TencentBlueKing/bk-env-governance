// Package component provides package functionality.
package component

import (
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	sandboxResetImageV2 = "mirrors.tencent.com/tencentos/tencentos4-gnome:v2"
	sandboxResetImageV3 = "mirrors.tencent.com/tencentos/tencentos4-gnome:v3"
)

func sandboxResetConfig() map[string]any {
	config := sandboxConfig(2)
	config["image_update_policy"] = "reset"
	config["root_disk"] = map[string]any{"size": "30Gi"}
	config["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "10Gi"}}
	return config
}

// pollUntil 轮询 get 直到组件就绪或执行失败（重置根盘每台需多轮推进）。
func pollUntil(t testctx.T, component string, config map[string]any, actx map[string]string) map[string]any {
	t.Helper()
	var result map[string]any
	for i := 0; i < 120; i++ {
		result = execute(t, "get", component, config, actx)
		if result["success"] != true || result["componentReady"] == true {
			return result
		}
	}
	require.Failf(t, "沙箱未收敛", "最后响应: %v", result)
	return nil
}

func hostNames(t testctx.T, result map[string]any) []string {
	t.Helper()
	names := []string{}
	for _, raw := range nested(t, result, "output")["hosts"].([]any) {
		names = append(names, raw.(map[string]any)["name"].(string))
	}
	return names
}

func callIndex(calls []setup.SandboxCall, action, name, ip string) int {
	for i, call := range calls {
		if call.Action == action && (name == "" || call.Name == name) && (ip == "" || call.IP == ip) {
			return i
		}
	}
	return -1
}

func pvcUID(t testctx.T, m *setup.MockSandboxServer, name string) string {
	t.Helper()
	uid, ok := m.PVCUID(name)
	require.True(t, ok, "PVC %s 应存在", name)
	return uid
}

// TestSandboxImageResetRootDisk 验证 image_update_policy: reset：
// 仅改规格原地重启不重建（AC-004）；改镜像逐台重建、根盘 PVC 重建、数据盘保留，旧 IP 资产先注销再按新 IP 交付（AC-002/AC-006/AC-009）；
// 序号 0 重建后交付失败则后续实例保持旧镜像，重新部署跳过已重建实例续跑（AC-007/AC-S01）。
func TestSandboxImageResetRootDisk(t testctx.T) {
	m := mock(t)
	start := len(m.Calls())
	space := fmt.Sprintf("e2e-reset-%d", time.Now().UnixNano())
	component := "cmp-" + space
	config, actx := sandboxResetConfig(), sandboxContext(space, "env-reset")
	success(t, execute(t, "create", component, config, actx))
	created := pollReady(t, component, config, actx)
	oldIPs := assertDelivered(t, created, 2)
	names := hostNames(t, created)
	rootPVC := func(i int) string { return names[i] + "-state" }
	dataPVC := func(i int) string { return names[i] + "-data" }
	oldRoot := []string{pvcUID(t, m, rootPVC(0)), pvcUID(t, m, rootPVC(1))}
	oldData := []string{pvcUID(t, m, dataPVC(0)), pvcUID(t, m, dataPVC(1))}

	// AC-004：reset 下仅修改规格仍原地重启，根盘不变
	mark := len(m.Calls())
	config["spec"] = map[string]any{"cpu": 3, "memory": "6Gi"}
	success(t, execute(t, "update", component, config, actx))
	assertDelivered(t, pollReady(t, component, config, actx), 2)
	require.Equal(t, -1, callIndex(m.Calls()[mark:], "cr.delete", "", ""), "仅规格变化不重建实例")
	require.Equal(t, oldRoot[0], pvcUID(t, m, rootPVC(0)))

	// AC-002 / AC-006 / AC-009：修改镜像逐台重置根盘
	mark = len(m.Calls())
	config["image"] = sandboxResetImageV2
	updated := execute(t, "update", component, config, actx)
	success(t, updated)
	require.Equal(t, false, updated["componentReady"])
	require.Equal(t, "ResettingRootDisk", updated["componentPhase"])
	require.Contains(t, nested(t, nested(t, updated, "output"), "status")["message"], "数据盘保留")
	result := pollUntil(t, component, config, actx)
	newIPs := assertDelivered(t, result, 2)
	calls := m.Calls()[mark:]
	for i := range names {
		require.NotEqual(t, oldIPs[i], newIPs[i], "重建后按新 IP 交付")
		image, root := m.InstanceImage(names[i])
		require.Equal(t, sandboxResetImageV2, image)
		require.Equal(t, sandboxResetImageV2, root, "根盘镜像注解记录新镜像")
		require.NotEqual(t, oldRoot[i], pvcUID(t, m, rootPVC(i)), "根盘 PVC 重建")
		require.Equal(t, oldData[i], pvcUID(t, m, dataPVC(i)), "数据盘 PVC 复用")
		assertRecycleOrder(t, calls, oldIPs[i])
		require.Less(t, callIndex(calls, "pvc.delete", rootPVC(i), ""), callIndex(calls, "cr.create", names[i], ""),
			"先删除根盘 PVC 再同名重建")
		require.NotEqual(t, -1, callIndex(calls, "pvc.reuse", dataPVC(i), ""), "重建实例接管已有数据盘")
		require.Equal(t, -1, callIndex(calls, "pvc.delete", dataPVC(i), ""), "重建过程不删除数据盘")
	}
	require.Less(t, callIndex(calls, "sops.start_task", "", newIPs[0]), callIndex(calls, "cmdb.unbind", "", oldIPs[1]),
		"序号 0 交付后才开始处理序号 1")

	// AC-007：序号 0 重建后交付失败，组件失败且序号 1 保持旧镜像
	mark = len(m.Calls())
	config["image"] = sandboxResetImageV3
	m.SetSOPSFailure(true)
	success(t, execute(t, "update", component, config, actx))
	failed := pollUntil(t, component, config, actx)
	require.Equal(t, false, failed["success"])
	require.Equal(t, "Failed", failed["componentPhase"])
	require.Equal(t, -1, callIndex(m.Calls()[mark:], "cr.delete", names[1], ""), "失败后不再处理序号 1")
	_, root0 := m.InstanceImage(names[0])
	_, root1 := m.InstanceImage(names[1])
	require.Equal(t, sandboxResetImageV3, root0)
	require.Equal(t, sandboxResetImageV2, root1, "失败后后续实例保持旧镜像")
	pvcUID(t, m, dataPVC(0))
	pvcUID(t, m, dataPVC(1))

	// 重新部署续跑：跳过已重建的序号 0，仅重置序号 1
	m.SetSOPSFailure(false)
	retry := len(m.Calls())
	success(t, execute(t, "update", component, config, actx))
	assertDelivered(t, pollUntil(t, component, config, actx), 2)
	retried := m.Calls()[retry:]
	require.Equal(t, -1, callIndex(retried, "cr.create", names[0], ""), "已是新镜像的实例不再重建")
	require.NotEqual(t, -1, callIndex(retried, "cr.create", names[1], ""))
	_, root1 = m.InstanceImage(names[1])
	require.Equal(t, sandboxResetImageV3, root1)
	require.Equal(t, oldData[1], pvcUID(t, m, dataPVC(1)), "多次重置后数据盘仍为原 PVC")

	recycle(t, component, config, actx)
	for i := range names {
		_, exists := m.PVCUID(dataPVC(i))
		require.False(t, exists, "retain_on_delete=false 删除组件时回收数据盘")
	}
	expectedNS := "bkenv-sbx-" + space
	require.Equal(t, 1, countCalls(m.Calls()[start:], "namespace.create"), "仅首次创建空间托管命名空间，重置过程不重建")
	require.NotEqual(t, -1, callIndex(m.Calls()[start:], "namespace.create", expectedNS, ""))
	require.Equal(t, 1, countCalls(m.Calls()[start:], "namespace.delete"), "删除全部实例后回收空间托管命名空间")
	require.NotEqual(t, -1, callIndex(m.Calls()[start:], "namespace.delete", expectedNS, ""))
}
