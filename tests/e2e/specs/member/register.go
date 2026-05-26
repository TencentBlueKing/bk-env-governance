// Package member provides package functionality.
package member

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("member", Label("service:member"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理空间成员", func() {
		It("可以添加、查询、更新和移除单个成员", func(ctx SpecContext) {
			TestMember_Add_Get_Update_Remove(t)
		})
	})

	When("空间存在多个成员", func() {
		It("列表返回已添加的成员", func(ctx SpecContext) {
			TestMember_Add_List(t)
		})
	})

	When("批量管理空间成员", func() {
		It("可以批量添加和移除成员", func(ctx SpecContext) {
			TestMember_Batch_Add_Remove(t)
		})
	})

	When("校验成员权限", func() {
		It("返回用户在空间内的权限判断结果", func(ctx SpecContext) {
			TestMember_CheckPermission(t)
		})
	})

	When("查询用户权限集合", func() {
		It("返回用户拥有的空间权限", func(ctx SpecContext) {
			TestMember_GetUserPermissions(t)
		})
	})

	When("查询用户所属空间", func() {
		It("返回用户有成员关系的空间列表", func(ctx SpecContext) {
			TestMember_ListUserSpaces(t)
		})
	})
})
