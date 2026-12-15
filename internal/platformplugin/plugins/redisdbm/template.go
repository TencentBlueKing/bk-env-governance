// Package redisdbm 定义 DBM Redis 组件模板。
package redisdbm

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// dbmRedisMeta 定义 DBM Redis 专属模板元信息。
var dbmRedisMeta = plugin.ComponentTemplateMeta{
	Name:          "redis",
	DisplayName:   "DBM Redis",
	Description:   "基于蓝鲸 DBM 的 Redis 集群，支持托管创建与导入纳管。",
	Version:       "v1.2.3",
	Category:      plugin.CategoryDatabase,
	ComponentType: types.ComponentTypeRedis,
	Layer:         "component",
	Tags:          []string{"redis", "cache", "dbm", "middleware"},
}

// dbmRedisTemplate 返回 DBM Redis 组件模板定义。
func dbmRedisTemplate(specPresets map[string]SpecPreset) *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		dbmRedisMeta,
		plugin.ProviderTemplateExt{
			Provider: types.ProviderDBM,
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 Redis",
				Description: "通过 DBM 创建并全生命周期管理 Redis 集群",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newManagedCreateAction(specPresets),
					Delete:      newManagedDeleteAction(),
					Get:         newManagedGetAction(),
					HealthCheck: newManagedHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 Redis",
				Description: "导入已有 DBM Redis 集群，仅做状态管理与纳管解绑",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newImportedCreateAction(),
					Delete:      newImportedDeleteAction(),
					Get:         newImportedGetAction(),
					HealthCheck: newImportedHealthCheckAction(),
				},
			},
		},
	)
}

func newManagedCreateAction(specPresets map[string]SpecPreset) *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "通过 DBM 创建新的 Redis 集群",
		TimeoutSeconds: 1900,
		RetryCount:     3,
		InputSchema:    dbmRedisManagedInputSchema(specPresets),
		OutputSchema:   dbmRedisOutputSchema(),
	}
}

func dbmRedisManagedInputSchema(specPresets map[string]SpecPreset) map[string]interface{} {
	masterSlaveDatasource := redisSpecDatasource(specPresets, "master_slave")
	clusterDatasource := redisSpecDatasource(specPresets, "cluster")

	return map[string]interface{}{
		"type": "object",
		"description": "托管创建入参（简化模型）：deployment_mode 决定 DBM 工单类型与默认 " +
			"cluster_type；resource_spec 由平台配置的 redis_spec_presets[spec] 按模式注入。",
		"ui:order": []string{
			"bk_biz_id",
			"deployment_mode",
			"spec",
			"spec_detail",
			"db_version",
			"db_app_abbr",
			"cluster_name",
			"databases",
			"cluster_shard_num",
			"bk_cloud_id",
			"city_code",
			"disaster_tolerance_level",
			"proxy_pwd",
			"remark",
		},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"deployment_mode": map[string]interface{}{
				"type":  "string",
				"title": "部署模式",
				"description": "master_slave：主从，对应 DBM REDIS_INS_APPLY（cluster_type 默认 " +
					"RedisInstance）；cluster：集群含 Proxy，对应 REDIS_CLUSTER_APPLY（默认 " +
					"TwemproxyRedisInstance）",
				"enum": []string{"master_slave", "cluster"},
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "主从", "value": "master_slave"},
						{"label": "集群", "value": "cluster"},
					},
				},
			},
			"db_app_abbr": map[string]interface{}{
				"type":        "string",
				"title":       "业务缩写",
				"description": "业务英文缩写",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-zA-Z][a-zA-Z0-9_-]*$/.test($self.value) }}`,
						"message":   "业务缩写只能包含字母、数字、下划线和连字符，且必须以字母开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 myapp",
				},
			},
			"cluster_name": map[string]interface{}{
				"type":        "string",
				"title":       "集群名称",
				"description": "集群名；建议在业务内唯一，常用英文、数字、下划线或连字符",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[A-Za-z0-9][A-Za-z0-9_-]*$/.test($self.value) }}`,
						"message":   "集群名称只能包含字母、数字、下划线和连字符，且不能以下划线或连字符开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 my-redis-cluster",
				},
			},
			"bk_cloud_id": map[string]interface{}{
				"type":        "integer",
				"title":       "云区域",
				"description": "云区域 ID，0 表示直连区域",
				"default":     0,
			},
			"db_version": map[string]interface{}{
				"type":        "string",
				"title":       "Redis 版本",
				"description": "如 Redis-6、Redis-5",
				"enum":        []string{"Redis-6", "Redis-5"},
				"default":     "Redis-6",
			},
			"spec": map[string]interface{}{
				"type":        "string",
				"title":       "规格预设",
				"description": "请先选择部署模式，再选择对应的规格预设；模板详细资源规格请查看下拉选项说明",
				"enum":        redisSpecEnum(specPresets),
				"ui:component": map[string]interface{}{
					"name":       "select",
					"datasource": []map[string]interface{}{},
					"disabled":   true,
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "deployment_mode",
						"if":     "{{ !!$dep[0].value }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value":    "",
								"disabled": false,
							},
							"actions": []string{fmt.Sprintf(
								"{{ $self.setSchema(Object.assign({}, $self.schema, "+
									"{'ui:component': Object.assign({}, "+
									"$self.schema['ui:component'] || {}, { datasource: "+
									"$dep[0].value === 'cluster' ? %s : %s }) })) }}",
								mustJSON(clusterDatasource),
								mustJSON(masterSlaveDatasource),
							)},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{
								"value":    "",
								"disabled": true,
							},
							"actions": []string{
								"{{ $self.setSchema(Object.assign({}, $self.schema, " +
									"{'ui:component': Object.assign({}, " +
									"$self.schema['ui:component'] || {}, { datasource: [] }) })) }}",
							},
						},
					},
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": "{{ !$rootData.deployment_mode }}",
							},
							"actions": []string{fmt.Sprintf(
								"{{ $self.setSchema(Object.assign({}, $self.schema, "+
									"{'ui:component': Object.assign({}, "+
									"$self.schema['ui:component'] || {}, { datasource: "+
									"$rootData.deployment_mode === 'cluster' ? %s : "+
									"($rootData.deployment_mode === 'master_slave' ? %s : []) }) })) }}",
								mustJSON(clusterDatasource),
								mustJSON(masterSlaveDatasource),
							)},
						},
					},
				},
			},
			"spec_detail": map[string]interface{}{
				"type":        "string",
				"title":       "规格说明",
				"description": "展示当前规格预设对应的实际资源明细",
				"ui:component": map[string]interface{}{
					"disabled":    true,
					"placeholder": "选择部署模式和规格预设后自动展示",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": []string{"deployment_mode", "spec"},
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value": fmt.Sprintf(
									"{{ $dep[0].value === 'cluster' ? (%s[$dep[1].value] || '') : (%s[$dep[1].value] || '') }}",
									mustJSON(redisSpecDetailMap(specPresets, "cluster")),
									mustJSON(redisSpecDetailMap(specPresets, "master_slave")),
								),
							},
						},
					},
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value": fmt.Sprintf(
									"{{ $rootData.deployment_mode === 'cluster' ? "+
										"(%s[$rootData.spec] || '') : "+
										"($rootData.deployment_mode === 'master_slave' ? "+
										"(%s[$rootData.spec] || '') : '') }}",
									mustJSON(redisSpecDetailMap(specPresets, "cluster")),
									mustJSON(redisSpecDetailMap(specPresets, "master_slave")),
								),
							},
						},
					},
				},
			},
			"city_code": map[string]interface{}{
				"type":        "string",
				"title":       "地域编码",
				"description": "写入 resource_spec 各组的 location_spec.city；不填则 default",
				"default":     "default",
			},
			"proxy_pwd": map[string]interface{}{
				"type":        "string",
				"title":       "密码",
				"description": "密码规则：长度 7 ~ 20 位，必须同时包含小写字母、数字、大写字母",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^(?=.*[a-z])(?=.*[A-Z])(?=.*[0-9]).{7,20}$/.test($self.value) }}`,
						"message":   "密码长度 7 ~ 20 位，且必须同时包含小写字母、数字、大写字母",
					},
				},
				"ui:component": map[string]interface{}{
					"type":        "password",
					"placeholder": "长度 7 ~ 20 位，含小写字母、数字、大写字母",
				},
			},
			"databases": map[string]interface{}{
				"type":        "integer",
				"title":       "库数量",
				"description": "仅主从模式（master_slave）生效；默认 2，范围 2–16。集群模式隐藏但保留已填值，提交时忽略。",
				"default":     2,
				"minimum":     2,
				"maximum":     16,
				"ui:component": map[string]interface{}{
					"placeholder": "默认 2，范围 2–16",
				},
				// 范围交给 JSON Schema minimum/maximum；不设 ui:rules，避免 bkui-form
				// 表达式校验触发 Widget.validate 告警，并在隐藏字段上留下误报。
				// 显隐仅改 visible/disabled，禁止 value:nil 清空。
				"ui:reactions": []map[string]interface{}{
					{
						"source": "deployment_mode",
						"if":     `{{ $dep[0].value === 'master_slave' }}`,
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": false,
								"visible":  true,
							},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": true,
								"visible":  false,
							},
						},
					},
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": "{{ $rootData.deployment_mode !== 'master_slave' }}",
								"visible":  "{{ $rootData.deployment_mode === 'master_slave' }}",
							},
						},
					},
				},
			},
			"cluster_shard_num": map[string]interface{}{
				"type":        "integer",
				"title":       "集群分片数",
				"description": "仅集群模式（cluster）生效。按业务规模选择分片数，默认 4；主从模式（master_slave）自动忽略。",
				"default":     4,
				"minimum":     1,
				"maximum":     256,
				"ui:component": map[string]interface{}{
					"placeholder": "按业务规模填写，默认 4",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "deployment_mode",
						"if":     `{{ $dep[0].value === 'cluster' }}`,
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": false,
								"visible":  true,
							},
						},
						"else": map[string]interface{}{
							// 与 databases 一致：隐藏时保留值，禁止 value:nil。
							// nil 会使 AJV integer 校验失败，且错误提示挂在 display:none 节点上误拦保存。
							"state": map[string]interface{}{
								"disabled": true,
								"visible":  false,
							},
						},
					},
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"disabled": "{{ $rootData.deployment_mode !== 'cluster' }}",
								"visible":  "{{ $rootData.deployment_mode === 'cluster' }}",
							},
						},
					},
				},
			},
			"disaster_tolerance_level": map[string]interface{}{
				"type":  "string",
				"title": "容灾要求",
				"description": "选填。默认「跨院区（CROS_SUBZONE）」：跨机房/IDC 部署，园区由 DBM 随机分配，" +
					"抵御机房级故障。",
				"enum":    []string{"CROS_SUBZONE"},
				"default": "CROS_SUBZONE",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "跨院区（园区随机）", "value": "CROS_SUBZONE"},
					},
				},
			},
			"remark": map[string]interface{}{
				"type":        "string",
				"title":       "申请备注",
				"description": "选填。填写业务用途、扩容/迁移原因等信息，将写入 DBM 工单 remark 字段。",
				"default":     "",
				"maxLength":   200,
				// 不设 ui:rules：bkui-form 对自定义 validator 在空值时可能误判失败；
				// 长度上限交给 JSON Schema maxLength（validateFormItem 走 AJV）。
				"ui:component": map[string]interface{}{
					"placeholder": "选填，不超过 200 字符",
				},
			},
		},
		"required": []string{
			"bk_biz_id",
			"deployment_mode",
			"cluster_name",
			"db_version",
			"proxy_pwd",
			"db_app_abbr",
		},
	}
}

func redisSpecEnum(specPresets map[string]SpecPreset) []string {
	if len(specPresets) == 0 {
		return []string{"standard"}
	}

	names := make([]string, 0, len(specPresets))
	for name := range specPresets {
		if name == defaultSpecName {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if _, ok := specPresets[defaultSpecName]; ok {
		return append([]string{defaultSpecName}, names...)
	}
	return names
}

// redisSpecDatasource 构造「规格」下拉的 datasource。
// label 仅使用 ModeSpec.Name（fallback 到 preset key），不再与 Description 拼接，
// 规格说明（Description）由独立的 spec_detail 字段渲染。
func redisSpecDatasource(specPresets map[string]SpecPreset, deploymentMode string) []map[string]interface{} {
	specNames := redisSpecEnum(specPresets)
	datasource := make([]map[string]interface{}, 0, len(specNames))

	for _, presetKey := range specNames {
		preset, ok := specPresets[presetKey]
		if !ok {
			continue
		}

		modeSpec := preset.MasterSlave
		if deploymentMode == "cluster" {
			modeSpec = preset.Cluster
		}
		if len(modeSpec.resourceSpec()) == 0 {
			continue
		}

		label := modeSpec.Name
		if label == "" {
			label = presetKey
		}

		datasource = append(datasource, map[string]interface{}{
			"label": label,
			"value": presetKey,
		})
	}

	if len(datasource) == 0 {
		return []map[string]interface{}{{"label": "standard", "value": "standard"}}
	}

	return datasource
}

// redisSpecDetailMap 构造「规格说明」的 value 映射，仅展示 Description 文本。
// 不再拼接模式名、databases、资源 spec_id 等内部细节，
// 规格的友好显示名由 datasource label 单独呈现。
func redisSpecDetailMap(specPresets map[string]SpecPreset, deploymentMode string) map[string]string {
	details := make(map[string]string, len(specPresets))
	for _, presetKey := range redisSpecEnum(specPresets) {
		preset, ok := specPresets[presetKey]
		if !ok {
			continue
		}

		modeSpec := preset.MasterSlave
		if deploymentMode == "cluster" {
			modeSpec = preset.Cluster
		}
		if len(modeSpec.resourceSpec()) == 0 {
			continue
		}

		details[presetKey] = modeSpec.Description
	}
	return details
}

func mustJSON(value interface{}) string {
	bytes, err := json.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(bytes)
}

func newManagedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "删除 DBM Redis 集群",
		TimeoutSeconds: 300,
		RetryCount:     3,
		InputSchema:    dbmRedisManagedRuntimeSchema(),
	}
}

func newManagedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取 DBM Redis 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisManagedRuntimeSchema(),
		OutputSchema:   dbmRedisOutputSchema(),
	}
}

func newManagedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查 DBM Redis 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisManagedRuntimeSchema(),
	}
}

func newImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "导入已有 DBM Redis 集群",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisClusterIDSchema(),
		OutputSchema:   dbmRedisOutputSchema(),
	}
}

func newImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "解除 DBM Redis 集群纳管",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisClusterIDSchema(),
	}
}

func newImportedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取导入 DBM Redis 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisClusterIDSchema(),
		OutputSchema:   dbmRedisOutputSchema(),
	}
}

func newImportedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查导入 DBM Redis 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmRedisClusterIDSchema(),
	}
}

func dbmRedisClusterIDSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"description": "导入纳管：仅需已有 DBM 集群 ID",
		"ui:order":    []string{"bk_biz_id", "cluster_id"},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务 ID", "蓝鲸业务 ID，用于校验集群归属业务"),
			"cluster_id": map[string]interface{}{
				"type":        "string",
				"title":       "集群 ID",
				"description": "DBM 侧 Redis 集群 ID",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^\d+$/.test($self.value) }}`,
						"message":   "DBM 集群 ID 只能包含数字",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 DBM Redis 集群 ID（数字）",
				},
			},
		},
		"required": []string{"cluster_id"},
	}
}

func dbmRedisManagedRuntimeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"description": "托管实例运维入参：须带 component_id（平台注入）。定位集群优先 cluster_id；否则使用 bk_biz_id + cluster_name。",
		"properties": map[string]interface{}{
			"component_id": map[string]interface{}{
				"type":        "string",
				"title":       "组件实例 ID",
				"description": "平台组件实例唯一键，用于幂等与工单关联",
			},
			"cluster_id": map[string]interface{}{
				"type":        "string",
				"title":       "集群 ID",
				"description": "DBM 集群 ID（推荐，与按名查找二选一）",
			},
			"bk_biz_id": map[string]interface{}{
				"type":        "integer",
				"title":       "业务 ID",
				"description": "与 cluster_name 组合，按集群名解析（无 cluster_id 时使用）",
			},
			"cluster_name": map[string]interface{}{
				"type":        "string",
				"title":       "集群名称",
				"description": "与 bk_biz_id 组合，按集群名解析（无 cluster_id 时使用）",
			},
		},
	}
}

func dbmRedisOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":        "string",
				"description": "DBM 集群 ID",
			},
			"domain": map[string]interface{}{
				"type":        "string",
				"description": "访问域名",
			},
			"port": map[string]interface{}{
				"type":        "integer",
				"description": "访问端口",
			},
			"version": map[string]interface{}{
				"type":        "string",
				"description": "Redis 版本",
			},
			"bk_biz_id": map[string]interface{}{
				"type":        "integer",
				"description": "所属业务 ID",
			},
			"create_time": map[string]interface{}{
				"type":        "string",
				"description": "创建时间",
			},
			"ticket_id": map[string]interface{}{
				"type":        "string",
				"description": "关联工单 ID",
			},
			"ticket_url": map[string]interface{}{
				"type":        "string",
				"description": "DBM 单据详情链接",
			},
			"remark": map[string]interface{}{
				"type":        "string",
				"description": "用户在建单时填写的申请备注，等同于 DBM 工单 remark",
			},
			"status": dbmRedisStatusSchema(),
		},
	}
}

func dbmRedisStatusSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"description": "统一状态结构",
		"properties": map[string]interface{}{
			"ready": map[string]interface{}{
				"type":        "boolean",
				"description": "资源是否就绪",
			},
			"phase": map[string]interface{}{
				"type":        "string",
				"description": "当前阶段",
			},
			"message": map[string]interface{}{
				"type":        "string",
				"description": "状态说明",
			},
			"reason": map[string]interface{}{
				"type":        "string",
				"description": "状态原因（可选，用于调试）",
			},
		},
		"required": []string{"ready", "phase"},
	}
}
