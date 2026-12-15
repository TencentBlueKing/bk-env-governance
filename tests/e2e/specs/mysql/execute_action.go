// Package mysql contains E2E coverage for the MySQL platform plugin.
package mysql

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	platformplugin "github.com/Tencent/bk-env-governance/internal/platformplugin"
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	pluginregistry "github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	mysqlplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/mysql"
)

type fakeMySQLClientFactory struct {
	client kubernetes.Interface
	err    error
}

func (f *fakeMySQLClientFactory) GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.client, nil
}

func newMySQLHandlerWithFakeClient(
	t testctx.T,
	objs ...runtime.Object,
) (*platformplugin.Handler, kubernetes.Interface) {
	t.Helper()

	pluginregistry.Clear()
	t.Cleanup(pluginregistry.Clear)

	client := fake.NewClientset(objs...)
	factory := &fakeMySQLClientFactory{client: client}
	pluginregistry.Register(mysqlplugin.New(factory, zap.NewNop()))

	handler := platformplugin.NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{
			Name:    "platform-plugin",
			Type:    "custom",
			Version: "v1.0.0",
		},
	}, zap.NewNop())

	return handler, client
}

func executeMySQLAction(
	t testctx.T,
	handler *platformplugin.Handler,
	action string,
	config map[string]interface{},
) *pb.ActionResponse {
	t.Helper()

	inputParams, err := structpb.NewStruct(config)
	require.NoError(t, err)

	resp, err := handler.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  action,
		ComponentId: "cmp-mysql-e2e",
		InputParams: inputParams,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	return resp
}

func int32Ptr(v int32) *int32 {
	return &v
}

// TestMySQL_ExecuteAction_Lifecycle_WithFakeClient 验证 MySQL 插件完整生命周期：
// create → get → health_check → delete
func TestMySQL_ExecuteAction_Lifecycle_WithFakeClient(t testctx.T) {
	handler, client := newMySQLHandlerWithFakeClient(t)

	// ── Create ──────────────────────────────────────────────────────────────
	createResp := executeMySQLAction(t, handler, "create", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
		"username":       "appuser",
		"password":       "secret",
		"database":       "appdb",
		"storage_size":   "20Gi",
		"image":          "mysql:8.0",
	})
	require.True(t, createResp.Success)
	assert.False(t, createResp.ComponentReady) // Progressing（fake client 无法就绪）
	assert.Equal(t, "Progressing", createResp.ComponentPhase)
	assert.Equal(t, "mysql", createResp.Output.Fields["service_name"].GetStringValue())
	assert.Equal(t, "mysql.default.svc.cluster.local", createResp.Output.Fields["service_dns"].GetStringValue())
	assert.Equal(t, "mysql.default.svc.cluster.local", createResp.Output.Fields["host"].GetStringValue())

	// 验证 K8S 资源已创建
	svc, err := client.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, corev1.ClusterIPNone, svc.Spec.ClusterIP)
	assert.True(t, svc.Spec.PublishNotReadyAddresses)
	require.Len(t, svc.Spec.Ports, 1)
	assert.Equal(t, int32(3306), svc.Spec.Ports[0].Port)
	assert.Equal(t, "bk-env-governance", svc.Annotations["bkenv.tencent.com/managed-by"])

	sts, err := client.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, sts.Spec.Replicas)
	assert.Equal(t, int32(1), *sts.Spec.Replicas)
	assert.Equal(t, "bk-env-governance", sts.Annotations["bkenv.tencent.com/managed-by"])
	require.NotNil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
	assert.Equal(
		t,
		appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenDeleted,
	)
	require.Len(t, sts.Spec.VolumeClaimTemplates, 1)
	assert.Equal(t, "mysql-data", sts.Spec.VolumeClaimTemplates[0].Name)

	// 验证环境变量注入
	container := sts.Spec.Template.Spec.Containers[0]
	envMap := make(map[string]string)
	for _, e := range container.Env {
		envMap[e.Name] = e.Value
	}
	assert.Equal(t, "secret", envMap["MYSQL_ROOT_PASSWORD"])
	assert.Equal(t, "appuser", envMap["MYSQL_USER"])
	assert.Equal(t, "secret", envMap["MYSQL_PASSWORD"])
	assert.Equal(t, "appdb", envMap["MYSQL_DATABASE"])

	// 模拟 PVC（VolumeClaimTemplates 在 fake client 中不自动创建）
	_, err = client.CoreV1().PersistentVolumeClaims("default").Create(context.Background(), &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql-data-mysql-0",
			Namespace: "default",
			Labels: map[string]string{
				"app":            "mysql",
				"component-type": "mysql",
			},
			Annotations: map[string]string{
				"bkenv.tencent.com/managed-by": "bk-env-governance",
			},
		},
	}, metav1.CreateOptions{})
	require.NoError(t, err)

	// 模拟 StatefulSet 就绪
	sts.Status.Replicas = 1
	sts.Status.ReadyReplicas = 1
	_, err = client.AppsV1().StatefulSets("default").UpdateStatus(context.Background(), sts, metav1.UpdateOptions{})
	require.NoError(t, err)

	// ── Get ─────────────────────────────────────────────────────────────────
	getResp := executeMySQLAction(t, handler, "get", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	})
	require.True(t, getResp.Success)
	assert.True(t, getResp.ComponentReady)
	assert.Equal(t, "Ready", getResp.ComponentPhase)
	assert.Equal(t, "default", getResp.Output.Fields["namespace"].GetStringValue())
	assert.Equal(t, "mysql.default.svc.cluster.local", getResp.Output.Fields["service_dns"].GetStringValue())
	assert.Equal(t, "mysql.default.svc.cluster.local", getResp.Output.Fields["host"].GetStringValue())

	// ── HealthCheck ──────────────────────────────────────────────────────────
	healthResp := executeMySQLAction(t, handler, "health_check", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	})
	require.True(t, healthResp.Success)
	assert.True(t, healthResp.ComponentReady)
	assert.Equal(t, "healthy", healthResp.ComponentPhase)

	// ── Delete ──────────────────────────────────────────────────────────────
	deleteResp := executeMySQLAction(t, handler, "delete", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	})
	require.True(t, deleteResp.Success)

	_, err = client.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.Error(t, err, "Service should be deleted")
	_, err = client.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.Error(t, err, "StatefulSet should be deleted")
}

// TestMySQL_ExecuteAction_Create_MissingRequiredFields 验证缺少必填字段时返回 VALIDATION_ERROR
func TestMySQL_ExecuteAction_Create_MissingRequiredFields(t testctx.T) {
	handler, _ := newMySQLHandlerWithFakeClient(t)

	tests := []struct {
		name   string
		config map[string]interface{}
		field  string
	}{
		{
			name: "missing username",
			config: map[string]interface{}{
				"component_type": "mysql",
				"cluster_id":     "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"password": "pass", "database": "db", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "username",
		},
		{
			name: "missing password",
			config: map[string]interface{}{
				"component_type": "mysql",
				"cluster_id":     "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "database": "db", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "password",
		},
		{
			name: "missing database",
			config: map[string]interface{}{
				"component_type": "mysql",
				"cluster_id":     "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "password": "pass", "storage_size": "10Gi", "image": "mysql:8.0",
			},
			field: "database",
		},
		{
			name: "missing image",
			config: map[string]interface{}{
				"component_type": "mysql",
				"cluster_id":     "BCS-K8S-00001", "namespace": "default", "name": "mysql",
				"username": "user", "password": "pass", "database": "db", "storage_size": "10Gi",
			},
			field: "image",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t testctx.T) {
			resp := executeMySQLAction(t, handler, "create", tt.config)
			assert.False(t, resp.Success)
			assert.Equal(t, "VALIDATION_ERROR", resp.ErrorCode)
			assert.Contains(t, resp.ErrorMessage, tt.field)
		})
	}
}

// TestMySQL_ExecuteAction_Create_InvalidName 验证不合法的实例名称返回 VALIDATION_ERROR
func TestMySQL_ExecuteAction_Create_InvalidName(t testctx.T) {
	handler, _ := newMySQLHandlerWithFakeClient(t)

	resp := executeMySQLAction(t, handler, "create", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "MySQL_Invalid",
		"username":       "user",
		"password":       "pass",
		"database":       "db",
		"storage_size":   "10Gi",
		"image":          "mysql:8.0",
	})

	assert.False(t, resp.Success)
	assert.Equal(t, "VALIDATION_ERROR", resp.ErrorCode)
}

// TestMySQL_ExecuteAction_Create_CustomPort 验证自定义端口被正确使用
func TestMySQL_ExecuteAction_Create_CustomPort(t testctx.T) {
	handler, client := newMySQLHandlerWithFakeClient(t)

	resp := executeMySQLAction(t, handler, "create", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
		"username":       "user",
		"password":       "pass",
		"database":       "db",
		"port":           3307,
		"storage_size":   "10Gi",
		"image":          "mysql:8.0",
	})

	require.True(t, resp.Success)
	assert.Equal(t, float64(3307), resp.Output.Fields["port"].GetNumberValue())

	svc, err := client.CoreV1().Services("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, int32(3307), svc.Spec.Ports[0].Port)
}

// TestMySQL_ExecuteAction_HealthCheck_Unhealthy 验证副本未就绪时 health_check 返回 unhealthy
func TestMySQL_ExecuteAction_HealthCheck_Unhealthy(t testctx.T) {
	handler, _ := newMySQLHandlerWithFakeClient(t, &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "mysql",
			Namespace:   "default",
			Annotations: map[string]string{"bkenv.tencent.com/managed-by": "bk-env-governance"},
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas: int32Ptr(1),
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}},
			},
		},
		Status: appsv1.StatefulSetStatus{
			Replicas:      1,
			ReadyReplicas: 0, // 未就绪
		},
	})

	resp := executeMySQLAction(t, handler, "health_check", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	})

	assert.False(t, resp.Success)
	assert.False(t, resp.ComponentReady)
	assert.Equal(t, "unhealthy", resp.ComponentPhase)
}

// TestMySQL_ExecuteAction_Create_UnmanagedExistingResource_Rejected 验证已存在的非纳管资源被拒绝
func TestMySQL_ExecuteAction_Create_UnmanagedExistingResource_Rejected(t testctx.T) {
	unmanagedSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 bkenv annotation
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Ports:     []corev1.ServicePort{{Name: "mysql", Port: 3306}},
		},
	}
	handler, _ := newMySQLHandlerWithFakeClient(t, unmanagedSvc)

	resp := executeMySQLAction(t, handler, "create", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
		"username":       "user",
		"password":       "pass",
		"database":       "db",
		"storage_size":   "10Gi",
		"image":          "mysql:8.0",
	})

	assert.False(t, resp.Success)
	assert.Equal(t, "RESOURCE_NOT_OWNED", resp.ErrorCode)
}

// TestMySQL_ExecuteAction_Delete_UnmanagedResource_Skipped 验证非纳管资源在 delete 时被静默跳过
func TestMySQL_ExecuteAction_Delete_UnmanagedResource_Skipped(t testctx.T) {
	unmanagedSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mysql",
			Namespace: "default",
			// 无 bkenv annotation
		},
		Spec: appsv1.StatefulSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "mysql"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "mysql"}},
			},
		},
	}
	handler, client := newMySQLHandlerWithFakeClient(t, unmanagedSts)

	resp := executeMySQLAction(t, handler, "delete", map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	})

	// delete 成功（静默跳过）
	require.True(t, resp.Success)

	// StatefulSet 未被删除
	_, err := client.AppsV1().StatefulSets("default").Get(context.Background(), "mysql", metav1.GetOptions{})
	require.NoError(t, err, "unmanaged StatefulSet should NOT have been deleted")
}

// TestMySQL_ExecuteAction_Delete_Idempotent 验证 delete 幂等性：重复调用不报错
func TestMySQL_ExecuteAction_Delete_Idempotent(t testctx.T) {
	handler, _ := newMySQLHandlerWithFakeClient(t)

	deleteConfig := map[string]interface{}{
		"component_type": "mysql",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "mysql",
	}

	resp1 := executeMySQLAction(t, handler, "delete", deleteConfig)
	require.True(t, resp1.Success)

	resp2 := executeMySQLAction(t, handler, "delete", deleteConfig)
	require.True(t, resp2.Success)
}
