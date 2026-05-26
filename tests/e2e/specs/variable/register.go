// Package variable provides package functionality.
package variable

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("variable", Label("service:variable"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理变量", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestVariable_CRUD_Basic(t)
		})

		It("可以批量创建变量", func(ctx SpecContext) {
			TestVariable_BatchCreate(t)
		})
	})

	When("创建变量时 key 不合法", func() {
		It("拒绝重复 key", func(ctx SpecContext) {
			TestVariable_Create_DuplicateKey_Fails(t)
		})

		It("拒绝非法 key", func(ctx SpecContext) {
			TestVariable_Create_InvalidKey_Fails(t)
		})
	})

	When("导入导出变量", func() {
		It("可以导出变量并重新导入", func(ctx SpecContext) {
			TestVariable_ExportImport(t)
		})
	})

	When("查询不存在的变量", func() {
		It("返回未找到", func(ctx SpecContext) {
			TestVariable_Get_NotFound(t)
		})
	})

	When("变量发生版本变更", func() {
		It("可以查询历史并回滚", func(ctx SpecContext) {
			TestVariable_HistoryAndRollback(t)
		})
	})

	When("列表查询变量", func() {
		It("支持分页", func(ctx SpecContext) {
			TestVariable_List_Pagination(t)
		})

		It("支持按作用域和类型筛选", func(ctx SpecContext) {
			TestVariable_List_ScopeAndTypeFilter(t)
		})
	})

	When("变量参与模板渲染", func() {
		It("可以解析空间级变量", func(ctx SpecContext) {
			TestVariable_Resolve_SpaceOnly(t)
		})

		It("可以渲染模板中的变量引用", func(ctx SpecContext) {
			TestVariable_RenderTemplate(t)
		})
	})

	When("变量类型为密钥", Label("type:security"), func() {
		It("默认脱敏并按需明文展示", func(ctx SpecContext) {
			TestVariable_SecretValue_MaskedAndReveal(t)
		})
	})
})
