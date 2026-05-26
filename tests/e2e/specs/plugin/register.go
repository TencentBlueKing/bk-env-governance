// Package plugin provides package functionality.
package plugin

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("plugin", Label("service:plugin"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理插件定义", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestPlugin_CRUD(t)
		})

		It("查询能力时返回插件能力信息", func(ctx SpecContext) {
			TestPlugin_GetCapabilities(t)
		})
	})

	When("注册插件定义时输入不合法", func() {
		It("拒绝重复名称", func(ctx SpecContext) {
			TestPlugin_Register_DuplicateName(t)
		})

		It("拒绝缺少名称", func(ctx SpecContext) {
			TestPlugin_Register_MissingName(t)
		})
	})

	When("访问不存在的插件定义", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestPlugin_Get_NotFound(t)
		})

		It("更新插件返回未找到", func(ctx SpecContext) {
			TestPlugin_Update_NotFound(t)
		})

		It("删除插件返回未找到", func(ctx SpecContext) {
			TestPlugin_Delete_NotFound(t)
		})
	})

	When("切换插件状态", func() {
		It("重复启用已启用插件时返回稳定结果", func(ctx SpecContext) {
			TestPlugin_Enable_AlreadyEnabled(t)
		})

		It("重复停用已停用插件时返回稳定结果", func(ctx SpecContext) {
			TestPlugin_Disable_AlreadyDisabled(t)
		})
	})

	When("执行插件动作", func() {
		It("可以执行插件动作", func(ctx SpecContext) {
			TestPlugin_Execute(t)
		})

		It("插件不存在时返回未找到", func(ctx SpecContext) {
			TestPlugin_Execute_PluginNotFound(t)
		})

		It("插件被停用时拒绝执行", func(ctx SpecContext) {
			TestPlugin_Execute_PluginDisabled(t)
		})

		It("没有健康实例时拒绝执行", func(ctx SpecContext) {
			TestPlugin_Execute_NoHealthyInstance(t)
		})

		It("缺少动作名时返回参数错误", func(ctx SpecContext) {
			TestPlugin_Execute_MissingAction(t)
		})
	})

	When("检查插件健康状态", func() {
		It("可以检查健康插件", func(ctx SpecContext) {
			TestPlugin_CheckHealth(t)
		})

		It("没有实例时返回无健康实例", func(ctx SpecContext) {
			TestPlugin_CheckHealth_NoInstances(t)
		})
	})

	When("插件实例上报心跳", func() {
		It("更新实例健康状态", func(ctx SpecContext) {
			TestPlugin_Heartbeat_Success(t)
		})

		It("插件不存在时心跳返回未找到", func(ctx SpecContext) {
			TestPlugin_Heartbeat_PluginNotFound(t)
		})
	})

	When("管理插件实例", func() {
		It("可以完成注册、查询和注销生命周期", func(ctx SpecContext) {
			TestPluginInstance_Lifecycle(t)
		})

		It("可以注册多个实例", func(ctx SpecContext) {
			TestPluginInstance_Register_MultipleInstances(t)
		})

		It("插件不存在时拒绝注册实例", func(ctx SpecContext) {
			TestPluginInstance_Register_PluginNotFound(t)
		})

		It("注销不存在实例时返回未找到", func(ctx SpecContext) {
			TestPluginInstance_Deregister_NotFound(t)
		})

		It("没有实例时列表为空", func(ctx SpecContext) {
			TestPluginInstance_ListInstances_Empty(t)
		})
	})

	When("通过网关查询公共资源", func() {
		It("返回国家列表", func(ctx SpecContext) {
			TestPluginResource_CommonCountries_Gateway(t)
		})

		It("返回中国省份列表", func(ctx SpecContext) {
			TestPluginResource_CommonProvinces_China_Gateway(t)
		})

		It("非中国条件下返回省份列表", func(ctx SpecContext) {
			TestPluginResource_CommonProvinces_NonChina_Gateway(t)
		})

		It("返回运营商列表", func(ctx SpecContext) {
			TestPluginResource_CommonISPs_Gateway(t)
		})
	})

	When("通过网关查询 CMDB 资源", func() {
		It("未配置 CMDB 时返回服务不可用", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessGroups_ServiceUnavailable_WhenCMDBNotConfigured(t)
		})

		It("返回业务集群分组", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessGroups_Gateway_ExternalOK(t)
		})

		It("返回业务部门", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessDepartments_Gateway_ExternalOK(t)
		})

		It("返回运营产品", func(ctx SpecContext) {
			TestPluginResource_CmdbOperationProducts_Gateway_ExternalOK(t)
		})

		It("返回一级业务", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK(t)
		})

		It("无筛选条件时返回一级业务", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessLevel1_Gateway_ExternalOK_NoFilter(t)
		})

		It("返回二级业务", func(ctx SpecContext) {
			TestPluginResource_CmdbBusinessLevel2_Gateway_ExternalOK(t)
		})
	})
})
