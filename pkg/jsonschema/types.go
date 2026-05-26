// Package jsonschema 提供基于 JSON Schema (Draft-07 子集) 的数据校验能力。
// 该包为跨服务共享库，供 environment-server、task-server、plugin-server 等独立进程使用。
package jsonschema

import (
	"fmt"
	"strings"
)

// ValidationResult 表示校验结果。
type ValidationResult struct {
	Valid  bool         // 是否校验通过
	Errors []FieldError // 校验错误列表
}

// FieldError 表示单个字段的校验错误。
type FieldError struct {
	Path    string // 字段路径，如 "resources.cpu" 或 "tags[0]"
	Message string // 错误描述
}

// Error 返回 FieldError 的字符串表示。
func (e FieldError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

// NewValidResult 创建一个校验通过的结果。
func NewValidResult() *ValidationResult {
	return &ValidationResult{Valid: true, Errors: nil}
}

// NewInvalidResult 创建一个校验失败的结果。
func NewInvalidResult(errs ...FieldError) *ValidationResult {
	return &ValidationResult{Valid: false, Errors: errs}
}

// AddError 添加一个校验错误，并将 Valid 置为 false。
func (r *ValidationResult) AddError(path, message string) {
	r.Valid = false
	r.Errors = append(r.Errors, FieldError{Path: path, Message: message})
}

// Merge 合并另一个校验结果。
func (r *ValidationResult) Merge(other *ValidationResult) {
	if other == nil {
		return
	}
	if !other.Valid {
		r.Valid = false
		r.Errors = append(r.Errors, other.Errors...)
	}
}

// ErrorMessages 返回所有错误的字符串列表。
func (r *ValidationResult) ErrorMessages() []string {
	msgs := make([]string, 0, len(r.Errors))
	for _, e := range r.Errors {
		msgs = append(msgs, e.Error())
	}
	return msgs
}

// String 返回校验结果的简要描述。
func (r *ValidationResult) String() string {
	if r.Valid {
		return "valid"
	}
	return fmt.Sprintf("invalid: %s", strings.Join(r.ErrorMessages(), "; "))
}

// joinPath 拼接字段路径。
func joinPath(parent, child string) string {
	if parent == "" {
		return child
	}
	return parent + "." + child
}

// indexPath 生成数组元素的路径。
func indexPath(parent string, index int) string {
	return fmt.Sprintf("%s[%d]", parent, index)
}
