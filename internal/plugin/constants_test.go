// Package plugin provides package functionality.
package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPluginStatus_Constants(t *testing.T) {
	// 验证状态常量已定义
	assert.Equal(t, "active", PluginStatusActive)
	assert.Equal(t, "disabled", PluginStatusDisabled)
	assert.Equal(t, "deprecated", PluginStatusDeprecated)
}

func TestInstanceStatus_Constants(t *testing.T) {
	// 验证实例状态常量已定义
	assert.Equal(t, "active", InstanceStatusActive)
	assert.Equal(t, "draining", InstanceStatusDraining)
	assert.Equal(t, "down", InstanceStatusDown)
}

func TestHealthStatus_Constants(t *testing.T) {
	// 验证健康状态常量已定义
	assert.Equal(t, "healthy", HealthStatusHealthy)
	assert.Equal(t, "unhealthy", HealthStatusUnhealthy)
	assert.Equal(t, "unknown", HealthStatusUnknown)
}

func TestCallStatus_Constants(t *testing.T) {
	// 验证调用状态常量已定义
	assert.Equal(t, "success", CallStatusSuccess)
	assert.Equal(t, "failed", CallStatusFailed)
}

func TestPluginType_Constants(t *testing.T) {
	// 验证插件类型常量已定义
	assert.NotEmpty(t, PluginTypeAliyun)
	assert.NotEmpty(t, PluginTypeTencentCloud)
	assert.NotEmpty(t, PluginTypeAWS)
	assert.NotEmpty(t, PluginTypeHuawei)
	assert.NotEmpty(t, PluginTypeInternal)
	assert.NotEmpty(t, PluginTypeCustom)
}

func TestPluginCategory_Constants(t *testing.T) {
	// 验证插件类别常量已定义
	assert.NotEmpty(t, PluginCategoryCloud)
	assert.NotEmpty(t, PluginCategoryInternal)
	assert.NotEmpty(t, PluginCategoryCustom)
}

func TestProtocol_Constants(t *testing.T) {
	// 验证协议常量已定义
	assert.Equal(t, "grpc", ProtocolGRPC)
}

func TestLoadBalancer_Constants(t *testing.T) {
	// 验证负载均衡策略常量已定义
	assert.NotEmpty(t, LoadBalancerWeightedRoundRobin)
	assert.NotEmpty(t, LoadBalancerLeastConnections)
	assert.NotEmpty(t, LoadBalancerRandom)
	assert.NotEmpty(t, LoadBalancerConsistentHash)
}

func TestCircuitBreakerState_Constants(t *testing.T) {
	// 验证熔断器状态常量已定义
	assert.NotEmpty(t, CircuitBreakerStateClosed)
	assert.NotEmpty(t, CircuitBreakerStateOpen)
	assert.NotEmpty(t, CircuitBreakerStateHalfOpen)
}

func TestDefaultValues(t *testing.T) {
	// 验证默认值常量已定义且大于 0
	assert.True(t, DefaultTimeout > 0)
	assert.True(t, DefaultRetryCount > 0)
	assert.True(t, DefaultWeight > 0)
	assert.True(t, DefaultHeartbeatInterval > 0)
	assert.True(t, DefaultHealthCheckInterval > 0)
	assert.True(t, DefaultHeartbeatTimeout > 0)
	assert.True(t, DefaultHealthFailureThreshold > 0)
	assert.True(t, DefaultCircuitBreakerThreshold > 0)
	assert.True(t, DefaultCircuitBreakerRecoveryTimeout > 0)
	assert.True(t, DefaultCircuitBreakerFailureThreshold > 0)
	assert.True(t, DefaultCircuitBreakerSuccessThreshold > 0)
}

func TestIsValidStatus(t *testing.T) {
	// 测试有效状态
	assert.True(t, IsValidPluginStatus(PluginStatusActive))
	assert.True(t, IsValidPluginStatus(PluginStatusDisabled))
	assert.True(t, IsValidPluginStatus(PluginStatusDeprecated))

	// 测试无效状态
	assert.False(t, IsValidPluginStatus("invalid"))
	assert.False(t, IsValidPluginStatus(""))
}

func TestIsValidInstanceStatus(t *testing.T) {
	// 测试有效状态
	assert.True(t, IsValidInstanceStatus(InstanceStatusActive))
	assert.True(t, IsValidInstanceStatus(InstanceStatusDraining))
	assert.True(t, IsValidInstanceStatus(InstanceStatusDown))

	// 测试无效状态
	assert.False(t, IsValidInstanceStatus("invalid"))
	assert.False(t, IsValidInstanceStatus(""))
}

func TestIsValidHealthStatus(t *testing.T) {
	// 测试有效状态
	assert.True(t, IsValidHealthStatus(HealthStatusHealthy))
	assert.True(t, IsValidHealthStatus(HealthStatusUnhealthy))
	assert.True(t, IsValidHealthStatus(HealthStatusUnknown))

	// 测试无效状态
	assert.False(t, IsValidHealthStatus("invalid"))
	assert.False(t, IsValidHealthStatus(""))
}

func TestIsValidPluginType(t *testing.T) {
	// 测试有效类型
	assert.True(t, IsValidPluginType(PluginTypeAliyun))
	assert.True(t, IsValidPluginType(PluginTypeTencentCloud))
	assert.True(t, IsValidPluginType(PluginTypeAWS))
	assert.True(t, IsValidPluginType(PluginTypeHuawei))
	assert.True(t, IsValidPluginType(PluginTypeInternal))
	assert.True(t, IsValidPluginType(PluginTypeCustom))

	// 测试无效类型
	assert.False(t, IsValidPluginType("invalid"))
	assert.False(t, IsValidPluginType(""))
}

func TestIsValidLBStrategy(t *testing.T) {
	// 测试有效策略
	assert.True(t, IsValidLBStrategy(LBStrategyWeightedRoundRobin))
	assert.True(t, IsValidLBStrategy(LBStrategyLeastConnections))
	assert.True(t, IsValidLBStrategy(LBStrategyRandom))
	assert.True(t, IsValidLBStrategy(LBStrategyConsistentHash))

	// 测试无效策略
	assert.False(t, IsValidLBStrategy("invalid"))
	assert.False(t, IsValidLBStrategy(""))
}

func TestIsStandardAction(t *testing.T) {
	// 测试有效标准 Action
	assert.True(t, IsStandardAction(ActionCreate))
	assert.True(t, IsStandardAction(ActionUpdate))
	assert.True(t, IsStandardAction(ActionDelete))
	assert.True(t, IsStandardAction(ActionHealthCheck))
	assert.True(t, IsStandardAction(ActionGet))
	assert.True(t, IsStandardAction(ActionList))
	assert.True(t, IsStandardAction(ActionDerive))
	assert.True(t, IsStandardAction(ActionUnderive))

	// 测试无效 Action
	assert.False(t, IsStandardAction("invalid_action"))
	assert.False(t, IsStandardAction(""))
	assert.False(t, IsStandardAction("scale")) // 自定义 Action，不是标准 Action
}

func TestStandardActions_List(t *testing.T) {
	// 验证标准 Action 列表包含所有预期的 Action
	assert.Contains(t, StandardActions, ActionCreate)
	assert.Contains(t, StandardActions, ActionUpdate)
	assert.Contains(t, StandardActions, ActionDelete)
	assert.Contains(t, StandardActions, ActionHealthCheck)
	assert.Len(t, StandardActions, 8) // 共 8 个标准 Action
}
