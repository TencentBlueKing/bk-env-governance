package listener

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var listenerTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "listener",
	DisplayName:   "CLB 监听器",
	Description:   "已停止新建，请改用 CLB 组件的 policies.listeners[] / rules[]；存量实例保留查询与删除能力。",
	Version:       "v1.2.2",
	Status:        "deprecated",
	Category:      plugin.CategoryNetwork,
	ComponentType: types.ComponentTypeListener,
	Layer:         "component",
	Tags:          []string{"clb", "listener", "l7-rule"},
}

func listenerTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		listenerTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 CLB 监听器",
				Description: "已停止新建，请改用 CLB 组件的 policies.listeners[] / rules[]",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "创建监听器并按协议同步规则",
						TimeoutSeconds: 120,
						RetryCount:     2,
						InputSchema:    listenerCreateInputSchema(),
						OutputSchema:   listenerOutputSchema(),
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "查询监听器及规则状态",
						TimeoutSeconds: 60,
						RetryCount:     2,
						OutputSchema:   listenerOutputSchema(),
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "删除监听器",
						TimeoutSeconds: 60,
						RetryCount:     2,
					},
				},
			},
		},
	)
}

func listenerCreateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"required": []string{
			"bk_biz_id", "hcm_lb_id", "name", "protocol", "port",
			"scheduler", "session_type", "session_expire", "target_group_id",
		},
		"ui:order": []string{
			"bk_biz_id", "hcm_lb_id", "target_group_id", "name", "protocol",
			"port", "end_port", "scheduler", "session_type", "session_expire",
			"default_domain", "default_url", "sni_switch", "certificate",
		},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"hcm_lb_id": map[string]interface{}{
				"type":        "string",
				"title":       "CLB 实例 ID",
				"description": "默认可引用 CLB 组件输出，也支持手动填写 HCM CLB ID",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入或引用 CLB 实例 ID",
				},
			},
			"target_group_id": map[string]interface{}{
				"type":        "string",
				"title":       "目标组 ID",
				"description": "默认可引用 TargetGroup 组件输出，也支持手动填写目标组 ID",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入或引用目标组 ID",
				},
			},
			"name": map[string]interface{}{
				"type":        "string",
				"title":       "监听器名称",
				"maxLength":   60,
				"description": "不能超过 60 个字符",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入监听器名称",
				},
			},
			"protocol": listenerProtocolSchema(false),
			"port": map[string]interface{}{
				"type":        "integer",
				"title":       "监听端口",
				"description": "支持单个端口输入，范围 1-65535",
				"minimum":     1,
				"maximum":     65535,
			},
			"end_port": map[string]interface{}{
				"type":        "integer",
				"title":       "端口段结束端口",
				"description": "仅 TCP/UDP 端口段监听场景使用，需大于等于监听端口",
				"minimum":     0,
				"maximum":     65535,
				"ui:reactions": protocolVisibilityReactions(
					"{{ $rootData.protocol === 'TCP' || $rootData.protocol === 'UDP' }}",
					"{{ $dep[0].value === 'TCP' || $dep[0].value === 'UDP' }}",
				),
			},
			"scheduler":      listenerSchedulerSchema(),
			"session_type":   listenerSessionTypeSchema(),
			"session_expire": listenerSessionExpireSchema(false),
			"default_domain": listenerDefaultDomainSchema(),
			"default_url":    listenerDefaultURLSchema(),
			"sni_switch":     listenerSNISwitchSchema(),
			"certificate":    listenerCertificateSchema(),
		},
	}
}

func listenerUpdateInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":     "object",
		"required": []string{"bk_biz_id", "name", "protocol", "port", "scheduler", "session_type", "session_expire"},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"name":      map[string]interface{}{"type": "string", "title": "监听器名称"},
			"protocol": map[string]interface{}{
				"type": "string", "title": "协议",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"port":     map[string]interface{}{"type": "integer", "title": "监听端口", "readOnly": true},
			"end_port": map[string]interface{}{"type": "integer", "title": "端口段结束端口", "readOnly": true},
			"scheduler": map[string]interface{}{
				"type": "string", "title": "均衡方式",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"session_type": map[string]interface{}{
				"type": "string", "title": "会话保持类型",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"session_expire": map[string]interface{}{
				"type": "integer", "title": "会话保持时长",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"default_domain": map[string]interface{}{"type": "string", "title": "默认域名", "readOnly": true},
			"default_url":    map[string]interface{}{"type": "string", "title": "默认 URL", "readOnly": true},
			"sni_switch": map[string]interface{}{
				"type": "integer", "title": "SNI 开关",
				"description": "创建后不允许修改", "readOnly": true,
			},
			"certificate": listenerCertificateSchema(),
		},
	}
}

func listenerCertificateSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":  "object",
		"title": "证书配置",
		"ui:group": map[string]interface{}{
			"showTitle": false,
		},
		"properties": map[string]interface{}{
			"ssl_mode": map[string]interface{}{
				"type":        "string",
				"title":       "认证模式",
				"default":     "UNIDIRECTIONAL",
				"description": "HTTPS 监听器下可配置单向认证或双向认证",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "单向认证", "value": "UNIDIRECTIONAL"},
						{"label": "双向认证", "value": "MUTUAL"},
					},
				},
			},
			"ca_cloud_id": map[string]interface{}{
				"type":        "string",
				"title":       "CA 证书",
				"default":     "",
				"description": "双向认证时填写客户端 CA 证书 Cloud ID",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 CA 证书 Cloud ID",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ $rootData.certificate && $rootData.certificate.ssl_mode === 'MUTUAL' }}",
						"then":     map[string]interface{}{"state": map[string]interface{}{"visible": true}},
						"else":     map[string]interface{}{"state": map[string]interface{}{"visible": false}},
					},
					{
						"source": "certificate.ssl_mode",
						"if":     "{{ $dep[0].value === 'MUTUAL' }}",
						"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
						"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
					},
				},
			},
			"cert_cloud_ids": map[string]interface{}{
				"type":        "string",
				"title":       "服务端证书",
				"default":     "",
				"description": "请输入服务端证书 Cloud ID，多个以英文逗号分隔",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入服务端证书 Cloud ID",
				},
			},
		},
	}
}

func listenerProtocolSchema(readOnly bool) map[string]interface{} {
	schema := map[string]interface{}{
		"type":        "string",
		"title":       "协议",
		"default":     "TCP",
		"description": "支持 TCP、UDP、HTTP、HTTPS 四种协议",
		"ui:component": map[string]interface{}{
			"name": "select",
			"datasource": []map[string]interface{}{
				{"label": "TCP", "value": "TCP"},
				{"label": "UDP", "value": "UDP"},
				{"label": "HTTP", "value": "HTTP"},
				{"label": "HTTPS", "value": "HTTPS"},
			},
		},
		"ui:reactions": []map[string]interface{}{
			{
				"target": "certificate",
				"if":     "{{ $self.value === 'HTTPS' }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		},
	}
	if readOnly {
		schema["readOnly"] = true
	}
	return schema
}

func listenerSchedulerSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"title":       "均衡方式",
		"default":     "WRR",
		"description": "可选加权轮询、最小连接数、IP Hash",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择均衡方式",
			"datasource": []map[string]interface{}{
				{"label": "加权轮询 (WRR)", "value": "WRR"},
				{"label": "最小连接数", "value": "LEAST_CONN"},
				{"label": "IP Hash", "value": "IP_HASH"},
			},
		},
	}
}

func listenerSessionTypeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"title":       "会话保持类型",
		"default":     "NORMAL",
		"description": "默认支持 NORMAL 和 QUIC_CID 两种模式",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择会话保持类型",
			"datasource": []map[string]interface{}{
				{"label": "默认", "value": "NORMAL"},
				{"label": "QUIC Connection ID", "value": "QUIC_CID"},
			},
		},
	}
}

func listenerSessionExpireSchema(readOnly bool) map[string]interface{} {
	schema := map[string]interface{}{
		"type":        "integer",
		"title":       "会话保持时长",
		"default":     0,
		"description": "单位秒，必须大于 0",
		"minimum":     0,
		"ui:component": map[string]interface{}{
			"placeholder": "请输入会话保持时长（秒）",
		},
	}
	if readOnly {
		schema["readOnly"] = true
	}
	return schema
}

func listenerDefaultDomainSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"title":       "默认域名",
		"description": "当协议为 HTTP 或 HTTPS 时填写默认域名；当前仅支持单个域名配置",
		"ui:component": map[string]interface{}{
			"placeholder": "请输入默认域名",
		},
		"ui:reactions": protocolVisibilityReactions(
			"{{ $rootData.protocol === 'HTTP' || $rootData.protocol === 'HTTPS' }}",
			"{{ $dep[0].value === 'HTTP' || $dep[0].value === 'HTTPS' }}",
		),
	}
}

func listenerDefaultURLSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"title":       "默认 URL",
		"description": "当协议为 HTTP 或 HTTPS 时填写默认 URL 路径",
		"ui:component": map[string]interface{}{
			"placeholder": "请输入默认 URL 路径",
		},
		"ui:reactions": protocolVisibilityReactions(
			"{{ $rootData.protocol === 'HTTP' || $rootData.protocol === 'HTTPS' }}",
			"{{ $dep[0].value === 'HTTP' || $dep[0].value === 'HTTPS' }}",
		),
	}
}

func listenerSNISwitchSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "integer",
		"title":       "SNI 开关",
		"default":     0,
		"description": "HTTPS 监听器可配置是否开启 SNI 特性",
		"ui:component": map[string]interface{}{
			"name": "select",
			"datasource": []map[string]interface{}{
				{"label": "关闭", "value": 0},
				{"label": "开启", "value": 1},
			},
		},
		"ui:reactions": protocolVisibilityReactions(
			"{{ $rootData.protocol === 'HTTPS' }}",
			"{{ $dep[0].value === 'HTTPS' }}",
		),
	}
}

func protocolVisibilityReactions(initIf, sourceIf string) []map[string]interface{} {
	return []map[string]interface{}{
		{
			"lifetime": "init",
			"if":       initIf,
			"then":     map[string]interface{}{"state": map[string]interface{}{"visible": true}},
			"else":     map[string]interface{}{"state": map[string]interface{}{"visible": false}},
		},
		{
			"source": "protocol",
			"if":     sourceIf,
			"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
			"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
		},
	}
}

func listenerOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"listener_id":     map[string]interface{}{"type": "string"},
			"cloud_id":        map[string]interface{}{"type": "string"},
			"name":            map[string]interface{}{"type": "string"},
			"protocol":        map[string]interface{}{"type": "string"},
			"port":            map[string]interface{}{"type": "integer"},
			"target_group_id": map[string]interface{}{"type": "string"},
			"binding_status":  map[string]interface{}{"type": "string"},
			"rule_count":      map[string]interface{}{"type": "integer"},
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
