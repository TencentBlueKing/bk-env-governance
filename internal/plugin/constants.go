// Package plugin 提供插件管理服务的常量定义。
package plugin

import "time"

// 插件状态常量
const (
	// PluginStatusActive 活跃状态，可正常使用
	PluginStatusActive = "active"
	// PluginStatusDisabled 已禁用状态，拒绝新请求
	PluginStatusDisabled = "disabled"
	// PluginStatusDeprecated 已废弃状态，记录警告日志但仍执行请求
	PluginStatusDeprecated = "deprecated"
)

// 实例状态常量
const (
	// InstanceStatusActive 活跃状态，可接收请求
	InstanceStatusActive = "active"
	// InstanceStatusDraining 排空中，不接收新请求
	InstanceStatusDraining = "draining"
	// InstanceStatusDown 下线状态
	InstanceStatusDown = "down"
)

// 健康状态常量
const (
	// HealthStatusHealthy 健康状态
	HealthStatusHealthy = "healthy"
	// HealthStatusUnhealthy 不健康状态
	HealthStatusUnhealthy = "unhealthy"
	// HealthStatusUnknown 未知状态
	HealthStatusUnknown = "unknown"
)

// 插件类型常量
const (
	// PluginTypeAliyun 阿里云
	PluginTypeAliyun = "aliyun"
	// PluginTypeTencentCloud 腾讯云
	PluginTypeTencentCloud = "tencentcloud"
	// PluginTypeAWS AWS
	PluginTypeAWS = "aws"
	// PluginTypeHuawei 华为云
	PluginTypeHuawei = "huawei"
	// PluginTypeInternal 内部平台
	PluginTypeInternal = "internal"
	// PluginTypeCustom 自定义（含 K8s/Helm）
	PluginTypeCustom = "custom"
)

// 插件类别常量
const (
	// PluginCategoryCloud 公有云
	PluginCategoryCloud = "cloud"
	// PluginCategoryInternal 内部平台
	PluginCategoryInternal = "internal"
	// PluginCategoryCustom 自定义
	PluginCategoryCustom = "custom"
)

// 标准 Action 常量
const (
	// ActionCreate 创建组件
	ActionCreate = "create"
	// ActionUpdate 更新组件
	ActionUpdate = "update"
	// ActionDelete 删除组件
	ActionDelete = "delete"
	// ActionHealthCheck 健康检查
	ActionHealthCheck = "health_check"
	// ActionGet 获取组件
	ActionGet = "get"
	// ActionList 列出组件
	ActionList = "list"
	// ActionDerive 派生操作
	ActionDerive = "derive"
	// ActionUnderive 取消派生
	ActionUnderive = "underive"
)

// StandardActions 标准 Action 列表
var StandardActions = []string{
	ActionCreate,
	ActionUpdate,
	ActionDelete,
	ActionHealthCheck,
	ActionGet,
	ActionList,
	ActionDerive,
	ActionUnderive,
}

// 调用状态常量
const (
	// CallStatusSuccess 调用成功
	CallStatusSuccess = "success"
	// CallStatusFailed 调用失败
	CallStatusFailed = "failed"
	// CallStatusTimeout 调用超时
	CallStatusTimeout = "timeout"
)

// 负载均衡策略常量（用于配置）
const (
	// LBStrategyWeightedRoundRobin 加权轮询
	LBStrategyWeightedRoundRobin = "weighted_round_robin"
	// LBStrategyLeastConnections 最少连接
	LBStrategyLeastConnections = "least_connections"
	// LBStrategyRandom 随机
	LBStrategyRandom = "random"
	// LBStrategyConsistentHash 一致性哈希
	LBStrategyConsistentHash = "consistent_hash"
)

// 负载均衡器策略常量（用于负载均衡器实现）
const (
	// LoadBalancerWeightedRoundRobin 加权轮询
	LoadBalancerWeightedRoundRobin = "weighted_round_robin"
	// LoadBalancerLeastConnections 最少连接
	LoadBalancerLeastConnections = "least_connections"
	// LoadBalancerRandom 随机
	LoadBalancerRandom = "random"
	// LoadBalancerConsistentHash 一致性哈希
	LoadBalancerConsistentHash = "consistent_hash"
)

// 熔断器状态常量（用于配置）
const (
	// CircuitStateClosed 关闭状态（正常）
	CircuitStateClosed = "closed"
	// CircuitStateOpen 打开状态（熔断）
	CircuitStateOpen = "open"
	// CircuitStateHalfOpen 半开状态（探测）
	CircuitStateHalfOpen = "half_open"
)

// 熔断器状态常量（用于熔断器实现）
const (
	// CircuitBreakerStateClosed 关闭状态（正常）
	CircuitBreakerStateClosed = "closed"
	// CircuitBreakerStateOpen 打开状态（熔断）
	CircuitBreakerStateOpen = "open"
	// CircuitBreakerStateHalfOpen 半开状态（探测）
	CircuitBreakerStateHalfOpen = "half_open"
)

// 默认配置常量
const (
	// DefaultTimeout 默认超时时间（秒）
	DefaultTimeout = 30
	// DefaultRetryCount 默认重试次数
	DefaultRetryCount = 3
	// DefaultHeartbeatInterval 默认心跳间隔（秒）
	DefaultHeartbeatInterval = 30
	// DefaultHeartbeatTimeout 默认心跳超时时间（秒），3 个心跳周期
	DefaultHeartbeatTimeout = 90
	// DefaultHealthCheckInterval 默认健康检查间隔（秒）
	DefaultHealthCheckInterval = 30
	// DefaultHealthFailureThreshold 默认健康失败阈值
	DefaultHealthFailureThreshold = 3
	// DefaultCircuitBreakerThreshold 默认熔断阈值
	DefaultCircuitBreakerThreshold = 10
	// DefaultCircuitBreakerRecoveryTimeout 默认熔断恢复超时（秒）
	DefaultCircuitBreakerRecoveryTimeout = 30
	// DefaultCircuitBreakerFailureThreshold 默认熔断失败阈值
	DefaultCircuitBreakerFailureThreshold = 10
	// DefaultCircuitBreakerSuccessThreshold 默认熔断恢复成功阈值
	DefaultCircuitBreakerSuccessThreshold = 3
	// DefaultCallLogRetentionDays 默认调用日志保留天数
	DefaultCallLogRetentionDays = 7
	// DefaultWeight 默认实例权重
	DefaultWeight = 100
	// DefaultBatchConcurrency 默认批量执行并发数
	DefaultBatchConcurrency = 10
)

// 默认配置时间常量
const (
	// DefaultTimeoutDuration 默认超时时间
	DefaultTimeoutDuration = DefaultTimeout * time.Second
	// DefaultHeartbeatIntervalDuration 默认心跳间隔
	DefaultHeartbeatIntervalDuration = DefaultHeartbeatInterval * time.Second
	// DefaultHeartbeatTimeoutDuration 默认心跳超时时间
	DefaultHeartbeatTimeoutDuration = DefaultHeartbeatTimeout * time.Second
	// DefaultHealthCheckIntervalDuration 默认健康检查间隔
	DefaultHealthCheckIntervalDuration = DefaultHealthCheckInterval * time.Second
	// DefaultCircuitBreakerRecoveryDuration 默认熔断恢复超时
	DefaultCircuitBreakerRecoveryDuration = DefaultCircuitBreakerRecoveryTimeout * time.Second
	// DefaultCircuitBreakerOpenTimeout 默认熔断开启超时
	DefaultCircuitBreakerOpenTimeout = 30 * time.Second
	// DefaultRetryBackoff 默认重试间隔
	DefaultRetryBackoff = 1 * time.Second
)

// 通信协议常量
const (
	// ProtocolGRPC gRPC 协议
	ProtocolGRPC = "grpc"
)

// IsValidPluginStatus 检查插件状态是否有效
func IsValidPluginStatus(status string) bool {
	switch status {
	case PluginStatusActive, PluginStatusDisabled, PluginStatusDeprecated:
		return true
	default:
		return false
	}
}

// IsValidInstanceStatus 检查实例状态是否有效
func IsValidInstanceStatus(status string) bool {
	switch status {
	case InstanceStatusActive, InstanceStatusDraining, InstanceStatusDown:
		return true
	default:
		return false
	}
}

// IsValidHealthStatus 检查健康状态是否有效
func IsValidHealthStatus(status string) bool {
	switch status {
	case HealthStatusHealthy, HealthStatusUnhealthy, HealthStatusUnknown:
		return true
	default:
		return false
	}
}

// IsValidPluginType 检查插件类型是否有效
func IsValidPluginType(pluginType string) bool {
	switch pluginType {
	case PluginTypeAliyun, PluginTypeTencentCloud, PluginTypeAWS,
		PluginTypeHuawei, PluginTypeInternal, PluginTypeCustom:
		return true
	default:
		return false
	}
}

// IsValidLBStrategy 检查负载均衡策略是否有效
func IsValidLBStrategy(strategy string) bool {
	switch strategy {
	case LBStrategyWeightedRoundRobin, LBStrategyLeastConnections,
		LBStrategyRandom, LBStrategyConsistentHash:
		return true
	default:
		return false
	}
}

// IsStandardAction 检查是否为标准 Action
func IsStandardAction(action string) bool {
	for _, a := range StandardActions {
		if a == action {
			return true
		}
	}
	return false
}

// GetPluginCategoryByType 根据插件类型获取插件类别
func GetPluginCategoryByType(pluginType string) string {
	switch pluginType {
	case PluginTypeAliyun, PluginTypeTencentCloud, PluginTypeAWS, PluginTypeHuawei:
		return PluginCategoryCloud
	case PluginTypeInternal:
		return PluginCategoryInternal
	case PluginTypeCustom:
		return PluginCategoryCustom
	default:
		return PluginCategoryCustom
	}
}
