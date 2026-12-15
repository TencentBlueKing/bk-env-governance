package clb

import "github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"

const (
	annotationUpdate = "x-update"
	annotationRef    = "x-ref"
	updateImmutable  = "immutable"
	updateInPlace    = "in_place"
	refForbid        = "forbid"

	policyListeners = "listeners"
	policyRules     = "rules"

	subListener    = "listener"
	subRule        = "rule"
	subTargetGroup = "target_group"
	subRS          = "rs"

	fieldName             = "name"
	fieldProtocol         = "protocol"
	fieldPort             = "port"
	fieldPortRange        = "port_range"
	fieldDefaultPortRange = "default_port_range"
	fieldSourceComponent  = "source_component"
	fieldCertificate      = "certificate"
	fieldListener         = "listener"
	fieldDomain           = "domain"
	fieldPath             = "path"
	fieldScheduler        = "scheduler"
	fieldHealthCheck      = "health_check"
	fieldBackendType      = "backend_type"
	fieldBackends         = "backends"
	fieldBackendPort      = "backend_port"
	fieldWeight           = "weight"
	fieldCloudInstID      = "cloud_inst_id"
	fieldIP               = "ip"
	fieldSSLMode          = "ssl_mode"
	fieldCACloudID        = "ca_cloud_id"
	fieldCertCloudIDs     = "cert_cloud_ids"

	protocolTCP   = "TCP"
	protocolUDP   = "UDP"
	protocolHTTP  = "HTTP"
	protocolHTTPS = "HTTPS"

	schedulerWRR  = "WRR"
	defaultWeight = 10
)

func clbSubResourceTypes() []*plugin.SubResourceTypeDefinition {
	return []*plugin.SubResourceTypeDefinition{
		{
			Name:  subListener,
			Title: "监听器",
			SpecSchema: objectSchema(map[string]any{
				fieldProtocol:    annotated(stringSchema("协议"), updateImmutable),
				fieldPort:        annotated(integerSchema("端口"), updateImmutable),
				fieldCertificate: annotated(certificateSchema(), updateInPlace),
			}),
		},
		{
			Name:        subRule,
			Title:       "转发规则",
			ParentTypes: []string{subListener},
			SpecSchema: objectSchema(map[string]any{
				fieldDomain:    annotated(stringSchema("域名"), updateImmutable),
				fieldPath:      annotated(stringSchema("URL 路径"), updateImmutable),
				fieldScheduler: annotated(stringSchema("均衡方式"), updateInPlace),
			}),
		},
		{
			Name:        subTargetGroup,
			Title:       "目标组",
			ParentTypes: []string{subRule, subListener},
			SpecSchema: objectSchema(map[string]any{
				fieldProtocol: annotated(stringSchema("协议"), updateImmutable),
				// 仅四层规则携带：HCM 不支持修改四层监听器的均衡方式
				fieldScheduler:   annotated(stringSchema("均衡方式"), updateImmutable),
				fieldHealthCheck: annotated(healthCheckSchema(), updateInPlace),
			}),
		},
		{
			Name:        subRS,
			Title:       "后端服务",
			ParentTypes: []string{subTargetGroup},
			SpecSchema: objectSchema(map[string]any{
				fieldCloudInstID: annotated(stringSchema("云实例 ID（INSTANCE 后端）"), updateImmutable),
				fieldIP:          annotated(stringSchema("IP（IP 后端）"), updateImmutable),
				fieldPort:        annotated(integerSchema("端口"), updateImmutable),
				fieldWeight:      annotated(integerSchema("权重"), updateInPlace),
			}),
		},
	}
}

func clbPolicyContracts() []*plugin.PolicyContractDefinition {
	return []*plugin.PolicyContractDefinition{
		{
			Field:            policyListeners,
			Title:            "监听器",
			UniqueBy:         []string{fieldName, fieldProtocol, fieldPort},
			KeyFormat:        "listener/{name}|listener/{protocol}-{port}",
			SubResourceTypes: []string{subListener},
			ItemSchema:       listenerItemSchema(),
			OutputSchema: objectSchema(map[string]any{
				fieldPort: integerSchema("监听器实际端口，引用写法 {{ .<组件名>.__policies.listeners.<name>.port }}"),
			}),
		},
		{
			Field:            policyRules,
			Title:            "转发规则",
			UniqueBy:         []string{fieldListener, fieldDomain, fieldPath},
			KeyFormat:        "{listener}/{domain}{path}",
			SubResourceTypes: []string{subRule, subTargetGroup, subRS},
			ItemSchema:       ruleItemSchema(),
		},
	}
}

func listenerItemSchema() map[string]any {
	schema := objectSchema(map[string]any{
		fieldName: map[string]any{
			"type":  "string",
			"title": "名称",
			"description": "监听器逻辑名，字母、数字与下划线；省略 port 时必填。规则以 name 引用监听器，" +
				"分配的端口通过 {{ .<组件名>.__policies.listeners.<name>.port }} 引用",
			"pattern":        listenerNameRegexp.String(),
			annotationUpdate: updateImmutable,
		},
		fieldProtocol: map[string]any{
			"type":           "string",
			"title":          "协议",
			"enum":           []string{protocolTCP, protocolUDP, protocolHTTP, protocolHTTPS},
			annotationUpdate: updateImmutable,
		},
		fieldPort: map[string]any{
			"type":           "integer",
			"title":          "端口",
			"description":    "固定端口；与 port_range 二选一，均省略时从 CLB 的 default_port_range 分配",
			"minimum":        1,
			"maximum":        65535,
			annotationUpdate: updateImmutable,
		},
		fieldPortRange:   portRangeSchema("端口池", "在区间内分配空闲端口，端口创建后不再变化"),
		fieldCertificate: certificateSchema(),
	})
	schema["required"] = []string{fieldProtocol}
	return schema
}

func portRangeSchema(title, description string) map[string]any {
	bound := func(title string) map[string]any {
		return map[string]any{"type": "integer", "title": title, "minimum": 1, "maximum": 65535}
	}
	schema := objectSchema(map[string]any{"min": bound("起始端口"), "max": bound("结束端口")})
	schema["title"], schema["description"] = title, description
	schema["required"] = []string{"min", "max"}
	return schema
}

func ruleItemSchema() map[string]any {
	schema := objectSchema(map[string]any{
		fieldListener: map[string]any{
			"type":  "string",
			"title": "监听器",
			"description": "引用 listeners[] 的 name，未命名的固定端口监听器写 {protocol}-{port}（如 HTTPS-443）；" +
				"也可引用所绑定公共 CLB 上的七层监听器",
			annotationRef: refForbid,
		},
		fieldDomain: map[string]any{
			"type":        "string",
			"title":       "域名",
			"description": "七层（HTTP/HTTPS）规则必填；四层规则不填",
		},
		fieldPath: map[string]any{
			"type":        "string",
			"title":       "URL 路径",
			"description": "七层规则必填，以 / 开头；四层规则不填",
		},
		fieldScheduler: map[string]any{
			"type":        "string",
			"title":       "均衡方式",
			"description": "WRR（按权重轮询，默认）/ LEAST_CONN / IP_HASH；四层规则创建后不可修改",
			"enum":        []string{schedulerWRR, "LEAST_CONN", "IP_HASH"},
		},
		fieldHealthCheck: healthCheckSchema(),
		fieldBackendType: map[string]any{
			"type":        "string",
			"title":       "后端类型",
			"description": "INSTANCE（默认）按云实例 ID 挂载；IP 按 IP 挂载（如沙箱 IP，须与 CLB 在同一 VPC）",
			"enum":        []string{backendTypeInstance, backendTypeIP},
			"default":     backendTypeInstance,
		},
		fieldBackends: map[string]any{
			"title": "后端",
			"description": "INSTANCE：逗号分隔的云实例 ID（如 {{ .app_svr.instance_ids }}）或 [{cloud_inst_id, port?, weight?}]；" +
				"IP：逗号分隔的 IP（如 {{ join \",\" .sbx_game.ips }}）或 [{ip, port?, weight?}]",
			"oneOf": []any{
				map[string]any{"type": "string"},
				map[string]any{
					"type": "array",
					"items": objectSchema(map[string]any{
						fieldCloudInstID: stringSchema("云实例 ID（INSTANCE 后端）"),
						fieldIP:          stringSchema("IP（IP 后端）"),
						fieldPort:        integerSchema("端口，缺省取 backend_port"),
						fieldWeight:      integerSchema("权重，缺省取规则级 weight"),
					}),
				},
			},
		},
		fieldBackendPort: map[string]any{"type": "integer", "title": "后端端口", "minimum": 1, "maximum": 65535},
		fieldWeight: map[string]any{
			"type": "integer", "title": "权重", "minimum": 0, "maximum": 100, "default": defaultWeight,
		},
	})
	schema["required"] = []string{fieldListener}
	return schema
}

func certificateSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"title":       "证书",
		"description": "HTTPS 监听器必填",
		"properties": map[string]any{
			fieldSSLMode:      stringSchema("认证类型：UNIDIRECTIONAL / MUTUAL"),
			fieldCACloudID:    stringSchema("CA 证书 ID"),
			fieldCertCloudIDs: map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
	}
}

// healthCheckSchema 原样透传给 bk-hcm 目标组健康检查（health_switch、check_type、http_check_path 等）。
func healthCheckSchema() map[string]any {
	return map[string]any{"type": "object", "title": "健康检查", "description": "bk-hcm 目标组健康检查配置"}
}

func objectSchema(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "properties": props}
}

func stringSchema(title string) map[string]any {
	return map[string]any{"type": "string", "title": title}
}

func integerSchema(title string) map[string]any {
	return map[string]any{"type": "integer", "title": title}
}

func annotated(schema map[string]any, mode string) map[string]any {
	schema[annotationUpdate] = mode
	return schema
}
