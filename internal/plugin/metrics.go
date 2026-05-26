// Package plugin provides package functionality.
package plugin

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	// MetricsNamespace 指标命名空间
	MetricsNamespace = "plugin_manager"
)

// Metrics 定义插件管理器的 Prometheus 指标
type Metrics struct {
	// 调用相关指标
	CallTotal       *prometheus.CounterVec   // 调用总数
	CallDuration    *prometheus.HistogramVec // 调用延迟
	CallInFlight    *prometheus.GaugeVec     // 进行中的调用数
	CallErrorsTotal *prometheus.CounterVec   // 调用错误总数

	// 插件状态指标
	PluginsTotal    *prometheus.GaugeVec // 插件总数
	PluginsHealthy  *prometheus.GaugeVec // 健康插件数
	InstancesTotal  *prometheus.GaugeVec // 实例总数
	InstancesActive *prometheus.GaugeVec // 活跃实例数

	// 熔断器指标
	CircuitBreakerState   *prometheus.GaugeVec   // 熔断器状态
	CircuitBreakerTrips   *prometheus.CounterVec // 熔断触发次数
	CircuitBreakerRejects *prometheus.CounterVec // 熔断拒绝次数

	// 负载均衡指标
	LoadBalancerSelections *prometheus.CounterVec // 负载均衡选择次数

	// 健康检查指标
	HealthCheckTotal    *prometheus.CounterVec   // 健康检查总数
	HealthCheckDuration *prometheus.HistogramVec // 健康检查延迟
	HeartbeatTotal      *prometheus.CounterVec   // 心跳总数
}

// NewMetrics 创建指标实例（使用默认 Registry）
func NewMetrics() *Metrics {
	return NewMetricsWithRegistry(prometheus.DefaultRegisterer)
}

// NewMetricsWithRegistry 使用指定 Registry 创建指标实例
func NewMetricsWithRegistry(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		// 调用相关指标
		CallTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "call_total",
				Help:      "Total number of plugin calls",
			},
			[]string{"plugin", "action", "status"},
		),
		CallDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: MetricsNamespace,
				Name:      "call_duration_seconds",
				Help:      "Plugin call duration in seconds",
				Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
			},
			[]string{"plugin", "action"},
		),
		CallInFlight: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "call_in_flight",
				Help:      "Number of plugin calls currently in flight",
			},
			[]string{"plugin"},
		),
		CallErrorsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "call_errors_total",
				Help:      "Total number of plugin call errors",
			},
			[]string{"plugin", "action", "error_code"},
		),

		// 插件状态指标
		PluginsTotal: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "plugins_total",
				Help:      "Total number of registered plugins",
			},
			[]string{"status"},
		),
		PluginsHealthy: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "plugins_healthy",
				Help:      "Number of healthy plugins",
			},
			[]string{"type"},
		),
		InstancesTotal: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "instances_total",
				Help:      "Total number of plugin instances",
			},
			[]string{"plugin", "status"},
		),
		InstancesActive: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "instances_active",
				Help:      "Number of active and healthy plugin instances",
			},
			[]string{"plugin"},
		),

		// 熔断器指标
		CircuitBreakerState: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: MetricsNamespace,
				Name:      "circuit_breaker_state",
				Help:      "Circuit breaker state (0=closed, 1=open, 2=half_open)",
			},
			[]string{"plugin"},
		),
		CircuitBreakerTrips: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "circuit_breaker_trips_total",
				Help:      "Total number of circuit breaker trips",
			},
			[]string{"plugin"},
		),
		CircuitBreakerRejects: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "circuit_breaker_rejects_total",
				Help:      "Total number of requests rejected by circuit breaker",
			},
			[]string{"plugin"},
		),

		// 负载均衡指标
		LoadBalancerSelections: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "loadbalancer_selections_total",
				Help:      "Total number of load balancer instance selections",
			},
			[]string{"plugin", "strategy", "instance"},
		),

		// 健康检查指标
		HealthCheckTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "healthcheck_total",
				Help:      "Total number of health checks",
			},
			[]string{"plugin", "result"},
		),
		HealthCheckDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: MetricsNamespace,
				Name:      "healthcheck_duration_seconds",
				Help:      "Health check duration in seconds",
				Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
			},
			[]string{"plugin"},
		),
		HeartbeatTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: MetricsNamespace,
				Name:      "heartbeat_total",
				Help:      "Total number of heartbeats received",
			},
			[]string{"plugin", "instance"},
		),
	}

	// 注册所有指标（忽略重复注册错误）
	reg.MustRegister(
		m.CallTotal,
		m.CallDuration,
		m.CallInFlight,
		m.CallErrorsTotal,
		m.PluginsTotal,
		m.PluginsHealthy,
		m.InstancesTotal,
		m.InstancesActive,
		m.CircuitBreakerState,
		m.CircuitBreakerTrips,
		m.CircuitBreakerRejects,
		m.LoadBalancerSelections,
		m.HealthCheckTotal,
		m.HealthCheckDuration,
		m.HeartbeatTotal,
	)

	return m
}

// ===============================
// 辅助方法
// ===============================

// RecordCall 记录调用
func (m *Metrics) RecordCall(plugin, action, status string, durationSeconds float64) {
	m.CallTotal.WithLabelValues(plugin, action, status).Inc()
	m.CallDuration.WithLabelValues(plugin, action).Observe(durationSeconds)
}

// RecordCallError 记录调用错误
func (m *Metrics) RecordCallError(plugin, action, errorCode string) {
	m.CallErrorsTotal.WithLabelValues(plugin, action, errorCode).Inc()
}

// IncrCallInFlight 增加进行中调用数
func (m *Metrics) IncrCallInFlight(plugin string) {
	m.CallInFlight.WithLabelValues(plugin).Inc()
}

// DecrCallInFlight 减少进行中调用数
func (m *Metrics) DecrCallInFlight(plugin string) {
	m.CallInFlight.WithLabelValues(plugin).Dec()
}

// SetPluginsTotal 设置插件总数
func (m *Metrics) SetPluginsTotal(status string, count float64) {
	m.PluginsTotal.WithLabelValues(status).Set(count)
}

// SetPluginsHealthy 设置健康插件数
func (m *Metrics) SetPluginsHealthy(pluginType string, count float64) {
	m.PluginsHealthy.WithLabelValues(pluginType).Set(count)
}

// SetInstancesTotal 设置实例总数
func (m *Metrics) SetInstancesTotal(plugin, status string, count float64) {
	m.InstancesTotal.WithLabelValues(plugin, status).Set(count)
}

// SetInstancesActive 设置活跃实例数
func (m *Metrics) SetInstancesActive(plugin string, count float64) {
	m.InstancesActive.WithLabelValues(plugin).Set(count)
}

// SetCircuitBreakerState 设置熔断器状态
func (m *Metrics) SetCircuitBreakerState(plugin string, state CircuitState) {
	m.CircuitBreakerState.WithLabelValues(plugin).Set(float64(state))
}

// RecordCircuitBreakerTrip 记录熔断触发
func (m *Metrics) RecordCircuitBreakerTrip(plugin string) {
	m.CircuitBreakerTrips.WithLabelValues(plugin).Inc()
}

// RecordCircuitBreakerReject 记录熔断拒绝
func (m *Metrics) RecordCircuitBreakerReject(plugin string) {
	m.CircuitBreakerRejects.WithLabelValues(plugin).Inc()
}

// RecordLoadBalancerSelection 记录负载均衡选择
func (m *Metrics) RecordLoadBalancerSelection(plugin, strategy, instance string) {
	m.LoadBalancerSelections.WithLabelValues(plugin, strategy, instance).Inc()
}

// RecordHealthCheck 记录健康检查
func (m *Metrics) RecordHealthCheck(plugin, result string, durationSeconds float64) {
	m.HealthCheckTotal.WithLabelValues(plugin, result).Inc()
	m.HealthCheckDuration.WithLabelValues(plugin).Observe(durationSeconds)
}

// RecordHeartbeat 记录心跳
func (m *Metrics) RecordHeartbeat(plugin, instance string) {
	m.HeartbeatTotal.WithLabelValues(plugin, instance).Inc()
}

// ===============================
// 全局单例
// ===============================

var globalMetrics *Metrics

// GetMetrics 获取全局指标实例
func GetMetrics() *Metrics {
	if globalMetrics == nil {
		globalMetrics = NewMetrics()
	}
	return globalMetrics
}
