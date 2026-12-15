// Package etcd provides package functionality.
package etcd

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type mockClientFactory struct {
	clients map[string]kubernetes.Interface
	err     error
}

func newMockClientFactory() *mockClientFactory {
	return &mockClientFactory{
		clients: make(map[string]kubernetes.Interface),
	}
}

func (m *mockClientFactory) GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error) {
	if m.err != nil {
		return nil, m.err
	}
	if client, ok := m.clients[clusterID]; ok {
		return client, nil
	}
	client := fake.NewClientset()
	m.clients[clusterID] = client
	return client, nil
}

func (m *mockClientFactory) SetClient(clusterID string, client kubernetes.Interface) {
	m.clients[clusterID] = client
}

func testLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	p := New(factory, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeEtcd, p.ComponentType())
}

func TestNew_ShouldImplementPluginInterface(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	var _ = New(factory, logger)
}

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()

	assert.Equal(t, "etcd", tmpl.Name)
	assert.Equal(t, "Etcd 集群", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeEtcd), tmpl.ComponentType)
	assert.Equal(t, plugin.CategoryMiddleware, tmpl.Category)
	assert.Equal(t, "v1.0.4", tmpl.Version)
	assert.Equal(t, "component", tmpl.Layer)
}

func TestTemplate_ShouldHaveNoTypeDependencies(t *testing.T) {
	// 测试场景：组件类型依赖约束已移除
	// 预期结果：模板正常创建，不再有类型约束限制

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()

	// ComponentTypeDependencies 已移除
	assert.NotNil(t, tmpl)
}

func TestTemplate_ShouldSupportManagedOnly(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()
	assert.NotNil(t, tmpl.InstanceTypes[types.InstanceTypeManaged])
	assert.Nil(t, tmpl.InstanceTypes[types.InstanceTypeImported])
	assert.Nil(t, tmpl.InstanceTypes[types.InstanceTypeDerived])

	caps := p.Capabilities()
	assert.Contains(t, caps.SupportedInstanceTypes, "managed")
	assert.NotContains(t, caps.SupportedInstanceTypes, "imported")
	assert.NotContains(t, caps.SupportedInstanceTypes, "derived")
}

func TestTemplate_ShouldExposeExpectedSchemas(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	lifecycle := p.Template().InstanceTypes[types.InstanceTypeManaged].Lifecycle
	createSchema := lifecycle.Create.InputSchema
	getSchema := lifecycle.Get.InputSchema
	outputSchema := lifecycle.Create.OutputSchema

	createRequired := createSchema["required"].([]string)
	assert.ElementsMatch(
		t,
		[]string{"cluster_id", "namespace", "name", "replicas", "storage_size", "image"},
		createRequired,
	)

	createProps := createSchema["properties"].(map[string]interface{})
	assert.Contains(t, createProps, "resources")

	getRequired := getSchema["required"].([]string)
	assert.ElementsMatch(t, []string{"cluster_id", "namespace", "name"}, getRequired)

	outputProps := outputSchema["properties"].(map[string]interface{})
	assert.Contains(t, outputProps, "service_name")
	assert.Contains(t, outputProps, "headless_service_dns")
	assert.Contains(t, outputProps, "member_endpoints")
	assert.Contains(t, outputProps, "status")
}

func TestTemplate_ShouldAlignResourceSchemaWithEtcdTemplate(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	createSchema := p.Template().InstanceTypes[types.InstanceTypeManaged].Lifecycle.Create.InputSchema
	createProps := createSchema["properties"].(map[string]interface{})
	resources := createProps["resources"].(map[string]interface{})

	assert.Equal(t, "资源配置", resources["title"])
	assert.Equal(t, "容器资源配置（requests/limits），仅创建时生效", resources["description"])

	resourceProps := resources["properties"].(map[string]interface{})
	requests := resourceProps["requests"].(map[string]interface{})
	limits := resourceProps["limits"].(map[string]interface{})

	assert.Equal(t, "资源请求", requests["title"])
	assert.Equal(t, "资源限制", limits["title"])

	requestCPU := requests["properties"].(map[string]interface{})["cpu"].(map[string]interface{})
	requestMemory := requests["properties"].(map[string]interface{})["memory"].(map[string]interface{})
	limitCPU := limits["properties"].(map[string]interface{})["cpu"].(map[string]interface{})
	limitMemory := limits["properties"].(map[string]interface{})["memory"].(map[string]interface{})

	assert.Equal(t, "CPU 请求", requestCPU["title"])
	assert.Equal(t, "内存请求", requestMemory["title"])
	assert.Equal(t, "CPU 限制", limitCPU["title"])
	assert.Equal(t, "内存限制", limitMemory["title"])

	assert.Equal(t, "如 100m", requestCPU["ui:component"].(map[string]interface{})["placeholder"])
	assert.Equal(t, "如 128Mi", requestMemory["ui:component"].(map[string]interface{})["placeholder"])
	assert.Equal(t, "如 500m", limitCPU["ui:component"].(map[string]interface{})["placeholder"])
	assert.Equal(t, "如 256Mi", limitMemory["ui:component"].(map[string]interface{})["placeholder"])

	assert.Len(t, requestCPU["ui:rules"].([]interface{}), 1)
	assert.Len(t, requestMemory["ui:rules"].([]interface{}), 1)
	assert.Len(t, limitCPU["ui:rules"].([]interface{}), 1)
	assert.Len(t, limitMemory["ui:rules"].([]interface{}), 1)
}

func TestCreate_WithValidConfig_ShouldCreateServiceAndStatefulSet(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
		"resources": map[string]interface{}{
			"requests": map[string]interface{}{
				"cpu":    "100m",
				"memory": "128Mi",
			},
			"limits": map[string]interface{}{
				"cpu":    "500m",
				"memory": "512Mi",
			},
		},
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.EtcdOutput)
	require.True(t, ok)
	assert.Equal(t, "etcd", output.Name)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, "etcd", output.ServiceName)
	assert.Equal(t, "etcd.default.svc.cluster.local", output.HeadlessServiceDNS)
	assert.Len(t, output.MemberEndpoints, 3)

	clientset, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	svc, err := clientset.CoreV1().Services("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, corev1.ClusterIPNone, svc.Spec.ClusterIP)
	assert.True(t, svc.Spec.PublishNotReadyAddresses)
	require.Len(t, svc.Spec.Ports, 3)
	assert.Equal(t, int32(2379), svc.Spec.Ports[0].Port)
	assert.Equal(t, int32(2380), svc.Spec.Ports[1].Port)
	assert.Equal(t, int32(8080), svc.Spec.Ports[2].Port)

	sts, err := clientset.AppsV1().StatefulSets("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, sts.Spec.Replicas)
	assert.Equal(t, int32(3), *sts.Spec.Replicas)
	assert.Equal(t, appsv1.ParallelPodManagement, sts.Spec.PodManagementPolicy)
	assert.Equal(t, appsv1.RollingUpdateStatefulSetStrategyType, sts.Spec.UpdateStrategy.Type)
	assert.Equal(t, "etcd", sts.Spec.ServiceName)
	require.NotNil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
	assert.Equal(
		t,
		appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenDeleted,
	)
	require.Len(t, sts.Spec.VolumeClaimTemplates, 1)
	assert.Equal(t, "etcd-data", sts.Spec.VolumeClaimTemplates[0].Name)
	assert.Equal(t, "1Gi", sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String())

	container := sts.Spec.Template.Spec.Containers[0]
	assert.Equal(t, "etcd", container.Name)
	assert.Equal(t, "quay.io/coreos/etcd:v3.6.0", container.Image)
	assert.Contains(t, container.Args, "--data-dir=/data")
	assert.Contains(t, container.Args, "--initial-cluster-state=new")
}

func TestCreate_ShouldUseDefaults(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output := result.(*types.EtcdOutput)
	assert.Equal(t, int32(3), output.Replicas)
	assert.Equal(t, int32(0), output.ReadyReplicas)
	assert.Equal(t, int32(2379), output.ClientPort)
	assert.Equal(t, int32(2380), output.PeerPort)
	assert.Equal(t, int32(8080), output.MetricsPort)
	assert.False(t, output.Status.Ready)
}

func TestCreate_WithInvalidReplicas_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     2,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestCreate_WithInvalidName_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "Etcd_Invalid",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestCreate_AlreadyExists_ShouldUpdateAndSucceed(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, replicas, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.EtcdOutput)
	require.True(t, ok)
	assert.Equal(t, "etcd", output.Name)
	assert.Equal(t, "default", output.Namespace)
}

func TestCreate_ServiceExistsStatefulSetAbsent_ShouldSucceed(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.EtcdOutput)
	require.True(t, ok)
	assert.Equal(t, "etcd", output.Name)
}

func TestGet_WithExistingResources_ShouldReturnOutput(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, replicas, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	require.NoError(t, err)
	output := result.(*types.EtcdOutput)
	assert.Equal(t, int32(3), output.Replicas)
	assert.Equal(t, int32(3), output.ReadyReplicas)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "Ready", output.Status.Phase)
	assert.Equal(t, "etcd.default.svc.cluster.local", output.HeadlessServiceDNS)
}

func TestHealthCheck_WhenReadyReplicasMatch_ShouldBeHealthy(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, replicas, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Equal(t, "3", result.Details["ready_replicas"])
	assert.Equal(t, "3", result.Details["replicas"])
}

func TestHealthCheck_WhenReadyReplicasInsufficient_ShouldBeUnhealthy(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, 1, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Equal(t, "1", result.Details["ready_replicas"])
	assert.Equal(t, "3", result.Details["replicas"])
}

func TestDelete_ShouldRemoveStatefulSetAndService(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, replicas, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
		newEtcdPVC("default", "etcd-data-etcd-0", "etcd"),
		newEtcdPVC("default", "etcd-data-etcd-1", "etcd"),
		newEtcdPVC("default", "etcd-data-etcd-2", "etcd"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	_, err = client.AppsV1().StatefulSets("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	assert.Error(t, err)
	_, err = client.CoreV1().Services("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	assert.Error(t, err)

	_, err = p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})
	require.NoError(t, err)
}

func newEtcdService(name, namespace string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app": name,
			},
			Annotations: map[string]string{
				bkenvManagedByAnnotation: bkenvManagedByValue,
			},
		},
		Spec: corev1.ServiceSpec{
			ClusterIP:                corev1.ClusterIPNone,
			PublishNotReadyAddresses: true,
			Selector: map[string]string{
				"app": name,
			},
			Ports: []corev1.ServicePort{
				{Name: "etcd-client", Port: 2379},
				{Name: "etcd-server", Port: 2380},
				{Name: "etcd-metrics", Port: 8080},
			},
		},
	}
}

func newEtcdStatefulSet(
	name, namespace string,
	replicas, readyReplicas int32,
	image, storageSize string,
) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":            name,
				"component-type": "etcd",
			},
			Annotations: map[string]string{
				bkenvManagedByAnnotation: bkenvManagedByValue,
			},
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName:         name,
			Replicas:            &replicas,
			PodManagementPolicy: appsv1.ParallelPodManagement,
			UpdateStrategy: appsv1.StatefulSetUpdateStrategy{
				Type: appsv1.RollingUpdateStatefulSetStrategyType,
			},
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app":            name,
						"component-type": "etcd",
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "etcd",
							Image: image,
							Args:  []string{"--data-dir=/data"},
						},
					},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name: "etcd-data",
						Labels: map[string]string{
							"app":            name,
							"component-type": "etcd",
						},
					},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse(storageSize),
							},
						},
					},
				},
			},
		},
		Status: appsv1.StatefulSetStatus{
			Replicas:      replicas,
			ReadyReplicas: readyReplicas,
		},
	}
}

func newEtcdPVC(namespace, name, app string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":            app,
				"component-type": "etcd",
			},
			Annotations: map[string]string{
				bkenvManagedByAnnotation: bkenvManagedByValue,
			},
		},
	}
}

// ---- Annotation 归属校验测试 ----

func TestCreate_WithUnmanagedExistingService_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	// Service 无 bkenv annotation（非 bkenv 创建）
	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
			Labels:    map[string]string{"app": "etcd"},
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "etcd-client", Port: 2379}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestCreate_WithUnmanagedExistingStatefulSet_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	// StatefulSet 无 bkenv annotation（非 bkenv 创建）
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
			Labels:    map[string]string{"app": "etcd", "component-type": "etcd"},
			// 故意不加 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "etcd",
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "etcd"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "etcd"}},
			},
		},
	}
	// Service 带 annotation（已通过 Service 校验），STS 无 annotation
	client := fake.NewClientset(newEtcdService("etcd", "default"), unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestGet_WithUnmanagedService_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "etcd-client", Port: 2379}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestGet_WithUnmanagedStatefulSet_ShouldFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
			// 无 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "etcd",
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "etcd"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "etcd"}}},
		},
		Status: appsv1.StatefulSetStatus{Replicas: replicas, ReadyReplicas: replicas},
	}
	client := fake.NewClientset(newEtcdService("etcd", "default"), unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestDelete_WithUnmanagedStatefulSet_ShouldSkipAndNotFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
			// 无 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "etcd",
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "etcd"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "etcd"}}},
		},
	}
	client := fake.NewClientset(unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	// 不报错
	require.NoError(t, err)
	assert.Nil(t, result)

	// StatefulSet 仍然存在（未被删除）
	_, getErr := client.AppsV1().StatefulSets("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged StatefulSet should NOT have been deleted")
}

func TestDelete_WithUnmanagedService_ShouldSkipAndNotFail(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "etcd",
			Namespace: "default",
			// 无 annotation
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "etcd-client", Port: 2379}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "etcd",
	})

	// 不报错
	require.NoError(t, err)
	assert.Nil(t, result)

	// Service 仍然存在（未被删除）
	_, getErr := client.CoreV1().Services("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged Service should NOT have been deleted")
}

func TestCreate_WithManagedExistingResources_ShouldUpdate(t *testing.T) {
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(3)
	// 资源带有 bkenv annotation（由 bkenv 创建）
	client := fake.NewClientset(
		newEtcdService("etcd", "default"),
		newEtcdStatefulSet("etcd", "default", replicas, replicas, "quay.io/coreos/etcd:v3.6.0", "1Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "2Gi", // 更新存储大小
		"image":        "quay.io/coreos/etcd:v3.6.1",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.EtcdOutput)
	require.True(t, ok)
	assert.Equal(t, "etcd", output.Name)
}

func TestCreate_WithClientFactoryError_ShouldReturnClusterUnreachable(t *testing.T) {
	factory := newMockClientFactory()
	factory.err = fmt.Errorf("boom")
	logger := testLogger()
	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "etcd",
		"replicas":     3,
		"storage_size": "1Gi",
		"image":        "quay.io/coreos/etcd:v3.6.0",
	})

	assert.Nil(t, result)
	assert.Error(t, err)
}
