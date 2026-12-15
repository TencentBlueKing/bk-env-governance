// Package etcd 定义 Etcd 组件模板。
package etcd

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	defaultImage       = "quay.io/coreos/etcd:v3.6.0"
	defaultStorageSize = "50Gi"
	defaultReplicas    = 3
	clientPort         = 2379
	peerPort           = 2380
	metricsPort        = 8080
)

// EtcdTemplateMeta Etcd 组件共享元信息。
var EtcdTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "etcd",
	DisplayName:   "Etcd 集群",
	Description:   "基于 Kubernetes StatefulSet 部署的托管 etcd 集群，提供 headless Service、持久化存储和统一健康状态。",
	Version:       "v1.0.4",
	Category:      plugin.CategoryMiddleware,
	ComponentType: types.ComponentTypeEtcd,
	Layer:         "component",
	Tags: []string{
		"etcd",
		"kubernetes",
		"statefulset",
		"middleware",
	},
}

func etcdIdentifierSchema() map[string]interface{} {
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
				"title":    "Etcd 名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 etcd",
				},
			},
		},
	}
}

func etcdCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "namespace", "name", "replicas", "storage_size", "image"},
		"ui:order": []string{
			"cluster_id",
			"namespace",
			"name",
			"replicas",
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
				"title":    "Etcd 名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 etcd",
				},
			},
			"replicas": map[string]interface{}{
				"type":    "integer",
				"title":   "副本数",
				"default": defaultReplicas,
				"enum":    []int{1, 3, 5},
				"ui:rules": []interface{}{
					"required",
				},
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "1", "value": 1},
						{"label": "3", "value": 3},
						{"label": "5", "value": 5},
					},
				},
			},
			"storage_size": map[string]interface{}{
				"type":     "string",
				"title":    "存储大小",
				"default":  defaultStorageSize,
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "如 10Gi",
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
				"default":  defaultImage,
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": defaultImage,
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

func etcdOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type":        "string",
				"description": "Etcd 集群名称",
			},
			"namespace": map[string]interface{}{
				"type":        "string",
				"description": "命名空间",
			},
			"service_name": map[string]interface{}{
				"type":        "string",
				"description": "Headless Service 名称",
			},
			"headless_service_dns": map[string]interface{}{
				"type":        "string",
				"description": "Headless Service DNS",
			},
			"client_port": map[string]interface{}{
				"type":        "integer",
				"description": "客户端端口",
			},
			"peer_port": map[string]interface{}{
				"type":        "integer",
				"description": "节点间通信端口",
			},
			"metrics_port": map[string]interface{}{
				"type":        "integer",
				"description": "指标端口",
			},
			"replicas": map[string]interface{}{
				"type":        "integer",
				"description": "期望副本数",
			},
			"ready_replicas": map[string]interface{}{
				"type":        "integer",
				"description": "就绪副本数",
			},
			"member_endpoints": map[string]interface{}{
				"type":        "array",
				"description": "etcd 成员访问地址",
				"items": map[string]interface{}{
					"type": "string",
				},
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

func etcdTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		EtcdTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 Etcd",
				Description: "创建并全生命周期管理 etcd 集群",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建新的 etcd 集群",
						TimeoutSeconds: 300,
						RetryCount:     2,
						InputSchema:    etcdCreateInputSchema(),
						OutputSchema:   etcdOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除 etcd 集群及其 PVC",
						TimeoutSeconds: 180,
						RetryCount:     3,
						InputSchema:    etcdIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取 etcd 集群状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    etcdIdentifierSchema(),
						OutputSchema:   etcdOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查 etcd 集群健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    etcdIdentifierSchema(),
					},
				},
			},
		},
	)
}
