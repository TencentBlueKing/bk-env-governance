package sandbox

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stretchr/testify/require"
)

func TestRecycle_WaitsForRemovalBeforeCRDeletion(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	env.finishDelivery(t, config)
	env.external.removeDelay = true
	resp := asResponse(t, must(t)(env.plugin.Delete(context.Background(), config)))
	require.Equal(t, "Deleting", resp.ComponentPhase)
	config["sandbox_operation"] = "delete"
	for i := 0; i < 5; i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
		require.Equal(t, "Deleting", resp.ComponentPhase)
	}
	require.Len(t, env.listInstances(t, testNamespace), 2)
	require.Empty(t, env.external.containers)
	env.external.removeDelay = false
	for i := 0; i < 5; i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
		if resp.ComponentPhase == phaseDeleted {
			break
		}
	}
	require.Equal(t, phaseDeleted, resp.ComponentPhase)
	require.Empty(t, env.listInstances(t, testNamespace))
}

func TestRecycle_UnregisteredInstanceSkipsCMDB(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	resp := asResponse(t, must(t)(env.plugin.Delete(context.Background(), config)))
	config["sandbox_operation"] = "delete"
	for i := 0; i < 3 && resp.ComponentPhase != phaseDeleted; i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	}
	require.Equal(t, phaseDeleted, resp.ComponentPhase)
	require.Empty(t, env.external.events, "未登记资产的实例不触达 CMDB")
}

func TestDelete_WaitsForBoundPackagePV(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	pvs, err := env.core.CoreV1().PersistentVolumes().List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, pvs.Items)
	pv := &pvs.Items[0]
	pv.Status.Phase = corev1.VolumeBound
	_, err = env.core.CoreV1().PersistentVolumes().Update(context.Background(), pv, metav1.UpdateOptions{})
	require.NoError(t, err)
	response := asResponse(t, must(t)(env.plugin.Delete(context.Background(), config)))
	require.Equal(t, "Deleting", response.ComponentPhase, "残留 PV 时不能报告删除完成")
	pv.Status.Phase = corev1.VolumeReleased
	_, err = env.core.CoreV1().PersistentVolumes().Update(context.Background(), pv, metav1.UpdateOptions{})
	require.NoError(t, err)
	config["sandbox_operation"] = "delete"
	response = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	require.Equal(t, phaseDeleted, response.ComponentPhase)
}
