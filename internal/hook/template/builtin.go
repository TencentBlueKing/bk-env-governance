// Package template provides lifecycle hook template loading, validation, and registry.
package template

import "github.com/Tencent/bk-env-governance/pkg/store/model"

// BuiltinHTTPTemplate returns the first-party generic HTTP lifecycle hook template.
func BuiltinHTTPTemplate() model.HookTemplate {
	return model.HookTemplate{
		Name:        "http-hook",
		DisplayName: "通用 HTTP 调用",
		// JSON Schema object form (properties + required) for UI / bkui-form and backend validation.
		InputSchema: map[string]any{
			"type":     "object",
			"title":    "HTTP Hook 参数",
			"required": []any{"url"},
			// 允许 token/operator 等扩展字段落库，供 CLI/审计脱敏覆盖；执行器只消费 url/method/headers/body。
			"additionalProperties": true,
			// 与平台插件模板一致：显式字段顺序，避免 map 序列化后 bkui-form 乱序。
			"ui:order": []any{"url", "method", "headers", "body"},
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"title":       "请求 URL",
					"description": "支持模板语法，如 {{ .cluster.cluster_id }}",
					"ui:component": map[string]any{
						"placeholder":        "https://example.com/path",
						"suggestions":        "{{$context.upstreamSuggestions}}",
						"suggestionTemplate": "{{$context.suggestionTemplate}}",
					},
				},
				// 与平台组件插件一致：显式 select + datasource（不用仅靠 enum 推断控件）。
				"method": map[string]any{
					"type":    "string",
					"title":   "请求方法",
					"default": "POST",
					"ui:component": map[string]any{
						"name":        "select",
						"placeholder": "请选择请求方法",
						"datasource": []map[string]any{
							{"label": "GET", "value": "GET"},
							{"label": "POST", "value": "POST"},
							{"label": "PUT", "value": "PUT"},
							{"label": "DELETE", "value": "DELETE"},
							{"label": "PATCH", "value": "PATCH"},
						},
					},
				},
				// bfArray 行编辑；持久化与表单一致为数组。历史 map 格式仍可由执行器识别。
				"headers": map[string]any{
					"type":        "array",
					"title":       "请求头",
					"description": "键值对列表；每项含 Header 名与值，值支持模板表达式",
					"default":     []any{},
					"ui:component": map[string]any{
						"name": "bfArray",
					},
					"items": map[string]any{
						"type": "object",
						"ui:order": []any{
							"key",
							"value",
						},
						"properties": map[string]any{
							"key": map[string]any{
								"type":     "string",
								"title":    "Header 名",
								"ui:rules": []any{"required"},
							},
							"value": map[string]any{
								"type":        "string",
								"title":       "Header 值",
								"description": "支持模板语法",
								"ui:component": map[string]any{
									"suggestions":        "{{$context.upstreamSuggestions}}",
									"suggestionTemplate": "{{$context.suggestionTemplate}}",
								},
							},
						},
					},
				},
				// 与 CLB 等插件 memo 字段一致：textarea 多行文本。
				"body": map[string]any{
					"type":        "string",
					"title":       "请求体 JSON",
					"description": "合法 JSON 文本，留空则不发送请求体；支持模板表达式",
					"ui:component": map[string]any{
						"type":               "textarea",
						"rows":               6,
						"placeholder":        "{\n  \"key\": \"value\"\n}",
						"suggestions":        "{{$context.upstreamSuggestions}}",
						"suggestionTemplate": "{{$context.suggestionTemplate}}",
					},
				},
			},
		},
		DefaultBindings:     map[string]any{},
		AllowUserEditFields: []string{},
		SupportedEvents: []string{
			model.HookEventBeforeCreate,
			model.HookEventAfterCreate,
			model.HookEventBeforeUpdate,
			model.HookEventAfterUpdate,
			model.HookEventBeforeDelete,
			model.HookEventAfterDelete,
		},
		Implementation: "builtin-http",
		Version:        "v1",
	}
}

// BuiltinBKSopsTemplate returns the first-party BlueKing SOPS (标准运维) lifecycle hook template.
// 前端针对该模板做定制渲染：业务下拉、模板下拉(依赖业务)、常量表单(依赖模板)均通过
// plugin-server 的 PluginResourceService bksops 接口动态加载。
func BuiltinBKSopsTemplate() model.HookTemplate {
	return model.HookTemplate{
		Name:        "bksops-hook",
		DisplayName: "标准运维流程",
		InputSchema: map[string]any{
			"type":     "object",
			"title":    "标准运维 Hook 参数",
			"required": []any{"template_id"},
			// 业务(bk_biz_id)固定为当前空间绑定业务，不作为表单字段展示或校验；
			// 由前端提交时从上下文($context.bkBizId)注入 input_config，执行器直接读取。
			"ui:order": []any{"template_source", "template_id", "task_name", "constants", "timeout"},
			// 通用声明：提交时将上下文值注入 input_config。key 为 input 字段名，value 为 $context 键名。
			// 前端读取该声明后自动注入，后续新增此类字段只需在此声明，无需改前端。
			"x:contextInjections": map[string]any{
				"bk_biz_id": "bkBizId",
			},
			"properties": map[string]any{
				// bk_biz_id 由表单 x:contextInjections 注入，不在 ui:order 中展示；
				// 必须声明于 properties，否则默认禁止额外字段会导致校验失败。
				"bk_biz_id": map[string]any{
					"type":        "string",
					"title":       "业务 ID",
					"description": "由空间上下文注入，执行器必填",
					"ui:hidden":   true,
				},
				"operator": map[string]any{
					"type":        "string",
					"title":       "操作人",
					"description": "可选；缺省取部署发起人",
					"ui:hidden":   true,
				},
				"template_source": map[string]any{
					"type":    "string",
					"title":   "模板来源",
					"default": "business",
					"ui:component": map[string]any{
						"name":        "select",
						"placeholder": "请选择模板来源",
						"datasource": []map[string]any{
							{"label": "业务流程", "value": "business"},
							{"label": "公共流程", "value": "common"},
						},
					},
				},
				"template_id": map[string]any{
					"type":        "string",
					"title":       "流程模板",
					"description": "选择业务后加载该业务下的标准运维流程模板",
					"ui:component": map[string]any{
						"name":        "select",
						"placeholder": "请选择流程模板",
						"filterable":  true,
						"remoteConfig": map[string]any{
							"url": "/api/v1/plugin-resources/bksops/templates",
							"params": map[string]any{
								// 业务固定为当前空间业务，直接取 $context，不依赖 bk_biz_id 字段赋值时序
								"bkBizId":        "{{ $context.bkBizId }}",
								"templateSource": "{{ $rootData.template_source }}",
							},
							// 通用能力：声明后前端自动以当前登录用户填充该请求参数（网关鉴权操作人）
							"injectCurrentUser": "operator",
							"dataMapping": map[string]any{
								"dataKey":  "templates",
								"labelKey": "name",
								"valueKey": "id",
							},
						},
					},
					"ui:reactions": []any{
						// 业务固定，初始化即加载模板列表；纯内置函数写法 {{ $loadDataSource }} 会被自动调用。
						map[string]any{
							"lifetime": "init",
							"then": map[string]any{
								"actions": []any{"{{ $loadDataSource }}"},
							},
						},
						// 切换模板来源（业务/公共流程）时清空已选并重新加载。
						map[string]any{
							"source": "template_source",
							"then": map[string]any{
								"state":   map[string]any{"value": ""},
								"actions": []any{"{{ $loadDataSource }}"},
							},
						},
					},
				},
				"task_name": map[string]any{
					"type":        "string",
					"title":       "任务名称",
					"description": "留空则由组件名与触发点自动生成",
					"ui:component": map[string]any{
						"placeholder": "留空自动生成",
					},
				},
				"constants": map[string]any{
					"type":        "array",
					"title":       "全局参数",
					"description": "标准运维流程的全局变量键值；选择模板后自动带出自定义变量",
					"default":     []any{},
					"ui:component": map[string]any{
						"name": "bfArray",
						// 通用「远程带出数组行」声明：业务固定取 $context.bkBizId（与模板下拉同源，
						// 不依赖隐藏字段 bk_biz_id 的赋值时序），仅真正依赖 template_id 就绪后拉取模板常量并预填行
						"remoteRows": map[string]any{
							"url": "/api/v1/plugin-resources/bksops/template-info",
							"params": map[string]any{
								"bkBizId":    "{{ $context.bkBizId }}",
								"templateId": "{{ $rootData.template_id }}",
							},
							// 通用能力：声明后前端自动以当前登录用户填充该请求参数（网关鉴权操作人）
							"injectCurrentUser": "operator",
							"dataKey":           "constants",
							"rowKey":            "key",
							// 声明式字段映射：行字段 <- 远程返回字段（只读带出）。
							// 后续需要展示更多列时，仅在此增删映射并同步 items.properties / ui:order 即可，无需改前端。
							"fieldMapping": map[string]any{
								"key":  "key",
								"name": "name",
							},
							// 用户可编辑、按 rowKey 保留已填值的字段（远程刷新不覆盖）
							"preserveFields": []any{"value"},
						},
					},
					"items": map[string]any{
						"type":     "object",
						"ui:order": []any{"name", "key", "value"},
						"properties": map[string]any{
							"name": map[string]any{
								"type":  "string",
								"title": "参数名称",
								"ui:component": map[string]any{
									"name":     "bfInput",
									"disabled": true,
								},
							},
							"key": map[string]any{
								"type":     "string",
								"title":    "参数 KEY",
								"ui:rules": []any{"required"},
							},
							"value": map[string]any{
								"type":        "string",
								"title":       "参数值",
								"description": "支持模板语法，如 {{ .cluster.cluster_id }}",
								"ui:component": map[string]any{
									"suggestions":        "{{$context.upstreamSuggestions}}",
									"suggestionTemplate": "{{$context.suggestionTemplate}}",
								},
							},
						},
					},
				},
				"timeout": map[string]any{
					"type":        "integer",
					"title":       "超时时间（秒）",
					"description": "轮询任务状态的最长等待时间，缺省 1800 秒",
					"default":     1800,
					"minimum":     1,
				},
			},
		},
		DefaultBindings:     map[string]any{},
		AllowUserEditFields: []string{},
		SupportedEvents: []string{
			model.HookEventBeforeCreate,
			model.HookEventAfterCreate,
			model.HookEventBeforeUpdate,
			model.HookEventAfterUpdate,
			model.HookEventBeforeDelete,
			model.HookEventAfterDelete,
		},
		Implementation: "builtin-bksops",
		Version:        "v1",
	}
}

// RegisterBuiltins registers first-party lifecycle hook templates.
func RegisterBuiltins(registry *Registry) error {
	if err := registry.Register(BuiltinHTTPTemplate()); err != nil {
		return err
	}
	return registry.Register(BuiltinBKSopsTemplate())
}
