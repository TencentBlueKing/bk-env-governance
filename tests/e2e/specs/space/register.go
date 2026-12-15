// Package space provides package functionality.
package space

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("space", Label("service:space"), func() {
	var (
		c *client.Client
		t testctx.T
	)

	BeforeEach(func() {
		c = e2e.NewClient()
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("用户已经创建了一个空间", Label("type:scenario"), func() {
		var spaceID string

		BeforeEach(func(ctx SpecContext) {
			createResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())

			space := spaceJSONMap(createResp.JSON, "space")
			spaceID = spaceJSONString(space, "spaceId")

			DeferCleanup(func(ctx SpecContext) {
				_, _ = c.Space.Delete(ctx, spaceID, true)
			})
		})

		It("可以查询、更新、列表和删除该空间", func(ctx SpecContext) {
			getResp, err := c.Space.Get(ctx, spaceID)
			Expect(err).NotTo(HaveOccurred())
			Expect(getResp.JSON).NotTo(BeNil())

			updateResp, err := c.Space.Update(ctx, spaceID, map[string]interface{}{
				"displayName": "E2E Space Updated",
				"description": "Updated by e2e",
			})
			Expect(err).NotTo(HaveOccurred())

			updated := spaceJSONMap(updateResp.JSON, "space")
			Expect(spaceJSONString(updated, "displayName")).To(Equal("E2E Space Updated"))

			listResp, err := c.Space.List(ctx, 1, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(listResp.JSON).NotTo(BeNil())

			_, err = c.Space.Delete(ctx, spaceID, true)
			Expect(err).NotTo(HaveOccurred())
		}, SpecTimeout(10*time.Second))
	})

	When("创建空间时校验输入", Label("type:boundary"), func() {
		It("拒绝重复名称", func(ctx SpecContext) {
			TestSpace_Create_DuplicateName(t)
		})

		It("拒绝非法名称", func(ctx SpecContext) {
			TestSpace_Create_InvalidName(t)
		})

		It("拒绝过短名称", func(ctx SpecContext) {
			TestSpace_Create_TooShortName(t)
		})

		It("拒绝过长名称", func(ctx SpecContext) {
			TestSpace_Create_TooLongName(t)
		})

		It("接受最大长度名称", func(ctx SpecContext) {
			TestSpace_Create_MaxLengthName(t)
		})

		It("拒绝缺少名称", func(ctx SpecContext) {
			TestSpace_Create_MissingName(t)
		})

		It("拒绝缺少负责人", func(ctx SpecContext) {
			TestSpace_Create_MissingOwner(t)
		})

		It("允许空标签", func(ctx SpecContext) {
			TestSpace_Create_EmptyLabels(t)
		})

		It("允许携带标签", func(ctx SpecContext) {
			TestSpace_Create_WithLabels(t)
		})

		It("允许展示名包含特殊字符", func(ctx SpecContext) {
			TestSpace_Create_SpecialCharsInDisplayName(t)
		})

		It("允许描述包含 Unicode 字符", func(ctx SpecContext) {
			TestSpace_Create_UnicodeInDescription(t)
		})

		It("允许长描述", func(ctx SpecContext) {
			TestSpace_Create_LongDescription(t)
		})
	})

	When("并发创建空间", func() {
		It("保持名称唯一性约束", func(ctx SpecContext) {
			TestSpace_ConcurrentCreate(t)
		})
	})

	When("查询空间列表", func() {
		It("支持分页", func(ctx SpecContext) {
			TestSpace_List_Pagination(t)
		})

		It("没有数据时返回空列表", func(ctx SpecContext) {
			TestSpace_List_Empty(t)
		})

		It("支持按负责人筛选", func(ctx SpecContext) {
			TestSpace_List_FilterByOwner(t)
		})

		It("支持按状态筛选", func(ctx SpecContext) {
			TestSpace_List_FilterByStatus(t)
		})

		It("支持按禁用状态筛选", func(ctx SpecContext) {
			TestSpace_List_FilterByDisabled(t)
		})

		It("支持按名称等值筛选", func(ctx SpecContext) {
			TestSpace_List_FilterByName(t)
		})

		It("支持组合筛选", func(ctx SpecContext) {
			TestSpace_List_CombinedFilters(t)
		})

		It("支持按名称排序", func(ctx SpecContext) {
			TestSpace_List_SortByName(t)
		})

		It("支持按创建时间升序排序", func(ctx SpecContext) {
			TestSpace_List_SortByCreatedAtAsc(t)
		})

		It("支持按创建时间降序排序", func(ctx SpecContext) {
			TestSpace_List_SortByCreatedAtDesc(t)
		})
	})

	When("访问不存在的空间", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestSpace_Get_NotFound(t)
		})

		It("更新返回未找到", func(ctx SpecContext) {
			TestSpace_Update_NotFound(t)
		})

		It("删除返回未找到", func(ctx SpecContext) {
			TestSpace_Delete_NotFound(t)
		})
	})

	When("更新空间信息", func() {
		It("允许更新负责人", func(ctx SpecContext) {
			TestSpace_Update_Owner(t)
		})

		It("允许更新标签", func(ctx SpecContext) {
			TestSpace_Update_Labels(t)
		})

		It("允许清空描述", func(ctx SpecContext) {
			TestSpace_Update_EmptyDescription(t)
		})

		It("空更新请求保持稳定响应", func(ctx SpecContext) {
			TestSpace_Update_EmptyPayload(t)
		})

		It("禁用空间时拒绝更新", func(ctx SpecContext) {
			TestSpace_Update_DisabledSpace(t)
		})

		It("非负责人更新时返回权限错误", func(ctx SpecContext) {
			TestSpace_Update_ByNonOwner(t)
		})
	})

	When("删除空间", func() {
		It("存在资源时拒绝普通删除", func(ctx SpecContext) {
			TestSpace_Delete_HasResources(t)
		})

		It("存在资源时允许强制删除", func(ctx SpecContext) {
			TestSpace_Delete_ForceWithResources(t)
		})

		It("非负责人删除时返回权限错误", func(ctx SpecContext) {
			TestSpace_Delete_ByNonOwner(t)
		})
	})

	When("切换空间启停状态", func() {
		It("可以查询空间状态", func(ctx SpecContext) {
			TestSpace_Status(t)
		})

		It("可以禁用空间", func(ctx SpecContext) {
			TestSpace_Disable_Success(t)
		})

		It("重复禁用已禁用空间时保持稳定响应", func(ctx SpecContext) {
			TestSpace_Disable_AlreadyDisabled(t)
		})

		It("禁用不存在空间时返回未找到", func(ctx SpecContext) {
			TestSpace_Disable_NotFound(t)
		})

		It("支持级联禁用", func(ctx SpecContext) {
			TestSpace_Disable_CascadeTrue(t)
		})

		It("支持非级联禁用", func(ctx SpecContext) {
			TestSpace_Disable_CascadeFalse(t)
		})

		It("可以启用已禁用空间", func(ctx SpecContext) {
			TestSpace_Enable_FromDisabled(t)
		})

		It("重复启用活跃空间时保持稳定响应", func(ctx SpecContext) {
			TestSpace_Enable_AlreadyActive(t)
		})

		It("启用不存在空间时返回未找到", func(ctx SpecContext) {
			TestSpace_Enable_NotFound(t)
		})
	})

	When("管理空间配额", func() {
		It("可以查询空间配额", func(ctx SpecContext) {
			TestSpace_Quota(t)
		})

		It("允许创建时设置有效配额", func(ctx SpecContext) {
			TestSpace_Create_WithValidQuota(t)
		})

		It("允许创建时设置零配额", func(ctx SpecContext) {
			TestSpace_Create_ZeroQuota(t)
		})

		It("拒绝非法配额", func(ctx SpecContext) {
			TestSpace_Create_InvalidQuota(t)
		})

		It("可以更新配额", func(ctx SpecContext) {
			TestSpace_UpdateQuota_Success(t)
		})

		It("更新不存在空间配额时返回未找到", func(ctx SpecContext) {
			TestSpace_UpdateQuota_NotFound(t)
		})

		It("拒绝非法更新配额参数", func(ctx SpecContext) {
			TestSpace_UpdateQuota_InvalidParams(t)
		})

		It("允许更新为零值配额", func(ctx SpecContext) {
			TestSpace_UpdateQuota_ZeroValues(t)
		})
	})

	When("检查空间资源配额", func() {
		It("覆盖所有资源类型", func(ctx SpecContext) {
			TestSpace_CheckQuota_AllResourceTypes(t)
		})

		It("资源增量未超限时允许", func(ctx SpecContext) {
			TestSpace_CheckQuota_Allowed(t)
		})

		It("空间已禁用时拒绝", func(ctx SpecContext) {
			TestSpace_CheckQuota_DisabledSpace(t)
		})

		It("资源增量超限时拒绝", func(ctx SpecContext) {
			TestSpace_CheckQuota_Exceeded(t)
		})

		It("资源类型非法时拒绝", func(ctx SpecContext) {
			TestSpace_CheckQuota_InvalidResourceType(t)
		})

		It("空间不存在时返回未找到", func(ctx SpecContext) {
			TestSpace_CheckQuota_NotFound(t)
		})

		It("零增量检查保持允许", func(ctx SpecContext) {
			TestSpace_CheckQuota_ZeroIncrement(t)
		})
	})

	When("管理空间 BCS 容器项目", Label("feature:bcs-project"), func() {
		It("缺 bkBizId 时拒绝授权列表", func(ctx SpecContext) {
			TestSpace_ListAuthorizedBcsProjects_MissingBkBizId(t)
		})

		It("授权列表按业务过滤", func(ctx SpecContext) {
			TestSpace_ListAuthorizedBcsProjects_FilterByBiz(t)
		})

		It("创建空间时不指定 BCS", func(ctx SpecContext) {
			TestSpace_Create_OmitBcsProject(t)
		})

		It("创建空间时绑定已有 BCS 项目", func(ctx SpecContext) {
			TestSpace_Create_BindExisting(t)
		})

		It("新建 BCS 标识占用时拒绝且空间不落库", func(ctx SpecContext) {
			TestSpace_Create_OccupiedProjectCodeRejected(t)
		}, SpecTimeout(20*time.Second))

		It("新建 BCS 后绑定业务并同步 IAM", func(ctx SpecContext) {
			TestSpace_Create_NewBcsProject_UpdateProjectAndIAM(t)
		}, SpecTimeout(30*time.Second))

		It("UpdateProject 失败仍返回空间", func(ctx SpecContext) {
			TestSpace_Create_UpdateProjectFailStillReturnsSpace(t)
		}, SpecTimeout(20*time.Second))

		It("IAM 失败仍返回空间", func(ctx SpecContext) {
			TestSpace_Create_IAMFailStillReturnsSpace(t)
		}, SpecTimeout(20*time.Second))

		It("加空间管理员后同步 IAM 用户组", func(ctx SpecContext) {
			TestSpace_AddMember_SyncsIAMUserGroup(t)
		}, SpecTimeout(30*time.Second))

		It("环境引用或不指定 BCS，更新无法改引用", func(ctx SpecContext) {
			TestEnvironment_BcsProjectRefAndUpdateRejected(t)
		})
	})

	When("经蓝鲸网关透传用户凭证", func() {
		It("Cookie 登录忽略伪造透传头", func(ctx SpecContext) {
			TestSpace_SearchBkcc_CookieIgnoresForgedPassthrough(t)
		})
	})

	When("托管用户 access_token", Label("story:139574130-user-access-token"), func() {
		It("Cookie 登录后换取并托管用户令牌，Bearer 请求不触发", func(ctx SpecContext) {
			TestUserToken_CookieLoginExchangesAccessToken(t)
		})
	})

	When("查询空间统计", func() {
		It("返回空间统计数据", func(ctx SpecContext) {
			TestSpace_Statistics(t)
		})

		It("空间不存在时返回未找到", func(ctx SpecContext) {
			TestSpace_Statistics_NotFound(t)
		})

		It("可以刷新统计数据", func(ctx SpecContext) {
			TestSpace_Statistics_Refresh(t)
		})

		It("包含环境资源统计", func(ctx SpecContext) {
			TestSpace_Statistics_WithEnvironment(t)
		})
	})
})

func spaceJSONMap(payload map[string]interface{}, key string) map[string]interface{} {
	raw, ok := payload[key]
	Expect(ok).To(BeTrue(), "missing key %q in payload %#v", key, payload)
	value, ok := raw.(map[string]interface{})
	Expect(ok).To(BeTrue(), "key %q should be an object, got %T", key, raw)
	return value
}

func spaceJSONString(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	Expect(ok).To(BeTrue(), "missing key %q in payload %#v", key, payload)
	value, ok := raw.(string)
	Expect(ok).To(BeTrue(), "key %q should be a string, got %T", key, raw)
	Expect(value).NotTo(BeEmpty())
	return value
}
