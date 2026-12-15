package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
)

func TestSandboxKubernetesHTTPUsesResourceVersionCASAndSelectors(t *testing.T) {
	m := NewMockBCSServer()
	t.Cleanup(m.Close)
	base := m.URL() + "/clusters/BCS-K8S-E2E-SANDBOX"
	request := func(method, path string, body any) (int, map[string]any) {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req, err := http.NewRequest(method, base+path, bytes.NewReader(raw))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return resp.StatusCode, nil
		}
		var result map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
		return resp.StatusCode, result
	}
	status, _ := request("POST", "/api/v1/namespaces", map[string]any{
		"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "bkenv-sbx-test"},
	})
	require.Equal(t, http.StatusCreated, status)
	path := "/apis/advanced.bkbcs.tencent.com/v1beta1/namespaces/bkenv-sbx-test/sandboxinstances"
	status, cr := request("POST", path, map[string]any{
		"apiVersion": "advanced.bkbcs.tencent.com/v1beta1", "kind": "SandboxInstance",
		"metadata": map[string]any{"name": "cmp-one-0", "labels": map[string]any{"bkenv.tencent.com/component-id": "cmp-one"}},
		"spec":     map[string]any{},
	})
	require.Equal(t, http.StatusCreated, status)
	metadata := cr["metadata"].(map[string]any)
	require.NotEmpty(t, metadata["uid"])
	require.Equal(t, "1", metadata["resourceVersion"])
	status, updated := request("PUT", path+"/cmp-one-0", cr)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "2", updated["metadata"].(map[string]any)["resourceVersion"])
	status, _ = request("PUT", path+"/cmp-one-0", cr)
	require.Equal(t, http.StatusConflict, status, "过期 resourceVersion 必须拒绝写入")
	status, list := request("GET", path+"?labelSelector=bkenv.tencent.com%2Fcomponent-id%3Dcmp-other", nil)
	require.Equal(t, http.StatusOK, status)
	require.Empty(t, list["items"])
	status, pod := request("GET", "/api/v1/namespaces/bkenv-sbx-test/pods/cmp-one-0-pod", nil)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "10.200.0.10", pod["status"].(map[string]any)["hostIP"])
	status, _ = request("DELETE", path+"/cmp-one-0", nil)
	require.Equal(t, http.StatusOK, status)
	status, _ = request("GET", "/api/v1/namespaces/bkenv-sbx-test/pods/cmp-one-0-pod", nil)
	require.Equal(t, http.StatusNotFound, status)
}

func TestSandboxTypedKubernetesClientCreatesNamespace(t *testing.T) {
	m := NewMockBCSServer()
	t.Cleanup(m.Close)
	client := bcs.NewClient(&bcs.Config{GatewayHost: m.URL(), Token: "e2e-token"}, zap.NewNop())
	typed, err := client.K8sClient(sandboxE2EClusterID)
	require.NoError(t, err)
	ns, err := typed.CoreV1().Namespaces().Create(context.Background(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "bkenv-sbx-typed"},
	}, metav1.CreateOptions{})
	require.NoError(t, err)
	require.Equal(t, "bkenv-sbx-typed", ns.Name)
}
