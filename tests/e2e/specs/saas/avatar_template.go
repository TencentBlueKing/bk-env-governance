package saas

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	avatarTemplateTaskTimeout = 3 * time.Minute
	avatarFilePath            = "/data/game/game.env"
	avatarFileContent         = "PORT=2000\nREGION=test\n"
)

func verifyAvatarTemplateLifecycle(ctx SpecContext) {
	if e2e.WriteForbidden() || e2e.Config().BaseURL != "" {
		Skip("Avatar 模板实例化会提交真实平台任务，需使用注入 Mock 沙箱与 JOB 的隔离 E2E 环境")
	}
	sandboxMock, job := setup.CurrentMockSandboxServer(), setup.CurrentMockExtAPIServer()
	Expect(sandboxMock).NotTo(BeNil(), "本地套件应注入 Mock 沙箱")
	Expect(job).NotTo(BeNil(), "本地套件应注入 Mock JOB")

	api := e2e.NewClient()
	space, err := api.Space.Create(ctx, fixtures.NewSpacePayload())
	Expect(err).NotTo(HaveOccurred())
	spaceID := avatarTemplateString(avatarTemplateObject(space.JSON, "space"), "spaceId")
	DeferCleanup(func(ctx SpecContext) {
		_, err := api.Space.Delete(ctx, spaceID, true)
		Expect(err).NotTo(HaveOccurred())
	})

	// 网页 Cookie 登录触发平台托管用户令牌，供后台 binary-app 通过 JOB 发布脚本。
	_, err = e2e.NewCookieClient().Space.List(ctx, 1, 1)
	Expect(err).NotTo(HaveOccurred())

	// 服务就绪探针可能早于插件完成系统组件模板注册。
	Eventually(func(g Gomega) {
		result, err := api.Component.ListTemplates(ctx, "-", 1, 100)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(result.JSON["templates"]).To(ContainElements(
			HaveKeyWithValue("componentType", "sandbox"), HaveKeyWithValue("componentType", "binary_app"),
		))
	}, 30*time.Second, time.Second).Should(Succeed())

	t := testctx.New()
	saas := e2e.NewClient()
	saas.BaseURL = startSaaSServer(t, newSaaSConfig(t))
	name := "avatar-" + fixtures.RandomSuffix()
	initial := avatarTemplateBlueprint(name)

	By("从 Avatar 工作台新建模板，并在平台标准模板列表和详情中读取同一条记录")
	created := avatarTemplateData(saas.SaaS.CreateAvatarTemplate(ctx, spaceID, initial))
	templateID := avatarTemplateString(avatarTemplateObject(created, "template"), "templateId")
	var templateUsed bool
	DeferCleanup(func(ctx SpecContext) {
		// 平台禁止删除曾实例化过的模板；该模板随隔离套件的测试库回收。
		if !templateUsed {
			_, err := api.Environment.DeleteEnvironmentTemplate(ctx, spaceID, templateID, false)
			Expect(err).NotTo(HaveOccurred())
		}
	})
	expectAvatarBlueprint(avatarTemplateObject(created, "blueprint"), initial)

	list, err := api.Environment.ListTemplates(ctx, spaceID, url.Values{"keyword": {name}, "enabled": {"true"}})
	Expect(err).NotTo(HaveOccurred())
	Expect(list.JSON["templates"]).To(ConsistOf(HaveKeyWithValue("templateId", templateID)))
	detail, err := api.Environment.GetTemplate(ctx, spaceID, templateID)
	Expect(err).NotTo(HaveOccurred())
	platformTemplate := avatarTemplateObject(detail.JSON, "template")
	Expect(platformTemplate).To(HaveKeyWithValue("templateId", templateID))
	Expect(platformTemplate).To(HaveKeyWithValue("name", name))
	Expect(platformTemplate).To(HaveKeyWithValue("version", initial["version"]))
	Expect(platformTemplate).To(HaveKeyWithValue("componentCount", float64(2)))
	Expect(platformTemplate["variables"]).To(BeEmpty())
	originalYAML := avatarTemplateString(platformTemplate, "manifestYaml")

	By("通过 Avatar GET 反解平台模板，并直接提交编辑后的蓝图")
	// 先经标准接口写入，验证 Avatar GET 读取的是同一份平台数据。
	initial["description"] = "从平台标准视图修改"
	_, err = api.Environment.UpdateTemplate(ctx, spaceID, templateID, map[string]any{
		"description": initial["description"],
	})
	Expect(err).NotTo(HaveOccurred())
	loaded := avatarTemplateData(saas.SaaS.GetAvatarTemplate(ctx, spaceID, templateID))
	Expect(avatarTemplateObject(loaded, "template")).To(HaveKeyWithValue("templateId", templateID))
	edited := avatarTemplateObject(loaded, "blueprint")
	expectAvatarBlueprint(edited, initial)
	edited["displayName"] = "Avatar 编辑后的模板"
	edited["description"] = "从 Avatar 反向加载蓝图后编辑"
	edited["version"] = "1.0.1"
	avatarTemplateObject(edited, "sandbox")["cpu"] = float64(3)
	app := avatarTemplateObject(edited, "binaryApp")
	newStartScript := "echo " + name + "-edited-start"
	avatarTemplateObject(app, "scripts")["start"] = newStartScript

	updated := avatarTemplateData(saas.SaaS.UpdateAvatarTemplate(ctx, spaceID, templateID, edited))
	Expect(avatarTemplateObject(updated, "template")).To(HaveKeyWithValue("templateId", templateID))
	reopened := avatarTemplateData(saas.SaaS.GetAvatarTemplate(ctx, spaceID, templateID))
	Expect(avatarTemplateObject(reopened, "template")).To(HaveKeyWithValue("templateId", templateID))
	expectAvatarBlueprint(avatarTemplateObject(reopened, "blueprint"), edited)
	detail, err = api.Environment.GetTemplate(ctx, spaceID, templateID)
	Expect(err).NotTo(HaveOccurred())
	platformTemplate = avatarTemplateObject(detail.JSON, "template")
	Expect(platformTemplate).To(HaveKeyWithValue("displayName", edited["displayName"]))
	Expect(platformTemplate).To(HaveKeyWithValue("description", edited["description"]))
	Expect(platformTemplate).To(HaveKeyWithValue("version", edited["version"]))
	Expect(platformTemplate["manifestYaml"]).NotTo(Equal(originalYAML))

	By("拒绝通过 Avatar 覆盖标准视图新增的第二套沙箱，并保留原始编排")
	verifyAvatarTemplateAdditionalSandbox(ctx, api, saas, spaceID, templateID,
		avatarTemplateString(platformTemplate, "manifestYaml"))

	By("通过平台标准接口预检新版模板")
	payload := map[string]any{
		"name": "env-" + fixtures.RandomSuffix(), "templateId": templateID,
		"templateVersion": edited["version"], "dryRun": true, "deploy": true,
	}
	preview, err := api.Environment.CreateFromTemplate(ctx, spaceID, payload)
	Expect(err).NotTo(HaveOccurred())
	Expect(preview.JSON).To(HaveKeyWithValue("dryRun", true))
	Expect(avatarTemplateObject(preview.JSON, "summary")).To(HaveKeyWithValue("create", float64(2)))
	Expect(preview.JSON["renderedYaml"]).To(ContainSubstring(newStartScript))
	var rendered struct {
		Applications []struct {
			InputConfig map[string]any `yaml:"inputConfig"`
		} `yaml:"applications"`
	}
	Expect(yaml.Unmarshal([]byte(avatarTemplateString(preview.JSON, "renderedYaml")), &rendered)).To(Succeed())
	Expect(rendered.Applications).To(HaveLen(1))
	expectAvatarFileConfig(rendered.Applications[0].InputConfig)
	Expect(preview.JSON["environment"]).To(BeNil())
	Expect(preview.JSON["taskId"]).To(BeEmpty())
	detail, err = api.Environment.GetTemplate(ctx, spaceID, templateID)
	Expect(err).NotTo(HaveOccurred())
	Expect(detail.JSON["template"]).To(HaveKeyWithValue("usageCount", float64(0)), "预检不应消耗模板使用次数")

	By("复用平台 CreateEnvironmentFromTemplate 一键部署并等待任务及环境收敛")
	Eventually(func() string {
		return job.AuthAPIToken(e2e.E2EAdminUserID)
	}, 30*time.Second, time.Second).ShouldNot(BeEmpty(), "Cookie 登录应取得 Mock auth_api 的用户令牌")
	payload["dryRun"] = false
	instantiated, err := api.Environment.CreateFromTemplate(ctx, spaceID, payload)
	Expect(err).NotTo(HaveOccurred())
	env := avatarTemplateObject(instantiated.JSON, "environment")
	envID := avatarTemplateString(env, "environmentId")
	templateUsed = true
	DeferCleanup(cleanupAvatarTemplateEnvironment, api, spaceID, envID, NodeTimeout(4*time.Minute))
	Expect(env).To(HaveKeyWithValue("type", "template"))
	Expect(env).To(HaveKeyWithValue("templateId", templateID))
	Expect(env).To(HaveKeyWithValue("templateVersion", edited["version"]))
	Expect(instantiated.JSON["deployError"]).To(BeEmpty())
	taskID := avatarTemplateString(instantiated.JSON, "taskId")
	waitAvatarTemplateTask(ctx, api, taskID)

	Eventually(func(g Gomega) {
		result, err := api.Environment.Get(ctx, spaceID, envID)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(result.JSON["environment"]).To(HaveKeyWithValue("status", "running"))
	}, 30*time.Second, time.Second).Should(Succeed())

	detail, err = api.Environment.GetTemplate(ctx, spaceID, templateID)
	Expect(err).NotTo(HaveOccurred())
	Expect(detail.JSON["template"]).To(HaveKeyWithValue("usageCount", float64(1)), "平台应记录一次真实实例化")

	components, err := api.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 10)
	Expect(err).NotTo(HaveOccurred())
	Expect(components.JSON["instances"]).To(ConsistOf(
		HaveKeyWithValue("componentType", "sandbox"), HaveKeyWithValue("componentType", "binary_app"),
	))
	instances := components.JSON["instances"].([]any)
	byType := make(map[string]map[string]any, len(instances))
	for _, raw := range instances {
		instance := raw.(map[string]any)
		byType[avatarTemplateString(instance, "componentType")] = instance
	}
	sandbox := byType["sandbox"]
	sandboxInput := avatarTemplateObject(sandbox, "inputConfig")
	Expect(avatarTemplateObject(sandboxInput, "spec")).To(HaveKeyWithValue("cpu", float64(3)))
	Expect(sandboxInput).To(HaveKeyWithValue("image_update_policy", "reset"))
	Expect(sandboxInput["data_disks"]).To(ConsistOf(And(
		HaveKeyWithValue("name", "data"), HaveKeyWithValue("size", "10Gi"),
		HaveKeyWithValue("mount_path", "/data-1"),
	)))
	appInput := avatarTemplateObject(byType["binary_app"], "inputConfig")
	Expect(avatarTemplateObject(appInput, "package")).To(HaveKeyWithValue("source", "image"))
	Expect(avatarTemplateObject(appInput, "carrier")).To(HaveKeyWithValue("name", sandbox["name"]))
	expectAvatarFileConfig(appInput)

	jobs := job.JOBInstancesByPrefix("bkenv-" + taskID + "-")
	Expect(jobs).To(ContainElement(HaveField("Script", ContainSubstring(newStartScript))),
		"新版启动脚本应实际提交给 Mock JOB")
	Expect(jobs).To(ContainElement(And(
		HaveField("Kind", setup.MockJOBPush),
		HaveField("Files", HaveKeyWithValue("game.env.bkenv.tmp", avatarFileContent)),
	)), "应将配置文件正文提交给 Mock JOB")
	Expect(jobs).NotTo(ContainElement(HaveField("Kind", setup.MockJOBTransfer)), "镜像来源不应分发制品")
}

func verifyAvatarTemplateAdditionalSandbox(
	ctx SpecContext, api, saas *client.Client, spaceID, templateID, original string,
) {
	GinkgoHelper()
	var manifest map[string]any
	Expect(yaml.Unmarshal([]byte(original), &manifest)).To(Succeed())
	resources, ok := manifest["resources"].([]any)
	Expect(ok).To(BeTrue())
	Expect(resources).To(HaveLen(1))
	secondary := maps.Clone(resources[0].(map[string]any))
	secondary["name"] = "secondary_sandbox"
	manifest["resources"] = append(resources, secondary)
	protected, err := yaml.Marshal(manifest)
	Expect(err).NotTo(HaveOccurred())
	_, err = api.Environment.UpdateTemplate(ctx, spaceID, templateID, map[string]any{"manifestYaml": string(protected)})
	Expect(err).NotTo(HaveOccurred())

	response := avatarTemplateData(saas.SaaS.GetAvatarTemplate(ctx, spaceID, templateID))
	blueprint := avatarTemplateObject(response, "blueprint")
	Expect(blueprint["extraComponents"]).To(ContainElement("secondary_sandbox"))
	Expect(blueprint["unmappedWarnings"]).NotTo(BeEmpty())
	avatarTemplateObject(blueprint, "sandbox")["cpu"] = float64(4)
	rejected, err := saas.SaaS.UpdateAvatarTemplate(ctx, spaceID, templateID, blueprint)
	Expect(err).To(HaveOccurred())
	Expect(rejected).NotTo(BeNil())
	Expect(rejected.StatusCode).To(Equal(http.StatusBadRequest))

	detail, err := api.Environment.GetTemplate(ctx, spaceID, templateID)
	Expect(err).NotTo(HaveOccurred())
	Expect(detail.JSON["template"]).To(HaveKeyWithValue("manifestYaml", string(protected)))
	_, err = api.Environment.UpdateTemplate(ctx, spaceID, templateID, map[string]any{"manifestYaml": original})
	Expect(err).NotTo(HaveOccurred())
}

func expectAvatarFileConfig(input map[string]any) {
	GinkgoHelper()
	Expect(input["config_templates"]).To(ConsistOf(And(
		HaveKeyWithValue("path", avatarFilePath), HaveKeyWithValue("content", avatarFileContent),
	)))
}

func avatarTemplateBlueprint(name string) map[string]any {
	return map[string]any{
		"name": name, "displayName": "Avatar 环境模板", "version": "1.0.0",
		"description": "Avatar 模板端到端测试", "enabled": true,
		"sandbox": map[string]any{
			"replicas": float64(1), "cpu": float64(2), "memory": float64(4), "rootDiskSize": float64(30),
			"dataDisks": []any{map[string]any{"name": "data", "mountPath": "/data-1", "size": float64(10)}},
			"image":     "mirrors.tencent.com/tencentos/tencentos4-gnome:latest", "imageUpdatePolicy": "reset",
		},
		"binaryApp": map[string]any{
			// 镜像中的应用不会单独分发到宿主机路径。
			"packageSource": "image", "targetDir": "",
			"configFiles": []any{map[string]any{
				"targetPath": avatarFilePath,
				"content":    avatarFileContent,
			}},
			"scripts": map[string]any{
				"deploy": "echo avatar-deploy", "start": "echo avatar-start",
				"stop": "echo avatar-stop", "reload": "echo avatar-reload",
			},
		},
	}
}

func expectAvatarBlueprint(actual, expected map[string]any) {
	GinkgoHelper()
	for _, key := range []string{"name", "displayName", "version", "description", "enabled"} {
		Expect(actual).To(HaveKeyWithValue(key, expected[key]))
	}
	sandbox := avatarTemplateObject(actual, "sandbox")
	expectedSandbox := avatarTemplateObject(expected, "sandbox")
	for _, key := range []string{"replicas", "cpu", "memory", "rootDiskSize", "image", "imageUpdatePolicy"} {
		Expect(sandbox).To(HaveKeyWithValue(key, expectedSandbox[key]))
	}
	disks, ok := expectedSandbox["dataDisks"].([]any)
	Expect(ok).To(BeTrue(), "测试蓝图应包含 dataDisks")
	Expect(disks).To(HaveLen(1))
	disk := disks[0].(map[string]any)
	Expect(sandbox["dataDisks"]).To(ConsistOf(And(
		HaveKeyWithValue("name", disk["name"]), HaveKeyWithValue("size", disk["size"]),
		HaveKeyWithValue("mountPath", disk["mountPath"]),
	)))
	app := avatarTemplateObject(actual, "binaryApp")
	expectedApp := avatarTemplateObject(expected, "binaryApp")
	for _, key := range []string{"packageSource", "targetDir"} {
		Expect(app).To(HaveKeyWithValue(key, expectedApp[key]))
	}
	configuration := expectedApp["configFiles"].([]any)[0].(map[string]any)
	Expect(app["configFiles"]).To(ConsistOf(And(
		HaveKeyWithValue("targetPath", configuration["targetPath"]),
		HaveKeyWithValue("content", configuration["content"]),
	)))
	Expect(actual).NotTo(HaveKey("unmappedWarnings"))
	scripts := avatarTemplateObject(app, "scripts")
	for key, value := range avatarTemplateObject(expectedApp, "scripts") {
		Expect(scripts).To(HaveKeyWithValue(key, value))
	}
}

// avatarTemplateData 显式检查 SaaS 的 data 包装；公共客户端为方便调用会自动解包。
func avatarTemplateData(resp *client.Response, err error) map[string]any {
	GinkgoHelper()
	Expect(err).NotTo(HaveOccurred())
	Expect(resp.StatusCode).To(BeElementOf(http.StatusOK, http.StatusCreated))
	var envelope map[string]any
	Expect(json.Unmarshal(resp.Body, &envelope)).To(Succeed())
	return avatarTemplateObject(envelope, "data")
}

func avatarTemplateObject(parent map[string]any, key string) map[string]any {
	GinkgoHelper()
	obj, ok := parent[key].(map[string]any)
	Expect(ok).To(BeTrue(), "%s 应是对象: %#v", key, parent)
	return obj
}

func avatarTemplateString(parent map[string]any, key string) string {
	GinkgoHelper()
	value, _ := parent[key].(string)
	Expect(value).NotTo(BeEmpty(), "%s 应为非空字符串: %#v", key, parent)
	return value
}

func waitAvatarTemplateTask(ctx context.Context, api *client.Client, taskID string) {
	GinkgoHelper()
	var terminal any
	Eventually(func(g Gomega) {
		result, err := api.Task.Get(ctx, taskID)
		g.Expect(err).NotTo(HaveOccurred())
		terminal = result.JSON["task"]
		g.Expect(terminal).To(HaveKeyWithValue("status", BeElementOf("success", "failed", "canceled")))
	}, avatarTemplateTaskTimeout, time.Second).Should(Succeed(), "任务 %s 应结束", taskID)
	Expect(terminal).To(HaveKeyWithValue("status", "success"), "任务 %s 终态: %#v", taskID, terminal)
}

func cleanupAvatarTemplateEnvironment(ctx SpecContext, api *client.Client, spaceID, envID string) {
	var destroyed *client.Response
	Eventually(func() error {
		var err error
		destroyed, err = api.Environment.Destroy(ctx, spaceID, envID)
		return err
	}, 30*time.Second, time.Second).Should(Succeed(), "环境应允许拆除")
	if destroyed.JSON["deleted"] != true {
		waitAvatarTemplateTask(ctx, api, avatarTemplateString(destroyed.JSON, "taskId"))
	}
	Eventually(func(g Gomega) {
		result, err := api.Environment.Get(ctx, spaceID, envID)
		g.Expect(err).To(HaveOccurred())
		g.Expect(result).NotTo(BeNil())
		g.Expect(result.StatusCode).To(Equal(http.StatusNotFound))
	}, 20*time.Second, time.Second).Should(Succeed(), "拆除后环境应不可查")
}
