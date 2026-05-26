// Package testutil provides package functionality.
package testutil

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

func TestMockContext(t *testing.T) {
	t.Run("creates context with user info", func(t *testing.T) {
		ctx := MockContext("user-001", "testuser", "Test User")
		info := auth.GetUserInfo(ctx)
		assert.Equal(t, "user-001", info.UserID)
		assert.Equal(t, "testuser", info.Username)
		assert.Equal(t, "Test User", info.DisplayName)
	})

	t.Run("GetUserID returns correct value", func(t *testing.T) {
		ctx := MockContext("user-002", "admin", "Admin")
		assert.Equal(t, "user-002", auth.GetUserID(ctx))
	})

	t.Run("GetOperator returns username", func(t *testing.T) {
		ctx := MockContext("user-003", "operator", "Op User")
		assert.Equal(t, "operator", auth.GetOperator(ctx))
	})
}

func TestDefaultMockContext(t *testing.T) {
	t.Run("provides default test user", func(t *testing.T) {
		ctx := DefaultMockContext()
		info := auth.GetUserInfo(ctx)
		assert.NotEmpty(t, info.UserID)
		assert.NotEmpty(t, info.Username)
	})
}

func TestMockAuthInfo(t *testing.T) {
	t.Run("returns test auth info", func(t *testing.T) {
		info := MockAuthInfo()
		assert.NotEmpty(t, info.UserID)
		assert.NotEmpty(t, info.Username)
		assert.NotEmpty(t, info.DisplayName)
	})
}
