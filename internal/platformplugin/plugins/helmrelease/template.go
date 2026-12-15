// Package helmrelease 定义 Helm Release 组件模板。
package helmrelease

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// HelmReleaseTemplateMeta HelmRelease 组件的共享元信息，供不同 Provider 的实现复用。
var HelmReleaseTemplateMeta = plugin.ComponentTemplateMeta{
	Name:        "helm-release",
	DisplayName: "Helm Release",
	Description: "通过 BCS Helm Manager 管理 Helm Release，支持 Chart 安装、升级、" +
		"卸载和状态查询。Create 和 Update 统一调用 helm upgrade --install 语义。",
	Version:       "v1.0.3",
	Category:      plugin.CategoryApplication,
	ComponentType: types.ComponentTypeHelmRelease,
	Layer:         "application",
	Tags:          []string{"helm", "helm-release", "kubernetes", "application", "chart"},
}

// helmReleaseInputSchema 返回 HelmRelease 输入 Schema（Create/Update 共用）
func helmReleaseInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"project_code", "cluster_id", "namespace", "release_name", "repository", "chart"},
		"ui:order": []string{
			"project_code",
			"cluster_id",
			"namespace",
			"release_name",
			"repository",
			"chart",
			"version",
			"values",
			"args",
			"operator",
		},
		"properties": map[string]interface{}{
			"project_code": map[string]interface{}{
				"type":  "string",
				"title": "BCS 项目代码",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
						"message":   "BCS 项目代码只能包含小写字母、数字和连字符，且不能以连字符开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 项目代码",
				},
			},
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
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"namespace": map[string]interface{}{
				"type":  "string",
				"title": "目标命名空间",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test($self.value) }}`,
						"message":   "命名空间须符合 DNS-1123 规范（小写字母、数字和连字符，不能以连字符开头或结尾）",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入目标命名空间",
				},
			},
			"release_name": map[string]interface{}{
				"type":      "string",
				"title":     "Release 名称",
				"maxLength": 53,
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"pattern": "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$",
						"message": "须符合 DNS-1123 规范（小写字母、数字、连字符，最长 53 字符）",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "须符合 DNS-1123 规范",
				},
			},
			"repository": map[string]interface{}{
				"type":     "string",
				"title":    "Chart 仓库",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "Chart 所属仓库名称",
				},
			},
			"chart": map[string]interface{}{
				"type":     "string",
				"title":    "Chart 名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 Chart 名称",
				},
			},
			"version": map[string]interface{}{
				"type":  "string",
				"title": "Chart 版本",
				"ui:component": map[string]interface{}{
					"placeholder": "不指定则使用最新版本，如 1.0.0",
				},
			},
			"values": map[string]interface{}{
				"type":        "string",
				"title":       "Values 配置",
				"description": "YAML 格式的配置内容，用于覆盖 Chart 默认值",
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        8,
					"placeholder": "请输入 YAML 格式的 Values 配置",
				},
			},
			"args": map[string]interface{}{
				"type":         "array",
				"title":        "额外 Helm 参数",
				"description":  "额外的 Helm 命令行参数",
				"ui:component": map[string]interface{}{"name": "bfArray"},
				"items": map[string]interface{}{
					"type": "string",
					"ui:component": map[string]interface{}{
						"placeholder": "如 --set key=value",
					},
				},
			},
			"operator": map[string]interface{}{
				"type":  "string",
				"title": "操作者",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入操作者 RTX",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value": "{{ $context.currentUser }}",
							},
						},
					},
				},
			},
		},
	}
}

// helmReleaseIdentifierSchema 返回 HelmRelease 标识字段 Schema（Delete/Get/HealthCheck 共用）
func helmReleaseIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"project_code", "cluster_id", "namespace", "release_name"},
		"ui:order": []string{"project_code", "cluster_id", "namespace", "release_name"},
		"properties": map[string]interface{}{
			"project_code": map[string]interface{}{
				"type":  "string",
				"title": "BCS 项目代码",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
						"message":   "BCS 项目代码只能包含小写字母、数字和连字符，且不能以连字符开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 BCS 项目代码",
				},
			},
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
					"placeholder": "请输入 BCS 集群 ID",
				},
			},
			"namespace": map[string]interface{}{
				"type":  "string",
				"title": "目标命名空间",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test($self.value) }}`,
						"message":   "命名空间须符合 DNS-1123 规范（小写字母、数字和连字符，不能以连字符开头或结尾）",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入目标命名空间",
				},
			},
			"release_name": map[string]interface{}{
				"type":     "string",
				"title":    "Release 名称",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 Release 名称",
				},
			},
		},
	}
}

func helmReleaseOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"release_name":  map[string]interface{}{"type": "string", "description": "Helm Release 名称"},
			"namespace":     map[string]interface{}{"type": "string", "description": "所在命名空间"},
			"revision":      map[string]interface{}{"type": "integer", "description": "当前 Release 版本号"},
			"chart":         map[string]interface{}{"type": "string", "description": "Chart 名称"},
			"chart_version": map[string]interface{}{"type": "string", "description": "Chart 版本"},
			"app_version":   map[string]interface{}{"type": "string", "description": "应用版本"},
			"repo":          map[string]interface{}{"type": "string", "description": "Chart 所属仓库"},
			"description":   map[string]interface{}{"type": "string", "description": "Release 描述信息"},
			"notes":         map[string]interface{}{"type": "string", "description": "Release NOTES.txt 输出"},
			"update_time":   map[string]interface{}{"type": "string", "description": "最近更新时间"},
			"status": map[string]interface{}{
				"type":        "object",
				"description": "统一状态结构",
				"properties": map[string]interface{}{
					"ready": map[string]interface{}{"type": "boolean", "description": "资源是否就绪，上层只需判断此字段"},
					"phase": map[string]interface{}{
						"type":        "string",
						"description": "原生状态值：deployed/failed/progressing/terminating/superseded",
					},
					"message": map[string]interface{}{"type": "string", "description": "状态描述信息"},
					"reason":  map[string]interface{}{"type": "string", "description": "状态原因（可选，用于调试）"},
				},
			},
		},
	}
}

// helmReleaseTemplate 返回 Helm Release 组件模版定义
func helmReleaseTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		HelmReleaseTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 HelmRelease",
				Description: "创建并全生命周期管理 Helm Release",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "安装新 Helm Release",
						TimeoutSeconds: 600,
						RetryCount:     2,
						InputSchema:    helmReleaseInputSchema(),
						OutputSchema:   helmReleaseOutputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "升级 Helm Release",
						TimeoutSeconds: 600,
						RetryCount:     2,
						InputSchema:    helmReleaseInputSchema(),
						OutputSchema:   helmReleaseOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "卸载 Helm Release",
						TimeoutSeconds: 300,
						RetryCount:     3,
						InputSchema:    helmReleaseIdentifierSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取 Helm Release 状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    helmReleaseIdentifierSchema(),
						OutputSchema:   helmReleaseOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查 Helm Release 健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    helmReleaseIdentifierSchema(),
					},
				},
			},
		},
	)
}
