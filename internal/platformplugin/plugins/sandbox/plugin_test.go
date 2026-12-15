package sandbox

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	clienttesting "k8s.io/client-go/testing"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	testInstance0 = "sbx-game-svr-j4w6r1cd-0"
	testInstance1 = "sbx-game-svr-j4w6r1cd-1"
)

func TestTemplate(t *testing.T) {
	env := newTestEnv(t, nil)
	tmpl := env.plugin.Template()

	require.Equal(t, "sandbox", tmpl.Name)
	require.Equal(t, "resource", tmpl.Layer)
	require.Equal(t, string(types.ComponentTypeSandbox), tmpl.ComponentType)
	require.Contains(t, tmpl.InstanceTypes, types.InstanceTypeManaged)
	require.NotContains(t, tmpl.InstanceTypes, types.InstanceTypeImported, "sandbox 仅支持平台托管创建，不提供 imported")

	caps := env.plugin.Capabilities()
	require.ElementsMatch(t, []string{"create", "update", "delete", "get", "health_check"},
		caps.InstanceCapabilities[string(types.InstanceTypeManaged)])

	// OutputSchema 不暴露集群、命名空间、节点等底层信息
	output := tmpl.InstanceTypes[types.InstanceTypeManaged].Lifecycle.Create.OutputSchema["properties"].(map[string]any)
	for _, hidden := range []string{"cluster", "cluster_id", "cluster_name", "namespace", "node_selector"} {
		require.NotContains(t, output, hidden, "OutputSchema 不应暴露集群层字段 %s", hidden)
	}
	hostProps := output["hosts"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	for _, hidden := range []string{"bk_host_id", "bk_cloud_id", "sandbox", "cluster_id", "namespace", "node"} {
		require.NotContains(t, hostProps, hidden, "hosts[] 不应暴露底层字段 %s", hidden)
	}
	require.Contains(t, hostProps, "name")
	require.Contains(t, hostProps, "ip")
	require.Equal(t, []string{"pending", "installing", "installed", "failed"}, hostProps["agent_status"].(map[string]any)["enum"])

	// InputSchema 不暴露集群、命名空间、node_selector 等集群层面字段
	managedSchema := tmpl.InstanceTypes[types.InstanceTypeManaged].Lifecycle.Create.InputSchema
	props := managedSchema["properties"].(map[string]any)
	for _, hidden := range []string{"cluster", "cluster_id", "namespace", "node_selector", "tolerations", "storage_class"} {
		require.NotContains(t, props, hidden, "InputSchema 不应暴露集群层字段 %s", hidden)
		require.NotContains(t, managedSchema["ui:order"], hidden)
	}
	runtimeField := props["runtime"].(map[string]any)
	require.Equal(t, []string{"cube"}, runtimeField["enum"])
}

func TestEnrichConfig(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(map[string]any{})
	require.Equal(t, testComponentID, config[keyComponentID])
	require.Equal(t, testComponentName, config[keyComponentName])
	require.Equal(t, testSpaceID, config[keySpaceID])
	require.Equal(t, testEnvID, config[keyEnvironmentID])

	env.plugin.EnrichConfig(types.ActionGet, nil, plugin.ActionContext{ComponentID: "x"})

	spoofed := map[string]any{
		keySpaceID: "space-other", keyEnvironmentID: "env-other", keyComponentID: "cmp-other",
	}
	env.plugin.EnrichConfig(types.ActionCreate, spoofed, plugin.ActionContext{ComponentID: testComponentID})
	require.Equal(t, testComponentID, spoofed[keyComponentID])
	require.Empty(t, spoofed[keySpaceID])
	require.Empty(t, spoofed[keyEnvironmentID])
}

func TestCreate_RendersVolumesAndInstancesInSpaceNamespace(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	resp := asResponse(t, must(t)(env.plugin.Create(ctx, env.enrich(baseConfig()))))
	require.True(t, resp.Success)
	require.False(t, resp.ComponentReady)
	require.Equal(t, phaseCreating, resp.ComponentPhase)
	out := outputMap(t, resp)
	for _, hidden := range []string{"cluster_id", "cluster_name", "namespace"} {
		require.NotContains(t, out, hidden, "OutputValues 不应暴露集群层字段 %s", hidden)
	}

	namespace, err := env.core.CoreV1().Namespaces().Get(ctx, testNamespace, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, managedByValue, namespace.Annotations[annotationManaged])
	require.Equal(t, managedByValue, namespace.Labels[labelManagedBy])
	require.Equal(t, testSpaceID, namespace.Labels[labelSpaceID])
	_, err = env.core.CoreV1().Namespaces().Get(ctx, testLegacyNS, metav1.GetOptions{})
	require.Error(t, err, "不使用旧的共享命名空间配置")

	pv, err := env.core.CoreV1().PersistentVolumes().Get(ctx, "bkenv-sbx-cmp-j4w6r1cd-pkg", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "198.51.100.17", pv.Spec.NFS.Server)
	require.Equal(t, "/w01anzue", pv.Spec.NFS.Path)
	require.Equal(t, corev1.PersistentVolumeReclaimRetain, pv.Spec.PersistentVolumeReclaimPolicy)
	require.Equal(t, "", pv.Spec.StorageClassName)
	require.Equal(t, []string{"vers=3", "nolock", "proto=tcp", "noresvport"}, pv.Spec.MountOptions)
	require.Equal(t, "cmp-j4w6r1cd-pkg", pv.Spec.ClaimRef.Name)

	pvc, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "cmp-j4w6r1cd-pkg", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, pv.Name, pvc.Spec.VolumeName)
	require.Equal(t, "", *pvc.Spec.StorageClassName)

	items := env.listInstances(t, testNamespace)
	require.Len(t, items, 2)
	obj := env.instance(t, testInstance0)
	labels := obj.GetLabels()
	require.Equal(t, testComponentID, labels[labelComponentID])
	require.Equal(t, testSpaceID, labels[labelSpaceID])
	require.Equal(t, testEnvID, labels[labelEnvID], "共享命名空间内靠标签区分空间与环境")
	require.Equal(t, "0", labels[labelIndex])
	require.Equal(t, "true", labels[labelE2BManaged])
	require.NotEmpty(t, obj.GetAnnotations()[annotationSpec])
	require.Equal(t, "tke-route-eni", obj.GetAnnotations()["tke.cloud.tencent.com/networks"])
	require.Equal(t, "Never", obj.GetAnnotations()[annotationIPClaimDeletePolicy])

	spec := obj.Object["spec"].(map[string]any)
	require.Equal(t, "Running", spec["desiredState"])
	require.Equal(t, "cube", spec["runtimeClassName"])
	require.Equal(t, map[string]any{"mode": "direct-cni"}, spec["network"])
	require.Equal(t, map[string]any{"pod": "Delete", "pvc": "Delete"}, spec["retention"])

	disks, _, _ := unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	require.Len(t, disks, 2)
	require.Equal(t, "rootfsDisk", disks[0].(map[string]any)["role"])
	require.Equal(t, "200Gi", disks[0].(map[string]any)["size"])
	require.Equal(t, "/data", disks[1].(map[string]any)["mountPath"])

	claims, _, _ := unstructured.NestedSlice(obj.Object, "spec", "volumeClaimTemplates")
	require.Len(t, claims, 2)
	storage, _, _ := unstructured.NestedString(claims[0].(map[string]any), "spec", "resources", "requests", "storage")
	require.Equal(t, "220Gi", storage)
	dataStorage, _, _ := unstructured.NestedString(claims[1].(map[string]any), "spec", "resources", "requests", "storage")
	require.Equal(t, "550Gi", dataStorage)

	pod := spec["podTemplate"].(map[string]any)
	require.Equal(t, false, pod["automountServiceAccountToken"])
	require.Equal(t, map[string]any{"advanced.bkbcs.tencent.com/cube-enabled": "true"}, pod["nodeSelector"])
	container := pod["containers"].([]any)[0].(map[string]any)
	require.Equal(t, []any{"/sbin/init"}, container["command"])
	require.Equal(t, map[string]any{"privileged": true}, container["securityContext"])
	requests, _, _ := unstructured.NestedStringMap(container, "resources", "requests")
	require.Equal(t, map[string]string{"cpu": "2", "memory": "4Gi", "tke.cloud.tencent.com/eni-ip": "1"}, requests)
	limits, _, _ := unstructured.NestedStringMap(container, "resources", "limits")
	require.Equal(t, requests, limits)
	mounts := container["volumeMounts"].([]any)
	require.Equal(t, "/data/home/user00/pkg", mounts[0].(map[string]any)["mountPath"])
	require.Equal(t, true, mounts[0].(map[string]any)["readOnly"])

	volumes := pod["volumes"].([]any)
	require.Len(t, volumes, 3)
	claimNames := make([]string, 0, len(volumes))
	for _, v := range volumes {
		name, _, _ := unstructured.NestedString(v.(map[string]any), "persistentVolumeClaim", "claimName")
		claimNames = append(claimNames, name)
	}
	require.Equal(t, []string{testInstance0 + "-state", testInstance0 + "-data", "cmp-j4w6r1cd-pkg"}, claimNames)
}

func TestCreate_IdempotentRetryAdoptsExisting(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)
	_, err = env.plugin.Create(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)
	require.Len(t, env.listInstances(t, testNamespace), 2)
}

func TestCreate_RefusesForeignInstance(t *testing.T) {
	env := newTestEnv(t, nil)
	foreign := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": sandboxAPIVersion, "kind": sandboxKind,
		"metadata": map[string]any{
			"name": testInstance0, "namespace": testNamespace,
			"labels": map[string]any{labelComponentID: "cmp-other"},
		},
	}}
	_, err := env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Create(context.Background(), foreign, metav1.CreateOptions{})
	require.NoError(t, err)
	_, err = env.plugin.Create(context.Background(), env.enrich(baseConfig()))
	require.Equal(t, types.ErrCodeResourceNotOwned, types.GetErrorCode(err))
}

func TestCreate_AcceptsArbitraryImage(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["image"] = "docker.io/library/ubuntu:22.04"
	resp := asResponse(t, must(t)(env.plugin.Create(context.Background(), config)))
	require.True(t, resp.Success)

	obj := env.instance(t, testInstance0)
	pod := obj.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)
	container := pod["containers"].([]any)[0].(map[string]any)
	require.Equal(t, "docker.io/library/ubuntu:22.04", container["image"])
}

func TestCreate_Validation(t *testing.T) {
	cases := map[string]struct {
		mutate func(map[string]any)
		field  string
	}{
		"实例数超过上限":  {func(c map[string]any) { c["replicas"] = float64(21) }, "replicas"},
		"实例数为零":    {func(c map[string]any) { c["replicas"] = float64(0) }, "replicas"},
		"CPU 非法":   {func(c map[string]any) { c["spec"] = map[string]any{"cpu": float64(0), "memory": "4Gi"} }, "spec.cpu"},
		"内存非法":     {func(c map[string]any) { c["spec"] = map[string]any{"cpu": float64(2), "memory": "abc"} }, "spec.memory"},
		"根盘过小":     {func(c map[string]any) { c["root_disk"] = map[string]any{"size": "100Mi"} }, "root_disk.size"},
		"运行时不支持":   {func(c map[string]any) { c["runtime"] = "kata" }, "runtime"},
		"NFS 地址非法": {func(c map[string]any) { c["volumes"].([]any)[0].(map[string]any)["nfs"] = "198.51.100.17" }, "volumes[0].nfs"},
		"卷名为保留名":   {func(c map[string]any) { c["volumes"].([]any)[0].(map[string]any)["name"] = "state" }, "volumes[0].name"},
		"卷名与数据盘重复": {func(c map[string]any) { c["volumes"].([]any)[0].(map[string]any)["name"] = "data" }, "volumes[0].name"},
		"挂载路径重复":   {func(c map[string]any) { c["volumes"].([]any)[0].(map[string]any)["mount_path"] = "/data/" }, "volumes[0].mount_path"},
		"挂载路径非绝对":  {func(c map[string]any) { c["data_disks"].([]any)[0].(map[string]any)["mount_path"] = "data" }, "data_disks[0].mount_path"},
		"缺少空间 ID":  {func(c map[string]any) { delete(c, keySpaceID) }, "space_id"},
		"缺少组件 ID":  {func(c map[string]any) { delete(c, keyComponentID) }, "component_id"},
		"数据盘大小非法":  {func(c map[string]any) { c["data_disks"].([]any)[0].(map[string]any)["size"] = "" }, "data_disks[0].size"},
		"数据盘名非法":   {func(c map[string]any) { c["data_disks"].([]any)[0].(map[string]any)["name"] = "Data_1" }, "data_disks[0].name"},
		"镜像为空":     {func(c map[string]any) { c["image"] = " " }, "image"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			config := env.enrich(baseConfig())
			tc.mutate(config)
			_, err := env.plugin.Create(context.Background(), config)
			require.Error(t, err)
			require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
			require.Contains(t, err.Error(), tc.field)
			require.Empty(t, env.listInstances(t, testNamespace), "校验失败不应创建实例")
		})
	}
}

func TestGet_ResourceReadyWhenInstancesRunning(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)

	env.markReady(t, testInstance0, "198.51.100.10", env.now)
	resp := asResponse(t, must(t)(env.plugin.Get(ctx, env.enrich(baseConfig()))))
	require.Equal(t, "RegisteringCMDB", resp.ComponentPhase)
	require.Contains(t, outputMessage(resp.Output), "0/2", "资源就绪不代表交付完成")

	env.markReady(t, testInstance1, "198.51.100.11", env.now)
	resp = env.finishDelivery(t, env.enrich(baseConfig()))
	require.True(t, resp.ComponentReady)
	require.Equal(t, phaseRunning, resp.ComponentPhase)
	require.Equal(t, []any{"198.51.100.10", "198.51.100.11"}, outputMap(t, resp)["ips"])

	hosts := outputHosts(t, resp)
	require.Len(t, hosts, 2)
	require.Equal(t, testInstance0, hosts[0]["name"])
	require.Equal(t, "198.51.100.10", hosts[0]["ip"])
	require.Equal(t, true, hosts[0]["ready"])
	require.Equal(t, "TDKIEG198051100010", hosts[0]["asset_id"])
	require.Equal(t, "", hosts[0]["cloud_id"])
	for _, host := range hosts {
		require.Equal(t, "installed", host["agent_status"], "标准运维完成后才标记交付就绪")
		for _, hidden := range []string{"bk_host_id", "bk_cloud_id", "sandbox", "cluster_id", "namespace", "node"} {
			require.NotContains(t, host, hidden, "hosts[] 不应暴露底层字段 %s", hidden)
		}
	}

	health, err := env.plugin.HealthCheck(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)
	require.True(t, health.Healthy)
	for _, actions := range [][]clienttesting.Action{env.core.Actions(), env.dyn.Actions()} {
		for _, action := range actions {
			require.NotEqual(t, "configmaps", action.GetResource().Resource, "生命周期无需安装状态存储")
		}
	}
}

// TestObserve_ResourceReadiness 覆盖：资源就绪由 CR 最新运行状态与 IP 决定，观测不修改资源。
func TestObserve_ResourceReadiness(t *testing.T) {
	for _, tc := range []struct {
		name        string
		phase       string
		ip          string
		ready       bool
		terminating bool
	}{
		{name: "运行中但无 IP", phase: "Running", ready: true},
		{name: "未就绪", phase: "Running", ip: "198.51.100.10"},
		{name: "停止中仍残留 Ready", phase: "Stopped", ip: "198.51.100.10", ready: true},
		{name: "删除中仍残留 Ready", phase: "Running", ip: "198.51.100.10", ready: true, terminating: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			ctx := context.Background()
			config := env.enrich(baseConfig())
			config["replicas"] = float64(1)
			_, err := env.plugin.Create(ctx, config)
			require.NoError(t, err)
			env.markAllReady(t, tc.ip)
			obj := env.instance(t, testInstance0)
			require.NoError(t, unstructured.SetNestedField(obj.Object, tc.phase, "status", "phase"))
			if !tc.ready {
				require.NoError(t, unstructured.SetNestedSlice(obj.Object, []any{
					map[string]any{"type": "Ready", "status": "False"},
				}, "status", "conditions"))
			}
			if tc.terminating {
				ts := metav1.NewTime(env.now)
				obj.SetDeletionTimestamp(&ts)
			}
			_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(ctx, obj, metav1.UpdateOptions{})
			require.NoError(t, err)
			env.core.ClearActions()
			env.dyn.ClearActions()

			resp := asResponse(t, must(t)(env.plugin.Get(ctx, config)))
			require.False(t, resp.ComponentReady)
			require.Equal(t, false, outputHosts(t, resp)[0]["ready"])
			health, err := env.plugin.HealthCheck(ctx, config)
			require.NoError(t, err)
			require.False(t, health.Healthy)
			for _, actions := range [][]clienttesting.Action{env.core.Actions(), env.dyn.Actions()} {
				for _, action := range actions {
					require.Contains(t, []string{"get", "list"}, action.GetVerb(), "Get 和 HealthCheck 只读")
					require.NotEqual(t, "configmaps", action.GetResource().Resource, "不再存取安装状态")
				}
			}
		})
	}
}

// TestGet_PendingSpecNotReady 覆盖：spec 刚更新、控制器尚未处理（observedGeneration 落后）时不视为就绪。
func TestGet_PendingSpecNotReady(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := baseConfig()
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(ctx, env.enrich(config))
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")

	obj := env.instance(t, testInstance0)
	obj.SetGeneration(3)
	require.NoError(t, unstructured.SetNestedField(obj.Object, int64(2), "status", "observedGeneration"))
	_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(ctx, obj, metav1.UpdateOptions{})
	require.NoError(t, err)

	resp := asResponse(t, must(t)(env.plugin.Get(ctx, env.enrich(config))))
	require.False(t, resp.ComponentReady)
	require.Equal(t, "Updating", outputHosts(t, resp)[0]["status"])
}

func TestGet_FailedInstance(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)
	obj := env.instance(t, testInstance1)
	require.NoError(t, unstructured.SetNestedField(obj.Object, "Failed", "status", "phase"))
	_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(ctx, obj, metav1.UpdateOptions{})
	require.NoError(t, err)

	resp := asResponse(t, must(t)(env.plugin.Get(ctx, env.enrich(baseConfig()))))
	require.False(t, resp.Success)
	require.Equal(t, phaseFailed, resp.ComponentPhase)
	require.Error(t, resp.Error)
}

func TestUpdate_ScaleAndSpecChange(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := baseConfig()
	config["replicas"] = float64(3)
	_, err := env.plugin.Create(ctx, env.enrich(config))
	require.NoError(t, err)
	before := env.instance(t, testInstance0)
	beforeHash := before.GetAnnotations()[annotationSpec]

	// 无变化时不更新、不重启
	persisted := env.enrich(baseConfig())
	persisted["replicas"] = float64(3)
	_, err = env.plugin.Update(ctx, persisted)
	require.NoError(t, err)
	require.Empty(t, env.instance(t, testInstance0).GetAnnotations()[annotationRestartedAt])

	// 缩容到 2：删除序号最大的实例；规格变化：更新 spec 并触发重启
	update := env.enrich(baseConfig())
	update["spec"] = map[string]any{"cpu": float64(4), "memory": "8Gi"}
	update["root_disk"] = map[string]any{"size": "300Gi", "retain_on_delete": true}
	resp := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
	require.True(t, resp.Success)

	items := env.listInstances(t, testNamespace)
	require.Len(t, items, 2)
	after := env.instance(t, testInstance0)
	require.NotEqual(t, beforeHash, after.GetAnnotations()[annotationSpec])
	require.Equal(t, env.now.Format(time.RFC3339), after.GetAnnotations()[annotationRestartedAt])
	cores, _, _ := unstructured.NestedInt64(after.Object, "spec", "domain", "cpu", "cores")
	require.Equal(t, int64(4), cores)
	retention, _, _ := unstructured.NestedString(after.Object, "spec", "retention", "pvc")
	require.Equal(t, "Retain", retention)
	// 已有 volumeClaimTemplates 保持不变（磁盘扩容走 PVC）
	claims, _, _ := unstructured.NestedSlice(after.Object, "spec", "volumeClaimTemplates")
	storage, _, _ := unstructured.NestedString(claims[0].(map[string]any), "spec", "resources", "requests", "storage")
	require.Equal(t, "220Gi", storage)

	// 扩容到 3：按序号补齐
	update["replicas"] = float64(3)
	_, err = env.plugin.Update(ctx, update)
	require.NoError(t, err)
	require.Len(t, env.listInstances(t, testNamespace), 3)
}

func TestUpdate_ExpandsExistingPVC(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	config := baseConfig()
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(ctx, env.enrich(config))
	require.NoError(t, err)
	pvcName := testInstance0 + "-state"
	_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Create(ctx, &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: testNamespace},
		Spec: corev1.PersistentVolumeClaimSpec{Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceStorage: mustQuantity("220Gi")},
		}},
	}, metav1.CreateOptions{})
	require.NoError(t, err)

	update := env.enrich(baseConfig())
	update["replicas"] = float64(1)
	update["root_disk"] = map[string]any{"size": "300Gi"}
	_, err = env.plugin.Update(ctx, update)
	require.NoError(t, err)
	pvc, err := env.core.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, pvcName, metav1.GetOptions{})
	require.NoError(t, err)
	got := pvc.Spec.Resources.Requests[corev1.ResourceStorage]
	require.Equal(t, "330Gi", got.String())
}

func TestUpdate_Immutable(t *testing.T) {
	ctx := context.Background()

	t.Run("磁盘不支持缩小", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		update := env.enrich(baseConfig())
		update["root_disk"] = map[string]any{"size": "100Gi"}
		_, err = env.plugin.Update(ctx, update)
		require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
		require.Contains(t, err.Error(), "root_disk.size")
	})

	t.Run("配置中的 cluster 不生效，始终使用平台默认集群", func(t *testing.T) {
		env := newTestEnv(t, nil)
		other := env.addCluster(t, pluginconfig.SandboxClusterConfig{Name: "sh-pvm-01", ClusterID: "BCS-K8S-99999"})
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		update := env.enrich(baseConfig())
		update["cluster"] = "sh-pvm-01"
		resp := asResponse(t, must(t)(env.plugin.Update(ctx, update)))
		require.True(t, resp.Success)
		require.Len(t, env.listInstances(t, testNamespace), 2)
		list, err := other.dyn.Resource(sandboxGVR).Namespace(testNamespace).List(ctx, metav1.ListOptions{})
		require.NoError(t, err)
		require.Empty(t, list.Items, "不应在用户填写的集群中创建实例")
	})

	t.Run("运行时不可修改", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		obj := env.instance(t, testInstance0)
		require.NoError(t, unstructured.SetNestedField(obj.Object, "cube-v2", "spec", "runtimeClassName"))
		_, err = env.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(ctx, obj, metav1.UpdateOptions{})
		require.NoError(t, err)
		_, err = env.plugin.Update(ctx, env.enrich(baseConfig()))
		require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
		require.Contains(t, err.Error(), "runtime")
	})
}

func TestUpdate_RemovesStalePackageVolumes(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
	require.NoError(t, err)

	update := env.enrich(baseConfig())
	update["volumes"] = []any{
		map[string]any{"name": "pkg2", "nfs": "198.51.100.18:/x", "mount_path": "/pkg2"},
	}
	_, err = env.plugin.Update(ctx, update)
	require.NoError(t, err)

	// 新实例交付及重启完成后才允许清理旧包卷。
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	env.finishDelivery(t, update)
	_, err = env.core.CoreV1().PersistentVolumes().Get(ctx, "bkenv-sbx-cmp-j4w6r1cd-pkg", metav1.GetOptions{})
	require.Error(t, err)
	_, err = env.core.CoreV1().PersistentVolumes().Get(ctx, "bkenv-sbx-cmp-j4w6r1cd-pkg2", metav1.GetOptions{})
	require.NoError(t, err)

	// 同名卷修改 NFS 地址须换卷名
	update["volumes"] = []any{
		map[string]any{"name": "pkg2", "nfs": "198.51.100.19:/y", "mount_path": "/pkg2"},
	}
	_, err = env.plugin.Update(ctx, update)
	require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("删除实例与包存储卷", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)

		resp := asResponse(t, must(t)(env.plugin.Delete(ctx, env.enrich(baseConfig()))))
		require.True(t, resp.Success)
		require.Equal(t, phaseDeleted, resp.ComponentPhase)
		require.Empty(t, env.listInstances(t, testNamespace))
		_, err = env.core.CoreV1().Namespaces().Get(ctx, testNamespace, metav1.GetOptions{})
		require.Error(t, err, "空闲命名空间应回收")
		pvs, err := env.core.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
		require.NoError(t, err)
		require.Empty(t, pvs.Items)
	})

	t.Run("同命名空间其他沙箱组件不受影响", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		other := env.enrich(baseConfig())
		other[keyComponentID] = "cmp-other001"
		other[keyComponentName] = "other-svr"
		_, err = env.plugin.Create(ctx, other)
		require.NoError(t, err)

		_, err = env.plugin.Delete(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		require.Len(t, env.listInstances(t, testNamespace), 2, "其他组件的实例不受影响")
		_, err = env.core.CoreV1().Namespaces().Get(ctx, testNamespace, metav1.GetOptions{})
		require.NoError(t, err)
	})

	t.Run("保留自身磁盘时不回收命名空间", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.plugin.Create(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		_, err = env.core.CoreV1().PersistentVolumeClaims(testNamespace).Create(ctx, &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: "retained-rootdisk", Labels: map[string]string{
				labelRetain: "true", labelComponentID: testComponentID,
			}},
		}, metav1.CreateOptions{})
		require.NoError(t, err)
		_, err = env.plugin.Delete(ctx, env.enrich(baseConfig()))
		require.NoError(t, err)
		_, err = env.core.CoreV1().Namespaces().Get(ctx, testNamespace, metav1.GetOptions{})
		require.NoError(t, err)
	})
}

func TestResolveTarget(t *testing.T) {
	env := newTestEnv(t, nil)
	env.addCluster(t, pluginconfig.SandboxClusterConfig{Name: "old", ClusterID: "BCS-K8S-00001", Namespace: "other-ns"})

	// 落在平台默认集群和空间派生的命名空间；配置中的 cluster 不参与选择。
	got, err := env.plugin.resolveTarget(map[string]any{
		keyComponentID: testComponentID, keyComponentName: testComponentName, keySpaceID: testSpaceID, "cluster": "old",
	})
	require.NoError(t, err)
	require.Equal(t, testClusterID, got.Cluster.ClusterID)
	require.Equal(t, testNamespace, got.Namespace)
	require.Equal(t, testComponentName, got.ComponentName)
}

func TestCreate_IsolatesSpaceNamespaces(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, nil)
	config := func() map[string]any {
		c := baseConfig()
		c["replicas"] = float64(1)
		delete(c, "volumes")
		return c
	}

	a := env.enrichFor(config(), "cmp-envaaaa1", testSpaceID, "env-aaaa1111")
	b := env.enrichFor(config(), "cmp-envbbbb2", testSpaceID, "env-bbbb2222")
	shared := env.enrichFor(config(), "cmp-spacecc3", testSpaceID, "")
	otherSpace := env.enrichFor(config(), "cmp-otherdd4", "space-zz99yy88", "env-cccc3333")
	for _, c := range []map[string]any{a, b, shared, otherSpace} {
		resp := asResponse(t, must(t)(env.plugin.Create(ctx, c)))
		require.True(t, resp.Success)
	}

	items := env.listInstances(t, testNamespace)
	require.Len(t, items, 3)
	otherItems := env.listInstances(t, "bkenv-sbx-space-zz99yy88")
	require.Len(t, otherItems, 1)
	require.Equal(t, "space-zz99yy88", otherItems[0].GetLabels()[labelSpaceID])
	envByComponent := map[string]string{}
	spaceByComponent := map[string]string{}
	for i := range items {
		labels := items[i].GetLabels()
		envByComponent[labels[labelComponentID]] = labels[labelEnvID]
		spaceByComponent[labels[labelComponentID]] = labels[labelSpaceID]
	}
	require.Equal(t, map[string]string{
		"cmp-envaaaa1": "env-aaaa1111",
		"cmp-envbbbb2": "env-bbbb2222",
		"cmp-spacecc3": "",
	}, envByComponent, "空间级组件不打环境标签")
	require.Equal(t, map[string]string{
		"cmp-envaaaa1": testSpaceID,
		"cmp-envbbbb2": testSpaceID,
		"cmp-spacecc3": testSpaceID,
	}, spaceByComponent)

	// 删除环境 A 的组件：只删自己的实例
	_, err := env.plugin.Delete(ctx, env.enrichFor(config(), "cmp-envaaaa1", testSpaceID, "env-aaaa1111"))
	require.NoError(t, err)
	require.Len(t, env.listInstances(t, testNamespace), 2)
}

func TestHelpers(t *testing.T) {
	size, err := reservedDiskSize("200Gi", 0.1)
	require.NoError(t, err)
	require.Equal(t, "220Gi", size)
	size, err = reservedDiskSize("30Gi", 0.1)
	require.NoError(t, err)
	require.Equal(t, "33Gi", size)
	_, err = reservedDiskSize("bad", 0.1)
	require.Error(t, err)

	nfs, err := parseNFS(" 198.51.100.17:/w01anzue ")
	require.NoError(t, err)
	require.Equal(t, nfsTarget{Server: "198.51.100.17", Path: "/w01anzue"}, nfs)
	for _, bad := range []string{"", "9.1.1.1", "9.1.1.1:relative", ":/x", "a b:/x"} {
		_, err := parseNFS(bad)
		require.Error(t, err, bad)
	}

	require.Equal(t, "env-p3q8n5yz", sanitizeName(" ENV_p3q8n5yz "))
	require.Equal(t, "sbx-game-svr-j4w6r1cd-0", instanceName("game_svr", "cmp-j4w6r1cd", 0))
	require.Equal(t, "sbx-j4w6r1cd-0", instanceName("", "cmp-j4w6r1cd", 0))
	longName := instanceName("very-long-component-name-exceeding-limit", "cmp-1234567890abcdef12345", 0)
	require.LessOrEqual(t, len(dataPVCName(longName, "12345678901234567890")), 63)
}

func must(t *testing.T) func(any, error) any {
	t.Helper()
	return func(v any, err error) any {
		t.Helper()
		require.NoError(t, err)
		return v
	}
}
