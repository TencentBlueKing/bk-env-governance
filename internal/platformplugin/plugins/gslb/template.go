// Package gslb 提供 GSLB 公网域名组件插件实现。
package gslb

import (
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// fullDomainPattern 完整域名格式（允许末尾点），用于 JSON Schema pattern 与 Go 侧校验对齐
const fullDomainPattern = `^([a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+` +
	`[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.?$`

const domainValidatorExpr = `{{ !$self.state.visible || ` +
	`($self.value != null && String($self.value).trim() !== '' && ` +
	`/^([a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+` +
	`[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.?$/.test(String($self.value).trim())) }}`

func gslbTemplate(zones []pluginconfig.ZoneConfig) *plugin.TemplateDefinition {
	var defaultZone interface{}
	if len(zones) > 0 {
		defaultZone = zones[0].Name
	}

	meta := plugin.ComponentTemplateMeta{
		Name:          "gslb",
		DisplayName:   "GSLB 公网域名",
		Description:   "通过 GSLB HTTP API 管理公网域名记录，支持托管创建与导入纳管。",
		Version:       "v1.2.1",
		Category:      plugin.CategoryNetwork,
		ComponentType: types.ComponentTypeGSLB,
		Layer:         "component",
		Tags:          []string{"gslb", "dns", "domain", "public"},
	}

	// imported Create/Get/Delete 复用 Get schema（仅 domain_name），禁止使用含 proposer 的 Delete schema
	importedInput := gslbGetInputSchema()

	return plugin.BuildTemplateDefinition(
		meta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 GSLB 公网域名",
				Description: "创建并全生命周期管理 GSLB 公网域名记录",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建 GSLB 公网域名记录",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    gslbCreateInputSchema(zones, defaultZone),
						OutputSchema:   gslbOutputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "修改 GSLB 公网域名记录",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema:    gslbUpdateInputSchema(),
						OutputSchema:   gslbOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除 GSLB 公网域名记录",
						TimeoutSeconds: 30,
						RetryCount:     2,
						InputSchema:    gslbDeleteInputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询 GSLB 公网域名配置",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    gslbGetInputSchema(),
						OutputSchema:   gslbOutputSchema(),
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查 GSLB 公网域名是否存在",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    gslbGetInputSchema(),
					},
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 GSLB 公网域名",
				Description: "导入已有 GSLB 公网域名，部署时查询回填；删除时仅解除纳管，不删除外部解析",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "导入已有 GSLB 公网域名（查询存在性并回填输出值）",
						TimeoutSeconds: 60,
						RetryCount:     1,
						InputSchema:    importedInput,
						OutputSchema:   gslbOutputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询已导入 GSLB 公网域名配置",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    importedInput,
						OutputSchema:   gslbOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除 GSLB 公网域名纳管（不删除外部解析记录）",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema:    importedInput,
					},
				},
			},
		},
	)
}

func gslbCreateInputSchema(zones []pluginconfig.ZoneConfig, defaultZone interface{}) map[string]interface{} {
	zoneDatasource := make([]map[string]interface{}, 0, len(zones))
	for _, z := range zones {
		zoneDatasource = append(zoneDatasource, map[string]interface{}{
			"label": z.BaseDomain,
			"value": z.Name,
		})
	}

	return map[string]interface{}{
		"type": "object",
		"required": []string{
			"zone_name", "sub_domain", "ttl",
			"department", "business1", "business2", "remark", "record_type",
		},
		"ui:order": []string{
			"zone_name", "sub_domain", "respon", "ttl",
			"department", "business1", "business2", "remark", "comment",
			"cooperation_flag", "record_type", "rr_list", "cname", "enable_country_block",
		},
		"properties": map[string]interface{}{
			"zone_name": map[string]interface{}{
				"type":        "string",
				"title":       "父域名",
				"description": "域名所属区域",
				"default":     defaultZone,
				"ui:component": map[string]interface{}{
					"name":       "select",
					"datasource": zoneDatasource,
					"clearable":  false,
				},
			},
			"sub_domain": map[string]interface{}{
				"type":        "string",
				"title":       "子域名前缀",
				"description": "四级域名前缀，将与所选 zone 的 base_domain 自动拼接",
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
			"respon": map[string]interface{}{
				"type":  "string",
				"title": "域名配置权限人",
				"ui:component": map[string]interface{}{
					"placeholder": "多人用分号分隔",
				},
			},
			"ttl": map[string]interface{}{
				"type":     "integer",
				"title":    "域名 TTL",
				"default":  600,
				"ui:rules": []string{"required"},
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
			"department": map[string]interface{}{
				"type":     "string",
				"title":    "业务部门",
				"ui:rules": []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-departments",
						"params": map[string]interface{}{
							"limit": "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "departments",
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
			"business1": map[string]interface{}{
				"type":        "string",
				"title":       "一级业务",
				"description": "一级业务名称，选择后二级业务联动更新",
				"ui:rules":    []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-level1",
						"params": map[string]interface{}{
							"businessDepartmentName": "{{ $rootData.department }}",
							"limit":                  "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "businesses",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.department }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "department",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"business2": map[string]interface{}{
				"type":        "string",
				"title":       "二级业务",
				"description": "二级业务名称，根据一级业务联动过滤",
				"ui:rules":    []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-level2",
						"params": map[string]interface{}{
							"businessLevel1Name": "{{ $rootData.business1 }}",
							"limit":              "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "businesses",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.business1 }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "business1",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"remark": map[string]interface{}{
				"type":     "string",
				"title":    "域名用途",
				"ui:rules": []string{"required"},
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        2,
					"placeholder": "请简要描述域名用途",
				},
			},
			"comment": map[string]interface{}{
				"type":  "string",
				"title": "备注说明",
				"ui:component": map[string]interface{}{
					"type": "textarea",
					"rows": 2,
				},
			},
			"cooperation_flag": map[string]interface{}{
				"type":    "integer",
				"title":   "是否合作域名",
				"default": 0,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "否", "value": 0},
						{"label": "是", "value": 1},
					},
				},
			},
			"record_type": map[string]interface{}{
				"type":    "integer",
				"title":   "解析类型",
				"default": 1,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "A类型", "value": 1},
						{"label": "CNAME类型", "value": 5},
					},
				},
			},
			"rr_list":              gslbRRListSchema(),
			"cname":                gslbCnameSchema(),
			"enable_country_block": gslbCountryBlockSchema(),
		},
	}
}

func gslbUpdateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"required": []string{
			"zone_name", "sub_domain", "ttl",
			"department", "business1", "business2", "remark", "record_type",
		},
		"ui:order": []string{
			"zone_name", "sub_domain", "respon", "ttl",
			"department", "business1", "business2", "remark", "comment",
			"cooperation_flag", "record_type", "rr_list", "cname", "enable_country_block",
		},
		"properties": map[string]interface{}{
			"zone_name": map[string]interface{}{
				"type":     "string",
				"title":    "父域名",
				"readOnly": true,
			},
			"sub_domain": map[string]interface{}{
				"type":     "string",
				"title":    "子域名前缀",
				"readOnly": true,
			},
			"respon": map[string]interface{}{
				"type":  "string",
				"title": "域名配置权限人",
				"ui:component": map[string]interface{}{
					"placeholder": "多人用分号分隔",
				},
			},
			"ttl": map[string]interface{}{
				"type":     "integer",
				"title":    "域名 TTL",
				"default":  600,
				"ui:rules": []string{"required"},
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
			"department": map[string]interface{}{
				"type":     "string",
				"title":    "业务部门",
				"ui:rules": []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-departments",
						"params": map[string]interface{}{
							"limit": "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "departments",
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
			"business1": map[string]interface{}{
				"type":        "string",
				"title":       "一级业务",
				"description": "一级业务名称，选择后二级业务联动更新",
				"ui:rules":    []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-level1",
						"params": map[string]interface{}{
							"businessDepartmentName": "{{ $rootData.department }}",
							"limit":                  "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "businesses",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.department }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "department",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"business2": map[string]interface{}{
				"type":        "string",
				"title":       "二级业务",
				"description": "二级业务名称，根据一级业务联动过滤",
				"ui:rules":    []string{"required"},
				"ui:component": map[string]interface{}{
					"name":        "select",
					"filterable":  true,
					"allowCreate": true,
					"remoteConfig": map[string]interface{}{
						"url": "/api/v1/plugin-resources/cmdb/business-level2",
						"params": map[string]interface{}{
							"businessLevel1Name": "{{ $rootData.business1 }}",
							"limit":              "5000",
						},
						"dataMapping": map[string]interface{}{
							"dataKey":  "businesses",
							"labelKey": "name",
							"valueKey": "name",
						},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ !!$rootData.business1 }}",
						"then":     map[string]interface{}{"actions": []string{"{{ $loadDataSource }}"}},
					},
					{
						"source": "business1",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource }}"},
						},
					},
				},
			},
			"remark": map[string]interface{}{
				"type":     "string",
				"title":    "域名用途",
				"ui:rules": []string{"required"},
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        2,
					"placeholder": "请简要描述域名用途",
				},
			},
			"comment": map[string]interface{}{
				"type":  "string",
				"title": "备注说明",
				"ui:component": map[string]interface{}{
					"type": "textarea",
					"rows": 2,
				},
			},
			"cooperation_flag": map[string]interface{}{
				"type":    "integer",
				"title":   "是否合作域名",
				"default": 0,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "否", "value": 0},
						{"label": "是", "value": 1},
					},
				},
			},
			"record_type": map[string]interface{}{
				"type":    "integer",
				"title":   "解析类型",
				"default": 1,
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "A类型", "value": 1},
						{"label": "CNAME类型", "value": 5},
					},
				},
			},
			"rr_list":              gslbRRListSchema(),
			"cname":                gslbCnameSchema(),
			"enable_country_block": gslbCountryBlockSchema(),
		},
	}
}

// gslbCountryBlockSchema 制裁国家封禁解析开关；不填时回退平台开关。
func gslbCountryBlockSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":  "boolean",
		"title": "制裁国家封禁解析",
		"description": "开启后在默认线路之外自动补齐封禁国家解析" +
			"（伊朗 / 朝鲜 / 古巴 / 叙利亚 / 克里米亚 / 顿涅茨克 / 卢甘斯克），避免因缺封禁解析被安全合规开单",
	}
}

func gslbDeleteInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"ui:order": []string{"domain_name", "proposer"},
		"properties": map[string]interface{}{
			"domain_name": map[string]interface{}{
				"type":  "string",
				"title": "完整域名",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z]{2,}$/.test($self.value) }}`,
						"message":   "请输入有效的域名格式，如 myapp.example.com",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入完整域名",
				},
			},
			"proposer": map[string]interface{}{
				"type":     "string",
				"title":    "申请人",
				"ui:rules": []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入申请人 RTX",
				},
			},
		},
		"required": []string{"domain_name", "proposer"},
	}
}

func gslbGetInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"ui:order": []string{"domain_name"},
		"properties": map[string]interface{}{
			"domain_name": map[string]interface{}{
				"type":    "string",
				"title":   "完整域名",
				"pattern": fullDomainPattern,
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z]{2,}$/.test($self.value) }}`,
						"message":   "请输入有效的域名格式，如 myapp.example.com",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入完整域名",
				},
			},
		},
		"required": []string{"domain_name"},
	}
}

func gslbIdcSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"description": "IDC 配置列表",
		"items": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"uIdcId":   map[string]interface{}{"type": "integer", "description": "IDC 编号"},
				"uIdcFlag": map[string]interface{}{"type": "integer", "description": "默认 IDC 标识"},
				"sIPList":  map[string]interface{}{"type": "string", "description": "实际服务器 IP 列表"},
			},
			"required": []string{"uIdcId", "sIPList"},
		},
	}
}

// gslbRRListSchema 返回 rr_list 的 bkui-form 格式 Schema（A 类型时可见的 bfArray）
func gslbRRListSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"title":       "解析记录列表",
		"description": "A 类型时，每行填写一个 IP 及其路由元数据。IDC 由后端 autorun_idc_by_ip 自动解析。",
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
			"ui:order": []string{"uCountry", "uProvince", "uISP", "ip"},
			"properties": map[string]interface{}{
				"uCountry": map[string]interface{}{
					"type":     "integer",
					"title":    "国家",
					"default":  1,
					"ui:rules": []string{"required"},
					"ui:component": map[string]interface{}{
						"name": "select",
						"remoteConfig": map[string]interface{}{
							"url": "/api/v1/plugin-resources/common/countries",
							"dataMapping": map[string]interface{}{
								"dataKey":  "countries",
								"labelKey": "name",
								"valueKey": "id",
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
				"uProvince": map[string]interface{}{
					"type":    "integer",
					"title":   "省份",
					"default": 0,
					"ui:component": map[string]interface{}{
						"name": "select",
						"remoteConfig": map[string]interface{}{
							"url":    "/api/v1/plugin-resources/common/provinces",
							"params": map[string]interface{}{"country_id": "{{ $item.uCountry }}"},
							"dataMapping": map[string]interface{}{
								"dataKey":  "provinces",
								"labelKey": "name",
								"valueKey": "id",
							},
						},
					},
					"ui:reactions": []map[string]interface{}{
						{
							"lifetime": "init",
							"then": map[string]interface{}{
								"actions": []string{"{{ $loadDataSource }}"},
							},
						},
						{
							"source": "uCountry",
							"then": map[string]interface{}{
								"state":   map[string]interface{}{"value": 0},
								"actions": []string{"{{ $loadDataSource }}"},
							},
						},
					},
				},
				"uISP": map[string]interface{}{
					"type":    "integer",
					"title":   "运营商",
					"default": 0,
					"ui:component": map[string]interface{}{
						"name": "select",
						"remoteConfig": map[string]interface{}{
							"url": "/api/v1/plugin-resources/common/isps",
							"dataMapping": map[string]interface{}{
								"dataKey":  "isps",
								"labelKey": "name",
								"valueKey": "id",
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
				"ip": map[string]interface{}{
					"type":  "string",
					"title": "IP",
					"ui:rules": []interface{}{
						"required",
						map[string]interface{}{
							"validator": `{{ /^((25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(25[0-5]|2[0-4]\d|[01]?\d\d?)$/.test($self.value) }}`,
							"message":   "请输入有效的 IPv4 地址，如 192.168.1.1",
						},
					},
					"ui:component": map[string]interface{}{
						"placeholder": "请输入 IPv4 地址",
					},
				},
			},
		},
		"ui:component": map[string]interface{}{"name": "bfArray"},
	}
}

// gslbCnameSchema 返回 cname 字段的 bkui-form 格式 Schema（CNAME 类型时可见）
func gslbCnameSchema() map[string]interface{} {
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

// gslbRRSchema 用于 OutputSchema，保持完整 RR 字段供展示
func gslbRRSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"description": "RR 配置列表",
		"items": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"uCountry":     map[string]interface{}{"type": "integer", "description": "国家 ID"},
				"uISP":         map[string]interface{}{"type": "integer", "description": "运营商 ID"},
				"uProvince":    map[string]interface{}{"type": "integer", "description": "地区 ID"},
				"uTTL":         map[string]interface{}{"type": "integer", "description": "RR TTL"},
				"uType":        map[string]interface{}{"type": "integer", "description": "RR 类型"},
				"sLocalDns":    map[string]interface{}{"type": "string", "description": "本地 DNS"},
				"sMasterIDCID": map[string]interface{}{"type": "string", "description": "主 IDC ID"},
				"sMasterList":  map[string]interface{}{"type": "string", "description": "主 IP 列表"},
				"sSlaveIDCID":  map[string]interface{}{"type": "string", "description": "备 IDC ID"},
				"sSlaveList":   map[string]interface{}{"type": "string", "description": "备 IP 列表"},
				"uFlag":        map[string]interface{}{"type": "integer", "description": "是否使用备份 IDC"},
			},
		},
	}
}

func gslbOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"domain":      map[string]interface{}{"type": "string", "description": "去除末尾点的域名"},
			"domain_id":   map[string]interface{}{"type": "integer", "description": "域名 ID"},
			"domain_name": map[string]interface{}{"type": "string", "description": "完整域名"},
			"zone_id":     map[string]interface{}{"type": "integer", "description": "区域 ID"},
			"zone_name":   map[string]interface{}{"type": "string", "description": "区域名称"},
			"ttl":         map[string]interface{}{"type": "integer", "description": "全局 TTL"},
			"country":     map[string]interface{}{"type": "string", "description": "国家"},
			"isp":         map[string]interface{}{"type": "string", "description": "运营商"},
			"comment":     map[string]interface{}{"type": "string", "description": "备注"},
			"idc_count":   map[string]interface{}{"type": "integer", "description": "IDC 数量"},
			"rr_count":    map[string]interface{}{"type": "integer", "description": "RR 记录数量"},
			"idc_list":    gslbIdcSchema(),
			"rr_list":     gslbRRSchema(),
		},
	}
}
