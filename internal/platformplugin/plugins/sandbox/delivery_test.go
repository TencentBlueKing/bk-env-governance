package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/stretchr/testify/require"
)

func TestDelivery_SaveRetriesOnControllerConflict(t *testing.T) {
	env := newTestEnv(t, nil)
	conflicted := false
	env.dyn.PrependReactor("update", sandboxGVR.Resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicted {
			return false, nil, nil
		}
		conflicted = true
		return true, nil, apierrors.NewConflict(sandboxGVR.GroupResource(), "cmp-j4w6r1cd-0", errors.New("modified"))
	})
	_, err := env.plugin.Create(context.Background(), env.enrich(baseConfig()))
	require.NoError(t, err, "控制器并发更新 CR 时应基于最新版本重试写入交付进度")
	require.True(t, conflicted)
	for _, obj := range env.listInstances(t, testNamespace) {
		require.NotEmpty(t, obj.GetAnnotations()[annotationDelivery])
	}
}

func TestDelivery_FullFlowAndRestart(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	resp := env.finishDelivery(t, config)
	require.Equal(t, 2, env.external.created)
	require.Equal(t, "1001", env.external.constants["${bk_biz_id}"])
	require.Equal(t, "1001", env.external.constants["${biz_cc_id}"])
	require.Equal(t, "test-initial-secret", env.external.constants["${password}"])
	require.Equal(t, int64(1001), outputMap(t, resp)["bk_biz_id"], "输出交付业务，供应用经 JOB 在沙箱上执行")
	for _, h := range outputHosts(t, resp) {
		require.NotEmpty(t, h["asset_id"])
		require.Equal(t, "installed", h["agent_status"])
	}
	raw, err := json.Marshal(resp.Output)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "test-initial-secret")
	for _, obj := range env.listInstances(t, testNamespace) {
		require.NotContains(t, obj.GetAnnotations()[annotationDelivery], "test-initial-secret")
	}
	// 新插件实例复用 Kubernetes 上的状态，不能重建 SOPS 任务。
	env.plugin = New(env.factory, env.plugin.sandboxCfg, nil, WithDeliveryClients(env.external, env.external, env.external), WithClock(func() time.Time { return env.now })).(*sandboxPlugin)
	require.True(t, asResponse(t, must(t)(env.plugin.Get(context.Background(), config))).ComponentReady)
	require.Equal(t, 2, env.external.created)
}

func TestDelivery_WaitsForPodAndBKCC(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	pod, err := env.core.CoreV1().Pods(testNamespace).Get(context.Background(), instanceName(testComponentName, testComponentID, 0), metav1.GetOptions{})
	require.NoError(t, err)
	pod.Status.HostIP = ""
	_, err = env.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
	require.NoError(t, err)
	for i := 0; i < 6; i++ {
		resp := asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
		require.False(t, resp.ComponentReady)
	}
	require.Len(t, env.external.containers, 1)
	env.external.ccDelay = true
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	for i := 0; i < 8; i++ {
		require.False(t, asResponse(t, must(t)(env.plugin.Get(context.Background(), config))).ComponentReady)
	}
	require.Equal(t, 1, env.external.created)
	env.external.ccDelay = false
	require.True(t, env.finishDelivery(t, config).ComponentReady)
}

func TestDelivery_CreateTaskFailureRetries(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.createErr = errors.New("sops unavailable")
	for i := 0; i < 5; i++ {
		_, _ = env.plugin.Get(context.Background(), config)
	}
	require.Greater(t, env.external.created, 1, "建单失败后下次轮询应重试")
	env.external.createErr = nil
	require.True(t, env.finishDelivery(t, config).ComponentReady)
}

func TestDelivery_SopsFailureAutoRetriesInPlaceThenSucceeds(t *testing.T) {
	// 测试场景：标准运维任务节点偶发失败时在原任务上重试失败节点，不新建任务单
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.failExecutions = maxSopsRetries
	var resp *plugin.ExecuteComponentResponse
	for i := 0; i < 20 && (resp == nil || !resp.ComponentReady); i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
		require.NotEqual(t, phaseFailed, resp.ComponentPhase, outputMessage(resp.Output))
	}
	require.True(t, resp.ComponentReady)
	require.Equal(t, 1, env.external.created, "应在原失败任务上重试，不得新建标准运维任务记录")
	require.Equal(t, maxSopsRetries, env.external.nodeRetries, "应对原任务的失败节点重试 3 次")
	require.Equal(t, []string{"1", "1", "1"}, env.external.retriedTaskIDs)
	require.Equal(t, []string{"node-agent", "node-agent", "node-agent"}, env.external.retriedNodeIDs)
	hosts := outputHosts(t, resp)
	require.Equal(t, "1", hosts[0]["task_id"], "应保持原任务号")
	require.Equal(t, "https://sops.example/task/1", hosts[0]["task_url"], "应保持原任务链接")
}

func TestDelivery_SopsFailureStaleStatusCacheDoesNotDoubleRetry(t *testing.T) {
	// 测试场景：标准运维 get_task_status 存在 10 秒缓存，重试节点后命中旧快照时不应重复发起重试或耗尽重试次数
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.failExecutions = 1
	env.external.staleStatusPolls = 3

	var resp *plugin.ExecuteComponentResponse
	for i := 0; i < 15 && (resp == nil || !resp.ComponentReady); i++ {
		resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
		require.NotEqual(t, phaseFailed, resp.ComponentPhase, outputMessage(resp.Output))
	}
	require.True(t, resp.ComponentReady)
	require.Equal(t, 1, env.external.created)
	require.Equal(t, 1, env.external.nodeRetries, "缓存窗口内命中旧状态快照时不应重复触发节点重试")
}

func TestDelivery_RedeployAfterSopsFailureRetriesOriginalTask(t *testing.T) {
	// 测试场景：自动重试耗尽后交付失败，显式重新部署时重置重试次数并继续在原失败任务上重试节点
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.state = "FAILED"
	resp := env.pollUntilFailed(t, config)
	require.Contains(t, outputMessage(resp.Output), "已自动重试 3 次")
	require.Equal(t, 1, env.external.created, "自动重试不得新建任务")
	require.Equal(t, maxSopsRetries, env.external.nodeRetries)
	for _, obj := range env.listInstances(t, testNamespace) {
		state, err := loadDelivery(&obj)
		require.NoError(t, err)
		require.Equal(t, stageSopsFailed, state.Stage)
		require.Equal(t, maxSopsRetries, state.Retries)
		require.Equal(t, "1", state.TaskID)
	}

	env.external.state = ""
	_, err = env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	done := env.finishDelivery(t, config)
	require.Equal(t, 1, env.external.created, "重新部署仍复用原失败任务进行节点重试，不新建任务")
	require.Equal(t, maxSopsRetries+1, env.external.nodeRetries)
	require.Equal(t, "1", outputHosts(t, done)[0]["task_id"])
}

func TestDelivery_SopsRevokedDoesNotAutoRetryAndRedeployCreatesNewTask(t *testing.T) {
	// 测试场景：标准运维任务被人工撤销时不自动重试；已终止任务无法在原单重试，显式重新部署时新建任务
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.state = "REVOKED"
	failed := env.pollUntilFailed(t, config)
	require.Equal(t, 1, env.external.created)
	require.Equal(t, 0, env.external.nodeRetries)
	require.Equal(t, "1", outputHosts(t, failed)[0]["task_id"], "失败态仍保留被终止的任务链接供排障")

	env.external.state = ""
	_, err = env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	done := env.finishDelivery(t, config)
	require.Equal(t, 2, env.external.created, "REVOKED 任务无法节点重试，重新部署时应新建任务")
	require.Equal(t, "2", outputHosts(t, done)[0]["task_id"])
}

func TestDelivery_SopsFailedWithoutFailedNodesFailsImmediately(t *testing.T) {
	// 测试场景：标准运维任务 FAILED 但状态树无失败子节点可重试时直接进入失败态，重新部署时新建任务恢复
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.state = "FAILED"
	env.external.noFailedNodes = true
	env.pollUntilFailed(t, config)
	require.Equal(t, 1, env.external.created)
	require.Equal(t, 0, env.external.nodeRetries)

	env.external.state = ""
	env.external.noFailedNodes = false
	_, err = env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.finishDelivery(t, config)
	require.Equal(t, 2, env.external.created)
}

func TestDelivery_OperateNodeTransientErrorRetriesWithoutBurningQuota(t *testing.T) {
	// 测试场景：调用 operate_node 网络偶发报错时不消耗自动重试额度，下一轮轮询恢复后完成交付
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.failExecutions = 1
	env.external.operateErr = errors.New("gateway timeout")
	for i := 0; i < 4; i++ {
		_, _ = env.plugin.Get(context.Background(), config)
	}
	env.external.operateErr = nil
	done := env.finishDelivery(t, config)
	require.True(t, done.ComponentReady)
	require.Equal(t, 1, env.external.created)
	require.Equal(t, 1, env.external.nodeRetries)
}

func TestDelivery_SopsStatesAndTimeout(t *testing.T) {
	for _, state := range []string{"RUNNING", "SUSPENDED"} {
		t.Run(state, func(t *testing.T) {
			env := newTestEnv(t, nil)
			config := env.enrich(baseConfig())
			config["replicas"] = float64(1)
			_, err := env.plugin.Create(context.Background(), config)
			require.NoError(t, err)
			env.markAllReady(t, "198.51.100.10")
			env.external.state = state
			var resp *plugin.ExecuteComponentResponse
			for i := 0; i < 8; i++ {
				resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
			}
			require.False(t, resp.ComponentReady)
			require.Equal(t, 1, env.external.created)
			env.now = env.now.Add(time.Hour)
			resp = asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
			require.Equal(t, phaseFailed, resp.ComponentPhase)
		})
	}
}

func TestDelivery_CMDBIPConflict(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	for i := 0; i < 2; i++ {
		_, err = env.plugin.Get(context.Background(), config)
		require.NoError(t, err)
	}
	for _, asset := range env.external.containers {
		asset.IPs = []string{"198.51.100.16"}
	}
	resp := asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	require.Equal(t, phaseFailed, resp.ComponentPhase)
	require.Equal(t, 0, env.external.created)
}

func TestGet_CRReadyDoesNotMeanDelivered(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	resp := asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	require.False(t, resp.ComponentReady, "只有 CR Ready 尚不能视为完成交付")
}

func TestDelivery_SpaceBusinessContext(t *testing.T) {
	env := newTestEnv(t, nil)
	config := baseConfig()
	env.plugin.EnrichConfig("create", config, plugin.ActionContext{Operator: testOperator, ComponentID: testComponentID,
		RequestContext: map[string]string{"space_id": testSpaceID}})
	_, err := env.plugin.Create(context.Background(), config)
	require.Error(t, err, "缺少空间业务时不能交付")
}

func TestDelivery_ReadyIPChangeFails(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.finishDelivery(t, config)
	env.markAllReady(t, "198.51.100.11")
	response := asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	require.Equal(t, phaseFailed, response.ComponentPhase)
	require.Equal(t, 1, env.external.created)
}

func TestDelivery_HealthCheckIsReadOnly(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10", "198.51.100.11")
	env.core.ClearActions()
	env.dyn.ClearActions()
	health, err := env.plugin.HealthCheck(context.Background(), config)
	require.NoError(t, err)
	require.False(t, health.Healthy)
	require.Empty(t, env.external.containers)
	require.Equal(t, 0, env.external.created)
	for _, a := range env.dyn.Actions() {
		require.Contains(t, []string{"get", "list"}, a.GetVerb())
	}
}

func TestDelivery_FailedOutputKeepsTaskLink(t *testing.T) {
	env := newTestEnv(t, nil)
	config := env.enrich(baseConfig())
	config["replicas"] = float64(1)
	_, err := env.plugin.Create(context.Background(), config)
	require.NoError(t, err)
	env.markAllReady(t, "198.51.100.10")
	env.external.state = "SUSPENDED"
	for i := 0; i < 8; i++ {
		_, err = env.plugin.Get(context.Background(), config)
		require.NoError(t, err)
	}
	env.now = env.now.Add(time.Hour)
	response := asResponse(t, must(t)(env.plugin.Get(context.Background(), config)))
	require.Equal(t, phaseFailed, response.ComponentPhase)
	hosts := outputHosts(t, response)
	require.Len(t, hosts, 1)
	require.NotEmpty(t, hosts[0]["task_id"])
	require.NotEmpty(t, hosts[0]["task_url"])
}
