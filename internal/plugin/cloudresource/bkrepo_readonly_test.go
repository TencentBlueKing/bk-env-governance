package cloudresource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/pkg/credential"
)

type auditCredentials struct {
	space, id string
	opts      credential.ResolveOptions
}

func (a *auditCredentials) ResolveGeneric(_ context.Context, space, id string, opts credential.ResolveOptions) (*credential.GenericCredential, error) {
	a.space, a.id, a.opts = space, id, opts
	return &credential.GenericCredential{Username: "user", Password: "private-token"}, nil
}

func TestBkRepoReadOnlyChecksAccessBeforeResolvingCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "user", user)
		require.Equal(t, "private-token", pass)
		switch r.URL.Path {
		case "/repository/api/node/page/game/dev/packages/5":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"records":    []map[string]any{{"name": "main", "folder": true}},
				"pageNumber": 1, "pageSize": 20, "totalRecords": 1,
			}})
		case "/generic/game/dev/packages/5/main/v1/manifest.json":
			writeJSON(w, map[string]any{"bk_biz_id": 5, "branch": "main", "version": "v1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client, err := bkrepo.NewReadOnlyClient(srv.URL, time.Second, nil)
	require.NoError(t, err)
	for _, allow := range []bool{false, true} {
		spaces := &mockSpaceServiceClient{getSpaceFn: func(ctx context.Context, req *spacepb.GetSpaceRequest, _ ...grpc.CallOption) (*spacepb.GetSpaceResponse, error) {
			md, _ := metadata.FromOutgoingContext(ctx)
			require.Equal(t, []string{"alice"}, md.Get("x-user-id"))
			require.Equal(t, "s1", req.SpaceId)
			if !allow {
				return nil, status.Error(codes.PermissionDenied, "forbidden")
			}
			return &spacepb.GetSpaceResponse{}, nil
		}}
		mux := http.NewServeMux()
		creds := &auditCredentials{}
		NewSelectHandlers(nil, spaces, nil).RegisterBkRepoReadOnly(mux, client, creds)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces/s1/bkrepo/file?credentialId=15&project=game&repo=dev&path=/packages/5/main/v1/manifest.json", nil)
		req.Header.Set("X-User-Id", "alice")
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)
		if allow {
			require.Equal(t, http.StatusOK, resp.Code)
			var payload struct {
				Data struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &payload))
			require.Equal(t, "/packages/5/main/v1/manifest.json", payload.Data.Path)
			require.Contains(t, payload.Data.Content, `"bk_biz_id":5`)
			require.NotContains(t, resp.Body.String(), "private-token")
			require.Equal(t, "s1", creds.space)
			require.Equal(t, "15", creds.id)
			require.Equal(t, credential.ResolveOptions{Purpose: "bkrepo_readonly", ResourceType: "space", ResourceID: "s1"}, creds.opts)

			nodesReq := httptest.NewRequest(http.MethodGet, "/api/v1/spaces/s1/bkrepo/nodes?credentialId=15&project=game&repo=dev&path=/packages/5&folderOnly=true", nil)
			nodesReq.Header.Set("X-User-Id", "alice")
			nodesResp := httptest.NewRecorder()
			mux.ServeHTTP(nodesResp, nodesReq)
			require.Equal(t, http.StatusOK, nodesResp.Code)
			require.Contains(t, nodesResp.Body.String(), `"name":"main"`)
		} else {
			require.Equal(t, http.StatusForbidden, resp.Code)
			require.Empty(t, creds.id)
		}
	}
}
