// Package boundary provides package functionality.
package boundary

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("boundary", Label("service:boundary"), Label("type:boundary"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("请求未显式传入分页参数", func() {
		It("使用默认分页边界", func(ctx SpecContext) {
			TestBoundary_Pagination_Defaults(t)
		})
	})

	When("创建空间时校验名称", func() {
		It("拒绝不符合命名边界的输入", func(ctx SpecContext) {
			TestBoundary_SpaceNameValidation(t)
		})
	})
})
