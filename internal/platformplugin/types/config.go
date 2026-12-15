// Package types provides type definitions for the platform plugin.
package types

import (
	"encoding/json"
)

// ParseConfig 将原始配置 map 解析为指定类型的结构体。
// 通过 json.Marshal/Unmarshal 转换，目标结构体字段需使用 json tag 映射键名；
// 未在目标结构体中定义的字段会被忽略。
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
