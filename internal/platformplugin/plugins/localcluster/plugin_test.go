// Package localcluster provides package functionality.
package localcluster

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes"
	fakek8s "k8s.io/client-go/kubernetes/fake"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestNew(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	p := New(logger)

	require.NotNil(t, p)
	assert.Equal(t, types.ProviderLocal, p.Provider())
	assert.Equal(t, types.ComponentTypeCluster, p.ComponentType())
}

func TestTemplate(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	p := New(logger)

	tmpl := p.Template()
	require.NotNil(t, tmpl)
	assert.Equal(t, "cluster", tmpl.Name)
	assert.Equal(t, "local", tmpl.Provider)
	assert.Equal(t, "cluster", tmpl.ComponentType)
	assert.Equal(t, "resource", tmpl.Layer)
	assert.Equal(t, "v1.0.5", tmpl.Version)

	// imported 实例类型
	imported, ok := tmpl.InstanceTypes["imported"]
	require.True(t, ok)
	require.NotNil(t, imported.Lifecycle)
	require.NotNil(t, imported.Lifecycle.Create)
	require.NotNil(t, imported.Lifecycle.Delete)
	require.NotNil(t, imported.Lifecycle.Get)
	require.NotNil(t, imported.Lifecycle.HealthCheck)

	// InputSchema 包含 kubeconfig
	createSchema := imported.Lifecycle.Create.InputSchema
	require.NotNil(t, createSchema)
	props, ok := createSchema["properties"].(map[string]interface{})
	require.True(t, ok)
	_, hasKubeconfig := props["kubeconfig"]
	assert.True(t, hasKubeconfig)
}

func TestCapabilities(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	p := New(logger)

	caps := p.Capabilities()
	require.NotNil(t, caps)
	assert.Contains(t, caps.SupportedInstanceTypes, "imported")

	importedCaps, ok := caps.InstanceCapabilities["imported"]
	require.True(t, ok)
	assert.Contains(t, importedCaps, "create")
	assert.Contains(t, importedCaps, "delete")
	assert.Contains(t, importedCaps, "get")
	assert.Contains(t, importedCaps, "health_check")
}

// ==================== Create 测试 ====================

const testKubeconfig = "" +
	"apiVersion: v1\n" +
	"kind: Config\n" +
	"current-context: test-local-cluster\n" +
	"clusters:\n" +
	"- cluster:\n" +
	"    server: https://127.0.0.1:6443\n" +
	"  name: test-local-cluster\n" +
	"contexts:\n" +
	"- context:\n" +
	"    cluster: test-local-cluster\n" +
	"    user: test-user\n" +
	"  name: test-local-cluster\n" +
	"users:\n" +
	"- name: test-user\n" +
	"  user:\n" +
	"    token: fake-token\n"

func newTestPlugin(builder K8sClientBuilder) *localClusterPlugin {
	logger, _ := zap.NewDevelopment()
	tmpl := localClusterTemplate()
	return &localClusterPlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderLocal, types.ComponentTypeCluster, tmpl),
		logger:        logger,
		clientBuilder: builder,
	}
}

func fakeClientBuilder(serverVersion string) K8sClientBuilder {
	return func(kubeconfig string) (kubernetes.Interface, error) {
		cs := fakek8s.NewSimpleClientset() //nolint:staticcheck // NewClientset requires apply config generation
		fakeDiscovery, ok := cs.Discovery().(*fake.FakeDiscovery)
		if ok {
			fakeDiscovery.FakedServerVersion = &version.Info{
				GitVersion: serverVersion,
			}
		}
		return cs, nil
	}
}

func TestCreate_ValidKubeconfig(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), rawConfig)
	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok, "result should be *types.ClusterOutput")

	assert.True(t, output.Status.Ready)
	assert.Equal(t, "RUNNING", output.Status.Phase)
	assert.Equal(t, "local", output.Provider)
	assert.Equal(t, "test-local-cluster", output.ClusterID)
}

func TestCreate_InvalidKubeconfig(t *testing.T) {
	builder := func(kubeconfig string) (kubernetes.Interface, error) {
		return nil, errors.New("unable to parse kubeconfig")
	}
	p := newTestPlugin(builder)

	rawConfig := map[string]interface{}{
		"kubeconfig":    "invalid-kubeconfig-content",
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), rawConfig)
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestCreate_MissingKubeconfig(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), rawConfig)
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "kubeconfig")
}

func TestCreate_WithClusterName(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"cluster_name":  "my-cluster",
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), rawConfig)
	require.NoError(t, err)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "my-cluster", output.ClusterName)
}

func TestCreate_WithoutClusterName(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), rawConfig)
	require.NoError(t, err)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "test-local-cluster", output.ClusterName, "should derive from kubeconfig current-context")
}

// ==================== Get 测试 ====================

func TestGet_ReachableCluster(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.Get(context.Background(), rawConfig)
	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok, "result should be *types.ClusterOutput")

	assert.True(t, output.Status.Ready)
	assert.Equal(t, "RUNNING", output.Status.Phase)
	assert.Equal(t, "local", output.Provider)
	assert.Equal(t, "test-local-cluster", output.ClusterID)
	assert.Equal(t, "test-local-cluster", output.ClusterName)
}

func TestGet_UnreachableCluster(t *testing.T) {
	builder := func(kubeconfig string) (kubernetes.Interface, error) {
		return nil, errors.New("connection refused")
	}
	p := newTestPlugin(builder)

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.Get(context.Background(), rawConfig)
	require.NoError(t, err, "Get should not return error for unreachable cluster")
	require.NotNil(t, result)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)

	assert.False(t, output.Status.Ready)
	assert.Equal(t, "UNREACHABLE", output.Status.Phase)
	assert.Contains(t, output.Status.Message, "connection refused")
}

// ==================== Delete 测试 ====================

func TestDelete_Success(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	_, err := p.Delete(context.Background(), rawConfig)
	assert.NoError(t, err)
}

func TestDelete_EmptyConfig(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{}

	_, err := p.Delete(context.Background(), rawConfig)
	assert.NoError(t, err, "delete should be idempotent even with empty config")
}

// ==================== HealthCheck 测试 ====================

func TestHealthCheck_Healthy(t *testing.T) {
	p := newTestPlugin(fakeClientBuilder("v1.28.0"))

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.HealthCheck(context.Background(), rawConfig)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Contains(t, result.Details, "k8s_version")
	assert.Equal(t, "v1.28.0", result.Details["k8s_version"])
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	builder := func(kubeconfig string) (kubernetes.Interface, error) {
		return nil, errors.New("dial tcp: connection refused")
	}
	p := newTestPlugin(builder)

	rawConfig := map[string]interface{}{
		"kubeconfig":    testKubeconfig,
		"instance_type": "imported",
	}

	result, err := p.HealthCheck(context.Background(), rawConfig)
	require.NoError(t, err, "HealthCheck should not return error")
	require.NotNil(t, result)

	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Details, "error")
	assert.Contains(t, result.Details["error"], "connection refused")
}
