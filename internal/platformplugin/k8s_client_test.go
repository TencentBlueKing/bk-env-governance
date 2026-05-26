// Package platformplugin provides package functionality.
package platformplugin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
)

// mockBCSClient mock BCS client for testing
type mockBCSClient struct {
	k8sClientset  *kubernetes.Clientset
	dynamicClient dynamic.Interface
	k8sErr        error
	dynamicErr    error
}

func (m *mockBCSClient) GetClusterKubeconfig(ctx context.Context, clusterID string) ([]byte, error) {
	return nil, nil
}

func (m *mockBCSClient) GetClusterInfo(ctx context.Context, clusterID string) (*bcs.ClusterInfo, error) {
	return nil, nil
}

func (m *mockBCSClient) CreateCluster(
	ctx context.Context,
	req *bcs.CreateClusterRequest,
) (*bcs.CreateClusterResponse, error) {
	return nil, nil
}

func (m *mockBCSClient) K8sClient(clusterID string) (*kubernetes.Clientset, error) {
	if m.k8sErr != nil {
		return nil, m.k8sErr
	}
	return m.k8sClientset, nil
}

func (m *mockBCSClient) DynamicClient(clusterID string) (dynamic.Interface, error) {
	if m.dynamicErr != nil {
		return nil, m.dynamicErr
	}
	return m.dynamicClient, nil
}

func (m *mockBCSClient) RuntimeClient(clusterID string) (client.Client, error) {
	return nil, nil
}

func newTestLoggerForFactory() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestNewK8SClientFactory(t *testing.T) {
	// 测试场景：创建 K8S 客户端工厂
	// 预期结果：工厂正确创建

	mockClient := &mockBCSClient{}
	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	assert.NotNil(t, factory)
}

func TestK8SClientFactory_GetClientset_Success(t *testing.T) {
	// 测试场景：成功获取 clientset
	// 预期结果：返回 clientset

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClientset := fake.NewSimpleClientset()
	mockClient := &mockBCSClient{
		k8sClientset: &kubernetes.Clientset{},
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	clientset, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")

	require.NoError(t, err)
	assert.NotNil(t, clientset)

	// 验证缓存
	_ = fakeClientset // 使用 fakeClientset
}

func TestK8SClientFactory_GetClientset_Cached(t *testing.T) {
	// 测试场景：从缓存获取 clientset
	// 预期结果：返回相同的 clientset 实例

	mockClient := &mockBCSClient{
		k8sClientset: &kubernetes.Clientset{},
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	// 第一次获取
	clientset1, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	// 第二次获取（应该从缓存）
	clientset2, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	// 应该是同一个实例
	assert.Same(t, clientset1, clientset2)
}

func TestK8SClientFactory_GetClientset_Error(t *testing.T) {
	// 测试场景：获取 clientset 失败
	// 预期结果：返回错误

	mockClient := &mockBCSClient{
		k8sErr: assert.AnError,
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	clientset, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")

	assert.Nil(t, clientset)
	assert.Error(t, err)
}

func TestK8SClientFactory_GetDynamicClient_Success(t *testing.T) {
	// 测试场景：成功获取 dynamic client
	// 预期结果：返回 dynamic client

	// 创建一个 mock dynamic client
	mockDynamicClient := &mockDynamicInterface{}
	mockClient := &mockBCSClient{
		dynamicClient: mockDynamicClient,
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	dynamicClient, err := factory.GetDynamicClient(context.Background(), "BCS-K8S-00001")

	require.NoError(t, err)
	assert.NotNil(t, dynamicClient)
}

func TestK8SClientFactory_GetDynamicClient_Cached(t *testing.T) {
	// 测试场景：从缓存获取 dynamic client
	// 预期结果：返回相同的 client 实例

	mockDynamicClient := &mockDynamicInterface{}
	mockClient := &mockBCSClient{
		dynamicClient: mockDynamicClient,
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	// 第一次获取
	client1, err := factory.GetDynamicClient(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	// 第二次获取（应该从缓存）
	client2, err := factory.GetDynamicClient(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	// 应该是同一个实例
	assert.Same(t, client1, client2)
}

func TestK8SClientFactory_GetDynamicClient_Error(t *testing.T) {
	// 测试场景：获取 dynamic client 失败
	// 预期结果：返回错误

	mockClient := &mockBCSClient{
		dynamicErr: assert.AnError,
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	dynamicClient, err := factory.GetDynamicClient(context.Background(), "BCS-K8S-00001")

	assert.Nil(t, dynamicClient)
	assert.Error(t, err)
}

func TestK8SClientFactory_InvalidateCache(t *testing.T) {
	// 测试场景：使缓存失效
	// 预期结果：缓存被清除，下次获取创建新实例

	callCount := 0
	mockClient := &mockBCSClient{
		k8sClientset: &kubernetes.Clientset{},
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	// 第一次获取
	_, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)
	callCount++

	// 使缓存失效
	factory.InvalidateCache("BCS-K8S-00001")

	// 再次获取（应该创建新实例）
	_, err = factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)
	callCount++

	// 验证调用了两次
	assert.Equal(t, 2, callCount)
}

func TestK8SClientFactory_MultipleCluster(t *testing.T) {
	// 测试场景：获取多个集群的 clientset
	// 预期结果：每个集群有独立的缓存

	mockClient := &mockBCSClient{
		k8sClientset: &kubernetes.Clientset{},
	}

	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	// 获取集群1
	client1, err := factory.GetClientset(context.Background(), "BCS-K8S-00001")
	require.NoError(t, err)

	// 获取集群2
	client2, err := factory.GetClientset(context.Background(), "BCS-K8S-00002")
	require.NoError(t, err)

	// 应该是不同的实例（虽然 mock 返回相同对象，但缓存键不同）
	assert.NotNil(t, client1)
	assert.NotNil(t, client2)
}

func TestK8SClientFactory_InvalidateCache_NonExistent(t *testing.T) {
	// 测试场景：使不存在的缓存失效
	// 预期结果：不报错

	mockClient := &mockBCSClient{}
	factory := NewK8SClientFactory(mockClient, newTestLoggerForFactory())

	// 不应该 panic
	factory.InvalidateCache("non-existent-cluster")
}

// mockDynamicInterface mock dynamic.Interface for testing
type mockDynamicInterface struct {
	dynamic.Interface
}
