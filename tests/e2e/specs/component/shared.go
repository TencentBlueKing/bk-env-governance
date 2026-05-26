// Package component provides package functionality.
package component

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestComponentShared_List_ReturnsStubPayload verifies the shared-instance list stub payload.
func TestComponentShared_List_ReturnsStubPayload(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	resp, err := client.Component.ListSharedInstances(ctx, spaceID, 1, 10)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Contains(t, resp.JSON, "instances")

	instances, ok := resp.JSON["instances"].([]interface{})
	require.True(t, ok, "instances should be a JSON array")
	require.Empty(t, instances)
	require.EqualValues(t, 0, resp.JSON["total"])
	require.EqualValues(t, 0, resp.JSON["page"])
	require.EqualValues(t, 0, resp.JSON["pageSize"])
}

// TestComponentShared_Create_ReturnsStubPayload verifies the shared-instance create stub payload.
func TestComponentShared_Create_ReturnsStubPayload(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)

	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	resp, err := client.Component.CreateSharedInstance(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("shared-%s", fixtures.RandomSuffix()),
		"displayName": "E2E Shared Component",
		"description": "E2E shared component stub request",
		"inputConfig": map[string]interface{}{},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	require.Contains(t, resp.JSON, "instance")
	require.Nil(t, resp.JSON["instance"])
	require.Contains(t, resp.JSON, "taskId")
	require.Equal(t, "", resp.JSON["taskId"])
}
