// Package audit provides package functionality.
package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestAudit_AlertRule_CRUD verifies basic alert rule creation and listing.
func TestAudit_AlertRule_CRUD(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	ruleName := fmt.Sprintf("e2e-rule-%d", time.Now().UnixNano())
	payload := map[string]interface{}{
		"name":        ruleName,
		"description": "e2e alert rule",
		"condition": map[string]interface{}{
			"category": []string{"resource"},
			"result":   []string{"failed"},
			"threshold": map[string]interface{}{
				"count":      1,
				"timeWindow": 300,
			},
		},
		"notification": map[string]interface{}{
			"channels":   []string{"email"},
			"recipients": []string{"e2e@example.com"},
		},
		"priority": "low",
	}

	createResp, err := client.Audit.CreateAlertRule(ctx, payload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	listResp, err := client.Audit.ListAlertRules(ctx, 1, 20)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
}
