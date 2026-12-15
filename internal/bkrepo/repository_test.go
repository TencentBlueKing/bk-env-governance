package bkrepo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func businessRepository() *Repository {
	return &Repository{Project: "game-proj", Repo: "tcaplus-schema", Username: "biz-user", Password: "biz-pass"}
}

func TestResolverResolve_WithRepository_UsesBusinessRepoAndCredential(t *testing.T) {
	// 测试场景：组件声明业务仓库与空间凭证。
	// 预期结果：下载路径使用业务 project / repo，基本认证使用凭证账号而不是平台账号。
	archive := mustTgz(t, map[string]string{"tables/Item.proto": "<proto>"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/generic/game-proj/tcaplus-schema/tcaplus/639/main/1.0.0/schema.tgz", r.URL.Path)
		username, password, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "biz-user", username)
		assert.Equal(t, "biz-pass", password)
		w.Header().Set("X-Checksum-Sha256", sha256Hex(archive))
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	manifest, err := newTestResolver(t, server.URL).Resolve(context.Background(), ResolveRequest{
		BkBizID:    639,
		Source:     SchemaSource{Branch: "main", Version: "1.0.0", Artifact: "schema.tgz"},
		WorkDir:    filepath.Join(t.TempDir(), "resolve"),
		Repository: businessRepository(),
	})

	require.NoError(t, err)
	assert.Equal(t, "/tcaplus/639/main/1.0.0/schema.tgz", manifest.FullPath)
}

func TestResolverList_WithRepository_UsesBusinessRepoAndCredential(t *testing.T) {
	// 测试场景：三级下拉按所选凭证查询业务仓库目录。
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		username, password, _ := r.BasicAuth()
		assert.Equal(t, "biz-user", username)
		assert.Equal(t, "biz-pass", password)
		writeBKRepoPage(t, w, nil)
	}))
	defer server.Close()
	resolver := newTestResolver(t, server.URL)
	repo := businessRepository()

	_, err := resolver.ListBranches(context.Background(), ListBranchesRequest{BkBizID: 639, PageSize: 10, Repository: repo})
	require.NoError(t, err)
	_, err = resolver.ListVersions(context.Background(),
		ListVersionsRequest{BkBizID: 639, Branch: "main", PageSize: 10, Repository: repo})
	require.NoError(t, err)
	_, err = resolver.ListArtifacts(context.Background(),
		ListArtifactsRequest{BkBizID: 639, Branch: "main", Version: "1.0.0", PageSize: 10, Repository: repo})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"/repository/api/node/page/game-proj/tcaplus-schema/tcaplus/639",
		"/repository/api/node/page/game-proj/tcaplus-schema/tcaplus/639/main",
		"/repository/api/node/page/game-proj/tcaplus-schema/tcaplus/639/main/1.0.0",
	}, paths)
}

func TestResolver_WithRepository_RejectsUnsafeSegments(t *testing.T) {
	// 测试场景：project / repo 含路径分隔符或不符合白名单，或账号不完整。
	// 预期结果：返回 ErrInvalidPath，不发起请求。
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	resolver := newTestResolver(t, server.URL)

	cases := map[string]*Repository{
		"project traversal": {Project: "../bkenv", Repo: "custom", Username: "u", Password: "p"},
		"repo separator":    {Project: "game", Repo: "a/b", Username: "u", Password: "p"},
		"missing password":  {Project: "game", Repo: "schema", Username: "u"},
	}
	for name, repo := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := resolver.ListBranches(context.Background(), ListBranchesRequest{BkBizID: 639, Repository: repo})

			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrInvalidPath), err.Error())
		})
	}
	assert.False(t, called)
}
