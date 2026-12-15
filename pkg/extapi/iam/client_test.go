package iam

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestCreateGradeManager(t *testing.T) {
	t.Parallel()

	t.Run("creates grade manager and returns id", func(t *testing.T) {
		t.Parallel()
		var (
			gotMethod string
			gotPath   string
			gotBody   map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{"id":1000}}`))
		}))
		t.Cleanup(ts.Close)

		id, err := newTestClient(t, ts.URL).CreateGradeManager(context.Background(), CreateGradeManagerRequest{
			Name:        "bkenv-space-1",
			Description: "admin",
			Members:     []string{"alice"},
			AuthorizationScopes: []AuthorizationScope{
				{System: "bk_bcs_app", Actions: []Action{{ID: "project_view"}}},
			},
		})
		require.NoError(t, err)
		require.Equal(t, 1000, id)
		require.Equal(t, http.MethodPost, gotMethod)
		require.Equal(t, "/api/v1/open/management/grade_managers/", gotPath)
		require.Equal(t, "bk-env-governance", gotBody["system"])
		require.Equal(t, "bkenv-space-1", gotBody["name"])
		require.Equal(t, []any{"alice"}, gotBody["members"])
		scopes := gotBody["subject_scopes"].([]any)
		require.Equal(t, map[string]any{"type": "*", "id": "*"}, scopes[0])
		authScopes := gotBody["authorization_scopes"].([]any)
		require.Equal(t, "bk_bcs_app", authScopes[0].(map[string]any)["system"])
	})

	t.Run("returns existing id when http is 200 with conflict code", func(t *testing.T) {
		t.Parallel()
		var calls []string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			switch r.Method {
			case http.MethodPost:
				_, _ = w.Write([]byte(`{"code":1902409,"message":"already exists"}`))
			case http.MethodGet:
				_, _ = w.Write([]byte(`{"code":0,"data":{"count":1,"results":[{"id":1000,"name":"bkenv-space-1"}]}}`))
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		t.Cleanup(ts.Close)

		id, err := newTestClient(t, ts.URL).CreateGradeManager(context.Background(), CreateGradeManagerRequest{
			Name:    "bkenv-space-1",
			Members: []string{"alice"},
		})
		require.NoError(t, err)
		require.Equal(t, 1000, id)
		require.Equal(t, []string{
			"POST /api/v1/open/management/grade_managers/",
			"GET /api/v1/open/management/grade_managers/",
		}, calls)
	})

	t.Run("returns existing id when name conflicts", func(t *testing.T) {
		t.Parallel()
		var calls []string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			switch r.Method {
			case http.MethodPost:
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"code":1902409,"message":"already exists"}`))
			case http.MethodGet:
				require.Equal(t, "bk-env-governance", r.URL.Query().Get("system"))
				_, _ = w.Write([]byte(`{"code":0,"data":{"count":1,"results":[{"id":1000,"name":"bkenv-space-1"}]}}`))
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		t.Cleanup(ts.Close)

		id, err := newTestClient(t, ts.URL).CreateGradeManager(context.Background(), CreateGradeManagerRequest{
			Name:    "bkenv-space-1",
			Members: []string{"alice"},
		})
		require.NoError(t, err)
		require.Equal(t, 1000, id)
		require.Equal(t, []string{
			"POST /api/v1/open/management/grade_managers/",
			"GET /api/v1/open/management/grade_managers/",
		}, calls)
	})
}

func TestCreateUserGroups(t *testing.T) {
	t.Parallel()
	var (
		gotPath string
		gotBody map[string]any
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		_, _ = w.Write([]byte(`{"code":0,"data":[3]}`))
	}))
	t.Cleanup(ts.Close)

	groups, err := newTestClient(t, ts.URL).CreateUserGroups(context.Background(), 1000, UserGroupParam{
		Name:        "space(demo)-admin",
		Description: "工作空间(demo)的管理员, 拥有该工作空间下的所有权限",
		Readonly:    true,
	})
	require.NoError(t, err)
	require.Equal(t, "/api/v2/open/management/systems/bk-env-governance/grade_managers/1000/groups/", gotPath)
	require.Len(t, groups, 1)
	require.Equal(t, 3, groups[0].ID)
	require.Equal(t, "space(demo)-admin", groups[0].Name)
	require.Equal(t, "工作空间(demo)的管理员, 拥有该工作空间下的所有权限", groups[0].Description)
	rawGroups, ok := gotBody["groups"].([]any)
	require.True(t, ok)
	require.Len(t, rawGroups, 1)
	first, ok := rawGroups[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "工作空间(demo)的管理员, 拥有该工作空间下的所有权限", first["description"])
}

func TestCreateUserGroups_NameConflictReturnsExisting(t *testing.T) {
	t.Parallel()
	var calls []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":1902409,"message":"already exists"}`))
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"code":0,"data":{"count":1,"results":[{"id":3,"name":"space(space-1)-admin"}]}}`))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(ts.Close)

	groups, err := newTestClient(t, ts.URL).CreateUserGroups(context.Background(), 1000, UserGroupParam{
		Name:     "space(space-1)-admin",
		Readonly: true,
	})
	require.NoError(t, err)
	require.Equal(t, []string{
		"POST /api/v2/open/management/systems/bk-env-governance/grade_managers/1000/groups/",
		"GET /api/v2/open/management/systems/bk-env-governance/grade_managers/1000/groups/",
	}, calls)
	require.Len(t, groups, 1)
	require.Equal(t, 3, groups[0].ID)
	require.Equal(t, "space(space-1)-admin", groups[0].Name)
}

func TestGrantUserGroupPolicies(t *testing.T) {
	t.Parallel()
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var scope map[string]any
		require.NoError(t, json.Unmarshal(body, &scope))
		require.Equal(t, "bk_bcs_app", scope["system"])
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	t.Cleanup(ts.Close)

	err := newTestClient(t, ts.URL).GrantUserGroupPolicies(context.Background(), 3, []AuthorizationScope{
		{System: "bk_bcs_app", Actions: []Action{{ID: "project_view"}}},
		{System: "bk_bcs_app", Actions: []Action{{ID: "cluster_create"}}},
	})
	require.NoError(t, err)
	require.Equal(t, []string{
		"/api/v1/open/management/groups/3/policies/",
		"/api/v1/open/management/groups/3/policies/",
	}, paths)
}

func TestAddAndDeleteUserGroupMembers(t *testing.T) {
	t.Parallel()

	t.Run("adds members with never-expire timestamp", func(t *testing.T) {
		t.Parallel()
		var (
			gotPath string
			gotBody map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"code":0}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).AddUserGroupMembers(context.Background(), 3, []string{"alice", "bob"})
		require.NoError(t, err)
		require.Equal(t, "/api/v2/open/management/systems/bk-env-governance/groups/3/members/", gotPath)
		require.Equal(t, float64(4102444800), gotBody["expired_at"])
		members := gotBody["members"].([]any)
		require.Equal(t, map[string]any{"type": "user", "id": "alice"}, members[0])
		require.Equal(t, map[string]any{"type": "user", "id": "bob"}, members[1])
	})

	t.Run("deletes members", func(t *testing.T) {
		t.Parallel()
		var (
			gotPath  string
			gotQuery string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"code":0}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).DeleteUserGroupMembers(context.Background(), 3, []string{"alice", "bob"})
		require.NoError(t, err)
		require.Equal(t, "/api/v2/open/management/systems/bk-env-governance/groups/3/members/", gotPath)
		values, err := url.ParseQuery(gotQuery)
		require.NoError(t, err)
		require.Equal(t, "user", values.Get("type"))
		require.Equal(t, "alice,bob", values.Get("ids"))
	})

	t.Run("encodes member ids in query", func(t *testing.T) {
		t.Parallel()
		var gotQuery string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"code":0}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).DeleteUserGroupMembers(context.Background(), 3, []string{"alice&foo=1"})
		require.NoError(t, err)
		values, err := url.ParseQuery(gotQuery)
		require.NoError(t, err)
		require.Equal(t, "user", values.Get("type"))
		require.Equal(t, "alice&foo=1", values.Get("ids"))
	})
}

func TestIAMClient_HTTP500WithZeroCodeIsError(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
	}))
	t.Cleanup(ts.Close)

	err := newTestClient(t, ts.URL).GrantUserGroupPolicies(context.Background(), 3, []AuthorizationScope{{
		System: "bk_bcs_app",
	}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTP 500")
}

func TestListUserGroupMembers(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v2/open/management/systems/bk-env-governance/groups/3/members/", r.URL.Path)
		_, _ = w.Write([]byte(`{"code":0,"data":{"count":1,"results":[{"type":"user","id":"alice"}]}}`))
	}))
	t.Cleanup(ts.Close)

	members, err := newTestClient(t, ts.URL).ListUserGroupMembers(context.Background(), 3)
	require.NoError(t, err)
	require.Equal(t, []UserMember{{Type: "user", ID: "alice"}}, members)
}

func TestIAMClient_UsesApplicationAuth(t *testing.T) {
	t.Parallel()
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("X-Bkapi-Authorization")
		_, _ = w.Write([]byte(`{"code":0,"data":{"id":1}}`))
	}))
	t.Cleanup(ts.Close)

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-name", "alice",
		"x-user-credential-type", auth.CredTypeBkTicket,
		"x-user-credential-value", "ticket-value",
	))
	_, err := newTestClient(t, ts.URL).CreateGradeManager(ctx, CreateGradeManagerRequest{
		Name:    "n",
		Members: []string{"alice"},
	})
	require.NoError(t, err)
	var payload map[string]string
	require.NoError(t, json.Unmarshal([]byte(gotAuth), &payload))
	require.Equal(t, "bk-env-governance", payload["bk_app_code"])
	require.Equal(t, "secret", payload["bk_app_secret"])
	require.Empty(t, payload["bk_username"])
	require.Empty(t, payload["bk_ticket"])
}

func newTestClient(t *testing.T, urlTmpl string) Client {
	t.Helper()
	gw, err := gateway.New(gateway.Config{
		URLTmpl:   urlTmpl,
		AppCode:   "bk-env-governance",
		AppSecret: "secret",
	}, APIName, zap.NewNop())
	require.NoError(t, err)
	return NewClient(gw, "bk-env-governance")
}
