// Package audit provides package functionality.
package audit

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("audit", Label("service:audit"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理告警规则", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestAudit_AlertRule_CRUD(t)
		})
	})

	When("查询告警事件", func() {
		It("返回符合筛选条件的告警列表", func(ctx SpecContext) {
			TestAudit_Alert_List(t)
		})
	})

	When("查询审计日志", func() {
		It("返回操作记录和分页信息", func(ctx SpecContext) {
			TestAudit_LogQuery(t)
		})
	})
})
