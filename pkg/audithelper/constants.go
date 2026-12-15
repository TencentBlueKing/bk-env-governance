// Package audithelper provides package functionality.
package audithelper

import "strings"

// Category* values classify audited domain objects.
const (
	CategorySpace       = "space"
	CategoryEnvironment = "environment"
	CategoryComponent   = "component"
)

// Action* values describe audited operations.
const (
	ActionCreate       = "create"
	ActionUpdate       = "update"
	ActionDelete       = "delete"
	ActionDeploy       = "deploy"
	ActionApply        = "apply"
	ActionAdd          = "add"
	ActionRemove       = "remove"
	ActionEnable       = "enable"
	ActionDisable      = "disable"
	ActionArchive      = "archive"
	ActionUpdateQuota  = "update_quota"
	ActionExecute      = "execute"
	ActionConsoleLogin = "console_login"
)

// ResourceType* values identify audited resource kinds.
const (
	ResourceTypeSpace       = "space"
	ResourceTypeEnvironment = "environment"
	ResourceTypeMember      = "member"
	ResourceTypeComponent   = "component"
	// ResourceTypeConfigSet 配置集（归属空间，Category 为 space）
	ResourceTypeConfigSet = "configset"
	// ResourceTypeNumbering 空间环境编号配置（归属空间，Category 为 space）
	ResourceTypeNumbering = "environment_numbering"
	// ResourceTypeNumberRange 空间专用环境号段（归属空间，Category 为 space）
	ResourceTypeNumberRange = "environment_number_range"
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
	LabelInstanceName  = "instance_name"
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
