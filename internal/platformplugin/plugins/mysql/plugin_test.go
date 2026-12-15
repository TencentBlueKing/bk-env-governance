// Package mysql provides package functionality.
package mysql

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

// mockClientFactory 测试用 K8S 客户端工厂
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

// ==================== 基础测试 ====================

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	// 测试场景：创建插件实例应返回有效的插件对象
	factory := newMockClientFactory()
	logger := testLogger()

	p := New(factory, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeMySQL, p.ComponentType())
}

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	// 测试场景：模板元信息应正确
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()

	assert.Equal(t, "mysql", tmpl.Name)
	assert.Equal(t, "MySQL 容器版", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeMySQL), tmpl.ComponentType)
	assert.Equal(t, plugin.CategoryDatabase, tmpl.Category)
	assert.Equal(t, "v2.0.4", tmpl.Version)
	assert.Equal(t, "component", tmpl.Layer)
}

func TestTemplate_ShouldHaveNoTypeDependencies(t *testing.T) {
	// 测试场景：组件类型依赖约束已移除
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()

	// ComponentTypeDependencies 已移除
	assert.NotNil(t, tmpl)
}

func TestTemplate_ShouldSupportManagedOnly(t *testing.T) {
	// 测试场景：模板仅支持 managed 实例类型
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

func TestTemplate_ShouldExposeExpectedCreateSchema(t *testing.T) {
	// 测试场景：创建 Schema 应包含必须字段
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	lifecycle := p.Template().InstanceTypes[types.InstanceTypeManaged].Lifecycle
	createSchema := lifecycle.Create.InputSchema

	createRequired := createSchema["required"].([]string)
	assert.ElementsMatch(
		t,
		[]string{
			"cluster_id",
			"namespace",
			"name",
			"username",
			"password",
			"database",
			"storage_size",
			"image",
		},
		createRequired,
	)

	createProps := createSchema["properties"].(map[string]interface{})
	assert.Contains(t, createProps, "architecture")
	assert.Contains(t, createProps, "port")
	assert.Contains(t, createProps, "resources")
}

// ==================== Create 测试 ====================

func TestCreate_WithValidConfig_ShouldCreateServiceAndStatefulSet(t *testing.T) {
	// 测试场景：使用合法配置创建 MySQL 实例，应成功创建 Service 和 StatefulSet
	// 前置条件：K8S 集群中不存在同名资源
	// 预期结果：创建成功，返回 MySQLOutput 包含正确的连接信息
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "appuser",
		"password":     "secret",
		"database":     "appdb",
		"storage_size": "20Gi",
		"image":        "mysql:8.0",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.MySQLOutput)
	require.True(t, ok)
	assert.Equal(t, "mysql", output.Name)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, "mysql", output.ServiceName)
	assert.Equal(t, "mysql.default.svc.cluster.local", output.ServiceDNS)
	assert.Equal(t, "mysql.default.svc.cluster.local", output.Host)
	assert.Equal(t, int32(3306), output.Port)

	clientset, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	svc, err := clientset.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, corev1.ClusterIPNone, svc.Spec.ClusterIP)
	assert.True(t, svc.Spec.PublishNotReadyAddresses)
	require.Len(t, svc.Spec.Ports, 1)
	assert.Equal(t, int32(3306), svc.Spec.Ports[0].Port)
	assert.Equal(t, bkenvManagedByValue, svc.Annotations[bkenvManagedByAnnotation])

	sts, err := clientset.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, sts.Spec.Replicas)
	assert.Equal(t, int32(1), *sts.Spec.Replicas)
	assert.Equal(t, appsv1.RollingUpdateStatefulSetStrategyType, sts.Spec.UpdateStrategy.Type)
	assert.Equal(t, "mysql", sts.Spec.ServiceName)
	assert.Equal(t, bkenvManagedByValue, sts.Annotations[bkenvManagedByAnnotation])
	require.NotNil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
	assert.Equal(
		t,
		appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenDeleted,
	)
	require.Len(t, sts.Spec.VolumeClaimTemplates, 1)
	assert.Equal(t, mysqlVolumeName, sts.Spec.VolumeClaimTemplates[0].Name)
	assert.Equal(t, "20Gi", sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String())
}

func TestCreate_WithCustomPort_ShouldUseSpecifiedPort(t *testing.T) {
	// 测试场景：配置自定义端口时，Service 和输出应使用指定端口
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"port":         3307,
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output := result.(*types.MySQLOutput)
	assert.Equal(t, "mysql.default.svc.cluster.local", output.Host)
	assert.Equal(t, int32(3307), output.Port)

	clientset, _ := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	svc, err := clientset.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, int32(3307), svc.Spec.Ports[0].Port)
}

func TestCreate_WithMysqlEnvVars_ShouldInjectCredentials(t *testing.T) {
	// 测试场景：创建时应将用户名、密码、数据库名注入为容器环境变量
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "myuser",
		"password":     "mypassword",
		"database":     "mydb",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	}

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	clientset, _ := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	sts, err := clientset.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)

	container := sts.Spec.Template.Spec.Containers[0]
	envMap := make(map[string]string)
	for _, e := range container.Env {
		envMap[e.Name] = e.Value
	}

	assert.Equal(t, "mypassword", envMap["MYSQL_ROOT_PASSWORD"])
	assert.Equal(t, "myuser", envMap["MYSQL_USER"])
	assert.Equal(t, "mypassword", envMap["MYSQL_PASSWORD"])
	assert.Equal(t, "mydb", envMap["MYSQL_DATABASE"])
}

func TestCreate_WithVolumeMount_ShouldMountToVarLibMysql(t *testing.T) {
	// 测试场景：数据卷应挂载到 /var/lib/mysql
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	}

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	clientset, _ := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	sts, err := clientset.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)

	container := sts.Spec.Template.Spec.Containers[0]
	require.Len(t, container.VolumeMounts, 1)
	assert.Equal(t, mysqlVolumeName, container.VolumeMounts[0].Name)
	assert.Equal(t, mysqlDataMountPath, container.VolumeMounts[0].MountPath)
}

func TestCreate_AlreadyExists_ManagedByBkenv_ShouldUpdateAndSucceed(t *testing.T) {
	// 测试场景：资源已存在且由 bkenv 纳管时，应执行更新操作
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	client := fake.NewClientset(
		newMysqlService("mysql", "default", 3306),
		newMysqlStatefulSet("mysql", "default", replicas, replicas, "mysql:8.0", "10Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "newpass",
		"database":     "db",
		"storage_size": "20Gi",
		"image":        "mysql:8.4",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.MySQLOutput)
	require.True(t, ok)
	assert.Equal(t, "mysql", output.Name)
}

func TestCreate_WithUnmanagedExistingService_ShouldFail(t *testing.T) {
	// 测试场景：已存在的 Service 不由 bkenv 纳管时，Create 应返回 ResourceNotOwned 错误
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			Labels:    map[string]string{"app": "mysql"},
			// 故意不加 bkenv annotation
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "mysql", Port: 3306}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestCreate_WithUnmanagedExistingStatefulSet_ShouldFail(t *testing.T) {
	// 测试场景：Service 存在且由 bkenv 纳管，但 StatefulSet 不由 bkenv 纳管时，应返回错误
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			Labels:    map[string]string{"app": "mysql"},
			// 故意不加 bkenv annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "mysql",
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}}},
		},
	}
	client := fake.NewClientset(newMysqlService("mysql", "default", 3306), unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestCreate_MissingRequiredFields_ShouldFail(t *testing.T) {
	// 测试场景：缺少必须字段时，Create 应返回 ValidationError
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tests := []struct {
		name   string
		config map[string]interface{}
		field  string
	}{
		{
			name: "missing username",
			config: map[string]interface{}{
				"cluster_id": "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"password": "pass", "database": "db", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "username",
		},
		{
			name: "missing password",
			config: map[string]interface{}{
				"cluster_id": "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "database": "db", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "password",
		},
		{
			name: "missing database",
			config: map[string]interface{}{
				"cluster_id": "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "password": "pass", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "database",
		},
		{
			name: "missing image",
			config: map[string]interface{}{
				"cluster_id": "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "password": "pass", "database": "db", "storage_size": "10Gi",
			},
			field: "image",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.Create(context.Background(), tt.config)
			assert.Nil(t, result)
			require.Error(t, err)
			pluginErr, ok := err.(*types.PluginError)
			require.True(t, ok)
			assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
		})
	}
}

func TestCreate_WithInvalidName_ShouldFail(t *testing.T) {
	// 测试场景：实例名称不符合 DNS-1123 时，应返回 ValidationError
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "MySQL_Invalid",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestCreate_WithClientFactoryError_ShouldFail(t *testing.T) {
	// 测试场景：K8S 客户端不可达时，Create 应返回错误
	factory := newMockClientFactory()
	factory.err = fmt.Errorf("cluster unreachable")
	logger := testLogger()
	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"name":         "mysql",
		"username":     "user",
		"password":     "pass",
		"database":     "db",
		"storage_size": "10Gi",
		"image":        "mysql:8.0",
	})

	assert.Nil(t, result)
	assert.Error(t, err)
}

// ==================== Get 测试 ====================

func TestGet_WithExistingResources_ShouldReturnOutput(t *testing.T) {
	// 测试场景：资源存在且由 bkenv 纳管时，Get 应返回正确的输出
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	client := fake.NewClientset(
		newMysqlService("mysql", "default", 3306),
		newMysqlStatefulSet("mysql", "default", replicas, replicas, "mysql:8.0", "20Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	output := result.(*types.MySQLOutput)
	assert.Equal(t, "mysql", output.Name)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, "mysql.default.svc.cluster.local", output.ServiceDNS)
	assert.Equal(t, int32(1), output.Replicas)
	assert.Equal(t, int32(1), output.ReadyReplicas)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "Ready", output.Status.Phase)
}

func TestGet_WithNonExistentResources_ShouldFail(t *testing.T) {
	// 测试场景：资源不存在时，Get 应返回 ResourceNotFound 错误
	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotFound, pluginErr.Code)
}

func TestGet_WithUnmanagedService_ShouldFail(t *testing.T) {
	// 测试场景：Service 不由 bkenv 纳管时，Get 应返回 ResourceNotOwned 错误
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "mysql", Port: 3306}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestGet_WithUnmanagedStatefulSet_ShouldFail(t *testing.T) {
	// 测试场景：StatefulSet 不由 bkenv 纳管时，Get 应返回 ResourceNotOwned 错误
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "mysql",
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}}},
		},
		Status: appsv1.StatefulSetStatus{Replicas: replicas, ReadyReplicas: replicas},
	}
	client := fake.NewClientset(newMysqlService("mysql", "default", 3306), unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

// ==================== Delete 测试 ====================

func TestDelete_ShouldRemoveStatefulSetAndService(t *testing.T) {
	// 测试场景：资源由 bkenv 纳管时，Delete 应删除 StatefulSet 和 Service
	// 预期结果：StatefulSet、Service 被删除，重复调用不报错
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	client := fake.NewClientset(
		newMysqlService("mysql", "default", 3306),
		newMysqlStatefulSet("mysql", "default", replicas, replicas, "mysql:8.0", "20Gi"),
		newMysqlPVC("default", "mysql-data-mysql-0", "mysql"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	_, err = client.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	assert.Error(t, err, "StatefulSet should be deleted")
	_, err = client.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	assert.Error(t, err, "Service should be deleted")

	// 幂等：重复调用不报错
	_, err = p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})
	require.NoError(t, err)
}

func TestDelete_WithUnmanagedStatefulSet_ShouldSkipAndNotFail(t *testing.T) {
	// 测试场景：StatefulSet 不由 bkenv 纳管时，Delete 应静默跳过，不删除，也不报错
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "mysql",
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}}},
		},
	}
	client := fake.NewClientset(unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	// StatefulSet 未被删除
	_, getErr := client.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged StatefulSet should NOT have been deleted")
}

func TestDelete_WithUnmanagedService_ShouldSkipAndNotFail(t *testing.T) {
	// 测试场景：Service 不由 bkenv 纳管时，Delete 应静默跳过，不删除，也不报错
	factory := newMockClientFactory()
	logger := testLogger()

	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 annotation
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "mysql", Port: 3306}},
		},
	}
	client := fake.NewClientset(unmanagedSvc)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	// Service 未被删除
	_, getErr := client.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged Service should NOT have been deleted")
}

// ==================== HealthCheck 测试 ====================

func TestHealthCheck_WhenReadyReplicasMatch_ShouldBeHealthy(t *testing.T) {
	// 测试场景：就绪副本数等于期望副本数时，健康检查应返回 healthy
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	client := fake.NewClientset(
		newMysqlStatefulSet("mysql", "default", replicas, replicas, "mysql:8.0", "20Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Equal(t, "1", result.Details["ready_replicas"])
	assert.Equal(t, "1", result.Details["replicas"])
}

func TestHealthCheck_WhenNoReadyReplicas_ShouldBeUnhealthy(t *testing.T) {
	// 测试场景：没有就绪副本时，健康检查应返回 unhealthy
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	client := fake.NewClientset(
		newMysqlStatefulSet("mysql", "default", replicas, 0, "mysql:8.0", "20Gi"),
	)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Equal(t, "0", result.Details["ready_replicas"])
	assert.Equal(t, "1", result.Details["replicas"])
}

func TestHealthCheck_WithUnmanagedStatefulSet_ShouldBeUnhealthy(t *testing.T) {
	// 测试场景：StatefulSet 不由 bkenv 纳管时，健康检查应返回 unhealthy
	factory := newMockClientFactory()
	logger := testLogger()

	replicas := int32(1)
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 annotation
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "mysql",
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template:    corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}}},
		},
		Status: appsv1.StatefulSetStatus{Replicas: replicas, ReadyReplicas: replicas},
	}
	client := fake.NewClientset(unmanagedSts)
	factory.SetClient("BCS-K8S-00001", client)
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

func TestHealthCheck_WithClientFactoryError_ShouldBeUnhealthy(t *testing.T) {
	// 测试场景：K8S 客户端不可达时，健康检查应返回 unhealthy
	factory := newMockClientFactory()
	factory.err = fmt.Errorf("cluster unreachable")
	logger := testLogger()
	p := New(factory, logger)

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"namespace":  "default",
		"name":       "mysql",
	})

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

// ==================== 测试辅助函数 ====================

func newMysqlService(name, namespace string, port int32) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":               name,
				mysqlComponentLabel: string(types.ComponentTypeMySQL),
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
				{Name: "mysql", Port: port},
			},
		},
	}
}

func newMysqlStatefulSet(
	name, namespace string,
	replicas, readyReplicas int32,
	image, storageSize string,
) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":               name,
				mysqlComponentLabel: string(types.ComponentTypeMySQL),
			},
			Annotations: map[string]string{
				bkenvManagedByAnnotation: bkenvManagedByValue,
			},
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: name,
			Replicas:    &replicas,
			UpdateStrategy: appsv1.StatefulSetUpdateStrategy{
				Type: appsv1.RollingUpdateStatefulSetStrategyType,
			},
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"app": name},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app":               name,
						mysqlComponentLabel: string(types.ComponentTypeMySQL),
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{Name: "mysql", Image: image},
					},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name: mysqlVolumeName,
						Labels: map[string]string{
							"app":               name,
							mysqlComponentLabel: string(types.ComponentTypeMySQL),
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

func newMysqlPVC(namespace, name, app string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				"app":               app,
				mysqlComponentLabel: string(types.ComponentTypeMySQL),
			},
			Annotations: map[string]string{
				bkenvManagedByAnnotation: bkenvManagedByValue,
			},
		},
	}
}
