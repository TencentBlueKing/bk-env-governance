// Package credential provides package functionality.
package credential

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("credential", Label("service:credential"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理凭据", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestCredential_CRUD_Basic(t)
		})
	})

	When("创建凭据时输入不合法", func() {
		It("拒绝重复名称", func(ctx SpecContext) {
			TestCredential_Create_DuplicateName_Fails(t)
		})

		It("拒绝非法名称", func(ctx SpecContext) {
			TestCredential_Create_InvalidName_Fails(t)
		})
	})

	When("跨空间访问凭据", Label("type:security"), func() {
		It("查询其他空间凭据时返回未找到", func(ctx SpecContext) {
			TestCredential_CrossSpace_Get_ReturnsNotFound(t)
		})

		It("更新其他空间凭据时返回未找到", func(ctx SpecContext) {
			TestCredential_CrossSpace_Update_ReturnsNotFound(t)
		})

		It("删除其他空间凭据时返回未找到", func(ctx SpecContext) {
			TestCredential_CrossSpace_Delete_ReturnsNotFound(t)
		})

		It("启用其他空间凭据时返回未找到", func(ctx SpecContext) {
			TestCredential_CrossSpace_Enable_ReturnsNotFound(t)
		})

		It("停用其他空间凭据时返回未找到", func(ctx SpecContext) {
			TestCredential_CrossSpace_Disable_ReturnsNotFound(t)
		})
	})

	When("切换凭据状态", func() {
		It("可以启用和停用凭据", func(ctx SpecContext) {
			TestCredential_Enable_Disable(t)
		})
	})

	When("查询不存在的凭据", func() {
		It("返回未找到", func(ctx SpecContext) {
			TestCredential_Get_NotFound(t)
		})
	})

	When("查询凭据类型", func() {
		It("返回支持的凭据类型列表", func(ctx SpecContext) {
			TestCredential_ListCredentialTypes(t)
		})
	})

	When("列表查询凭据", func() {
		It("支持分页", func(ctx SpecContext) {
			TestCredential_List_Pagination(t)
		})

		It("支持按类型和状态筛选", func(ctx SpecContext) {
			TestCredential_List_TypeAndStatusFilter(t)
		})
	})
})
