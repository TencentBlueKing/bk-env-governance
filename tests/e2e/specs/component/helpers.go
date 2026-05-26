// Package component provides package functionality.
package component

import (
	"context"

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
