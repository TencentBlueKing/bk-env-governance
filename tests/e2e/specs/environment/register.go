// Package environment provides package functionality.
package environment

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("environment", Label("service:environment"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理环境基础信息", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestEnvironment_CRUD(t)
		})

		It("可以创建环境并在列表中查询到", func(ctx SpecContext) {
			TestEnvironment_Create_List(t)
		})

		It("创建非法输入时返回参数错误", func(ctx SpecContext) {
			TestEnvironment_Create_InvalidInput(t)
		})

		It("查询不存在环境时返回未找到", func(ctx SpecContext) {
			TestEnvironment_Get_NotFound(t)
		})

		It("兼容 createdBy 为空的环境详情", func(ctx SpecContext) {
			TestEnvironment_Get_EmptyCreatedBy(t)
		})

		It("列表查询支持分页", func(ctx SpecContext) {
			TestEnvironment_List_Pagination(t)
		})

		It("自动生成组件引用名", func(ctx SpecContext) {
			TestEnvironment_ComponentRef_AutoGenerate(t)
		})
	})

	When("环境状态流转", func() {
		It("可以完成生命周期流转", func(ctx SpecContext) {
			TestEnvironment_Lifecycle(t)
		})

		It("可以归档环境", func(ctx SpecContext) {
			TestEnvironment_Archive_Success(t)
		})

		It("未归档环境执行取消归档时返回约束结果", func(ctx SpecContext) {
			TestEnvironment_Unarchive_NotArchived(t)
		})

		It("可以验证状态流转", func(ctx SpecContext) {
			TestEnvironment_StatusTransitions(t)
		})

		It("删除时遵守状态约束", func(ctx SpecContext) {
			TestEnvironment_Delete_StateConstraints(t)
		})

		It("归档状态下更新返回约束结果", func(ctx SpecContext) {
			TestEnvironment_Update_ArchivedConstraint(t)
		})
	})

	When("部署环境", func() {
		It("可以触发部署", func(ctx SpecContext) {
			TestEnvironment_Deploy(t)
		})

		It("部署时会裁剪失败组件", func(ctx SpecContext) {
			TestEnvironment_Deploy_PruneFailedComponent(t)
		})
	})

	When("重建环境", func() {
		It("未部署环境触发重建时返回状态约束错误", func(ctx SpecContext) {
			TestEnvironment_Rebuild_StateConstraint_Undeployed(t)
		})

		It("非法状态触发重建时返回状态约束错误", func(ctx SpecContext) {
			TestEnvironment_Rebuild_StateConstraint_InvalidStates(t)
		})

		It("可以完成完整重建流程", func(ctx SpecContext) {
			TestEnvironment_Rebuild_FullFlow(t)
		})

		It("重建过程中追踪活跃任务", func(ctx SpecContext) {
			TestEnvironment_Rebuild_ActiveTasksTracking(t)
		})

		It("重建过程中状态按预期变化", func(ctx SpecContext) {
			TestEnvironment_Rebuild_StatusTransitions(t)
		})
	})

	When("接收任务回调", func() {
		It("初始部署回调后环境进入运行中", func(ctx SpecContext) {
			TestEnvironment_Callback_InitialDeployToRunning(t)
		})

		It("停止流程回调后更新环境状态", func(ctx SpecContext) {
			TestEnvironment_Callback_StopFlow(t)
		})

		It("回调过程中追踪活跃任务", func(ctx SpecContext) {
			TestEnvironment_Callback_ActiveTasksTracking(t)
		})

		It("保持任务与环境状态一致", func(ctx SpecContext) {
			TestEnvironment_Callback_StatusConsistency(t)
		})
	})

	When("保存环境画布", func() {
		It("允许空画布", func(ctx SpecContext) {
			TestSaveCanvas_EmptyCanvas(t)
		})

		It("可以创建组件节点", func(ctx SpecContext) {
			TestSaveCanvas_CreateComponents(t)
		})

		It("可以保存带依赖关系的组件", func(ctx SpecContext) {
			TestSaveCanvas_WithDependencies(t)
		})

		It("拒绝非法空间 ID", func(ctx SpecContext) {
			TestSaveCanvas_InvalidSpaceID(t)
		})

		It("拒绝非法环境 ID", func(ctx SpecContext) {
			TestSaveCanvas_InvalidEnvironmentID(t)
		})

		It("拒绝不存在的模板", func(ctx SpecContext) {
			TestSaveCanvas_TemplateNotFound(t)
		})
	})

	When("保存存在依赖拓扑问题的环境画布", func() {
		It("拒绝环形依赖", func(ctx SpecContext) {
			TestSaveCanvas_CyclicDependency(t)
		})

		It("拒绝自依赖", func(ctx SpecContext) {
			TestSaveCanvas_SelfDependency(t)
		})

		It("支持菱形依赖", func(ctx SpecContext) {
			TestSaveCanvas_DiamondDependency(t)
		})

		It("拒绝多节点循环依赖", func(ctx SpecContext) {
			TestSaveCanvas_MultiNodeCycle(t)
		})
	})

	When("保存引用变量的环境画布", func() {
		It("接受合法变量引用", func(ctx SpecContext) {
			TestSaveCanvas_ValidVariableReferences(t)
		})

		It("拒绝未声明变量引用", func(ctx SpecContext) {
			TestSaveCanvas_UndeclaredVariableReference(t)
		})

		It("接受内置变量引用", func(ctx SpecContext) {
			TestSaveCanvas_BuiltinVariableReferences(t)
		})

		It("接受内置变量和声明变量混合引用", func(ctx SpecContext) {
			TestSaveCanvas_MixedBuiltinAndDeclaredReferences(t)
		})

		It("接受嵌套配置变量引用", func(ctx SpecContext) {
			TestSaveCanvas_NestedConfigVariableReferences(t)
		})

		It("拒绝嵌套配置中的未声明变量", func(ctx SpecContext) {
			TestSaveCanvas_NestedConfigUndeclaredReference(t)
		})

		It("允许无配置且无依赖的组件", func(ctx SpecContext) {
			TestSaveCanvas_NoConfigNoDependencies(t)
		})

		It("允许模板无变量时保存普通配置", func(ctx SpecContext) {
			TestSaveCanvas_ConfigWithoutTemplateVariables(t)
		})

		It("拒绝部分组件引用非法变量", func(ctx SpecContext) {
			TestSaveCanvas_MultipleComponentsPartiallyInvalidRefs(t)
		})

		It("拒绝重复组件引用名", func(ctx SpecContext) {
			TestSaveCanvas_DuplicateComponentRef(t)
		})

		It("拒绝缺少必填输入配置", func(ctx SpecContext) {
			TestSaveCanvas_MissingRequiredInputConfig(t)
		})
	})
})
