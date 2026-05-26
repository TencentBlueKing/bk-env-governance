// Package plugin provides package functionality.
package plugin

import (
	"sync"
	"sync/atomic"
	"time"
)

// CircuitState 熔断器状态
type CircuitState int32

const (
	// CircuitClosed 正常状态，允许所有请求
	CircuitClosed CircuitState = iota
	// CircuitOpen 熔断状态，拒绝所有请求
	CircuitOpen
	// CircuitHalfOpen 半开状态，允许部分探测请求
	CircuitHalfOpen
)

// String 返回状态字符串
func (s CircuitState) String() string {
	switch s {
	case CircuitClosed:
		return CircuitBreakerStateClosed
	case CircuitOpen:
		return CircuitBreakerStateOpen
	case CircuitHalfOpen:
		return CircuitBreakerStateHalfOpen
	default:
		return "unknown"
	}
}

// CircuitBreaker 定义熔断器接口
type CircuitBreaker interface {
	// Allow 判断是否允许请求通过
	// 返回 true 表示允许，false 表示熔断
	Allow() bool
	// RecordSuccess 记录请求成功
	RecordSuccess()
	// RecordFailure 记录请求失败
	RecordFailure()
	// State 返回当前状态
	State() CircuitState
	// Reset 重置熔断器
	Reset()
}

// CircuitBreakerConfig 熔断器配置
type CircuitBreakerConfig struct {
	// FailureThreshold 触发熔断的连续失败次数
	FailureThreshold int
	// SuccessThreshold 半开状态下恢复所需的连续成功次数
	SuccessThreshold int
	// OpenTimeout 熔断开启后的等待时间
	OpenTimeout time.Duration
	// HalfOpenMaxRequests 半开状态下允许的最大探测请求数
	HalfOpenMaxRequests int
}

// DefaultCircuitBreakerConfig 返回默认熔断器配置
func DefaultCircuitBreakerConfig() *CircuitBreakerConfig {
	return &CircuitBreakerConfig{
		FailureThreshold:    DefaultCircuitBreakerFailureThreshold,
		SuccessThreshold:    DefaultCircuitBreakerSuccessThreshold,
		OpenTimeout:         DefaultCircuitBreakerOpenTimeout,
		HalfOpenMaxRequests: 1,
	}
}

// circuitBreaker 熔断器实现
type circuitBreaker struct {
	config *CircuitBreakerConfig

	state        int32 // CircuitState
	failureCount int32 // 连续失败次数
	successCount int32 // 半开状态下连续成功次数
	openTime     int64 // 熔断开启时间（Unix 纳秒）

	halfOpenRequests int32 // 半开状态下的请求数
	mu               sync.Mutex
}

// NewCircuitBreaker 创建熔断器
func NewCircuitBreaker(config *CircuitBreakerConfig) CircuitBreaker {
	if config == nil {
		config = DefaultCircuitBreakerConfig()
	}
	return &circuitBreaker{
		config: config,
		state:  int32(CircuitClosed),
	}
}

// Allow 判断是否允许请求通过
func (cb *circuitBreaker) Allow() bool {
	state := CircuitState(atomic.LoadInt32(&cb.state))

	switch state {
	case CircuitClosed:
		return true

	case CircuitOpen:
		// 检查是否到了恢复时间
		openTime := atomic.LoadInt64(&cb.openTime)
		if time.Now().UnixNano()-openTime >= cb.config.OpenTimeout.Nanoseconds() {
			// 尝试转换到半开状态
			cb.mu.Lock()
			if CircuitState(atomic.LoadInt32(&cb.state)) == CircuitOpen {
				atomic.StoreInt32(&cb.state, int32(CircuitHalfOpen))
				atomic.StoreInt32(&cb.halfOpenRequests, 0)
				atomic.StoreInt32(&cb.successCount, 0)
			}
			cb.mu.Unlock()
			return cb.tryHalfOpenRequest()
		}
		return false

	case CircuitHalfOpen:
		return cb.tryHalfOpenRequest()

	default:
		return true
	}
}

// tryHalfOpenRequest 尝试在半开状态下获取请求许可
func (cb *circuitBreaker) tryHalfOpenRequest() bool {
	for {
		current := atomic.LoadInt32(&cb.halfOpenRequests)
		if current >= int32(cb.config.HalfOpenMaxRequests) {
			return false
		}
		if atomic.CompareAndSwapInt32(&cb.halfOpenRequests, current, current+1) {
			return true
		}
	}
}

// RecordSuccess 记录请求成功
func (cb *circuitBreaker) RecordSuccess() {
	state := CircuitState(atomic.LoadInt32(&cb.state))

	switch state {
	case CircuitClosed:
		// 重置失败计数
		atomic.StoreInt32(&cb.failureCount, 0)

	case CircuitHalfOpen:
		// 当前探测请求已完成，释放半开并发配额
		cb.releaseHalfOpenRequest()

		successCount := atomic.AddInt32(&cb.successCount, 1)
		if int(successCount) >= cb.config.SuccessThreshold {
			// 恢复到关闭状态
			cb.mu.Lock()
			if CircuitState(atomic.LoadInt32(&cb.state)) == CircuitHalfOpen {
				atomic.StoreInt32(&cb.state, int32(CircuitClosed))
				atomic.StoreInt32(&cb.failureCount, 0)
				atomic.StoreInt32(&cb.successCount, 0)
				atomic.StoreInt32(&cb.halfOpenRequests, 0)
			}
			cb.mu.Unlock()
		}
	}
}

// RecordFailure 记录请求失败
func (cb *circuitBreaker) RecordFailure() {
	state := CircuitState(atomic.LoadInt32(&cb.state))

	switch state {
	case CircuitClosed:
		failureCount := atomic.AddInt32(&cb.failureCount, 1)
		if int(failureCount) >= cb.config.FailureThreshold {
			// 触发熔断
			cb.mu.Lock()
			if CircuitState(atomic.LoadInt32(&cb.state)) == CircuitClosed {
				atomic.StoreInt32(&cb.state, int32(CircuitOpen))
				atomic.StoreInt64(&cb.openTime, time.Now().UnixNano())
			}
			cb.mu.Unlock()
		}

	case CircuitHalfOpen:
		// 当前探测请求已完成，释放半开并发配额
		cb.releaseHalfOpenRequest()

		// 半开状态下失败，重新进入熔断
		cb.mu.Lock()
		if CircuitState(atomic.LoadInt32(&cb.state)) == CircuitHalfOpen {
			atomic.StoreInt32(&cb.state, int32(CircuitOpen))
			atomic.StoreInt64(&cb.openTime, time.Now().UnixNano())
			atomic.StoreInt32(&cb.successCount, 0)
			atomic.StoreInt32(&cb.halfOpenRequests, 0)
		}
		cb.mu.Unlock()
	}
}

// State 返回当前状态
func (cb *circuitBreaker) State() CircuitState {
	return CircuitState(atomic.LoadInt32(&cb.state))
}

// Reset 重置熔断器
func (cb *circuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	atomic.StoreInt32(&cb.state, int32(CircuitClosed))
	atomic.StoreInt32(&cb.failureCount, 0)
	atomic.StoreInt32(&cb.successCount, 0)
	atomic.StoreInt32(&cb.halfOpenRequests, 0)
	atomic.StoreInt64(&cb.openTime, 0)
}

// releaseHalfOpenRequest 释放半开状态下占用的请求配额。
func (cb *circuitBreaker) releaseHalfOpenRequest() {
	for {
		current := atomic.LoadInt32(&cb.halfOpenRequests)
		if current <= 0 {
			return
		}
		if atomic.CompareAndSwapInt32(&cb.halfOpenRequests, current, current-1) {
			return
		}
	}
}

// ===============================
// 熔断器管理器
// ===============================

// CircuitBreakerManager 管理多个插件的熔断器
type CircuitBreakerManager struct {
	breakers sync.Map // map[string]CircuitBreaker - 插件名称 -> 熔断器
	config   *CircuitBreakerConfig
}

// NewCircuitBreakerManager 创建熔断器管理器
func NewCircuitBreakerManager(config *CircuitBreakerConfig) *CircuitBreakerManager {
	if config == nil {
		config = DefaultCircuitBreakerConfig()
	}
	return &CircuitBreakerManager{
		config: config,
	}
}

// GetBreaker 获取指定插件的熔断器，如果不存在则创建
func (m *CircuitBreakerManager) GetBreaker(pluginName string) CircuitBreaker {
	if v, ok := m.breakers.Load(pluginName); ok {
		return v.(CircuitBreaker)
	}

	// 懒加载创建熔断器
	breaker := NewCircuitBreaker(m.config)
	actual, loaded := m.breakers.LoadOrStore(pluginName, breaker)
	if loaded {
		return actual.(CircuitBreaker)
	}
	return breaker
}

// RemoveBreaker 移除指定插件的熔断器
func (m *CircuitBreakerManager) RemoveBreaker(pluginName string) {
	m.breakers.Delete(pluginName)
}

// ResetBreaker 重置指定插件的熔断器
func (m *CircuitBreakerManager) ResetBreaker(pluginName string) {
	if v, ok := m.breakers.Load(pluginName); ok {
		v.(CircuitBreaker).Reset()
	}
}

// ResetAll 重置所有熔断器
func (m *CircuitBreakerManager) ResetAll() {
	m.breakers.Range(func(key, value interface{}) bool {
		value.(CircuitBreaker).Reset()
		return true
	})
}

// GetAllStates 获取所有熔断器状态
func (m *CircuitBreakerManager) GetAllStates() map[string]CircuitState {
	states := make(map[string]CircuitState)
	m.breakers.Range(func(key, value interface{}) bool {
		states[key.(string)] = value.(CircuitBreaker).State()
		return true
	})
	return states
}

// Allow 检查指定插件是否允许请求
func (m *CircuitBreakerManager) Allow(pluginName string) bool {
	return m.GetBreaker(pluginName).Allow()
}

// RecordSuccess 记录指定插件的请求成功
func (m *CircuitBreakerManager) RecordSuccess(pluginName string) {
	m.GetBreaker(pluginName).RecordSuccess()
}

// RecordFailure 记录指定插件的请求失败
func (m *CircuitBreakerManager) RecordFailure(pluginName string) {
	m.GetBreaker(pluginName).RecordFailure()
}
