package binaryapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/usertoken"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

// WithUserTokens 设置发起人令牌来源；binary_app.job.user_token 开启时 JOB 以发起人的 access_token 调用。
func WithUserTokens(p usertoken.Provider) Option {
	return func(b *binaryAppPlugin) { b.tokens = p }
}

func notLoggedInError(operator string) error {
	return types.NewPluginError(types.ErrCodeAuthFailed,
		fmt.Sprintf("用户 %s 尚未在平台网页登录，无法以其身份调用 JOB，请登录后重试", operator), false)
}

// jobClient 返回以发起人身份调用的 JOB 客户端：关闭 user_token 时只带 bk_username，开启时带 access_token。
func (p *binaryAppPlugin) jobClient(ctx context.Context, operator string) (job.Client, error) {
	if !p.cfg.JOB.UserToken {
		return p.job.WithOperator(operator), nil
	}
	operator = strings.TrimSpace(operator)
	if operator == "" || operator == auth.SystemOperator {
		return nil, types.NewPluginError(types.ErrCodeAuthFailed, "无法确定发起人，不能以用户身份调用 JOB", false)
	}
	if p.tokens == nil {
		return nil, types.NewPluginError(types.ErrCodeInternalError,
			"未接入用户令牌服务，无法以用户身份调用 JOB", false)
	}
	token, err := p.tokens.AccessToken(ctx, operator)
	switch {
	case errors.Is(err, usertoken.ErrNoToken):
		return nil, notLoggedInError(operator)
	case errors.Is(err, usertoken.ErrUnavailable):
		return nil, types.NewPluginError(types.ErrCodeInternalError,
			fmt.Sprintf("获取用户 %s 的 JOB 访问令牌失败，请稍后重试", operator), true).WithDetails(err.Error())
	case err != nil:
		return nil, types.NewPluginError(types.ErrCodeAuthFailed,
			fmt.Sprintf("获取用户 %s 的 JOB 访问令牌失败", operator), false).WithDetails(err.Error())
	}
	return p.job.WithUserAuth(auth.UserAuth{
		Username: operator, Cred: auth.NewCredential(auth.CredTypeAccessToken, token),
	}), nil
}

// handleJOBAuthError JOB 拒绝发起人令牌时作废该令牌，提示用户重新登录。
func (p *binaryAppPlugin) handleJOBAuthError(ctx context.Context, operator string, err error) error {
	if err == nil || !p.cfg.JOB.UserToken || p.tokens == nil || !errors.Is(err, gateway.ErrUnauthenticated) {
		return err
	}
	operator = strings.TrimSpace(operator)
	if ierr := p.tokens.Invalidate(ctx, operator); ierr != nil {
		p.logger.Warn("binary-app: invalidate rejected user token failed",
			zap.String("operator", operator), zap.Error(ierr))
	}
	return notLoggedInError(operator)
}
