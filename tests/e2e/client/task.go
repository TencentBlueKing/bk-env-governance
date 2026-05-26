// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
)

// TaskClient handles task APIs.
type TaskClient struct {
	client *Client
}

// Create creates a new task.
func (t *TaskClient) Create(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", "/api/v1/tasks", payload)
}

// Get gets task details.
func (t *TaskClient) Get(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/tasks/%s", taskID), nil)
}

// GetWithSteps gets task details including steps.
func (t *TaskClient) GetWithSteps(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/tasks/%s?includeSteps=true", taskID), nil)
}

// ListSteps lists task steps.
func (t *TaskClient) ListSteps(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/tasks/%s/steps", taskID), nil)
}

// GetStepLogs gets logs for a task step.
func (t *TaskClient) GetStepLogs(ctx context.Context, taskID, stepID string) (*Response, error) {
	return t.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/tasks/%s/steps/%s/logs", taskID, stepID), nil)
}

// List lists tasks with optional query parameters.
func (t *TaskClient) List(ctx context.Context, params map[string]string) (*Response, error) {
	path := "/api/v1/tasks"
	if len(params) > 0 {
		path += "?"
		for k, v := range params {
			path += fmt.Sprintf("%s=%s&", k, v)
		}
	}
	return t.client.DoJSON(ctx, "GET", path, nil)
}

// Start starts a task.
func (t *TaskClient) Start(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/start", taskID), map[string]interface{}{})
}

// Cancel cancels a task.
func (t *TaskClient) Cancel(ctx context.Context, taskID string, reason string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/cancel", taskID), map[string]interface{}{
		"reason": reason,
	})
}

// Pause pauses a task.
func (t *TaskClient) Pause(ctx context.Context, taskID string, reason string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/pause", taskID), map[string]interface{}{
		"reason": reason,
	})
}

// Resume resumes a paused task.
func (t *TaskClient) Resume(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/resume", taskID), map[string]interface{}{})
}

// Retry retries a failed task.
func (t *TaskClient) Retry(ctx context.Context, taskID string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/retry", taskID), map[string]interface{}{})
}

// Rollback triggers a rollback task.
func (t *TaskClient) Rollback(ctx context.Context, taskID string, reason string) (*Response, error) {
	return t.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/tasks/%s/rollback", taskID), map[string]interface{}{
		"reason": reason,
	})
}
