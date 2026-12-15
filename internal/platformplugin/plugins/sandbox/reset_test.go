package sandbox

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stypes "k8s.io/apimachinery/pkg/types"
	clienttesting "k8s.io/client-go/testing"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
)

const (
	resetOldImage = "mirrors.tencent.com/tencentos/tencentos4-gnome:latest"
	resetNewImage = "mirrors.tencent.com/avatar/kingswar:1.0.20261109.2"
)

// emulateController 在 fake 客户端上模拟 sandbox-controller 与 apiserver 的关键行为：
// 创建 CR 时按 volumeClaimTemplates 创建（或接管已有）PVC；删除时按 retention.pvc 回收或摘除 ownerReference；
// 带其他 finalizer 的 CR 删除后保持 Terminating，移除最后一个 finalizer 时真正删除。
func (e *testEnv) emulateController(t *testing.T) {
	t.Helper()
	seq := 0
	tracker := e.dyn.Tracker()
	e.dyn.PrependReactor("create", "sandboxinstances", func(action clienttesting.Action) (bool, runtime.Object, error) {
		obj := action.(clienttesting.CreateAction).GetObject().(*unstructured.Unstructured)
		seq++
		obj.SetUID(k8stypes.UID(fmt.Sprintf("cr-uid-%d", seq)))
		for _, name := range claimNames(obj) {
			if _, err := e.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.Background(), name,
				metav1.GetOptions{}); err == nil {
				continue
			}
			seq++
			_, err := e.core.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.Background(),
				&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
					Name: name, Namespace: testNamespace, UID: k8stypes.UID(fmt.Sprintf("pvc-uid-%d", seq)),
					OwnerReferences: []metav1.OwnerReference{{Kind: sandboxKind, Name: obj.GetName(), UID: obj.GetUID()}},
				}}, metav1.CreateOptions{})
			require.NoError(t, err)
		}
		return false, nil, nil
	})
	e.dyn.PrependReactor("delete", "sandboxinstances", func(action clienttesting.Action) (bool, runtime.Object, error) {
		del := action.(clienttesting.DeleteAction)
		raw, err := tracker.Get(sandboxGVR, del.GetNamespace(), del.GetName())
		if err != nil {
			return true, nil, err
		}
		obj := raw.(*unstructured.Unstructured).DeepCopy()
		e.controllerCleanup(t, obj)
		if len(obj.GetFinalizers()) == 0 {
			return false, nil, nil
		}
		if obj.GetDeletionTimestamp() == nil {
			ts := metav1.NewTime(e.now)
			obj.SetDeletionTimestamp(&ts)
		}
		return true, nil, tracker.Update(sandboxGVR, obj, del.GetNamespace())
	})
	e.dyn.PrependReactor("update", "sandboxinstances", func(action clienttesting.Action) (bool, runtime.Object, error) {
		obj := action.(clienttesting.UpdateAction).GetObject().(*unstructured.Unstructured)
		if obj.GetDeletionTimestamp() != nil && len(obj.GetFinalizers()) == 0 {
			return true, obj, tracker.Delete(sandboxGVR, obj.GetNamespace(), obj.GetName())
		}
		return false, nil, nil
	})
}

// controllerCleanup Retain 摘除 PVC 的 ownerReference，Delete 删除 PVC。
func (e *testEnv) controllerCleanup(t *testing.T, obj *unstructured.Unstructured) {
	t.Helper()
	retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc")
	pvcs := e.core.CoreV1().PersistentVolumeClaims(testNamespace)
	for _, name := range claimNames(obj) {
		pvc, err := pvcs.Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			continue
		}
		if retention == "Retain" {
			pvc.OwnerReferences = nil
			_, err = pvcs.Update(context.Background(), pvc, metav1.UpdateOptions{})
		} else {
			err = pvcs.Delete(context.Background(), name, metav1.DeleteOptions{})
		}
		require.NoError(t, err)
	}
}

func (e *testEnv) pvcUID(t *testing.T, name string) string {
	t.Helper()
	pvc, err := e.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.Background(), name, metav1.GetOptions{})
	require.NoError(t, err)
	return string(pvc.UID)
}

func (e *testEnv) pvcExists(name string) bool {
	_, err := e.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.Background(), name, metav1.GetOptions{})
	return err == nil
}

func (e *testEnv) delivery(t *testing.T, name string) deliveryState {
	t.Helper()
	state, err := loadDelivery(e.instance(t, name))
	require.NoError(t, err)
	return state
}

func resetConfig(policy, image string) map[string]any {
	config := baseConfig()
	config["image"] = image
	config["volumes"] = []any{}
	config["root_disk"] = map[string]any{"size": "200Gi"}
	if policy != "" {
		config["image_update_policy"] = policy
	}
	return config
}

var (
	testInstance0Data = dataPVCName(testInstance0, "data")
	testInstance1Data = dataPVCName(testInstance1, "data")
)

// deliveredResetEnv 交付两台旧镜像实例。
func deliveredResetEnv(t *testing.T, policy string) *testEnv {
	t.Helper()
	env := newTestEnv(t, nil)
	env.emulateController(t)
	config := env.enrich(resetConfig(policy, resetOldImage))
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	env.finishDelivery(t, config)
	return env
}

// driveReset 轮询 Get，并为同名重建出来的新实例分配新 IP，直到组件就绪。
func (e *testEnv) driveReset(t *testing.T, config map[string]any, ips map[string]string,
	check func(resp *plugin.ExecuteComponentResponse)) *plugin.ExecuteComponentResponse {
	t.Helper()
	for i := 0; i < 80; i++ {
		resp := asResponse(t, must(t)(e.plugin.Get(context.Background(), config)))
		require.NotEqual(t, phaseFailed, resp.ComponentPhase, outputMessage(resp.Output))
		if check != nil {
			check(resp)
		}
		if resp.ComponentReady {
			return resp
		}
		for _, item := range e.listInstances(t, testNamespace) {
			phase, _, _ := unstructured.NestedString(item.Object, "status", "phase")
			if phase == "" && item.GetDeletionTimestamp() == nil {
				e.markReady(t, item.GetName(), ips[item.GetName()], e.now)
			}
		}
	}
	t.Fatal("重置未完成")
	return nil
}

// TestReset_KeepDefault 覆盖 AC-001：未配置策略时修改镜像仅原地重启，根盘不变。
func TestReset_KeepDefault(t *testing.T) {
	env := newTestEnv(t, nil)
	env.emulateController(t)
	ctx := context.Background()
	config := resetConfig("", resetOldImage)
	// 放在 root_disk 下的旧写法不被识别，按默认 keep 处理
	config["root_disk"].(map[string]any)["image_update_policy"] = imagePolicyReset
	_, err := env.plugin.Create(ctx, env.enrich(config))
	require.NoError(t, err)
	rootUID := env.pvcUID(t, statePVCName(testInstance0))
	require.Equal(t, resetOldImage, env.instance(t, testInstance0).GetAnnotations()[annotationRootImage])

	config["image"] = resetNewImage
	_, err = env.plugin.Update(ctx, env.enrich(config))
	require.NoError(t, err)
	obj := env.instance(t, testInstance0)
	require.Equal(t, env.now.Format(time.RFC3339), obj.GetAnnotations()[annotationRestartedAt], "keep 下原地重启")
	require.Equal(t, resetOldImage, obj.GetAnnotations()[annotationRootImage], "原地重启不改变根盘镜像")
	require.Empty(t, env.delivery(t, testInstance0).ResetTo)
	require.Equal(t, rootUID, env.pvcUID(t, statePVCName(testInstance0)), "根盘 PVC 不变")
	for _, action := range env.dyn.Actions() {
		require.NotEqual(t, "delete", action.GetVerb(), "keep 不删除实例")
	}
}

// TestReset_ResetsRootSeriallyAndKeepsData 覆盖 AC-002 / AC-003 / AC-006 / AC-009：
// reset 下修改镜像逐台重建、根盘 PVC 重建、数据盘保留，旧 IP 资产注销后按新 IP 完整交付。
func TestReset_ResetsRootSeriallyAndKeepsData(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	oldRoot := []string{env.pvcUID(t, statePVCName(testInstance0)), env.pvcUID(t, statePVCName(testInstance1))}
	oldData := []string{env.pvcUID(t, testInstance0Data), env.pvcUID(t, testInstance1Data)}
	env.external.events = nil

	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	resp := asResponse(t, must(t)(env.plugin.Update(ctx, config)))
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseResettingRootDisk, resp.ComponentPhase)
	require.Contains(t, outputMessage(resp.Output), resetMessage(testInstance0))
	require.Equal(t, modeReset, env.delivery(t, testInstance0).Mode)
	inst1 := env.instance(t, testInstance1)
	require.Equal(t, resetNewImage, env.delivery(t, testInstance1).ResetTo, "后续实例只登记，不立即重建")
	require.Equal(t, modeDeliver, env.delivery(t, testInstance1).Mode)
	require.Empty(t, inst1.GetAnnotations()[annotationRestartedAt], "reset 下镜像变化不原地重启")

	ips := map[string]string{testInstance0: "198.51.100.12", testInstance1: "198.51.100.13"}
	final := env.driveReset(t, config, ips, func(*plugin.ExecuteComponentResponse) {
		items := env.listInstances(t, testNamespace)
		for i := range items {
			state, _ := loadDelivery(&items[i])
			if items[i].GetName() == testInstance1 && state.Mode == modeReset {
				first := env.instance(t, testInstance0)
				require.Equal(t, resetNewImage, rootImage(first), "序号 0 重建完成后才处理序号 1")
				require.Equal(t, stageReady, env.delivery(t, testInstance0).Stage, "序号 0 交付就绪后才处理序号 1")
			}
		}
		require.True(t, env.pvcExists(testInstance0Data), "重建过程中数据盘不能删除")
		require.True(t, env.pvcExists(testInstance1Data), "重建过程中数据盘不能删除")
	})
	require.Equal(t, phaseRunning, final.ComponentPhase)
	require.Equal(t, []any{"198.51.100.12", "198.51.100.13"}, outputMap(t, final)["ips"])
	for i, name := range []string{testInstance0, testInstance1} {
		obj := env.instance(t, name)
		require.Equal(t, resetNewImage, rootImage(obj))
		require.Empty(t, obj.GetFinalizers())
		retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc")
		require.Equal(t, "Delete", retention, "重建后恢复配置的回收策略")
		require.NotEqual(t, oldRoot[i], env.pvcUID(t, statePVCName(name)), "根盘 PVC 重建")
		require.Equal(t, oldData[i], env.pvcUID(t, dataPVCName(name, "data")), "数据盘 PVC 复用")
		state := env.delivery(t, name)
		require.Equal(t, stageReady, state.Stage)
		require.Empty(t, state.ResetTo, "重建后为全新交付状态，不残留重置字段")
		require.Empty(t, state.ResetRetention)
	}
	hosts := outputHosts(t, final)
	require.Equal(t, "TDKIEG198051100012", hosts[0]["asset_id"])
	require.Equal(t, "installed", hosts[0]["agent_status"])
	require.NotContains(t, env.external.containers, "TDKIEG198051100010", "旧 IP 资产已注销")
	require.NotContains(t, env.external.containers, "TDKIEG198051100011", "旧 IP 资产已注销")
	require.Equal(t, []string{"unbind", "delete-asset", "add", "bind", "unbind", "delete-asset", "add", "bind"},
		env.external.events, "逐台先注销旧资产再按新 IP 交付")
}

// TestReset_SpecOnlyRestartsInPlace 覆盖 AC-004：reset 下仅修改规格仍原地重启，根盘不变。
func TestReset_SpecOnlyRestartsInPlace(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	rootUID := env.pvcUID(t, statePVCName(testInstance0))
	config := env.enrich(resetConfig(imagePolicyReset, resetOldImage))
	config["spec"] = map[string]any{"cpu": float64(4), "memory": "8Gi"}
	_, err := env.plugin.Update(context.Background(), config)
	require.NoError(t, err)
	obj := env.instance(t, testInstance0)
	require.Equal(t, env.now.Format(time.RFC3339), obj.GetAnnotations()[annotationRestartedAt])
	require.Equal(t, modeDeliver, env.delivery(t, testInstance0).Mode)
	require.Equal(t, rootUID, env.pvcUID(t, statePVCName(testInstance0)))
}

// TestReset_PolicyOnlyNoop 覆盖 AC-005：仅把策略从 keep 改为 reset、镜像不变时不重启不重建。
func TestReset_PolicyOnlyNoop(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyKeep)
	config := env.enrich(resetConfig(imagePolicyReset, resetOldImage))
	resp := asResponse(t, must(t)(env.plugin.Update(context.Background(), config)))
	require.True(t, resp.ComponentReady)
	for _, name := range []string{testInstance0, testInstance1} {
		obj := env.instance(t, name)
		require.Empty(t, obj.GetAnnotations()[annotationRestartedAt])
		require.Empty(t, env.delivery(t, name).ResetTo)
		require.Equal(t, modeDeliver, env.delivery(t, name).Mode)
	}
}

// TestReset_LegacyInstanceUsesContainerImage 覆盖：缺少根盘镜像注解的存量实例以容器镜像判定。
func TestReset_LegacyInstanceUsesContainerImage(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyKeep)
	obj := env.instance(t, testInstance0)
	annotations := obj.GetAnnotations()
	delete(annotations, annotationRootImage)
	obj.SetAnnotations(annotations)
	_, err := env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(context.Background(), obj, metav1.UpdateOptions{})
	require.NoError(t, err)
	require.Equal(t, resetOldImage, rootImage(env.instance(t, testInstance0)))

	config := env.enrich(resetConfig(imagePolicyReset, resetOldImage))
	resp := asResponse(t, must(t)(env.plugin.Update(context.Background(), config)))
	require.True(t, resp.ComponentReady, "镜像未变不重置")
}

// TestReset_InvalidPolicy 覆盖 AC-010。
func TestReset_InvalidPolicy(t *testing.T) {
	env := newTestEnv(t, nil)
	_, err := env.plugin.Create(context.Background(), env.enrich(resetConfig("rebuild", resetOldImage)))
	require.Error(t, err)
	require.Contains(t, err.Error(), "image_update_policy")
	require.NotContains(t, err.Error(), "root_disk.image_update_policy")
}

// TestReset_FailureStopsAndRetrySkipsDone 覆盖 AC-007：序号 0 重建后超时则组件失败、序号 1 保持旧镜像；
// 重新部署后跳过已是新镜像的实例，继续处理序号 1。
func TestReset_FailureStopsAndRetrySkipsDone(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	_, err := env.plugin.Update(ctx, config)
	require.NoError(t, err)
	for i := 0; i < 10 && rootImage(env.instance(t, testInstance0)) != resetNewImage; i++ {
		_, err = env.plugin.Get(ctx, config)
		require.NoError(t, err)
	}
	require.Equal(t, resetNewImage, rootImage(env.instance(t, testInstance0)), "序号 0 已同名重建")

	// 新实例迟迟不就绪（如数据盘未被接管卡在 Pending）
	env.now = env.now.Add(pluginconfig.SandboxDeliveryTimeout + time.Minute)
	failed := env.pollUntilFailed(t, config)
	require.False(t, failed.Success)
	require.Contains(t, outputMessage(failed.Output), testInstance0)
	require.Contains(t, outputMessage(failed.Output), testInstance0Data, "错误信息含数据盘 PVC 名")
	require.True(t, env.pvcExists(testInstance0Data), "失败路径不删除数据盘")
	inst1 := env.instance(t, testInstance1)
	require.Equal(t, resetOldImage, rootImage(inst1), "后续实例保持旧镜像")
	require.Equal(t, modeDeliver, env.delivery(t, testInstance1).Mode)

	// 重新部署续跑
	_, err = env.plugin.Update(ctx, config)
	require.NoError(t, err)
	require.Equal(t, modeDeliver, env.delivery(t, testInstance0).Mode, "已是新镜像的实例不再重置")
	final := env.driveReset(t, config, map[string]string{testInstance0: "198.51.100.14", testInstance1: "198.51.100.15"}, nil)
	require.True(t, final.ComponentReady)
	require.Equal(t, resetNewImage, rootImage(env.instance(t, testInstance1)))
}

// TestReset_StopsWhenDataDiskLost 覆盖 AC-S01：数据盘 PVC 未被保留时停止重置，不删除根盘、不重建。
func TestReset_StopsWhenDataDiskLost(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	_, err := env.plugin.Update(ctx, config)
	require.NoError(t, err)
	for i := 0; i < 10 && env.instance(t, testInstance0).GetDeletionTimestamp() == nil; i++ {
		_, err = env.plugin.Get(ctx, config)
		require.NoError(t, err)
	}
	require.NotNil(t, env.instance(t, testInstance0).GetDeletionTimestamp(), "旧实例删除中由 finalizer 保留")
	require.NoError(t, env.core.CoreV1().PersistentVolumeClaims(testNamespace).Delete(ctx, testInstance0Data,
		metav1.DeleteOptions{}))

	failed := env.pollUntilFailed(t, config)
	require.Contains(t, outputMessage(failed.Output), testInstance0Data)
	require.True(t, env.pvcExists(statePVCName(testInstance0)), "停止后不删除根盘")
	require.True(t, hasFinalizer(env.instance(t, testInstance0), finalizerRootReset), "保留现场")
}

// TestReset_DeleteComponentMidReset 覆盖：重置中途删除组件时释放 finalizer 并按原策略回收磁盘。
func TestReset_DeleteComponentMidReset(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	_, err := env.plugin.Update(ctx, config)
	require.NoError(t, err)
	for i := 0; i < 10 && env.delivery(t, testInstance0).Stage != stageDeletingRootDisk; i++ {
		_, err = env.plugin.Get(ctx, config)
		require.NoError(t, err)
	}
	require.Equal(t, stageDeletingRootDisk, env.delivery(t, testInstance0).Stage)

	resp := asResponse(t, must(t)(env.plugin.Delete(ctx, config)))
	output := outputMap(t, resp)
	config["output_values"] = output
	for i := 0; i < 20 && resp.ComponentPhase != phaseDeleted; i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(ctx, config)))
	}
	require.Equal(t, phaseDeleted, resp.ComponentPhase, outputMessage(resp.Output))
	require.Empty(t, env.listInstances(t, testNamespace))
	for _, name := range []string{statePVCName(testInstance0), testInstance0Data, testInstance1Data} {
		_, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, name, metav1.GetOptions{})
		require.True(t, apierrors.IsNotFound(err), "retain_on_delete=false 时回收磁盘 %s", name)
	}
}

// TestReset_RecreateRetriesWhenOldStillPresent 覆盖：同名重建遇到旧实例未删完（AlreadyExists 且 UID 未变）时
// 不静默吞错，保持当前阶段，旧实例消失后下一轮完成重建。
func TestReset_RecreateRetriesWhenOldStillPresent(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	ctx := context.Background()
	config := env.enrich(resetConfig(imagePolicyReset, resetNewImage))
	_, err := env.plugin.Update(ctx, config)
	require.NoError(t, err)
	rootDeleted := func() bool {
		return env.delivery(t, testInstance0).Stage == stageDeletingRootDisk && !env.pvcExists(statePVCName(testInstance0))
	}
	for i := 0; i < 10 && !rootDeleted(); i++ {
		_, err = env.plugin.Get(ctx, config)
		require.NoError(t, err)
	}
	require.Equal(t, stageDeletingRootDisk, env.delivery(t, testInstance0).Stage)
	oldUID := env.instance(t, testInstance0).GetUID()

	// 模拟 apiserver 移除 finalizer 后未立即删除对象
	stuck := true
	env.dyn.PrependReactor("update", "sandboxinstances", func(action clienttesting.Action) (bool, runtime.Object, error) {
		obj := action.(clienttesting.UpdateAction).GetObject().(*unstructured.Unstructured)
		if stuck && obj.GetName() == testInstance0 && len(obj.GetFinalizers()) == 0 {
			return true, obj, env.dyn.Tracker().Update(sandboxGVR, obj, testNamespace)
		}
		return false, nil, nil
	})
	_, err = env.plugin.Get(ctx, config)
	require.Error(t, err, "旧实例未删完时不能吞掉 AlreadyExists")
	require.Equal(t, oldUID, env.instance(t, testInstance0).GetUID())
	require.Equal(t, stageDeletingRootDisk, env.delivery(t, testInstance0).Stage, "保持阶段待下一轮重试")

	stuck = false
	require.NoError(t, env.dyn.Tracker().Delete(sandboxGVR, testNamespace, testInstance0))
	_, err = env.plugin.Get(ctx, config)
	require.NoError(t, err)
	_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Get(ctx, testInstance0, metav1.GetOptions{})
	require.True(t, apierrors.IsNotFound(err), "旧实例被外部删除后，进度随之消失，需重新部署补建")
	_, err = env.plugin.Update(ctx, config)
	require.NoError(t, err)
	obj := env.instance(t, testInstance0)
	require.Equal(t, resetNewImage, rootImage(obj), "重新部署按新镜像补建")
	require.True(t, env.pvcExists(testInstance0Data), "补建实例复用数据盘")
}

// TestReset_UpdateWritesEachInstanceOnce 覆盖：登记重置与交付进度合并为一次写入，Update 对每台实例只更新一次 CR。
func TestReset_UpdateWritesEachInstanceOnce(t *testing.T) {
	env := deliveredResetEnv(t, imagePolicyReset)
	env.dyn.ClearActions()
	_, err := env.plugin.Update(context.Background(), env.enrich(resetConfig(imagePolicyReset, resetNewImage)))
	require.NoError(t, err)
	updates := map[string]int{}
	for _, action := range env.dyn.Actions() {
		if action.GetVerb() == "update" {
			updates[action.(clienttesting.UpdateAction).GetObject().(*unstructured.Unstructured).GetName()]++
		}
	}
	// 序号 0：登记 1 次 + 进入重置 1 次（同轮 Get 推进）；序号 1：仅登记 1 次。
	require.Equal(t, 1, updates[testInstance1], "未开始重置的实例只写一次交付状态")
}

func TestReset_Helpers(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"name": "sbx-a-0"},
		"spec": map[string]any{
			"podTemplate": map[string]any{"containers": []any{map[string]any{"name": "main", "image": "img:1"}}},
			"volumeClaimTemplates": []any{
				map[string]any{"metadata": map[string]any{"name": "sbx-a-0-state"}},
				map[string]any{"metadata": map[string]any{"name": "sbx-a-0-data"}},
			}}}}
	require.Equal(t, "img:1", rootImage(obj))
	require.Equal(t, []string{"sbx-a-0-data"}, dataClaimNames(obj))
	obj.SetAnnotations(map[string]string{annotationRootImage: "img:0"})
	require.Equal(t, "img:0", rootImage(obj))
	require.True(t, needsRootReset(obj, &managedConfig{Image: "img:1", ImageUpdatePolicy: imagePolicyReset}))
	require.False(t, needsRootReset(obj, &managedConfig{Image: "img:1", ImageUpdatePolicy: imagePolicyKeep}))
	require.False(t, slices.Contains(obj.GetFinalizers(), finalizerRootReset))
}
