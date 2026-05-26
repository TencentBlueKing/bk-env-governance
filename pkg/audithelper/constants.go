// Package audithelper provides package functionality.
package audithelper

import "strings"

// Category* values classify audited domain objects.
const (
	CategorySpace       = "space"
	CategoryEnvironment = "environment"
)

// Action* values describe audited operations.
const (
	ActionCreate      = "create"
	ActionUpdate      = "update"
	ActionDelete      = "delete"
	ActionDeploy      = "deploy"
	ActionAdd         = "add"
	ActionRemove      = "remove"
	ActionEnable      = "enable"
	ActionDisable     = "disable"
	ActionArchive     = "archive"
	ActionUpdateQuota = "update_quota"
)

// ResourceType* values identify audited resource kinds.
const (
	ResourceTypeSpace       = "space"
	ResourceTypeEnvironment = "environment"
	ResourceTypeMember      = "member"
)

// Result* values capture audit authorization or execution outcomes.
const (
	ResultSuccess = "success"
	ResultFailed  = "failed"
	ResultDenied  = "denied"
)

// Label* values define common audit metadata keys.
const (
	LabelEnvironmentID = "environment_id"
	LabelTaskID        = "task_id"
	LabelDeleteTaskID  = "delete_task_id"
)

// FilterEmptyLabels drops labels with blank values to avoid empty-string placeholders.
func FilterEmptyLabels(labels map[string]string) map[string]string {
	if len(labels) == 0 {
		return nil
	}

	filtered := make(map[string]string, len(labels))
	for key, value := range labels {
		if strings.TrimSpace(value) == "" {
			continue
		}
		filtered[key] = value
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}
