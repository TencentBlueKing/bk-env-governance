package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
)

func TestClient_RequestWritesBkapiAuthorization(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		userAuth auth.UserAuth
		want     map[string]string
	}{
		{
			name:     "纯应用态",
			userAuth: auth.UserAuth{},
			want: map[string]string{
				"bk_app_code":   "bk-env-governance",
				"bk_app_secret": "secret",
			},
		},
		{
			name:     "应用态带操作人",
			userAuth: auth.UserAuth{Username: "alice"},
			want: map[string]string{
				"bk_app_code":   "bk-env-governance",
				"bk_app_secret": "secret",
				"bk_username":   "alice",
			},
		},
		{
			name: "用户态",
			userAuth: auth.UserAuth{
				Username: "alice",
				Cred:     auth.NewCredential(auth.CredTypeBkTicket, "ticket-value"),
			},
			want: map[string]string{
				"bk_app_code":   "bk-env-governance",
				"bk_app_secret": "secret",
				"bk_username":   "alice",
				"bk_ticket":     "ticket-value",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotAuth string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("X-Bkapi-Authorization")
				require.Equal(t, "/ping", r.URL.Path)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			t.Cleanup(ts.Close)

			client, err := New(Config{
				URLTmpl:   ts.URL,
				AppCode:   "bk-env-governance",
				AppSecret: "secret",
			}, "test", zap.NewNop())
			require.NoError(t, err)

			req, err := client.Request(ctxWithUserAuth(tt.userAuth))
			require.NoError(t, err)
			resp, err := req.Get("/ping")
			require.NoError(t, err)
			require.True(t, resp.IsSuccess())

			var payload map[string]string
			require.NoError(t, json.Unmarshal([]byte(gotAuth), &payload))
			require.Equal(t, tt.want, payload)
		})
	}
}

func TestNew_Timeout(t *testing.T) {
	t.Parallel()

	t.Run("不传时用默认值", func(t *testing.T) {
		t.Parallel()
		c, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, defaultTimeout, c.resty.GetClient().Timeout)
	})

	t.Run("WithTimeout 覆盖默认值", func(t *testing.T) {
		t.Parallel()
		c, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop(), WithTimeout(5*time.Second))
		require.NoError(t, err)
		require.Equal(t, 5*time.Second, c.resty.GetClient().Timeout)
	})
}

// NewFromConfig 直接消费共享网关配置，url_tmpl 缺失时在装配期失败而非请求期。
func TestNewFromConfig(t *testing.T) {
	t.Parallel()

	t.Run("url_tmpl 为空时拒绝装配", func(t *testing.T) {
		t.Parallel()
		_, err := NewFromConfig(config.BkAPIGWConfig{AppCode: "app"}, "test", zap.NewNop())
		require.ErrorIs(t, err, ErrAPIURLRequired)
	})

	t.Run("映射凭证与地址并套用默认 stage", func(t *testing.T) {
		t.Parallel()
		c, err := NewFromConfig(config.BkAPIGWConfig{
			URLTmpl:   "http://{{ apiName }}.example.com/{{ stage }}",
			AppCode:   "app",
			AppSecret: "sec",
		}, "bcs-api-gateway", zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, "http://bcs-api-gateway.example.com/prod", c.BaseURL())
		require.Equal(t, "app", c.cfg.AppCode)
		require.Equal(t, "sec", c.cfg.AppSecret)
		require.Equal(t, defaultTimeout, c.resty.GetClient().Timeout)
	})

	t.Run("WithTimeout 覆盖默认超时", func(t *testing.T) {
		t.Parallel()
		c, err := NewFromConfig(config.BkAPIGWConfig{
			URLTmpl: "http://127.0.0.1:1",
			Stage:   "stag",
		}, "test", zap.NewNop(), WithTimeout(60*time.Second))
		require.NoError(t, err)
		require.Equal(t, 60*time.Second, c.resty.GetClient().Timeout)
		require.Equal(t, "stag", c.cfg.Stage)
	})
}

func TestNew_RejectsEmptyURLTmpl(t *testing.T) {
	t.Parallel()

	_, err := New(Config{AppCode: "app", AppSecret: "sec"}, "test", zap.NewNop())
	require.ErrorIs(t, err, ErrAPIURLRequired)
}

func TestClient_RequestRejectsInvalidURLTmpl(t *testing.T) {
	t.Parallel()

	_, err := New(Config{URLTmpl: "http://{{ apiName", AppCode: "app", AppSecret: "sec"}, "test", zap.NewNop())
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrAPIURLRequired)
}

// WithAuth 之后 Request 使用固定身份，不再读 ctx。
func TestClient_RequestUsesWithAuth(t *testing.T) {
	t.Parallel()

	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("X-Bkapi-Authorization")
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	t.Cleanup(ts.Close)

	client, err := New(Config{URLTmpl: ts.URL, AppCode: "app", AppSecret: "sec"}, "test", zap.NewNop())
	require.NoError(t, err)
	client = client.WithAuth(auth.UserAuth{
		Username: "bot",
		Cred:     auth.NewCredential(auth.CredTypeAccessToken, "token-value"),
	})

	req, err := client.Request(ctxWithUserAuth(auth.UserAuth{Username: "alice"}))
	require.NoError(t, err)
	_, err = req.Get("/ping")
	require.NoError(t, err)

	var payload map[string]string
	require.NoError(t, json.Unmarshal([]byte(gotAuth), &payload))
	require.Equal(t, map[string]string{
		"bk_app_code":   "app",
		"bk_app_secret": "sec",
		"access_token":  "token-value",
	}, payload, "access_token 已标识用户，不再携带 bk_username")
}

// WithAuth 必须返回副本：否则同一个客户端被多个上游包装时（如 iam.NewClient 固定
// 应用态），会把身份改到别人身上。底层 resty 仍共享，避免重复建连接池。
func TestClient_WithAuthReturnsCopy(t *testing.T) {
	t.Parallel()

	client, err := New(Config{URLTmpl: "http://127.0.0.1:1", AppCode: "app"}, "test", zap.NewNop())
	require.NoError(t, err)

	fixed := client.WithAuth(auth.UserAuth{Username: "bot"})
	require.NotSame(t, client, fixed)
	require.Equal(t, "bot", fixed.UserAuth(context.Background()).Username)
	require.Empty(t, client.UserAuth(context.Background()).Username)
	require.Equal(t, "alice", client.UserAuth(ctxWithUserAuth(auth.UserAuth{Username: "alice"})).Username)
	require.Same(t, client.resty, fixed.resty)
}

// 上游对身份的要求由调用方按接口声明：不传即纯应用态，可访问免认证接口。
func TestClient_RequestAuthRequirements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		userAuth     auth.UserAuth
		authRequires []AuthRequirement
		wantErr      error
	}{
		{
			name: "无要求时空身份放行",
		},
		{
			name:         "要求操作人：空身份被拒",
			authRequires: []AuthRequirement{RequireUsername},
			wantErr:      ErrUsernameRequired,
		},
		{
			name:         "要求操作人：带操作人放行",
			userAuth:     auth.UserAuth{Username: "alice"},
			authRequires: []AuthRequirement{RequireUsername},
		},
		{
			name:         "要求凭证：只有操作人被拒",
			userAuth:     auth.UserAuth{Username: "alice"},
			authRequires: []AuthRequirement{RequireCredential},
			wantErr:      ErrCredentialRequired,
		},
		{
			name:         "要求凭证：无操作人也放行",
			userAuth:     auth.UserAuth{Cred: auth.NewCredential(auth.CredTypeBkToken, "token-value")},
			authRequires: []AuthRequirement{RequireCredential},
		},
		{
			name: "同时要求操作人与凭证",
			userAuth: auth.UserAuth{
				Username: "alice",
				Cred:     auth.NewCredential(auth.CredTypeBkTicket, "ticket-value"),
			},
			authRequires: []AuthRequirement{RequireUsername, RequireCredential},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop())
			require.NoError(t, err)

			_, err = client.Request(ctxWithUserAuth(tt.userAuth), tt.authRequires...)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

// 校验对象必须是当次生效身份：异步任务等无 metadata 场景靠 WithAuth 指定凭证。
func TestClient_RequestAuthRequirementsUseWithAuth(t *testing.T) {
	t.Parallel()

	t.Run("WithAuth 提供凭证时无需 ctx 身份", func(t *testing.T) {
		t.Parallel()

		client, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop())
		require.NoError(t, err)
		client = client.WithAuth(auth.UserAuth{
			Cred: auth.NewCredential(auth.CredTypeAccessToken, "token-value"),
		})

		_, err = client.Request(context.Background(), RequireCredential)
		require.NoError(t, err)
	})

	t.Run("WithAuth 无凭证时 ctx 凭证不生效", func(t *testing.T) {
		t.Parallel()

		client, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop())
		require.NoError(t, err)
		client = client.WithAuth(auth.UserAuth{Username: "bot"})

		ctx := ctxWithUserAuth(auth.UserAuth{
			Username: "alice",
			Cred:     auth.NewCredential(auth.CredTypeBkTicket, "ticket-value"),
		})
		_, err = client.Request(ctx, RequireCredential)
		require.ErrorIs(t, err, ErrCredentialRequired)
	})
}

// UserAuth 供需要回写身份的接口取当次身份（如 BCS 的 X-Bcs-Username）。
func TestClient_UserAuth(t *testing.T) {
	t.Parallel()

	client, err := New(Config{URLTmpl: "http://127.0.0.1:1"}, "test", zap.NewNop())
	require.NoError(t, err)

	require.Equal(t, "alice", client.UserAuth(ctxWithUserAuth(auth.UserAuth{Username: "alice"})).Username)
	require.Equal(t, "bot", client.WithAuth(auth.UserAuth{Username: "bot"}).UserAuth(context.Background()).Username)
}

func TestParseResponse(t *testing.T) {
	t.Parallel()

	t.Run("returns envelope including code when http is 2xx", func(t *testing.T) {
		t.Parallel()
		result, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{"projectCode":"alpha"}}`))
		})
		require.NoError(t, err)
		require.Equal(t, float64(0), result["code"])
		require.Equal(t, "ok", result["message"])
		data, ok := result["data"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "alpha", data["projectCode"])
	})

	t.Run("2xx with business code is APIError", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":40404,"message":"项目不存在","data":null}`))
		})
		var apiErr *APIError
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, 40404, apiErr.Code)
		require.Equal(t, "项目不存在", apiErr.Message)
	})

	t.Run("string numeric code is still APIError", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":"40404","message":"项目不存在"}`))
		})
		var apiErr *APIError
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, 40404, apiErr.Code)
	})

	t.Run("non-numeric code is an error but not APIError", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":"INVALID_ARGUMENT","message":"bad request"}`))
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "INVALID_ARGUMENT")
		var apiErr *APIError
		require.False(t, errors.As(err, &apiErr))
	})

	t.Run("absent code is treated as zero", func(t *testing.T) {
		t.Parallel()
		result, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"message":"ok"}`))
		})
		require.NoError(t, err)
		require.Equal(t, "ok", result["message"])
	})

	t.Run("400 without business code is ErrInvalidArgument", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"status":2119002,"message":"项目名或英文名重复"}`))
		})
		require.ErrorIs(t, err, ErrInvalidArgument)
		require.NotErrorIs(t, err, ErrUnauthenticated)
		require.NotErrorIs(t, err, ErrPermissionDenied)
		var httpErr *HTTPError
		require.ErrorAs(t, err, &httpErr)
		require.Equal(t, http.StatusBadRequest, httpErr.StatusCode)
	})

	t.Run("401 without business code is ErrUnauthenticated", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		})
		require.ErrorIs(t, err, ErrUnauthenticated)
		require.NotErrorIs(t, err, ErrPermissionDenied)
		var httpErr *HTTPError
		require.ErrorAs(t, err, &httpErr)
		require.Equal(t, http.StatusUnauthorized, httpErr.StatusCode)
	})

	t.Run("403 without business code is ErrPermissionDenied", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		})
		require.ErrorIs(t, err, ErrPermissionDenied)
		require.NotErrorIs(t, err, ErrUnauthenticated)
		var httpErr *HTTPError
		require.ErrorAs(t, err, &httpErr)
		require.Equal(t, http.StatusForbidden, httpErr.StatusCode)
	})

	t.Run("non-2xx is HTTPError even if body has business code", func(t *testing.T) {
		t.Parallel()
		for _, statusCode := range []int{
			http.StatusBadRequest,
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusConflict,
		} {
			_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"code":1902409,"message":"already exists"}`))
			})
			var httpErr *HTTPError
			require.ErrorAs(t, err, &httpErr)
			require.Equal(t, statusCode, httpErr.StatusCode)
			var apiErr *APIError
			require.False(t, errors.As(err, &apiErr))
		}
	})

	t.Run("non-2xx with code 0 is HTTPError", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
		})
		var httpErr *HTTPError
		require.ErrorAs(t, err, &httpErr)
		require.Equal(t, http.StatusInternalServerError, httpErr.StatusCode)
		var apiErr *APIError
		require.False(t, errors.As(err, &apiErr))
	})

	t.Run("includes http error body", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream boom"))
		})
		var httpErr *HTTPError
		require.ErrorAs(t, err, &httpErr)
		require.Equal(t, http.StatusInternalServerError, httpErr.StatusCode)
		require.Contains(t, httpErr.Body, "upstream boom")
	})

	t.Run("wraps transport error", func(t *testing.T) {
		t.Parallel()
		resp, err := resty.New().SetTimeout(50 * time.Millisecond).R().Get("http://127.0.0.1:1")
		_, parseErr := ParseResponse(resp, err)
		require.Error(t, parseErr)
		require.ErrorIs(t, parseErr, err)
		var httpErr *HTTPError
		require.False(t, errors.As(parseErr, &httpErr))
	})

	t.Run("returns decode error on invalid json", func(t *testing.T) {
		t.Parallel()
		_, err := parseFromServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "decode response")
	})
}

func parseFromServer(t *testing.T, handler http.HandlerFunc) (map[string]any, error) {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	resp, err := resty.New().R().Get(ts.URL)
	return ParseResponse(resp, err)
}

func TestRenderBaseURL(t *testing.T) {
	t.Parallel()

	t.Run("renders apiName and stage", func(t *testing.T) {
		t.Parallel()
		got, err := renderBaseURL("http://{{ apiName }}.xxx.com/{{ stage }}", "bcs-api-gateway", "prod")
		require.NoError(t, err)
		require.Equal(t, "http://bcs-api-gateway.xxx.com/prod", got)
	})

	t.Run("keeps literal url without placeholders", func(t *testing.T) {
		t.Parallel()
		got, err := renderBaseURL("http://127.0.0.1:1", "ignored", "prod")
		require.NoError(t, err)
		require.Equal(t, "http://127.0.0.1:1", got)
	})

	t.Run("invalid template", func(t *testing.T) {
		t.Parallel()
		_, err := renderBaseURL("http://{{ apiName", "bcs-api-gateway", "prod")
		require.Error(t, err)
	})
}

func ctxWithUserAuth(userAuth auth.UserAuth) context.Context {
	md := metadata.MD{}
	if userAuth.Username != "" {
		md.Set("x-user-name", userAuth.Username)
	}
	if !userAuth.Cred.IsEmpty() {
		md.Set("x-user-credential-type", userAuth.Cred.Type)
		md.Set("x-user-credential-value", userAuth.Cred.Value)
	}
	if len(md) == 0 {
		return context.Background()
	}
	return metadata.NewIncomingContext(context.Background(), md)
}
