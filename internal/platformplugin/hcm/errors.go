package hcm

import (
	"errors"
	"fmt"
)

// CodeResourceProcessing 是 bk-hcm 资源被进行中的异步任务锁定时返回的业务错误码（如 CLB 上有 RS 变更任务）。
const CodeResourceProcessing = 2000014

// CodeRecordNotFound 是 bk-hcm 操作的资源已不存在时返回的业务错误码（如删除已删除的 CLB）。
const CodeRecordNotFound = 2000003

// APIError 是 bk-hcm 返回非 0 业务错误码的响应。
type APIError struct {
	Action  string
	Code    int32
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("bk-hcm %s error (code=%d): %s", e.Action, e.Code, e.Message)
}

// IsResourceProcessing 判断错误是否为资源被异步任务锁定，调用方可稍后重试。
func IsResourceProcessing(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == CodeResourceProcessing
}

// IsRecordNotFound 判断错误是否为资源已不存在；删除类操作可视为已完成。
func IsRecordNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == CodeRecordNotFound
}
