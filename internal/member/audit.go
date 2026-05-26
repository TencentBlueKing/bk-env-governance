// Package member provides package functionality.
package member

import (
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func makeMemberAuditOptions(spaceID, action, userID, userName string) audithelper.RecordOptions {
	return audithelper.RecordOptions{
		SpaceID:      spaceID,
		Category:     audithelper.CategorySpace,
		Action:       action,
		ResourceType: audithelper.ResourceTypeMember,
		ResourceID:   userID,
		ResourceName: memberResourceName(userID, userName),
	}
}

func memberResourceName(userID, userName string) string {
	if userName != "" {
		return userName
	}
	return userID
}

func memberAuditSnapshot(m *model.Member) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := map[string]interface{}{
		"user_id":    m.UserID,
		"user_name":  m.UserName,
		"user_email": m.UserEmail,
		"role":       m.RoleCode,
		"scope_type": m.Scope.Type,
		"status":     m.Status,
	}
	if len(m.Scope.EnvironmentIDs) > 0 {
		out["environment_ids"] = append([]string(nil), m.Scope.EnvironmentIDs...)
	}
	return out
}
