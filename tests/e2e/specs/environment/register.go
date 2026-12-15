// Package environment provides package functionality.
package environment

import (
	"time"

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

	When("声明式应用环境", Label("story:136876468"), func() {
		It("支持 Gateway/CLI dry-run、保存、幂等、权限拒绝和 export round-trip",
			Label("us:01", "us:05", "us:06"), func(ctx SpecContext) {
				TestEnvironment_Apply_DryRunAndSave(t)
			})
		It("拒绝旧格式、超限清单和已删除 import 命令",
			Label("us:01", "us:06"), func(ctx SpecContext) {
				TestEnvironment_Apply_RejectsLegacyOversizeAndRemovedImport(t)
			})
		It("可选部署返回 delete 与 sync 任务 ID",
			Label("us:04"), func(ctx SpecContext) {
				TestEnvironment_Apply_DeployDeleteAndSync(t)
			}, SpecTimeout(5*time.Minute))
		It("空间已挂项目时 apply 写出 bcsProject，存量不一致或无关联空间则拒绝",
			Label("us:01"), func(ctx SpecContext) {
				TestEnvironment_Apply_BcsProject(t)
			})
	})

	When("空间环境模板", Label("story:140870857"), func() {
		It("支持模板管理、启停、只读预检、并发创建、用量保护和保存为模板", func(ctx SpecContext) {
			TestEnvironment_TemplateLifecycle(t)
		})
	})

	When("空间环境编号分配", Label("story:140388546"), func() {
		It("支持空间编号开关、号段管理、环境编号声明与约束校验", func(ctx SpecContext) {
			TestEnvironment_Numbering_SpaceConfigAndLifecycle(t)
		})
	})

	When("完整拆除环境", Label("story:136926743"), func() {
		It("支持空环境同步删、dry-run、有组件 Destroy、无 force 拒绝、权限拒绝与 CLI delete -f",
			Label("us:01", "us:02", "us:03", "us:05"), func(ctx SpecContext) {
				TestEnvironment_Destroy_Story136926743(t)
			}, SpecTimeout(5*time.Minute))
	})

	When("聚合查询环境组件输入输出值", Label("story:137024826"), func() {
		It("网关按环境返回含 inputConfig 与 outputValues 的组件实例并可翻页拉全",
			Label("type:scenario"), func(ctx SpecContext) {
				TestEnvironment_ComponentAggregation_Story137024826(t)
			}, SpecTimeout(5*time.Minute))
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

		It("任务重试成功后环境状态从 failed 恢复为 running", Label("story:140286124"), func(ctx SpecContext) {
			TestEnvironment_Callback_RetrySuccessUpdatesStatusToRunning(t)
		}, SpecTimeout(4*time.Minute))

		It("取消部署任务后环境状态收敛为 failed 且可发起销毁", Label("story:140286124"), func(ctx SpecContext) {
			TestEnvironment_Callback_CancelSyncMarksEnvironmentFailed(t)
		}, SpecTimeout(4*time.Minute))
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

		It("页面二次保存保留对公共组件的外部依赖", func(ctx SpecContext) {
			TestSaveCanvas_ExternalDependencyFidelity(t)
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

		It("未回填组件 ID 的重复提交按组件名更新而非重复创建", func(ctx SpecContext) {
			TestSaveCanvas_ResubmitWithoutComponentID_UpdatesInsteadOfDuplicating(t)
		})
	})

	When("组件生命周期 Hook", Label("story:136765505-existing-hooks"), func() {
		It("managed beforeCreate http-hook 成功触发", func(ctx SpecContext) {
			TestLifecycleHook_BeforeCreate_HTTP_Success(t)
		})

		It("managed beforeCreate 引用宿主输出字段被 SaveCanvas 拒绝", func(ctx SpecContext) {
			TestLifecycleHook_BeforeCreate_SelfReference_Rejected(t)
		})

		It("managed afterCreate http-hook 成功触发", func(ctx SpecContext) {
			TestLifecycleHook_AfterCreate_HTTP_Success(t)
		})

		It("afterUpdate 两个 Hook 按 orderIndex 串行执行", func(ctx SpecContext) {
			TestLifecycleHook_AfterUpdate_SerialByOrderIndex(t)
		})

		It("beforeUpdate + afterUpdate 混用按 前→宿主→后 顺序执行", func(ctx SpecContext) {
			TestLifecycleHook_BeforeAfterUpdate_Mixed_Order(t)
		})

		It("beforeDelete 执行成功后删除外部资源", func(ctx SpecContext) {
			TestLifecycleHook_BeforeDelete_Success(t)
		})

		It("afterDelete required=false 成功后 row_cleanup 清理组件行", func(ctx SpecContext) {
			TestLifecycleHook_AfterDelete_RequiredFalse_RowCleanup(t)
		})

		It("afterDelete required=true 失败保留组件行 status=deleted_with_hook_failure 并可再次部署恢复", func(ctx SpecContext) {
			TestLifecycleHook_AfterDelete_RequiredTrue_FailurePreservesRow(t)
		})

		It("required=true Hook 失败阻断宿主和后续 Hook", func(ctx SpecContext) {
			TestLifecycleHook_RequiredTrue_Failure_BlocksExecution(t)
		})

		It("required=false Hook 失败不中断后续执行", func(ctx SpecContext) {
			TestLifecycleHook_RequiredFalse_Failure_DoesNotBlock(t)
		})

		It("仅 Hook 配置变更触发 noop 宿主 step", func(ctx SpecContext) {
			TestLifecycleHook_HookOnlyChange_NoopHostStep(t)
		})

		It("imported 组件含 beforeDelete Hook 时不被 prune", func(ctx SpecContext) {
			TestLifecycleHook_Imported_BeforeDelete_NotPruned(t)
		})

		It("imported 组件含 afterDelete Hook 时走 noop delete → afterDelete → row_cleanup", func(ctx SpecContext) {
			TestLifecycleHook_Imported_AfterDelete_NotPruned(t)
		})

		It("manifest 导出导入 hooks round-trip 覆盖 6 个事件", func(ctx SpecContext) {
			TestLifecycleHook_Manifest_RoundTrip(t)
		})

		It("SaveCanvas 接受合法的 bksops-hook 配置", func(ctx SpecContext) {
			TestLifecycleHook_BKSops_SaveCanvas_Accepted(t)
		})

		It("bksops-hook 部署驱动标准运维任务至完成", func(ctx SpecContext) {
			TestLifecycleHook_BKSops_Deploy_Success(t)
		})

		It("bksops CreateTask 被限流后退避重试仍能完成发布", func(ctx SpecContext) {
			TestLifecycleHook_BKSops_Deploy_RecoversFromRateLimit(t)
		})

		It("bksops-hook 超时后再发布续跑原任务而不新建", func(ctx SpecContext) {
			TestLifecycleHook_BKSops_Redeploy_ResumesExistingTask(t)
		})
	})
})
