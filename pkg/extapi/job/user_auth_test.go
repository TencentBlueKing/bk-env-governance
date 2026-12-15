package job

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

// authCapture 记录每次请求的 X-Bkapi-Authorization（每次重新解析，不合并）。
func authCapture(t *testing.T, status int, body string) (*httptest.Server, *[]map[string]string) {
	t.Helper()
	var auths []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a map[string]string
		_ = json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &a)
		auths = append(auths, a)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &auths
}

const okJobBody = `{"data":{"job_instance_id":1,"step_instance_id":2}}`

func scriptReq() *ScriptRequest {
	return &ScriptRequest{BizID: 1, TaskName: "t", Script: "echo", Hosts: []Host{{HostID: 1}}}
}

func TestWithUserAuth_SendsAccessToken(t *testing.T) {
	srv, auths := authCapture(t, http.StatusOK, okJobBody)
	c := newTestClient(t, srv.URL, nil).WithUserAuth(auth.UserAuth{
		Username: "alice", Cred: auth.NewCredential(auth.CredTypeAccessToken, "at-1"),
	})

	_, err := c.FastExecuteScript(bg, scriptReq())
	require.NoError(t, err)
	require.Len(t, *auths, 1)
	assert.Equal(t, map[string]string{
		"bk_app_code": "app", "bk_app_secret": "secret", "access_token": "at-1",
	}, (*auths)[0], "access_token 已标识用户，不带 bk_username")
}

func TestWithOperator_OnlyUsername(t *testing.T) {
	srv, auths := authCapture(t, http.StatusOK, okJobBody)
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.FastExecuteScript(bg, scriptReq())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"bk_app_code": "app", "bk_app_secret": "secret", "bk_username": "alice",
	}, (*auths)[0])
}

func TestClient_UserAuthFailureMapsToUnauthenticated(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"bk_username 未认证": {http.StatusBadRequest,
			`{"code":1640001,"code_name":"INVALID_ARGS","result":false,"message":"Parameters error ` +
				`[reason=\"user authentication failed, the user indicated by bk_username is not verified\"]"}`},
		"access_token 失效": {http.StatusBadRequest,
			`{"code":1640001,"code_name":"INVALID_ARGS","result":false,` +
				`"message":"Parameters error [reason=\"access_token is invalid\"]"}`},
		"HTTP 401": {http.StatusUnauthorized, `{"error":{"code":"UNAUTHENTICATED","message":"x"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := authCapture(t, tc.status, tc.body)
			c := newTestClient(t, srv.URL, nil).WithOperator("alice")

			_, err := c.FastExecuteScript(bg, scriptReq())
			require.ErrorIs(t, err, gateway.ErrUnauthenticated)
			_, err = c.GetJobInstanceStatus(bg, 1, 1)
			require.ErrorIs(t, err, gateway.ErrUnauthenticated)
			_, err = c.PushConfigFile(bg, &PushConfigRequest{BizID: 1, Hosts: []Host{{HostID: 1}}})
			require.ErrorIs(t, err, gateway.ErrUnauthenticated)
		})
	}
}

func TestClient_OtherBadRequestIsNotUnauthenticated(t *testing.T) {
	srv, _ := authCapture(t, http.StatusBadRequest,
		`{"error":{"code":"INVALID_ARGUMENT","message":"请求参数[bk_scope_type]不合法"}}`)
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.FastExecuteScript(bg, scriptReq())
	require.ErrorIs(t, err, gateway.ErrInvalidArgument)
	assert.NotErrorIs(t, err, gateway.ErrUnauthenticated)
}
