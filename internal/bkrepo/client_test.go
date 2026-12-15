package bkrepo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolverListBranches_ValidBiz_ShouldReturnFolderNodes(t *testing.T) {
	// 测试场景：按业务 ID 列出 branch 时只返回目录节点并透传分页参数。
	// 前置条件：BKRepo list_node_page 返回一个目录和一个文件。
	// 输入数据：bk_biz_id=639, pageNumber=1, pageSize=20。
	// 预期结果：仅返回 branch 目录，且请求参数符合只读 list 契约。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repository/api/node/page/bkenv/custom/tcaplus/639", r.URL.Path)
		assert.Equal(t, "true", r.URL.Query().Get("includeFolder"))
		assert.Equal(t, "false", r.URL.Query().Get("includeMetadata"))
		assert.Equal(t, "false", r.URL.Query().Get("deep"))
		assert.Equal(t, "false", r.URL.Query().Get("sort"))
		assert.Equal(t, "1", r.URL.Query().Get("pageNumber"))
		assert.Equal(t, "20", r.URL.Query().Get("pageSize"))
		username, password, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "repo-user", username)
		assert.Equal(t, "repo-token", password)
		writeBKRepoPage(t, w, []map[string]any{
			{"name": "main", "folder": true, "lastModifiedDate": "2026-06-25T10:00:00Z", "lastModifiedBy": "alice"},
			{"name": "schema.tgz", "folder": false, "size": 128},
		})
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	resp, err := resolver.ListBranches(context.Background(), ListBranchesRequest{
		BkBizID:    639,
		PageNumber: 1,
		PageSize:   20,
	})
	require.NoError(t, err)
	require.Len(t, resp.Nodes, 1)
	assert.Equal(t, "main", resp.Nodes[0].Name)
	assert.True(t, resp.Nodes[0].Folder)
	assert.Equal(t, int64(1), resp.PageNumber)
	assert.Equal(t, int64(20), resp.PageSize)
	assert.Equal(t, int64(2), resp.Total)
}

func TestResolverListArtifacts_FiltersExtensionAndFiles(t *testing.T) {
	// 测试场景：列出 artifact 时只返回允许扩展名的文件。
	// 前置条件：BKRepo 返回目录、非法扩展名和合法 tgz 文件。
	// 输入数据：branch=main, version=1.0.0。
	// 预期结果：仅保留 schema.tgz，并裁剪 sha256/size 等展示字段。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repository/api/node/page/bkenv/custom/tcaplus/639/main/1.0.0", r.URL.Path)
		assert.Equal(t, "false", r.URL.Query().Get("includeFolder"))
		writeBKRepoPage(t, w, []map[string]any{
			{"name": "nested", "folder": true},
			{"name": "schema.txt", "folder": false, "size": 1},
			{"name": "schema.tgz", "folder": false, "size": 2048, "sha256": "abc123", "lastModifiedDate": "2026-06-25T11:00:00Z"},
		})
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	resp, err := resolver.ListArtifacts(context.Background(), ListArtifactsRequest{
		BkBizID:    639,
		Branch:     "main",
		Version:    "1.0.0",
		PageNumber: 1,
		PageSize:   20,
	})
	require.NoError(t, err)
	require.Len(t, resp.Nodes, 1)
	assert.Equal(t, "schema.tgz", resp.Nodes[0].Name)
	assert.Equal(t, int64(2048), resp.Nodes[0].Size)
	assert.Equal(t, "abc123", resp.Nodes[0].SHA256)
}

func writeBKRepoPage(t *testing.T, w http.ResponseWriter, records []map[string]any) {
	t.Helper()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    0,
		"message": "OK",
		"data": map[string]any{
			"records":      records,
			"pageNumber":   1,
			"pageSize":     20,
			"totalRecords": len(records),
		},
	})
}
