// Package plugin provides package functionality.
package plugin

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===============================
// 熔断器基本功能测试
// ===============================

func TestCircuitBreaker_InitialState(t *testing.T) {
	cb := NewCircuitBreaker(nil)
	assert.Equal(t, CircuitClosed, cb.State())
	assert.True(t, cb.Allow())
}

func TestCircuitBreaker_RecordSuccess_ResetFailureCount(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    5,
		SuccessThreshold:    3,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 1,
	}
	cb := NewCircuitBreaker(config)

	// 记录 4 次失败（未达到阈值）
	for i := 0; i < 4; i++ {
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitClosed, cb.State())

	// 记录一次成功，失败计数应重置
	cb.RecordSuccess()

	// 再记录 4 次失败，仍然不应触发熔断
	for i := 0; i < 4; i++ {
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitClosed, cb.State())
}

func TestCircuitBreaker_TriggerOpen(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 1,
	}
	cb := NewCircuitBreaker(config)

	// 记录 3 次失败，达到阈值
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}

	assert.Equal(t, CircuitOpen, cb.State())
	assert.False(t, cb.Allow())
}

func TestCircuitBreaker_OpenToHalfOpen(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         100 * time.Millisecond,
		HalfOpenMaxRequests: 1,
	}
	cb := NewCircuitBreaker(config)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitOpen, cb.State())

	// 等待恢复时间
	time.Sleep(150 * time.Millisecond)

	// 应该允许一个探测请求
	allowed := cb.Allow()
	assert.True(t, allowed)
	assert.Equal(t, CircuitHalfOpen, cb.State())
}

func TestCircuitBreaker_HalfOpenToClosed(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         100 * time.Millisecond,
		HalfOpenMaxRequests: 3,
	}
	cb := NewCircuitBreaker(config)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}

	// 等待恢复时间
	time.Sleep(150 * time.Millisecond)

	// 进入半开状态
	cb.Allow()
	assert.Equal(t, CircuitHalfOpen, cb.State())

	// 记录足够的成功次数
	cb.RecordSuccess()
	cb.RecordSuccess()

	assert.Equal(t, CircuitClosed, cb.State())
	assert.True(t, cb.Allow())
}

func TestCircuitBreaker_HalfOpenSequentialProbe_CanRecoverWithSingleSlot(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    1,
		SuccessThreshold:    3,
		OpenTimeout:         100 * time.Millisecond,
		HalfOpenMaxRequests: 1,
	}
	cb := NewCircuitBreaker(config)

	// 先触发熔断
	cb.RecordFailure()
	assert.Equal(t, CircuitOpen, cb.State())

	// 等待进入半开
	time.Sleep(150 * time.Millisecond)

	// HalfOpenMaxRequests=1 时，应允许串行探测并最终恢复
	require.True(t, cb.Allow())
	cb.RecordSuccess()
	assert.Equal(t, CircuitHalfOpen, cb.State())

	require.True(t, cb.Allow())
	cb.RecordSuccess()
	assert.Equal(t, CircuitHalfOpen, cb.State())

	require.True(t, cb.Allow())
	cb.RecordSuccess()
	assert.Equal(t, CircuitClosed, cb.State())
	assert.True(t, cb.Allow())
}

func TestCircuitBreaker_HalfOpenToOpen(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         100 * time.Millisecond,
		HalfOpenMaxRequests: 3,
	}
	cb := NewCircuitBreaker(config)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}

	// 等待恢复时间
	time.Sleep(150 * time.Millisecond)

	// 进入半开状态
	cb.Allow()
	assert.Equal(t, CircuitHalfOpen, cb.State())

	// 记录一次失败
	cb.RecordFailure()

	assert.Equal(t, CircuitOpen, cb.State())
}

func TestCircuitBreaker_HalfOpenMaxRequests(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         100 * time.Millisecond,
		HalfOpenMaxRequests: 2,
	}
	cb := NewCircuitBreaker(config)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}

	// 等待恢复时间
	time.Sleep(150 * time.Millisecond)

	// 应该允许最多 2 个探测请求
	assert.True(t, cb.Allow())
	assert.True(t, cb.Allow())
	assert.False(t, cb.Allow()) // 第 3 个应该被拒绝
}

func TestCircuitBreaker_Reset(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 1,
	}
	cb := NewCircuitBreaker(config)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitOpen, cb.State())

	// 重置
	cb.Reset()
	assert.Equal(t, CircuitClosed, cb.State())
	assert.True(t, cb.Allow())
}

func TestCircuitBreaker_StateString(t *testing.T) {
	assert.Equal(t, CircuitBreakerStateClosed, CircuitClosed.String())
	assert.Equal(t, CircuitBreakerStateOpen, CircuitOpen.String())
	assert.Equal(t, CircuitBreakerStateHalfOpen, CircuitHalfOpen.String())
	assert.Equal(t, "unknown", CircuitState(-1).String())
}

func TestCircuitBreaker_Allow_UnknownState(t *testing.T) {
	cbIface := NewCircuitBreaker(nil)
	cb := cbIface.(*circuitBreaker)
	atomic.StoreInt32(&cb.state, 9999)
	assert.True(t, cbIface.Allow())
}

func TestDefaultCircuitBreakerConfig(t *testing.T) {
	config := DefaultCircuitBreakerConfig()
	assert.Equal(t, DefaultCircuitBreakerFailureThreshold, config.FailureThreshold)
	assert.Equal(t, DefaultCircuitBreakerSuccessThreshold, config.SuccessThreshold)
	assert.Equal(t, DefaultCircuitBreakerOpenTimeout, config.OpenTimeout)
	assert.Equal(t, 1, config.HalfOpenMaxRequests)
}

// ===============================
// 熔断器管理器测试
// ===============================

// managerTestCircuitConfig 用于管理器单测：失败阈值低于默认值（10），避免仅记录 5 次失败时仍处于 Closed。
func managerTestCircuitConfig() *CircuitBreakerConfig {
	return &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 1,
	}
}

func TestCircuitBreakerManager_GetBreaker(t *testing.T) {
	mgr := NewCircuitBreakerManager(nil)

	// 获取熔断器
	cb1 := mgr.GetBreaker("plugin-1")
	require.NotNil(t, cb1)

	// 再次获取应该返回相同的熔断器（指针比较）
	cb2 := mgr.GetBreaker("plugin-1")
	assert.True(t, cb1 == cb2, "同一插件的熔断器应该是同一个实例")

	// 获取不同插件的熔断器
	cb3 := mgr.GetBreaker("plugin-2")
	require.NotNil(t, cb3)
	assert.True(t, cb1 != cb3, "不同插件的熔断器应该是不同的实例")
}

func TestCircuitBreakerManager_GetBreaker_ConcurrentSamePlugin(t *testing.T) {
	mgr := NewCircuitBreakerManager(nil)
	const name = "plugin-concurrent"
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = mgr.GetBreaker(name)
		}()
	}
	wg.Wait()
	a := mgr.GetBreaker(name)
	b := mgr.GetBreaker(name)
	assert.True(t, a == b)
}

func TestCircuitBreakerManager_RemoveBreaker(t *testing.T) {
	mgr := NewCircuitBreakerManager(managerTestCircuitConfig())

	// 获取熔断器
	cb1 := mgr.GetBreaker("plugin-1")
	require.NotNil(t, cb1)

	// 触发熔断
	for i := 0; i < 3; i++ {
		cb1.RecordFailure()
	}
	assert.Equal(t, CircuitOpen, cb1.State())

	// 移除熔断器
	mgr.RemoveBreaker("plugin-1")

	// 再次获取应该是新的熔断器
	cb2 := mgr.GetBreaker("plugin-1")
	assert.Equal(t, CircuitClosed, cb2.State())
}

func TestCircuitBreakerManager_ResetBreaker(t *testing.T) {
	mgr := NewCircuitBreakerManager(managerTestCircuitConfig())

	// 获取熔断器并触发熔断
	cb := mgr.GetBreaker("plugin-1")
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitOpen, cb.State())

	// 重置
	mgr.ResetBreaker("plugin-1")
	assert.Equal(t, CircuitClosed, cb.State())
}

func TestCircuitBreakerManager_ResetAll(t *testing.T) {
	mgr := NewCircuitBreakerManager(managerTestCircuitConfig())

	// 获取多个熔断器并触发熔断
	cb1 := mgr.GetBreaker("plugin-1")
	cb2 := mgr.GetBreaker("plugin-2")

	for i := 0; i < 3; i++ {
		cb1.RecordFailure()
		cb2.RecordFailure()
	}

	assert.Equal(t, CircuitOpen, cb1.State())
	assert.Equal(t, CircuitOpen, cb2.State())

	// 重置所有
	mgr.ResetAll()

	assert.Equal(t, CircuitClosed, cb1.State())
	assert.Equal(t, CircuitClosed, cb2.State())
}

func TestCircuitBreakerManager_GetAllStates(t *testing.T) {
	mgr := NewCircuitBreakerManager(managerTestCircuitConfig())

	// 创建多个熔断器
	mgr.GetBreaker("plugin-1")
	cb2 := mgr.GetBreaker("plugin-2")

	// 触发 plugin-2 熔断
	for i := 0; i < 3; i++ {
		cb2.RecordFailure()
	}

	states := mgr.GetAllStates()
	assert.Equal(t, 2, len(states))
	assert.Equal(t, CircuitClosed, states["plugin-1"])
	assert.Equal(t, CircuitOpen, states["plugin-2"])
}

func TestCircuitBreakerManager_Allow(t *testing.T) {
	mgr := NewCircuitBreakerManager(managerTestCircuitConfig())

	// 默认应该允许
	assert.True(t, mgr.Allow("plugin-1"))

	// 触发熔断
	for i := 0; i < 3; i++ {
		mgr.RecordFailure("plugin-1")
	}

	// 熔断后不允许
	assert.False(t, mgr.Allow("plugin-1"))
}

func TestCircuitBreakerManager_RecordSuccessAndFailure(t *testing.T) {
	config := &CircuitBreakerConfig{
		FailureThreshold:    3,
		SuccessThreshold:    2,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 1,
	}
	mgr := NewCircuitBreakerManager(config)

	// 记录失败
	mgr.RecordFailure("plugin-1")
	mgr.RecordFailure("plugin-1")
	assert.True(t, mgr.Allow("plugin-1"))

	// 记录成功，重置失败计数
	mgr.RecordSuccess("plugin-1")
	assert.True(t, mgr.Allow("plugin-1"))
}

// ===============================
// 并发安全测试
// ===============================

func TestCircuitBreaker_Concurrent(t *testing.T) {
	cb := NewCircuitBreaker(&CircuitBreakerConfig{
		FailureThreshold:    100,
		SuccessThreshold:    10,
		OpenTimeout:         1 * time.Second,
		HalfOpenMaxRequests: 10,
	})

	// 并发记录成功和失败
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				cb.Allow()
				if j%2 == 0 {
					cb.RecordSuccess()
				} else {
					cb.RecordFailure()
				}
			}
			done <- true
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// 测试没有 panic 即为通过
}

func TestCircuitBreakerManager_Concurrent(t *testing.T) {
	mgr := NewCircuitBreakerManager(nil)

	done := make(chan bool)
	for i := 0; i < 10; i++ {
		plugin := "plugin-" + string(rune('a'+i))
		go func(name string) {
			for j := 0; j < 100; j++ {
				mgr.Allow(name)
				if j%2 == 0 {
					mgr.RecordSuccess(name)
				} else {
					mgr.RecordFailure(name)
				}
			}
			done <- true
		}(plugin)
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// 测试没有 panic 即为通过
}
