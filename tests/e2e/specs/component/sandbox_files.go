package component

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("沙箱文件浏览器", Label("service:component", "story:140929544"), func() {
	It("拒绝无身份的下载请求", func(ctx SpecContext) {
		t := testctx.New()
		api := "/api/v1/spaces/space-a/environments/env-a/components/cmp-a/instances/sbx-a/files/download?path=log.txt"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, e2e.BaseURL()+api, nil)
		require.NoError(t, err)
		resp, err := e2e.NewClient().HTTPClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	It("在指定测试沙箱上传文件并验证内容与摘要", func(ctx SpecContext) {
		t := testctx.New()
		target := os.Getenv("E2E_SANDBOX_FILE_TARGET")
		if target == "" {
			t.Skip("需要指定允许写入测试文件的沙箱，格式为空间/环境/组件/实例")
		}
		parts := strings.Split(target, "/")
		require.Len(t, parts, 4)
		for i := range parts {
			require.NotEmpty(t, parts[i])
			parts[i] = url.PathEscape(parts[i])
		}
		api := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/components/%s/instances/%s/files/",
			parts[0], parts[1], parts[2], parts[3])
		checkSandboxFileRoundTrip(t, ctx, api)
	})
})

func checkSandboxFileRoundTrip(t testctx.T, ctx context.Context, api string) {
	c := e2e.NewClient()
	name := "bkenv-e2e-" + fixtures.RandomSuffix() + ".txt"
	data := []byte("沙箱文件往返测试\n")
	upload := func() int {
		path := fmt.Sprintf("%s%supload?path=%s&size=%d", c.BaseURL, api, name, len(data))
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, path, bytes.NewReader(data))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Authorization", "Bearer "+c.BearerToken)
		resp, err := c.HTTPClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		return resp.StatusCode
	}
	require.Equal(t, http.StatusNoContent, upload())
	require.Equal(t, http.StatusConflict, upload())
	listing, err := c.Component.ReadSandboxFile(ctx, api, "list", url.Values{"search": {name}})
	require.NoError(t, err)
	require.Equal(t, float64(1), listing.JSON["total"])
	for _, action := range []string{"preview", "download"} {
		resp, err := c.Component.ReadSandboxFile(ctx, api, action, url.Values{"path": {name}})
		require.NoError(t, err)
		require.Equal(t, data, resp.Body)
	}
	checksum, err := c.Component.ReadSandboxFile(ctx, api, "checksum", url.Values{"algorithm": {"sha256"}, "path": {name}})
	require.NoError(t, err)
	digest := sha256.Sum256(data)
	require.Equal(t, hex.EncodeToString(digest[:]), checksum.JSON["digest"])
}
