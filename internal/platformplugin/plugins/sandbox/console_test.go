package sandbox

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8stypes "k8s.io/apimachinery/pkg/types"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

type fakeWebConsoleClient struct {
	gotReq *bcs.CreateWebConsoleSessionRequest
	resp   *bcs.WebConsoleSession
	err    error
}

func (f *fakeWebConsoleClient) CreateSession(
	_ context.Context,
	req *bcs.CreateWebConsoleSessionRequest,
) (*bcs.WebConsoleSession, error) {
	f.gotReq = req
	if f.err != nil {
		return nil, f.err
	}
	return f.resp, nil
}

func makeConsoleReadyFixture(t *testing.T, envID string) (*sandboxPlugin, *fakeCluster, *fakeWebConsoleClient, *observer.ObservedLogs) {
	t.Helper()
	cluster := newFakeCluster()
	factory := &fakeFactory{def: cluster}
	wc := &fakeWebConsoleClient{
		resp: &bcs.WebConsoleSession{
			SessionID:     "secret-session-id",
			WebConsoleURL: "https://bcs.example.com/backend/web_console/?session_id=secret-session-id&container_name=main",
			RequestID:     "bcs-req-123",
		},
	}
	cfg := pluginconfig.SandboxConfig{
		Clusters: []pluginconfig.SandboxClusterConfig{{
			Name:      "gz-pvm-01",
			ClusterID: testClusterID,
			ProjectID: "bkenv-proj",
			Default:   true,
		}},
		Delivery: pluginconfig.SandboxDeliveryConfig{
			BusinessLevel3ID: 307206041, MaintenanceDepartmentID: 3,
			InitialPassword: "test", OSName: "Ubuntu", OSKernelVersion: "6.6",
		},
		WebConsole: pluginconfig.SandboxWebConsoleConfig{
			Enabled:                true,
			SessionTimeoutMinutes:  5,
			ConnIdleTimeoutMinutes: 30,
		},
	}
	cfg.Normalize()

	core, logs := observer.New(zap.InfoLevel)
	p := New(factory, cfg, zap.New(core), WithWebConsoleClient(wc)).(*sandboxPlugin)

	crLabels := map[string]any{
		labelManagedBy:   managedByValue,
		labelSpaceID:     sanitizeName(testSpaceID),
		labelComponentID: sanitizeName(testComponentID),
	}
	if envID != "" {
		crLabels[labelEnvID] = sanitizeName(envID)
	}
	cr := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": sandboxAPIVersion,
		"kind":       sandboxKind,
		"metadata": map[string]any{
			"name":      "sbx-game-1234-0",
			"namespace": testNamespace,
			"uid":       "uid-cr-001",
			"labels":    crLabels,
		},
		"status": map[string]any{
			"podName": "sbx-game-1234-0-pod",
		},
	}}
	_, err := cluster.dyn.Resource(sandboxGVR).Namespace(testNamespace).Create(context.Background(), cr, metav1.CreateOptions{})
	require.NoError(t, err)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "sbx-game-1234-0-pod",
			Namespace: testNamespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: sandboxAPIVersion,
				Kind:       sandboxKind,
				Name:       "sbx-game-1234-0",
				UID:        k8stypes.UID("uid-cr-001"),
			}},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: mainContainerName, Image: "mirrors.tencent.com/bkenv/ubuntu:latest"}},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{{
				Type:   corev1.PodReady,
				Status: corev1.ConditionTrue,
			}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  mainContainerName,
				Ready: true,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			}},
		},
	}
	_, err = cluster.core.CoreV1().Pods(testNamespace).Create(context.Background(), pod, metav1.CreateOptions{})
	require.NoError(t, err)

	return p, cluster, wc, logs
}

func consoleActionConfig(p *sandboxPlugin, envID, operator string) map[string]any {
	cfg := map[string]any{}
	p.EnrichConfig(types.ActionGet, cfg, plugin.ActionContext{
		ComponentID: testComponentID,
		Operator:    operator,
		RequestContext: map[string]string{
			"space_id":       testSpaceID,
			"environment_id": envID,
		},
	})
	return cfg
}

func TestSandboxOpenConsole_Success(t *testing.T) {
	t.Parallel()

	p, _, wc, logs := makeConsoleReadyFixture(t, "env-1")
	out, err := p.ExecuteCustomAction(
		context.Background(),
		&pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole,
			Params: map[string]any{
				"instance_name": "sbx-game-1234-0",
				// 即使调用方恶意传入以下底层参数，也必须被完全忽略
				"operator":       "evil-user",
				"namespace":      "kube-system",
				"pod_name":       "coredns-0",
				"container_name": "sidecar",
				"command":        "rm -rf /",
			},
		},
		consoleActionConfig(p, "env-1", "alice"),
	)
	require.NoError(t, err)

	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, wc.resp.WebConsoleURL, m["console_url"])
	assert.EqualValues(t, 300, m["expires_in_seconds"])
	assert.Equal(t, "bcs-req-123", m["bcs_request_id"])
	assert.Equal(t, "sbx-game-1234-0", m["instance_name"])
	assert.NotContains(t, m, "session_id")
	assert.NotContains(t, m, "namespace")
	assert.NotContains(t, m, "pod_name")

	require.NotNil(t, wc.gotReq)
	assert.Equal(t, "bkenv-proj", wc.gotReq.ProjectID)
	assert.Equal(t, testClusterID, wc.gotReq.ClusterID)
	assert.Equal(t, testNamespace, wc.gotReq.Namespace)
	assert.Equal(t, "sbx-game-1234-0-pod", wc.gotReq.PodName)
	assert.Equal(t, mainContainerName, wc.gotReq.ContainerName)
	assert.Equal(t, "alice", wc.gotReq.Operator)
	assert.Empty(t, wc.gotReq.Command)
	assert.EqualValues(t, 5, wc.gotReq.SessionTimeout)
	assert.EqualValues(t, 30, wc.gotReq.ConnIdleTimeout)

	// 日志严禁包含 session_id 或 console_url
	for _, entry := range logs.All() {
		assert.NotContains(t, entry.Message, "secret-session-id")
		for _, field := range entry.Context {
			assert.NotContains(t, field.String, "secret-session-id")
			assert.NotContains(t, field.String, "web_console")
		}
	}
}

func TestSandboxOpenConsole_SpaceScopedComponent(t *testing.T) {
	t.Parallel()

	p, _, wc, _ := makeConsoleReadyFixture(t, "")
	_, err := p.ExecuteCustomAction(
		context.Background(),
		&pkgplugin.CustomActionContext{
			Name:   pkgplugin.CustomActionOpenConsole,
			Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		},
		consoleActionConfig(p, "", "space-admin"),
	)
	require.NoError(t, err)
	assert.Equal(t, "space-admin", wc.gotReq.Operator)
}

func TestSandboxOpenConsole_SecurityAndPreconditionRejections(t *testing.T) {
	t.Parallel()

	t.Run("未启用 webconsole", func(t *testing.T) {
		t.Parallel()
		p, _, _, _ := makeConsoleReadyFixture(t, "env-1")
		p.sandboxCfg.WebConsole.Enabled = false
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", "alice"))
		require.ErrorContains(t, err, "未启用")
	})

	t.Run("拒绝系统内置操作人", func(t *testing.T) {
		t.Parallel()
		p, _, _, _ := makeConsoleReadyFixture(t, "env-1")
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", auth.SystemOperator))
		require.ErrorContains(t, err, "真实用户身份")
	})

	t.Run("非法实例名前缀或字符", func(t *testing.T) {
		t.Parallel()
		p, _, _, _ := makeConsoleReadyFixture(t, "env-1")
		for _, bad := range []string{"", "coredns-0", "sbx-UPPER", "../etc/passwd"} {
			_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
				Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": bad},
			}, consoleActionConfig(p, "env-1", "alice"))
			require.Error(t, err, "name=%q", bad)
		}
	})

	t.Run("CR 属于同空间其他环境时拒绝越权", func(t *testing.T) {
		t.Parallel()
		p, _, _, _ := makeConsoleReadyFixture(t, "env-1")
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-other", "alice"))
		var pe *types.PluginError
		require.ErrorAs(t, err, &pe)
		assert.Equal(t, types.ErrCodeResourceNotOwned, pe.Code)
	})

	t.Run("空间级组件请求命中带 env-id 的 CR 时拒绝", func(t *testing.T) {
		t.Parallel()
		p, _, _, _ := makeConsoleReadyFixture(t, "env-1")
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "", "alice"))
		var pe *types.PluginError
		require.ErrorAs(t, err, &pe)
		assert.Equal(t, types.ErrCodeResourceNotOwned, pe.Code)
	})

	t.Run("Pod OwnerReference 指向其他 CR 时拒绝", func(t *testing.T) {
		t.Parallel()
		p, factory, _, _ := makeConsoleReadyFixture(t, "env-1")
		pod, err := factory.core.CoreV1().Pods(testNamespace).Get(context.Background(), "sbx-game-1234-0-pod", metav1.GetOptions{})
		require.NoError(t, err)
		pod.OwnerReferences = []metav1.OwnerReference{{Kind: sandboxKind, Name: "sbx-other-0", UID: "uid-other"}}
		_, err = factory.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)

		_, err = p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", "alice"))
		var pe *types.PluginError
		require.ErrorAs(t, err, &pe)
		assert.Equal(t, types.ErrCodeResourceNotOwned, pe.Code)
	})

	t.Run("Pod 未就绪时拒绝", func(t *testing.T) {
		t.Parallel()
		p, factory, _, _ := makeConsoleReadyFixture(t, "env-1")
		pod, err := factory.core.CoreV1().Pods(testNamespace).Get(context.Background(), "sbx-game-1234-0-pod", metav1.GetOptions{})
		require.NoError(t, err)
		pod.Status.Conditions[0].Status = corev1.ConditionFalse
		_, err = factory.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)

		_, err = p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", "alice"))
		require.ErrorContains(t, err, "尚未就绪")
	})

	t.Run("主容器未处于 Running 状态时拒绝", func(t *testing.T) {
		t.Parallel()
		p, factory, _, _ := makeConsoleReadyFixture(t, "env-1")
		pod, err := factory.core.CoreV1().Pods(testNamespace).Get(context.Background(), "sbx-game-1234-0-pod", metav1.GetOptions{})
		require.NoError(t, err)
		pod.Status.ContainerStatuses[0].State = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
		_, err = factory.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)

		_, err = p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", "alice"))
		require.ErrorContains(t, err, "主容器未处于运行状态")
	})

	t.Run("BCS 接口失败透传错误", func(t *testing.T) {
		t.Parallel()
		p, _, wc, _ := makeConsoleReadyFixture(t, "env-1")
		wc.err = errors.New("bcs credential rejected")
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: pkgplugin.CustomActionOpenConsole, Params: map[string]any{"instance_name": "sbx-game-1234-0"},
		}, consoleActionConfig(p, "env-1", "alice"))
		require.ErrorContains(t, err, "bcs credential rejected")
	})
}
