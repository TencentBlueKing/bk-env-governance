package binaryapp

import (
	"fmt"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// 路径类字段的 Schema 正则：后端校验器基于 Go regexp（不支持前瞻），
// 禁止 `..` 等规则由业务校验（spec 子包）保证。
const (
	filePathPattern  = `^/.*[^/]$`
	subFolderPattern = `^/`
	fileModeSchema   = `^0[0-7]{3}$`
	scriptNameSchema = `^[a-z][a-z0-9_]{0,31}$`
)

// binaryAppTemplateMeta 二进制应用模板元信息。
var binaryAppTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "binary-app",
	DisplayName:   "二进制应用",
	Description:   "将二进制制品部署到 cvm / sandbox 载体主机：支持镜像更新、分发更新（bkrepo / 源主机）与 CFS 轻量化更新，按操作执行具名脚本序列。",
	Version:       "v1.2.1",
	Category:      plugin.CategoryApplication,
	ComponentType: types.ComponentTypeBinaryApp,
	Tags:          []string{"application", "binary", "cvm", "sandbox"},
	Layer:         "application",
	Application: &componentpb.ApplicationDefinition{
		Flow:                "binary",
		CarrierTypes:        []string{app.CarrierCVM, app.CarrierSandbox},
		EndpointKind:        "instances",
		DynamicReleaseSteps: true,
	},
}

func binaryAppTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		binaryAppTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "二进制应用",
				Description: "按发布步骤在载体全部主机上准备制品包、下发配置并执行部署脚本",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "准备制品包、下发配置并执行创建序列",
						TimeoutSeconds: 60,
						InputSchema:    inputSchema(),
						OutputSchema:   outputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "准备制品包、下发配置并执行更新序列",
						TimeoutSeconds: 60,
						InputSchema:    inputSchema(),
						OutputSchema:   outputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询应用（输出由发布步骤产生）",
						TimeoutSeconds: 60,
						OutputSchema:   outputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "执行删除序列并清理平台挂载",
						TimeoutSeconds: 60,
					},
					CustomActions: binaryAppCustomActions(),
				},
			},
		},
	)
}

func binaryAppCustomActions() []*plugin.CustomActionDefinition {
	return []*plugin.CustomActionDefinition{
		{
			Name:             customActionRunScript,
			Description:      "从空间配置集选择脚本，在应用部署载体主机上执行",
			ApplicableStatus: []string{"running"},
			TimeoutSeconds:   maxCustomScriptTimeoutSeconds + 60,
			InputSchema:      runScriptInputSchema(),
		},
		{
			Name: app.ActionStop,
			Description: "停止应用进程（优先执行 deploy.sequences.stop，未配置时回退执行同名脚本 stop）；" +
				"脚本须满足幂等要求（重试从首脚本重跑，且若 update 序列也含 stop 时会幂等重入）",
			ApplicableStatus: []string{"running"},
			TimeoutSeconds:   app.MaxOperationActionTimeoutSeconds,
			InputSchema:      lifecycleActionInputSchema(),
		},
		{
			Name: app.ActionStart,
			Description: "启动应用进程（优先执行 deploy.sequences.start，未配置时回退执行同名脚本 start）；" +
				"脚本须满足幂等要求（重试从首脚本重跑）",
			ApplicableStatus: []string{"running"},
			TimeoutSeconds:   app.MaxOperationActionTimeoutSeconds,
			InputSchema:      lifecycleActionInputSchema(),
		},
	}
}

func lifecycleActionInputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target_ips": map[string]any{
				"type":  "array",
				"title": "目标主机 IP",
				"items": map[string]any{"type": "string"},
			},
			"timeout_seconds": map[string]any{
				"type":        "integer",
				"title":       "动作总超时预算（秒）",
				"description": "整个 stop / start 动作的总超时预算（30 ~ 7200 秒）；省略时按各脚本自身超时执行",
				"minimum":     minLifecycleActionTimeoutSeconds,
				"maximum":     maxLifecycleActionTimeoutSeconds,
			},
		},
	}
}

func runScriptInputSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"configset", "file"},
		"properties": map[string]any{
			"configset": map[string]any{
				"type":      "string",
				"title":     "配置集",
				"minLength": 1,
			},
			"file": map[string]any{
				"type":      "string",
				"title":     "脚本文件",
				"minLength": 1,
			},
			"args": map[string]any{
				"type":     "array",
				"title":    "脚本参数",
				"maxItems": maxCustomScriptArgs,
				"items":    map[string]any{"type": "string"},
			},
			"env": map[string]any{
				"type":                 "object",
				"title":                "环境变量",
				"additionalProperties": map[string]any{"type": "string"},
			},
			"target_ips": map[string]any{
				"type":  "array",
				"title": "目标主机 IP",
				"items": map[string]any{"type": "string"},
			},
			"timeout_seconds": map[string]any{
				"type":    "integer",
				"title":   "超时（秒）",
				"default": app.DefaultScriptTimeoutSeconds,
				"minimum": minCustomScriptTimeoutSeconds,
				"maximum": maxCustomScriptTimeoutSeconds,
			},
		},
	}
}

func str(title string, extra ...any) map[string]any {
	s := map[string]any{"type": "string", "title": title}
	for i := 0; i+1 < len(extra); i += 2 {
		s[extra[i].(string)] = extra[i+1]
	}
	return s
}

func inputSchema() map[string]any {
	return map[string]any{
		"$schema":  "http://json-schema.org/draft-07/schema#",
		"type":     "object",
		"ui:order": []string{"carrier", "package", "config_templates", "deploy"},
		"required": []string{"carrier", "package"},
		"properties": map[string]any{
			"carrier":          carrierSchema(),
			"package":          packageSchema(),
			"config_templates": configTemplatesSchema(),
			"deploy":           deploySchema(),
		},
	}
}

func carrierSchema() map[string]any {
	return map[string]any{
		"type": "object", "title": "部署载体", "required": []string{"type", "name"},
		"description": "创建后不可修改",
		"properties": map[string]any{
			"type": str("载体类型", "enum", []string{app.CarrierCVM, app.CarrierSandbox},
				"x-update", "immutable", "x-ref", "forbid"),
			"name": str("载体组件名", "description", "同环境内的 cvm / sandbox 组件名",
				"x-update", "immutable", "x-ref", "forbid"),
		},
	}
}

func packageTargetReactions() []map[string]any {
	return []map[string]any{
		{
			"lifetime": "init",
			"then": map[string]any{"state": map[string]any{
				"visible": "{{ !!($rootData.package && ($rootData.package.source === 'bkrepo' || " +
					"$rootData.package.source === 'host' || $rootData.package.source === 'cfs')) }}",
			}},
		},
		{
			"source": []string{"package.source"},
			"then": map[string]any{"state": map[string]any{
				"visible": "{{ $dep[0].value === 'bkrepo' || $dep[0].value === 'host' || $dep[0].value === 'cfs' }}",
			}},
		},
	}
}

func packageSourceReactions(source string) []map[string]any {
	return []map[string]any{
		{
			"lifetime": "init",
			"then": map[string]any{"state": map[string]any{
				"visible": fmt.Sprintf("{{ !!($rootData.package && $rootData.package.source === '%s') }}", source),
			}},
		},
		{
			"source": []string{"package.source"},
			"then": map[string]any{"state": map[string]any{
				"visible": fmt.Sprintf("{{ $dep[0].value === '%s' }}", source),
			}},
		},
	}
}

func packageSchema() map[string]any {
	return map[string]any{
		"type": "object", "title": "制品包", "required": []string{"source", "version"},
		"ui:order": []string{"source", "version", "target", "bkrepo", "host", "cfs"},
		"properties": map[string]any{
			"source": str("包来源",
				"enum", []string{app.SourceImage, app.SourceBkRepo, app.SourceHost, app.SourceCFS},
				"description", "image=镜像更新；bkrepo / host=分发更新；cfs=轻量化更新。创建后仅允许 bkrepo ↔ host 互转",
				"x-update", "immutable"),
			"version": str("包版本",
				"description", "仅允许字母、数字与 . _ -，支持 {{ }} 引用环境变量；变化即触发应用更新"),
			"target": str("目标路径",
				"description", "bkrepo / host：包落盘文件路径（可含 {version}）；cfs：挂载目录（不可含 {version}）；image：不填",
				"pattern", filePathPattern,
				"ui:reactions", packageTargetReactions()),
			"bkrepo": map[string]any{
				"type": "object", "title": "JOB 文件源（bkrepo）", "required": []string{"file_source_code", "path"},
				"ui:reactions": packageSourceReactions(app.SourceBkRepo),
				"properties": map[string]any{
					"file_source_code": str("JOB 文件源标识", "description", "业务在 JOB 上登记的 bkrepo 文件源"),
					"path":             str("文件源内路径", "description", "可含 {version}"),
				},
			},
			"host": map[string]any{
				"type": "object", "title": "源主机", "required": []string{"ip", "path"},
				"ui:reactions": packageSourceReactions(app.SourceHost),
				"properties": map[string]any{
					"bk_cloud_id": map[string]any{"type": "integer", "title": "云区域 ID", "default": 0},
					"ip":          str("源主机 IP", "format", "ipv4"),
					"path":        str("源文件路径", "description", "可含 {version}", "pattern", filePathPattern),
				},
			},
			"cfs": map[string]any{
				"type": "object", "title": "CFS 挂载源", "required": []string{"ip", "sub_folder"},
				"ui:reactions": packageSourceReactions(app.SourceCFS),
				"properties": map[string]any{
					"ip": str("CFS 挂载点 IP", "format", "ipv4"),
					"sub_folder": str("CFS 子目录", "default", app.DefaultCFSSubFolder, "pattern", subFolderPattern,
						"description", "挂载后版本包目录为 {target}/{version}"),
				},
			},
		},
	}
}

func configTemplatesSchema() map[string]any {
	return map[string]any{
		"type": "array", "title": "配置文件", "description": "按绝对路径写入载体全部主机；密码等敏感信息须以 {{ }} 引用传入",
		"x-key": "path",
		"items": map[string]any{
			"type": "object", "required": []string{"path", "content"},
			"properties": map[string]any{
				"path":    str("绝对路径", "pattern", filePathPattern),
				"content": str("模板内容", "description", "支持 {{ .组件名.字段 }}"),
				"mode":    str("文件权限", "default", app.DefaultFileMode, "pattern", fileModeSchema),
			},
		},
	}
}

func deploySchema() map[string]any {
	sequence := func(title string) map[string]any {
		return map[string]any{
			"type": "array", "title": title, "default": []string{},
			"items": map[string]any{"type": "string"},
		}
	}
	return map[string]any{
		"type": "object", "title": "部署",
		"properties": map[string]any{
			"scripts": map[string]any{
				"type": "array", "title": "部署脚本", "default": []any{},
				"description": "以 root 在全部主机执行，工作目录为 /；脚本名不可使用 prepare_package / push_config / cleanup",
				"x-key":       "name",
				"items": map[string]any{
					"type": "object", "required": []string{"name", "content"},
					"properties": map[string]any{
						"name":    str("脚本名", "pattern", scriptNameSchema),
						"content": str("Bash 脚本"),
						"timeout_seconds": map[string]any{
							"type": "integer", "title": "超时（秒）", "default": app.DefaultScriptTimeoutSeconds,
							"minimum": 30, "maximum": 7200,
						},
					},
				},
			},
			"sequences": map[string]any{
				"type": "object", "title": "执行顺序",
				"description": "仅填写脚本名，数组顺序即执行顺序；准备包与下发配置由平台自动执行",
				"properties": map[string]any{
					"create": sequence("创建时执行顺序"),
					"update": sequence("更新时执行顺序"),
					"delete": sequence("删除时执行顺序"),
					"stop":   sequence("停服时执行顺序"),
					"start":  sequence("起服时执行顺序"),
				},
			},
		},
	}
}

func outputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"package_source":  str("当前生效的包来源"),
			"package_version": str("当前生效的包版本"),
			"package_path":    str("制品包在主机上的路径"),
		},
	}
}
