package component

import (
	"net/http"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

const (
	envTcaplusSpaceID     = "E2E_TCAPLUS_SPACE_ID"
	envTcaplusComponentID = "E2E_TCAPLUS_COMPONENT_ID"
)

// customActionTemplatePayload 声明 managed 实例的 truncate 动作，仅运行中组件可触发。
func customActionTemplatePayload() map[string]interface{} {
	payload := fixtures.NewComponentTemplatePayload()
	payload["instanceTypes"] = map[string]interface{}{
		"managed": map[string]interface{}{
			"title": "托管",
			"lifecycle": map[string]interface{}{
				"customActions": []interface{}{
					map[string]interface{}{"name": "truncate", "applicableStatus": []interface{}{"running"}, "timeoutSeconds": 600},
				},
			},
		},
	}
	return payload
}

func expectActionStatus(resp *client.Response, err error, statusCode int) {
	Expect(err).To(HaveOccurred())
	Expect(resp).NotTo(BeNil())
	Expect(resp.StatusCode).To(Equal(statusCode), "body=%s", string(resp.Body))
}

func registerCustomActionSpecs() {
	When("触发组件自定义动作", Label("type:custom_action"), func() {
		var (
			admin       *client.Client
			spaceID     string
			componentID string
		)

		BeforeEach(func(ctx SpecContext) {
			admin = e2e.NewClient()
			spaceResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceID = spaceResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Space.Delete(ctx, spaceID, true) })

			tplResp, err := admin.Component.RegisterTemplate(ctx, spaceID, customActionTemplatePayload())
			Expect(err).NotTo(HaveOccurred())
			templateID := tplResp.JSON["template"].(map[string]interface{})["templateId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Component.DeleteTemplate(ctx, templateID) })

			envResp, err := admin.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
			Expect(err).NotTo(HaveOccurred())
			envID := envResp.JSON["environment"].(map[string]interface{})["environmentId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Environment.DeleteWithForce(ctx, spaceID, envID, true) })

			instResp, err := admin.Component.CreateInstance(ctx, spaceID, envID, map[string]interface{}{
				"templateId":  templateID,
				"name":        "act_" + fixtures.RandomSuffix()[:10],
				"inputConfig": map[string]interface{}{},
			})
			Expect(err).NotTo(HaveOccurred())
			componentID = instResp.JSON["instance"].(map[string]interface{})["componentId"].(string)
		})

		It("模板注册后可读到自定义动作声明", func(ctx SpecContext) {
			resp, err := admin.Component.GetInstance(ctx, componentID)
			Expect(err).NotTo(HaveOccurred())
			templateID := resp.JSON["instance"].(map[string]interface{})["templateId"].(string)

			tplResp, err := admin.Component.GetTemplate(ctx, templateID)
			Expect(err).NotTo(HaveOccurred())
			managed := tplResp.JSON["template"].(map[string]interface{})["instanceTypes"].(map[string]interface{})["managed"]
			actions := managed.(map[string]interface{})["lifecycle"].(map[string]interface{})["customActions"].([]interface{})
			Expect(actions).To(HaveLen(1))
			Expect(actions[0].(map[string]interface{})["name"]).To(Equal("truncate"))
			Expect(actions[0].(map[string]interface{})["applicableStatus"]).To(Equal([]interface{}{"running"}))
			Expect(actions[0].(map[string]interface{})["timeoutSeconds"]).To(BeNumerically("==", 600))
		}, SpecTimeout(10*time.Second))

		It("动作未在模板中声明时返回参数错误", func(ctx SpecContext) {
			resp, err := admin.Component.ExecuteAction(ctx, spaceID, componentID, "import-user", nil)
			expectActionStatus(resp, err, http.StatusBadRequest)
		}, SpecTimeout(10*time.Second))

		It("携带动作参数时返回参数错误", func(ctx SpecContext) {
			resp, err := admin.Component.ExecuteAction(ctx, spaceID, componentID, "truncate",
				map[string]interface{}{"zone_ids": []interface{}{1}})
			expectActionStatus(resp, err, http.StatusBadRequest)
		}, SpecTimeout(10*time.Second))

		It("组件未处于运行中时返回前置条件错误", func(ctx SpecContext) {
			resp, err := admin.Component.ExecuteAction(ctx, spaceID, componentID, "truncate", nil)
			expectActionStatus(resp, err, http.StatusPreconditionFailed)
		}, SpecTimeout(10*time.Second))

		It("只读成员触发时返回权限错误", func(ctx SpecContext) {
			// 网关按 Bearer token 识别身份，须使用只读身份的 token，仅改 X-User-Id 不生效
			member := fixtures.NewMemberPayload("viewer", "space", nil)
			member["userId"] = e2e.E2EViewerUserID
			_, err := admin.Member.Add(ctx, spaceID, member)
			Expect(err).NotTo(HaveOccurred())
			viewer := e2e.NewViewerClient()

			resp, err := viewer.Component.ExecuteAction(ctx, spaceID, componentID, "truncate", nil)
			expectActionStatus(resp, err, http.StatusForbidden)
		}, SpecTimeout(10*time.Second))

		It("指定其他空间时按组件不存在处理", func(ctx SpecContext) {
			otherResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			otherSpaceID := otherResp.JSON["space"].(map[string]interface{})["spaceId"].(string)
			DeferCleanup(func(ctx SpecContext) { _, _ = admin.Space.Delete(ctx, otherSpaceID, true) })

			resp, err := admin.Component.ExecuteAction(ctx, otherSpaceID, componentID, "truncate", nil)
			expectActionStatus(resp, err, http.StatusNotFound)
		}, SpecTimeout(10*time.Second))
	})

	// 全链路依赖真实 Tcaplus OMS：需预先在目标环境中准备一个运行中的 tcaplus 组件，
	// 通过 E2E_TCAPLUS_SPACE_ID / E2E_TCAPLUS_COMPONENT_ID 指定后执行。
	When("对运行中的 Tcaplus 组件执行清档", Label("type:custom_action", "type:tcaplus"), func() {
		It("任务成功且组件声明与状态不变", func(ctx SpecContext) {
			spaceID, componentID := os.Getenv(envTcaplusSpaceID), os.Getenv(envTcaplusComponentID)
			if spaceID == "" || componentID == "" {
				Skip("未设置 " + envTcaplusSpaceID + " / " + envTcaplusComponentID + "，跳过 Tcaplus 清档全链路用例")
			}
			c := e2e.NewClient()
			before, err := c.Component.GetInstance(ctx, componentID)
			Expect(err).NotTo(HaveOccurred())
			instBefore := before.JSON["instance"].(map[string]interface{})

			resp, err := c.Component.ExecuteAction(ctx, spaceID, componentID, "truncate", nil)
			Expect(err).NotTo(HaveOccurred())
			taskID, _ := resp.JSON["taskId"].(string)
			Expect(taskID).NotTo(BeEmpty())

			Eventually(func(g Gomega) {
				taskResp, err := c.Task.Get(ctx, taskID)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(taskResp.JSON["task"].(map[string]interface{})["status"]).To(Equal("success"))
			}).WithContext(ctx).WithTimeout(25 * time.Minute).WithPolling(10 * time.Second).Should(Succeed())

			after, err := c.Component.GetInstance(ctx, componentID)
			Expect(err).NotTo(HaveOccurred())
			instAfter := after.JSON["instance"].(map[string]interface{})
			Expect(instAfter["status"]).To(Equal(instBefore["status"]))
			Expect(instAfter["hasPendingChanges"]).To(Equal(instBefore["hasPendingChanges"]))
			Expect(instAfter["inputConfig"]).To(Equal(instBefore["inputConfig"]))
			lastApply := instAfter["outputValues"].(map[string]interface{})["last_apply"].(map[string]interface{})
			Expect(lastApply["action"]).To(Equal("truncate"))
		}, SpecTimeout(30*time.Minute))
	})
}
