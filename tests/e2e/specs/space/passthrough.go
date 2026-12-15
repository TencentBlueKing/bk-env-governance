package space

import (
	"context"
	"net/http"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestSpace_SearchBkcc_CookieIgnoresForgedPassthrough Cookie 登录忽略伪造透传头。
func TestSpace_SearchBkcc_CookieIgnoresForgedPassthrough(t testctx.T) {
	mock := extAPIMock(t)
	mock.ResetLastAuthorization()
	client := e2e.NewCookieClient()
	client.PassthroughJSON = `{"bk_ticket":"forged"}`

	resp, err := client.Space.SearchBkccBusinesses(context.Background(), "")
	require.NoError(t, err)
	require.NotEqual(t, http.StatusUnauthorized, getStatusCode(resp))
	require.Equal(t, "e2e-ticket", mock.LastAuthorization()[auth.CredTypeBkTicket])
}

// TestUserToken_CookieLoginExchangesAccessToken 网页（Cookie）登录访问平台后，environment-server 经 auth_api
// 换取并托管用户 access_token；Bearer 请求不带 bk_ticket，不触发换取。
// 平台已持有有效令牌时不重复换取（同一轮其他 Cookie 用例可能先换取过），故只断言最终持有令牌。
func TestUserToken_CookieLoginExchangesAccessToken(t testctx.T) {
	mock := extAPIMock(t)

	viewer := e2e.NewViewerClient()
	for range 3 {
		_, err := viewer.Space.List(context.Background(), 1, 1)
		require.NoError(t, err)
	}
	time.Sleep(1500 * time.Millisecond)
	require.Equal(t, 0, mock.AuthAPIExchangeCount(e2e.E2EViewerUserID), "Bearer 请求不应触发换取")
	require.Empty(t, mock.AuthAPIToken(e2e.E2EViewerUserID))

	user := e2e.E2EAdminUserID
	cookie := e2e.NewCookieClient()
	deadline := time.Now().Add(15 * time.Second)
	for mock.AuthAPIToken(user) == "" || mock.AuthAPIExchangeCount(user) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("Cookie 登录后 environment-server 未换取 %s 的 access_token", user)
		}
		_, err := cookie.Space.List(context.Background(), 1, 1)
		require.NoError(t, err)
		time.Sleep(time.Second)
	}
}
