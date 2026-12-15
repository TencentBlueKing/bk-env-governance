// Package cluster provides package functionality.
package cluster

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/version"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// ==================== Mock 实现 ====================

// mockBCSClient 用于测试的 BCS 客户端
type mockBCSClient struct {
	clusterInfo        map[string]*bcs.ClusterInfo
	k8sClients         map[string]kubernetes.Interface
	getInfoErr         error
	k8sErr             error
	createClusterResp  *bcs.CreateClusterResponse
	createClusterErr   error
	createClusterCalls int
	lastCreateReq      *bcs.CreateClusterRequest
}

func newMockBCSClient() *mockBCSClient {
	return &mockBCSClient{
		clusterInfo: make(map[string]*bcs.ClusterInfo),
		k8sClients:  make(map[string]kubernetes.Interface),
	}
}

func (m *mockBCSClient) CreateCluster(
	ctx context.Context,
	req *bcs.CreateClusterRequest,
) (*bcs.CreateClusterResponse, error) {
	m.createClusterCalls++
	m.lastCreateReq = req
	if m.createClusterErr != nil {
		return nil, m.createClusterErr
	}
	if m.createClusterResp != nil {
		return m.createClusterResp, nil
	}
	return nil, fmt.Errorf("create cluster response not configured")
}

func (m *mockBCSClient) GetClusterInfo(ctx context.Context, clusterID string) (*bcs.ClusterInfo, error) {
	if m.getInfoErr != nil {
		return nil, m.getInfoErr
	}
	if info, ok := m.clusterInfo[clusterID]; ok {
		return info, nil
	}
	return nil, fmt.Errorf("cluster %s not found", clusterID)
}

func (m *mockBCSClient) K8sClient(clusterID string) (kubernetes.Interface, error) {
	if m.k8sErr != nil {
		return nil, m.k8sErr
	}
	if client, ok := m.k8sClients[clusterID]; ok {
		return client, nil
	}
	// 返回一个 fake client
	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset()
	// 设置 server version
	fakeDiscovery, ok := fakeClient.Discovery().(*fakediscovery.FakeDiscovery)
	if ok {
		fakeDiscovery.FakedServerVersion = &version.Info{
			GitVersion: "v1.25.0",
		}
	}
	m.k8sClients[clusterID] = fakeClient
	return fakeClient, nil
}

func (m *mockBCSClient) SetCreateClusterResponse(resp *bcs.CreateClusterResponse) {
	m.createClusterResp = resp
}

func (m *mockBCSClient) SetClusterInfo(clusterID string, info *bcs.ClusterInfo) {
	m.clusterInfo[clusterID] = info
}

func (m *mockBCSClient) SetK8sClient(clusterID string, client kubernetes.Interface) {
	m.k8sClients[clusterID] = client
}

func (m *mockBCSClient) SetGetInfoError(err error) {
	m.getInfoErr = err
}

func (m *mockBCSClient) SetK8sError(err error) {
	m.k8sErr = err
}

// testLogger 返回测试用的 logger
func testLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

// ==================== 插件创建测试 ====================

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	// 测试场景：创建 Cluster 插件
	// 预期结果：返回有效的插件实例

	bcsClient := newMockBCSClient()
	logger := testLogger()

	p := New(bcsClient, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeCluster, p.ComponentType())
}

func TestNew_ShouldImplementPluginInterface(t *testing.T) {
	// 测试场景：验证插件实现了 Plugin 接口
	// 预期结果：可以将返回值赋给 Plugin 接口

	bcsClient := newMockBCSClient()
	logger := testLogger()

	var _ = New(bcsClient, logger)
}

// ==================== 模版定义测试 ====================

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	// 测试场景：验证模版元数据正确
	// 预期结果：Name、DisplayName、ComponentType 等字段正确

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	tmpl := p.Template()

	assert.Equal(t, "cluster", tmpl.Name)
	assert.Equal(t, "BCS 集群", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeCluster), tmpl.ComponentType)
	assert.Equal(t, "v1.0.5", tmpl.Version)
	assert.Equal(t, "resource", tmpl.Layer)
}

func TestTemplate_ShouldHaveCorrectInstanceTypes(t *testing.T) {
	// 测试场景：验证 InstanceTypes 定义正确
	// 预期结果：支持 imported 和 managed 实例类型，包含 Create/Delete/Get/HealthCheck，不包含 Update

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	tmpl := p.Template()

	assert.NotNil(t, tmpl.InstanceTypes)
	importedType, ok := tmpl.InstanceTypes["imported"]
	require.True(t, ok, "应该有 imported 实例类型")
	assert.NotNil(t, importedType.Lifecycle.Create)
	assert.NotNil(t, importedType.Lifecycle.Delete)
	assert.NotNil(t, importedType.Lifecycle.Get)
	assert.NotNil(t, importedType.Lifecycle.HealthCheck)
	assert.Nil(t, importedType.Lifecycle.Update) // 不支持更新

	managedType, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok, "应该有 managed 实例类型")
	assert.NotNil(t, managedType.Lifecycle.Create)
	assert.NotNil(t, managedType.Lifecycle.Delete)
	assert.NotNil(t, managedType.Lifecycle.Get)
	assert.NotNil(t, managedType.Lifecycle.HealthCheck)
	assert.Nil(t, managedType.Lifecycle.Update)
}

func TestTemplate_ManagedCreateInputSchema_ShouldMatchDesign(t *testing.T) {
	// 测试场景：managed cluster create inputSchema 应符合设计
	// 前置条件：创建 cluster 插件并读取 managed create schema
	// 输入数据：无
	// 预期结果：仅展示指定字段，顺序、默认值和枚举符合 OpenSpec 设计

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	tmpl := p.Template()
	managedType, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok, "应该有 managed 实例类型")
	require.NotNil(t, managedType.Lifecycle.Create)

	schema := managedType.Lifecycle.Create.InputSchema
	require.NotNil(t, schema)
	assert.Equal(t, "object", schema["type"])
	assert.Equal(
		t,
		[]string{"project_id", "cluster_name", "environment", "region", "vpc_id", "version", "nodes"},
		schema["required"],
	)
	assert.Equal(
		t,
		[]string{"project_id", "cluster_name", "environment", "region", "vpc_id", "version", "nodes"},
		schema["ui:order"],
	)

	properties := schema["properties"].(map[string]interface{})
	assert.Len(t, properties, 7)
	assert.Equal(t, "BCS 项目 ", properties["project_id"].(map[string]interface{})["title"])
	environment := properties["environment"].(map[string]interface{})
	assert.Equal(t, "集群环境", environment["title"])
	assert.Equal(t, "stag", environment["default"])
	assert.Equal(t, []string{"stag", "debug", "prod"}, environment["enum"])
	assert.Equal(t, "select", environment["ui:component"].(map[string]interface{})["name"])
	assert.NotEmpty(t, environment["ui:component"].(map[string]interface{})["datasource"])

	version := properties["version"].(map[string]interface{})
	assert.Equal(t, "1.30.0", version["default"])
	assert.Equal(t, []string{"1.30.0", "1.32.2", "1.34.1"}, version["enum"])
	assert.Equal(t, "select", version["ui:component"].(map[string]interface{})["name"])
	assert.NotEmpty(t, version["ui:component"].(map[string]interface{})["datasource"])

	assert.NotContains(t, properties, "os")
	nodes := properties["nodes"].(map[string]interface{})
	assert.Equal(t, float64(1), nodes["minItems"])
	assert.False(t, nodes["showIndex"].(bool))
	assert.NotContains(t, properties, "business_id")
	assert.NotContains(t, properties, "creator")
	assert.NotContains(t, properties, "provider")
	assert.NotContains(t, properties, "manage_type")
}

func TestTemplate_ShouldHaveNoDependencies(t *testing.T) {
	// 测试场景：Cluster 是顶层资源，无依赖

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	tmpl := p.Template()

	// ComponentTypeDependencies 已移除，不再有类型约束
	assert.NotNil(t, tmpl)
}

// ==================== Capabilities 测试 ====================

func TestCapabilities_ShouldMatchInstanceTypes(t *testing.T) {
	// 测试场景：Capabilities 应从 InstanceTypes 自动生成
	// 预期结果：支持 imported 实例类型

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	caps := p.Capabilities()

	assert.Contains(t, caps.SupportedInstanceTypes, "imported")
	assert.Contains(t, caps.SupportedInstanceTypes, "managed")
	assert.NotContains(t, caps.SupportedInstanceTypes, "derived") // 不支持 derived
}

// ==================== Create (imported) 操作测试 ====================

func TestCreate_Imported_WithValidConfig_ShouldSucceed(t *testing.T) {
	// 测试场景：使用有效配置通过 Create 导入集群（instance_type=imported）
	// 预期结果：成功导入并返回集群信息

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-00001", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-00001",
		ClusterName: "test-cluster",
		Status:      "running",
		Provider:    "bcs",
		Region:      "ap-guangzhou",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id":    "BCS-K8S-00001",
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-00001", output.ClusterID)
	assert.Equal(t, "test-cluster", output.ClusterName)
	assert.Equal(t, "running", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "bcs", output.Provider)
	assert.Equal(t, "ap-guangzhou", output.Region)
}

func TestCreate_Imported_WithMissingClusterID_ShouldReturnError(t *testing.T) {
	// 测试场景：缺少 cluster_id
	// 预期结果：返回验证错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"instance_type": "imported",
		// 缺少 cluster_id
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestCreate_Imported_ClusterNotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：集群不存在
	// 预期结果：返回错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id":    "non-existent-cluster",
		"instance_type": "imported",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
}

func TestCreate_Managed_WithValidConfig_ShouldCreateClusterAndReturnOutput(t *testing.T) {
	// 测试场景：使用有效配置通过 managed Create 创建 BCS 托管集群
	// 前置条件：BCS create_cluster 返回 clusterID 和 taskID
	// 输入数据：managed 表单字段 + business_id/creator 上下文
	// 预期结果：按默认值组装 BCS payload，返回 cluster_id、task_id、task_status 和未就绪状态

	bcsClient := newMockBCSClient()
	bcsClient.SetCreateClusterResponse(&bcs.CreateClusterResponse{
		Data: bcs.CreateClusterData{
			ClusterID:   "BCS-K8S-16026",
			ClusterName: "joeecai-test",
			Provider:    "tencentCloud",
			Region:      "ap-nanjing",
			VpcID:       "vpc-faovacc5",
			ProjectID:   "1a193c8b5de5440a887a1c5126ceea77",
			BusinessID:  "100148",
			ManageType:  "MANAGED_CLUSTER",
			Status:      "INITIALIZATION",
		},
		Task: bcs.CreateClusterTask{TaskID: "task-1", Status: "INITIALIZING"},
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"instance_type": "managed",
		"project_id":    "1a193c8b5de5440a887a1c5126ceea77",
		"business_id":   "100148",
		"creator":       "joeecai",
		"cluster_name":  "joeecai-test",
		"environment":   "stag",
		"region":        "ap-nanjing",
		"vpc_id":        "vpc-faovacc5",
		"version":       "1.30.0",
		"nodes":         []string{"198.51.100.23"},
	})

	require.NoError(t, err)
	assert.Equal(t, 1, bcsClient.createClusterCalls)
	require.NotNil(t, bcsClient.lastCreateReq)
	assert.Equal(t, "1a193c8b5de5440a887a1c5126ceea77", bcsClient.lastCreateReq.ProjectID)
	assert.Equal(t, "100148", bcsClient.lastCreateReq.BusinessID)
	assert.Equal(t, "joeecai", bcsClient.lastCreateReq.Creator)
	assert.Equal(t, "k8s", bcsClient.lastCreateReq.EngineType)
	assert.Equal(t, true, bcsClient.lastCreateReq.IsExclusive)
	assert.Equal(t, "single", bcsClient.lastCreateReq.ClusterType)
	assert.Equal(t, "MANAGED_CLUSTER", bcsClient.lastCreateReq.ManageType)
	assert.Equal(t, "tencentCloud", bcsClient.lastCreateReq.Provider)
	assert.Equal(t, "created by bk-env", bcsClient.lastCreateReq.Description)
	assert.Equal(t, "overlay", bcsClient.lastCreateReq.NetworkType)
	assert.Equal(t, "tke-route-eni", bcsClient.lastCreateReq.NetworkSettings.NetworkMode)
	assert.Equal(t, 2048, bcsClient.lastCreateReq.NetworkSettings.CidrStep)
	assert.Equal(t, 64, bcsClient.lastCreateReq.NetworkSettings.MaxNodePodNum)
	assert.Equal(t, 128, bcsClient.lastCreateReq.NetworkSettings.MaxServiceNum)
	assert.Equal(t, false, bcsClient.lastCreateReq.NetworkSettings.EnableVPCCni)
	assert.Equal(t, true, bcsClient.lastCreateReq.NetworkSettings.IsStaticIPMode)
	assert.Equal(t, 300, bcsClient.lastCreateReq.NetworkSettings.ClaimExpiredSeconds)
	assert.Empty(t, bcsClient.lastCreateReq.Master)
	assert.Equal(t, []string{"198.51.100.23"}, bcsClient.lastCreateReq.Nodes)
	assert.Empty(t, bcsClient.lastCreateReq.ClusterBasicSettings.OS)

	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-16026", output.ClusterID)
	assert.Equal(t, "joeecai-test", output.ClusterName)
	assert.Equal(t, "task-1", output.TaskID)
	assert.Equal(t, "INITIALIZING", output.TaskStatus)
	assert.Equal(t, "vpc-faovacc5", output.VpcID)
	assert.Equal(t, "1a193c8b5de5440a887a1c5126ceea77", output.ProjectID)
	assert.Equal(t, "100148", output.BusinessID)
	assert.Equal(t, "MANAGED_CLUSTER", output.ManageType)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "INITIALIZATION", output.Status.Phase)
}

func TestCreate_Managed_WithExistingClusterID_ShouldNotCreateAgain(t *testing.T) {
	// 测试场景：managed Create 重试时已有 cluster_id
	// 前置条件：rawConfig 中已有 cluster_id，BCS 中可查到集群信息
	// 输入数据：managed 配置包含 cluster_id
	// 预期结果：不重复调用 create_cluster，直接 GetClusterInfo 并返回输出

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-16026", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-16026",
		ClusterName: "joeecai-test",
		Status:      "RUNNING",
		Provider:    "tencentCloud",
		Region:      "ap-nanjing",
		VpcId:       "vpc-faovacc5",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"instance_type": "managed",
		"cluster_id":    "BCS-K8S-16026",
	})

	require.NoError(t, err)
	assert.Equal(t, 0, bcsClient.createClusterCalls)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-16026", output.ClusterID)
	assert.True(t, output.Status.Ready)
}

func TestCreate_Managed_WithOutputValuesClusterID_ShouldNotCreateAgain(t *testing.T) {
	// 测试场景：managed Create 重试时 cluster_id 仅存在于 output_values
	// 前置条件：output_values 中已有上次创建返回的 cluster_id 和任务元数据
	// 输入数据：managed 表单字段 + output_values
	// 预期结果：不重复调用 create_cluster，返回输出保留必要创建元数据和最新状态，不从 output_values 恢复 task_status

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-16026", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-16026",
		ClusterName: "joeecai-test",
		Status:      "RUNNING",
		Provider:    "tencentCloud",
		Region:      "ap-nanjing",
		VpcId:       "vpc-faovacc5",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Create(context.Background(), map[string]interface{}{
		"instance_type": "managed",
		"project_id":    "1a193c8b5de5440a887a1c5126ceea77",
		"business_id":   "100148",
		"vpc_id":        "vpc-faovacc5",
		"output_values": map[string]interface{}{
			"cluster_id":  "BCS-K8S-16026",
			"task_id":     "task-1",
			"task_status": "INITIALIZING",
			"manage_type": "MANAGED_CLUSTER",
		},
	})

	require.NoError(t, err)
	assert.Equal(t, 0, bcsClient.createClusterCalls)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-16026", output.ClusterID)
	assert.Equal(t, "vpc-faovacc5", output.VpcID)
	assert.Equal(t, "1a193c8b5de5440a887a1c5126ceea77", output.ProjectID)
	assert.Equal(t, "100148", output.BusinessID)
	assert.Equal(t, "MANAGED_CLUSTER", output.ManageType)
	assert.Equal(t, "task-1", output.TaskID)
	assert.Empty(t, output.TaskStatus)
	assert.True(t, output.Status.Ready)
}

// ==================== Get 操作测试 ====================

func TestGet_Managed_WithRunningCluster_ShouldReturnReady(t *testing.T) {
	// 测试场景：managed Get 查询 RUNNING 集群
	// 前置条件：BCS 返回 RUNNING 状态
	// 预期结果：返回 status.ready=true，状态转换与 imported 一致

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-16026", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-16026",
		ClusterName: "joeecai-test",
		Status:      "RUNNING",
		Provider:    "tencentCloud",
		Region:      "ap-nanjing",
		VpcId:       "vpc-faovacc5",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"instance_type": "managed",
		"cluster_id":    "BCS-K8S-16026",
	})

	require.NoError(t, err)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-16026", output.ClusterID)
	assert.Equal(t, "RUNNING", output.Status.Phase)
	assert.True(t, output.Status.Ready)
}

func TestGet_Managed_WithInitializingCluster_ShouldReturnNotReady(t *testing.T) {
	// 测试场景：managed Get 查询非 RUNNING 集群
	// 前置条件：BCS 返回 INITIALIZATION 状态
	// 预期结果：返回 status.ready=false，并保留原生状态

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-16026", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-16026",
		ClusterName: "joeecai-test",
		Status:      "INITIALIZATION",
		Provider:    "tencentCloud",
		Region:      "ap-nanjing",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Get(context.Background(), map[string]interface{}{
		"instance_type": "managed",
		"cluster_id":    "BCS-K8S-16026",
	})

	require.NoError(t, err)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "INITIALIZATION", output.Status.Phase)
	assert.False(t, output.Status.Ready)
}

func TestDelete_Managed_ShouldReturnSuccessWithoutClusterID(t *testing.T) {
	// 测试场景：删除 managed cluster 组件
	// 前置条件：不传 cluster_id
	// 预期结果：直接返回成功，不调用真实 BCS 删除

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"instance_type": "managed",
	})

	assert.Nil(t, result)
	assert.NoError(t, err)
}

func TestGet_WithExistingCluster_ShouldSucceed(t *testing.T) {
	// 测试场景：获取已存在的集群信息
	// 预期结果：返回集群信息

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-00001", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-00001",
		ClusterName: "test-cluster",
		Status:      "running",
		Provider:    "tke",
		Region:      "ap-beijing",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	}

	result, err := p.Get(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-00001", output.ClusterID)
	assert.Equal(t, "test-cluster", output.ClusterName)
	assert.Equal(t, "running", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "tke", output.Provider)
	assert.Equal(t, "ap-beijing", output.Region)
}

func TestGet_ClusterNotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：获取不存在的集群
	// 预期结果：返回错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "non-existent-cluster",
	}

	result, err := p.Get(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
}

// ==================== Delete 操作测试 ====================

func TestDelete_WithExistingCluster_ShouldSucceed(t *testing.T) {
	// 测试场景：删除集群导入
	// 预期结果：删除成功（幂等操作）

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
}

func TestDelete_WithMissingClusterID_ShouldReturnError(t *testing.T) {
	// 测试场景：缺少 cluster_id
	// 预期结果：返回验证错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{}

	_, err := p.Delete(context.Background(), config)

	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

// ==================== HealthCheck 操作测试 ====================

func TestHealthCheck_Healthy_ShouldReturnTrue(t *testing.T) {
	// 测试场景：健康检查 - 集群可达
	// 预期结果：返回 healthy=true

	bcsClient := newMockBCSClient()
	// 设置 fake K8S client
	//nolint:staticcheck // NewClientset requires apply config generation
	fakeClient := fake.NewSimpleClientset()
	fakeDiscovery, _ := fakeClient.Discovery().(*fakediscovery.FakeDiscovery)
	fakeDiscovery.FakedServerVersion = &version.Info{
		GitVersion: "v1.25.0",
	}
	bcsClient.SetK8sClient("BCS-K8S-00001", fakeClient)

	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Equal(t, "cluster is reachable and healthy", result.Message)
	assert.Contains(t, result.Details, "k8s_version")
}

func TestHealthCheck_K8sClientError_ShouldReturnUnhealthy(t *testing.T) {
	// 测试场景：健康检查 - 无法获取 K8S 客户端
	// 预期结果：返回 healthy=false

	bcsClient := newMockBCSClient()
	bcsClient.SetK8sError(fmt.Errorf("connection refused"))
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err) // HealthCheck 不返回 error，而是通过 result 表示状态
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Message, "unreachable")
}

func TestHealthCheck_MissingClusterID_ShouldReturnError(t *testing.T) {
	// 测试场景：健康检查 - 缺少 cluster_id
	// 预期结果：返回 healthy=false, status=error

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

func TestCreate_Managed_WithMissingRequiredField_ShouldReturnValidationError(t *testing.T) {
	// 测试场景：managed Create 缺少创建必填字段
	// 预期结果：返回校验错误，不调用 BCS create_cluster

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"instance_type": "managed",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)
	assert.Equal(t, 0, bcsClient.createClusterCalls)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

// ==================== Update 操作测试（不支持） ====================

func TestUpdate_ShouldReturnNotSupported(t *testing.T) {
	// 测试场景：调用 Update 操作
	// 预期结果：返回操作不支持错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id": "BCS-K8S-00001",
	}

	result, err := p.Update(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeOperationNotSupported, pluginErr.Code)
}

// ==================== 边界条件测试 ====================

func TestCreate_Imported_WithAllOptionalFields_ShouldSucceed(t *testing.T) {
	// 测试场景：导入时提供所有可选字段
	// 预期结果：成功导入，实际值从 BCS API 获取

	bcsClient := newMockBCSClient()
	bcsClient.SetClusterInfo("BCS-K8S-00001", &bcs.ClusterInfo{
		ClusterID:   "BCS-K8S-00001",
		ClusterName: "actual-cluster-name", // API 返回的实际值
		Status:      "running",
		Provider:    "bcs",
		Region:      "ap-guangzhou",
	})
	logger := testLogger()
	p := New(bcsClient, logger)

	config := map[string]interface{}{
		"cluster_id":    "BCS-K8S-00001",
		"instance_type": "imported",
		"cluster_name":  "user-provided-name", // 用户提供的值（会被 API 覆盖）
		"provider":      "tke",                // 用户提供的值（会被 API 覆盖）
		"region":        "ap-beijing",         // 用户提供的值（会被 API 覆盖）
	}

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	output, ok := result.(*types.ClusterOutput)
	require.True(t, ok)
	// 实际值应从 BCS API 获取
	assert.Equal(t, "actual-cluster-name", output.ClusterName)
	assert.Equal(t, "bcs", output.Provider)
	assert.Equal(t, "ap-guangzhou", output.Region)
}

func TestValidateConfig_NilConfig_ShouldReturnError(t *testing.T) {
	// 测试场景：配置为 nil
	// 预期结果：返回验证错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger).(*clusterPlugin)

	err := p.validateConfig(nil)

	assert.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestValidateConfig_EmptyClusterID_ShouldReturnError(t *testing.T) {
	// 测试场景：cluster_id 为空
	// 预期结果：返回验证错误

	bcsClient := newMockBCSClient()
	logger := testLogger()
	p := New(bcsClient, logger).(*clusterPlugin)

	config := &types.ClusterConfig{
		ClusterID: "",
	}

	err := p.validateConfig(config)

	assert.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestGetClusterInfo_DifferentProviders(t *testing.T) {
	// 测试场景：不同的集群提供商
	// 预期结果：正确返回不同提供商的集群信息

	testCases := []struct {
		name     string
		provider string
		region   string
	}{
		{"BCS provider", "bcs", "ap-guangzhou"},
		{"TKE provider", "tke", "ap-beijing"},
		{"EKS provider", "eks", "us-east-1"},
		{"ACK provider", "ack", "cn-hangzhou"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			bcsClient := newMockBCSClient()
			bcsClient.SetClusterInfo("test-cluster", &bcs.ClusterInfo{
				ClusterID:   "test-cluster",
				ClusterName: "test",
				Status:      "running",
				Provider:    tc.provider,
				Region:      tc.region,
			})
			logger := testLogger()
			p := New(bcsClient, logger)

			config := map[string]interface{}{
				"cluster_id": "test-cluster",
			}

			result, err := p.Get(context.Background(), config)

			require.NoError(t, err)
			output, ok := result.(*types.ClusterOutput)
			require.True(t, ok)
			assert.Equal(t, tc.provider, output.Provider)
			assert.Equal(t, tc.region, output.Region)
		})
	}
}

func TestGetClusterInfo_DifferentStatuses(t *testing.T) {
	// 测试场景：不同的集群状态
	// 预期结果：正确返回不同状态的集群信息

	statuses := []string{"running", "stopped", "error", "unknown", "creating", "deleting"}

	for _, status := range statuses {
		t.Run("status_"+status, func(t *testing.T) {
			bcsClient := newMockBCSClient()
			bcsClient.SetClusterInfo("test-cluster", &bcs.ClusterInfo{
				ClusterID:   "test-cluster",
				ClusterName: "test",
				Status:      status,
				Provider:    "bcs",
				Region:      "ap-guangzhou",
			})
			logger := testLogger()
			p := New(bcsClient, logger)

			config := map[string]interface{}{
				"cluster_id": "test-cluster",
			}

			result, err := p.Get(context.Background(), config)

			require.NoError(t, err)
			output, ok := result.(*types.ClusterOutput)
			require.True(t, ok)
			assert.Equal(t, status, output.Status.Phase)
		})
	}
}

func TestMergeManagedOutput_ShouldPreserveCreateOutputFields(t *testing.T) {
	// 测试场景：托管集群轮询 Get 返回的字段不完整时，应保留创建阶段已有的必要输出字段
	// 前置条件：rawConfig.output_values 包含创建输出，Get 输出缺少 cluster_name/region 等字段
	// 输入数据：rawConfig 和部分 ClusterOutput
	// 预期结果：合并后保留 cluster_name、region、vpc_id、project_id、
	// business_id、manage_type、task_id，不从 output_values 恢复 provider/task_status
	rawConfig := map[string]interface{}{
		"output_values": map[string]interface{}{
			"cluster_name": "managed-cluster",
			"provider":     "tencentCloud",
			"region":       "ap-nanjing",
			"vpc_id":       "vpc-001",
			"project_id":   "project-001",
			"business_id":  "100148",
			"manage_type":  "MANAGED_CLUSTER",
			"task_id":      "task-001",
			"task_status":  "INITIALIZING",
		},
	}

	output := mergeManagedOutput(rawConfig, &types.ClusterOutput{ClusterID: "BCS-K8S-00001"})

	require.NotNil(t, output)
	assert.Equal(t, "managed-cluster", output.ClusterName)
	assert.Empty(t, output.Provider)
	assert.Equal(t, "ap-nanjing", output.Region)
	assert.Equal(t, "vpc-001", output.VpcID)
	assert.Equal(t, "project-001", output.ProjectID)
	assert.Equal(t, "100148", output.BusinessID)
	assert.Equal(t, "MANAGED_CLUSTER", output.ManageType)
	assert.Equal(t, "task-001", output.TaskID)
	assert.Empty(t, output.TaskStatus)
}

// ==================== EnrichConfig ====================

func TestClusterPlugin_EnrichConfig_ManagedCreate_InjectsContextFields(t *testing.T) {
	p := New(newMockBCSClient(), zap.NewNop()).(*clusterPlugin)

	config := map[string]interface{}{
		"instance_type": string(types.InstanceTypeManaged),
	}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator: "joeecai",
		RequestContext: map[string]string{
			"business_id": "100148",
		},
	})

	require.Equal(t, "joeecai", config["creator"])
	assert.Equal(t, "100148", config["business_id"])
}

func TestClusterPlugin_EnrichConfig_ImportedCreate_NoOp(t *testing.T) {
	p := New(newMockBCSClient(), zap.NewNop()).(*clusterPlugin)

	config := map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
	}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator: "joeecai",
		RequestContext: map[string]string{
			"business_id": "100148",
		},
	})

	_, hasCreator := config["creator"]
	assert.False(t, hasCreator)
}
