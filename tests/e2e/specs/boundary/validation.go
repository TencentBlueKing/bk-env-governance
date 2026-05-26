// Package boundary provides package functionality.
package boundary

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

// TestBoundary_SpaceNameValidation verifies invalid space names are rejected.
func TestBoundary_SpaceNameValidation(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	_, err := client.Space.Create(ctx, map[string]interface{}{
		"name":        "Invalid_Name",
		"displayName": "Invalid Name",
		"owner":       "e2e-user",
	})
	require.Error(t, err)
}
