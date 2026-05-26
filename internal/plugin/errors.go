// Package plugin 提供插件管理服务的错误码定义。
package plugin

import (
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// 错误码前缀定义
const (
	// ErrorCodePrefix 插件服务错误码前缀
	ErrorCodePrefix = "PLG"
)

// 参数校验错误码 (PLG-VAL-xxx)
const (
	// ErrCodeValidation 通用参数校验失败
	ErrCodeValidation = "PLG-VAL-001"
	// ErrCodeInvalidCapabilities 能力声明无效
	ErrCodeInvalidCapabilities = "PLG-VAL-002"
	// ErrCodeInvalidEndpoint 服务地址格式错误
	ErrCodeInvalidEndpoint = "PLG-VAL-003"
	// ErrCodePluginDisabled 插件已禁用
	ErrCodePluginDisabled = "PLG-VAL-004"
	// ErrCodeActionNotSupported Action 不支持
	ErrCodeActionNotSupported = "PLG-VAL-005"
	// ErrCodeInvalidInputSchema 自定义 Action 参数不符合 Schema
	ErrCodeInvalidInputSchema = "PLG-VAL-006"
	// ErrCodeStatusNotApplicable 组件状态不适用于该 Action
	ErrCodeStatusNotApplicable = "PLG-VAL-007"
)

// 资源不存在错误码 (PLG-NF-xxx)
const (
	// ErrCodePluginNotFound 插件不存在
	ErrCodePluginNotFound = "PLG-NF-001"
	// ErrCodeInstanceNotFound 实例不存在
	ErrCodeInstanceNotFound = "PLG-NF-002"
)

// 冲突错误码 (PLG-CONF-xxx)
const (
	// ErrCodePluginExists 插件名称+版本已存在
	ErrCodePluginExists = "PLG-CONF-001"
	// ErrCodePluginInUse 插件被组件引用，无法注销
	ErrCodePluginInUse = "PLG-CONF-002"
	// ErrCodeInstanceExists 实例已存在
	ErrCodeInstanceExists = "PLG-CONF-003"
)

// 内部错误码 (PLG-INT-xxx)
const (
	// ErrCodeInternal 内部错误
	ErrCodeInternal = "PLG-INT-001"
	// ErrCodeInternalError 内部错误（别名）
	ErrCodeInternalError = "PLG-INT-001"
	// ErrCodeNoHealthyInstance 无可用健康实例
	ErrCodeNoHealthyInstance = "PLG-INT-002"
	// ErrCodePluginCallFailed 插件调用失败
	ErrCodePluginCallFailed = "PLG-INT-003"
)

// 执行错误码 (PLG-EXEC-xxx)
const (
	// ErrCodeExecutionFailed 插件执行失败
	ErrCodeExecutionFailed = "PLG-EXEC-001"
	// ErrCodeInvalidResponse 插件返回格式错误
	ErrCodeInvalidResponse = "PLG-EXEC-002"
)

// 超时错误码 (PLG-TIMEOUT-xxx)
const (
	// ErrCodeTimeout 插件调用超时
	ErrCodeTimeout = "PLG-TIMEOUT-001"
)

// 熔断错误码 (PLG-CB-xxx)
const (
	// ErrCodeCircuitOpen 插件熔断中
	ErrCodeCircuitOpen = "PLG-CB-001"
	// ErrCodeHealthCheckFailed 健康检查失败
	ErrCodeHealthCheckFailed = "PLG-CB-002"
)

// PluginError 插件服务错误类型
type PluginError struct {
	Code    string
	Message string
	Cause   error
}

// Error 实现 error 接口
func (e *PluginError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap 返回原因错误
func (e *PluginError) Unwrap() error {
	return e.Cause
}

// NewPluginError 创建新的插件错误
func NewPluginError(code, message string) *PluginError {
	return &PluginError{Code: code, Message: message}
}

// NewPluginErrorWithCause 创建带原因的插件错误
func NewPluginErrorWithCause(code, message string, cause error) *PluginError {
	return &PluginError{Code: code, Message: message, Cause: cause}
}

// ToGRPCError 将 PluginError 转换为 gRPC 状态错误
func (e *PluginError) ToGRPCError() error {
	code := codeToGRPCCode(e.Code)
	return status.Error(code, e.Error())
}

// codeToGRPCCode 将错误码映射到 gRPC 状态码
func codeToGRPCCode(code string) codes.Code {
	switch code {
	case ErrCodeValidation, ErrCodeInvalidCapabilities, ErrCodeInvalidEndpoint,
		ErrCodePluginDisabled, ErrCodeActionNotSupported, ErrCodeInvalidInputSchema,
		ErrCodeStatusNotApplicable:
		return codes.InvalidArgument
	case ErrCodePluginNotFound, ErrCodeInstanceNotFound:
		return codes.NotFound
	case ErrCodePluginExists, ErrCodePluginInUse, ErrCodeInstanceExists:
		return codes.AlreadyExists
	case ErrCodeTimeout:
		return codes.DeadlineExceeded
	case ErrCodeCircuitOpen, ErrCodeNoHealthyInstance:
		return codes.Unavailable
	default:
		return codes.Internal
	}
}

// 常用错误构造函数

// ErrPluginNotFound 插件不存在错误
func ErrPluginNotFound(name string) *PluginError {
	return NewPluginError(ErrCodePluginNotFound, fmt.Sprintf("插件 '%s' 不存在", name))
}

// ErrPluginExists 插件已存在错误
func ErrPluginExists(name, version string) *PluginError {
	return NewPluginError(ErrCodePluginExists, fmt.Sprintf("插件 '%s' 版本 '%s' 已存在", name, version))
}

// ErrInstanceNotFound 实例不存在错误
func ErrInstanceNotFound(instanceID string) *PluginError {
	return NewPluginError(ErrCodeInstanceNotFound, fmt.Sprintf("实例 '%s' 不存在", instanceID))
}

// ErrInstanceExists 实例已存在错误
func ErrInstanceExists(instanceID string) *PluginError {
	return NewPluginError(ErrCodeInstanceExists, fmt.Sprintf("实例 '%s' 已存在", instanceID))
}

// ErrPluginDisabled 插件已禁用错误
func ErrPluginDisabled(name string) *PluginError {
	return NewPluginError(ErrCodePluginDisabled, fmt.Sprintf("插件 '%s' 已禁用", name))
}

// ErrActionNotSupported Action 不支持错误
func ErrActionNotSupported(pluginName, action string) *PluginError {
	return NewPluginError(ErrCodeActionNotSupported, fmt.Sprintf("插件 '%s' 不支持 Action '%s'", pluginName, action))
}

// ErrNoHealthyInstance 无可用健康实例错误
func ErrNoHealthyInstance(pluginName string) *PluginError {
	return NewPluginError(ErrCodeNoHealthyInstance, fmt.Sprintf("插件 '%s' 无可用健康实例", pluginName))
}

// ErrCircuitOpen 熔断错误
func ErrCircuitOpen(pluginName string) *PluginError {
	return NewPluginError(ErrCodeCircuitOpen, fmt.Sprintf("插件 '%s' 处于熔断状态", pluginName))
}

// ErrPluginCallFailed 插件调用失败错误
func ErrPluginCallFailed(pluginName string, cause error) *PluginError {
	return NewPluginErrorWithCause(ErrCodePluginCallFailed, fmt.Sprintf("调用插件 '%s' 失败", pluginName), cause)
}

// ErrTimeout 超时错误
func ErrTimeout(pluginName string) *PluginError {
	return NewPluginError(ErrCodeTimeout, fmt.Sprintf("调用插件 '%s' 超时", pluginName))
}

// ErrInvalidEndpoint 无效端点格式错误
func ErrInvalidEndpoint(endpoint string) *PluginError {
	return NewPluginError(ErrCodeInvalidEndpoint, fmt.Sprintf("服务地址 '%s' 格式无效", endpoint))
}

// ErrPluginInUse 插件被引用错误
func ErrPluginInUse(name string) *PluginError {
	return NewPluginError(ErrCodePluginInUse, fmt.Sprintf("插件 '%s' 被组件引用，无法注销", name))
}

// NewCircuitOpenError 创建熔断错误
func NewCircuitOpenError(pluginName string) *PluginError {
	return NewPluginError(ErrCodeCircuitOpen, fmt.Sprintf("插件 '%s' 处于熔断状态", pluginName))
}

// NewNoHealthyInstanceError 创建无健康实例错误
func NewNoHealthyInstanceError(pluginName string) *PluginError {
	return NewPluginError(ErrCodeNoHealthyInstance, fmt.Sprintf("插件 '%s' 无可用健康实例", pluginName))
}

// NewInternalError 创建内部错误
func NewInternalError(msg string, cause error) *PluginError {
	return NewPluginErrorWithCause(ErrCodeInternal, msg, cause)
}
