package bkrepo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReadOnlyClient(t *testing.T) {
	var authUser, authPass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authUser, authPass, _ = r.BasicAuth()
		switch r.URL.Path {
		case "/repository/api/node/page/game/dev/packages/5":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"records": []map[string]any{
					{"name": "main", "folder": true},
					{"name": "README.md", "folder": false},
				},
				"pageNumber": 1, "pageSize": 20, "totalRecords": 2,
			}})
		case "/generic/game/dev/packages/5/main/v1/manifest.json":
			_, _ = w.Write([]byte(`{"bk_biz_id":5,"branch":"main","version":"v1"}`))
		case "/generic/game/dev/packages/5/main/huge/blob.txt":
			_, _ = w.Write([]byte(strings.Repeat("a", 64)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := NewReadOnlyClient(srv.URL, time.Second, nil)
	require.NoError(t, err)
	repo := &Repository{Project: "game", Repo: "dev", Username: "u", Password: "p"}

	folders, err := c.ListNodes(t.Context(), repo, "/packages/5", true, 1, 20)
	require.NoError(t, err)
	require.Equal(t, "u", authUser)
	require.Equal(t, "p", authPass)
	require.Len(t, folders.Nodes, 1)
	require.Equal(t, "main", folders.Nodes[0].Name)

	all, err := c.ListNodes(t.Context(), repo, "/packages/5", false, 1, 20)
	require.NoError(t, err)
	require.Len(t, all.Nodes, 2)

	raw, err := c.ReadFile(t.Context(), repo, "/packages/5/main/v1/manifest.json", DefaultMaxReadFileBytes)
	require.NoError(t, err)
	require.JSONEq(t, `{"bk_biz_id":5,"branch":"main","version":"v1"}`, string(raw))

	_, err = c.ReadFile(t.Context(), repo, "/packages/5/main/v2/manifest.json", DefaultMaxReadFileBytes)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = c.ReadFile(t.Context(), repo, "/packages/5/main/huge/blob.txt", 16)
	require.ErrorIs(t, err, ErrFileTooLarge)

	_, err = c.ListNodes(t.Context(), repo, "/packages/../secret", true, 1, 20)
	require.ErrorIs(t, err, ErrInvalidPath)

	_, err = c.ReadFile(t.Context(), repo, "", DefaultMaxReadFileBytes)
	require.ErrorIs(t, err, ErrInvalidPath)
}
