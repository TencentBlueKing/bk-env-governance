// Package depgraph provides package functionality.
package depgraph

import "fmt"

// 错误码定义
const (
	// 循环依赖相关错误
	ErrCodeCyclicDependency = "DEP-CYC-001" // 检测到循环依赖

	// 类型约束相关错误
	ErrCodeTypeNotAllowed = "DEP-TYP-001" // 组件类型不允许依赖

	// 必需依赖相关错误
	ErrCodeRequiredDepNotFound  = "DEP-REQ-001" // 必需依赖不存在
	ErrCodeRequiredDepNotActive = "DEP-REQ-002" // 必需依赖状态异常

	// 删除相关错误
	ErrCodeHasDependents = "DEP-DEL-001" // 组件被其他组件依赖，无法删除

	// 变量引用相关错误
	ErrCodeRefSyntaxError   = "REF-SYN-001" // 模板语法错误
	ErrCodeRefNodeNotFound  = "REF-MIS-001" // 引用的节点不存在（未在 dependencies 中声明）
	ErrCodeRefFieldNotFound = "REF-MIS-002" // 引用的输出字段不存在
)

// ValidationError 校验错误
type ValidationError struct {
	Code        string   // 错误码
	Message     string   // 错误消息
	NodeID      string   // 相关节点 ID
	CyclePath   []string // 循环路径（循环依赖时有值）
	MissingRefs []string // 未声明的引用（引用校验时有值）
}

// Error 实现 error 接口
func (e *ValidationError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// ValidationResult 校验结果
type ValidationResult struct {
	IsValid bool               // 是否校验通过
	Errors  []*ValidationError // 错误列表
}

// NewValidationResult 创建一个成功的校验结果
func NewValidationResult() *ValidationResult {
	return &ValidationResult{
		IsValid: true,
		Errors:  nil,
	}
}

// AddError 添加校验错误
func (r *ValidationResult) AddError(err *ValidationError) {
	r.IsValid = false
	r.Errors = append(r.Errors, err)
}

// Merge 合并另一个校验结果
func (r *ValidationResult) Merge(other *ValidationResult) {
	if other == nil {
		return
	}
	if !other.IsValid {
		r.IsValid = false
		r.Errors = append(r.Errors, other.Errors...)
	}
}

// NewCyclicDependencyError 创建循环依赖错误
func NewCyclicDependencyError(cyclePath []string) *ValidationError {
	return &ValidationError{
		Code:      ErrCodeCyclicDependency,
		Message:   fmt.Sprintf("检测到循环依赖: %v", cyclePath),
		CyclePath: cyclePath,
	}
}

// NewRequiredDepNotFoundError 创建必需依赖不存在错误
func NewRequiredDepNotFoundError(nodeID, depID string) *ValidationError {
	return &ValidationError{
		Code:    ErrCodeRequiredDepNotFound,
		Message: fmt.Sprintf("必需依赖不存在: %s", depID),
		NodeID:  nodeID,
	}
}

// NewHasDependentsError 创建存在被依赖错误
func NewHasDependentsError(nodeID string, dependents []string) *ValidationError {
	return &ValidationError{
		Code:    ErrCodeHasDependents,
		Message: fmt.Sprintf("节点被以下节点依赖，无法删除: %v", dependents),
		NodeID:  nodeID,
	}
}

// NewRefSyntaxError 创建引用语法错误
func NewRefSyntaxError(expression string, parseErr error) *ValidationError {
	return &ValidationError{
		Code:    ErrCodeRefSyntaxError,
		Message: fmt.Sprintf("模板语法错误: %s, 表达式: %s", parseErr, expression),
	}
}

// NewRefNodeNotFoundError 创建引用节点不存在错误
func NewRefNodeNotFoundError(nodeID string, missingRefs []string) *ValidationError {
	msg := fmt.Sprintf("引用了未声明的依赖: %v", missingRefs)
	if nodeID != "" {
		msg = fmt.Sprintf("组件 %q 引用了未声明的依赖: %v", nodeID, missingRefs)
	}
	return &ValidationError{
		Code:        ErrCodeRefNodeNotFound,
		Message:     msg,
		NodeID:      nodeID,
		MissingRefs: missingRefs,
	}
}
