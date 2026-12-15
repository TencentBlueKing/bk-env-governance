package kafkadbm

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var dbmKafkaMeta = plugin.ComponentTemplateMeta{
	Name:          "kafka",
	DisplayName:   "DBM Kafka",
	Description:   "基于蓝鲸 DBM 的 Kafka 集群，支持托管创建与导入纳管。",
	Version:       "v1.2.1",
	Category:      plugin.CategoryMiddleware,
	ComponentType: types.ComponentTypeKafka,
	Layer:         "component",
	Tags:          []string{"kafka", "mq", "dbm", "middleware"},
}

func dbmKafkaTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		dbmKafkaMeta,
		plugin.ProviderTemplateExt{
			Provider: types.ProviderDBM,
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 Kafka",
				Description: "通过 DBM 创建并全生命周期管理 Kafka 集群",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newManagedCreateAction(),
					Delete:      newManagedDeleteAction(),
					Get:         newManagedGetAction(),
					HealthCheck: newManagedHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 Kafka",
				Description: "导入已有 DBM Kafka 集群，仅做状态管理与纳管解绑",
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

func newManagedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "通过 DBM 创建新的 Kafka 集群",
		TimeoutSeconds: 1900,
		RetryCount:     3,
		InputSchema:    dbmKafkaManagedInputSchema(),
		OutputSchema:   dbmKafkaOutputSchema(),
	}
}

func dbmKafkaManagedInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"ui:order": []string{
			"bk_biz_id",
			"zookeeper_spec_id",
			"broker_spec_id",
			"broker_count",
			"db_version",
			"db_app_abbr",
			"cluster_name",
			"bk_cloud_id",
			"city_code",
			"replication_num",
			"partition_num",
			"retention_hours",
			"retention_bytes",
			"no_security",
		},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"zookeeper_spec_id": map[string]interface{}{
				"type":        "integer",
				"title":       "Zookeeper 规格 ID",
				"description": "DBM 资源池中的 Zookeeper 机器规格 ID（正整数）",
				"minimum":     1,
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ Number.isInteger($self.value) && $self.value > 0 }}`,
						"message":   "Zookeeper 规格 ID 必须为正整数",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 631",
				},
			},
			"broker_spec_id": map[string]interface{}{
				"type":        "integer",
				"title":       "Broker 规格 ID",
				"description": "DBM 资源池中的 Broker 机器规格 ID（正整数）",
				"minimum":     1,
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ Number.isInteger($self.value) && $self.value > 0 }}`,
						"message":   "Broker 规格 ID 必须为正整数",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 629",
				},
			},
			"broker_count": map[string]interface{}{
				"type":        "integer",
				"title":       "Broker 节点数",
				"description": "Broker 节点数，默认 2；必须 ≥ 副本数。副本数增大时若当前值不足会自动抬升并提示。",
				"default":     2,
				"minimum":     1,
				"ui:component": map[string]interface{}{
					"placeholder": "默认 2",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "replication_num",
						"if":     `{{ Number($self.value) < Number($dep[0].value) }}`,
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value": `{{ Number($dep[0].value) }}`,
							},
							"message": "Broker 节点数已自动抬升为与副本数一致",
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{},
						},
					},
				},
				"ui:rules": []interface{}{
					map[string]interface{}{
						// 副本数缺省按 1，避免空值导致比较失效。
						"validator": "{{ Number($self.value) >= Number(($rootData.replication_num != null" +
							" && $rootData.replication_num !== '') ? $rootData.replication_num : 1) }}",
						"message": "Broker 节点数必须 ≥ 副本数",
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
					"placeholder": "如 my-kafka-cluster",
				},
			},
			"db_version": map[string]interface{}{
				"type":        "string",
				"title":       "Kafka版本",
				"description": "Kafka 版本",
				"enum":        []string{"2.4.0"},
				"default":     "2.4.0",
			},
			"bk_cloud_id": map[string]interface{}{
				"type":        "integer",
				"title":       "云区域",
				"description": "云区域 ID，0 表示直连区域",
				"default":     0,
			},
			"city_code": map[string]interface{}{
				"type":        "string",
				"title":       "地域",
				"description": "城市/地域编码",
				"default":     "default",
			},
			"replication_num": map[string]interface{}{
				"type":        "integer",
				"title":       "副本数",
				"description": "Kafka 副本数",
				"default":     1,
			},
			"partition_num": map[string]interface{}{
				"type":        "integer",
				"title":       "分区数",
				"description": "Kafka 默认分区数",
				"default":     4,
			},
			"retention_hours": map[string]interface{}{
				"type":        "integer",
				"title":       "保留时长",
				"description": "消息保留时长（小时），168 = 7天",
				"default":     168,
			},
			"retention_bytes": map[string]interface{}{
				"type":        "integer",
				"title":       "保留字节",
				"description": "消息保留字节数（-1 为不限制）",
				"default":     -1,
			},
			"no_security": map[string]interface{}{
				"type":        "integer",
				"title":       "安全认证",
				"description": "是否禁用安全认证（0=启用, 1=禁用）",
				"default":     0,
			},
		},
		"required": []string{
			"bk_biz_id", "db_app_abbr", "cluster_name", "db_version", "no_security",
			"zookeeper_spec_id", "broker_spec_id",
		},
	}
}

func newManagedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "删除 DBM Kafka 集群",
		TimeoutSeconds: 300,
		RetryCount:     3,
		InputSchema:    dbmKafkaManagedRuntimeSchema(),
	}
}

func newManagedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取 DBM Kafka 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaManagedRuntimeSchema(),
		OutputSchema:   dbmKafkaOutputSchema(),
	}
}

func newManagedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查 DBM Kafka 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaManagedRuntimeSchema(),
	}
}

func newImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "导入已有 DBM Kafka 集群",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaClusterIDSchema(),
		OutputSchema:   dbmKafkaOutputSchema(),
	}
}

func newImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "解除 DBM Kafka 集群纳管",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaClusterIDSchema(),
	}
}

func newImportedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取导入 DBM Kafka 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaClusterIDSchema(),
		OutputSchema:   dbmKafkaOutputSchema(),
	}
}

func newImportedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查导入 DBM Kafka 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmKafkaClusterIDSchema(),
	}
}

func dbmKafkaClusterIDSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"ui:order": []string{"bk_biz_id", "cluster_id"},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务 ID", "蓝鲸业务 ID，用于校验集群归属业务"),
			"cluster_id": map[string]interface{}{
				"type":        "string",
				"title":       "集群 ID",
				"description": "DBM 集群 ID",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^\d+$/.test($self.value) }}`,
						"message":   "DBM 集群 ID 只能包含数字",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 DBM Kafka 集群 ID（数字）",
				},
			},
		},
		"required": []string{"cluster_id"},
	}
}

func dbmKafkaManagedRuntimeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
	}
}

func dbmKafkaOutputSchema() map[string]interface{} {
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
				"description": "Kafka 版本",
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
			"status": dbmKafkaStatusSchema(),
		},
	}
}

func dbmKafkaStatusSchema() map[string]interface{} {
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
