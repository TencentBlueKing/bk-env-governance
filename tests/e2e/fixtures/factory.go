// Package fixtures provides reusable payload factories for E2E tests.
package fixtures

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"
)

var (
	randomSuffixNow     = time.Now
	randomSuffixCounter atomic.Uint64
)

// RandomSuffix returns a unique suffix for E2E fixture names.
func RandomSuffix() string {
	return fmt.Sprintf("%d%06d", randomSuffixNow().UnixNano(), randomSuffixCounter.Add(1)%1_000_000)
}

// NewSpacePayload returns a valid space payload.
func NewSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
		"managers":    []string{"e2e-user"},
	}
}

// NewSpacePayloadWithName returns a space payload with specific name.
func NewSpacePayloadWithName(name string) map[string]interface{} {
	return map[string]interface{}{
		"name":        name,
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
		"managers":    []string{"e2e-user"},
	}
}

// NewInvalidNameSpacePayload returns a space payload with invalid name format.
// Name should be: lowercase letters, numbers, hyphens, 2-63 chars, start with letter.
func NewInvalidNameSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        "INVALID_NAME_123!", // 包含大写字母和特殊字符
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
	}
}

// NewTooShortNameSpacePayload returns a space payload with too short name.
func NewTooShortNameSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        "a", // 名称太短，最少2字符
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
	}
}

// NewIncompleteSpacePayload returns a space payload missing required fields.
func NewIncompleteSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"description": "E2E space for tests",
		// 缺少 name, display_name, owner
	}
}

// NewMissingNameSpacePayload returns a space payload missing name field.
func NewMissingNameSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
	}
}

// NewMissingOwnerSpacePayload returns a space payload missing owner field.
func NewMissingOwnerSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"bkBizId":     1,
		"managers":    []string{"e2e-user"},
	}
}

// NewInvalidQuotaSpacePayload returns a space payload with invalid quota values.
func NewInvalidQuotaSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
		"quota": map[string]interface{}{
			"maxEnvironments": 0,  // 无效值，最小为1
			"maxComponents":   -1, // 无效值，不能为负数
			"maxMembers":      0,  // 无效值，最小为1
		},
	}
}

// NewZeroQuotaSpacePayload returns a space payload with zero quota values.
func NewZeroQuotaSpacePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
		"quota": map[string]interface{}{
			"maxEnvironments": 0,
			"maxComponents":   0,
			"maxMembers":      0,
		},
	}
}

// NewLongDescriptionSpacePayload returns a space payload with description exceeding max length.
func NewLongDescriptionSpacePayload() map[string]interface{} {
	// 描述最大长度为 1024 字符
	longDesc := ""
	for i := 0; i < 1100; i++ {
		longDesc += "a"
	}
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": longDesc,
		"owner":       "e2e-user",
		"bkBizId":     1,
	}
}

// NewSpacePayloadWithQuota returns a space payload with specific quota.
func NewSpacePayloadWithQuota(maxEnv, maxComp, maxMember int) map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-space-%s", RandomSuffix()),
		"displayName": "E2E Space",
		"description": "E2E space for tests",
		"owner":       "e2e-user",
		"bkBizId":     1,
		"managers":    []string{"e2e-user"},
		"quota": map[string]interface{}{
			"maxEnvironments": maxEnv,
			"maxComponents":   maxComp,
			"maxMembers":      maxMember,
		},
	}
}

// NewEnvironmentPayload returns a basic environment payload.
func NewEnvironmentPayload() map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-env-%s", RandomSuffix()),
		"displayName": "E2E Environment",
		"description": "E2E environment for tests",
	}
}

// NewEnvironmentUpdatePayload returns a payload for updating an environment.
func NewEnvironmentUpdatePayload() map[string]interface{} {
	return map[string]interface{}{
		"displayName": "E2E Environment Updated",
		"description": "Updated by e2e test",
	}
}

// NewComponentTemplatePayload returns a basic component template payload.
func NewComponentTemplatePayload() map[string]interface{} {
	return map[string]interface{}{
		"name":          fmt.Sprintf("e2e-tpl-%s", RandomSuffix()),
		"displayName":   "E2E Component Template",
		"category":      "middleware",
		"version":       "1.0.0",
		"description":   "E2E component template for tests",
		"provider":      "system",
		"componentType": "mysql",
	}
}

// NewComponentTemplateWithSubResourcesPayload returns a CLB-like template payload declaring
// layer, sub-resource types, policy contracts and an annotated spec schema.
func NewComponentTemplateWithSubResourcesPayload() map[string]interface{} {
	payload := NewComponentTemplatePayload()
	payload["componentType"] = "clb"
	payload["category"] = "access"
	payload["layer"] = "resource"
	payload["instanceTypes"] = map[string]interface{}{
		"managed": map[string]interface{}{
			"title": "托管",
			"specSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cloud_vpc_id": map[string]interface{}{"type": "string", "x-update": "immutable"},
				},
			},
		},
	}
	payload["subResourceTypes"] = []interface{}{
		map[string]interface{}{"name": "listener", "title": "监听器"},
		map[string]interface{}{"name": "target_group", "title": "目标组", "parentTypes": []interface{}{"listener"}},
		map[string]interface{}{"name": "rs", "title": "后端服务", "parentTypes": []interface{}{"target_group"}},
	}
	payload["policyContracts"] = []interface{}{
		map[string]interface{}{
			"field":            "listeners",
			"uniqueBy":         []interface{}{"protocol", "port"},
			"keyFormat":        "{protocol}-{port}",
			"subResourceTypes": []interface{}{"listener"},
		},
		map[string]interface{}{
			"field":            "rules",
			"uniqueBy":         []interface{}{"listener"},
			"keyFormat":        "{listener}/default",
			"subResourceTypes": []interface{}{"target_group", "rs"},
		},
	}
	return payload
}

// NewComponentTemplateUpdatePayload returns a payload for updating a component template.
func NewComponentTemplateUpdatePayload() map[string]interface{} {
	return map[string]interface{}{
		"displayName": "E2E Component Template Updated",
		"description": "Updated by e2e test",
	}
}

// NewComponentInstancePayload returns a basic component instance payload.
func NewComponentInstancePayload(templateID string) map[string]interface{} {
	suffix := RandomSuffix()
	return map[string]interface{}{
		"name":         fmt.Sprintf("e2eCmp%s", suffix),
		"displayName":  "E2E Component Instance",
		"templateId":   templateID,
		"componentRef": fmt.Sprintf("mysql-%s", suffix[:8]),
		"description":  "E2E component instance for tests",
	}
}

// NewComponentInstanceUpdatePayload returns a payload for updating a component instance.
func NewComponentInstanceUpdatePayload() map[string]interface{} {
	return map[string]interface{}{
		"displayName": "E2E Component Instance Updated",
		"description": "Updated by e2e test",
	}
}

// NewCredentialPayload returns a valid generic credential create payload.
// name/display_name/type/data/scope 符合 credential validator（与 migrate 种子一致）。
func NewCredentialPayload() map[string]interface{} {
	return newCredentialPayload("generic", map[string]interface{}{
		"value": "e2e-secret-" + RandomSuffix(),
	})
}

// NewRainbowCredentialPayload returns a valid rainbow credential create payload.
func NewRainbowCredentialPayload() map[string]interface{} {
	return newCredentialPayload("rainbow", map[string]interface{}{
		"user_id":  "e2e-rainbow-user",
		"user_key": "e2e-rainbow-key-" + RandomSuffix(),
	})
}

func newCredentialPayload(typ string, data map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-cred-%s", RandomSuffix()),
		"displayName": "E2E Credential",
		"description": "E2E credential for tests",
		"type":        typ,
		"data":        data,
		"scope":       map[string]interface{}{"type": "space"},
	}
}

// NewMemberPayload returns a valid member payload.
func NewMemberPayload(role, scopeType string, envIDs []string) map[string]interface{} {
	if scopeType == "" {
		scopeType = "space"
	}
	suffix := RandomSuffix()
	userID := fmt.Sprintf("e2e-user-%s", suffix)
	scope := map[string]interface{}{
		"type": scopeType,
	}
	if len(envIDs) > 0 {
		scope["environmentIds"] = envIDs
	}
	return map[string]interface{}{
		"userId":    userID,
		"userName":  "E2E User",
		"userEmail": fmt.Sprintf("%s@example.com", userID),
		"role":      role,
		"scope":     scope,
	}
}

// NewVariablePayload returns a valid space-level variable payload.
// key/value/scope/type 符合 design doc，key 带随机后缀避免冲突。
func NewVariablePayload() map[string]interface{} {
	return NewVariablePayloadWithScope("space", "")
}

// NewVariablePayloadWithScope returns a variable payload for the given scope.
// scope: space / environment / component；环境级/组件级时 scope_id 必填。
func NewVariablePayloadWithScope(scope, scopeID string) map[string]interface{} {
	payload := map[string]interface{}{
		"key":         fmt.Sprintf("e2e_var_%s", RandomSuffix()),
		"value":       "e2e-value",
		"scope":       scope,
		"type":        "plain",
		"description": "E2E variable",
	}
	if scopeID != "" {
		payload["scopeId"] = scopeID
	}
	return payload
}

// NewTaskPayload returns a basic task payload with a placeholder step.
// Most tests should use NewTaskPayloadWithSteps with real component IDs instead.
func NewTaskPayload() map[string]interface{} {
	return map[string]interface{}{
		"name":     fmt.Sprintf("e2e-task-%s", RandomSuffix()),
		"type":     "component_create",
		"priority": "normal",
		"steps": []map[string]interface{}{
			{
				"actionType": "component_instance",
				"resourceId": "placeholder-component-id",
			},
		},
	}
}

// NewTaskPayloadWithSteps returns a task payload with real component instance step(s).
func NewTaskPayloadWithSteps(componentIDs []string) map[string]interface{} {
	steps := make([]map[string]interface{}, 0, len(componentIDs))
	for _, id := range componentIDs {
		steps = append(steps, map[string]interface{}{
			"actionType": "component_instance",
			"resourceId": id,
		})
	}
	return map[string]interface{}{
		"name":     fmt.Sprintf("e2e-task-%s", RandomSuffix()),
		"type":     "component_create",
		"priority": "normal",
		"steps":    steps,
	}
}

// NewEnvDeployTaskPayload returns a payload for environment deploy task.
func NewEnvDeployTaskPayload(componentIDs []string) map[string]interface{} {
	payload := map[string]interface{}{
		"name":                fmt.Sprintf("e2e-env-deploy-%s", RandomSuffix()),
		"includeDependencies": true,
	}
	if len(componentIDs) > 0 {
		payload["componentIds"] = componentIDs
	}
	return payload
}

// NewComponentTaskPayload returns a payload for component task.
func NewComponentTaskPayload(action string) map[string]interface{} {
	if action == "" {
		action = "create"
	}
	return map[string]interface{}{
		"action":   action,
		"priority": "normal",
	}
}

// NewCanvasComponentSpec returns a canvas component spec.
func NewCanvasComponentSpec(templateID, componentRef string) map[string]interface{} {
	suffix := RandomSuffix()
	if componentRef == "" {
		componentRef = fmt.Sprintf("comp-%s", suffix[:8])
	}
	return map[string]interface{}{
		"templateId":   templateID,
		"name":         fmt.Sprintf("e2eCanvasComp%s", suffix),
		"displayName":  "E2E Canvas Component",
		"componentRef": componentRef,
		"description":  "E2E canvas component for tests",
	}
}

// NewCanvasComponentSpecWithDeps returns a canvas component spec with dependencies.
func NewCanvasComponentSpecWithDeps(
	templateID, componentRef string,
	deps []map[string]interface{},
) map[string]interface{} {
	spec := NewCanvasComponentSpec(templateID, componentRef)
	if len(deps) > 0 {
		spec["dependencies"] = deps
	}
	return spec
}

// NewCanvasComponentSpecWithConfig returns a canvas component spec with input_config (desired_config).
func NewCanvasComponentSpecWithConfig(
	templateID, componentRef string,
	inputConfig map[string]interface{},
) map[string]interface{} {
	spec := NewCanvasComponentSpec(templateID, componentRef)
	if inputConfig != nil {
		spec["inputConfig"] = inputConfig
	}
	return spec
}

// NewCanvasComponentSpecFull returns a canvas component spec with both dependencies and input_config.
func NewCanvasComponentSpecFull(
	templateID, componentRef string,
	deps []map[string]interface{},
	inputConfig map[string]interface{},
) map[string]interface{} {
	spec := NewCanvasComponentSpec(templateID, componentRef)
	if len(deps) > 0 {
		spec["dependencies"] = deps
	}
	if inputConfig != nil {
		spec["inputConfig"] = inputConfig
	}
	return spec
}

// NewCanvasDependency returns a canvas dependency.
func NewCanvasDependency(componentRef string, isRequired bool) map[string]interface{} {
	return map[string]interface{}{
		"componentRef": componentRef,
		"isRequired":   isRequired,
	}
}

// NewCanvasDependencyByID returns a canvas dependency with component ID.
func NewCanvasDependencyByID(componentID string, isRequired bool) map[string]interface{} {
	return map[string]interface{}{
		"componentId": componentID,
		"isRequired":  isRequired,
	}
}

// NewSaveCanvasPayload returns a save canvas payload with the given components.
func NewSaveCanvasPayload(components []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"components": components,
	}
}

// NewEmptyCanvasPayload returns an empty canvas payload.
func NewEmptyCanvasPayload() map[string]interface{} {
	return map[string]interface{}{
		"components": []map[string]interface{}{},
	}
}

// NewPublishedComponentTemplatePayload returns a component template payload that's ready for publishing.
func NewPublishedComponentTemplatePayload(componentType string) map[string]interface{} {
	if componentType == "" {
		componentType = "mysql"
	}
	return map[string]interface{}{
		"name":          fmt.Sprintf("e2e-tpl-%s", RandomSuffix()),
		"displayName":   "E2E Published Template",
		"category":      "middleware",
		"version":       "1.0.0",
		"description":   "E2E published component template",
		"provider":      "system",
		"componentType": componentType,
	}
}

// NewEnvironmentWithComponents returns an environment payload with component specifications.
func NewEnvironmentWithComponents(componentSpecs []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-env-%s", RandomSuffix()),
		"displayName": "E2E Environment",
		"description": "E2E environment with components",
		"components":  componentSpecs,
	}
}

// NewMockComponentSpec returns a mock component specification for testing.
// This is a minimal component spec that can be used in canvas or environment payloads.
func NewMockComponentSpec() map[string]interface{} {
	suffix := RandomSuffix()
	return map[string]interface{}{
		"name":         fmt.Sprintf("mockComp%s", suffix),
		"displayName":  "Mock Component",
		"templateId":   "mock-template-id",
		"componentRef": fmt.Sprintf("mock-%s", suffix[:8]),
	}
}

// NewPluginPayload returns a valid plugin registration payload.
func NewPluginPayload() map[string]interface{} {
	suffix := RandomSuffix()
	port := 9090 + rand.IntN(1000)
	return map[string]interface{}{
		"name":        fmt.Sprintf("e2e-plugin-%s", suffix),
		"displayName": "E2E Plugin",
		"description": "E2E plugin for tests",
		"type":        "component",
		"version":     "1.0.0",
		"endpoint":    fmt.Sprintf("localhost:%d", port),
		"capabilities": map[string]interface{}{
			"standardActions":     []string{"create", "delete", "healthCheck"},
			"supportedComponents": []string{"mysql"},
		},
		"config": map[string]interface{}{
			"timeout":    30,
			"retryCount": 3,
		},
	}
}

// NewPluginPayloadWithName returns a plugin payload with a specific name.
func NewPluginPayloadWithName(name string) map[string]interface{} {
	return map[string]interface{}{
		"name":        name,
		"displayName": "E2E Plugin",
		"description": "E2E plugin for tests",
		"type":        "component",
		"version":     "1.0.0",
		"endpoint":    fmt.Sprintf("localhost:%d", 9090+rand.IntN(1000)),
		"capabilities": map[string]interface{}{
			"standardActions":     []string{"create", "delete", "healthCheck"},
			"supportedComponents": []string{"mysql"},
		},
	}
}

// NewPluginInstancePayload returns a valid plugin instance registration payload.
func NewPluginInstancePayload(instanceEndpoint string) map[string]interface{} {
	suffix := RandomSuffix()
	return map[string]interface{}{
		"instanceId": fmt.Sprintf("e2e-inst-%s", suffix),
		"endpoint":   instanceEndpoint,
		"weight":     100,
		"metadata": map[string]interface{}{
			"host": "e2e-host",
			"ip":   "127.0.0.1",
			"zone": "default",
		},
	}
}

// NewPluginUpdatePayload returns a payload for updating a plugin.
func NewPluginUpdatePayload() map[string]interface{} {
	return map[string]interface{}{
		"displayName": "E2E Plugin Updated",
		"description": "Updated by e2e test",
	}
}

// NewExecuteActionPayload returns a payload for executing a plugin action.
func NewExecuteActionPayload(pluginName, action string) map[string]interface{} {
	return map[string]interface{}{
		"pluginName":    pluginName,
		"action":        action,
		"componentId":   fmt.Sprintf("e2e-comp-%s", RandomSuffix()),
		"componentType": "mysql",
		"config": map[string]interface{}{
			"key": "value",
		},
	}
}

// NewDBMMySQLManagedPayload returns a component instance payload for a DBM MySQL managed component.
// clusterName must be unique per test run to avoid DBM domain conflicts.
// templateID is the registered DBM MySQL template ID (discovered dynamically in tests).
func NewDBMMySQLManagedPayload(templateID, clusterName string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eDbmMysql%s", RandomSuffix()),
		"displayName": "E2E DBM MySQL Managed",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":       2000000037,
			"deployment_mode": "ha",
			"db_module_id":    16,
			"cluster_name":    clusterName,
			"spec":            "standard",
		},
	}
}

// NewDBMRedisManagedPayload returns a component instance payload for a DBM Redis managed component.
// clusterName must be unique per test run to avoid DBM cluster name conflicts.
// templateID is the registered DBM Redis template ID (discovered dynamically in tests).
//
// disaster_tolerance_level 故意省略，用于覆盖「插件默认回退为 CROS_SUBZONE」的路径。
func NewDBMRedisManagedPayload(templateID, clusterName string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eDbmRedis%s", RandomSuffix()),
		"displayName": "E2E DBM Redis Managed",
		"inputConfig": map[string]interface{}{
			"deployment_mode":   "cluster",
			"bk_biz_id":         2000000037,
			"db_app_abbr":       "bkenv",
			"cluster_name":      clusterName,
			"spec":              "standard",
			"cluster_shard_num": 4,
			"remark":            "E2E automation apply",
		},
	}
}

// NewDBMMySQLMissingNamePayload returns a DBM MySQL payload missing the required name field.
func NewDBMMySQLMissingNamePayload(templateID string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"displayName": "E2E DBM MySQL No Name",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":       2000000037,
			"deployment_mode": "ha",
			"db_module_id":    16,
			"cluster_name":    fmt.Sprintf("e2e-dbm-mysql-%s", RandomSuffix()),
			"spec":            "standard",
		},
	}
}

// NewDBMKafkaManagedPayload returns a component instance payload for a DBM Kafka managed component.
// clusterName must be unique per test run to avoid DBM cluster name conflicts.
func NewDBMKafkaManagedPayload(templateID, clusterName string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eDbmKafka%s", RandomSuffix()),
		"displayName": "E2E DBM Kafka Managed",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":         2000000037,
			"db_app_abbr":       "bkenv",
			"cluster_name":      clusterName,
			"db_version":        "2.4.0",
			"no_security":       1,
			"zookeeper_spec_id": 149,
			"broker_spec_id":    150,
			"broker_count":      2,
		},
	}
}

// NewDBMESManagedPayload returns a valid managed DBM ES component payload.
func NewDBMESManagedPayload(templateID, clusterName string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eDbmES%s", RandomSuffix()),
		"displayName": "E2E DBM ES Managed",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":    2000000037,
			"db_app_abbr":  "bkenv",
			"cluster_name": clusterName,
			"db_version":   "7.14.2",
			"spec":         "standard",
			"remark":       "E2E DBM ES 集群部署",
		},
	}
}

// NewDBMKafkaCustomParamsPayload returns a Kafka payload with custom partition/replication settings.
func NewDBMKafkaCustomParamsPayload(templateID, clusterName string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eDbmKafkaCustom%s", RandomSuffix()),
		"displayName": "E2E DBM Kafka Custom Params",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":         2000000037,
			"db_app_abbr":       "bkenv",
			"cluster_name":      clusterName,
			"db_version":        "2.4.0",
			"no_security":       1,
			"zookeeper_spec_id": 149,
			"broker_spec_id":    150,
			"broker_count":      3, // 须 ≥ replication_num
			"partition_num":     8,
			"replication_num":   3,
			"retention_hours":   336,
		},
	}
}

// NewHookSpec returns a lifecycle hook specification map for use in SaveCanvas component hooks.
// hookEvent: beforeCreate / afterCreate / beforeUpdate / afterUpdate / beforeDelete / afterDelete
// templateRef: e.g. "http-hook"
// orderIndex: position among hooks with the same event
// required: whether hook failure blocks execution
// inputConfig: hook-specific configuration (may be nil)
func NewHookSpec(
	hookEvent, templateRef string,
	orderIndex int,
	required bool,
	inputConfig map[string]interface{},
) map[string]interface{} {
	spec := map[string]interface{}{
		"name":        fmt.Sprintf("%s-%s-%d", strings.ToLower(hookEvent), templateRef, orderIndex),
		"hookEvent":   hookEvent,
		"orderIndex":  orderIndex,
		"templateRef": templateRef,
		"required":    required,
	}
	if inputConfig != nil {
		spec["inputConfig"] = inputConfig
	}
	return spec
}

// NewHTTPHookInput returns an inputConfig for the built-in "http-hook" template.
func NewHTTPHookInput(url, method string) map[string]interface{} {
	if method == "" {
		method = "POST"
	}
	return map[string]interface{}{
		"url":    url,
		"method": method,
	}
}

// NewBKSopsHookInput returns an inputConfig for the built-in "bksops-hook" template.
func NewBKSopsHookInput(bkBizID, templateID string, constants map[string]interface{}) map[string]interface{} {
	input := map[string]interface{}{
		"bk_biz_id":   bkBizID,
		"template_id": templateID,
	}
	if len(constants) > 0 {
		rows := make([]map[string]interface{}, 0, len(constants))
		for k, v := range constants {
			rows = append(rows, map[string]interface{}{"key": k, "value": v})
		}
		input["constants"] = rows
	}
	return input
}

// NewCanvasComponentSpecWithHooks returns a canvas component spec with lifecycle hooks.
func NewCanvasComponentSpecWithHooks(
	templateID, componentRef string,
	hooks []map[string]interface{},
) map[string]interface{} {
	spec := NewCanvasComponentSpec(templateID, componentRef)
	if len(hooks) > 0 {
		spec["hooks"] = hooks
	}
	return spec
}

// NewCanvasComponentSpecFullWithHooks returns a canvas component spec with dependencies, inputConfig, and hooks.
func NewCanvasComponentSpecFullWithHooks(
	templateID, componentRef string,
	deps []map[string]interface{},
	inputConfig map[string]interface{},
	hooks []map[string]interface{},
) map[string]interface{} {
	spec := NewCanvasComponentSpec(templateID, componentRef)
	if len(deps) > 0 {
		spec["dependencies"] = deps
	}
	if inputConfig != nil {
		spec["inputConfig"] = inputConfig
	}
	if len(hooks) > 0 {
		spec["hooks"] = hooks
	}
	return spec
}

// NewDBMKafkaMissingNamePayload returns a Kafka payload missing the required name field.
func NewDBMKafkaMissingNamePayload(templateID string) map[string]interface{} {
	return map[string]interface{}{
		"templateId":  templateID,
		"displayName": "E2E DBM Kafka No Name",
		"inputConfig": map[string]interface{}{
			"bk_biz_id":         2000000037,
			"db_app_abbr":       "bkenv",
			"db_version":        "2.4.0",
			"no_security":       1,
			"zookeeper_spec_id": 149,
			"broker_spec_id":    150,
			"cluster_name":      fmt.Sprintf("e2e-dbm-kafka-%s", RandomSuffix()),
		},
	}
}

// NewApplicationTemplatePayload returns a layer=application template payload deployed on carrierType,
// exporting instances[] and releasing in three ordered steps.
func NewApplicationTemplatePayload(carrierType string) map[string]interface{} {
	payload := NewComponentTemplatePayload()
	payload["componentType"] = "binary_app"
	payload["category"] = "application"
	payload["layer"] = "application"
	payload["application"] = map[string]interface{}{
		"flow":         "binary",
		"carrierTypes": []interface{}{carrierType},
		"endpointKind": "instances",
		"releaseSteps": []interface{}{
			map[string]interface{}{"name": "render"},
			map[string]interface{}{"name": "job_push"},
			map[string]interface{}{"name": "run_flow"},
		},
	}
	return payload
}

// BinaryAppScriptNames binary-app 夹具声明的具名脚本。
var BinaryAppScriptNames = []string{"deploy", "release", "start", "stop"}

// NewBinaryAppInputConfig 返回系统 binary-app 模板的 inputConfig：载体为 {carrierType, carrierName}，
// 包来源为 pkg；脚本正文为 `echo {marker}-{name}`（便于 Mock 按片段匹配），
// 序列 create=[deploy, release, start]、update=[stop, deploy, start]、delete=[stop]，下发一个配置文件。
func NewBinaryAppInputConfig(
	carrierType, carrierName, marker string, pkg map[string]interface{},
) map[string]interface{} {
	scripts := make([]interface{}, 0, len(BinaryAppScriptNames))
	for _, name := range BinaryAppScriptNames {
		scripts = append(scripts, map[string]interface{}{
			"name": name, "content": fmt.Sprintf("echo %s-%s", marker, name), "timeout_seconds": 60,
		})
	}
	return map[string]interface{}{
		"carrier": map[string]interface{}{"type": carrierType, "name": carrierName},
		"package": pkg,
		"config_templates": []interface{}{
			map[string]interface{}{"path": "/data/conf/app.yaml", "content": "marker: " + marker, "mode": "0644"},
		},
		"deploy": map[string]interface{}{
			"scripts": scripts,
			"sequences": map[string]interface{}{
				"create": []interface{}{"deploy", "release", "start"},
				"update": []interface{}{"stop", "deploy", "start"},
				"delete": []interface{}{"stop"},
			},
		},
	}
}
