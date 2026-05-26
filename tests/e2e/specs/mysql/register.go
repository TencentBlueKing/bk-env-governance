// Package mysql provides package functionality.
package mysql

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("mysql", Label("service:mysql"), Label("type:dbm"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("通过 fake client 执行 MySQL 组件生命周期", func() {
		It("可以创建、健康检查并删除实例", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Lifecycle_WithFakeClient(t)
		})
	})

	When("通过 fake client 使用自定义端口创建 MySQL 实例", func() {
		It("按自定义端口创建实例", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Create_CustomPort(t)
		})
	})

	When("通过 fake client 创建 MySQL 实例且参数不合法", func() {
		It("拒绝非法名称", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Create_InvalidName(t)
		})

		It("拒绝缺少必填字段", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Create_MissingRequiredFields(t)
		})
	})

	When("集群中存在未托管 MySQL 资源", func() {
		It("拒绝创建同名资源", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Create_UnmanagedExistingResource_Rejected(t)
		})

		It("删除动作跳过未托管资源", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Delete_UnmanagedResource_Skipped(t)
		})
	})

	When("重复执行删除动作", func() {
		It("保持幂等成功", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_Delete_Idempotent(t)
		})
	})

	When("实例健康检查失败", func() {
		It("返回不健康状态", func(ctx SpecContext) {
			TestMySQL_ExecuteAction_HealthCheck_Unhealthy(t)
		})
	})
})
