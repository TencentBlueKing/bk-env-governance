package plugin

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// InjectStringIfEmpty 当 config[key] 为空时写入 value。
func InjectStringIfEmpty(config map[string]interface{}, key, value string) {
	if value == "" {
		return
	}
	if existing, _ := config[key].(string); existing != "" {
		return
	}
	config[key] = value
}

// InjectContextString 从 RequestContext 读取 contextKey，非空时写入 config[configKey]（仅当目标为空）。
func InjectContextString(config map[string]interface{}, actx ActionContext, configKey, contextKey string) {
	if value := actx.RequestContext[contextKey]; value != "" {
		InjectStringIfEmpty(config, configKey, value)
	}
}

// EnrichDBMCreator 为 DBM 组件（MySQL/Redis/Kafka）注入 creator 字段。
func EnrichDBMCreator(action types.ActionType, config map[string]interface{}, actx ActionContext) {
	switch action {
	case types.ActionCreate, types.ActionUpdate, types.ActionDelete:
		InjectStringIfEmpty(config, "creator", actx.Operator)
	}
}

// EnrichManagedClusterCreateConfig 为 managed cluster Create 注入 creator / business_id。
func EnrichManagedClusterCreateConfig(config map[string]interface{}, actx ActionContext) {
	InjectStringIfEmpty(config, "creator", actx.Operator)

	if businessID, _ := config["business_id"].(string); businessID != "" {
		return
	}
	for _, key := range []string{"business_id", "bk_biz_id", "bkBizId"} {
		if value := actx.RequestContext[key]; value != "" {
			config["business_id"] = value
			return
		}
	}
}
