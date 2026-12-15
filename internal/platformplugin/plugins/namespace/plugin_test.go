// Package namespace provides package functionality.
package namespace

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	clientgotesting "k8s.io/client-go/testing"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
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
	client := fake.NewClientset()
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

func newPlugin(factory K8SClientFactory, logger *zap.Logger, opts ...Option) plugin.Plugin {
	return New(factory, fakeSharedClusters{}, logger, opts...)
}

func newAllowedSharedPlugin(factory K8SClientFactory, logger *zap.Logger, clusterID string) plugin.Plugin {
	return New(factory, fakeSharedClusters{ids: []string{clusterID}}, logger, WithAllowSharedClusterIDs([]string{clusterID}))
}

func schemaProperties(t *testing.T, schema map[string]interface{}) map[string]interface{} {
	t.Helper()
	require.NotNil(t, schema)
	properties, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)
	return properties
}

func requirePluginErrorCode(t *testing.T, err error, code string) *types.PluginError {
	t.Helper()
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, code, pluginErr.Code)
	return pluginErr
}

func requireValidationError(t *testing.T, err error, field string) {
	t.Helper()
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, field)
}

// forbidOnceOnGet 模拟共享集群凭证：首次 get namespaces 返回 Forbidden，之后交还给 tracker。
func forbidOnceOnGet() clientgotesting.ReactionFunc {
	var handled bool
	return func(clientgotesting.Action) (bool, runtime.Object, error) {
		if handled {
			return false, nil, nil
		}
		handled = true
		return true, nil, errors.NewForbidden(
			schema.GroupResource{Resource: "namespaces"}, "", fmt.Errorf("denied"),
		)
	}
}

func asEnricher(t *testing.T, p plugin.Plugin) plugin.ConfigEnricher {
	t.Helper()
	enricher, ok := p.(plugin.ConfigEnricher)
	require.True(t, ok, "namespace plugin 应实现 ConfigEnricher")
	return enricher
}

// ==================== 插件创建测试 ====================

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	// 测试场景：创建 Namespace 插件
	// 预期结果：返回有效的插件实例

	factory := newMockClientFactory()
	logger := testLogger()

	p := newPlugin(factory, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeNamespace, p.ComponentType())
}

func TestNew_ShouldImplementPluginInterface(t *testing.T) {
	// 测试场景：验证插件实现了 Plugin 接口
	// 预期结果：可以将返回值赋给 Plugin 接口

	factory := newMockClientFactory()
	logger := testLogger()

	var _ = newPlugin(factory, logger)
}

// ==================== 模版定义测试 ====================

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	// 测试场景：验证模版元数据正确
	// 预期结果：Name、DisplayName、ComponentType 等字段正确

	factory := newMockClientFactory()
	logger := testLogger()
	p := newPlugin(factory, logger)

	tmpl := p.Template()

	assert.Equal(t, "namespace", tmpl.Name)
	assert.Equal(t, "Kubernetes 命名空间", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeNamespace), tmpl.ComponentType)
	assert.Equal(t, "v1.0.3", tmpl.Version)
	assert.Equal(t, "resource", tmpl.Layer)
}

func TestTemplate_ManagedCreateInputSchema_ShouldContainClusterMode(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	schema := p.Template().InstanceTypes[types.InstanceTypeManaged].Lifecycle.Create.InputSchema
	properties := schemaProperties(t, schema)

	clusterMode, ok := properties["cluster_mode"].(map[string]interface{})
	require.True(t, ok, "managed create schema 应包含 cluster_mode")
	assert.Equal(t, "string", clusterMode["type"])
	assert.Equal(t, "集群模式", clusterMode["title"])
	assert.Equal(t, "independent", clusterMode["default"])

	uiComponent, ok := clusterMode["ui:component"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "select", uiComponent["name"])

	datasource, ok := uiComponent["datasource"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, datasource, 2)
	assert.Equal(t, "独立集群", datasource[0]["label"])
	assert.Equal(t, "independent", datasource[0]["value"])
	assert.Equal(t, "共享集群", datasource[1]["label"])
	assert.Equal(t, "shared", datasource[1]["value"])

	assert.NotContains(t, properties, "bcs_project_code")
	assert.NotContains(t, properties, "creator")
	assert.NotContains(t, properties, "actual_name")
	assert.Equal(t, []string{"cluster_mode", "cluster_id", "name", "labels", "annotations"}, schema["ui:order"])

	nameField, ok := properties["name"].(map[string]interface{})
	require.True(t, ok, "managed create schema 应包含 name")
	description, _ := nameField["description"].(string)
	assert.Contains(t, description, "ieg-")
}

func TestTemplate_ManagedCreateNameField_ShouldExposeSharedNamePrefixTemplate(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	schema := p.Template().InstanceTypes[types.InstanceTypeManaged].Lifecycle.Create.InputSchema
	nameField, ok := schemaProperties(t, schema)["name"].(map[string]interface{})
	require.True(t, ok, "managed create schema 应包含 name")

	uiComponent, ok := nameField["ui:component"].(map[string]interface{})
	require.True(t, ok, "name 字段应声明 ui:component")
	// 画布按此模板替换占位符后即得到插件真实使用的前缀，两端口径不会漂移。
	assert.Equal(t, "ieg-{bcs_project_code}-", uiComponent["sharedNamePrefixTemplate"])
	assert.Equal(t, sharedNamePrefix("myproj"),
		strings.ReplaceAll(uiComponent["sharedNamePrefixTemplate"].(string), BcsProjectCodePlaceholder, "myproj"))
}

func TestTemplate_ImportedCreateInputSchema_ShouldNotContainClusterMode(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	schema := p.Template().InstanceTypes[types.InstanceTypeImported].Lifecycle.Create.InputSchema
	properties := schemaProperties(t, schema)
	assert.NotContains(t, properties, "cluster_mode")
}

func TestTemplate_IdentifierSchemas_ShouldNotContainClusterMode(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	tmpl := p.Template()

	for _, instanceType := range []types.InstanceType{types.InstanceTypeManaged, types.InstanceTypeImported} {
		lifecycle := tmpl.InstanceTypes[instanceType].Lifecycle
		cases := []struct {
			name   string
			schema map[string]interface{}
		}{
			{name: "Get", schema: lifecycle.Get.InputSchema},
			{name: "Delete", schema: lifecycle.Delete.InputSchema},
			{name: "HealthCheck", schema: lifecycle.HealthCheck.InputSchema},
		}
		for _, tc := range cases {
			t.Run(string(instanceType)+"/"+tc.name, func(t *testing.T) {
				properties := schemaProperties(t, tc.schema)
				assert.NotContains(t, properties, "cluster_mode")
			})
		}
	}
}

func TestTemplate_ShouldHaveCorrectInstanceTypes(t *testing.T) {
	// 测试场景：验证 InstanceTypes 定义正确
	// 预期结果：支持 "imported" 和 "managed" 实例类型，不支持 "derived"

	factory := newMockClientFactory()
	logger := testLogger()
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "existing-ns",
			CreationTimestamp: metav1.Now(),
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "existing-ns",
			Annotations: map[string]string{
				testManagedByAnnotation: testManagedByValue,
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "existing-ns",
			Annotations: map[string]string{
				"description": "created outside bkenv",
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
}

func TestCreate_ManagedIllegalClusterMode_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "test-ns",
		"cluster_mode": "foo",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_mode")
}

func TestCreate_ManagedIndependentOnNonSharedCluster_ShouldSucceed(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-not-listed-ns",
		"cluster_mode": "independent",
	})

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "independent-not-listed-ns", output.Name)
}

func TestCreate_ManagedIndependentOnSharedCluster_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-on-shared-ns",
		"cluster_mode": "independent",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_mode")
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "该集群是共享集群")
}

func TestCreate_ManagedOmitClusterModeOnSharedCluster_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id": "BCS-K8S-00001",
		"name":       "omit-mode-on-shared-ns",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_mode")
}

func TestCreate_ManagedSharedWithoutBcsProjectCode_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "test-ns",
		"cluster_mode": "shared",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "bcs_project_code")
}

func TestCreate_ManagedOmitClusterMode_ShouldSucceedAsIndependent(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "omit-mode-ns",
	})

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "omit-mode-ns", output.Name)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "omit-mode-ns", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
}

func TestCreate_ManagedEmptyClusterMode_ShouldSucceedAsIndependent(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "empty-mode-ns",
		"cluster_mode": "",
	})

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "empty-mode-ns", output.Name)
}

func TestCreate_ManagedIndependentWithBcsProjectCode_ShouldNotWriteProjectCodeAnnotation(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "independent-extra-ns",
		"cluster_mode":     "independent",
		"bcs_project_code": "proj-should-be-ignored",
	})

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "independent-extra-ns", output.Name)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "independent-extra-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.NotContains(t, created.Annotations, "io.tencent.bcs.projectcode")
}

func TestCreate_ManagedShared_ShouldWriteBCSAnnotations(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "shared-ns",
		"cluster_mode": "shared",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "ieg-env-proj-shared-ns", output.Name)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "ieg-env-proj-shared-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.Equal(t, "alice", created.Annotations["io.tencent.bcs.creator"])
	assert.Equal(t, "env-proj", created.Annotations["io.tencent.bcs.projectcode"])
}

func TestCreate_ManagedShared_ShouldOverwriteUserBCSAnnotationsAndKeepCustom(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "shared-collide-ns",
		"cluster_mode": "shared",
		"labels": map[string]string{
			"env": "test",
		},
		"annotations": map[string]string{
			"io.tencent.bcs.creator":     "user-creator",
			"io.tencent.bcs.projectcode": "user-proj",
			"custom.example.com/keep":    "keep-me",
		},
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	require.NotNil(t, result)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "ieg-env-proj-shared-collide-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.Equal(t, "alice", created.Annotations["io.tencent.bcs.creator"])
	assert.Equal(t, "env-proj", created.Annotations["io.tencent.bcs.projectcode"])
	assert.Equal(t, "keep-me", created.Annotations["custom.example.com/keep"])
	assert.Equal(t, "test", created.Labels["env"])
}

func TestCreate_ManagedIndependent_ShouldNotWriteBCSAnnotations(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-no-bcs-ns",
		"cluster_mode": "independent",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	require.NotNil(t, result)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "independent-no-bcs-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.NotContains(t, created.Annotations, "io.tencent.bcs.creator")
	assert.NotContains(t, created.Annotations, "io.tencent.bcs.projectcode")
}

func TestCreate_ManagedIndependent_ShouldKeepUserProvidedBCSAnnotations(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-keep-bcs-ns",
		"cluster_mode": "independent",
		"annotations": map[string]string{
			"io.tencent.bcs.creator":     "user-creator",
			"io.tencent.bcs.projectcode": "user-proj",
		},
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	require.NotNil(t, result)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "independent-keep-bcs-ns", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, created.Annotations)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])
	assert.Equal(t, "user-creator", created.Annotations["io.tencent.bcs.creator"])
	assert.Equal(t, "user-proj", created.Annotations["io.tencent.bcs.projectcode"])
}

func TestCreate_ManagedSharedAlreadyExists_ShouldSkipAndLeaveAnnotationsUnchanged(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "ieg-env-proj-existing-shared-ns",
			Annotations: map[string]string{
				testManagedByAnnotation:   testManagedByValue,
				"custom.example.com/keep": "original",
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "existing-shared-ns",
		"cluster_mode": "shared",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "ieg-env-proj-existing-shared-ns", output.Name)

	existing, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "ieg-env-proj-existing-shared-ns", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		testManagedByAnnotation:   testManagedByValue,
		"custom.example.com/keep": "original",
	}, existing.Annotations)
}

func TestCreate_ImportedSharedClusterMode_ShouldReturnValidation(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
		"cluster_id":    "BCS-K8S-00001",
		"name":          "imported-ns",
		"cluster_mode":  "shared",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_mode")
}

func TestCreate_ImportedIndependentClusterMode_ShouldReturnValidation(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
		"cluster_id":    "BCS-K8S-00001",
		"name":          "imported-ns",
		"cluster_mode":  "independent",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_mode")
}

// ==================== EnrichConfig ====================

func TestNamespacePlugin_EnrichConfig_Create_InjectsCreatorWhenEmpty(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	config := map[string]interface{}{}

	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "alice", config["creator"])
}

func TestNamespacePlugin_EnrichConfig_Create_KeepsExistingCreator(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	config := map[string]interface{}{"creator": "bob"}

	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "bob", config["creator"])
}

func TestNamespacePlugin_EnrichConfig_NonCreateAction_NoOp(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	enricher := asEnricher(t, p)

	for _, action := range []types.ActionType{types.ActionUpdate, types.ActionDelete, types.ActionGet} {
		config := map[string]interface{}{
			"cluster_mode":     "shared",
			"creator":          "bob",
			"bcs_project_code": "residual",
		}
		enricher.EnrichConfig(action, config, plugin.ActionContext{
			Operator:       "alice",
			RequestContext: map[string]string{"bcs_project_code": "env-proj"},
		})

		assert.Equal(t, "bob", config["creator"], "action=%s 不应改写 creator", action)
		assert.Equal(t, "env-proj", config["bcs_project_code"], "action=%s 应覆盖 bcs_project_code", action)
	}
}

func TestNamespacePlugin_EnrichConfig_Shared_OverwritesBcsProjectCode(t *testing.T) {
	p := newPlugin(newMockClientFactory(), testLogger())
	config := map[string]interface{}{
		"cluster_mode":     "shared",
		"bcs_project_code": "residual-from-yaml",
	}

	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	assert.Equal(t, "env-proj", config["bcs_project_code"])
}

func TestNamespacePlugin_EnrichConfig_Independent_DoesNotInjectBcsProjectCode(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	config := map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "independent-residual-ns",
		"cluster_mode":     "independent",
		"bcs_project_code": "residual-from-yaml",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	assert.Equal(t, "residual-from-yaml", config["bcs_project_code"])

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
}

func TestNamespacePlugin_EnrichConfig_Create_SharedMissingBcsProjectCode_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "shared-ns",
		"cluster_mode":     "shared",
		"bcs_project_code": "residual-from-yaml",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{},
	})

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "bcs_project_code")
}

func TestNamespacePlugin_EnrichConfig_Create_SharedEmptyOperator_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "shared-ns",
		"cluster_mode":     "shared",
		"bcs_project_code": "env-proj",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "creator")
}

func TestNamespacePlugin_EnrichConfig_Create_SharedSystemOperator_ShouldReturnValidationWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "shared-ns",
		"cluster_mode":     "shared",
		"bcs_project_code": "env-proj",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "system",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "creator")
}

func TestNamespacePlugin_EnrichConfig_Create_IndependentWithoutOperatorOrBcsProject_ShouldSucceed(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-no-ctx-ns",
		"cluster_mode": "independent",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{})

	_, hasProject := config["bcs_project_code"]
	assert.False(t, hasProject)

	result, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "independent-no-ctx-ns", output.Name)
}

// ==================== Get 操作测试 ====================

func TestGet_WithExistingNamespace_ShouldSucceed(t *testing.T) {
	// 测试场景：获取已存在的 Namespace
	// 预期结果：返回 Namespace 信息

	factory := newMockClientFactory()
	logger := testLogger()

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-ns",
			CreationTimestamp: metav1.Now(),
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
			Annotations: map[string]string{
				testManagedByAnnotation: testManagedByValue,
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
			Annotations: map[string]string{
				"description": "created outside bkenv",
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	})

	require.NoError(t, err)
	assert.Nil(t, result)

	_, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "test-ns", metav1.GetOptions{})
	require.NoError(t, getErr, "unmanaged namespace should NOT have been deleted")
}

func TestDelete_ManagedSharedCreated_ShouldActuallyDelete(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newAllowedSharedPlugin(factory, testLogger(), "BCS-K8S-00001")

	config := map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "shared-then-delete-ns",
		"cluster_mode": "shared",
	}
	asEnricher(t, p).EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator:       "alice",
		RequestContext: map[string]string{"bcs_project_code": "env-proj"},
	})

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	created, err := fakeClient.CoreV1().Namespaces().Get(context.Background(), "ieg-env-proj-shared-then-delete-ns", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, testManagedByValue, created.Annotations[testManagedByAnnotation])

	_, err = p.Delete(context.Background(), map[string]interface{}{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "shared-then-delete-ns",
		"cluster_mode":     "shared",
		"bcs_project_code": "env-proj",
	})
	require.NoError(t, err)

	_, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "ieg-env-proj-shared-then-delete-ns", metav1.GetOptions{})
	assert.True(t, errors.IsNotFound(getErr))
}

func TestDelete_NotFound_ShouldReturnSuccess(t *testing.T) {
	// 测试场景：删除不存在的 Namespace（幂等）
	// 预期结果：返回成功

	factory := newMockClientFactory()
	logger := testLogger()
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceActive,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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

	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
		},
		Status: corev1.NamespaceStatus{
			Phase: corev1.NamespaceTerminating,
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)

	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, logger)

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
	p := newPlugin(factory, testLogger())
	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id":    "BCS-K8S-00001",
		"name":          "test-ns",
		"instance_type": string(types.InstanceTypeImported),
	})
	assert.NoError(t, err)
}

func TestDelete_ManagedIllegalClusterMode_ShouldSucceed(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ns",
			Annotations: map[string]string{
				testManagedByAnnotation: testManagedByValue,
			},
		},
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "test-ns",
		"cluster_mode": "foo",
	})

	require.NoError(t, err)
	_, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "test-ns", metav1.GetOptions{})
	assert.True(t, errors.IsNotFound(getErr))
}

func TestDelete_ImportedSharedClusterMode_ShouldSucceed(t *testing.T) {
	factory := newMockClientFactory()
	factory.SetError(assert.AnError)
	p := newPlugin(factory, testLogger())

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cluster_id":    "BCS-K8S-00001",
		"name":          "test-ns",
		"instance_type": string(types.InstanceTypeImported),
		"cluster_mode":  "shared",
	})

	assert.NoError(t, err)
}

func TestGet_K8sInternalError_ShouldWrap(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	fakeClient.PrependReactor("get", "namespaces", func(a clientgotesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.NewInternalError(fmt.Errorf("apiserver"))
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())
	_, err := p.Get(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "test-ns",
	})
	require.Error(t, err)
	pe, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pe.Code)
}

func TestCreate_PrecheckForbidden_ShouldContinueAndSucceed(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	fakeClient.PrependReactor("get", "namespaces", forbidOnceOnGet())
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "precheck-forbidden-ns",
		"cluster_mode": "independent",
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "precheck-forbidden-ns", output.Name)

	created, getErr := fakeClient.CoreV1().Namespaces().Get(context.Background(), "precheck-forbidden-ns", metav1.GetOptions{})
	require.NoError(t, getErr)
	assert.Equal(t, "precheck-forbidden-ns", created.Name)
}

func TestCreate_ConflictWithUnmanagedNamespace_ShouldReturnNotOwned(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "conflict-unmanaged-ns"},
	})
	fakeClient.PrependReactor("get", "namespaces", forbidOnceOnGet())
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "conflict-unmanaged-ns",
	})

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotOwned)
}

func TestCreate_ConflictWithInvisibleNamespace_ShouldReturnNotOwned(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "conflict-invisible-ns"},
	})
	fakeClient.PrependReactor("get", "namespaces", func(clientgotesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.NewForbidden(
			schema.GroupResource{Resource: "namespaces"}, "conflict-invisible-ns", fmt.Errorf("denied"),
		)
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "conflict-invisible-ns",
	})

	assert.Nil(t, result)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeResourceNotOwned)
	assert.Contains(t, pluginErr.Message, "already exists")
	assert.Contains(t, pluginErr.Message, "Forbidden")
	assert.Contains(t, pluginErr.Message, "cannot verify")
	assert.NotContains(t, pluginErr.Message, "in namespace")
	assert.Contains(t, pluginErr.Details, "denied")
}

func TestCreate_ConflictWithManagedNamespace_ShouldSucceedIdempotently(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "conflict-managed-ns",
			Annotations: map[string]string{testManagedByAnnotation: testManagedByValue},
		},
	})
	fakeClient.PrependReactor("get", "namespaces", forbidOnceOnGet())
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
		"name":       "conflict-managed-ns",
	})

	require.NoError(t, err)
	output, ok := result.(*types.NamespaceOutput)
	require.True(t, ok)
	assert.Equal(t, "conflict-managed-ns", output.Name)
}

func TestCreate_PrecheckInternalError_ShouldWrapAndNotCreate(t *testing.T) {
	factory := newMockClientFactory()
	fakeClient := fake.NewClientset()
	fakeClient.PrependReactor("get", "namespaces", func(a clientgotesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.NewInternalError(fmt.Errorf("apiserver"))
	})
	factory.SetClient("BCS-K8S-00001", fakeClient)
	p := newPlugin(factory, testLogger())

	result, err := p.Create(context.Background(), map[string]interface{}{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "precheck-internal-ns",
		"cluster_mode": "independent",
	})

	assert.Nil(t, result)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pluginErr.Code)
	assert.Contains(t, err.Error(), "failed to check namespace existence")

	for _, action := range fakeClient.Actions() {
		assert.False(t, action.Matches("create", "namespaces"))
	}
}
