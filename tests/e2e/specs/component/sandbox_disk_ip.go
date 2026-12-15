// Package component provides package functionality.
package component

import (
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestSandboxDiskExpandAndIPRetain 验证 PVM 沙箱磁盘扩容、数据盘边界与原地重启静态 IP 保留：
//  1. 创建时不挂数据盘，默认写入 Never 静态 IP 策略；
//  2. 运行中新增数据盘自动建 PVC、原地重启保留原 IP 且不重复建 CMDB/SOPS；
//  3. 运行中移除已有数据盘、修改挂载路径或缩小磁盘均被拒绝；
//  4. 扩容系统盘与数据盘时等待底层 PVC 扩容到位再触发重启，重启后 IP 不变；
//  5. 删除组件时同步清理 VpcIPClaim 与 PVC，无残留泄漏。
func TestSandboxDiskExpandAndIPRetain(t testctx.T) {
	m := mock(t)
	space := fmt.Sprintf("e2e-disk-%d", time.Now().UnixNano())
	component := "cmp-" + space
	config, actx := sandboxConfig(1), sandboxContext(space, "env-disk")

	// 1. 创建仅含系统盘的实例
	success(t, execute(t, "create", component, config, actx))
	created := pollReady(t, component, config, actx)
	ips := assertDelivered(t, created, 1)
	name := hostNames(t, created)[0]
	policy, ok := m.IPClaimPolicy(name)
	require.True(t, ok, "创建实例应生成 VpcIPClaim")
	require.Equal(t, "Never", policy, "新建沙箱应默认开启静态 IP 保留策略")

	// 2. 运行中新增数据盘：自动创建数据盘 PVC，原地重启后 IP 保持不变
	mark := len(m.Calls())
	config["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "20Gi"}}
	success(t, execute(t, "update", component, config, actx))
	afterAdd := pollReady(t, component, config, actx)
	require.Equal(t, ips, assertDelivered(t, afterAdd, 1), "新增数据盘原地重启后 IP 应保持不变")
	reqSize, capSize, exists := m.PVCSize(name + "-data")
	require.True(t, exists, "新增数据盘后应自动创建 PVC")
	require.Equal(t, "22Gi", reqSize)
	require.Equal(t, "22Gi", capSize)
	require.Equal(t, 0, countCalls(m.Calls()[mark:], "cmdb.add"), "原地重启不应重复登记 CMDB")
	require.Equal(t, 0, countCalls(m.Calls()[mark:], "sops.create_task"), "原地重启不应重复创建 SOPS 任务")

	// 3. 运行中变更边界：禁止删除已有数据盘、改挂载路径、缩小磁盘
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
		expect string
	}{
		{
			name:   "移除已有数据盘",
			mutate: func(c map[string]any) { c["data_disks"] = []any{} },
			expect: "data_disks",
		},
		{
			name: "修改已有数据盘挂载路径",
			mutate: func(c map[string]any) {
				c["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data2", "size": "20Gi"}}
			},
			expect: "data_disks.mount_path",
		},
		{
			name:   "缩小系统盘",
			mutate: func(c map[string]any) { c["root_disk"] = map[string]any{"size": "10Gi"} },
			expect: "root_disk.size",
		},
		{
			name: "缩小数据盘",
			mutate: func(c map[string]any) {
				c["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "10Gi"}}
			},
			expect: "data_disks.size",
		},
	} {
		bad := sandboxConfig(1)
		bad["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "20Gi"}}
		tc.mutate(bad)
		res := execute(t, "update", component, bad, actx)
		require.Equal(t, false, res["success"], "%s 应被拒绝", tc.name)
		require.Equal(t, "VALIDATION_ERROR", res["errorCode"])
		require.Contains(t, res["errorMessage"], tc.expect)
	}

	// 4. 异步扩容系统盘与数据盘：等待 PVC 扩容到位再重启，重启后 IP 不变
	m.SetPVCExpandDelay(2)
	mark = len(m.Calls())
	config["root_disk"] = map[string]any{"size": "60Gi"}
	config["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "40Gi"}}
	expanding := execute(t, "update", component, config, actx)
	success(t, expanding)
	require.Equal(t, false, expanding["componentReady"])
	require.Equal(t, "ExpandingDisks", expanding["componentPhase"])
	require.Equal(t, 0, countCalls(m.Calls()[mark:], "pod.recreate"), "PVC 扩容未到位前不得触发重启")

	expanded := pollReady(t, component, config, actx)
	require.Equal(t, ips, assertDelivered(t, expanded, 1), "扩容重启后 IP 应保持不变")
	require.Equal(t, 1, countCalls(m.Calls()[mark:], "pod.recreate"), "PVC 扩容到位后触发一次原地重启")
	rootReq, rootCap, ok := m.PVCSize(name + "-state")
	require.True(t, ok)
	require.Equal(t, "66Gi", rootReq)
	require.Equal(t, "66Gi", rootCap)
	dataReq, dataCap, ok := m.PVCSize(name + "-data")
	require.True(t, ok)
	require.Equal(t, "44Gi", dataReq)
	require.Equal(t, "44Gi", dataCap)
	require.Equal(t, 0, countCalls(m.Calls()[mark:], "cmdb.add"))
	require.Equal(t, 0, countCalls(m.Calls()[mark:], "sops.create_task"))

	// 5. 回收删除：清理 VpcIPClaim 与 PVC，无 IP 泄漏
	recycle(t, component, config, actx)
	_, claimExists := m.IPClaimPolicy(name)
	require.False(t, claimExists, "删除组件后 VpcIPClaim 应清理干净")
	_, _, rootExists := m.PVCSize(name + "-state")
	_, _, dataExists := m.PVCSize(name + "-data")
	require.False(t, rootExists)
	require.False(t, dataExists)
}
