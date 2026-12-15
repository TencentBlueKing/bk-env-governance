// Package helmrelease provides package functionality.
package helmrelease

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// ==================== Mock 实现 ====================

// mockHelmManagerClient 用于测试的 Helm Manager 客户端
type mockHelmManagerClient struct {
	upgradeErr         error
	uninstallErr       error
	getDetailResult    *bcs.ReleaseDetail
	getDetailErr       error
	getStatusResult    interface{}
	getStatusErr       error
	lastUpgradeReq     *bcs.UpgradeReleaseReq
	lastUninstallReq   *bcs.UninstallReleaseReq
	lastGetReq         *bcs.GetReleaseReq
	upgradeCalled      bool
	uninstallCalled    bool
	getDetailCalled    bool
	uninstallCallCount int
}

// UpgradeRelease 模拟升级 Helm Release
func (m *mockHelmManagerClient) UpgradeRelease(_ context.Context, req *bcs.UpgradeReleaseReq) error {
	m.upgradeCalled = true
	m.lastUpgradeReq = req
	return m.upgradeErr
}

// UninstallRelease 模拟卸载 Helm Release
func (m *mockHelmManagerClient) UninstallRelease(_ context.Context, req *bcs.UninstallReleaseReq) error {
	m.uninstallCalled = true
	m.uninstallCallCount++
	m.lastUninstallReq = req
	return m.uninstallErr
}

// GetReleaseDetail 模拟获取 Helm Release 详情
func (m *mockHelmManagerClient) GetReleaseDetail(
	_ context.Context,
	req *bcs.GetReleaseReq,
) (*bcs.ReleaseDetail, error) {
	m.getDetailCalled = true
	m.lastGetReq = req
	return m.getDetailResult, m.getDetailErr
}

// GetReleaseStatus 模拟获取 Helm Release 状态
func (m *mockHelmManagerClient) GetReleaseStatus(_ context.Context, _ *bcs.GetReleaseReq) (interface{}, error) {
	return m.getStatusResult, m.getStatusErr
}

// ==================== 辅助函数 ====================

// testLogger 返回测试用的 logger
func testLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

// testReleaseDetail 返回标准的已部署 ReleaseDetail
func testReleaseDetail() *bcs.ReleaseDetail {
	return &bcs.ReleaseDetail{
		Name:         "my-app",
		Namespace:    "default",
		Revision:     1,
		Status:       "deployed",
		Chart:        "nginx",
		ChartVersion: "1.0.0",
		AppVersion:   "1.20.0",
		Repo:         "my-repo",
		UpdateTime:   "2026-01-01T00:00:00Z",
	}
}

// fullConfig 返回完整的测试配置
func fullConfig() map[string]interface{} {
	return map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
		"repository":   "my-repo",
		"chart":        "nginx",
		"version":      "1.0.0",
		"values":       "key: value",
		"args":         []string{"--set", "foo=bar"},
		"operator":     "tester",
	}
}

// minimalConfig 返回仅包含必填字段的测试配置
func minimalConfig() map[string]interface{} {
	return map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
		"repository":   "my-repo",
		"chart":        "nginx",
	}
}

// ==================== 插件创建测试 ====================

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	// 测试场景：创建 Helm Release 插件
	// 预期结果：返回有效的插件实例

	mock := &mockHelmManagerClient{}
	logger := testLogger()

	p := New(mock, logger)

	assert.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeHelmRelease, p.ComponentType())
}

func TestNew_ShouldImplementPluginInterface(t *testing.T) {
	// 测试场景：验证插件实现了 Plugin 接口
	// 预期结果：可以将返回值赋给 Plugin 接口

	mock := &mockHelmManagerClient{}
	logger := testLogger()

	var _ = New(mock, logger)
}

// ==================== 模版定义测试 ====================

func TestTemplate_ShouldHaveCorrectMetadata(t *testing.T) {
	// 测试场景：验证模版元数据正确
	// 预期结果：Name、Category、ComponentType 等字段正确

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	tmpl := p.Template()

	assert.Equal(t, "helm-release", tmpl.Name)
	assert.Equal(t, "Helm Release", tmpl.DisplayName)
	assert.Equal(t, string(types.ComponentTypeHelmRelease), tmpl.ComponentType)
	assert.Equal(t, "v1.0.3", tmpl.Version)
	assert.Equal(t, "application", tmpl.Layer)
	assert.Nil(t, tmpl.Application)
}

func TestTemplate_ShouldHaveCorrectInstanceTypes(t *testing.T) {
	// 测试场景：验证 InstanceTypes 定义正确
	// 预期结果：只支持 "managed" 实例类型，不支持 "imported" 和 "derived"

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	tmpl := p.Template()
	instanceTypes := tmpl.InstanceTypes

	assert.NotNil(t, instanceTypes["managed"])
	assert.Nil(t, instanceTypes["imported"]) // 不支持导入
	assert.Nil(t, instanceTypes["derived"])  // 不支持派生
}

// ==================== Capabilities 测试 ====================

func TestCapabilities_ShouldMatchInstanceTypes(t *testing.T) {
	// 测试场景：Capabilities 应从 InstanceTypes 自动生成
	// 预期结果：SupportedInstanceTypes 只含 "managed"，不含 "imported"/"derived"

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	caps := p.Capabilities()

	assert.Contains(t, caps.SupportedInstanceTypes, "managed")
	assert.NotContains(t, caps.SupportedInstanceTypes, "imported")
	assert.NotContains(t, caps.SupportedInstanceTypes, "derived")
}

// ==================== ComponentType 测试 ====================

func TestHelmReleasePlugin_ComponentType(t *testing.T) {
	// 测试场景：验证 ComponentType 返回值
	// 预期结果：返回 "helm_release"

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	assert.Equal(t, types.ComponentTypeHelmRelease, p.ComponentType())
}

// ==================== Create 操作测试 ====================

func TestHelmReleasePlugin_Create_ValidConfig_ShouldReturnProgressing(t *testing.T) {
	// 测试场景：使用完整有效配置创建 Helm Release
	// 前置条件：Helm Manager API 正常返回
	// 预期结果：调用 UpgradeRelease 成功后返回 ComponentReady=false（progressing），
	// 不再链式调用 GetReleaseDetail，由 task-server 轮询 Get 动作获取最终状态

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	result, err := p.Create(context.Background(), fullConfig())

	require.NoError(t, err)
	require.NotNil(t, result)

	// 验证调用了 UpgradeRelease
	assert.True(t, mock.upgradeCalled)

	// 验证不再链式调用 GetReleaseDetail
	assert.False(t, mock.getDetailCalled)

	// 验证 UpgradeRelease 请求参数
	assert.Equal(t, "test-project", mock.lastUpgradeReq.ProjectCode)
	assert.Equal(t, "BCS-K8S-00001", mock.lastUpgradeReq.ClusterID)
	assert.Equal(t, "default", mock.lastUpgradeReq.Namespace)
	assert.Equal(t, "my-app", mock.lastUpgradeReq.Name)
	assert.Equal(t, "my-repo", mock.lastUpgradeReq.Repository)
	assert.Equal(t, "nginx", mock.lastUpgradeReq.Chart)
	assert.Equal(t, "1.0.0", mock.lastUpgradeReq.Version)
	assert.Equal(t, []string{"key: value"}, mock.lastUpgradeReq.Values)

	// 验证输出：异步中间状态
	output, ok := result.(*types.HelmReleaseOutput)
	require.True(t, ok)
	assert.Equal(t, "my-app", output.ReleaseName)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, "my-repo", output.Repo)
	assert.Equal(t, "nginx", output.Chart)
	assert.Equal(t, "1.0.0", output.ChartVersion)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "progressing", output.Status.Phase)
	assert.Contains(t, output.Status.Message, "waiting for resources to be ready")
}

func TestHelmReleasePlugin_Create_MinimalConfig_ShouldReturnProgressing(t *testing.T) {
	// 测试场景：使用仅包含必填字段的配置创建 Helm Release
	// 预期结果：返回 ComponentReady=false（progressing）

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	result, err := p.Create(context.Background(), minimalConfig())

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, mock.upgradeCalled)
	assert.False(t, mock.getDetailCalled)

	output, ok := result.(*types.HelmReleaseOutput)
	require.True(t, ok)
	assert.Equal(t, "my-app", output.ReleaseName)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "progressing", output.Status.Phase)
	assert.Nil(t, mock.lastUpgradeReq.Values) // 无 values 时不应传数组
}

func TestHelmReleasePlugin_Create_MissingRequiredField_ShouldReturnError(t *testing.T) {
	// 测试场景：缺少必填字段 release_name
	// 预期结果：返回 VALIDATION_ERROR

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		// 缺少 release_name
		"repository": "my-repo",
		"chart":      "nginx",
	}

	result, err := p.Create(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestHelmReleasePlugin_Create_InvalidConfigFormat_ShouldReturnError(t *testing.T) {
	// 测试场景：传入 nil 配置
	// 预期结果：返回 VALIDATION_ERROR

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	result, err := p.Create(context.Background(), nil)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestHelmReleasePlugin_Create_APIError_ShouldReturnError(t *testing.T) {
	// 测试场景：UpgradeRelease API 调用失败
	// 预期结果：返回 INTERNAL_ERROR

	mock := &mockHelmManagerClient{
		upgradeErr: fmt.Errorf("helm manager API timeout"),
	}
	logger := testLogger()
	p := New(mock, logger)

	result, err := p.Create(context.Background(), fullConfig())

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pluginErr.Code)
}

// ==================== Update 操作测试 ====================

func TestHelmReleasePlugin_Update_ValidConfig_ShouldReturnProgressing(t *testing.T) {
	// 测试场景：使用有效配置更新 Helm Release
	// 前置条件：Release 已存在，Helm Manager API 正常
	// 预期结果：调用 UpgradeRelease 后返回 ComponentReady=false（progressing），
	// 不再链式调用 GetReleaseDetail

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	config := fullConfig()
	config["version"] = "2.0.0"

	result, err := p.Update(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, result)

	assert.True(t, mock.upgradeCalled)
	assert.False(t, mock.getDetailCalled)

	output, ok := result.(*types.HelmReleaseOutput)
	require.True(t, ok)
	assert.Equal(t, "2.0.0", output.ChartVersion)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "progressing", output.Status.Phase)
}

func TestHelmReleasePlugin_Update_APIError_ShouldReturnError(t *testing.T) {
	// 测试场景：UpgradeRelease API 调用失败
	// 预期结果：返回 INTERNAL_ERROR

	mock := &mockHelmManagerClient{
		upgradeErr: fmt.Errorf("network error"),
	}
	logger := testLogger()
	p := New(mock, logger)

	result, err := p.Update(context.Background(), fullConfig())

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pluginErr.Code)
}

// ==================== Delete 操作测试 ====================

func TestHelmReleasePlugin_Delete_RevisionZero_ShouldSucceed(t *testing.T) {
	// 测试场景：outputValues 中 revision 为 0
	// 预期结果：直接返回成功，不查询 release，不调用卸载

	mock := &mockHelmManagerClient{}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
		"revision":     float64(0),
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
	assert.False(t, mock.getDetailCalled)
	assert.False(t, mock.uninstallCalled)
}

func TestHelmReleasePlugin_Delete_Exists_ShouldSucceed(t *testing.T) {
	// 测试场景：删除已存在的 Helm Release
	// 预期结果：先查询 release，再成功卸载，返回 nil

	mock := &mockHelmManagerClient{
		getDetailResult: testReleaseDetail(),
		uninstallErr:    nil,
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
	assert.True(t, mock.getDetailCalled)
	assert.True(t, mock.uninstallCalled)
	assert.Equal(t, 1, mock.uninstallCallCount)
	assert.Equal(t, "test-project", mock.lastGetReq.ProjectCode)
	assert.Equal(t, "my-app", mock.lastUninstallReq.Name)
}

func TestHelmReleasePlugin_Delete_GetNotFound_ShouldSucceed(t *testing.T) {
	// 测试场景：删除前查询发现 release 不存在
	// 预期结果：直接返回成功，不调用卸载

	mock := &mockHelmManagerClient{
		getDetailErr: fmt.Errorf("release not found"),
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
	assert.True(t, mock.getDetailCalled)
	assert.False(t, mock.uninstallCalled)
}

func TestHelmReleasePlugin_Delete_UninstallNotFound_ShouldSucceed(t *testing.T) {
	// 测试场景：删除前查询存在，但卸载时返回 not found
	// 预期结果：兜底按成功处理

	mock := &mockHelmManagerClient{
		getDetailResult: testReleaseDetail(),
		uninstallErr:    fmt.Errorf("release not found"),
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	_, err := p.Delete(context.Background(), config)

	assert.NoError(t, err)
	assert.True(t, mock.getDetailCalled)
	assert.True(t, mock.uninstallCalled)
}

func TestHelmReleasePlugin_Delete_APIError_ShouldReturnError(t *testing.T) {
	// 测试场景：卸载 API 返回非 "not found" 错误
	// 预期结果：返回 INTERNAL_ERROR

	mock := &mockHelmManagerClient{
		getDetailResult: testReleaseDetail(),
		uninstallErr:    fmt.Errorf("permission denied"),
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	_, err := p.Delete(context.Background(), config)

	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeInternalError, pluginErr.Code)
}

// ==================== Get 操作测试 ====================

func TestHelmReleasePlugin_Get_Exists_ShouldReturnOutput(t *testing.T) {
	// 测试场景：获取已存在的 Helm Release 信息
	// 预期结果：返回 HelmReleaseOutput

	detail := testReleaseDetail()
	mock := &mockHelmManagerClient{
		getDetailResult: detail,
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.Get(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.HelmReleaseOutput)
	require.True(t, ok)
	assert.Equal(t, "my-app", output.ReleaseName)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, int64(1), output.Revision)
	assert.Equal(t, "nginx", output.Chart)
	assert.Equal(t, "1.0.0", output.ChartVersion)
	assert.True(t, output.Status.Ready)
}

func TestHelmReleasePlugin_Get_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：获取不存在的 Helm Release
	// 预期结果：返回 RESOURCE_NOT_FOUND

	mock := &mockHelmManagerClient{
		getDetailErr: fmt.Errorf("release not found"),
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.Get(context.Background(), config)

	assert.Nil(t, result)
	assert.Error(t, err)

	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeResourceNotFound, pluginErr.Code)
}

// ==================== HealthCheck 操作测试 ====================

func TestHelmReleasePlugin_HealthCheck_Deployed_ShouldReturnHealthy(t *testing.T) {
	// 测试场景：Release 状态为 deployed
	// 预期结果：healthy=true

	detail := testReleaseDetail()
	detail.Status = "deployed"
	mock := &mockHelmManagerClient{
		getDetailResult: detail,
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Contains(t, result.Message, "deployed")
	assert.Equal(t, "my-app", result.Details["release_name"])
	assert.Equal(t, "default", result.Details["namespace"])
}

func TestHelmReleasePlugin_HealthCheck_Failed_ShouldReturnUnhealthy(t *testing.T) {
	// 测试场景：Release 状态为 failed
	// 预期结果：healthy=false, status=unhealthy

	detail := testReleaseDetail()
	detail.Status = "failed"
	detail.Message = "install failed: timed out"
	mock := &mockHelmManagerClient{
		getDetailResult: detail,
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
}

func TestHelmReleasePlugin_HealthCheck_PendingInstall_ShouldReturnUnhealthy(t *testing.T) {
	// 测试场景：Release 状态为 pending-install
	// 预期结果：healthy=false, status=unhealthy

	detail := testReleaseDetail()
	detail.Status = "pending-install"
	mock := &mockHelmManagerClient{
		getDetailResult: detail,
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
}

func TestHelmReleasePlugin_HealthCheck_APIError_ShouldReturnError(t *testing.T) {
	// 测试场景：GetReleaseDetail API 调用失败
	// 预期结果：healthy=false, status=error

	mock := &mockHelmManagerClient{
		getDetailErr: fmt.Errorf("connection refused"),
	}
	logger := testLogger()
	p := New(mock, logger)

	config := map[string]interface{}{
		"project_code": "test-project",
		"cluster_id":   "BCS-K8S-00001",
		"namespace":    "default",
		"release_name": "my-app",
	}

	result, err := p.HealthCheck(context.Background(), config)

	require.NoError(t, err) // HealthCheck 不返回 error，而是通过 result 表示
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
	assert.Contains(t, result.Message, "connection refused")
}

// ==================== toUnifiedStatus 测试 ====================

func TestToUnifiedStatus_Deployed(t *testing.T) {
	// 测试场景：deployed 状态映射
	// 预期结果：Ready=true, Phase="deployed"

	status := toUnifiedStatus("deployed", "")

	assert.True(t, status.Ready)
	assert.Equal(t, "deployed", status.Phase)
}

func TestToUnifiedStatus_Failed(t *testing.T) {
	// 测试场景：failed 状态映射
	// 预期结果：Ready=false, Phase="failed"

	status := toUnifiedStatus("failed", "install failed: timed out")

	assert.False(t, status.Ready)
	assert.Equal(t, "failed", status.Phase)
	assert.Equal(t, "install failed: timed out", status.Message)
}

func TestToUnifiedStatus_FailedUpgrade(t *testing.T) {
	// 测试场景：failed-upgrade 状态映射
	// 预期结果：Ready=false, Phase="failed"

	status := toUnifiedStatus("failed-upgrade", "upgrade failed: webhook denied")

	assert.False(t, status.Ready)
	assert.Equal(t, "failed", status.Phase)
	assert.Equal(t, "upgrade failed: webhook denied", status.Message)
}

func TestToUnifiedStatus_PendingInstall(t *testing.T) {
	// 测试场景：pending-install 状态映射
	// 预期结果：Phase="progressing"

	status := toUnifiedStatus("pending-install", "")

	assert.False(t, status.Ready)
	assert.Equal(t, "progressing", status.Phase)
}

func TestToUnifiedStatus_PendingUpgrade(t *testing.T) {
	// 测试场景：pending-upgrade 状态映射
	// 预期结果：Phase="progressing"

	status := toUnifiedStatus("pending-upgrade", "")

	assert.False(t, status.Ready)
	assert.Equal(t, "progressing", status.Phase)
}

func TestToUnifiedStatus_PendingRollback(t *testing.T) {
	// 测试场景：pending-rollback 状态映射
	// 预期结果：Phase="progressing"

	status := toUnifiedStatus("pending-rollback", "")

	assert.False(t, status.Ready)
	assert.Equal(t, "progressing", status.Phase)
}

func TestToUnifiedStatus_Uninstalling(t *testing.T) {
	// 测试场景：uninstalling 状态映射
	// 预期结果：Phase="terminating"

	status := toUnifiedStatus("uninstalling", "")

	assert.False(t, status.Ready)
	assert.Equal(t, "terminating", status.Phase)
}

func TestToUnifiedStatus_Superseded(t *testing.T) {
	// 测试场景：superseded 状态映射
	// 预期结果：Phase="superseded"

	status := toUnifiedStatus("superseded", "")

	assert.False(t, status.Ready)
	assert.Equal(t, "superseded", status.Phase)
}

func TestToUnifiedStatus_Unknown(t *testing.T) {
	// 测试场景：未知状态映射
	// 预期结果：Phase 保持原始值

	status := toUnifiedStatus("some-unknown-status", "custom message")

	assert.False(t, status.Ready)
	assert.Equal(t, "some-unknown-status", status.Phase)
	assert.Equal(t, "custom message", status.Message)
}
