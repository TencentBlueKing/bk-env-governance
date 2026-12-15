// Package component provides package functionality.
package component

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

func createSpaceForComponent(t testctx.T) string {
	t.Helper()
	client := e2e.NewClient()
	resp, err := client.Space.Create(context.Background(), fixtures.NewSpacePayload())
	require.NoError(t, err)
	space := resp.JSON["space"].(map[string]interface{})
	if sid, ok := space["space_id"].(string); ok && sid != "" {
		return sid
	}
	return space["spaceId"].(string)
}

func newCLIHookFixture(ctx SpecContext) cliHookFixture {
	client := e2e.NewClient()
	spaceResp, err := client.Space.Create(ctx, fixtures.NewSpacePayload())
	Expect(err).NotTo(HaveOccurred())
	spaceID := nestedString(spaceResp.JSON, "space", "spaceId", "space_id")
	Expect(spaceID).NotTo(BeEmpty())
	DeferCleanup(func(cleanupCtx SpecContext) {
		_, _ = client.Space.Delete(cleanupCtx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	Expect(err).NotTo(HaveOccurred())
	envID := nestedString(envResp.JSON, "environment", "environmentId", "environment_id")
	Expect(envID).NotTo(BeEmpty())
	DeferCleanup(func(cleanupCtx SpecContext) {
		_, _ = client.Environment.DeleteWithForce(cleanupCtx, spaceID, envID, true)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	Expect(err).NotTo(HaveOccurred())
	templateID := nestedString(templateResp.JSON, "template", "templateId", "template_id")
	Expect(templateID).NotTo(BeEmpty())
	DeferCleanup(func(cleanupCtx SpecContext) {
		_, _ = client.Component.DeleteTemplate(cleanupCtx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	Expect(err).NotTo(HaveOccurred())
	return cliHookFixture{spaceID: spaceID, envID: envID, templateID: templateID}
}
