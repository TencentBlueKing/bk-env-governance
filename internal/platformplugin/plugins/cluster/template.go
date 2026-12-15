// Package cluster 定义 BCS 集群组件模板。
package cluster

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// ClusterTemplateMeta 集群组件的共享元信息，供不同 Provider 的实现复用。
var ClusterTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "cluster",
	DisplayName:   "BCS 集群",
	Description:   "导入已有 BCS 容器集群或创建 BCS 托管集群，验证连接性后作为其他组件的基础设施依赖。",
	Version:       "v1.0.5",
	Category:      plugin.CategoryBase,
	ComponentType: types.ComponentTypeCluster,
	Layer:         "resource",
	Tags:          []string{"cluster", "bcs", "kubernetes", "infrastructure"},
}

// clusterIdentifierSchema 返回 Cluster 标识字段 Schema（Create/Delete/Get 共用）
func clusterIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id"},
		"ui:order": []string{"cluster_id"},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":  "string",
				"title": "BCS 集群 ID",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[A-Za-z0-9][A-Za-z0-9-]*$/.test($self.value) }}`,
						"message":   "集群 ID 只能包含字母、数字和连字符，不允许空格或特殊字符",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID，如 BCS-K8S-00001",
				},
			},
		},
	}
}

func clusterManagedCreateSchema() map[string]interface{} {
	fields := []string{"project_id", "cluster_name", "environment", "region", "vpc_id", "version", "nodes"}
	environmentOptions := []map[string]interface{}{
		{"label": "开发环境", "value": "stag"},
		{"label": "测试环境", "value": "debug"},
		{"label": "生产环境", "value": "prod"},
	}
	versionOptions := []map[string]interface{}{
		{"label": "1.30.0", "value": "1.30.0"},
		{"label": "1.32.2", "value": "1.32.2"},
		{"label": "1.34.1", "value": "1.34.1"},
	}
	return map[string]interface{}{
		"type":     "object",
		"required": fields,
		"ui:order": fields,
		"properties": map[string]interface{}{
			"project_id": map[string]interface{}{
				"type":  "string",
				"title": "BCS 项目 ",
			},
			"cluster_name": map[string]interface{}{
				"type":  "string",
				"title": "集群名称",
			},
			"environment": map[string]interface{}{
				"type":    "string",
				"title":   "集群环境",
				"default": "stag",
				"enum":    []string{"stag", "debug", "prod"},
				"ui:component": map[string]interface{}{
					"name":       "select",
					"datasource": environmentOptions,
				},
			},
			"region": map[string]interface{}{
				"type":  "string",
				"title": "地域",
			},
			"vpc_id": map[string]interface{}{
				"type":  "string",
				"title": "VPC ID",
			},
			"version": map[string]interface{}{
				"type":    "string",
				"title":   "Kubernetes 版本",
				"default": "1.30.0",
				"enum":    []string{"1.30.0", "1.32.2", "1.34.1"},
				"ui:component": map[string]interface{}{
					"name":       "select",
					"datasource": versionOptions,
				},
			},
			"nodes": map[string]interface{}{
				"type":      "array",
				"title":     "节点 IP 列表",
				"minItems":  float64(1),
				"showIndex": false,
				"items": map[string]interface{}{
					"type": "string",
				},
			},
		},
	}
}

func clusterOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"cluster_id":   map[string]interface{}{"type": "string", "description": "BCS 集群 ID"},
			"cluster_name": map[string]interface{}{"type": "string", "description": "集群名称（从 BCS API 获取）"},
			"region":       map[string]interface{}{"type": "string", "description": "集群区域（从 BCS API 获取）"},
			"vpc_id":       map[string]interface{}{"type": "string", "description": "VPC ID"},
			"project_id":   map[string]interface{}{"type": "string", "description": "BCS 项目 ID"},
			"business_id":  map[string]interface{}{"type": "string", "description": "业务 ID"},
			"task_id":      map[string]interface{}{"type": "string", "description": "BCS 创建任务 ID"},
			"status": map[string]interface{}{
				"type":        "object",
				"description": "统一状态结构",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean", "description": "资源是否就绪，上层只需判断此字段"},
					"phase":   map[string]interface{}{"type": "string", "description": "原生状态值：RUNNING/STOPPED/FAILED/UNKNOWN 等"},
					"message": map[string]interface{}{"type": "string", "description": "状态描述信息"},
					"reason":  map[string]interface{}{"type": "string", "description": "状态原因（可选，用于调试）"},
				},
			},
		},
	}
}

// clusterTemplate 返回 BCS 集群组件模版定义
func clusterTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		ClusterTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeImported: {
				Title:       "导入集群",
				Description: "导入已有 BCS 集群，验证连接性后纳管",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "导入已有 BCS 集群",
						TimeoutSeconds: 60,
						RetryCount:     3,
						InputSchema:    clusterIdentifierSchema(),
						OutputSchema:   clusterOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除集群纳管",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    clusterIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取集群信息",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    clusterIdentifierSchema(),
						OutputSchema:   clusterOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查集群健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
					},
				},
			},
			types.InstanceTypeManaged: {
				Title:       "托管集群",
				Description: "创建 BCS 托管集群，返回集群 ID",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建 BCS 托管集群",
						TimeoutSeconds: 60,
						RetryCount:     3,
						InputSchema:    clusterManagedCreateSchema(),
						OutputSchema:   clusterOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除托管集群组件记录",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    clusterIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取托管集群信息",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    clusterIdentifierSchema(),
						OutputSchema:   clusterOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查集群健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
					},
				},
			},
		},
	)
}
