// Package saas 提供 UI 专属后端（saas-server）的端到端冒烟测试。
package saas

import (
	"time"

	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("saas-server", Label("service:saas"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("saas-server 启动并指向平台网关", func() {
		It("健康检查、元数据接口与前端路由回退正常返回", func(ctx SpecContext) {
			TestSaaS_HealthMetaAndSPAFallback(t)
		})
	})

	When("浏览器经 saas-server 访问 /api/*", func() {
		It("读写请求透传到平台网关并保留用户身份", func(ctx SpecContext) {
			TestSaaS_APIProxyPassthrough(t)
		})
	})

	When("saas-server 开启 CSRF 校验", func() {
		It("写请求须携带与 Cookie 一致的令牌请求头才能到达平台", func(ctx SpecContext) {
			TestSaaS_CSRFTokenRequiredForWrites(t)
		})
	})

	When("SaaS 业务接口经平台校验空间权限", func() {
		It("正确解析平台网关返回并区分允许与拒绝", func(ctx SpecContext) {
			TestSaaS_PermissionCheckerAgainstGateway(t)
		})
	})
	It("Avatar 选版依次保存两个组件草稿，按版本建单并确认实际发布版本", Label("story:140929745"), func() {
		TestAvatarRelease(t, false)
	})
	It("Avatar 镜像构建先更新私有镜像沙箱，再更新游戏组件并确认生效", Label("story:140929745"), func() {
		TestAvatarRelease(t, true)
	})

	When("Avatar 工作台编排空间环境模板", Label("type:scenario", "feature:avatar-template", "story:140929548"), func() {
		It("与标准平台共享同一模板，并用编辑后的蓝图一键部署", verifyAvatarTemplateLifecycle,
			SpecTimeout(6*time.Minute))
	})
})
