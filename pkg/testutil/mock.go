// Package testutil provides package functionality.
package testutil

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"google.golang.org/grpc/metadata"
)

// MockContext creates a context with gRPC metadata containing user identity.
// This is compatible with auth.GetUserInfo / auth.GetUserID / auth.GetOperator.
func MockContext(userID, username, displayName string) context.Context {
	md := metadata.New(map[string]string{
		"x-user-id":           userID,
		"x-user-name":         username,
		"x-user-display-name": displayName,
	})
	return metadata.NewIncomingContext(context.Background(), md)
}

// DefaultMockContext creates a context with default test user info.
func DefaultMockContext() context.Context {
	info := MockAuthInfo()
	return MockContext(info.UserID, info.Username, info.DisplayName)
}

// MockAuthInfo returns a standard test user identity.
func MockAuthInfo() auth.UserInfo {
	return auth.UserInfo{
		UserID:      "test-user-001",
		Username:    "testuser",
		DisplayName: "Test User",
	}
}
