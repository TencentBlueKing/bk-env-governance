// Package etcd contains E2E coverage for the etcd platform plugin.
package etcd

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
	etcdplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/etcd"
)

type fakeK8SClientFactory struct {
	client kubernetes.Interface
	err    error
}

func (f *fakeK8SClientFactory) GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.client, nil
}

func newEtcdHandlerWithFakeClient(t testctx.T, objs ...runtime.Object) (*platformplugin.Handler, kubernetes.Interface) {
	t.Helper()

	pluginregistry.Clear()
	t.Cleanup(pluginregistry.Clear)

	client := fake.NewClientset(objs...)
	factory := &fakeK8SClientFactory{client: client}
	pluginregistry.Register(etcdplugin.New(factory, zap.NewNop()))

	handler := platformplugin.NewHandler(&pluginconfig.Config{
		Plugin: pluginconfig.PluginInfoConfig{
			Name:    "platform-plugin",
			Type:    "custom",
			Version: "v1.0.0",
		},
	}, zap.NewNop())

	return handler, client
}

func executeEtcdAction(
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
		ComponentId: "cmp-etcd-e2e",
		InputParams: inputParams,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	return resp
}

// TestEtcd_ExecuteAction_Lifecycle_WithFakeClient verifies the etcd action lifecycle.
func TestEtcd_ExecuteAction_Lifecycle_WithFakeClient(t testctx.T) {
	handler, client := newEtcdHandlerWithFakeClient(t)

	createResp := executeEtcdAction(t, handler, "create", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
		"replicas":       3,
		"storage_size":   "1Gi",
		"image":          "quay.io/coreos/etcd:v3.6.0",
	})
	require.True(t, createResp.Success)
	assert.False(t, createResp.ComponentReady)
	assert.Equal(t, "Progressing", createResp.ComponentPhase)
	assert.Equal(t, "etcd", createResp.Output.Fields["service_name"].GetStringValue())

	svc, err := client.CoreV1().Services("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, corev1.ClusterIPNone, svc.Spec.ClusterIP)
	assert.True(t, svc.Spec.PublishNotReadyAddresses)

	sts, err := client.AppsV1().StatefulSets("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, sts.Spec.Replicas)
	assert.Equal(t, int32(3), *sts.Spec.Replicas)
	require.NotNil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
	assert.Equal(
		t,
		appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenDeleted,
	)

	for i := 0; i < 3; i++ {
		_, err = client.CoreV1().PersistentVolumeClaims("default").Create(context.Background(), &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "etcd-data-etcd-" + string(rune('0'+i)),
				Namespace: "default",
				Labels: map[string]string{
					"app":            "etcd",
					"component-type": "etcd",
				},
				Annotations: map[string]string{
					"bkenv.tencent.com/managed-by": "bk-env-governance",
				},
			},
		}, metav1.CreateOptions{})
		require.NoError(t, err)
	}

	sts.Status.Replicas = 3
	sts.Status.ReadyReplicas = 3
	_, err = client.AppsV1().StatefulSets("default").Update(context.Background(), sts, metav1.UpdateOptions{})
	require.NoError(t, err)

	getResp := executeEtcdAction(t, handler, "get", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
	})
	require.True(t, getResp.Success)
	assert.True(t, getResp.ComponentReady)
	assert.Equal(t, "Ready", getResp.ComponentPhase)
	assert.Equal(t, "default", getResp.Output.Fields["namespace"].GetStringValue())

	healthResp := executeEtcdAction(t, handler, "health_check", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
	})
	require.True(t, healthResp.Success)
	assert.True(t, healthResp.ComponentReady)
	assert.Equal(t, "healthy", healthResp.ComponentPhase)

	deleteResp := executeEtcdAction(t, handler, "delete", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
	})
	require.True(t, deleteResp.Success)

	_, err = client.CoreV1().Services("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.Error(t, err)
	_, err = client.AppsV1().StatefulSets("default").Get(context.Background(), "etcd", metav1.GetOptions{})
	require.Error(t, err)
}

// TestEtcd_ExecuteAction_Create_InvalidReplicas verifies invalid replica counts are rejected.
func TestEtcd_ExecuteAction_Create_InvalidReplicas(t testctx.T) {
	handler, _ := newEtcdHandlerWithFakeClient(t)

	resp := executeEtcdAction(t, handler, "create", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
		"replicas":       2,
		"storage_size":   "1Gi",
		"image":          "quay.io/coreos/etcd:v3.6.0",
	})

	assert.False(t, resp.Success)
	assert.Equal(t, "VALIDATION_ERROR", resp.ErrorCode)
	assert.Contains(t, resp.ErrorMessage, "replicas")
}

// TestEtcd_ExecuteAction_HealthCheck_Unhealthy verifies unhealthy StatefulSets report failure.
func TestEtcd_ExecuteAction_HealthCheck_Unhealthy(t testctx.T) {
	handler, _ := newEtcdHandlerWithFakeClient(t, &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "etcd",
			Namespace:   "default",
			Annotations: map[string]string{"bkenv.tencent.com/managed-by": "bk-env-governance"},
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas: int32Ptr(3),
		},
		Status: appsv1.StatefulSetStatus{
			Replicas:      3,
			ReadyReplicas: 1,
		},
	})

	resp := executeEtcdAction(t, handler, "health_check", map[string]interface{}{
		"component_type": "etcd",
		"cluster_id":     "BCS-K8S-00001",
		"namespace":      "default",
		"name":           "etcd",
	})

	assert.False(t, resp.Success)
	assert.False(t, resp.ComponentReady)
	assert.Equal(t, "unhealthy", resp.ComponentPhase)
}

func int32Ptr(v int32) *int32 {
	return &v
}
