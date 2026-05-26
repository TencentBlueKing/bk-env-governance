// Package dependency contains E2E coverage for dependency APIs.
package dependency

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestDependency_DAG_Basic verifies DAG build and cycle-detection endpoints.
func TestDependency_DAG_Basic(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	resp, err := client.Dependency.BuildGraph(ctx, "space-placeholder", "env-placeholder", map[string]interface{}{})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	resp, err = client.Dependency.CycleDetection(ctx, "space-placeholder", "env-placeholder", map[string]interface{}{})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
}
