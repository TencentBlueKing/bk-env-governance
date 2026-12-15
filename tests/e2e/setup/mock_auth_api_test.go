package setup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	pkgauth "github.com/Tencent/bk-env-governance/pkg/auth"
	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

func TestMockAuthAPI_ExchangeRefreshAndJOBCheck(t *testing.T) {
	// 测试场景：真实 auth_api / JOB 客户端访问 mock；mock JOB 开启用户令牌校验
	// 预期结果：只有 auth_api mock 签发且仍有效的令牌能调 JOB；刷新与作废后旧令牌被拒
	ctx := context.Background()
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	srv.JOBRequireUserToken(true)

	api, err := authapi.New(authapi.Config{URL: srv.AuthAPIURL(), AppCode: "bk-env", AppSecret: "s"})
	require.NoError(t, err)
	jc, err := job.NewFromConfig(pkgconfig.BkAPIGWConfig{
		URLTmpl: srv.URLTmpl(), Stage: "prod", AppCode: "bk-env", AppSecret: "s",
	}, zap.NewNop())
	require.NoError(t, err)
	asUser := func(token string) job.Client {
		return jc.WithUserAuth(pkgauth.UserAuth{
			Username: "alice", Cred: pkgauth.NewCredential(pkgauth.CredTypeAccessToken, token),
		})
	}
	submit := func(c job.Client) error {
		_, err := c.FastExecuteScript(ctx, &job.ScriptRequest{
			BizID: 1, TaskName: "t", Script: "echo", Hosts: []job.Host{{HostID: 1}},
		})
		return err
	}

	_, err = api.Exchange(ctx, "alice", "")
	require.ErrorIs(t, err, authapi.ErrBusiness, "缺少 ticket")

	tok, err := api.Exchange(ctx, "alice", "e2e-ticket")
	require.NoError(t, err)
	assert.Equal(t, "alice", tok.UserID)
	assert.Equal(t, tok.AccessToken, srv.AuthAPIToken("alice"))

	again, err := api.Exchange(ctx, "alice", "e2e-ticket")
	require.NoError(t, err)
	assert.Equal(t, tok.AccessToken, again.AccessToken, "need_new_token=0 复用现有令牌")
	assert.Equal(t, 2, srv.AuthAPIExchangeCount("alice"))

	require.NoError(t, submit(asUser(tok.AccessToken)))
	require.ErrorIs(t, submit(jc.WithOperator("alice")), gateway.ErrUnauthenticated, "只带 bk_username")
	require.ErrorIs(t, submit(asUser("forged")), gateway.ErrUnauthenticated)

	refreshed, err := api.Refresh(ctx, tok.RefreshToken)
	require.NoError(t, err)
	require.ErrorIs(t, submit(asUser(tok.AccessToken)), gateway.ErrUnauthenticated, "刷新后旧令牌失效")
	require.NoError(t, submit(asUser(refreshed.AccessToken)))

	srv.AuthAPIRevoke("alice")
	require.ErrorIs(t, submit(asUser(refreshed.AccessToken)), gateway.ErrUnauthenticated)
}

func TestMockJOB_UserTokenCheckOffByDefault(t *testing.T) {
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	jc, err := job.NewFromConfig(pkgconfig.BkAPIGWConfig{
		URLTmpl: srv.URLTmpl(), Stage: "prod", AppCode: "bk-env", AppSecret: "s",
	}, zap.NewNop())
	require.NoError(t, err)
	_, err = jc.WithOperator("alice").FastExecuteScript(context.Background(), &job.ScriptRequest{
		BizID: 1, TaskName: "t", Script: "echo", Hosts: []job.Host{{HostID: 1}},
	})
	require.NoError(t, err)
}
