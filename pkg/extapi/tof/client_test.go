package tof

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

func TestGetStaffInfo(t *testing.T) {
	t.Parallel()

	t.Run("writes user identity into authorization", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name     string
			userAuth auth.UserAuth
			want     map[string]string
		}{
			{
				name:     "bk_username",
				userAuth: auth.UserAuth{Username: "alice"},
				want: map[string]string{
					"bk_app_code":   "bk-env-governance",
					"bk_app_secret": "secret",
					"bk_username":   "alice",
				},
			},
			{
				name:     "bk_ticket",
				userAuth: auth.UserAuth{Cred: auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")},
				want: map[string]string{
					"bk_app_code":   "bk-env-governance",
					"bk_app_secret": "secret",
					"bk_ticket":     "ticket-value",
				},
			},
			{
				name:     "access_token",
				userAuth: auth.UserAuth{Cred: auth.NewCredential(auth.CredTypeAccessToken, "token-value")},
				want: map[string]string{
					"bk_app_code":   "bk-env-governance",
					"bk_app_secret": "secret",
					"access_token":  "token-value",
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				var gotAuth string
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotAuth = r.Header.Get("X-Bkapi-Authorization")
					_, _ = w.Write([]byte(`{"code":0,"data":{}}`))
				}))
				t.Cleanup(ts.Close)

				_, err := newTestClient(t, ts.URL).GetStaffInfo(ctxWithUserAuth(tt.userAuth), "alice")
				require.NoError(t, err)

				var payload map[string]string
				require.NoError(t, json.Unmarshal([]byte(gotAuth), &payload))
				require.Equal(t, tt.want, payload)
			})
		}
	})

	t.Run("fails without user identity", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("should not call TOF without user identity")
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).GetStaffInfo(context.Background(), "alice")
		require.ErrorIs(t, err, ErrUserIdentityRequired)
	})

	t.Run("parses staff info", func(t *testing.T) {
		t.Parallel()

		var (
			gotPath  string
			gotQuery string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotQuery = r.URL.Query().Get("login_name")
			_, _ = w.Write([]byte(`{
				"code": 0,
				"message": "ok",
				"data": {
					"DepartmentId": "100",
					"DepartmentName": "技术部",
					"GroupId": "200",
					"GroupName": "平台组"
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		info, err := newTestClient(t, ts.URL).GetStaffInfo(
			ctxWithUserAuth(auth.UserAuth{Username: "alice"}),
			"alice",
		)
		require.NoError(t, err)
		require.Equal(t, pathGetStaffInfo, gotPath)
		require.Equal(t, "alice", gotQuery)
		require.Equal(t, "100", info.DeptID)
		require.Equal(t, "技术部", info.DeptName)
		require.Equal(t, "200", info.GroupID)
		require.Equal(t, "平台组", info.GroupName)
	})
}

func TestGetUserOrganization(t *testing.T) {
	t.Parallel()

	t.Run("returns organization when parent BG exists", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case pathGetStaffInfo:
				_, _ = w.Write([]byte(`{"code":0,"data":{"DepartmentId":"100","DepartmentName":"技术部","GroupId":"200","GroupName":"平台组"}}`))
			case pathGetParentDeptInfos:
				_, _ = w.Write([]byte(`{"code":0,"data":[{"TypeId":"6","ID":"1","Name":"IEG"},{"TypeId":"1","ID":"100","Name":"技术部"}]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(ts.Close)

		org, err := newTestClient(t, ts.URL).GetUserOrganization(
			ctxWithUserAuth(auth.UserAuth{Username: "alice"}),
			"alice",
		)
		require.NoError(t, err)
		require.Equal(t, "1", org.BgID)
		require.Equal(t, "IEG", org.BgName)
		require.Equal(t, "100", org.DeptID)
		require.Equal(t, "技术部", org.DeptName)
		require.Equal(t, "200", org.GroupID)
	})

	t.Run("returns nil organization when staff has no department", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"data":{}}`))
		}))
		t.Cleanup(ts.Close)

		org, err := newTestClient(t, ts.URL).GetUserOrganization(
			ctxWithUserAuth(auth.UserAuth{Username: "alice"}),
			"alice",
		)
		require.NoError(t, err)
		require.Nil(t, org)
	})

	t.Run("fails when TOF API returns error", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code": 1, "message": "tof down"}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).GetUserOrganization(
			ctxWithUserAuth(auth.UserAuth{Username: "alice"}),
			"alice",
		)
		require.Error(t, err)
		require.Contains(t, err.Error(), "tof down")
	})

	t.Run("unconfigured client is nil", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, NewClient(Config{}, nil))
	})
}

func newTestClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	return NewClient(Config{
		Endpoint:  endpoint,
		AppCode:   "bk-env-governance",
		AppSecret: "secret",
	}, zap.NewNop())
}

func ctxWithUserAuth(userAuth auth.UserAuth) context.Context {
	md := metadata.MD{}
	if username := strings.TrimSpace(userAuth.Username); username != "" {
		md.Set("x-user-name", username)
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
