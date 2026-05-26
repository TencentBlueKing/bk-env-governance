// Package task provides task management service.
package task

import (
	"context"

	"google.golang.org/grpc/metadata"
)

// WithUserID injects a user ID into context as gRPC incoming metadata,
// making it available via auth.GetOperator. Mainly used in tests.
func WithUserID(ctx context.Context, userID string) context.Context {
	return metadata.NewIncomingContext(ctx, metadata.Pairs(
		"x-user-id", userID,
		"x-user-name", userID,
	))
}
