// Package auth provides package functionality.
package auth

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CheckRequest describes a permission check.
type CheckRequest struct {
	SpaceID      string
	UserID       string
	Permission   string
	ResourceType string // "space" or "environment"
	ResourceID   string // environment ID when ResourceType="environment"
}

// CheckResult holds the outcome of a permission check.
type CheckResult struct {
	Allowed bool
	Role    string
	Reason  string
}

// Authorizer performs permission checks.
// Current implementation uses MySQL stores; future implementations may use Redis
// or other backends. Business code depends only on this interface.
type Authorizer interface {
	CheckPermission(ctx context.Context, req *CheckRequest) (*CheckResult, error)
}

var (
	// ErrUnauthenticated indicates that the request is missing authenticated user info.
	ErrUnauthenticated = errors.New("UNAUTHENTICATED")
	// ErrPermissionDenied indicates that the current user lacks the required permission.
	ErrPermissionDenied = errors.New("PERMISSION_DENIED")
)

// Authorize is a convenience function that extracts the operator from ctx
// and checks the given permission via the Authorizer.
func Authorize(ctx context.Context, a Authorizer, spaceID, permission, resourceType, resourceID string) error {
	if a == nil {
		return nil
	}
	userID := GetUserID(ctx)
	if userID == "" {
		return status.Error(codes.Unauthenticated, ErrUnauthenticated.Error())
	}
	result, err := a.CheckPermission(ctx, &CheckRequest{
		SpaceID:      spaceID,
		UserID:       userID,
		Permission:   permission,
		ResourceType: resourceType,
		ResourceID:   resourceID,
	})
	if err != nil {
		return err
	}
	if !result.Allowed {
		return status.Error(codes.PermissionDenied, ErrPermissionDenied.Error())
	}
	return nil
}
