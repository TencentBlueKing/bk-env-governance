package component

import (
	"fmt"
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

func tcaplusTemplatePayload() map[string]interface{} {
	payload := fixtures.NewComponentTemplatePayload()
	payload["componentType"] = "tcaplus"
	payload["category"] = "database"
	return payload
}

func tcaplusSelectParams(spaceID, credentialID string) map[string]string {
	return map[string]string{
		"bk_biz_id": "639", "space_id": spaceID, "credential_id": credentialID, "project": "game", "repo": "schema",
	}
}

func statusOf(resp *client.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

func registerTcaplusDeliverySpecs() {
	When("交付 Tcaplus 新环境", Label("type:tcaplus", "feature:tcaplus-new-env-delivery"), func() {
		var (
			admin   *client.Client
			spaceID string
		)

		BeforeEach(func(ctx SpecContext) {
			admin = e2e.NewClient()
			spaceResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceID = spaceResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Space.Delete(ctx, spaceID, true) })
		})

		It("只声明 zone_range 与业务仓库的组件可保存，环境服务不再校验制品与 zone_ids", func(ctx SpecContext) {
			tplPayload := tcaplusTemplatePayload()
			tplResp, err := admin.Component.RegisterTemplate(ctx, spaceID, tplPayload)
			Expect(err).NotTo(HaveOccurred())
			templateID := tplResp.JSON["template"].(map[string]interface{})["templateId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Component.DeleteTemplate(ctx, templateID) })

			suffix := fixtures.RandomSuffix()
			envName := "tcaplus-" + suffix[len(suffix)-10:]
			manifest := fmt.Sprintf(`version: "1"
kind: Environment
metadata: {name: %s}
components:
  - name: tcaplus_main
    componentRef: %s
    provider: system
    instanceType: managed
    inputConfig:
      bk_biz_id: 639
      oms_credential_id: cred-oms-not-checked-on-save
      app_id: 440
      set_id: 2
      zone_range: {min: 10001, max: 10999}
      create_tables: true
      schema_source:
        type: bkrepo
        credential_id: cred-not-checked-on-save
        project: game-proj
        repo: tcaplus-schema
        branch: main
        version: 1.0.0
        artifact: schema.tgz
`, envName, tplPayload["name"])

			resp, err := admin.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{"yamlContent": manifest})
			Expect(err).NotTo(HaveOccurred(), "body=%s", string(resp.Body))
			envID, _ := resp.JSON["environmentId"].(string)
			Expect(envID).NotTo(BeEmpty())
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Environment.DeleteWithForce(ctx, spaceID, envID, true) })
		}, SpecTimeout(30*time.Second))

		It("表结构下拉携带凭证但缺少 space_id 时返回参数错误", func(ctx SpecContext) {
			resp, err := admin.Plugin.SelectTcaplusSchemaBranches(ctx, tcaplusSelectParams("", "cred-1"))
			Expect(err).To(HaveOccurred())
			Expect(statusOf(resp)).To(Equal(http.StatusBadRequest))
		}, SpecTimeout(10*time.Second))

		It("非空间成员借用该空间凭证查询表结构下拉时返回权限错误", func(ctx SpecContext) {
			viewer := e2e.NewViewerClient()
			resp, err := viewer.Plugin.SelectTcaplusSchemaBranches(ctx, tcaplusSelectParams(spaceID, "cred-1"))
			Expect(err).To(HaveOccurred())
			Expect(statusOf(resp)).To(Equal(http.StatusForbidden), "body=%s", string(resp.Body))
		}, SpecTimeout(10*time.Second))

		It("空间成员携带凭证时通过空间权限校验并转发到 plugin-server", func(ctx SpecContext) {
			// e2e 未配置 bkrepo 与真实凭证：plugin-server 返回凭证不可用（400）或后端未配置（503），
			// 关键是不被 gateway 的空间权限校验拒绝。
			resp, _ := admin.Plugin.SelectTcaplusSchemaBranches(ctx, tcaplusSelectParams(spaceID, "cred-not-exist"))
			Expect(statusOf(resp)).To(BeElementOf(http.StatusBadRequest, http.StatusServiceUnavailable),
				"body=%s", string(resp.Body))
			Expect(string(resp.Body)).NotTo(ContainSubstring("no permission"))
		}, SpecTimeout(10*time.Second))

		It("表结构查询 RPC 不再经 grpc-gateway 暴露 HTTP 路由", func(ctx SpecContext) {
			for _, path := range []string{
				"branches?bkBizId=639&spaceId=" + spaceID + "&credentialId=cred-1",
				"check?bkBizId=639&branch=main&version=1&artifact=a.tgz",
			} {
				resp, err := admin.Plugin.GetTcaplusSchemaLegacyRoute(ctx, path)
				Expect(err).To(HaveOccurred(), path)
				Expect(statusOf(resp)).To(Equal(http.StatusNotFound), path)
			}
		}, SpecTimeout(10*time.Second))
	})

	When("Tcaplus Set 下拉使用空间级 OMS 凭证", Label("type:tcaplus", "feature:tcaplus-oms-space-credential"), func() {
		var (
			admin   *client.Client
			spaceID string
		)

		BeforeEach(func(ctx SpecContext) {
			admin = e2e.NewClient()
			spaceResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceID = spaceResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Space.Delete(ctx, spaceID, true) })
		})

		setsParams := func(spaceID, credentialID string) map[string]string {
			return map[string]string{"app_id": "440", "space_id": spaceID, "credential_id": credentialID}
		}

		It("未携带 OMS 凭证时返回参数错误（平台不再提供全局 OMS 密钥）", func(ctx SpecContext) {
			resp, err := admin.Plugin.SelectTcaplusSets(ctx, setsParams(spaceID, ""))
			Expect(err).To(HaveOccurred())
			Expect(statusOf(resp)).To(Equal(http.StatusBadRequest), "body=%s", string(resp.Body))
		}, SpecTimeout(10*time.Second))

		It("非空间成员借用该空间 OMS 凭证查询 Set 时返回权限错误", func(ctx SpecContext) {
			viewer := e2e.NewViewerClient()
			resp, err := viewer.Plugin.SelectTcaplusSets(ctx, setsParams(spaceID, "cred-1"))
			Expect(err).To(HaveOccurred())
			Expect(statusOf(resp)).To(Equal(http.StatusForbidden), "body=%s", string(resp.Body))
		}, SpecTimeout(10*time.Second))

		It("空间成员携带 OMS 凭证时通过空间权限校验并转发到 plugin-server", func(ctx SpecContext) {
			// e2e 未配置 OMS 与真实凭证：plugin-server 返回凭证不可用（400）或后端未配置（503），
			// 关键是不被 gateway 的空间权限校验拒绝。
			resp, _ := admin.Plugin.SelectTcaplusSets(ctx, setsParams(spaceID, "cred-not-exist"))
			Expect(statusOf(resp)).To(BeElementOf(http.StatusBadRequest, http.StatusServiceUnavailable),
				"body=%s", string(resp.Body))
			Expect(string(resp.Body)).NotTo(ContainSubstring("no permission"))
		}, SpecTimeout(10*time.Second))

		It("Set 查询 RPC 不再经 grpc-gateway 暴露 HTTP 路由", func(ctx SpecContext) {
			resp, err := admin.Plugin.GetTcaplusSetsLegacyRoute(ctx, "440")
			Expect(err).To(HaveOccurred())
			Expect(statusOf(resp)).To(Equal(http.StatusNotFound))
		}, SpecTimeout(10*time.Second))
	})
}
