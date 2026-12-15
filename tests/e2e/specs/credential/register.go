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

	When("创建凭据时不填显示名称", func() {
		It("可以成功创建", func(ctx SpecContext) {
			TestCredential_Create_WithoutDisplayName(t)
		})
	})

	When("创建凭据时输入不合法", func() {
		It("拒绝重复名称", func(ctx SpecContext) {
			TestCredential_Create_DuplicateName_Fails(t)
		})

		It("拒绝非法名称", func(ctx SpecContext) {
			TestCredential_Create_InvalidName_Fails(t)
		})

		It("拒绝同空间第二条 active rainbow 凭证", func(ctx SpecContext) {
			TestCredential_Create_Rainbow_DuplicateActive_Fails(t)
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

		It("拒绝启用导致 rainbow 单例冲突的凭证", func(ctx SpecContext) {
			TestCredential_Enable_Rainbow_DuplicateActive_Fails(t)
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

		It("支持按关键字筛选", func(ctx SpecContext) {
			TestCredential_List_KeywordFilter(t)
		})
	})

	When("使用 SM4 加密配置", func() {
		It("可以创建并解密校验凭证数据", func(ctx SpecContext) {
			TestCredential_SM4_CreateVerify(t)
		})
	})

	When("空间只读成员访问凭据", Label("type:security"), func() {
		It("可以查看凭据列表和详情", func(ctx SpecContext) {
			TestCredential_Viewer_CanList(t)
		})

		It("创建凭据时返回权限错误", func(ctx SpecContext) {
			TestCredential_Viewer_CannotCreate(t)
		})

		It("删除凭据时返回权限错误", func(ctx SpecContext) {
			TestCredential_Viewer_CannotDelete(t)
		})
	})

	When("读取凭据明文", Label("type:security"), func() {
		It("网关不暴露明文读取接口", func(ctx SpecContext) {
			TestCredential_DataRoute_NotExposed(t)
		})
	})
})
