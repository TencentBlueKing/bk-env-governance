package targetgroup

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var targetGroupTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "target-group",
	DisplayName:   "CLB 目标组",
	Description:   "已停止新建，请改用 CLB 组件的 policies.rules[]；存量实例保留查询、更新与删除能力。",
	Version:       "v1.1.2",
	Status:        "deprecated",
	Category:      plugin.CategoryNetwork,
	ComponentType: types.ComponentTypeTargetGroup,
	Layer:         "component",
	Tags:          []string{"clb", "target-group", "rs"},
}

func targetGroupTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		targetGroupTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 CLB 目标组",
				Description: "已停止新建，请改用 CLB 组件的 policies.rules[]",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建目标组并按配置同步 RS",
						TimeoutSeconds: 120,
						RetryCount:     2,
						InputSchema:    targetGroupCreateInputSchema(),
						OutputSchema:   targetGroupOutputSchema(),
					},
					Update: &plugin.ActionDefinitionV2{
						Action:         "update",
						Description:    "更新目标组备注与 RS 拓扑",
						TimeoutSeconds: 120,
						RetryCount:     2,
						InputSchema:    targetGroupUpdateInputSchema(),
						OutputSchema:   targetGroupOutputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询目标组与 RS 实际状态",
						TimeoutSeconds: 60,
						RetryCount:     2,
						OutputSchema:   targetGroupOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除目标组",
						TimeoutSeconds: 60,
						RetryCount:     2,
					},
				},
			},
		},
	)
}

func targetGroupCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"bk_biz_id", "name", "protocol", "port", "region", "cloud_vpc_id"},
		"ui:order": []string{"bk_biz_id", "region", "cloud_vpc_id", "name", "protocol", "port", "memo", "rs_list"},
		"properties": map[string]interface{}{
			"bk_biz_id":    plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"region":       targetGroupRegionSchema(),
			"cloud_vpc_id": targetGroupVPCSchema(),
			"name": map[string]interface{}{
				"type":        "string",
				"title":       "目标组名称",
				"maxLength":   60,
				"description": "不能超过 60 个字符",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入目标组名称",
				},
			},
			"protocol": targetGroupProtocolSchema(false),
			"port": map[string]interface{}{
				"type":        "integer",
				"title":       "端口",
				"description": "端口范围为 1-65535",
				"minimum":     1,
				"maximum":     65535,
			},
			"memo": map[string]interface{}{
				"type":      "string",
				"title":     "备注",
				"maxLength": 255,
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        3,
					"placeholder": "请输入目标组备注",
				},
			},
			"rs_list": targetGroupRSListSchema(),
		},
	}
}

func targetGroupUpdateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"bk_biz_id", "name", "protocol", "port", "region", "cloud_vpc_id"},
		"ui:order": []string{"bk_biz_id", "region", "cloud_vpc_id", "name", "protocol", "port", "memo", "rs_list"},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"region": map[string]interface{}{
				"type": "string", "title": "云地域",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"cloud_vpc_id": map[string]interface{}{
				"type": "string", "title": "VPC",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"name": map[string]interface{}{
				"type":        "string",
				"title":       "目标组名称",
				"description": "创建后不允许修改",
				"readOnly":    true,
				"maxLength":   60,
			},
			"protocol": map[string]interface{}{"type": "string", "title": "协议", "description": "创建后不允许修改", "readOnly": true},
			"port":     map[string]interface{}{"type": "integer", "title": "端口", "description": "创建后不允许修改", "readOnly": true},
			"memo": map[string]interface{}{
				"type":      "string",
				"title":     "备注",
				"maxLength": 255,
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        3,
					"placeholder": "请输入目标组备注",
				},
			},
			"rs_list": targetGroupRSListSchema(),
		},
	}
}

func targetGroupRSListSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"title":       "RS 列表",
		"description": "请维护目标组后端 RS 的实例、端口和权重",
		"items": map[string]interface{}{
			"type":     "object",
			"required": []string{"cloud_inst_id", "port", "weight"},
			"properties": map[string]interface{}{
				"inst_type": targetGroupRSInstTypeSchema(),
				"cloud_inst_id": map[string]interface{}{
					"type":        "string",
					"title":       "云实例 ID",
					"description": "请输入 RS 对应的云实例 ID",
					"ui:component": map[string]interface{}{
						"placeholder": "请输入云实例 ID",
					},
				},
				"ip": map[string]interface{}{
					"type":        "string",
					"title":       "实例 IP",
					"description": "可选，便于排障与核对",
					"ui:component": map[string]interface{}{
						"placeholder": "请输入实例 IP（可选）",
					},
				},
				"port": map[string]interface{}{
					"type":        "integer",
					"title":       "端口",
					"description": "端口范围为 1-65535",
					"minimum":     1,
					"maximum":     65535,
				},
				"weight": map[string]interface{}{
					"type":        "integer",
					"title":       "权重",
					"description": "权重范围为 0-100",
					"minimum":     0,
					"maximum":     100,
				},
			},
		},
	}
}

func targetGroupRegionSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":  "string",
		"title": "云地域",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择地域",
			"remoteConfig": map[string]interface{}{
				"url":    "/api/v1/plugin-resources/select/regions",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"then": map[string]interface{}{
					"actions": []string{"{{ $loadDataSource() }}"},
				},
			},
		},
	}
}

func targetGroupVPCSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":  "string",
		"title": "VPC",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请先选择地域",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/vpcs?bk_biz_id=' + " +
					"$rootData.bk_biz_id + '&region=' + $rootData.region }}",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			{
				"source": "region",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $loadDataSource() }}"},
				},
			},
		},
	}
}

func targetGroupProtocolSchema(readOnly bool) map[string]interface{} {
	schema := map[string]interface{}{
		"type":        "string",
		"title":       "协议",
		"default":     "TCP",
		"description": "支持 TCP、UDP、TCP_SSL、QUIC、HTTP、HTTPS",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择协议",
			"datasource": []map[string]interface{}{
				{"label": "TCP", "value": "TCP"},
				{"label": "UDP", "value": "UDP"},
				{"label": "HTTP", "value": "HTTP"},
				{"label": "HTTPS", "value": "HTTPS"},
			},
		},
	}
	if readOnly {
		schema["readOnly"] = true
	}
	return schema
}

func targetGroupRSInstTypeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"title":       "实例类型",
		"default":     "CVM",
		"description": "当前仅支持 CVM",
		"ui:component": map[string]interface{}{
			"name": "select",
			"datasource": []map[string]interface{}{
				{"label": "CVM", "value": "CVM"},
			},
		},
	}
}

func targetGroupOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"target_group_id":       map[string]interface{}{"type": "string"},
			"cloud_target_group_id": map[string]interface{}{"type": "string"},
			"name":                  map[string]interface{}{"type": "string"},
			"protocol":              map[string]interface{}{"type": "string"},
			"port":                  map[string]interface{}{"type": "integer"},
			"rs_count":              map[string]interface{}{"type": "integer"},
			"flow_id":               map[string]interface{}{"type": "string"},
			"status": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean"},
					"phase":   map[string]interface{}{"type": "string"},
					"message": map[string]interface{}{"type": "string"},
				},
			},
		},
	}
}
