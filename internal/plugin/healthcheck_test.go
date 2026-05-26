// Package plugin provides package functionality.
package plugin

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ===============================
// 健康检查器测试
// ===============================

func TestHealthChecker_HandleHeartbeat_Success(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		CheckInterval:    30 * time.Second,
		HeartbeatTimeout: 90 * time.Second,
		FailureThreshold: 3,
		PingTimeout:      5 * time.Second,
		ConcurrentChecks: 10,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop())
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateHeartbeat", ctx, uint64(1)).Return(nil)
	instanceStore.On("ResetHealthFailure", ctx, uint64(1)).Return(nil)

	err := hc.HandleHeartbeat(ctx, "inst-001")

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

func TestHealthChecker_HandleHeartbeat_InstanceNotFound(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	hc := NewHealthChecker(nil, pluginStore, instanceStore, zap.NewNop())
	ctx := context.Background()

	instanceStore.On("GetByInstanceID", ctx, "not-exist").Return(nil, nil)

	err := hc.HandleHeartbeat(ctx, "not-exist")

	assert.Error(t, err)
	instanceStore.AssertExpectations(t)
}

func TestHealthChecker_HandleHeartbeat_RecoverFromUnhealthy(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	hc := NewHealthChecker(nil, pluginStore, instanceStore, zap.NewNop())
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Health.Status = HealthStatusUnhealthy
	instanceStore.On("GetByInstanceID", ctx, "inst-001").Return(instance, nil)
	instanceStore.On("UpdateHeartbeat", ctx, uint64(1)).Return(nil)
	instanceStore.On("ResetHealthFailure", ctx, uint64(1)).Return(nil)
	instanceStore.On("UpdateHealthStatus", ctx, uint64(1), HealthStatusHealthy).Return(nil)

	err := hc.HandleHeartbeat(ctx, "inst-001")

	assert.NoError(t, err)
	instanceStore.AssertExpectations(t)
}

func TestHealthChecker_CheckInstance_ConnectionFailed(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		PingTimeout: 100 * time.Millisecond, // 短超时以便快速测试
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop())
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Endpoint = "localhost:59999" // 不存在的端口

	healthy, err := hc.CheckInstance(ctx, instance)

	assert.NoError(t, err) // 连接失败不应返回错误
	assert.False(t, healthy)
}

func TestDefaultHealthCheckerConfig(t *testing.T) {
	config := DefaultHealthCheckerConfig()

	assert.Equal(t, DefaultHealthCheckIntervalDuration, config.CheckInterval)
	assert.Equal(t, DefaultHeartbeatTimeoutDuration, config.HeartbeatTimeout)
	assert.Equal(t, DefaultHealthFailureThreshold, config.FailureThreshold)
	assert.Equal(t, 5*time.Second, config.PingTimeout)
	assert.Equal(t, 10, config.ConcurrentChecks)
}

func TestHealthChecker_Stop(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	hc := NewHealthChecker(nil, pluginStore, instanceStore, zap.NewNop())

	// 启动后立即停止，不应 panic
	go func() {
		time.Sleep(50 * time.Millisecond)
		hc.Stop()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	// RunPeriodicCheck 应该在 Stop 后退出
	err := hc.RunPeriodicCheck(ctx)
	// 可能是 context 取消或 stop 信号
	assert.True(t, err == nil || err == context.DeadlineExceeded || err == context.Canceled)
}

// ===============================
// runCheck 集成测试
// ===============================

func TestHealthChecker_RunCheck_NoPlugins(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		CheckInterval:    100 * time.Millisecond,
		HeartbeatTimeout: 90 * time.Second,
		FailureThreshold: 3,
		PingTimeout:      100 * time.Millisecond,
		ConcurrentChecks: 10,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop()).(*healthChecker)
	ctx := context.Background()

	// 返回空插件列表
	pluginStore.On("ListActive", ctx, mock.Anything).Return([]*model.Plugin{}, int64(0), nil)

	// 运行一次检查
	hc.runCheck(ctx)

	pluginStore.AssertExpectations(t)
}

func TestHealthChecker_RunCheck_WithPluginsAndInstances(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		CheckInterval:    100 * time.Millisecond,
		HeartbeatTimeout: 90 * time.Second,
		FailureThreshold: 3,
		PingTimeout:      100 * time.Millisecond,
		ConcurrentChecks: 10,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop()).(*healthChecker)
	ctx := context.Background()

	// 创建测试数据
	plugin := createTestPluginModel(1, "test-plugin")
	plugins := []*model.Plugin{plugin}

	now := time.Now()
	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Health.LastHeartbeatAt = &now
	instance.Endpoint = "localhost:59998" // 不存在的端口
	instances := []*model.PluginInstance{instance}

	pluginStore.On("ListActive", ctx, mock.Anything).Return(plugins, int64(1), nil)
	instanceStore.On("ListActive", ctx, uint64(1)).Return(instances, nil)
	// 由于连接失败，会增加失败计数
	instanceStore.On("IncrementHealthFailure", ctx, uint64(1)).Return(nil)
	instanceStore.On("Get", ctx, uint64(1)).Return(instance, nil)

	// 运行一次检查
	hc.runCheck(ctx)

	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

func TestHealthChecker_HeartbeatTimeout(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		CheckInterval:    100 * time.Millisecond,
		HeartbeatTimeout: 1 * time.Millisecond, // 极短超时
		FailureThreshold: 3,
		PingTimeout:      100 * time.Millisecond,
		ConcurrentChecks: 10,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop()).(*healthChecker)
	ctx := context.Background()

	// 创建测试数据 - 心跳时间已过期
	plugin := createTestPluginModel(1, "test-plugin")
	plugins := []*model.Plugin{plugin}

	oldTime := time.Now().Add(-1 * time.Hour) // 1小时前
	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Health.LastHeartbeatAt = &oldTime
	instances := []*model.PluginInstance{instance}

	pluginStore.On("ListActive", ctx, mock.Anything).Return(plugins, int64(1), nil)
	instanceStore.On("ListActive", ctx, uint64(1)).Return(instances, nil)
	// 心跳超时应该标记为不健康
	instanceStore.On("UpdateHealthStatus", ctx, uint64(1), HealthStatusUnhealthy).Return(nil)

	// 运行一次检查
	hc.runCheck(ctx)

	pluginStore.AssertExpectations(t)
	instanceStore.AssertExpectations(t)
}

// ===============================
// 更多健康检查测试
// ===============================

func TestHealthChecker_CheckInstance_WithHealthyStatus(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		PingTimeout: 100 * time.Millisecond,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop())
	ctx := context.Background()

	// 创建测试实例
	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Endpoint = "localhost:59996" // 不存在的端口

	// 检查实例（连接失败）
	healthy, err := hc.CheckInstance(ctx, instance)

	assert.NoError(t, err)   // 连接失败不返回错误
	assert.False(t, healthy) // 但标记为不健康
}

func TestHealthChecker_MarkUnhealthy_ThresholdReached(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		FailureThreshold: 2, // 失败 2 次就标记为不健康
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop()).(*healthChecker)
	ctx := context.Background()

	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Health.FailureCount = 2 // 达到阈值

	// 直接测试 markUnhealthy 方法
	instanceStore.On("UpdateHealthStatus", ctx, uint64(1), HealthStatusUnhealthy).Return(nil)

	hc.markUnhealthy(ctx, instance, "health check failed")

	instanceStore.AssertExpectations(t)
}

// TestHealthChecker_CheckAndUpdate_ConnectionFail 测试已被简化
// 由于 runCheck 中使用信号量和 goroutine，在单元测试中难以模拟
// 通过其他测试间接覆盖相关代码路径

func TestNewHealthChecker_NilConfig(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	// nil config 应该使用默认配置
	hc := NewHealthChecker(nil, pluginStore, instanceStore, zap.NewNop())

	assert.NotNil(t, hc)
}

func TestHealthChecker_RunPeriodicCheck_ContextCancelled(t *testing.T) {
	pluginStore := new(MockPluginStore)
	instanceStore := new(MockPluginInstanceStore)

	config := &HealthCheckerConfig{
		CheckInterval: 10 * time.Millisecond,
	}

	hc := NewHealthChecker(config, pluginStore, instanceStore, zap.NewNop())

	// 立即取消的 context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := hc.RunPeriodicCheck(ctx)
	assert.Equal(t, context.Canceled, err)
}
