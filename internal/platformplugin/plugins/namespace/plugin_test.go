// Package namespace provides package functionality.
package namespace

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	clientgotesting "k8s.io/client-go/testing"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	testManagedByAnnotation = "bkenv.tencent.com/managed-by"
	testManagedByValue      = "bk-env-governance"
)

// ==================== Mock 实现 ====================

// mockClientFactory 用于测试的 K8S 客户端工厂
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
	// 返回一个新的 fake client
	//nolint:staticcheck // NewClientset requires apply config generation
	client := fake.NewSimpleClientset()
	m.clients[clusterID] = client
	return client, nil
}

func (m *mockClientFactory) SetClient(clusterID string, client kubernetes.Interface) {
	m.clients[clusterID] = client
}

func (m *mockClientFactory) SetError(err error) {
	m.err = err
}

// testLogger 返回测试用的 logger
func testLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

// ==================== 插件创建测试 ====================

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	// 测试场景：创建 Namespace 插件
	// 预期结果：返回有效的插件实例

	factory := newMockClientFactory()
	logger := testLogger()

	p := New(factory, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeNamespace, p.ComponentType())
}

func TestNew_ShouldImplementPluginInterface(t *testing.T) {
	// 测试场景：验证插件实现了 Plugin 接口
	// 预期结果：可以将返回值赋给 Plugin 接口

	factory := newMockClientFactory()
	logger := testLogger()

	var _ = New(factory, logger)
}

// ==================== 模版定义测试 ====================

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	// 测试场景：验证模版元数据正确
	// 预期结果：Name、DisplayName、ComponentType 等字段正确

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()

	assert.Equal(t, "namespace", tmpl.Name)
	assert.Equal(t, "Kubernetes 命名空间", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeNamespace), tmpl.ComponentType)
	assert.Equal(t, "v1.0.1", tmpl.Version)
}

func TestTemplate_ShouldHaveCorrectInstanceTypes(t *testing.T) {
	// 测试场景：验证 InstanceTypes 定义正确
	// 预期结果：支持 "imported" 和 "managed" 实例类型，不支持 "derived"

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	tmpl := p.Template()
	instanceTypes := tmpl.InstanceTypes

	assert.NotNil(t, instanceTypes["imported"])
	assert.NotNil(t, instanceTypes["managed"])
	assert.Nil(t, instanceTypes["derived"]) // 不支持派生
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

// ==================== Capabilities 测试 ====================

func TestCapabilities_ShouldMatchInstanceTypes(t *testing.T) {
	// 测试场景：Capabilities 应从 InstanceTypes 自动生成
	// 预期结果：SupportedInstanceTypes 包含 "imported" 和 "managed"，不含 "derived"

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	caps := p.Capabilities()

	assert.Contains(t, caps.SupportedInstanceTypes, "imported")
	assert.Contains(t, caps.SupportedInstanceTypes, "managed")
	assert.NotContains(t, caps.SupportedInstanceTypes, "derived")
}

// ==================== Import 操作测试（通过 Create + instance_type: "imported" 实现）====================

func TestImport_WithExistingNamespace_ShouldSucceed(t *testing.T) {
	// 测试场景：导入已存在的 Namespace（instance_type: "imported"）
	// 预期结果：返回 Namespace 信息

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "existing-ns",
			CreationTimestamp: metav1.Now(),
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"instance_type": "imported",
		"cluster_id":    "BCS-K8S-00001",
		"name":          "existing-ns",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "existing-ns", output.Name)
	assert.Equal(t, "Active", output.Status.Phase)
	assert.True(t, output.Status.Ready)
}

func TestImport_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：导入不存在的 Namespace（instance_type: "imported"）
	// 预期结果：返回资源不存在错误

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"instance_type": "imported",
		"cluster_id":    "BCS-K8S-00001",
		"name":          "non-existent",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotFound, pluginErr.Code)
}

// ==================== Create 操作测试 ====================

func TestCreate_WithValidConfig_ShouldSucceed(t *testing.T) {
	// 测试场景：使用有效配置创建 Namespace
	// 预期结果：成功创建并返回输出，同时自动补充 bkenv 托管 annotation

	factory := newMockClientFactory()
	logger := testLogger()
	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
		"labels": map[string]string{
			"env": "test",
		},
		"annotations": map[string]string{
			"description": "test namespace",
		},
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "test-ns", output.Name)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "test-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.Equal(t, "test namespace", created.Annotations["description"])
}

func TestCreate_WithMinimalConfig_ShouldSucceed(t *testing.T) {
	// 测试场景：使用最小配置（只有必需字段）创建 Namespace
	// 预期结果：成功创建

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "minimal-ns",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "minimal-ns", output.Name)
}

func TestCreate_AlreadyExists_ShouldSkipAndSucceed(t *testing.T) {
	// 测试场景：创建已存在的 Namespace
	// 预期结果：若已有资源由 bkenv 托管，则幂等跳过创建并返回现有资源信息

	factory := newMockClientFactory()
	logger := testLogger()

	// 预先创建一个 Namespace
	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "existing-ns",
			Annotations: map[string]string{
				testManagedByAnnotation: testManagedByValue,
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "existing-ns",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "existing-ns", output.Name)
}

func TestCreate_AlreadyExistsButUnmanaged_ShouldReturnNotOwned(t *testing.T) {
	// 测试场景：托管创建时目标 Namespace 已存在但不由 bkenv 纳管
	// 预期结果：返回 ResourceNotOwned，避免误接管已有资源

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "existing-ns",
			Annotations: map[string]string{
				"description": "created outside bkenv",
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "existing-ns",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotOwned, pluginErr.Code)
}

func TestCreate_ClientFactoryError_ShouldReturnError(t *testing.T) {
	// 测试场景：K8S 客户端工厂返回错误
	// 预期结果：返回错误

	factory := newMockClientFactory()
	factory.SetError(errors.NewInternalError(fmt.Errorf("cluster connection failed")))
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
}

// ==================== Get 操作测试 ====================

func TestGet_WithExistingNamespace_ShouldSucceed(t *testing.T) {
	// 测试场景：获取已存在的 Namespace
	// 预期结果：返回 Namespace 信息

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-ns",
			CreationTimestamp: metav1.Now(),
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.Get(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "test-ns", output.Name)
	assert.Equal(t, "Active", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.NotEmpty(t, output.CreationTimestamp)
}

func TestGet_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：获取不存在的 Namespace
	// 预期结果：返回资源不存在错误

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "non-existent",
	}

	result, err := p.Get(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotFound, pluginErr.Code)
}

// ==================== Delete 操作测试 ====================

func TestDelete_WithExistingNamespace_ShouldSucceed(t *testing.T) {
	// 测试场景：删除已存在的 Namespace
	// 预期结果：仅当 Namespace 由 bkenv 托管时才删除成功，返回 nil

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
			Annotations: map[string]string{
				testManagedByAnnotation: testManagedByValue,
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)

	// 验证已删除
	_, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "test-ns", metav1.GetOptions{})
	assert.True(t, errors.IsNotFound(getErr))
}

func TestDelete_WithUnmanagedNamespace_ShouldSkipAndNotFail(t *testing.T) {
	// 测试场景：删除未带 bkenv 托管 annotation 的 Namespace
	// 预期结果：静默跳过，不删除真实资源，也不报错

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
			Annotations: map[string]string{
				"description": "created outside bkenv",
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	_, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "test-ns", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged namespace should NOT have been deleted")
}

func TestDelete_NotFound_ShouldReturnSuccess(t *testing.T) {
	// 测试场景：删除不存在的 Namespace（幂等）
	// 预期结果：返回成功

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "non-existent",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
}

func TestDelete_ClientFactoryError_ShouldReturnError(t *testing.T) {
	// 测试场景：删除时 K8S 客户端工厂返回错误
	// 预期结果：返回错误

	factory := newMockClientFactory()
	factory.SetError(errors.NewInternalError(fmt.Errorf("cluster connection failed")))
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	_, err := p.Delete(context.Background(), config)

	assert.Error(t, err)
}

// ==================== HealthCheck 操作测试 ====================

func TestHealthCheck_Active_ShouldReturnHealthy(t *testing.T) {
	// 测试场景：健康检查 - Namespace 状态为 Active
	// 预期结果：返回 healthy=true

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Equal(t, "Active", result.Details["phase"])
}

func TestHealthCheck_Terminating_ShouldReturnUnhealthy(t *testing.T) {
	// 测试场景：健康检查 - Namespace 状态为 Terminating
	// 预期结果：返回 healthy=false

	factory := newMockClientFactory()
	logger := testLogger()

	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceTerminating,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Message, "Terminating")
}

func TestHealthCheck_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：健康检查 - Namespace 不存在
	// 预期结果：返回 healthy=false，status=error

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "non-existent",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err) // HealthCheck 不返回 error，而是通过 result 表示状态
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

func TestHealthCheck_ClientFactoryError_ShouldReturnError(t *testing.T) {
	// 测试场景：健康检查时 K8S 客户端工厂返回错误
	// 预期结果：返回 healthy=false

	factory := newMockClientFactory()
	factory.SetError(errors.NewInternalError(fmt.Errorf("cluster connection failed")))
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

// ==================== Update 操作测试（不支持） ====================

func TestUpdate_ShouldReturnNotSupported(t *testing.T) {
	// 测试场景：调用 Update 操作
	// 预期结果：返回操作不支持错误

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.Update(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeOperationNotSupported, pluginErr.Code)
}

// ==================== 配置解析测试 ====================

func TestCreate_InvalidConfigType_ShouldReturnError(t *testing.T) {
	// 测试场景：配置类型错误
	// 预期结果：JSON 解析失败，返回验证错误

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	// 传入数字类型的 cluster_id（JSON 不支持自动类型转换）
	config := map[string]interface{}{
		"cluster_id": 12345, // 类型错误，应该是 string
		"name":       "test-ns",
	}

	result, err := p.Create(context.Background(), config)

	// JSON 解析失败，返回错误
	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestGet_InvalidConfig_MissingFields(t *testing.T) {
	// 测试场景：Get 时缺少必需字段
	// 预期结果：K8S API 返回资源不存在错误（因为 name 为空）

	factory := newMockClientFactory()
	logger := testLogger()
	p := New(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		// 缺少 name，会使用空字符串
	}

	result, err := p.Get(context.Background(), config)

	// 缺少 name 会导致 K8S API 报错（资源不存在）
	assert.Nil(t, result)
	assert.Error(t, err)
}

func TestDelete_Imported_ShouldSkipK8sWithoutDial(t *testing.T) {
	factory := newMockClientFactory()
	factory.SetError(assert.AnError)
	p := New(factory, testLogger())
	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id":    "BCS-K8S-00001",
		"name":          "test-ns",
		"instance_type": string(types.InstanceTypeImported),
	})
	assert.NoError(t, err)
}

func TestGet_K8sInternalError_ShouldWrap(t *testing.T) {
	factory := newMockClientFactory()
	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset()
	fakeClient.PrependReactor("get", "namespaces", func(a clientgotesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.NewInternalError(fmt.Errorf("apiserver"))
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := New(factory, testLogger())
	_, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	})
	require.Error(t, err)
	pe, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pe.Code)
}
