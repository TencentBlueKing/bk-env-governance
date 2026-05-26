// Package component provides package functionality.
package component

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("component", Label("service:component"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理组件实例", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestComponentInstance_CRUD(t)
		})

		It("可以使用完整参数创建实例", func(ctx SpecContext) {
			TestComponentInstance_Create_Full(t)
		})
	})

	When("使用尚未发布的模板创建组件实例", func() {
		It("拒绝创建组件实例", func(ctx SpecContext) {
			TestComponentInstance_CreateWithUnpublishedTemplate(t)
		})
	})

	When("查询声明了依赖关系的组件实例", func() {
		It("在查询和列表接口中返回依赖信息", func(ctx SpecContext) {
			TestComponentInstance_Dependencies_ReturnedInGetAndList(t)
		})
	})

	When("查询没有依赖关系的组件实例", func() {
		It("返回空依赖数组", func(ctx SpecContext) {
			TestComponentInstance_NoDependencies_EmptyArray(t)
		})
	})

	When("访问不存在的组件实例", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestComponentInstance_Get_NotFound(t)
		})

		It("健康检查返回未找到", func(ctx SpecContext) {
			TestComponentInstance_HealthCheck_NotFound(t)
		})
	})

	When("调用共享组件接口", func() {
		It("创建接口返回占位响应", func(ctx SpecContext) {
			TestComponentShared_Create_ReturnsStubPayload(t)
		})

		It("列表接口返回占位响应", func(ctx SpecContext) {
			TestComponentShared_List_ReturnsStubPayload(t)
		})
	})

	When("管理组件模板", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestComponentTemplate_CRUD(t)
		})

		It("可以注册模板", func(ctx SpecContext) {
			TestComponentTemplate_Register(t)
		})

		It("可以完成状态流转", func(ctx SpecContext) {
			TestComponentTemplate_StatusTransition(t)
		})
	})

	When("创建组件模板时输入不合法", func() {
		It("拒绝创建模板", func(ctx SpecContext) {
			TestComponentTemplate_Create_InvalidInput(t)
		})
	})

	When("查询不存在的组件模板", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestComponentTemplate_Get_NotFound(t)
		})
	})

	When("管理 BCS 托管集群组件", Label("type:cluster"), func() {
		It("当前开源测试套件默认跳过该场景", func(ctx SpecContext) {
			TestClusterManaged_FullLifecycle(t)
		})
	})

})
