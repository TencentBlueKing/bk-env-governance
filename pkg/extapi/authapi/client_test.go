package authapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testAppCode   = "bk-env"
	testAppSecret = "app-secret-value"
	testTicket    = "ticket-value"
	testRefresh   = "refresh-value"
)

const okBody = `{"result":true,"code":"0","message":"","data":{"user_id":"alice",` +
	`"access_token":"at-1","expires_in":15551999,"user_type":"rtx","refresh_token":"rt-1"}}`

func newTestClient(t *testing.T, handler http.HandlerFunc, opts ...Option) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(Config{URL: srv.URL + "/auth_api", AppCode: testAppCode, AppSecret: testAppSecret, EnvName: "prod"}, opts...)
	require.NoError(t, err)
	return c
}

func TestNew_RequiresURLAndAppCredentials(t *testing.T) {
	t.Parallel()
	for name, cfg := range map[string]Config{
		"缺少地址":        {AppCode: "a", AppSecret: "s"},
		"缺少 app_code": {URL: "http://x", AppSecret: "s"},
		"缺少密钥":        {URL: "http://x", AppCode: "a"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := New(cfg)
			require.ErrorIs(t, err, ErrConfigRequired)
		})
	}
}

func TestExchange_SendsAuthorizationCodeGrant(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/auth_api/token/", r.URL.Path)
		require.NoError(t, r.ParseForm())
		assert.Equal(t, testAppCode, r.PostForm.Get("app_code"))
		assert.Equal(t, testAppSecret, r.PostForm.Get("app_secret"))
		assert.Equal(t, "prod", r.PostForm.Get("env_name"))
		assert.Equal(t, "authorization_code", r.PostForm.Get("grant_type"))
		assert.Equal(t, "0", r.PostForm.Get("need_new_token"))
		assert.Equal(t, "alice", r.PostForm.Get("rtx"))
		assert.Equal(t, testTicket, r.PostForm.Get("bk_ticket"))
		_, _ = w.Write([]byte(okBody))
	})

	tok, err := c.Exchange(context.Background(), "alice", testTicket)
	require.NoError(t, err)
	assert.Equal(t, Token{
		AccessToken: "at-1", RefreshToken: "rt-1", ExpiresIn: 15551999 * time.Second, UserID: "alice",
	}, *tok)
}

func TestRefresh_SendsRefreshTokenGrantWithoutReuse(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/auth_api/refresh_token/", r.URL.Path)
		q := r.URL.Query()
		assert.Equal(t, testAppCode, q.Get("app_code"))
		assert.Equal(t, "prod", q.Get("env_name"))
		assert.Equal(t, "refresh_token", q.Get("grant_type"))
		assert.Equal(t, testRefresh, q.Get("refresh_token"))
		assert.False(t, q.Has("need_new_token"), "刷新必须换新令牌，不能复用现有令牌")
		_, _ = w.Write([]byte(okBody))
	})

	tok, err := c.Refresh(context.Background(), testRefresh)
	require.NoError(t, err)
	assert.Equal(t, "at-1", tok.AccessToken)
	assert.Equal(t, "rt-1", tok.RefreshToken)
}

func TestClient_BusinessErrorOnHTTP200(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"数字 code":      `{"message":"Parameters error, access_token 验证失败","code":1308406,"data":null,"result":false}`,
		"result 为假":    `{"message":"ticket invalid","code":"0","result":false}`,
		"缺少令牌":         `{"message":"","code":"0","result":true,"data":{"user_id":"alice"}}`,
		"code 非 0 字符串": `{"message":"bad","code":"1308406","result":true,"data":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			})
			_, err := c.Exchange(context.Background(), "alice", testTicket)
			require.ErrorIs(t, err, ErrBusiness)
			assert.NotErrorIs(t, err, ErrUnavailable)
		})
	}
}

func TestClient_TransportFailuresAreUnavailable(t *testing.T) {
	t.Parallel()
	t.Run("非 200", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		})
		_, err := c.Refresh(context.Background(), testRefresh)
		require.ErrorIs(t, err, ErrUnavailable)
		assert.NotErrorIs(t, err, ErrBusiness)
	})
	t.Run("超时", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(time.Second):
			case <-r.Context().Done():
			}
		}, WithTimeout(50*time.Millisecond))
		_, err := c.Exchange(context.Background(), "alice", testTicket)
		require.ErrorIs(t, err, ErrUnavailable)
	})
	t.Run("响应不是 JSON", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html>"))
		})
		_, err := c.Exchange(context.Background(), "alice", testTicket)
		require.ErrorIs(t, err, ErrUnavailable)
	})
}

func TestClient_ErrorsDoNotLeakSecrets(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom " + testTicket))
	})
	slow := newTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(time.Second):
		case <-r.Context().Done():
		}
	}, WithTimeout(20*time.Millisecond))
	for name, call := range map[string]func() error{
		"换取 5xx": func() error { _, err := c.Exchange(context.Background(), "alice", testTicket); return err },
		"刷新 5xx": func() error { _, err := c.Refresh(context.Background(), testRefresh); return err },
		"刷新超时":   func() error { _, err := slow.Refresh(context.Background(), testRefresh); return err },
	} {
		err := call()
		require.Error(t, err, name)
		for _, secret := range []string{testTicket, testRefresh, testAppSecret} {
			assert.NotContains(t, err.Error(), secret, name)
		}
	}
}
