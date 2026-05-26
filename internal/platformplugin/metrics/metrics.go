// Package metrics provides Prometheus metrics for the platform plugin.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// RequestsTotal 总请求数
	RequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "requests_total",
			Help:      "Total number of requests processed",
		},
		[]string{"method", "component_type", "status"},
	)

	// RequestDuration 请求延迟
	RequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "platformplugin",
			Name:      "request_duration_seconds",
			Help:      "Request duration in seconds",
			Buckets:   []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		},
		[]string{"method", "component_type"},
	)

	// ErrorsTotal 错误总数
	ErrorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "errors_total",
			Help:      "Total number of errors",
		},
		[]string{"method", "component_type", "error_code"},
	)

	// K8SClientCacheHits K8S 客户端缓存命中数
	K8SClientCacheHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "k8s_client_cache_hits_total",
			Help:      "Total number of K8S client cache hits",
		},
		[]string{"cluster_id"},
	)

	// K8SClientCacheMisses K8S 客户端缓存未命中数
	K8SClientCacheMisses = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "k8s_client_cache_misses_total",
			Help:      "Total number of K8S client cache misses",
		},
		[]string{"cluster_id"},
	)

	// HeartbeatTotal 心跳总数
	HeartbeatTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "heartbeat_total",
			Help:      "Total number of heartbeats sent",
		},
	)

	// HeartbeatErrors 心跳错误数
	HeartbeatErrors = promauto.NewCounter(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "heartbeat_errors_total",
			Help:      "Total number of heartbeat errors",
		},
	)

	// ActiveRequests 当前活跃请求数
	ActiveRequests = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "platformplugin",
			Name:      "active_requests",
			Help:      "Number of currently active requests",
		},
		[]string{"method"},
	)

	// DeriveOperationsTotal 派生操作总数
	DeriveOperationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "platformplugin",
			Name:      "derive_operations_total",
			Help:      "Total number of derive operations",
		},
		[]string{"operation", "status"},
	)
)

// RecordRequest 记录请求指标
func RecordRequest(method, componentType, status string, duration float64) {
	RequestsTotal.WithLabelValues(method, componentType, status).Inc()
	RequestDuration.WithLabelValues(method, componentType).Observe(duration)
	if status == "error" {
		ErrorsTotal.WithLabelValues(method, componentType, "unknown").Inc()
	}
}

// RecordError 记录错误指标
func RecordError(method, componentType, errorCode string) {
	ErrorsTotal.WithLabelValues(method, componentType, errorCode).Inc()
}

// RecordCacheHit 记录缓存命中
func RecordCacheHit(clusterID string) {
	K8SClientCacheHits.WithLabelValues(clusterID).Inc()
}

// RecordCacheMiss 记录缓存未命中
func RecordCacheMiss(clusterID string) {
	K8SClientCacheMisses.WithLabelValues(clusterID).Inc()
}

// RecordHeartbeat 记录心跳
func RecordHeartbeat(success bool) {
	HeartbeatTotal.Inc()
	if !success {
		HeartbeatErrors.Inc()
	}
}

// RecordDeriveOperation 记录派生操作
func RecordDeriveOperation(operation, status string) {
	DeriveOperationsTotal.WithLabelValues(operation, status).Inc()
}
