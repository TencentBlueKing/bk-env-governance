// Package scenario provides package functionality.
package scenario

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("scenario", Label("service:scenario"), Label("type:scenario"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("从模板创建环境", func() {
		It("继承模板中的组件与配置", func(ctx SpecContext) {
			TestST11_Environment_CreateFromTemplate_InheritsTemplate(t)
		})
	})

	When("克隆已有环境", func() {
		It("生成与源环境一致的配置副本", func(ctx SpecContext) {
			TestST13_Environment_Clone_MatchesSource(t)
		})
	})

	When("修改配置后重新部署", func() {
		It("部署结果体现新的配置值", func(ctx SpecContext) {
			TestST22_Config_Modify_Deploy_Verify(t)
		})
	})

	When("回滚配置并触发部署任务", func() {
		It("任务使用回滚后的配置版本", func(ctx SpecContext) {
			TestST24_Config_Rollback_DeployTask(t)
		})
	})
})
