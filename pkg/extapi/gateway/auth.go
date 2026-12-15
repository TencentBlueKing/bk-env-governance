package gateway

import (
	"errors"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// ErrUsernameRequired 未提供操作人。缺操作人时上游按空身份过滤，可能越权枚举。
var ErrUsernameRequired = errors.New("username is required")

// ErrCredentialRequired 未提供用户凭证。缺凭证时上游只能识别到应用，
// 无法按用户权限过滤。
var ErrCredentialRequired = errors.New("bk_ticket, bk_token or access_token is required")

// AuthRequirement 上游接口对调用方身份的要求，由各接口按自身认证方式声明。
// 传给 Request 的 authRequires 为空即不校验，可访问免认证接口。
type AuthRequirement func(auth.UserAuth) error

// RequireUsername 要求身份带操作人，用于上游按 bk_username 过滤可见范围的接口。
func RequireUsername(userAuth auth.UserAuth) error {
	if userAuth.Username == "" {
		return ErrUsernameRequired
	}
	return nil
}

// RequireCredential 要求身份带用户凭证（bk_ticket / bk_token / access_token），
// 用于上游按凭证识别调用方的接口。
func RequireCredential(userAuth auth.UserAuth) error {
	if userAuth.Cred.IsEmpty() {
		return ErrCredentialRequired
	}
	return nil
}
