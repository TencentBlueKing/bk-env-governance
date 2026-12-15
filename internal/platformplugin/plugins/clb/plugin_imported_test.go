package clb

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// importedConfig 构造导入已有 CLB 实例的运行时配置
func importedConfig() map[string]any {
	return map[string]any{
		"instance_type":    string(types.InstanceTypeImported),
		"bk_biz_id":        float64(1068),
		"load_balancer_id": "lb-abcd1234",
	}
}

// importedLB 构造云上已存在的 CLB 实例信息
func importedLB(status string) hcm.LoadBalancerInfo {
	return hcm.LoadBalancerInfo{
		ID:                   "hcm-lb-001",
		CloudID:              "lb-abcd1234",
		Name:                 "legacy-clb",
		Region:               "ap-guangzhou",
		Status:               status,
		PrivateIPv4Addresses: []string{"10.0.0.8"},
		PublicIPv4Addresses:  []string{"119.29.29.29"},
	}
}

// ==================== Imported Create Tests ====================

func TestCreate_Imported_Success(t *testing.T) {
	// 测试场景：导入云上已存在的 CLB，应查询成功并回填 VIP 等输出值
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{importedLB("")},
	}
	p := newTestPlugin(mock)

	output, err := p.Create(context.Background(), importedConfig())
	require.NoError(t, err)

	clbOutput, ok := output.(*types.CLBOutput)
	require.True(t, ok)
	assert.Equal(t, "lb-abcd1234", clbOutput.LoadBalancerID)
	assert.Equal(t, "hcm-lb-001", clbOutput.HCMLBID)
	assert.Equal(t, "10.0.0.8", clbOutput.PrivateIPv4Address)
	assert.Equal(t, "119.29.29.29", clbOutput.PublicIPv4Address)
	assert.True(t, clbOutput.Status.Ready)
	assert.Equal(t, "running", clbOutput.Status.Phase)

	// 导入路径不应提交创建申请单，仅按 cloud_id 查询
	assert.Zero(t, mock.createCalls)
	assert.Equal(t, []string{"lb-abcd1234"}, mock.lastListLBCloudIDs)
}

func TestCreate_Imported_NotFound(t *testing.T) {
	// 测试场景：导入的 CLB 在云上不存在，应返回 NotFound 错误使部署失败
	p := newTestPlugin(&mockHCMClient{listLBResp: []hcm.LoadBalancerInfo{}})

	_, err := p.Create(context.Background(), importedConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestCreate_Imported_MissingLoadBalancerID(t *testing.T) {
	// 测试场景：导入时缺少 load_balancer_id，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "load_balancer_id")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load_balancer_id")
}

func TestCreate_Imported_MissingBkBizID(t *testing.T) {
	// 测试场景：导入时缺少 bk_biz_id，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "bk_biz_id")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bk_biz_id")
}

func TestCreate_Imported_ListError(t *testing.T) {
	// 测试场景：查询云上 CLB 列表失败，应返回内部错误
	p := newTestPlugin(&mockHCMClient{listLBErr: fmt.Errorf("hcm unavailable")})

	_, err := p.Create(context.Background(), importedConfig())
	assert.Error(t, err)
}

func TestCreate_Imported_CloudStatusCreating(t *testing.T) {
	// 测试场景：云上 CLB 处于创建中，应如实映射为未就绪 pending
	p := newTestPlugin(&mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{importedLB("creating")},
	})

	output, err := p.Create(context.Background(), importedConfig())
	require.NoError(t, err)

	clbOutput := output.(*types.CLBOutput)
	assert.False(t, clbOutput.Status.Ready)
	assert.Equal(t, "pending", clbOutput.Status.Phase)
}

func TestCreate_Imported_UnknownCloudStatus(t *testing.T) {
	// 测试场景：云上 CLB 状态未知，应原样透传 Phase 且不就绪（如实映射）
	p := newTestPlugin(&mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{importedLB("stopped")},
	})

	output, err := p.Create(context.Background(), importedConfig())
	require.NoError(t, err)

	clbOutput := output.(*types.CLBOutput)
	assert.False(t, clbOutput.Status.Ready)
	assert.Equal(t, "stopped", clbOutput.Status.Phase)
}

// ==================== Imported Get Tests ====================

func TestGet_Imported_QueriesCloudDirectly(t *testing.T) {
	// 测试场景：查询已导入 CLB 状态，不依赖 application_id，直接按 cloud_id 查询
	p := newTestPlugin(&mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{importedLB("running")},
	})

	output, err := p.Get(context.Background(), importedConfig())
	require.NoError(t, err)

	clbOutput := output.(*types.CLBOutput)
	assert.True(t, clbOutput.Status.Ready)
	assert.Empty(t, clbOutput.ApplicationID)
}

func TestGet_Imported_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：已导入的 CLB 在云上消失，Get 应返回 NotFound 错误（如实映射）
	p := newTestPlugin(&mockHCMClient{listLBResp: []hcm.LoadBalancerInfo{}})

	_, err := p.Get(context.Background(), importedConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

// ==================== Imported Delete Tests ====================

func TestDelete_Imported_OnlyUnbinds(t *testing.T) {
	// 测试场景：删除导入的 CLB，应仅解除纳管，不调用云上删除接口
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	output, err := p.Delete(context.Background(), importedConfig())
	require.NoError(t, err)
	assert.Nil(t, output)
	assert.Nil(t, mock.deletedIDs)
}

// ==================== Imported HealthCheck Tests ====================

func TestHealthCheck_Imported_Healthy(t *testing.T) {
	// 测试场景：已导入的 CLB 云上存在且运行中，健康检查应返回健康
	p := newTestPlugin(&mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{importedLB("running")},
	})

	result, err := p.HealthCheck(context.Background(), importedConfig())
	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Imported_NotFound_Unhealthy(t *testing.T) {
	// 测试场景：已导入的 CLB 云上不存在，健康检查应返回不健康
	p := newTestPlugin(&mockHCMClient{listLBResp: []hcm.LoadBalancerInfo{}})

	result, err := p.HealthCheck(context.Background(), importedConfig())
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
}

// ==================== Imported Template Tests ====================

func TestTemplate_ImportedInstanceType(t *testing.T) {
	// 测试场景：模板应声明 imported 实例类型及其生命周期
	p := newTestPlugin(&mockHCMClient{})

	tmpl := p.Template()
	imported, ok := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.True(t, ok, "template should declare imported instance type")
	require.NotNil(t, imported.Lifecycle)
	assert.NotNil(t, imported.Lifecycle.Create)
	assert.NotNil(t, imported.Lifecycle.Get)
	assert.NotNil(t, imported.Lifecycle.Delete)
	assert.NotNil(t, imported.Lifecycle.HealthCheck)

	schema := imported.Lifecycle.Create.InputSchema
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, properties, "account_id", "导入表单不提供云账号选项（查询按 cloud_id 反查，无需账号定位）")
	assert.NotContains(t, properties, "region", "导入表单不提供地域选项（查询按 cloud_id 反查，无需地域定位）")
	assert.Contains(t, properties, "load_balancer_id")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"bk_biz_id", "load_balancer_id"}, required)
}
