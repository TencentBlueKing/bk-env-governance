package tcaplus

import (
	"errors"
	"fmt"
)

// ErrOMSCredentialMissing 表示请求 ctx 未携带 OMS 签名密钥：组件未选择 oms_credential_id。
var ErrOMSCredentialMissing = errors.New("未选择 Tcaplus OMS 凭证，请在组件配置中选择 oms_credential_id")

// OMSBusinessError 代表 OMS HTTP API 返回的非零业务码错误（如 code=108 无权限）。
// tcapluszone/handler.go 通过 errors.As 识别此类型，并将其映射为 codes.PermissionDenied
// 而非 codes.Unavailable，让前端下拉提示凭证无法访问该 App 的原因。
type OMSBusinessError struct {
	RawCode int
	Message string
}

func (e *OMSBusinessError) Error() string {
	return fmt.Sprintf("tcaplus OMS error code=%d: %s", e.RawCode, e.Message)
}
