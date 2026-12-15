package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// CredTypeAccessToken 长期用户凭证，有效期以天计，CLI 等工具使用。
	CredTypeAccessToken = "access_token"
	// CredTypeBkTicket 短期用户凭证，有效期以小时计。
	CredTypeBkTicket = "bk_ticket"
	// CredTypeBkToken 短期用户凭证，与 bk_ticket 功能一致，视平台配置二选一。
	CredTypeBkToken = "bk_token"

	metadataKeyCredType  = "x-user-credential-type"
	metadataKeyCredValue = "x-user-credential-value"
)

// Credential 用户在蓝鲸网关侧的认证凭证。同一时刻只会存在一种类型。
type Credential struct {
	Type  string
	Value string
}

// ParsePassthroughCredential 解析透传 JSON 对象，按 bk_ticket、bk_token、access_token
// 顺序取出第一个去空白后非空的字符串凭证。非法 JSON 或根不是对象时返回 error；未知 key 与非字符串值忽略。
func ParsePassthroughCredential(raw string) (Credential, error) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return Credential{}, fmt.Errorf("parse passthrough credential: %w", err)
	}
	if obj == nil {
		return Credential{}, fmt.Errorf("parse passthrough credential: json root is not an object")
	}
	for _, credType := range []string{CredTypeBkTicket, CredTypeBkToken, CredTypeAccessToken} {
		s, ok := obj[credType].(string)
		if !ok {
			continue
		}
		if cred := NewCredential(credType, s); !cred.IsEmpty() {
			return cred, nil
		}
	}
	return Credential{}, nil
}

// NewCredential 构造用户凭证，仅接受白名单内的类型，其余一律返回空凭证。
//
// 白名单是安全边界而非防御性冗余：凭证类型最终会作为 key 拼进网关的
// X-Bkapi-Authorization 载荷，若放行任意类型，外部即可传 bk_app_secret
// 覆盖应用密钥。
func NewCredential(credType, value string) Credential {
	value = strings.TrimSpace(value)
	if value == "" {
		return Credential{}
	}
	switch credType {
	case CredTypeAccessToken, CredTypeBkTicket, CredTypeBkToken:
		return Credential{Type: credType, Value: value}
	default:
		return Credential{}
	}
}

// IsEmpty 判断凭证是否为空。空凭证表示调用方只能以应用态访问网关。
func (c Credential) IsEmpty() bool {
	return c.Type == "" || c.Value == ""
}

// UserAuth 调用外部网关时使用的调用方身份。Username 与 Cred 均可为空：
// 两者都空即纯应用态，只有 Username 即应用态带操作人，都有则为用户态。
type UserAuth struct {
	Username string
	Cred     Credential
}

// UserAuthFromContext 从 gRPC incoming metadata 还原调用方身份。
func UserAuthFromContext(ctx context.Context) UserAuth {
	userAuth := UserAuth{Username: GetUsername(ctx)}
	credType, credValue := metadataValue(ctx, metadataKeyCredType), metadataValue(ctx, metadataKeyCredValue)
	userAuth.Cred = NewCredential(credType, credValue)
	return userAuth
}
