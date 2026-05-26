// Package boundary contains E2E coverage for API boundary conditions.
package boundary

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestBoundary_Pagination_Defaults verifies default pagination parameters.
func TestBoundary_Pagination_Defaults(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Space.List(ctx, 0, 0)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	page := getNumber(resp.JSON, "page")
	pageSize := getNumber(resp.JSON, "pageSize") // grpc-gateway uses camelCase
	require.Equal(t, float64(1), page)
	require.Equal(t, float64(20), pageSize)
}

func getNumber(payload map[string]interface{}, key string) float64 {
	raw, ok := payload[key]
	if !ok {
		return 0
	}
	val, _ := raw.(float64)
	return val
}
