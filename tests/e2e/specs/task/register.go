// Package task provides package functionality.
package task

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("task", Label("service:task"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理任务基础信息", func() {
		It("可以创建任务", func(ctx SpecContext) {
			TestTask_Create(t)
		})

		It("创建缺少必填字段时返回参数错误", func(ctx SpecContext) {
			TestTask_Create_MissingFields(t)
		})

		It("可以查询任务详情", func(ctx SpecContext) {
			TestTask_Get(t)
		})

		It("可以查询带步骤的任务详情", func(ctx SpecContext) {
			TestTask_GetWithSteps(t)
		})

		It("查询不存在任务时返回未找到", func(ctx SpecContext) {
			TestTask_Get_NotFound(t)
		})

		It("可以按空间与环境筛选任务列表", Label("story:140926626"), func(ctx SpecContext) {
			TestTask_ListBySpaceAndEnvironment(t)
		})
	})

	When("查看任务步骤", func() {
		It("可以列出任务步骤", func(ctx SpecContext) {
			TestTask_ListSteps(t)
		})

		It("可以查看已创建任务的步骤", func(ctx SpecContext) {
			TestTask_ListSteps_CreatedTask(t)
		})

		It("可以读取步骤日志", func(ctx SpecContext) {
			TestTask_GetStepLogs(t)
		})
	})

	When("控制任务生命周期", func() {
		It("可以启动任务", func(ctx SpecContext) {
			TestTask_Start(t)
		})

		It("启动不存在任务时返回未找到", func(ctx SpecContext) {
			TestTask_Start_NonExistent(t)
		})

		It("可以取消任务", func(ctx SpecContext) {
			TestTask_Cancel(t)
		})

		It("取消已取消任务时保持稳定响应", func(ctx SpecContext) {
			TestTask_Cancel_AlreadyCancelled(t)
		})

		It("可以暂停运行中任务", func(ctx SpecContext) {
			TestTask_Pause_Running(t)
		})

		It("暂停非运行中任务时返回状态约束错误", func(ctx SpecContext) {
			TestTask_Pause_NonRunning(t)
		})

		It("可以恢复已暂停任务", func(ctx SpecContext) {
			TestTask_Resume_Paused(t)
		})

		It("恢复非暂停任务时返回状态约束错误", func(ctx SpecContext) {
			TestTask_Resume_NonPaused(t)
		})

		It("可以重试失败任务", func(ctx SpecContext) {
			TestTask_Retry_Failed(t)
		})

		It("重试非失败任务时返回状态约束错误", func(ctx SpecContext) {
			TestTask_Retry_NonFailed(t)
		})

		It("可以回滚任务", func(ctx SpecContext) {
			TestTask_Rollback(t)
		})

		It("回滚不存在任务时返回未找到", func(ctx SpecContext) {
			TestTask_Rollback_NonExistent(t)
		})
	})

	When("任务触发环境部署", func() {
		It("可以部署单组件画布", func(ctx SpecContext) {
			TestTask_EnvironmentDeploy_SingleComponent(t)
		})

		It("可以部署带依赖的画布", func(ctx SpecContext) {
			TestTask_EnvironmentDeploy_WithDependencies(t)
		})

		It("可以记录部署任务步骤", func(ctx SpecContext) {
			TestTask_EnvironmentDeploy_TaskSteps(t)
		})

		It("空画布部署返回可预期结果", func(ctx SpecContext) {
			TestTask_EnvironmentDeploy_EmptyCanvas(t)
		})
	})

	When("任务调用插件", func() {
		It("启动任务时会调用插件", func(ctx SpecContext) {
			TestTask_Start_InvokesPlugin(t)
		})

		It("可以列出插件", func(ctx SpecContext) {
			TestTask_PluginList(t)
		})

		It("可以执行插件健康检查动作", func(ctx SpecContext) {
			TestTask_PluginExecute_HealthCheck(t)
		})
	})

	When("环境有序发布", Label("story:140839366"), func() {
		It("按请求顺序串行执行同一组件的多个动作，步骤时间不重叠", func(ctx SpecContext) {
			TestOrderedDeploySerial(t)
		})

		It("失败即停，在原任务重试失败步骤后继续且不重跑成功步骤", func(ctx SpecContext) {
			TestOrderedDeployFailureAndRetry(t)
		})

		It("普通发布、有序发布和组件旁路动作在同一环境互斥", func(ctx SpecContext) {
			TestOrderedDeployMutualExclusion(t)
		})
	})
})
