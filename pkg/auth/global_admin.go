// Package auth provides package functionality.
package auth

import "strings"

// GlobalAdminChecker identifies whether a user is a configured global admin.
type GlobalAdminChecker interface {
	IsGlobalAdmin(userID string) bool
}

// StaticGlobalAdminChecker checks against a static user ID allowlist.
type StaticGlobalAdminChecker struct {
	userIDs map[string]struct{}
}

// NewStaticGlobalAdminChecker creates a checker backed by configured user IDs.
func NewStaticGlobalAdminChecker(userIDs []string) *StaticGlobalAdminChecker {
	checker := &StaticGlobalAdminChecker{
		userIDs: make(map[string]struct{}, len(userIDs)),
	}
	for _, userID := range userIDs {
		trimmed := strings.TrimSpace(userID)
		if trimmed == "" {
			continue
		}
		checker.userIDs[trimmed] = struct{}{}
	}
	return checker
}

// IsGlobalAdmin reports whether the given user ID is configured as a global admin.
func (c *StaticGlobalAdminChecker) IsGlobalAdmin(userID string) bool {
	if c == nil {
		return false
	}
	_, ok := c.userIDs[strings.TrimSpace(userID)]
	return ok
}
