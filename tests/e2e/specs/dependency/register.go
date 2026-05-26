// Package dependency provides package functionality.
package dependency

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("dependency", Label("service:dependency"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("组件依赖形成一个 DAG", func() {
		It("可以解析依赖顺序和拓扑关系", func(ctx SpecContext) {
			TestDependency_DAG_Basic(t)
		})
	})
})
