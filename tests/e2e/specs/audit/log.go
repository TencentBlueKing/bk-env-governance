// Package audit provides package functionality.
package audit

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestAudit_LogQuery verifies that recorded audit logs can be queried.
func TestAudit_LogQuery(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Create a space for audit log scope
	spaceResp, err := client.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space := spaceResp.JSON["space"].(map[string]interface{})
	spaceID := space["spaceId"].(string)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	payload := map[string]interface{}{
		"spaceId":      spaceID,
		"requestId":    "e2e-log-" + time.Now().Format("20060102150405"),
		"category":     "resource",
		"action":       "create",
		"resourceType": "environment",
		"resourceId":   "env-e2e",
		"resourceName": "env-e2e",
		"operator": map[string]interface{}{
			"userId":    "e2e-user",
			"username":  "e2e-user",
			"ipAddress": "127.0.0.1",
		},
		"result": "success",
	}
	recordResp, err := client.Audit.RecordLog(ctx, payload)
	require.NoError(t, err)
	require.NotNil(t, recordResp.JSON)

	resp, err := client.Audit.ListLogs(ctx, spaceID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
