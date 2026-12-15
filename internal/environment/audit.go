// Package environment provides package functionality.
package environment

import (
	"encoding/json"

	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func makeEnvironmentAuditOptions(spaceID, action string, env *model.Environment) audithelper.RecordOptions {
	resourceID := ""
	resourceName := ""
	if env != nil {
		resourceID = env.EnvironmentID
		resourceName = environmentResourceName(env)
	}

	return audithelper.RecordOptions{
		SpaceID:      spaceID,
		Category:     audithelper.CategoryEnvironment,
		Action:       action,
		ResourceType: audithelper.ResourceTypeEnvironment,
		ResourceID:   resourceID,
		ResourceName: resourceName,
		Labels:       environmentAuditLabels(resourceID, "", ""),
	}
}

// makeSpaceLevelEnvironmentAuditOptions is for CreateEnvironment / DeleteEnvironment (D15):
// category=space, no environment_id label — these are space-governance operations.
func makeSpaceLevelEnvironmentAuditOptions(spaceID, action string, env *model.Environment) audithelper.RecordOptions {
	resourceID := ""
	resourceName := ""
	if env != nil {
		resourceID = env.EnvironmentID
		resourceName = environmentResourceName(env)
	}

	return audithelper.RecordOptions{
		SpaceID:      spaceID,
		Category:     audithelper.CategorySpace,
		Action:       action,
		ResourceType: audithelper.ResourceTypeEnvironment,
		ResourceID:   resourceID,
		ResourceName: resourceName,
		Labels:       nil,
	}
}

func environmentAuditLabels(environmentID, taskID, deleteTaskID string) map[string]string {
	return audithelper.FilterEmptyLabels(map[string]string{
		audithelper.LabelEnvironmentID: environmentID,
		audithelper.LabelTaskID:        taskID,
		audithelper.LabelDeleteTaskID:  deleteTaskID,
	})
}

func environmentResourceName(env *model.Environment) string {
	if env == nil {
		return ""
	}
	if env.Name != "" {
		return env.Name
	}
	return env.EnvironmentID
}

func environmentAuditSnapshot(e *model.Environment) map[string]interface{} {
	if e == nil {
		return nil
	}
	out := map[string]interface{}{
		"environment_id": e.EnvironmentID,
		"space_id":       e.SpaceID,
		"name":           e.Name,
		"display_name":   e.DisplayName,
		"description":    e.Description,
		"status":         e.Status,
		"type":           e.Type,
	}
	var res map[string]interface{}
	if len(e.Config.ResourceQuota) > 0 {
		_ = json.Unmarshal(e.Config.ResourceQuota, &res)
	}
	if res != nil {
		out["resources"] = res
	}
	if len(e.Labels) > 0 {
		out["labels"] = map[string]string(e.Labels)
	}
	return out
}

func environmentAuditMetadataSnapshot(e *model.Environment) map[string]interface{} {
	if e == nil {
		return nil
	}
	return map[string]interface{}{
		"environment_id": e.EnvironmentID,
		"space_id":       e.SpaceID,
		"name":           e.Name,
		"status":         e.Status,
		"type":           e.Type,
	}
}
