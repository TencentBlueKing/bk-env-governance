package sandbox

import (
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// sandboxTemplateMeta 沙箱组件模板元信息。
var sandboxTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "sandbox",
	DisplayName:   "沙箱（PVM）",
	Description:   "基于 BCS 沙箱 CRD 的轻量 MicroVM 资源，提供独立 guest 内核、持久根盘与数据盘。",
	Version:       "v1.4.2",
	Category:      plugin.CategoryCompute,
	ComponentType: types.ComponentTypeSandbox,
	Tags:          []string{"sandbox", "pvm", "microvm", "bcs"},
	Layer:         "resource",
}

func sandboxTemplate(cfg pluginconfig.SandboxConfig) *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		sandboxTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "沙箱实例组",
				Description: "按副本数创建 PVM 沙箱实例，底层集群与命名空间由平台自动管理",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建沙箱实例，登记资产并完成标准运维交付",
						TimeoutSeconds: 3600,
						InputSchema:    managedInputSchema(cfg),
						OutputSchema:   outputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "扩缩容或变更规格/镜像/磁盘/卷（原地重启保留 IP 与持久盘；磁盘仅支持调大与新增数据盘；镜像策略为 reset 时逐台重置根盘）",
						TimeoutSeconds: 3600,
						InputSchema:    managedInputSchema(cfg),
						OutputSchema:   outputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询沙箱实例状态与 IP",
						TimeoutSeconds: 120,
						OutputSchema:   outputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "清理 CMDB 和 BKCC 后回收沙箱实例与包存储卷",
						TimeoutSeconds: 3600,
						OutputSchema:   outputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查全部沙箱实例是否处于 Running 且 Ready 状态",
						TimeoutSeconds: 60,
					},
				},
			},
		},
	)
}

// runtimeEnum 平台支持的沙箱运行时。
func runtimeEnum(_ pluginconfig.SandboxConfig) []string {
	return []string{pluginconfig.SandboxRuntime}
}

func managedInputSchema(cfg pluginconfig.SandboxConfig) map[string]any {
	return map[string]any{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"ui:order": []string{
			"replicas", "runtime", "spec", "image", "image_pull_credential_id", "image_update_policy",
			"root_disk", "data_disks", "volumes",
		},
		"required": []string{"replicas", "spec", "image", "root_disk"},
		"properties": map[string]any{
			"replicas": map[string]any{
				"type": "integer", "title": "实例数量", "minimum": 1, "default": 1,
				"description": "扩容按序号新增实例，缩容优先删除序号最大的实例",
				"x-update":    "in_place",
			},
			"runtime": map[string]any{
				"type": "string", "title": "运行时", "default": runtimeEnum(cfg)[0], "enum": runtimeEnum(cfg),
				"description": "写入 SandboxInstance spec.runtimeClassName",
				"x-update":    "immutable",
			},
			"spec": map[string]any{
				"type": "object", "title": "实例规格", "required": []string{"cpu", "memory"},
				"x-update": "recreate",
				"properties": map[string]any{
					"cpu":    map[string]any{"type": "integer", "title": "CPU 核数", "minimum": 1, "default": 4},
					"memory": map[string]any{"type": "string", "title": "内存", "default": "8Gi", "description": "示例：64Gi"},
				},
			},
			"image": map[string]any{
				"type": "string", "title": "基础镜像",
				"description": "轻量基础系统镜像（OS + 运行库 + /sbin/init）；修改后的生效方式由镜像更新策略决定",
				"x-update":    "recreate",
				"ui:component": map[string]any{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"clearable":   true,
					"placeholder": "请选择推荐镜像或输入自定义镜像地址",
					"datasource": []map[string]any{
						{
							"label": "Ubuntu 22.04（推荐）— hub.tencentyun.com/base/ubuntu:22.04",
							"value": "hub.tencentyun.com/base/ubuntu:22.04",
						},
						{
							"label": "Ubuntu 24.04 — hub.tencentyun.com/base/ubuntu:24.04",
							"value": "hub.tencentyun.com/base/ubuntu:24.04",
						},
						{
							"label": "TencentOS Server 3.1 — mirrors.tencent.com/tlinux/tlinux3.1-minimal:latest",
							"value": "mirrors.tencent.com/tlinux/tlinux3.1-minimal:latest",
						},
					},
				},
			},
			"image_update_policy": map[string]any{
				"type": "string", "title": "镜像更新策略", "default": imagePolicyKeep,
				"enum": []string{imagePolicyKeep, imagePolicyReset},
				"description": "keep：修改镜像仅原地重启，根盘保持不变、新镜像不生效；reset：修改镜像时逐台重建实例，" +
					"用新镜像重置根盘（根盘数据丢失、数据盘保留、实例 IP 变化并重新登记资产与安装 Agent）",
				"x-update": "in_place",
			},
			"image_pull_credential_id": map[string]any{
				"type": "string", "title": "镜像拉取凭证", "x-update": "in_place",
				"ui:component": map[string]any{
					"name": "select", "clearable": true,
					"remoteConfig": map[string]any{
						"url": "{{ '/api/v1/spaces/' + $context.spaceId + " +
							"'/credentials?type=generic&status=active&pageSize=100' }}",
						"method": "GET", "dataMapping": map[string]any{"dataKey": "credentials", "labelKey": "name", "valueKey": "id"},
					},
				},
				"ui:reactions": []map[string]any{{"lifetime": "init", "then": map[string]any{
					"actions": []string{"{{ $context.spaceId && $loadDataSource() }}"},
				}}},
			},
			"root_disk": map[string]any{
				"type": "object", "title": "根盘", "required": []string{"size"},
				"properties": map[string]any{
					"size": map[string]any{
						"type": "string", "title": "根盘大小", "default": "100Gi",
						"description": "仅允许调大（等待底层 PVC 扩容完成后重启生效），不支持缩小", "x-update": "in_place",
					},
					"retain_on_delete": map[string]any{
						"type": "boolean", "title": "删除时保留磁盘", "default": false,
					},
				},
			},
			"data_disks": map[string]any{
				"type":        "array",
				"title":       "数据盘",
				"description": "可选 ext4 数据盘，用于存放解压后的游戏目录；创建后支持新增数据盘或调大容量，不支持移除已有数据盘、缩小或修改挂载路径",
				"x-update":    "recreate",
				"items": map[string]any{
					"type": "object", "required": []string{"name", "mount_path", "size"},
					"properties": map[string]any{
						"name":       map[string]any{"type": "string", "title": "名称", "description": "小写字母开头，最长 20 位"},
						"mount_path": map[string]any{"type": "string", "title": "挂载路径", "default": "/data"},
						"size":       map[string]any{"type": "string", "title": "大小", "default": "100Gi"},
					},
				},
			},
			"volumes": map[string]any{
				"type": "array", "title": "共享包存储", "description": "以静态 NFS PV/PVC 挂载 CFS，可引用 package-store 组件输出",
				"x-update": "recreate",
				"items": map[string]any{
					"type": "object", "required": []string{"name", "nfs", "mount_path"},
					"properties": map[string]any{
						"name": map[string]any{"type": "string", "title": "名称", "description": "小写字母开头，最长 20 位"},
						"nfs": map[string]any{
							"type": "string", "title": "NFS 地址", "description": "server:/path，如 {{ .pkg_store.nfs }}",
						},
						"mount_path": map[string]any{"type": "string", "title": "挂载路径"},
						"read_only":  map[string]any{"type": "boolean", "title": "只读", "default": true},
					},
				},
			},
		},
	}
}

func outputSchema() map[string]any {
	str := func(title string) map[string]any { return map[string]any{"type": "string", "title": title} }
	return map[string]any{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]any{
			"sandbox_operation": str("沙箱操作类型"),
			"bk_biz_id": map[string]any{
				"type": "integer", "title": "交付业务 ID",
				"description": "实例登记与 Agent 安装所属的蓝鲸业务，应用经 JOB 执行时使用",
			},
			"ips": map[string]any{
				"type": "array", "title": "实例 IP 列表", "items": map[string]any{"type": "string"},
			},
			"hosts": map[string]any{
				"type":        "array",
				"title":       "主机列表",
				"description": "沙箱实例名称、IP 与运行状态",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":     str("实例名"),
						"asset_id": str("内部 CMDB 固资号"),
						"task_id":  str("标准运维任务号"),
						"task_url": str("标准运维任务链接"),
						"cloud_id": str("云实例 ID（沙箱为空）"),
						"ip":       str("实例 IP"),
						"status":   str("实例阶段"),
						"ready":    map[string]any{"type": "boolean", "title": "实例是否就绪"},
						"agent_status": map[string]any{
							"type": "string", "title": "Agent 安装状态",
							"enum":        []string{agentPending, agentInstalling, agentInstalled, agentFailed},
							"description": "installed 表示标准运维安装流程完成，不表示实时在线状态",
						},
					},
				},
			},
			"status": map[string]any{
				"type": "object", "title": "组件状态",
				"properties": map[string]any{
					"ready":   map[string]any{"type": "boolean", "title": "是否就绪"},
					"phase":   str("状态阶段"),
					"message": str("状态消息"),
				},
			},
		},
	}
}
