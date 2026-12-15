// Package udns 提供 UDNS 域名组件插件实现。
package udns

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var udnsTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "udns",
	DisplayName:   "UDNS 域名",
	Description:   "通过 UDNS OpenAPI 管理内网 DNS 域名记录，支持托管创建与导入纳管。",
	Version:       "v1.1.1",
	Category:      plugin.CategoryNetwork,
	ComponentType: types.ComponentTypeUDNS,
	Layer:         "component",
	Tags:          []string{"udns", "dns", "domain"},
}

// fullDomainPattern 完整域名格式（允许末尾点），用于 JSON Schema pattern 与 Go 侧校验对齐
const fullDomainPattern = `^([a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+` +
	`[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.?$`

const domainValidatorExpr = `{{ !$self.state.visible || ` +
	`($self.value != null && String($self.value).trim() !== '' && ` +
	`/^([a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+` +
	`[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.?$/.test(String($self.value).trim())) }}`

func udnsTemplate(baseDomains []string) *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		udnsTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 UDNS 域名",
				Description: "创建并全生命周期管理 UDNS 域名记录",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建 UDNS 域名记录",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    udnsCreateInputSchema(baseDomains),
						OutputSchema:   udnsOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除 UDNS 域名记录",
						TimeoutSeconds: 30,
						RetryCount:     2,
						InputSchema: map[string]interface{}{
							"type":     "object",
							"ui:order": []string{"base_domain", "sub_domain"},
							"properties": map[string]interface{}{
								"base_domain": map[string]interface{}{
									"type":        "string",
									"title":       "泛域名后缀",
									"description": "泛域名后缀",
									"ui:rules":    []interface{}{"required"},
								},
								"sub_domain": map[string]interface{}{
									"type":  "string",
									"title": "子域名前缀",
									"ui:rules": []interface{}{
										"required",
										map[string]interface{}{
											"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
											"message":   "子域名前缀只能包含小写字母、数字和连字符，且不能以连字符开头",
										},
									},
								},
							},
							"required": []string{"base_domain", "sub_domain"},
						},
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取 UDNS 域名记录",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema: map[string]interface{}{
							"type":     "object",
							"ui:order": []string{"base_domain", "sub_domain"},
							"properties": map[string]interface{}{
								"base_domain": map[string]interface{}{
									"type":        "string",
									"title":       "泛域名后缀",
									"description": "泛域名后缀",
									"ui:rules":    []interface{}{"required"},
								},
								"sub_domain": map[string]interface{}{
									"type":  "string",
									"title": "子域名前缀",
									"ui:rules": []interface{}{
										"required",
										map[string]interface{}{
											"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
											"message":   "子域名前缀只能包含小写字母、数字和连字符，且不能以连字符开头",
										},
									},
								},
							},
							"required": []string{"base_domain", "sub_domain"},
						},
						OutputSchema: udnsOutputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "更新 UDNS 域名记录（解析配置、TTL、责任人、描述等）",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    udnsUpdateInputSchema(),
						OutputSchema:   udnsOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查 UDNS 域名记录是否存在",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema: map[string]interface{}{
							"type":     "object",
							"ui:order": []string{"base_domain", "sub_domain"},
							"properties": map[string]interface{}{
								"base_domain": map[string]interface{}{
									"type":        "string",
									"title":       "泛域名后缀",
									"description": "泛域名后缀",
									"ui:rules":    []interface{}{"required"},
								},
								"sub_domain": map[string]interface{}{
									"type":  "string",
									"title": "子域名前缀",
									"ui:rules": []interface{}{
										"required",
										map[string]interface{}{
											"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
											"message":   "子域名前缀只能包含小写字母、数字和连字符，且不能以连字符开头",
										},
									},
								},
							},
							"required": []string{"base_domain", "sub_domain"},
						},
					},
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 UDNS 域名",
				Description: "导入已有 UDNS 域名记录，部署时查询回填；删除时仅解除纳管，不删除外部解析",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "导入已有 UDNS 域名（查询存在性并回填输出值）",
						TimeoutSeconds: 60,
						RetryCount:     1,
						InputSchema:    udnsImportedInputSchema(),
						OutputSchema:   udnsOutputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询已导入 UDNS 域名记录",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    udnsImportedInputSchema(),
						OutputSchema:   udnsOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除 UDNS 域名纳管（不删除外部解析记录）",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    udnsImportedInputSchema(),
					},
				},
			},
		},
	)
}

// udnsImportedInputSchema 返回 imported Create/Get/Delete 共用的单字段完整域名 Schema
func udnsImportedInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"ui:order": []string{"full_domain"},
		"properties": map[string]interface{}{
			"full_domain": map[string]interface{}{
				"type":        "string",
				"title":       "完整域名",
				"description": "已存在的完整域名（含或不含末尾点均可）",
				"pattern":     fullDomainPattern,
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": domainValidatorExpr,
						"message":   "请输入有效的完整域名，如 app.example.com",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入完整域名，如 app.example.com",
				},
			},
		},
		"required": []string{"full_domain"},
	}
}

// udnsCreateInputSchema 返回 Create Action 的 bkui-form 格式 InputSchema
func udnsCreateInputSchema(baseDomains []string) map[string]interface{} {
	// 构建泛域名后缀下拉列表
	baseDomainDatasource := make([]map[string]interface{}, 0, len(baseDomains))
	for _, domain := range baseDomains {
		baseDomainDatasource = append(baseDomainDatasource, map[string]interface{}{
			"label": domain,
			"value": domain,
		})
	}

	return map[string]interface{}{
		"type":     "object",
		"required": []string{"base_domain", "sub_domain", "record_type"},
		"ui:order": []string{
			"base_domain", "sub_domain", "operator", "uttl",
			"record_type", "config", "cname",
			"description", "business_name", "business_group", "business_department", "belong_production", "environment",
		},
		"properties": map[string]interface{}{
			"base_domain": map[string]interface{}{
				"type":  "string",
				"title": "泛域名后缀",
				"ui:component": map[string]interface{}{
					"name":       "select",
					"datasource": baseDomainDatasource,
					"clearable":  false,
				},
			},
			"sub_domain": map[string]interface{}{
				"type":  "string",
				"title": "子域名前缀",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-z0-9][a-z0-9-]*$/.test($self.value) }}`,
						"message":   "子域名前缀只能包含小写字母、数字和连字符，且不能以连字符开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 myapp，最终域名为 myapp.bk-env-governance.example.com",
				},
			},
			"operator": map[string]interface{}{
				"type":        "string",
				"title":       "域名权限配置人",
				"description": "可以多个人，分号分隔",
				"ui:component": map[string]interface{}{
					"placeholder": "多人用分号分隔",
				},
			},
			"uttl": map[string]interface{}{
				"type":    "integer",
				"title":   "域名 TTL",
				"default": 600,
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "60秒", "value": 60},
						{"label": "300秒（5分钟）", "value": 300},
						{"label": "600秒（10分钟）", "value": 600},
						{"label": "1200秒（20分钟）", "value": 1200},
						{"label": "3600秒（1小时）", "value": 3600},
					},
					"clearable": false,
				},
			},
			"record_type": map[string]interface{}{
				"type":    "integer",
				"title":   "解析类型",
				"default": 1,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "A记录（IPv4）", "value": 1},
						{"label": "CNAME", "value": 5},
					},
				},
			},
			"config": udnsConfigArraySchema(),
			"cname":  udnsCnameSchema(),
			"description": map[string]interface{}{
				"type":  "string",
				"title": "域名用途及描述",
				"ui:component": map[string]interface{}{
					"type": "textarea",
					"rows": 2,
				},
			},
			"business_name": map[string]interface{}{
				"type":  "string",
				"title": "域名类型",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "内部管理系统-业务管理系统", "value": "内部管理系统-业务管理系统"},
						{"label": "内部管理系统-数据管理平台", "value": "内部管理系统-数据管理平台"},
						{"label": "内部管理系统-开发运维系统", "value": "内部管理系统-开发运维系统"},
						{"label": "开源组件管理系统", "value": "开源组件管理系统"},
						{"label": "内部管理系统-公共资源系统", "value": "内部管理系统-公共资源系统"},
						{"label": "接口服务", "value": "接口服务"},
						{"label": "其他", "value": "其他"},
					},
				},
			},
			"business_group": map[string]interface{}{
				"type":  "string",
				"title": "归属 BG",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-groups",
						"dataMapping": map[string]interface{}{
							"dataKey":  "groups",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
				},
			},
			"belong_production": map[string]interface{}{
				"type":  "string",
				"title": "运营产品",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/operation-products",
						"params": map[string]interface{}{
							"businessGroupName": "{{ $rootData.business_group }}",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "products",
							"labelKey": "operationProductName",
							"valueKey": "operationProductName",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.business_group }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "business_group",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"environment": map[string]interface{}{
				"type":  "string",
				"title": "域名环境",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "正式环境", "value": "production"},
						{"label": "预发布环境", "value": "staging"},
						{"label": "测试环境", "value": "testing"},
						{"label": "开发环境", "value": "development"},
					},
				},
			},
		},
	}
}

// udnsUpdateInputSchema 返回 Update Action 的 bkui-form 格式 InputSchema
func udnsUpdateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"base_domain", "sub_domain", "record_type"},
		"ui:order": []string{
			"base_domain", "sub_domain", "operator", "uttl",
			"record_type", "config", "cname",
			"description", "business_name", "business_group", "business_department", "belong_production", "environment",
		},
		"properties": map[string]interface{}{
			"base_domain": map[string]interface{}{
				"type":     "string",
				"title":    "泛域名后缀",
				"readOnly": true,
			},
			"sub_domain": map[string]interface{}{
				"type":     "string",
				"title":    "子域名前缀",
				"readOnly": true,
			},
			"operator": map[string]interface{}{
				"type":        "string",
				"title":       "域名权限配置人",
				"description": "可以多个人，分号分隔",
				"ui:component": map[string]interface{}{
					"placeholder": "多人用分号分隔",
				},
			},
			"uttl": map[string]interface{}{
				"type":    "integer",
				"title":   "域名 TTL",
				"default": 600,
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "60秒", "value": 60},
						{"label": "300秒（5分钟）", "value": 300},
						{"label": "600秒（10分钟）", "value": 600},
						{"label": "1200秒（20分钟）", "value": 1200},
						{"label": "3600秒（1小时）", "value": 3600},
					},
					"clearable": false,
				},
			},
			"record_type": map[string]interface{}{
				"type":    "integer",
				"title":   "解析类型",
				"default": 1,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "A记录（IPv4）", "value": 1},
						{"label": "CNAME", "value": 5},
					},
				},
			},
			"config": udnsConfigArraySchema(),
			"cname":  udnsCnameSchema(),
			"description": map[string]interface{}{
				"type":  "string",
				"title": "域名用途及描述",
				"ui:component": map[string]interface{}{
					"type": "textarea",
					"rows": 2,
				},
			},
			"business_name": map[string]interface{}{
				"type":  "string",
				"title": "域名类型",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "内部管理系统-业务管理系统", "value": "内部管理系统-业务管理系统"},
						{"label": "内部管理系统-数据管理平台", "value": "内部管理系统-数据管理平台"},
						{"label": "内部管理系统-开发运维系统", "value": "内部管理系统-开发运维系统"},
						{"label": "开源组件管理系统", "value": "开源组件管理系统"},
						{"label": "内部管理系统-公共资源系统", "value": "内部管理系统-公共资源系统"},
						{"label": "接口服务", "value": "接口服务"},
						{"label": "其他", "value": "其他"},
					},
				},
			},
			"business_group": map[string]interface{}{
				"type":  "string",
				"title": "归属 BG",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-groups",
						"dataMapping": map[string]interface{}{
							"dataKey":  "groups",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
				},
			},
			"belong_production": map[string]interface{}{
				"type":  "string",
				"title": "运营产品",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/operation-products",
						"params": map[string]interface{}{
							"businessGroupName": "{{ $rootData.business_group }}",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "products",
							"labelKey": "operationProductName",
							"valueKey": "operationProductName",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.business_group }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "business_group",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"environment": map[string]interface{}{
				"type":  "string",
				"title": "域名环境",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "正式环境", "value": "production"},
						{"label": "预发布环境", "value": "staging"},
						{"label": "测试环境", "value": "testing"},
						{"label": "开发环境", "value": "development"},
					},
				},
			},
		},
	}
}

// udnsRouteOptions 返回支持的 UDNS 线路列表（用于 route 下拉选项）
func udnsRouteOptions() []map[string]interface{} {
	return []map[string]interface{}{
		{"label": "默认", "value": "0-0-0"},
		{"label": "深圳-默认", "value": "249-0-0"},
		{"label": "深圳-办公网", "value": "249-0-26"},
		{"label": "武汉-默认", "value": "236-0-0"},
		{"label": "武汉-办公网", "value": "236-0-26"},
		{"label": "北京-默认", "value": "244-0-0"},
		{"label": "北京-办公网", "value": "244-0-26"},
		{"label": "天津-默认", "value": "247-0-0"},
		{"label": "天津-办公网", "value": "247-0-26"},
		{"label": "上海-默认", "value": "248-0-0"},
		{"label": "上海-办公网", "value": "248-0-26"},
		{"label": "广州-默认", "value": "233-0-0"},
		{"label": "广州-办公网", "value": "233-0-26"},
		{"label": "成都-默认", "value": "237-0-0"},
		{"label": "成都-办公网", "value": "237-0-26"},
		{"label": "重庆-默认", "value": "243-0-0"},
		{"label": "重庆-办公网", "value": "243-0-26"},
		{"label": "美国-默认", "value": "242-0-0"},
		{"label": "美国-办公网", "value": "242-0-26"},
	}
}

// udnsConfigArraySchema 返回 config 字段（A 类型时可见的 bfArray）
func udnsConfigArraySchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"title":       "解析记录列表",
		"description": "A 记录类型时，每行填写一个 IP 地址及对应线路",
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"if":       "{{ $rootData.record_type === 1 }}",
				"then":     map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":     map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			{
				"source": "record_type",
				"if":     "{{ $dep[0].value === 1 }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		},
		"ui:rules": []map[string]interface{}{
			{
				"validator": "{{ !$self.state.visible || ($self.value && $self.value.length > 0) }}",
				"message":   "至少需要一条解析记录",
			},
		},
		"items": map[string]interface{}{
			"type":     "object",
			"ui:order": []string{"route", "content"},
			"properties": map[string]interface{}{
				"route": map[string]interface{}{
					"type":    "string",
					"title":   "线路",
					"default": "0-0-0",
					"ui:component": map[string]interface{}{
						"name":       "select",
						"datasource": udnsRouteOptions(),
						"clearable":  false,
					},
				},
				"content": map[string]interface{}{
					"type":  "string",
					"title": "IP 地址",
					"ui:rules": []interface{}{
						"required",
						map[string]interface{}{
							"validator": `{{ /^((25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(25[0-5]|2[0-4]\d|[01]?\d\d?)$/.test($self.value) }}`,
							"message":   "请输入有效的 IPv4 地址，如 192.168.1.1",
						},
					},
					"ui:component": map[string]interface{}{
						"placeholder": "请输入 IP 地址",
					},
				},
			},
		},
		"ui:component": map[string]interface{}{"name": "bfArray"},
	}
}

// udnsCnameSchema 返回 cname 字段（CNAME 类型时可见）
func udnsCnameSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":  "string",
		"title": "CNAME 目标域名",
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"if":       "{{ $rootData.record_type === 5 }}",
				"then":     map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":     map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			{
				"source": "record_type",
				"if":     "{{ $dep[0].value === 5 }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		},
		"ui:rules": []map[string]interface{}{
			{
				"validator": domainValidatorExpr,
				"message":   "请输入有效的域名格式，如 target.example.com",
			},
		},
		"ui:component": map[string]interface{}{
			"placeholder": "请输入目标域名",
		},
	}
}

func udnsOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"domain":      map[string]interface{}{"type": "string", "description": "去除末尾点的域名"},
			"full_domain": map[string]interface{}{"type": "string", "description": "完整域名"},
			"owner":       map[string]interface{}{"type": "string", "description": "域名责任人"},
			"operator":    map[string]interface{}{"type": "string", "description": "域名权限配置人"},
			"uttl":        map[string]interface{}{"type": "integer", "description": "域名 TTL"},
			"description": map[string]interface{}{"type": "string", "description": "域名用途及描述"},
			"config": map[string]interface{}{
				"type":        "array",
				"description": "域名配置信息",
				"items": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"content": map[string]interface{}{"type": "string", "description": "域名解析值"},
						"route":   map[string]interface{}{"type": "string", "description": "域名解析线路"},
						"uType":   map[string]interface{}{"type": "integer", "description": "域名解析类型"},
					},
				},
			},
			"business_name":     map[string]interface{}{"type": "string", "description": "域名类型（业务名称）"},
			"business_group":    map[string]interface{}{"type": "string", "description": "归属 BG"},
			"belong_production": map[string]interface{}{"type": "string", "description": "运营产品"},
			"environment":       map[string]interface{}{"type": "string", "description": "域名环境"},
			"status": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean"},
					"phase":   map[string]interface{}{"type": "string"},
					"message": map[string]interface{}{"type": "string"},
					"reason":  map[string]interface{}{"type": "string"},
				},
			},
		},
	}
}
