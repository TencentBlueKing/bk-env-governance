package bcs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestListAuthorizedProjects(t *testing.T) {
	t.Parallel()

	t.Run("returns authorized projects and sends identity headers", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod     string
			gotPath       string
			gotKind       string
			gotUsername   string
			gotAuthHeader string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotKind = r.URL.Query().Get("kind")
			gotUsername = r.Header.Get("X-Bcs-Username")
			gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
			_, _ = w.Write([]byte(`{
				"code": 0,
				"message": "ok",
				"data": {
					"total": 1,
					"results": [{
						"projectID": "proj-1",
						"projectCode": "bkenv-demo",
						"name": "演示项目",
						"kind": "k8s",
						"description": "demo project",
						"businessID": "1001",
						"isOffline": true
					}]
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		projects, err := newTestClient(t, ts.URL).ListAuthorizedProjects(aliceCtx(
			auth.NewCredential(auth.CredTypeBkTicket, "ticket-value"),
		))
		require.NoError(t, err)
		require.Equal(t, http.MethodGet, gotMethod)
		require.Equal(t, "/bcsproject/v1/authorized_projects", gotPath)
		require.Equal(t, "k8s", gotKind)
		require.Equal(t, "alice", gotUsername)

		var payload map[string]string
		require.NoError(t, json.Unmarshal([]byte(gotAuthHeader), &payload))
		require.Equal(t, map[string]string{
			"bk_app_code":   "bk-env-governance",
			"bk_app_secret": "secret",
			"bk_username":   "alice",
			"bk_ticket":     "ticket-value",
		}, payload)

		require.Len(t, projects, 1)
		require.Equal(t, "proj-1", projects[0].ID)
		require.Equal(t, "bkenv-demo", projects[0].Code)
		require.Equal(t, "演示项目", projects[0].Name)
		require.Equal(t, "k8s", projects[0].Kind)
		require.Equal(t, "demo project", projects[0].Description)
		require.Equal(t, "1001", projects[0].BkBizID)
		require.True(t, projects[0].IsOffline)
	})

	// 无用户凭证时退回应用态，仍以 bk_username 声明操作人，行为与网关免用户认证一致。
	t.Run("falls back to app credentials without user credential", func(t *testing.T) {
		t.Parallel()

		var gotAuthHeader string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
			_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{"results":[]}}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListAuthorizedProjects(aliceCtx(auth.Credential{}))
		require.NoError(t, err)

		var payload map[string]string
		require.NoError(t, json.Unmarshal([]byte(gotAuthHeader), &payload))
		require.Equal(t, map[string]string{
			"bk_app_code":   "bk-env-governance",
			"bk_app_secret": "secret",
			"bk_username":   "alice",
		}, payload)
	})

	// BCS 按 X-Bcs-Username 过滤可见范围，缺操作人会退化成越权枚举，必须拒绝。
	t.Run("rejects empty username", func(t *testing.T) {
		t.Parallel()

		_, err := newTestClient(t, "http://example.invalid").ListAuthorizedProjects(context.Background())
		require.ErrorIs(t, err, gateway.ErrUsernameRequired)
	})

	t.Run("returns error when BCS code is not zero", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code": 1, "message": "permission denied", "data": {}}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListAuthorizedProjects(aliceCtx(auth.Credential{}))
		require.Error(t, err)
		require.Contains(t, err.Error(), "permission denied")
	})

	t.Run("maps 401/403 to gateway identity sentinels", func(t *testing.T) {
		t.Parallel()

		tests := map[int]error{
			http.StatusUnauthorized: gateway.ErrUnauthenticated,
			http.StatusForbidden:    gateway.ErrPermissionDenied,
		}
		for statusCode, wantErr := range tests {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"message":"no access to bk_biz_id 1001"}`))
			}))
			t.Cleanup(ts.Close)

			_, err := newTestClient(t, ts.URL).ListAuthorizedProjects(aliceCtx(auth.Credential{}))
			require.ErrorIs(t, err, wantErr)
		}
	})

	t.Run("includes http error body", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream boom"))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListAuthorizedProjects(aliceCtx(auth.Credential{}))
		require.Error(t, err)
		require.Contains(t, err.Error(), "HTTP 500")
		require.Contains(t, err.Error(), "upstream boom")
	})
}

func TestGetProject(t *testing.T) {
	t.Parallel()

	t.Run("parses project from BCS by project code", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod   string
			gotPath     string
			gotUsername string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotUsername = r.Header.Get("X-Bcs-Username")
			_, _ = w.Write([]byte(`{
				"code": 0,
				"message": "ok",
				"data": {
					"projectID": "01234560123456e3acc1024d6bcs44b5",
					"projectCode": "bkenv-demo",
					"name": "演示项目",
					"kind": "k8s",
					"description": "demo project",
					"businessID": "1001",
					"isOffline": false
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		project, err := newTestClient(t, ts.URL).GetProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			"bkenv-demo",
		)
		require.NoError(t, err)
		require.Equal(t, http.MethodGet, gotMethod)
		require.Equal(t, "/bcsproject/v1/projects/bkenv-demo", gotPath)
		require.Equal(t, "alice", gotUsername)
		require.Equal(t, "01234560123456e3acc1024d6bcs44b5", project.ID)
		require.Equal(t, "bkenv-demo", project.Code)
		require.Equal(t, "演示项目", project.Name)
		require.Equal(t, "k8s", project.Kind)
		require.Equal(t, "1001", project.BkBizID)
		require.False(t, project.IsOffline)
	})

	t.Run("maps BCS code 40404 to ErrProjectNotFound", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":40404,"message":"项目不存在","data":null}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).GetProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			"missing",
		)
		require.ErrorIs(t, err, ErrProjectNotFound)
	})

	t.Run("maps BCS code 40403 to ErrProjectViewDenied", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":40403,"message":"permission denied, need project_view permition","data":null}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).GetProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			"bkenv-demo",
		)
		require.ErrorIs(t, err, ErrProjectViewDenied)
		require.NotErrorIs(t, err, ErrProjectNotFound)
	})
}

func TestCreateProject_DefaultUnimplemented(t *testing.T) {
	t.Parallel()

	err := newTestClient(t, "http://example.invalid").CreateProject(
		aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
		&CreateProjectRequest{ProjectCode: "bkenv-demo", ProjectName: "演示项目", BkBizID: "1001"},
	)
	require.ErrorIs(t, err, ErrCreateUnimplemented)
}

func TestUpdateProject(t *testing.T) {
	t.Parallel()

	t.Run("puts project to bind business and enable container", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod   string
			gotPath     string
			gotUsername string
			gotBody     map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotUsername = r.Header.Get("X-Bcs-Username")
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"code": 0, "message": "ok"}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).UpdateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&UpdateProjectRequest{
				ProjectID: "01234560123456e3acc1024d6bcs44b5",
				BkBizID:   "1001",
			},
		)
		require.NoError(t, err)
		require.Equal(t, http.MethodPut, gotMethod)
		require.Equal(t, "/bcsproject/v1/projects/01234560123456e3acc1024d6bcs44b5", gotPath)
		require.Equal(t, "alice", gotUsername)
		require.Equal(t, "01234560123456e3acc1024d6bcs44b5", gotBody["projectID"])
		require.Equal(t, "1001", gotBody["businessID"])
		require.Equal(t, "k8s", gotBody["kind"])
		require.Equal(t, true, gotBody["useBKRes"])
	})

	t.Run("rejects empty username", func(t *testing.T) {
		t.Parallel()

		err := newTestClient(t, "http://example.invalid").UpdateProject(
			context.Background(),
			&UpdateProjectRequest{ProjectID: "proj-1", BkBizID: "1001"},
		)
		require.ErrorIs(t, err, gateway.ErrUsernameRequired)
	})

	t.Run("returns error when BCS code is not zero", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code": 1, "message": "update denied", "data": {}}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).UpdateProject(
			aliceCtx(auth.Credential{}),
			&UpdateProjectRequest{ProjectID: "proj-1", BkBizID: "1001"},
		)
		require.Error(t, err)
		require.Contains(t, err.Error(), "update denied")
	})

	t.Run("maps 401/403 to gateway identity sentinels", func(t *testing.T) {
		t.Parallel()

		tests := map[int]error{
			http.StatusUnauthorized: gateway.ErrUnauthenticated,
			http.StatusForbidden:    gateway.ErrPermissionDenied,
		}
		for statusCode, wantErr := range tests {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"message":"no access"}`))
			}))
			t.Cleanup(ts.Close)

			err := newTestClient(t, ts.URL).UpdateProject(
				aliceCtx(auth.Credential{}),
				&UpdateProjectRequest{ProjectID: "proj-1", BkBizID: "1001"},
			)
			require.ErrorIs(t, err, wantErr)
		}
	})
}

func TestListSharedClusters(t *testing.T) {
	t.Parallel()

	t.Run("returns shared clusters with app credentials", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod     string
			gotPath       string
			gotAuthHeader string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
			_, _ = w.Write([]byte(`{
				"code": 0,
				"message": "success",
				"result": true,
				"data": [{
					"clusterID": "BCS-K8S-40713",
					"clusterName": "03-上海-自研云-TKE-共享集群-1",
					"federationClusterID": "",
					"provider": "tencentCloud",
					"region": "ap-shanghai",
					"vpcID": "vpc-2tjdp7ca",
					"projectID": "e65140e2ef704ec098650d9235262d76"
				}]
			}`))
		}))
		t.Cleanup(ts.Close)

		clusters, err := newTestClient(t, ts.URL).ListSharedClusters(context.Background())
		require.NoError(t, err)
		require.Equal(t, http.MethodGet, gotMethod)
		require.Equal(t, "/clustermanager/v1/sharedclusters", gotPath)

		var payload map[string]string
		require.NoError(t, json.Unmarshal([]byte(gotAuthHeader), &payload))
		require.Equal(t, map[string]string{
			"bk_app_code":   "bk-env-governance",
			"bk_app_secret": "secret",
		}, payload)

		require.Len(t, clusters, 1)
		require.Equal(t, "BCS-K8S-40713", clusters[0].ID)
		require.Equal(t, "03-上海-自研云-TKE-共享集群-1", clusters[0].Name)
		require.Equal(t, "ap-shanghai", clusters[0].Region)
		require.Equal(t, "tencentCloud", clusters[0].Provider)
	})

	t.Run("returns empty list when data is empty", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":[]}`))
		}))
		t.Cleanup(ts.Close)

		clusters, err := newTestClient(t, ts.URL).ListSharedClusters(context.Background())
		require.NoError(t, err)
		require.Empty(t, clusters)
	})

	t.Run("returns error when data is not a list", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{}}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListSharedClusters(context.Background())
		require.Error(t, err)
		require.Contains(t, err.Error(), "data is not a list")
	})

	t.Run("returns error when a data item is not an object", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":["bad"]}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListSharedClusters(context.Background())
		require.Error(t, err)
		require.Contains(t, err.Error(), "data[0] is not an object")
	})

	t.Run("returns error when BCS code is not zero", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":1,"message":"permission denied","data":[]}`))
		}))
		t.Cleanup(ts.Close)

		_, err := newTestClient(t, ts.URL).ListSharedClusters(context.Background())
		require.Error(t, err)
		require.Contains(t, err.Error(), "permission denied")
	})
}

func TestNewRequest_AuthRequirements(t *testing.T) {
	t.Parallel()

	c := newTestClient(t, "http://example.invalid").(*client)

	t.Run("no requirement allows empty identity", func(t *testing.T) {
		t.Parallel()
		_, err := c.newRequest(context.Background())
		require.NoError(t, err)
	})

	t.Run("RequireUsername rejects empty identity", func(t *testing.T) {
		t.Parallel()
		_, err := c.newRequest(context.Background(), gateway.RequireUsername)
		require.ErrorIs(t, err, gateway.ErrUsernameRequired)
	})
}

func newTestClient(t *testing.T, urlTmpl string) Client {
	t.Helper()
	gw, err := gateway.New(gateway.Config{
		URLTmpl:   urlTmpl,
		AppCode:   "bk-env-governance",
		AppSecret: "secret",
	}, APIName, zap.NewNop())
	require.NoError(t, err)
	return NewClient(gw)
}

func aliceCtx(cred auth.Credential) context.Context {
	md := metadata.Pairs("x-user-name", "alice")
	if !cred.IsEmpty() {
		md.Set("x-user-credential-type", cred.Type)
		md.Set("x-user-credential-value", cred.Value)
	}
	return metadata.NewIncomingContext(context.Background(), md)
}
