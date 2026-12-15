package binaryapp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/usertoken"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

type fakeTokens struct {
	tokens      map[string]string
	err         error
	calls       []string
	invalidated []string
}

func (f *fakeTokens) AccessToken(_ context.Context, username string) (string, error) {
	f.calls = append(f.calls, username)
	if f.err != nil {
		return "", f.err
	}
	tok, ok := f.tokens[username]
	if !ok {
		return "", usertoken.ErrNoToken
	}
	return tok, nil
}

func (f *fakeTokens) Invalidate(_ context.Context, username string) error {
	f.invalidated = append(f.invalidated, username)
	delete(f.tokens, username)
	return nil
}

func newUserTokenPlugin(enabled bool) (*binaryAppPlugin, *fakeJOB, *fakeTokens) {
	cfg := testConfig()
	cfg.JOB.UserToken = enabled
	fj := newFakeJOB()
	tokens := &fakeTokens{tokens: map[string]string{"alice": "secret-at-alice"}}
	p := newPlugin(cfg, nil, WithJOB(fj), WithUserTokens(tokens))
	clock := newFakeClock()
	p.now, p.sleep = clock.now, clock.sleep
	return p, fj, tokens
}

func pushConfig(p *binaryAppPlugin, operator string) (map[string]any, error) {
	cfg := appConfig("cvm", bkrepoPackage(), cvmCarrier())
	cfg[keyOperator] = operator
	return p.ExecuteReleaseStep(context.Background(), step("push_config", "create"), cfg)
}

const notLoggedIn = "用户 alice 尚未在平台网页登录，无法以其身份调用 JOB，请登录后重试"

func TestUserToken_CallsJOBWithStarterAccessToken(t *testing.T) {
	p, fj, tokens := newUserTokenPlugin(true)

	out, err := pushConfig(p, "alice")
	require.NoError(t, err)

	assert.Equal(t, auth.UserAuth{
		Username: "alice", Cred: auth.NewCredential(auth.CredTypeAccessToken, "secret-at-alice"),
	}, fj.userAuth)
	assert.NotEmpty(t, fj.pushes)
	assert.Equal(t, []string{"alice"}, tokens.calls)
	assert.NotContains(t, fmt.Sprint(out), "secret-at")
}

func TestUserToken_NotLoggedInFailsWithoutCallingJOB(t *testing.T) {
	p, fj, tokens := newUserTokenPlugin(true)
	delete(tokens.tokens, "alice")

	_, err := pushConfig(p, "alice")

	require.Error(t, err)
	assert.Contains(t, err.Error(), notLoggedIn)
	assert.False(t, types.IsRetryable(err))
	assert.Empty(t, fj.pushes)
	assert.Empty(t, fj.scripts)
}

func TestUserToken_UnknownStarter(t *testing.T) {
	for _, operator := range []string{"", " ", auth.SystemOperator} {
		t.Run(fmt.Sprintf("%q", operator), func(t *testing.T) {
			p, fj, tokens := newUserTokenPlugin(true)
			_, err := pushConfig(p, operator)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "无法确定发起人，不能以用户身份调用 JOB")
			assert.Empty(t, tokens.calls)
			assert.Empty(t, fj.pushes)
		})
	}
}

func TestUserToken_TokenServiceUnavailableIsRetryable(t *testing.T) {
	p, fj, tokens := newUserTokenPlugin(true)
	tokens.err = fmt.Errorf("%w: connection refused", usertoken.ErrUnavailable)

	_, err := pushConfig(p, "alice")

	require.Error(t, err)
	assert.True(t, types.IsRetryable(err))
	assert.Empty(t, fj.pushes)
}

func TestUserToken_JOBRejectsTokenInvalidates(t *testing.T) {
	p, fj, tokens := newUserTokenPlugin(true)
	fj.submitErr = fmt.Errorf("%w: access_token is invalid", gateway.ErrUnauthenticated)

	_, err := pushConfig(p, "alice")

	require.Error(t, err)
	assert.Contains(t, err.Error(), notLoggedIn)
	assert.Equal(t, []string{"alice"}, tokens.invalidated)
	assert.NotContains(t, err.Error(), "secret-at")
}

func TestUserToken_DisabledUsesOperatorOnly(t *testing.T) {
	p, fj, tokens := newUserTokenPlugin(false)

	_, err := pushConfig(p, "alice")
	require.NoError(t, err)
	assert.Equal(t, auth.UserAuth{Username: "alice"}, fj.userAuth)
	assert.Empty(t, tokens.calls)

	fj.submitErr = errors.Join(gateway.ErrUnauthenticated)
	_, err = pushConfig(p, "alice")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), notLoggedIn)
	assert.Empty(t, tokens.invalidated)
}
