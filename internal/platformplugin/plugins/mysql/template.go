// Package mysql 定义 MySQL 组件模板。
package mysql

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	defaultMySQLImage        = "mysql:8.0"
	defaultMySQLStorageSize  = "20Gi"
	defaultMySQLPort         = int32(3306)
	defaultMySQLArchitecture = "standalone"
)

// MySQLTemplateMeta MySQL 组件的共享元信息。
var MySQLTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "mysql",
	DisplayName:   "MySQL 容器版",
	Description:   "基于 Kubernetes StatefulSet 部署的托管 MySQL 单实例，使用 VolumeClaimTemplates 持久化数据。",
	Version:       "v2.0.4",
	Category:      plugin.CategoryDatabase,
	ComponentType: types.ComponentTypeMySQL,
	Layer:         "component",
	Tags:          []string{"mysql", "database", "statefulset", "middleware"},
}

func mysqlIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "namespace", "name"},
		"ui:order": []string{"cluster_id", "namespace", "name"},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":     "string",
				"title":    "BCS 集群 ID",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"namespace": map[string]interface{}{
				"type":     "string",
				"title":    "目标命名空间",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入目标命名空间",
				},
			},
			"name": map[string]interface{}{
				"type":     "string",
				"title":    "实例名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 mysql",
				},
			},
		},
	}
}

func mysqlCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "namespace", "name", "username", "password", "database", "storage_size", "image"},
		"ui:order": []string{
			"cluster_id",
			"namespace",
			"name",
			"architecture",
			"username",
			"password",
			"database",
			"port",
			"storage_size",
			"storage_class_name",
			"image",
			"resources",
		},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":     "string",
				"title":    "BCS 集群 ID",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"namespace": map[string]interface{}{
				"type":     "string",
				"title":    "目标命名空间",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入目标命名空间",
				},
			},
			"name": map[string]interface{}{
				"type":     "string",
				"title":    "实例名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 mysql",
				},
			},
			"architecture": map[string]interface{}{
				"type":    "string",
				"title":   "部署架构",
				"default": defaultMySQLArchitecture,
				"enum":    []string{"standalone"},
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "单实例", "value": "standalone"},
					},
				},
			},
			"username": map[string]interface{}{
				"type":     "string",
				"title":    "数据库用户名",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入数据库用户名",
				},
			},
			"password": map[string]interface{}{
				"type":     "string",
				"title":    "数据库密码",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"type":        "password",
					"placeholder": "请输入数据库密码",
				},
			},
			"database": map[string]interface{}{
				"type":     "string",
				"title":    "数据库名",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入数据库名",
				},
			},
			"port": map[string]interface{}{
				"type":    "integer",
				"title":   "数据库端口",
				"default": int(defaultMySQLPort),
				"ui:component": map[string]interface{}{
					"placeholder": "默认 3306",
				},
			},
			"storage_size": map[string]interface{}{
				"type":     "string",
				"title":    "存储大小",
				"default":  defaultMySQLStorageSize,
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "如 20Gi",
				},
			},
			"storage_class_name": map[string]interface{}{
				"type":        "string",
				"title":       "存储类名称",
				"description": "StorageClass 名称，为空时使用集群默认 StorageClass",
				"ui:component": map[string]interface{}{
					"placeholder": "如 cbs, standard, local-path",
				},
			},
			"image": map[string]interface{}{
				"type":     "string",
				"title":    "镜像",
				"default":  defaultMySQLImage,
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": defaultMySQLImage,
				},
			},
			"resources": map[string]interface{}{
				"type":        "object",
				"title":       "资源配置",
				"description": "容器资源配置（requests/limits），仅创建时生效",
				"ui:order":    []string{"requests", "limits"},
				"properties": map[string]interface{}{
					"requests": map[string]interface{}{
						"type":     "object",
						"title":    "资源请求",
						"ui:order": []string{"cpu", "memory"},
						"properties": map[string]interface{}{
							"cpu": map[string]interface{}{
								"type":  "string",
								"title": "CPU 请求",
								"ui:rules": []interface{}{
									map[string]interface{}{
										"validator": `{{ !$self.value || /^[0-9]+m$|^[0-9]+(\.[0-9]+)?$/.test($self.value) }}`,
										"message":   "CPU 格式如 100m 或 0.5",
									},
								},
								"ui:component": map[string]interface{}{
									"placeholder": "如 100m",
								},
							},
							"memory": map[string]interface{}{
								"type":  "string",
								"title": "内存请求",
								"ui:rules": []interface{}{
									map[string]interface{}{
										"validator": `{{ !$self.value || /^[0-9]+(Ki|Mi|Gi|Ti|Pi|Ei|k|M|G|T|P|E)?$/.test($self.value) }}`,
										"message":   "内存格式如 128Mi、1Gi",
									},
								},
								"ui:component": map[string]interface{}{
									"placeholder": "如 128Mi",
								},
							},
						},
					},
					"limits": map[string]interface{}{
						"type":     "object",
						"title":    "资源限制",
						"ui:order": []string{"cpu", "memory"},
						"properties": map[string]interface{}{
							"cpu": map[string]interface{}{
								"type":  "string",
								"title": "CPU 限制",
								"ui:rules": []interface{}{
									map[string]interface{}{
										"validator": `{{ !$self.value || /^[0-9]+m$|^[0-9]+(\.[0-9]+)?$/.test($self.value) }}`,
										"message":   "CPU 格式如 500m 或 1",
									},
								},
								"ui:component": map[string]interface{}{
									"placeholder": "如 500m",
								},
							},
							"memory": map[string]interface{}{
								"type":  "string",
								"title": "内存限制",
								"ui:rules": []interface{}{
									map[string]interface{}{
										"validator": `{{ !$self.value || /^[0-9]+(Ki|Mi|Gi|Ti|Pi|Ei|k|M|G|T|P|E)?$/.test($self.value) }}`,
										"message":   "内存格式如 256Mi、2Gi",
									},
								},
								"ui:component": map[string]interface{}{
									"placeholder": "如 256Mi",
								},
							},
						},
					},
				},
			},
		},
	}
}

func mysqlOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type":        "string",
				"description": "MySQL 实例名称",
			},
			"namespace": map[string]interface{}{
				"type":        "string",
				"description": "命名空间",
			},
			"service_name": map[string]interface{}{
				"type":        "string",
				"description": "Headless Service 名称",
			},
			"service_dns": map[string]interface{}{
				"type":        "string",
				"description": "Service DNS 地址",
			},
			"host": map[string]interface{}{
				"type":        "string",
				"description": "兼容字段，等同于 service_dns",
			},
			"port": map[string]interface{}{
				"type":        "integer",
				"description": "数据库端口",
			},
			"replicas": map[string]interface{}{
				"type":        "integer",
				"description": "期望副本数",
			},
			"ready_replicas": map[string]interface{}{
				"type":        "integer",
				"description": "就绪副本数",
			},
			"status": map[string]interface{}{
				"type":        "object",
				"description": "统一状态结构",
				"properties": map[string]interface{}{
					"ready": map[string]interface{}{
						"type":        "boolean",
						"description": "资源是否就绪",
					},
					"phase": map[string]interface{}{
						"type":        "string",
						"description": "平台状态值",
					},
					"message": map[string]interface{}{
						"type":        "string",
						"description": "状态描述",
					},
					"reason": map[string]interface{}{
						"type":        "string",
						"description": "状态原因",
					},
				},
			},
		},
	}
}

func mysqlTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		MySQLTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 MySQL",
				Description: "创建并全生命周期管理 MySQL 单实例",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建新的 MySQL 实例",
						TimeoutSeconds: 600,
						RetryCount:     3,
						InputSchema:    mysqlCreateInputSchema(),
						OutputSchema:   mysqlOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除 MySQL 实例及其 PVC",
						TimeoutSeconds: 180,
						RetryCount:     3,
						InputSchema:    mysqlIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取 MySQL 实例状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    mysqlIdentifierSchema(),
						OutputSchema:   mysqlOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查 MySQL 实例健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    mysqlIdentifierSchema(),
					},
				},
			},
		},
	)
}
