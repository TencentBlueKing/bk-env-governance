// Package etcd provides package functionality.
package etcd

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("etcd", Label("service:etcd"), Label("type:dbm"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("通过 fake client 执行 etcd 组件动作", func() {
		It("可以完成创建、健康检查和删除生命周期", func(ctx SpecContext) {
			TestEtcd_ExecuteAction_Lifecycle_WithFakeClient(t)
		})
	})

	When("通过 fake client 创建 etcd 组件且参数不合法", func() {
		It("拒绝非法副本数", func(ctx SpecContext) {
			TestEtcd_ExecuteAction_Create_InvalidReplicas(t)
		})
	})

	When("通过 fake client 检查不健康的 etcd 实例", func() {
		It("健康检查返回异常状态", func(ctx SpecContext) {
			TestEtcd_ExecuteAction_HealthCheck_Unhealthy(t)
		})
	})
})
