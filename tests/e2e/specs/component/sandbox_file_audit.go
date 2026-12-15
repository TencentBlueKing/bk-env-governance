package component

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("沙箱文件操作审计", Label("service:component", "story:140929544", "case:sandbox-file-audit"), func() {
	It("定位已交付的实例并记录下载开始与失败", func(ctx SpecContext) {
		t := testctx.New()
		if usesExternalE2EBaseURL() {
			t.Skip("此用例使用本地模拟沙箱集群")
		}
		mock(t)
		c := e2e.NewClient()
		space, env := importedCreateSpaceEnv(t, c, context.Background())
		fixture := &binaryAppEnv{c: c, ctx: ctx, spaceID: space, envID: env}
		fixture.sandboxTemplateID = waitSystemTemplateID(func() string {
			return importedFindTemplateID(t, c, ctx, "sandbox")
		})
		require.NotEmpty(t, fixture.sandboxTemplateID)
		require.NoError(t, fixture.saveCanvas(fixture.sandboxSpec(1)))
		fixture.deploy(t, true)
		component := fixture.componentID(t, binaryAppSandboxName)
		defer fixture.deleteAndDeploy(t, component, false, true)
		hosts := cvmGetSlice(fixture.output(t, component), "hosts")
		require.Len(t, hosts, 1)
		instance := stringField(t, hosts[0].(map[string]any), "name")
		base := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/components/%s/instances/", space, env, component)
		query := url.Values{"path": {"run.log"}}
		wrong, err := c.Component.ReadSandboxFile(ctx, base+"missing/files/", "download", query)
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, wrong.StatusCode)

		// 本地网关没有配置真实 pods/exec。合法实例通过鉴权后，传输失败仍须留下两条可关联的审计记录。
		resp, err := c.Component.ReadSandboxFile(ctx, base+instance+"/files/", "download", query)
		require.Error(t, err)
		require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		logs, err := c.Audit.ListLogs(ctx, space)
		require.NoError(t, err)
		results := map[string]string{}
		for _, row := range cvmGetSlice(logs.JSON, "logs") {
			entry := row.(map[string]any)
			if entry["action"] != "file_download" {
				continue
			}
			require.Equal(t, space, entry["spaceId"])
			require.Equal(t, component, entry["resourceId"])
			require.Equal(t, instance, entry["resourceName"])
			require.Equal(t, env, nested(t, entry, "labels")["environment_id"])
			require.Equal(t, e2e.E2EAdminUserID, nested(t, entry, "operator")["userId"])
			require.Equal(t, "run.log", nested(t, entry, "metadata")["path"])
			results[stringField(t, entry, "result")] = stringField(t, entry, "traceId")
		}
		require.Len(t, results, 2)
		require.NotEmpty(t, results["started"])
		require.Equal(t, results["started"], results["failed"])
	})
})
