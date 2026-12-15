// Package auth 提供 saas-server 的入口登录态校验、请求凭证上下文、CSRF 防护与本地认证接口。
package auth

import (
	"context"
	"net/http"
	"strings"
)

type ctxKey int

const (
	ctxKeyUser ctxKey = iota + 1
	ctxKeyCredential
	ctxKeyRequestID
)

// User 表示通过蓝鲸登录校验后的当前用户信息。
type User struct {
	BkUID       string `json:"bk_uid"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Department  string `json:"department,omitempty"`
	Email       string `json:"email,omitempty"`
}

// Credential 保存入站请求提取的用户凭证，供出站 HTTP 客户端透传至 bkenv 或其他网关服务。
type Credential struct {
	TicketKey     string
	TicketValue   string
	BkUID         string
	Authorization string
	Cookie        string
}

// HasTicket 判断是否已提取到蓝鲸登录票据（bk_ticket 或 bk_token）。
func (c Credential) HasTicket() bool {
	return c.TicketKey != "" && c.TicketValue != ""
}

// WithUser 将已认证用户写入上下文。
func WithUser(ctx context.Context, user *User) context.Context {
	if user == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyUser, user)
}

// UserFromContext 从上下文读取当前认证用户。
func UserFromContext(ctx context.Context) (*User, bool) {
	if ctx == nil {
		return nil, false
	}
	u, ok := ctx.Value(ctxKeyUser).(*User)
	return u, ok && u != nil
}

// WithCredential 将请求提取的凭证写入上下文。
func WithCredential(ctx context.Context, cred Credential) context.Context {
	return context.WithValue(ctx, ctxKeyCredential, cred)
}

// CredentialFromContext 从上下文读取请求凭证。
func CredentialFromContext(ctx context.Context) (Credential, bool) {
	if ctx == nil {
		return Credential{}, false
	}
	c, ok := ctx.Value(ctxKeyCredential).(Credential)
	return c, ok
}

// WithRequestID 将请求追踪 ID 写入上下文。
func WithRequestID(ctx context.Context, reqID string) context.Context {
	if strings.TrimSpace(reqID) == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyRequestID, strings.TrimSpace(reqID))
}

// RequestIDFromContext 从上下文读取请求追踪 ID。
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(ctxKeyRequestID).(string)
	return v
}

// ExtractCredential 从 HTTP 请求提取登录票据、Authorization 与 Cookie。
func ExtractCredential(r *http.Request) Credential {
	if r == nil {
		return Credential{}
	}
	cred := Credential{
		Authorization: strings.TrimSpace(r.Header.Get("Authorization")),
		Cookie:        r.Header.Get("Cookie"),
	}
	if c, err := r.Cookie("bk_uid"); err == nil {
		cred.BkUID = strings.TrimSpace(c.Value)
	}
	if c, err := r.Cookie("bk_ticket"); err == nil && strings.TrimSpace(c.Value) != "" {
		cred.TicketKey = "bk_ticket"
		cred.TicketValue = strings.TrimSpace(c.Value)
		return cred
	}
	if c, err := r.Cookie("bk_token"); err == nil && strings.TrimSpace(c.Value) != "" {
		cred.TicketKey = "bk_token"
		cred.TicketValue = strings.TrimSpace(c.Value)
	}
	return cred
}
