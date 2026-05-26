// Package types provides type definitions for the platform plugin.
package types

import (
	"context"
	"encoding/json"
)

// PluginManager 统一插件管理器接口（已废弃，请使用 plugin.Plugin 接口）
// Deprecated: Use plugin.Plugin interface instead
type PluginManager interface {
	// Create 创建资源
	Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error)

	// Get 获取资源信息
	Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error)

	// Update 更新资源
	Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error)

	// HealthCheck 健康检查
	HealthCheck(ctx context.Context, rawConfig map[string]interface{}) (*HealthCheckResult, error)

	// Delete 删除资源（支持幂等）
	Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error)
}

// ParseConfig 将原始配置 map 解析为指定类型的结构体
func ParseConfig(rawConfig map[string]interface{}, target interface{}) error {
	if rawConfig == nil {
		return ErrValidation("config", "config is required")
	}

	jsonBytes, err := json.Marshal(rawConfig)
	if err != nil {
		return ErrValidation("config", "failed to marshal config")
	}

	if err := json.Unmarshal(jsonBytes, target); err != nil {
		return ErrValidation("config", "failed to unmarshal config: "+err.Error())
	}

	return nil
}
