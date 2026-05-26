// Package audit contains E2E coverage for audit APIs.
package audit

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestAudit_Alert_List verifies that alert records can be listed.
func TestAudit_Alert_List(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Audit.ListAlerts(ctx)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
