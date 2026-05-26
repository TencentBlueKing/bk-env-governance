// Package middleware provides package functionality.
package middleware

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/component/bklogin"
)

type contextKey string

const (
	userContextKey contextKey = "user"
)

// GetUserFromContext 从上下文获取用户信息
func GetUserFromContext(ctx context.Context) (*bklogin.UserInfo, bool) {
	user, ok := ctx.Value(userContextKey).(*bklogin.UserInfo)
	return user, ok
}

// SetUserToContext 将用户信息设置到上下文
func SetUserToContext(ctx context.Context, user *bklogin.UserInfo) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}
