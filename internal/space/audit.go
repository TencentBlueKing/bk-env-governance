// Package space provides package functionality.
package space

import (
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func makeSpaceAuditOptions(spaceID, action, resourceID, resourceName string) audithelper.RecordOptions {
	return audithelper.RecordOptions{
		SpaceID:      spaceID,
		Category:     audithelper.CategorySpace,
		Action:       action,
		ResourceType: audithelper.ResourceTypeSpace,
		ResourceID:   resourceID,
		ResourceName: spaceResourceName(resourceID, resourceName),
	}
}

func spaceResourceName(spaceID, name string) string {
	if name != "" {
		return name
	}
	return spaceID
}

func spaceAuditSnapshot(m *model.Space) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := map[string]interface{}{
		"space_id":     m.SpaceID,
		"name":         m.Name,
		"display_name": m.DisplayName,
		"description":  m.Description,
		"status":       m.Status,
		"owner":        m.Owner,
		"quota": map[string]interface{}{
			"max_environments": m.Quota.MaxEnvironments,
			"max_components":   m.Quota.MaxComponents,
			"max_members":      m.Quota.MaxMembers,
		},
		"statistics": map[string]interface{}{
			"environment_count": m.Statistics.EnvironmentCount,
			"component_count":   m.Statistics.ComponentCount,
			"member_count":      m.Statistics.MemberCount,
		},
	}
	if len(m.Labels) > 0 {
		out["labels"] = map[string]string(m.Labels)
	}
	if m.BkBizID != nil {
		out["bk_biz_id"] = *m.BkBizID
	}
	return out
}
