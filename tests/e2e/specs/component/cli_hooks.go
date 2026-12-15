package component

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"
)

type cliHookFixture struct {
	spaceID    string
	envID      string
	templateID string
}

var componentIDPattern = regexp.MustCompile(`component ID:\s*([^\s]+)`)
var taskIDPattern = regexp.MustCompile(`task ID:\s*([^\s]+)`)

func registerCLIHookSpecs() {
	When("用户通过真实 bkenv 管理组件 Hook", Label("story:136765505-cli-hooks"), func() {
		It("环境域 create 后部署只在部署阶段发送 Hook 请求",
			Label("us:01", "ac:001", "ac:013", "ac:019", "ac:020"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				var calls atomic.Int32
				hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"result":"ok"}`))
				}))
				DeferCleanup(hookServer.Close)

				create := runHookCLI(ctx, fixture, []string{"create", "component"}, fmt.Sprintf(`
templateId: %s
name: envHook%s
environmentId: %s
hooks:
  - name: notify-after-create
    hookEvent: afterCreate
    templateRef: http-hook
    inputConfig: {url: %q, method: POST}
`, fixture.templateID, fixtures.RandomSuffix(), fixture.envID, hookServer.URL))
				Expect(create.ExitCode).To(Equal(0), create.Stderr)
				Expect(calls.Load()).To(BeZero())

				deploy := runHookCLI(ctx, fixture,
					[]string{"env", "deploy", fixture.envID, "--space", fixture.spaceID}, "")
				Expect(deploy.ExitCode).To(Equal(0), deploy.Stderr)
				Eventually(calls.Load).WithTimeout(30 * time.Second).Should(Equal(int32(1)))
			}, SpecTimeout(2*time.Minute))

		It("空间级 create 后组件部署发送 Hook 请求",
			Label("us:01", "ac:014", "ac:015"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				var calls atomic.Int32
				hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					_, _ = w.Write([]byte(`{"result":"ok"}`))
				}))
				DeferCleanup(hookServer.Close)

				create := runHookCLI(ctx, fixture,
					[]string{"create", "component", "--space-scoped"}, fmt.Sprintf(`
templateId: %s
name: spaceHook%s
hooks:
  - name: notify-space-create
    hookEvent: afterCreate
    templateRef: http-hook
    inputConfig: {url: %q, method: POST}
`, fixture.templateID, fixtures.RandomSuffix(), hookServer.URL))
				Expect(create.ExitCode).To(Equal(0), create.Stderr)
				componentID := cliComponentID(create.Stdout)
				Expect(componentID).NotTo(BeEmpty())
				DeferCleanup(func(cleanupCtx SpecContext) {
					_, _ = e2e.NewClient().Component.DeleteSpaceScopedComponent(
						cleanupCtx, fixture.spaceID, componentID,
					)
				})

				deploy := runHookCLI(ctx, fixture,
					[]string{"component", "deploy", componentID, "--space", fixture.spaceID}, "")
				Expect(deploy.ExitCode).To(Equal(0), deploy.Stderr)
				Eventually(calls.Load).WithTimeout(30 * time.Second).Should(Equal(int32(1)))
			}, SpecTimeout(2*time.Minute))

		It("环境域 Update 全量替换并用删除摘要重建 Hook",
			Label("us:02", "ac:005", "ac:008", "ac:010"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				initialHooks := "" +
					`  - {name: a, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid/a"}}` + "\n" +
					`  - {name: b, hookEvent: afterCreate, orderIndex: 1, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid/b"}}`
				componentID := createCLIComponent(ctx, fixture, false, "\n"+initialHooks)

				updateBody := fmt.Sprintf("name: rebuilt%s\nhooks:\n", fixtures.RandomSuffix()) +
					`  - {name: a, hookEvent: afterCreate, templateRef: http-hook, required: true, ` +
					`inputConfig: {url: "http://example.invalid/a"}}` + "\n" +
					`  - {name: c, hookEvent: afterCreate, orderIndex: 1, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid/c"}}` + "\n"
				update := runHookCLI(ctx, fixture,
					[]string{"update", "component", componentID, "-o", "yaml"}, updateBody)
				Expect(update.ExitCode).To(Equal(0), update.Stderr)

				var updatePayload map[string]any
				Expect(yaml.Unmarshal([]byte(update.Stdout), &updatePayload)).To(Succeed())
				hookChanges, ok := updatePayload["hookChanges"].(map[string]any)
				Expect(ok).To(BeTrue(), update.Stdout)
				deleted, ok := hookChanges["deleted"].([]any)
				Expect(ok).To(BeTrue(), update.Stdout)
				Expect(deleted).To(HaveLen(1))
				deletedYAML, err := yaml.Marshal(deleted)
				Expect(err).NotTo(HaveOccurred())
				restore := runHookCLI(ctx, fixture,
					[]string{"update", "component", componentID}, fmt.Sprintf(
						"name: restored%s\nhooks:\n%s",
						fixtures.RandomSuffix(), indentYAML(string(deletedYAML), "  "),
					))
				Expect(restore.ExitCode).To(Equal(0), restore.Stderr)
				described := runHookCLI(ctx, fixture,
					[]string{"describe", "component", componentID, "-o", "yaml"}, "")
				Expect(described.Stdout).To(ContainSubstring("name: b"))
			}, SpecTimeout(2*time.Minute))

		It("空间级 omitted 与空数组清空且缺 templateId 仍本地拒绝",
			Label("us:02", "ac:006", "ac:007", "ac:012", "ac:016"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				omittedHook := "" +
					`  - {name: remove-me, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid"}}`
				omittedComponentID := createCLIComponent(ctx, fixture, true, omittedHook)

				omitted := runHookCLI(ctx, fixture,
					[]string{"update", "component", omittedComponentID, "-o", "yaml"},
					"name: omittedClears\n")
				Expect(omitted.ExitCode).To(Equal(0), omitted.Stderr)
				Expect(omitted.Stdout).To(ContainSubstring("remove-me"))
				omittedDescribe := runHookCLI(ctx, fixture,
					[]string{"describe", "component", omittedComponentID}, "")
				Expect(omittedDescribe.Stdout).To(ContainSubstring("<none>"))

				emptyHook := "" +
					`  - {name: empty-remove-me, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid"}}`
				emptyComponentID := createCLIComponent(ctx, fixture, true, emptyHook)
				empty := runHookCLI(ctx, fixture,
					[]string{"update", "component", emptyComponentID, "-o", "yaml"},
					"name: emptyClears\nhooks: []\n")
				Expect(empty.ExitCode).To(Equal(0), empty.Stderr)
				Expect(empty.Stdout).To(ContainSubstring("empty-remove-me"))
				Expect(empty.Stdout).To(ContainSubstring("hookEvent: afterCreate"))
				Expect(empty.Stdout).To(ContainSubstring("templateRef: http-hook"))
				emptyDescribe := runHookCLI(ctx, fixture,
					[]string{"describe", "component", emptyComponentID}, "")
				Expect(emptyDescribe.Stdout).To(ContainSubstring("<none>"))

				var requests atomic.Int32
				proxy := countingGatewayProxy(&requests, nil)
				DeferCleanup(proxy.Close)
				local := runCLIAt(ctx, proxy.URL, e2e.AdminToken(), fixture.spaceID,
					[]string{"create", "component", "--space-scoped"}, "name: missingTemplate\n")
				Expect(local.ExitCode).To(Equal(1))
				Expect(requests.Load()).To(BeZero())
			}, SpecTimeout(2*time.Minute))

		It("describe component 的 table JSON YAML 完整展示并递归脱敏",
			Label("us:03", "ac:001", "ac:s01"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				inspectHook := "" +
					`  - {name: inspect, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid", token: "cli-secret-canary", ` +
					`operator: "cli-operator-canary"}}`
				componentID := createCLIComponent(ctx, fixture, false, inspectHook)

				for _, output := range []string{"table", "json", "yaml"} {
					result := runHookCLI(ctx, fixture,
						[]string{"describe", "component", componentID, "-o", output}, "")
					Expect(result.ExitCode).To(Equal(0), result.Stderr)
					Expect(result.Stdout).To(ContainSubstring("inspect"))
					Expect(result.Stdout).NotTo(ContainSubstring("cli-secret-canary"))
				}
			}, SpecTimeout(2*time.Minute))

		It("get components 显示 0 1 3 Hook 且只发送一次列表请求",
			Label("us:03", "ac:026"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				_ = createCLIComponent(ctx, fixture, false, "")
				_ = createCLIComponent(ctx, fixture, false,
					`  - {name: one, hookEvent: afterCreate, templateRef: http-hook, inputConfig: {url: "http://example.invalid/1"}}`)
				_ = createCLIComponent(ctx, fixture, false, `
  - {name: first, hookEvent: afterCreate, templateRef: http-hook, inputConfig: {url: "http://example.invalid/1"}}
  - {name: second, hookEvent: afterUpdate, templateRef: http-hook, inputConfig: {url: "http://example.invalid/2"}}
  - {name: third, hookEvent: beforeDelete, templateRef: http-hook, inputConfig: {url: "http://example.invalid/3"}}`)

				var requests atomic.Int32
				proxy := countingGatewayProxy(&requests, nil)
				DeferCleanup(proxy.Close)
				result := runCLIAt(ctx, proxy.URL, e2e.AdminToken(), fixture.spaceID,
					[]string{"get", "components", "--env", fixture.envID}, "")
				Expect(result.ExitCode).To(Equal(0), result.Stderr)
				// 列表顺序不保证；只需同时出现 0/1/3 三种 hookCount。
				Expect(result.Stdout).To(MatchRegexp(`(?s)\b0\b`))
				Expect(result.Stdout).To(MatchRegexp(`(?s)\b1\b`))
				Expect(result.Stdout).To(MatchRegexp(`(?s)\b3\b`))
				Expect(requests.Load()).To(Equal(int32(1)))
			}, SpecTimeout(2*time.Minute))

		It("describe ct 展示两个模板 inputSchema 并在查询失败时降级",
			Label("us:04", "ac:027", "ac:028"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				result := runHookCLI(ctx, fixture,
					[]string{"describe", "ct", fixture.templateID, "-o", "json"}, "")
				Expect(result.ExitCode).To(Equal(0), result.Stderr)
				Expect(result.Stdout).To(ContainSubstring("http-hook"))
				Expect(result.Stdout).To(ContainSubstring("bksops-hook"))
				Expect(result.Stdout).To(ContainSubstring("inputSchema"))

				proxy := countingGatewayProxy(nil, func(r *http.Request) bool {
					return strings.Contains(r.URL.Path, "lifecycle-hook-templates")
				})
				DeferCleanup(proxy.Close)
				degraded := runCLIAt(ctx, proxy.URL, e2e.AdminToken(), fixture.spaceID,
					[]string{"describe", "ct", fixture.templateID}, "")
				Expect(degraded.ExitCode).To(Equal(0), degraded.Stderr)
				Expect(degraded.Stdout).To(ContainSubstring("<unknown>"))
			}, SpecTimeout(2*time.Minute))

		It("旧 Hook 键被拒绝且两个 name 产生唯一部署步骤",
			Label("us:05", "ac:021", "ac:023", "ac:025"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				legacy := runHookCLI(ctx, fixture, []string{"create", "component"}, fmt.Sprintf(`
templateId: %s
name: legacy%s
environmentId: %s
hooks:
  - {hookId: legacy-id, hookEvent: afterCreate, templateRef: http-hook}
`, fixture.templateID, fixtures.RandomSuffix(), fixture.envID))

				stepHooks := "" +
					`  - {name: first-step, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid/1"}}` + "\n" +
					`  - {name: second-step, hookEvent: afterCreate, orderIndex: 1, ` +
					`templateRef: http-hook, inputConfig: {url: "http://example.invalid/2"}}`
				_ = createCLIComponent(ctx, fixture, false, "\n"+stepHooks)
				client := e2e.NewClient()

				// 必须在 SaveCanvas 之前部署：画布保存会把未出现在画布中的 CLI 组件标为待删除。
				deploy := runHookCLI(ctx, fixture,
					[]string{"env", "deploy", fixture.envID, "--space", fixture.spaceID}, "")
				Expect(deploy.ExitCode).To(Equal(0), deploy.Stderr)
				taskID := cliTaskID(deploy.Stdout)
				Expect(taskID).NotTo(BeEmpty(), deploy.Stdout)
				var stepKeys []string
				Eventually(func() []string {
					taskResp, err := client.Task.GetWithSteps(ctx, taskID)
					if err != nil {
						return nil
					}
					stepKeys = taskStepKeys(taskResp.JSON)
					return stepKeys
				}).WithTimeout(30 * time.Second).Should(ContainElements(
					"create#after#first-step",
					"create#after#second-step",
				))
				Expect(stepKeys).To(HaveLen(len(uniqueStrings(stepKeys))))

				// Manifest round-trip 使用独立未部署环境，避免部署中 ENV-STATE-003。
				manifestEnv, envErr := client.Environment.Create(ctx, fixture.spaceID, fixtures.NewEnvironmentPayload())
				Expect(envErr).NotTo(HaveOccurred())
				manifestEnvID := nestedString(manifestEnv.JSON, "environment", "environmentId", "environment_id")
				Expect(manifestEnvID).NotTo(BeEmpty())
				DeferCleanup(func(cleanupCtx SpecContext) {
					_, _ = client.Environment.DeleteWithForce(
						cleanupCtx, fixture.spaceID, manifestEnvID, true,
					)
				})
				canvasHooks := []map[string]any{
					fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
						fixtures.NewHTTPHookInput("http://example.invalid/manifest", "POST")),
				}
				_, canvasErr := client.Environment.SaveCanvas(ctx, fixture.spaceID, manifestEnvID,
					fixtures.NewSaveCanvasPayload([]map[string]any{
						fixtures.NewCanvasComponentSpecFullWithHooks(
							fixture.templateID, "manifest-hook-host", nil,
							map[string]any{
								"cluster_id": "e2e-cluster",
								"namespace":  "e2e",
								"name":       "manifest-hook-host",
								"username":   "e2e-user",
								"password":   "e2e-password",
								"database":   "e2e",
							},
							canvasHooks,
						),
					}))
				Expect(canvasErr).NotTo(HaveOccurred())
				exported, exportErr := client.Environment.ExportYAMLWithVersion(ctx, fixture.spaceID, manifestEnvID, "1")
				Expect(exportErr).NotTo(HaveOccurred())
				manifestYAML := fmt.Sprint(exported.JSON["yamlContent"])
				Expect(manifestYAML).To(ContainSubstring("name: aftercreate-http-hook-0"))
				var manifest map[string]any
				Expect(yaml.Unmarshal([]byte(manifestYAML), &manifest)).To(Succeed())
				metadata, ok := manifest["metadata"].(map[string]any)
				Expect(ok).To(BeTrue())
				metadata["name"] = "applied-" + fixtures.RandomSuffix()
				appliedManifest, marshalErr := yaml.Marshal(manifest)
				Expect(marshalErr).NotTo(HaveOccurred())
				applied, applyErr := client.Environment.ApplyYAML(ctx, fixture.spaceID, map[string]any{
					"yamlContent": string(appliedManifest),
				})
				Expect(applyErr).NotTo(HaveOccurred())
				appliedID := nestedString(applied.JSON, "", "environmentId", "environment_id")
				DeferCleanup(func(cleanupCtx SpecContext) {
					_, _ = client.Environment.DeleteWithForce(
						cleanupCtx, fixture.spaceID, appliedID, true,
					)
				})
				appliedCLI := runHookCLI(ctx,
					cliHookFixture{spaceID: fixture.spaceID, envID: appliedID},
					[]string{"get", "components", "--env", appliedID, "-o", "yaml"}, "")

				Expect(legacy.ExitCode).To(Equal(1))
				Expect(appliedCLI.Stdout).To(ContainSubstring("aftercreate-http-hook-0"))
			}, SpecTimeout(2*time.Minute))

		It("admin viewer non-member 与跨空间权限矩阵拒绝越权且输出脱敏",
			Label("us:06", "ac:s02"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				privateHookYAML := "" +
					`  - {name: private-hook, hookEvent: afterCreate, templateRef: http-hook, ` +
					`inputConfig: {url: "http://example.invalid/private", token: "hook-token-canary", ` +
					`operator: "hook-operator-canary", headers: [{key: Authorization, ` +
					`value: "Bearer hook-header-canary"}]}}`
				componentID := createCLIComponent(ctx, fixture, false, privateHookYAML)
				admin := runHookCLI(ctx, fixture, []string{"describe", "component", componentID}, "")
				adminSummary := runHookCLI(ctx, fixture,
					[]string{"update", "component", componentID},
					"displayName: adminUpdate\ninputConfig: {operator: plain-operator-visible}\nhooks: []\n")

				_, err := e2e.NewClient().Member.Add(ctx, fixture.spaceID, map[string]any{
					"userId": e2e.E2EViewerUserID, "userName": "E2E Viewer",
					"userEmail": "viewer@example.test", "role": "viewer",
					"scope": map[string]any{"type": "space"},
				})
				Expect(err).NotTo(HaveOccurred())
				viewerRead := runCLIAt(ctx, e2e.BaseURL(), e2e.ViewerToken(), fixture.spaceID,
					[]string{"describe", "component", componentID}, "")
				viewerWrite := runCLIAt(ctx, e2e.BaseURL(), e2e.ViewerToken(), fixture.spaceID,
					[]string{"update", "component", componentID}, "name: forbidden\nhooks: []\n")

				otherFixture := newCLIHookFixture(ctx)
				otherComponentID := createCLIComponent(ctx, otherFixture, false, "")
				crossRead := runCLIAt(ctx, e2e.BaseURL(), e2e.ViewerToken(), otherFixture.spaceID,
					[]string{"describe", "component", otherComponentID}, "")
				crossWrite := runCLIAt(ctx, e2e.BaseURL(), e2e.ViewerToken(), otherFixture.spaceID,
					[]string{"update", "component", otherComponentID}, "name: crossDenied\nhooks: []\n")

				nonMemberToken, err := middleware.GenerateAccessToken(e2e.E2EJWTConfig(), &bklogin.UserInfo{
					BkUID: "e2e-non-member", Username: "e2e-non-member",
				})
				Expect(err).NotTo(HaveOccurred())
				nonMemberRead := runCLIAt(ctx, e2e.BaseURL(), nonMemberToken, fixture.spaceID,
					[]string{"describe", "component", componentID}, "")
				nonMemberWrite := runCLIAt(ctx, e2e.BaseURL(), nonMemberToken, fixture.spaceID,
					[]string{"update", "component", componentID}, "name: nonMemberDenied\nhooks: []\n")
				rejectedState := runHookCLI(ctx, fixture,
					[]string{"describe", "component", componentID, "-o", "yaml"}, "")

				apiErrorServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"code":"INVALID_ARGUMENT","message":` +
						`"debug token=api-token-canary header=Bearer api-header-canary ` +
						`operator=api-hook-operator-canary nonHookOperator=plain-operator-visible"}`))
				}))
				DeferCleanup(apiErrorServer.Close)
				apiErrorDebug := runCLIAt(ctx, apiErrorServer.URL, e2e.AdminToken(), fixture.spaceID,
					[]string{"describe", "component", componentID}, "")

				failures := InterceptGomegaFailures(func() {
					Expect(admin.ExitCode).To(Equal(0), admin.Stderr)
					Expect(adminSummary.ExitCode).To(Equal(0), adminSummary.Stderr)
					Expect(viewerRead.ExitCode).To(Equal(0), viewerRead.Stderr)
					Expect(viewerWrite.ExitCode).To(Equal(1))
					Expect(crossRead.ExitCode).To(Equal(1))
					Expect(crossWrite.ExitCode).To(Equal(1))
					Expect(nonMemberRead.ExitCode).To(Equal(1))
					Expect(nonMemberWrite.ExitCode).To(Equal(1))
					Expect(rejectedState.Stdout).To(ContainSubstring("adminUpdate"))
					Expect(rejectedState.Stdout).NotTo(ContainSubstring("nonMemberDenied"))
					Expect(rejectedState.Stdout).NotTo(ContainSubstring("forbidden"))
					Expect(rejectedState.Stdout).To(ContainSubstring("plain-operator-visible"))
					Expect(apiErrorDebug.ExitCode).To(Equal(1))
					for _, result := range []CLIResult{
						admin, adminSummary, viewerRead, viewerWrite,
						crossRead, crossWrite, nonMemberRead, nonMemberWrite,
						rejectedState, apiErrorDebug,
					} {
						Expect(result.Stdout).NotTo(ContainSubstring(nonMemberToken))
						Expect(result.Stderr).NotTo(ContainSubstring(nonMemberToken))
						for _, canary := range []string{
							"hook-token-canary",
							"hook-header-canary",
							"hook-operator-canary",
							"api-token-canary",
							"api-header-canary",
							"api-hook-operator-canary",
						} {
							Expect(result.Stdout).NotTo(ContainSubstring(canary))
							Expect(result.Stderr).NotTo(ContainSubstring(canary))
						}
						Expect(result.BeforeSnapshot).To(Equal(result.AfterSnapshot))
						for path, artifact := range result.AfterSnapshot {
							if path == "resource.yaml" {
								continue
							}
							Expect(artifact.Content).NotTo(ContainSubstring("Bearer "))
							Expect(artifact.Content).NotTo(ContainSubstring("hook-operator-canary"))
						}
						Expect(result.WorkDir).NotTo(BeADirectory())
					}
					Expect(apiErrorDebug.Stderr).To(ContainSubstring("plain-operator-visible"))
				})
				Expect(failures).To(BeEmpty(), strings.Join(failures, "\n"))
			}, SpecTimeout(2*time.Minute))

		It("不存在模板只发送一次写请求并由后端拒绝且不创建组件",
			Label("us:01", "ac:011"), func(ctx SpecContext) {
				fixture := newCLIHookFixture(ctx)
				var requests atomic.Int32
				proxy := countingGatewayProxy(&requests, nil)
				DeferCleanup(proxy.Close)
				name := "noSuch" + fixtures.RandomSuffix()

				result := runCLIAt(ctx, proxy.URL, e2e.AdminToken(), fixture.spaceID,
					[]string{"create", "component"}, fmt.Sprintf(`
templateId: %s
name: %s
environmentId: %s
hooks:
  - name: invalid-template
    hookEvent: afterCreate
    templateRef: no-such-hook
    inputConfig: {token: "must-not-leak"}
`, fixture.templateID, name, fixture.envID))
				list := runHookCLI(ctx, fixture,
					[]string{"get", "components", "--env", fixture.envID, "-o", "json"}, "")

				Expect(requests.Load()).To(Equal(int32(1)))
				Expect(result.ExitCode).To(Equal(1))
				Expect(result.Stderr).To(ContainSubstring("no-such-hook"))
				Expect(result.Stderr).NotTo(ContainSubstring("must-not-leak"))
				Expect(list.Stdout).NotTo(ContainSubstring(name))
			}, SpecTimeout(2*time.Minute))
	})
}

func createCLIComponent(ctx SpecContext, fixture cliHookFixture, spaceScoped bool, hooks string) string {
	args := []string{"create", "component"}
	environment := "environmentId: " + fixture.envID + "\n"
	if spaceScoped {
		args = append(args, "--space-scoped")
		environment = ""
	}
	payload := fmt.Sprintf("templateId: %s\nname: hook%s\n%s", fixture.templateID, fixtures.RandomSuffix(), environment)
	if hooks != "" {
		payload += "hooks:\n" + hooks + "\n"
	}
	result := runHookCLI(ctx, fixture, args, payload)
	Expect(result.ExitCode).To(Equal(0), result.Stderr)
	componentID := cliComponentID(result.Stdout)
	Expect(componentID).NotTo(BeEmpty(), result.Stdout)
	client := e2e.NewClient()
	DeferCleanup(func(cleanupCtx SpecContext) {
		if spaceScoped {
			_, _ = client.Component.DeleteSpaceScopedComponent(cleanupCtx, fixture.spaceID, componentID)
		} else {
			_, _ = client.Component.DeleteInstance(cleanupCtx, componentID)
		}
	})
	return componentID
}

func runHookCLI(ctx context.Context, fixture cliHookFixture, args []string, payload string) CLIResult {
	return runCLIAt(ctx, e2e.BaseURL(), e2e.AdminToken(), fixture.spaceID, args, payload)
}

func runCLIAt(
	ctx context.Context,
	server, token, space string,
	args []string,
	payload string,
) CLIResult {
	var yamlPayload []byte
	if payload != "" {
		yamlPayload = []byte(payload)
	}
	result, err := RunCLI(ctx, CLIRequest{
		Server: server,
		Token:  token,
		Space:  space,
		Args:   args,
		YAML:   yamlPayload,
	})
	Expect(err).NotTo(HaveOccurred())
	return result
}

func cliComponentID(stdout string) string {
	match := componentIDPattern.FindStringSubmatch(stdout)
	if len(match) != 2 {
		return ""
	}
	return match[1]
}

func cliTaskID(stdout string) string {
	match := taskIDPattern.FindStringSubmatch(stdout)
	if len(match) != 2 {
		return ""
	}
	return match[1]
}

func taskStepKeys(payload map[string]any) []string {
	steps, _ := payload["steps"].([]any)
	keys := make([]string, 0, len(steps))
	for _, item := range steps {
		step, ok := item.(map[string]any)
		if !ok {
			continue
		}
		// Gateway UseProtoNames=true：步骤业务键在 stepId（编排侧 StepKey）。
		key := nestedString(step, "", "stepId", "step_id", "stepKey", "step_key")
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

func uniqueStrings(values []string) []string {
	unique := make(map[string]struct{}, len(values))
	for _, value := range values {
		unique[value] = struct{}{}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	return result
}

func nestedString(payload map[string]any, nested string, keys ...string) string {
	value := payload
	if candidate, ok := payload[nested].(map[string]any); ok {
		value = candidate
	}
	for _, key := range keys {
		if text, ok := value[key].(string); ok {
			return text
		}
	}
	return ""
}

func indentYAML(value, prefix string) string {
	lines := strings.Split(strings.TrimSuffix(value, "\n"), "\n")
	return prefix + strings.Join(lines, "\n"+prefix) + "\n"
}

func countingGatewayProxy(counter *atomic.Int32, fail func(*http.Request) bool) *httptest.Server {
	upstream, err := url.Parse(e2e.BaseURL())
	Expect(err).NotTo(HaveOccurred())
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if counter != nil {
			counter.Add(1)
		}
		if fail != nil && fail(r) {
			http.Error(w, "named dependency lifecycle-hook-templates unavailable", http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
}
