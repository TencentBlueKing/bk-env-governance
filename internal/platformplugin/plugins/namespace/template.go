// Package namespace 定义 Namespace 组件模板。
package namespace

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// NamespaceTemplateMeta 命名空间组件的共享元信息，供不同 Provider 的实现复用。
var NamespaceTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "namespace",
	DisplayName:   "Kubernetes 命名空间",
	Description:   "K8S 原生 Namespace 资源，提供工作负载的逻辑隔离空间。支持创建新命名空间或导入已有命名空间。",
	Version:       "v1.0.1",
	Category:      plugin.CategoryBase,
	ComponentType: types.ComponentTypeNamespace,
	Tags:          []string{"namespace", "kubernetes", "infrastructure"},
}

// clusterIDRules 集群 ID 校验规则（各 Schema 共用）
func clusterIDRules() []interface{} {
	return []interface{}{
		"required",
		map[string]interface{}{
			"validator": `{{ /^[A-Za-z0-9][A-Za-z0-9-]*$/.test($self.value) }}`,
			"message":   "集群 ID 只能包含字母、数字和连字符，不允许空格或特殊字符",
		},
	}
}

// dns1123Rules DNS-1123 命名规则（namespace/name 共用）
func dns1123Rules() []interface{} {
	return []interface{}{
		"required",
		map[string]interface{}{
			"validator": `{{ $self.value.length <= 63 && /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test($self.value) }}`,
			"message":   "须符合 DNS-1123 规范（小写字母、数字、连字符），长度不超过 63",
		},
	}
}

// namespaceIdentifierSchema 返回 Namespace 标识字段 Schema（Delete/Get/HealthCheck 共用）
func namespaceIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "name"},
		"ui:order": []string{"cluster_id", "name"},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":     "string",
				"title":    "BCS 集群 ID",
				"ui:rules": clusterIDRules(),
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"name": map[string]interface{}{
				"type":     "string",
				"title":    "命名空间名称",
				"ui:rules": dns1123Rules(),
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 my-namespace",
				},
			},
		},
	}
}

func namespaceOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name":               map[string]interface{}{"type": "string", "description": "命名空间名称"},
			"creation_timestamp": map[string]interface{}{"type": "string", "description": "创建时间"},
			"status": map[string]interface{}{
				"type":        "object",
				"description": "统一状态结构",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean", "description": "资源是否就绪，上层只需判断此字段"},
					"phase":   map[string]interface{}{"type": "string", "description": "原生状态值：Active/Terminating"},
					"message": map[string]interface{}{"type": "string", "description": "状态描述信息"},
					"reason":  map[string]interface{}{"type": "string", "description": "状态原因（可选，用于调试）"},
				},
			},
		},
	}
}

func namespaceImportedCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "name"},
		"ui:order": []string{"cluster_id", "name"},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":     "string",
				"title":    "BCS 集群 ID",
				"ui:rules": clusterIDRules(),
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"name": map[string]interface{}{
				"type":     "string",
				"title":    "命名空间名称",
				"ui:rules": dns1123Rules(),
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 my-namespace",
				},
			},
		},
	}
}

func namespaceManagedCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"cluster_id", "name"},
		"ui:order": []string{"cluster_id", "name", "labels", "annotations"},
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":     "string",
				"title":    "BCS 集群 ID",
				"ui:rules": clusterIDRules(),
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"name": map[string]interface{}{
				"type":     "string",
				"title":    "命名空间名称",
				"ui:rules": dns1123Rules(),
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范，如 my-namespace",
				},
			},
			"labels": map[string]interface{}{
				"type":  "object",
				"title": "命名空间标签",
				"additionalProperties": map[string]interface{}{
					"type": "string",
				},
			},
			"annotations": map[string]interface{}{
				"type":  "object",
				"title": "命名空间注解",
				"additionalProperties": map[string]interface{}{
					"type": "string",
				},
			},
		},
	}
}

// namespaceTemplate 返回 Namespace 组件模版定义
func namespaceTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		NamespaceTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管命名空间",
				Description: "创建并全生命周期管理命名空间；删除时真正删除 K8S 资源",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建新命名空间",
						TimeoutSeconds: 60,
						RetryCount:     3,
						InputSchema:    namespaceManagedCreateInputSchema(),
						OutputSchema:   namespaceOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除命名空间",
						TimeoutSeconds: 120,
						RetryCount:     3,
						InputSchema:    namespaceIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取命名空间状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    namespaceIdentifierSchema(),
						OutputSchema:   namespaceOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查命名空间健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    namespaceIdentifierSchema(),
					},
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入命名空间",
				Description: "导入已有命名空间，验证存在后纳管；删除时仅解除纳管",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "导入已有命名空间",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    namespaceImportedCreateInputSchema(),
						OutputSchema:   namespaceOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除命名空间纳管",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    namespaceIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取命名空间状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    namespaceIdentifierSchema(),
						OutputSchema:   namespaceOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查命名空间健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    namespaceIdentifierSchema(),
					},
				},
			},
		},
	)
}
