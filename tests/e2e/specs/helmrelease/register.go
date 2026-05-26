// Package helmrelease provides package functionality.
package helmrelease

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("helmrelease", Label("service:helmrelease"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理 HelmRelease 实例", func() {
		It("可以完成创建、查询、状态流转和删除生命周期", func(ctx SpecContext) {
			TestHelmRelease_Lifecycle(t)
		})
	})

	When("创建参数缺少必填字段", func() {
		It("拒绝创建并返回参数错误", func(ctx SpecContext) {
			TestHelmRelease_Create_MissingRequiredFields(t)
		})
	})

	When("实例状态需要异步轮询", func() {
		It("最终观察到预期状态", func(ctx SpecContext) {
			TestHelmRelease_AsyncPolling(t)
		})
	})

	When("HelmRelease 实例进入失败终态", func() {
		It("返回失败阶段和错误信息", func(ctx SpecContext) {
			TestHelmRelease_TerminalPhaseFailed(t)
		})
	})
})
