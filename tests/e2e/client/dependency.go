// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// DependencyClient handles dependency APIs.
type DependencyClient struct {
	client *Client
}

// BuildGraph builds a dependency graph for an environment.
func (d *DependencyClient) BuildGraph(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/environments/%s/dependency-graph",
		spaceID,
		envID,
	)
	return d.client.DoJSON(ctx, "POST", path, payload)
}

// CycleDetection checks an environment dependency graph for cycles.
func (d *DependencyClient) CycleDetection(
	ctx context.Context,
	spaceID, envID string,
	payload map[string]interface{},
) (*Response, error) {
	path := fmt.Sprintf(
		"/api/v1/spaces/%s/environments/%s/cycle-detection",
		spaceID,
		envID,
	)
	return d.client.DoJSON(ctx, "POST", path, payload)
}
