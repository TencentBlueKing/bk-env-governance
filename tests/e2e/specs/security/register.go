// Package security contains security-focused E2E registration for Ginkgo specs.
package security

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// JWT fixtures: structurally valid tokens; signature/expiry must be rejected when gateway JWT auth is enabled.
const (
	jwtExpired = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." +
		"eyJzdWIiOiJlMmUtZXhwaXJlZCIsImV4cCI6MTAwMDAwMDAwMH0." +
		"5Dc_qBXgUWuO7y6cXnR6Y3YvZqZqZqZqZqZqZqZqZqZq"
	jwtForged = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJhdHRhY2tlciJ9.invalid-signature-part"
)

var _ = Describe("security", Label("service:security"), Label("type:security"), func() {
	var admin *client.Client

	BeforeEach(func() {
		admin = e2e.NewClient()
	})

	When("请求未通过身份认证", func() {
		var c *client.Client

		BeforeEach(func() {
			c = e2e.NewClient()
			c.UserID = ""
			c.BearerToken = ""
		})

		It("拒绝没有用户身份和 token 的请求", func(ctx SpecContext) {
			resp, err := c.Space.List(ctx, 1, 20)

			expectSecurityStatus(resp, err, http.StatusUnauthorized)
		}, SpecTimeout(5*time.Second))

		It("拒绝已过期 token", func(ctx SpecContext) {
			c.BearerToken = jwtExpired

			resp, err := c.Space.List(ctx, 1, 20)

			expectSecurityStatus(resp, err, http.StatusUnauthorized)
		}, SpecTimeout(5*time.Second))

		It("拒绝伪造签名 token", func(ctx SpecContext) {
			c.BearerToken = jwtForged

			resp, err := c.Space.List(ctx, 1, 20)

			expectSecurityStatus(resp, err, http.StatusUnauthorized)
		}, SpecTimeout(5*time.Second))
	})

	When("用户仅拥有空间 viewer 角色", func() {
		var (
			spaceID string
			viewer  *client.Client
		)

		BeforeEach(func(ctx SpecContext) {
			spaceResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceID = securityJSONString(securityJSONMap(spaceResp.JSON, "space"), "spaceId")

			DeferCleanup(func(ctx SpecContext) {
				_, _ = admin.Space.Delete(ctx, spaceID, true)
			})

			memberPayload := fixtures.NewMemberPayload("viewer", "space", nil)
			viewerID := securityJSONString(memberPayload, "userId")
			_, err = admin.Member.Add(ctx, spaceID, memberPayload)
			Expect(err).NotTo(HaveOccurred())

			viewer = e2e.NewClient().WithUser(viewerID)
		})

		It("拒绝更新空间信息", func(ctx SpecContext) {
			resp, err := viewer.Space.Update(ctx, spaceID, map[string]interface{}{
				"displayName": "Viewer Should Not Update This",
			})

			expectSecurityStatus(resp, err, http.StatusForbidden)
		}, SpecTimeout(5*time.Second))

		It("拒绝管理空间成员", func(ctx SpecContext) {
			victim := fixtures.NewMemberPayload("space_admin", "space", nil)
			resp, err := viewer.Member.Add(ctx, spaceID, victim)

			expectSecurityStatus(resp, err, http.StatusForbidden)
		}, SpecTimeout(5*time.Second))
	})

	When("用户只属于另一个空间", func() {
		var (
			spaceAID string
			envAID   string
			bob      *client.Client
		)

		BeforeEach(func(ctx SpecContext) {
			spaceAResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceAID = securityJSONString(securityJSONMap(spaceAResp.JSON, "space"), "spaceId")

			DeferCleanup(func(ctx SpecContext) {
				_, _ = admin.Space.Delete(ctx, spaceAID, true)
			})

			envResp, err := admin.Environment.Create(ctx, spaceAID, fixtures.NewEnvironmentPayload())
			Expect(err).NotTo(HaveOccurred())
			envAID = securityJSONString(securityJSONMap(envResp.JSON, "environment"), "environmentId")

			DeferCleanup(func(ctx SpecContext) {
				_, _ = admin.Environment.DeleteWithForce(ctx, spaceAID, envAID, true)
			})

			spaceBResp, err := admin.Space.Create(ctx, fixtures.NewSpacePayload())
			Expect(err).NotTo(HaveOccurred())
			spaceBID := securityJSONString(securityJSONMap(spaceBResp.JSON, "space"), "spaceId")

			DeferCleanup(func(ctx SpecContext) {
				_, _ = admin.Space.Delete(ctx, spaceBID, true)
			})

			bobPayload := fixtures.NewMemberPayload("viewer", "space", nil)
			bobID := securityJSONString(bobPayload, "userId")
			_, err = admin.Member.Add(ctx, spaceBID, bobPayload)
			Expect(err).NotTo(HaveOccurred())

			bob = e2e.NewClient().WithUser(bobID)
		})

		It("拒绝跨空间访问环境资源", func(ctx SpecContext) {
			resp, err := bob.Environment.Get(ctx, spaceAID, envAID)

			Expect(err).To(HaveOccurred())
			Expect(resp).NotTo(BeNil())
			Expect(resp.StatusCode).To(Or(Equal(http.StatusForbidden), Equal(http.StatusNotFound)), "body=%s", string(resp.Body))
		}, SpecTimeout(5*time.Second))
	})
})

func expectSecurityStatus(resp *client.Response, err error, statusCode int) {
	Expect(err).To(HaveOccurred())
	Expect(resp).NotTo(BeNil())
	Expect(resp.StatusCode).To(Equal(statusCode), "body=%s", string(resp.Body))
}

func securityJSONMap(payload map[string]interface{}, key string) map[string]interface{} {
	raw, ok := payload[key]
	Expect(ok).To(BeTrue(), "missing key %q in payload %#v", key, payload)
	value, ok := raw.(map[string]interface{})
	Expect(ok).To(BeTrue(), "key %q should be an object, got %T", key, raw)
	return value
}

func securityJSONString(payload map[string]interface{}, key string) string {
	raw, ok := payload[key]
	Expect(ok).To(BeTrue(), "missing key %q in payload %#v", key, payload)
	value, ok := raw.(string)
	Expect(ok).To(BeTrue(), "key %q should be a string, got %T", key, raw)
	Expect(value).NotTo(BeEmpty())
	return value
}
