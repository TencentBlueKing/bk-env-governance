package sandbox

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stypes "k8s.io/apimachinery/pkg/types"
	clienttesting "k8s.io/client-go/testing"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func (e *testEnv) createBoundPVC(t *testing.T, name, size string) {
	t.Helper()
	qty := mustQuantity(size)
	_, err := e.core.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.Background(), &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace},
		Spec: corev1.PersistentVolumeClaimSpec{Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceStorage: qty},
		}},
		Status: corev1.PersistentVolumeClaimStatus{
			Phase:    corev1.ClaimBound,
			Capacity: corev1.ResourceList{corev1.ResourceStorage: qty},
		},
	}, metav1.CreateOptions{})
	require.NoError(t, err)
}

func (e *testEnv) setPod(t *testing.T, name, uid, ip string, ready bool, terminating bool) {
	t.Helper()
	condStatus := corev1.ConditionTrue
	if !ready {
		condStatus = corev1.ConditionFalse
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace, UID: k8stypes.UID(uid)},
		Status: corev1.PodStatus{
			Phase:      corev1.PodRunning,
			PodIP:      ip,
			HostIP:     "198.51.100.24",
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: condStatus}},
		},
	}
	if terminating {
		ts := metav1.NewTime(e.now)
		pod.DeletionTimestamp = &ts
	}
	if _, err := e.core.CoreV1().Pods(testNamespace).Get(context.Background(), name, metav1.GetOptions{}); err == nil {
		_, err = e.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)
		return
	}
	_, err := e.core.CoreV1().Pods(testNamespace).Create(context.Background(), pod, metav1.CreateOptions{})
	require.NoError(t, err)
}

func (e *testEnv) createIPClaim(t *testing.T, name, ip, policy string) {
	t.Helper()
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "networking.tke.cloud.tencent.com/v1",
		"kind":       "VpcIPClaim",
		"metadata":   map[string]any{"name": name, "namespace": testNamespace},
		"spec": map[string]any{
			"vpcIP":                  ip,
			"vpcIPClaimDeletePolicy": policy,
		},
		"status": map[string]any{"phase": "Bound"},
	}}
	_, err := e.dyn.Resource(vpcIPClaimGVR).Namespace(testNamespace).Create(context.Background(), claim, metav1.CreateOptions{})
	require.NoError(t, err)
}

func (e *testEnv) ipClaimPolicy(t *testing.T, name string) (string, bool) {
	t.Helper()
	claim, err := e.dyn.Resource(vpcIPClaimGVR).Namespace(testNamespace).Get(context.Background(), name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return "", false
	}
	require.NoError(t, err)
	policy, _, _ := unstructured.NestedString(claim.Object, "spec", "vpcIPClaimDeletePolicy")
	return policy, true
}

// TestDiskExpand_WaitsForPVCCapacityBeforeRestarting 验证磁盘扩容异步时序：
// 先并行发起底层 PVC 扩容；在 Resizing / FileSystemResizePending 期间不更新 CR 与 restartedAt；
// PVC 实际容量到位后才更新 CR 并记录旧 Pod UID 触发重启；旧 Pod Terminating 期间不误判就绪，
// 直到新 Pod 替换旧 Pod 且 Ready 后才恢复 Running（不重复走 CMDB/SOPS）。
func TestDiskExpand_WaitsForPVCCapacityBeforeRestarting(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	config["volumes"] = []any{}

	_, err := env.plugin.Create(ctx, config)
	require.NoError(t, err)
	env.createBoundPVC(t, statePVCName(testInstance0), "220Gi")
	env.createBoundPVC(t, dataPVCName(testInstance0, "data"), "550Gi")
	env.markReady(t, testInstance0, "198.51.100.10", env.now)
	env.setPod(t, testInstance0, "pod-uid-old", "198.51.100.10", true, false)
	env.finishDelivery(t, config)
	initialSops := env.external.created
	env.external.events = nil

	// 发起系统盘（200Gi→300Gi）和数据盘（500Gi→600Gi）扩容
	update := env.enrich(baseConfig())
	update["replicas"] = float64(1)
	update["volumes"] = []any{}
	update["root_disk"] = map[string]any{"size": "300Gi"}
	update["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "600Gi"}}

	resp := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.True(t, resp.Success)
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseExpandingDisks, resp.ComponentPhase)
	require.Contains(t, outputMessage(resp.Output), "PVC 扩容")

	// 两块 PVC 请求均已同步调大，但 CR 尚未改动且未触发重启
	rootPVC, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, statePVCName(testInstance0), metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "330Gi", rootPVC.Spec.Resources.Requests.Storage().String())
	dataPVC, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, dataPVCName(testInstance0, "data"), metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "660Gi", dataPVC.Spec.Resources.Requests.Storage().String())

	obj := env.instance(t, testInstance0)
	require.Empty(t, obj.GetAnnotations()[annotationRestartedAt], "PVC 未扩容完成前不得触发重启")
	disks, _, _ := unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	require.Equal(t, "200Gi", disks[0].(map[string]any)["size"])
	require.Equal(t, "500Gi", disks[1].(map[string]any)["size"])

	// 模拟根盘先进入 FileSystemResizePending、数据盘已到位：仍必须等待全部到位
	rootPVC.Status.Conditions = []corev1.PersistentVolumeClaimCondition{
		{Type: corev1.PersistentVolumeClaimFileSystemResizePending, Status: corev1.ConditionTrue},
	}
	_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Update(ctx, rootPVC, metav1.UpdateOptions{})
	require.NoError(t, err)
	dataPVC.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: mustQuantity("660Gi")}
	_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Update(ctx, dataPVC, metav1.UpdateOptions{})
	require.NoError(t, err)

	resp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseExpandingDisks, resp.ComponentPhase)
	require.Empty(t, env.instance(t, testInstance0).GetAnnotations()[annotationRestartedAt])

	// 根盘 PVC 完成 NodeExpandVolume：Capacity 更新且条件清空
	rootPVC.Status.Conditions = nil
	rootPVC.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: mustQuantity("330Gi")}
	_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Update(ctx, rootPVC, metav1.UpdateOptions{})
	require.NoError(t, err)

	// 下一轮 Get 提交 CR 变更与 restartedAt，进入 Restarting 等待新 Pod
	resp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseRestarting, resp.ComponentPhase)
	obj = env.instance(t, testInstance0)
	require.NotEmpty(t, obj.GetAnnotations()[annotationRestartedAt])
	disks, _, _ = unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	require.Equal(t, "300Gi", disks[0].(map[string]any)["size"])
	require.Equal(t, "600Gi", disks[1].(map[string]any)["size"])
	require.Equal(t, "pod-uid-old", env.delivery(t, testInstance0).RestartFromPodUID)

	// 旧 Pod 处于 Terminating（UID 未变）但 CR 仍残留 Ready=True：不得误判就绪
	env.setPod(t, testInstance0, "pod-uid-old", "198.51.100.10", true, true)
	resp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseRestarting, resp.ComponentPhase)

	// 新 Pod 创建但尚未 Ready：继续等待
	env.setPod(t, testInstance0, "pod-uid-new", "198.51.100.10", false, false)
	resp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseRestarting, resp.ComponentPhase)

	// 新 Pod Ready 且 IP 保持不变：重启收敛完成，不重复触达 CMDB/SOPS
	env.setPod(t, testInstance0, "pod-uid-new", "198.51.100.10", true, false)
	resp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.True(t, resp.ComponentReady)
	require.Equal(t, phaseRunning, resp.ComponentPhase)
	require.Empty(t, env.delivery(t, testInstance0).RestartFromPodUID)
	require.Empty(t, env.external.events, "原地重启保 IP 不应重新操作 CMDB")
	require.Equal(t, initialSops, env.external.created, "原地重启不应重复建标准运维任务")
}

// TestDiskExpand_TimeoutAndRedeployResume 验证 PVC 扩容超时报错，重新部署后可续跑完成。
func TestDiskExpand_TimeoutAndRedeployResume(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	config["volumes"] = []any{}

	_, err := env.plugin.Create(ctx, config)
	require.NoError(t, err)
	env.createBoundPVC(t, statePVCName(testInstance0), "220Gi")
	env.createBoundPVC(t, dataPVCName(testInstance0, "data"), "550Gi")
	env.markReady(t, testInstance0, "198.51.100.10", env.now)
	env.finishDelivery(t, config)

	update := env.enrich(baseConfig())
	update["replicas"] = float64(1)
	update["volumes"] = []any{}
	update["root_disk"] = map[string]any{"size": "300Gi"}
	resp := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.Equal(t, phaseExpandingDisks, resp.ComponentPhase)

	env.now = env.now.Add(pluginconfig.SandboxDeliveryTimeout + time.Minute)
	failed := asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, failed.Success)
	require.Equal(t, phaseFailed, failed.ComponentPhase)
	require.Contains(t, outputMessage(failed.Output), "PVC 扩容超时")

	// 重新部署刷新计时，PVC 到位后收敛完成
	rootPVC, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, statePVCName(testInstance0), metav1.GetOptions{})
	require.NoError(t, err)
	rootPVC.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: mustQuantity("330Gi")}
	_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Update(ctx, rootPVC, metav1.UpdateOptions{})
	require.NoError(t, err)

	resumed := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.True(t, resumed.Success)
	require.True(t, resumed.ComponentReady)
	require.Equal(t, phaseRunning, resumed.ComponentPhase)
}

// TestRestart_TimeoutAndRedeployResume 验证原地重启超时报错，重新部署且新 Pod 就绪后可恢复。
func TestRestart_TimeoutAndRedeployResume(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	config["volumes"] = []any{}

	_, err := env.plugin.Create(ctx, config)
	require.NoError(t, err)
	env.markReady(t, testInstance0, "198.51.100.10", env.now)
	env.setPod(t, testInstance0, "pod-uid-1", "198.51.100.10", true, false)
	env.finishDelivery(t, config)

	update := env.enrich(baseConfig())
	update["replicas"] = float64(1)
	update["volumes"] = []any{}
	update["spec"] = map[string]any{"cpu": float64(4), "memory": "8Gi"}
	resp := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseRestarting, resp.ComponentPhase)

	env.now = env.now.Add(pluginconfig.SandboxDeliveryTimeout + time.Minute)
	failed := asResponse(t, must(t)(env.plugin.Get(ctx, update)))
	require.False(t, failed.Success)
	require.Contains(t, outputMessage(failed.Output), "原地重启超时")

	env.setPod(t, testInstance0, "pod-uid-2", "198.51.100.10", true, false)
	resumed := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.True(t, resumed.Success)
	require.True(t, resumed.ComponentReady)
}

// TestDiskChanges_Boundaries 验证磁盘增删改边界：
// 允许创建时不挂数据盘、允许运行中新增数据盘；禁止运行中移除已有数据盘、改挂载路径或缩小磁盘；
// 扩容等待期间改回原盘大小会清理 ExpandingDisks 标记且不触发重启。
func TestDiskChanges_Boundaries(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	// 创建时不挂数据盘
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	config["data_disks"] = []any{}
	config["volumes"] = []any{}
	_, err := env.plugin.Create(ctx, config)
	require.NoError(t, err)
	obj := env.instance(t, testInstance0)
	disks, _, _ := unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	require.Len(t, disks, 1)

	// 运行中新增数据盘：允许，且追加 volumeClaimTemplates
	withDisk := env.enrich(baseConfig())
	withDisk["replicas"] = float64(1)
	withDisk["volumes"] = []any{}
	withDisk["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "100Gi"}}
	_, err = env.plugin.Update(ctx, withDisk)
	require.NoError(t, err)
	obj = env.instance(t, testInstance0)
	disks, _, _ = unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	require.Len(t, disks, 2)
	claims, _, _ := unstructured.NestedSlice(obj.Object, "spec", "volumeClaimTemplates")
	require.Len(t, claims, 2)

	// 运行中移除已有数据盘：禁止
	removeDisk := env.enrich(baseConfig())
	removeDisk["replicas"] = float64(1)
	removeDisk["volumes"] = []any{}
	removeDisk["data_disks"] = []any{}
	_, err = env.plugin.Update(ctx, removeDisk)
	require.Error(t, err)
	require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	require.Contains(t, err.Error(), "data_disks")
	require.Contains(t, err.Error(), "暂不支持移除已有数据盘")

	// 运行中修改已有数据盘挂载路径：禁止
	changeMount := env.enrich(baseConfig())
	changeMount["replicas"] = float64(1)
	changeMount["volumes"] = []any{}
	changeMount["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data2", "size": "100Gi"}}
	_, err = env.plugin.Update(ctx, changeMount)
	require.Error(t, err)
	require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	require.Contains(t, err.Error(), "data_disks.mount_path")

	// 运行中缩小数据盘：禁止
	shrinkData := env.enrich(baseConfig())
	shrinkData["replicas"] = float64(1)
	shrinkData["volumes"] = []any{}
	shrinkData["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "50Gi"}}
	_, err = env.plugin.Update(ctx, shrinkData)
	require.Error(t, err)
	require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	require.Contains(t, err.Error(), "data_disks.size")

	// 扩容等待期间改回原盘大小：清除 ExpandingDisks 标记
	env.createBoundPVC(t, statePVCName(testInstance0), "220Gi")
	expanding := env.enrich(baseConfig())
	expanding["replicas"] = float64(1)
	expanding["volumes"] = []any{}
	expanding["root_disk"] = map[string]any{"size": "300Gi"}
	expanding["data_disks"] = []any{map[string]any{"name": "data", "mount_path": "/data", "size": "100Gi"}}
	resp := asResponse(t, must(t)(env.plugin.Update(ctx, expanding)))
	require.Equal(t, phaseExpandingDisks, resp.ComponentPhase)
	require.True(t, env.delivery(t, testInstance0).ExpandingDisks)

	_, err = env.plugin.Update(ctx, withDisk)
	require.NoError(t, err)
	require.False(t, env.delivery(t, testInstance0).ExpandingDisks)
}

// TestIPClaim_LegacyMigrationAndRecycleCleanup 验证静态 IP 策略：
// 存量实例缺注解时自动补写 Never 并同步 VpcIPClaim；删除/缩容时先切回 Immediate 并清理 VpcIPClaim；
// VpcIPClaim 无权限时降级不阻断。
func TestIPClaim_LegacyMigrationAndRecycleCleanup(t *testing.T) {
	ctx := context.Background()

	t.Run("存量无变更静默补写Never且回收时清理VpcIPClaim", func(t *testing.T) {
		env := newTestEnv(t, nil)
		config := env.enrich(baseConfig())
		config["replicas"] = float64(1)
		config["volumes"] = []any{}
		_, err := env.plugin.Create(ctx, config)
		require.NoError(t, err)
		env.markReady(t, testInstance0, "198.51.100.10", env.now)
		env.finishDelivery(t, config)

		// 模拟存量实例：去掉 CR 注解并将 VpcIPClaim 设为 Immediate
		obj := env.instance(t, testInstance0)
		ann := obj.GetAnnotations()
		delete(ann, annotationIPClaimDeletePolicy)
		obj.SetAnnotations(ann)
		_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(ctx, obj, metav1.UpdateOptions{})
		require.NoError(t, err)
		env.createIPClaim(t, testInstance0, "198.51.100.10", ipClaimPolicyImmediate)

		// 无规格变更的 Update：静默补齐 Never，不触发重启
		resp := asResponse(t, must(t)(env.plugin.Update(ctx, config)))
		require.True(t, resp.ComponentReady)
		after := env.instance(t, testInstance0)
		require.Equal(t, pluginconfig.SandboxIPClaimDeletePolicy, after.GetAnnotations()[annotationIPClaimDeletePolicy])
		require.Empty(t, after.GetAnnotations()[annotationRestartedAt], "仅补静态 IP 注解不应触发重启")
		policy, exists := env.ipClaimPolicy(t, testInstance0)
		require.True(t, exists)
		require.Equal(t, "Never", policy)

		// 删除组件：同步清理 VpcIPClaim
		delResp := asResponse(t, must(t)(env.plugin.Delete(ctx, config)))
		config["sandbox_operation"] = modeDelete
		for i := 0; i < 6 && delResp.ComponentPhase != phaseDeleted; i++ {
			delResp = asResponse(t, must(t)(env.plugin.Get(ctx, config)))
		}
		require.Equal(t, phaseDeleted, delResp.ComponentPhase)
		_, exists = env.ipClaimPolicy(t, testInstance0)
		require.False(t, exists, "实例删除后不应残留 VpcIPClaim")
	})

	t.Run("VpcIPClaim返回Forbidden时降级不阻断", func(t *testing.T) {
		env := newTestEnv(t, nil)
		env.dyn.PrependReactor("*", "vpcipclaims", func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Group: vpcIPClaimGVR.Group, Resource: "vpcipclaims"}, testInstance0, nil)
		})
		config := env.enrich(baseConfig())
		config["replicas"] = float64(1)
		config["volumes"] = []any{}
		_, err := env.plugin.Create(ctx, config)
		require.NoError(t, err)
		env.markReady(t, testInstance0, "198.51.100.10", env.now)
		env.finishDelivery(t, config)

		update := env.enrich(baseConfig())
		update["replicas"] = float64(1)
		update["volumes"] = []any{}
		update["spec"] = map[string]any{"cpu": float64(4), "memory": "8Gi"}
		_, err = env.plugin.Update(ctx, update)
		require.NoError(t, err)

		delResp := asResponse(t, must(t)(env.plugin.Delete(ctx, update)))
		update["sandbox_operation"] = modeDelete
		for i := 0; i < 6 && delResp.ComponentPhase != phaseDeleted; i++ {
			delResp = asResponse(t, must(t)(env.plugin.Get(ctx, update)))
		}
		require.Equal(t, phaseDeleted, delResp.ComponentPhase)
	})
}

// TestIPClaim_ResetRootDiskDeletesOldClaim 验证 reset 重建根盘时清理旧 VpcIPClaim，避免复用已注销资产的旧 IP。
func TestIPClaim_ResetRootDiskDeletesOldClaim(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	env.createIPClaim(t, testInstance0, "198.51.100.10", pluginconfig.SandboxIPClaimDeletePolicy)
	env.createIPClaim(t, testInstance1, "198.51.100.11", pluginconfig.SandboxIPClaimDeletePolicy)

	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	_, err := env.plugin.Update(ctx, config)
	require.NoError(t, err)

	ips := map[string]string{testInstance0: "198.51.100.12", testInstance1: "198.51.100.13"}
	final := env.driveReset(t, config, ips, nil)
	require.True(t, final.ComponentReady)

	_, exists0 := env.ipClaimPolicy(t, testInstance0)
	_, exists1 := env.ipClaimPolicy(t, testInstance1)
	require.False(t, exists0, "reset 重建时旧 VpcIPClaim 应已清理")
	require.False(t, exists1, "reset 重建时旧 VpcIPClaim 应已清理")
	// 重建后的新 CR 依然默认携带 Never 注解
	require.Equal(t, pluginconfig.SandboxIPClaimDeletePolicy,
		env.instance(t, testInstance0).GetAnnotations()[annotationIPClaimDeletePolicy])
}
