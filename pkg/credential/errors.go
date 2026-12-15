package credential

import "errors"

var (
	// ErrCredentialNotFound 未找到有效凭证。
	ErrCredentialNotFound = errors.New("credential not found")
	// ErrCredentialDataInvalid 凭证字段不完整或不符合类型约束。
	ErrCredentialDataInvalid = errors.New("credential data invalid")
	// ErrCredentialUnavailable 指定凭证不存在、不属于该空间、已禁用或已过期。
	ErrCredentialUnavailable = errors.New("凭证不存在或已禁用")
	// ErrCredentialParse 响应数据无法被正确解析。
	ErrCredentialParse = errors.New("parse credential error")
)
