package bcs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestWebConsoleClient_CreateSession_SuccessAndRedactsLogs(t *testing.T) {
	t.Parallel()

	var capturedPath string
	var capturedAuth map[string]string
	var capturedBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		capturedPath = r.URL.Path
		require.NoError(t, json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &capturedAuth))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&capturedBody))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"message": "创建session成功",
			"request_id": "41a2a94799c100cca66329182210441a",
			"data": {
				"session_id": "5cf0c428ab4a43ecbc61f07595e4694e",
				"web_console_url": "https://bcs.example.com/backend/web_console/?session_id=5cf0c428ab4a43ecbc61f07595e4694e&container_name=main"
			}
		}`))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	gw, err := gateway.New(gateway.Config{
		URLTmpl:   server.URL + "/prod",
		Stage:     "prod",
		AppCode:   "bkenv-app",
		AppSecret: "super-secret-key",
	}, APIName, zap.New(core))
	require.NoError(t, err)

	cli := NewWebConsoleClient(gw, "bkenv-app", "super-secret-key", []string{"bcs.example.com"})

	// 即使 ctx 里带了用户态，出网也应仅携带应用态凭证，不透传用户凭证。
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-name", "sheenwang",
		"x-user-credential-type", "access_token",
		"x-user-credential-value", "user-token",
	))
	sess, err := cli.CreateSession(ctx, &CreateWebConsoleSessionRequest{
		ProjectID:       "bkenv-proj",
		ClusterID:       "BCS-K8S-42222",
		Namespace:       "bkenv-sbx-space-1",
		PodName:         "sbx-game-1234-0",
		ContainerName:   "main",
		Operator:        "sheenwang",
		SessionTimeout:  5,
		ConnIdleTimeout: 30,
	})
	require.NoError(t, err)
	assert.Equal(t, "/prod/system/webconsole/api/portal/projects/bkenv-proj/clusters/BCS-K8S-42222/web_console/sessions/", capturedPath)
	assert.Equal(t, map[string]string{
		"bk_app_code":   "bkenv-app",
		"bk_app_secret": "super-secret-key",
	}, capturedAuth)
	assert.Equal(t, "bkenv-app", capturedBody["app_code"])
	assert.Equal(t, "super-secret-key", capturedBody["app_secret"])
	assert.Equal(t, "bkenv-sbx-space-1", capturedBody["namespace"])
	assert.Equal(t, "sbx-game-1234-0", capturedBody["pod_name"])
	assert.Equal(t, "main", capturedBody["container_name"])
	assert.Equal(t, "sheenwang", capturedBody["operator"])
	assert.EqualValues(t, 5, capturedBody["session_timeout"])
	assert.EqualValues(t, 30, capturedBody["conn_idle_timeout"])
	assert.NotContains(t, capturedBody, "command")
	assert.NotContains(t, capturedBody, "viewers")

	assert.Equal(t, "5cf0c428ab4a43ecbc61f07595e4694e", sess.SessionID)
	assert.Equal(t, "https://bcs.example.com/backend/web_console/?session_id=5cf0c428ab4a43ecbc61f07595e4694e&container_name=main", sess.WebConsoleURL)
	assert.Equal(t, "41a2a94799c100cca66329182210441a", sess.RequestID)

	// 验证请求体与响应体在日志中全部脱敏，禁止泄露 app_secret、session_id 与 web_console_url。
	reqLogs := logs.FilterMessage("http request").All()
	require.Len(t, reqLogs, 1)
	assert.Equal(t, "[REDACTED]", reqLogs[0].ContextMap()["request_body"])

	respLogs := logs.FilterMessage("http response").All()
	require.Len(t, respLogs, 1)
	assert.Equal(t, "[REDACTED]", respLogs[0].ContextMap()["response_body"])
}

func TestWebConsoleClient_CreateSession_RejectsDisallowedHostAndErrors(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body       string
		statusCode int
		allowHosts []string
		errContain string
		notContain string
	}{
		"域名不在白名单": {
			body:       `{"code":0,"data":{"session_id":"sid-leak","web_console_url":"https://evil.example.com/?session_id=sid-leak"}}`,
			statusCode: http.StatusOK,
			allowHosts: []string{"bcs.example.com"},
			errContain: "allowed_url_hosts",
			notContain: "sid-leak",
		},
		"非法链接协议": {
			body:       `{"code":0,"data":{"session_id":"sid-leak","web_console_url":"javascript:alert(1)"}}`,
			statusCode: http.StatusOK,
			errContain: "invalid web_console_url",
		},
		"响应缺少链接": {
			body:       `{"code":0,"data":{"session_id":"sid-only"}}`,
			statusCode: http.StatusOK,
			errContain: "empty web_console_url",
		},
		"上游业务码失败": {
			body:       `{"code":500,"message":"credential denied"}`,
			statusCode: http.StatusOK,
			errContain: "credential denied",
		},
		"上游 HTTP 403": {
			body:       `{"message":"forbidden"}`,
			statusCode: http.StatusForbidden,
			errContain: "403",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			gw, err := gateway.New(gateway.Config{
				URLTmpl:   server.URL,
				AppCode:   "app",
				AppSecret: "sec",
			}, APIName, zap.NewNop())
			require.NoError(t, err)

			cli := NewWebConsoleClient(gw, "app", "sec", tc.allowHosts)
			_, err = cli.CreateSession(context.Background(), &CreateWebConsoleSessionRequest{
				ProjectID:     "p1",
				ClusterID:     "c1",
				Namespace:     "bkenv-sbx-s1",
				PodName:       "sbx-1",
				ContainerName: "main",
				Operator:      "alice",
			})
			require.ErrorContains(t, err, tc.errContain)
			if tc.notContain != "" {
				assert.NotContains(t, err.Error(), tc.notContain)
			}
		})
	}
}

func TestWebConsoleClient_CreateSession_ValidatesRequiredParams(t *testing.T) {
	t.Parallel()

	gw, err := gateway.New(gateway.Config{URLTmpl: "http://127.0.0.1:1", AppCode: "app", AppSecret: "sec"}, APIName, zap.NewNop())
	require.NoError(t, err)
	cli := NewWebConsoleClient(gw, "app", "sec", nil)

	_, err = cli.CreateSession(context.Background(), nil)
	require.ErrorContains(t, err, "request is required")

	base := func() *CreateWebConsoleSessionRequest {
		return &CreateWebConsoleSessionRequest{
			ProjectID: "p", ClusterID: "c", Namespace: "ns", PodName: "pod", ContainerName: "main", Operator: "u",
		}
	}
	for field, mutate := range map[string]func(*CreateWebConsoleSessionRequest){
		"project_id":     func(r *CreateWebConsoleSessionRequest) { r.ProjectID = "" },
		"cluster_id":     func(r *CreateWebConsoleSessionRequest) { r.ClusterID = "" },
		"namespace":      func(r *CreateWebConsoleSessionRequest) { r.Namespace = "" },
		"pod_name":       func(r *CreateWebConsoleSessionRequest) { r.PodName = "" },
		"container_name": func(r *CreateWebConsoleSessionRequest) { r.ContainerName = "" },
		"operator":       func(r *CreateWebConsoleSessionRequest) { r.Operator = "" },
	} {
		req := base()
		mutate(req)
		_, err := cli.CreateSession(context.Background(), req)
		require.ErrorContains(t, err, field)
	}
}
