// Package component 组件服务实现
package component

// MapPluginStatus 将 Plugin 返回的资源状态映射为平台实例状态
// 参数:
//   - operationType: 操作类型 (create, update, delete)
//   - pluginStatus: Plugin 返回的资源状态 (pending, initializing, ready, error, not_found)
//
// 返回:
//   - 平台实例状态 (creating, running, updating, deleting, deleted, failed, unknown)
func MapPluginStatus(operationType, pluginStatus string) string {
	// 定义状态映射表
	// 映射规则: map[操作类型][plugin状态] = 平台状态
	mapping := map[string]map[string]string{
		"create": {
			"pending":      "creating",
			"initializing": "creating",
			"ready":        "running",
			"error":        "failed",
		},
		"update": {
			"pending":      "updating",
			"initializing": "updating",
			"ready":        "running",
			"error":        "failed",
		},
		"delete": {
			"pending":   "deleting",
			"not_found": "deleted",
			"error":     "failed",
		},
	}

	// 查找映射
	if operationMapping, ok := mapping[operationType]; ok {
		if status, ok := operationMapping[pluginStatus]; ok {
			return status
		}
	}

	// 未知状态返回 unknown
	return "unknown"
}

// SupportedOperationTypes 返回支持的操作类型列表
func SupportedOperationTypes() []string {
	return []string{"create", "update", "delete"}
}

// SupportedPluginStatuses 返回指定操作类型支持的 Plugin 状态列表
func SupportedPluginStatuses(operationType string) []string {
	statusMap := map[string][]string{
		"create": {"pending", "initializing", "ready", "error"},
		"update": {"pending", "initializing", "ready", "error"},
		"delete": {"pending", "not_found", "error"},
	}

	if statuses, ok := statusMap[operationType]; ok {
		return statuses
	}
	return []string{}
}
