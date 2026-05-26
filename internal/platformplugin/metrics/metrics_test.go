// Package metrics provides package functionality.
package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRecordRequest(t *testing.T) {
	// 测试记录请求不会 panic
	assert.NotPanics(t, func() {
		RecordRequest("create", "namespace", "success", 0.5)
		RecordRequest("delete", "etcd", "error", 1.0)
	})
}

func TestRecordError(t *testing.T) {
	// 测试记录错误不会 panic
	assert.NotPanics(t, func() {
		RecordError("create", "namespace", "validation_error")
		RecordError("update", "mysql", "internal_error")
	})
}

func TestRecordCacheHit(t *testing.T) {
	// 测试记录缓存命中不会 panic
	assert.NotPanics(t, func() {
		RecordCacheHit("BCS-K8S-00001")
	})
}

func TestRecordCacheMiss(t *testing.T) {
	// 测试记录缓存未命中不会 panic
	assert.NotPanics(t, func() {
		RecordCacheMiss("BCS-K8S-00001")
	})
}

func TestRecordHeartbeat(t *testing.T) {
	// 测试记录心跳不会 panic
	assert.NotPanics(t, func() {
		RecordHeartbeat(true)
		RecordHeartbeat(false)
	})
}

func TestRecordDeriveOperation(t *testing.T) {
	// 测试记录派生操作不会 panic
	assert.NotPanics(t, func() {
		RecordDeriveOperation("derive", "success")
		RecordDeriveOperation("underive", "error")
	})
}

func TestMetricsRegistered(t *testing.T) {
	// 验证所有指标都已注册
	assert.NotNil(t, RequestsTotal)
	assert.NotNil(t, RequestDuration)
	assert.NotNil(t, ErrorsTotal)
	assert.NotNil(t, K8SClientCacheHits)
	assert.NotNil(t, K8SClientCacheMisses)
	assert.NotNil(t, HeartbeatTotal)
	assert.NotNil(t, HeartbeatErrors)
	assert.NotNil(t, ActiveRequests)
	assert.NotNil(t, DeriveOperationsTotal)
}
