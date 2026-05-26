// Package plugin provides package functionality.
package plugin

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
)

// 创建测试用 Metrics 实例（使用独立 Registry）
func newTestMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	return NewMetricsWithRegistry(reg)
}

func TestNewMetrics(t *testing.T) {
	m := newTestMetrics()

	assert.NotNil(t, m)
	assert.NotNil(t, m.CallTotal)
	assert.NotNil(t, m.CallDuration)
	assert.NotNil(t, m.CallInFlight)
	assert.NotNil(t, m.CallErrorsTotal)
	assert.NotNil(t, m.PluginsTotal)
	assert.NotNil(t, m.PluginsHealthy)
	assert.NotNil(t, m.InstancesTotal)
	assert.NotNil(t, m.InstancesActive)
	assert.NotNil(t, m.CircuitBreakerState)
	assert.NotNil(t, m.CircuitBreakerTrips)
	assert.NotNil(t, m.CircuitBreakerRejects)
	assert.NotNil(t, m.LoadBalancerSelections)
	assert.NotNil(t, m.HealthCheckTotal)
	assert.NotNil(t, m.HealthCheckDuration)
	assert.NotNil(t, m.HeartbeatTotal)
}

func TestMetrics_RecordCall(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordCall("test-plugin", "create", "success", 0.5)
	m.RecordCall("test-plugin", "update", "failed", 1.2)
}

func TestMetrics_RecordCallError(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordCallError("test-plugin", "create", "PLG-INT-001")
}

func TestMetrics_CallInFlight(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.IncrCallInFlight("test-plugin")
	m.IncrCallInFlight("test-plugin")
	m.DecrCallInFlight("test-plugin")
}

func TestMetrics_SetPluginsTotal(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.SetPluginsTotal("active", 10)
	m.SetPluginsTotal("disabled", 2)
	m.SetPluginsTotal("deprecated", 1)
}

func TestMetrics_SetPluginsHealthy(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.SetPluginsHealthy("custom", 5)
	m.SetPluginsHealthy("cloud", 3)
}

func TestMetrics_SetInstancesTotal(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.SetInstancesTotal("test-plugin", "active", 5)
	m.SetInstancesTotal("test-plugin", "draining", 1)
}

func TestMetrics_SetInstancesActive(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.SetInstancesActive("test-plugin", 4)
}

func TestMetrics_SetCircuitBreakerState(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.SetCircuitBreakerState("test-plugin", CircuitClosed)
	m.SetCircuitBreakerState("test-plugin", CircuitOpen)
	m.SetCircuitBreakerState("test-plugin", CircuitHalfOpen)
}

func TestMetrics_RecordCircuitBreakerTrip(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordCircuitBreakerTrip("test-plugin")
}

func TestMetrics_RecordCircuitBreakerReject(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordCircuitBreakerReject("test-plugin")
}

func TestMetrics_RecordLoadBalancerSelection(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordLoadBalancerSelection("test-plugin", "weighted_round_robin", "inst-001")
}

func TestMetrics_RecordHealthCheck(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordHealthCheck("test-plugin", "success", 0.05)
	m.RecordHealthCheck("test-plugin", "failed", 1.0)
}

func TestMetrics_RecordHeartbeat(t *testing.T) {
	m := newTestMetrics()

	// 不应 panic
	m.RecordHeartbeat("test-plugin", "inst-001")
}

func TestGetMetrics_Singleton(t *testing.T) {
	// GetMetrics 使用全局 Registry，全进程只应初始化一次；勿在本包其他测试中调用 NewMetrics()。
	a := GetMetrics()
	b := GetMetrics()
	assert.NotNil(t, a)
	assert.Same(t, a, b)
}
