package clb

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	exprBackupZonesVisible = "{{ $self.formData.load_balancer_type !== 'OPEN' || " +
		"!$self.formData.address_ip_version || $self.formData.address_ip_version === 'IPV4' }}"
	exprBandwidthPackageVisible = "{{ $self.formData.load_balancer_type === 'OPEN' && " +
		"$self.formData.internet_charge_type === 'BANDWIDTH_PACKAGE' }}"
)

// CLBTemplateMeta CLB 组件的共享元信息
var CLBTemplateMeta = plugin.ComponentTemplateMeta{
	Name:        "clb",
	DisplayName: "负载均衡 CLB",
	Description: "通过 bk-hcm 网关异步创建腾讯云 CLB 实例（支持内网/公网），自动轮询交付状态；支持导入已有 CLB 纳管；" +
		"监听器与规则在 policies.listeners[] / policies.rules[] 中声明。",
	Version:       "v2.3.3",
	Category:      plugin.CategoryNetwork,
	ComponentType: types.ComponentTypeCLB,
	Layer:         "component",
	Tags:          []string{"clb", "load-balancer", "tencent-cloud", "access"},
}

func clbTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		CLBTemplateMeta,
		plugin.ProviderTemplateExt{
			Provider:         types.ProviderSystem,
			SubResourceTypes: clbSubResourceTypes(),
			PolicyContracts:  clbPolicyContracts(),
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 CLB",
				Description: "创建并管理腾讯云 CLB 实例，支持内网和公网。每次固定创建 1 个实例。",
				SpecSchema:  withDefaultPortRange(withImmutableFields(clbInputSchema())),
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      clbCreateAction(),
					Update:      clbUpdateAction(clbManagedUpdateInputSchema()),
					Get:         clbGetAction(),
					Delete:      clbDeleteAction(),
					HealthCheck: clbHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 CLB",
				Description: "导入已有腾讯云 CLB 实例，部署时查询回填 VIP 等输出值；删除时仅解除纳管，不销毁云上资源",
				SpecSchema:  withImmutableFields(clbImportedCreateInputSchema()),
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      clbImportedCreateAction(),
					Update:      clbUpdateAction(clbImportedIdentifierSchema()),
					Get:         clbImportedGetAction(),
					Delete:      clbImportedDeleteAction(),
					HealthCheck: clbImportedHealthCheckAction(),
				},
			},
			types.InstanceTypeReference: {
				Title: "引用空间级公共 CLB",
				Description: "绑定同空间的空间级公共 CLB，在其上管理本环境的监听器与规则；" +
					"不创建也不销毁 CLB，删除时只回收本实例创建的监听器与规则",
				SpecSchema: clbReferenceSpecSchema(),
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: clbReferenceAction("create", "校验所绑定的公共 CLB 并执行本环境的监听器与规则变更",
						clbReferenceSpecSchema()),
					Update: clbReferenceAction("update", "按策略变更本环境在公共 CLB 上的监听器与规则",
						clbReferenceSpecSchema()),
					Get: clbReferenceAction("get", "查询所绑定公共 CLB 的云上状态", clbReferenceSpecSchema()),
					Delete: clbReferenceAction("delete", "回收本环境在公共 CLB 上创建的监听器与规则（不删除 CLB）",
						clbReferenceSpecSchema()),
					HealthCheck: clbReferenceAction("health_check", "所绑定公共 CLB 健康检查", clbReferenceSpecSchema()),
				},
			},
		},
	)
}

// clbReferenceSpecSchema 是环境引用实例的基础配置：只声明所绑定的空间级公共 CLB，创建后不可修改。
// CLB 实例 ID、业务 ID 与默认端口池由平台在执行时从公共 CLB 合并。
func clbReferenceSpecSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			fieldSourceComponent: map[string]any{
				"type":        "string",
				"title":       "公共 CLB",
				"description": "从同空间的空间级公共 CLB 中选择，无需手填实例名称",
				"ui:component": map[string]any{
					"name":        "select",
					"placeholder": "请选择同空间公共 CLB",
					"remoteConfig": map[string]any{
						"url": "{{ '/api/v1/plugin-resources/select/space-clbs?space_id=' + " +
							"encodeURIComponent($context.spaceId || '') }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]any{
					{
						"lifetime": "init",
						"then": map[string]any{
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
				annotationUpdate: updateImmutable,
				annotationRef:    refForbid,
			},
		},
		"required": []string{fieldSourceComponent},
	}
}

func clbReferenceAction(action, description string, inputSchema map[string]any) *plugin.ActionDefinitionV2 {
	def := &plugin.ActionDefinitionV2{
		Action:         action,
		Description:    description,
		TimeoutSeconds: 600,
		RetryCount:     1,
		InputSchema:    inputSchema,
	}
	if action != "delete" && action != "health_check" {
		def.OutputSchema = clbOutputSchema()
	}
	return def
}

// withImmutableFields 将基础配置全部标注为创建后不可修改：CLB 本体只支持创建与删除，Update 仅执行策略变更。
func withImmutableFields(schema map[string]any) map[string]any {
	props, _ := schema["properties"].(map[string]any)
	for _, raw := range props {
		if field, ok := raw.(map[string]any); ok {
			field[annotationUpdate] = updateImmutable
		}
	}
	return schema
}

// withDefaultPortRange 增加默认端口池：监听器省略端口时从中分配。它只影响平台侧端口分配、不涉及云上 CLB 本体，
// 因此可原地修改，已分配的端口不受影响。
func withDefaultPortRange(schema map[string]any) map[string]any {
	field := portRangeSchema("默认端口池", "监听器省略 port 与 port_range 时，平台在该区间内分配空闲端口")
	field[annotationUpdate] = updateInPlace
	props, _ := schema["properties"].(map[string]any)
	props[fieldDefaultPortRange] = field
	if order, ok := schema["ui:order"].([]string); ok {
		schema["ui:order"] = append(order, fieldDefaultPortRange)
	}
	return schema
}

func clbUpdateAction(inputSchema map[string]any) *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "update",
		Description:    "按策略变更 CLB 监听器、规则、目标组与后端（不修改 CLB 本体）",
		TimeoutSeconds: 600,
		RetryCount:     1,
		InputSchema:    inputSchema,
		OutputSchema:   clbOutputSchema(),
	}
}

func clbCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "提交 CLB 创建申请（异步，支持内网/公网）",
		TimeoutSeconds: 600,
		RetryCount:     2,
		InputSchema:    clbInputSchema(),
		OutputSchema:   clbOutputSchema(),
	}
}

func clbGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "get",
		Description:    "查询 CLB 创建状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    clbIdentifierSchema(),
		OutputSchema:   clbOutputSchema(),
	}
}

func clbDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "回收监听器与规则后删除已交付的 CLB 实例",
		TimeoutSeconds: 120,
		RetryCount:     1,
		InputSchema:    clbIdentifierSchema(),
	}
}

func clbHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "health_check",
		Description:    "CLB 健康检查",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    clbIdentifierSchema(),
	}
}

func clbImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "导入已有 CLB 实例（部署时查询存在性并回填 VIP 等输出值）",
		TimeoutSeconds: 60,
		RetryCount:     1,
		InputSchema:    clbImportedCreateInputSchema(),
		OutputSchema:   clbOutputSchema(),
	}
}

func clbImportedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "get",
		Description:    "查询已导入 CLB 实例的云上状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    clbImportedIdentifierSchema(),
		OutputSchema:   clbOutputSchema(),
	}
}

func clbImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "解除 CLB 纳管（不删除云上真实资源）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    clbImportedIdentifierSchema(),
	}
}

func clbImportedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "health_check",
		Description:    "已导入 CLB 健康检查（远程验证）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    clbImportedIdentifierSchema(),
	}
}

// clbImportedCreateInputSchema 导入已有 CLB 的表单 Schema。
// 画布填写阶段不做实时校验，真实存在性校验发生在部署任务查询环节
// （bk-hcm list_biz_load_balancers 按 cloud_id 反查，无需账号/地域定位上下文）。
func clbImportedCreateInputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"load_balancer_id": map[string]any{
				"type":        "string",
				"title":       "CLB 实例 ID",
				"description": "已存在的负载均衡实例 Cloud ID（如 lb-xxxxxxxx）",
				"ui:component": map[string]any{
					"placeholder": "请输入 CLB 实例 ID（如 lb-xxxxxxxx）",
				},
			},
		},
		"required": []string{"bk_biz_id", "load_balancer_id"},
		"ui:order": []string{"bk_biz_id", "load_balancer_id"},
	}
}

// clbImportedIdentifierSchema 已导入 CLB 的标识 Schema（Get/Delete/HealthCheck 共用）
func clbImportedIdentifierSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"load_balancer_id": map[string]any{
				"type":  "string",
				"title": "CLB 实例 ID",
			},
		},
		"required": []string{"bk_biz_id", "load_balancer_id"},
	}
}

func clbInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"applicant": map[string]interface{}{
				"type":        "string",
				"title":       "申请人",
				"description": "实际提单人，由系统自动注入当前操作人",
				"ui:component": map[string]interface{}{
					"disabled": true,
				},
			},
			"region": map[string]interface{}{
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
			},
			"load_balancer_type": map[string]interface{}{
				"type":    "string",
				"title":   "网络类型",
				"default": clbTypeInternal,
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "内网", "value": clbTypeInternal},
						{"label": "公网", "value": clbTypeOpen},
					},
				},
			},
			"address_ip_version": map[string]interface{}{
				"type":    "string",
				"title":   "IP版本",
				"default": "IPV4",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "IPv4", "value": "IPV4"},
						{"label": "IPv6", "value": "IPv6FullChain"},
						{"label": "IPv6 NAT64", "value": "IPV6"},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "load_balancer_type",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' }}",
							},
						},
					},
				},
			},
			"cloud_vpc_id": map[string]interface{}{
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
			},
			"cloud_subnet_id": map[string]interface{}{
				"type":  "string",
				"title": "子网",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "请先选择 VPC",
					"remoteConfig": map[string]interface{}{
						"url": "{{ '/api/v1/plugin-resources/select/subnets?bk_biz_id=' + " +
							"$rootData.bk_biz_id + '&region=' + $rootData.region + " +
							"'&cloud_vpc_id=' + $rootData.cloud_vpc_id }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "load_balancer_type",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'INTERNAL' }}",
							},
						},
					},
					{
						"source": "cloud_vpc_id",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"zones": map[string]interface{}{
				"type":        "array",
				"title":       "主可用区",
				"description": "自研云内网支持选择多个主可用区。",
				"items":       map[string]interface{}{"type": "string"},
				"uniqueItems": true,
				"ui:component": map[string]interface{}{
					"name":        "select",
					"multiple":    true,
					"placeholder": "请先选择地域",
					"remoteConfig": map[string]interface{}{
						"url":    "{{ '/api/v1/plugin-resources/select/zones?region=' + $rootData.region }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "region",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": []string{}},
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"backup_zones": map[string]interface{}{
				"type":        "array",
				"title":       "备可用区",
				"description": "仅部分地域和 IPv4 实例支持备可用区。",
				"items":       map[string]interface{}{"type": "string"},
				"uniqueItems": true,
				"ui:component": map[string]interface{}{
					"name":        "select",
					"multiple":    true,
					"placeholder": "请先选择地域",
					"remoteConfig": map[string]interface{}{
						"url":    "{{ '/api/v1/plugin-resources/select/zones?region=' + $rootData.region }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "region",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": []string{}},
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": exprBackupZonesVisible,
							},
						},
					},
					{
						"source": []string{"load_balancer_type", "address_ip_version"},
						"if":     exprBackupZonesVisible,
						"then": map[string]interface{}{
							"state": map[string]interface{}{"visible": true},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{"visible": false, "value": []string{}},
						},
					},
				},
			},
			"vip_isp": map[string]interface{}{
				"type":        "string",
				"title":       "公网运营商线路",
				"description": "选择移动、联通或电信单线时，网络计费模式须为共享带宽包。",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "请选择运营商线路",
					"datasource": []map[string]interface{}{
						{"label": "BGP 多线", "value": vipIspBGP},
						{"label": "中国移动（CMCC）", "value": vipIspCMCC},
						{"label": "中国联通（CUCC）", "value": vipIspCUCC},
						{"label": "中国电信（CTCC）", "value": vipIspCTCC},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' }}",
							},
						},
					},
					{
						"source": "load_balancer_type",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' }}",
							},
						},
					},
					{
						"target": "internet_charge_type",
						"if":     "{{ $self.value === 'CMCC' || $self.value === 'CUCC' || $self.value === 'CTCC' }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"value": chargeTypeBandwidthPackage,
							},
						},
					},
				},
			},
			"zhi_tong": map[string]interface{}{
				"type":        "boolean",
				"title":       "直通",
				"description": "开启后将跳过 CLB，流量直接到达后端服务",
				"default":     false,
				"ui:reactions": []map[string]interface{}{
					{
						"source": "load_balancer_type",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' }}",
							},
						},
					},
				},
			},
			"load_balancer_pass_to_target": map[string]interface{}{
				"type":        "boolean",
				"title":       "安全组放通",
				"description": "true=放通，仅验证CLB安全组；false=不放通，需同时验证CLB和后端实例安全组",
				"default":     false,
			},
			"sla_type": map[string]interface{}{
				"type":  "string",
				"title": "规格类型",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "留空为共享型",
					"datasource": []map[string]interface{}{
						{"label": "共享型", "value": ""},
						{"label": "clb.c2.medium", "value": "clb.c2.medium"},
						{"label": "clb.c3.small", "value": "clb.c3.small"},
						{"label": "clb.c3.medium", "value": "clb.c3.medium"},
						{"label": "clb.c4.small", "value": "clb.c4.small"},
						{"label": "clb.c4.medium", "value": "clb.c4.medium"},
						{"label": "clb.c4.large", "value": "clb.c4.large"},
						{"label": "clb.c4.xlarge", "value": "clb.c4.xlarge"},
					},
				},
			},
			"internet_charge_type": map[string]interface{}{
				"type":  "string",
				"title": "网络计费模式",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "按流量计费", "value": "TRAFFIC_POSTPAID_BY_HOUR"},
						{"label": "按带宽计费", "value": "BANDWIDTH_POSTPAID_BY_HOUR"},
						{"label": "共享带宽包", "value": chargeTypeBandwidthPackage},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "load_balancer_type",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' }}",
							},
						},
					},
				},
			},
			"bandwidth_package_id": map[string]interface{}{
				"type":        "string",
				"title":       "带宽包 ID",
				"description": "使用共享带宽包计费时必填。",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入带宽包 ID",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": exprBandwidthPackageVisible,
							},
						},
					},
					{
						"source": []string{"load_balancer_type", "internet_charge_type"},
						"if":     exprBandwidthPackageVisible,
						"then": map[string]interface{}{
							"state": map[string]interface{}{"visible": true},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{"visible": false, "value": ""},
						},
					},
				},
			},
			"bandwidthpkg_sub_type": map[string]interface{}{
				"type":        "string",
				"title":       "带宽包类型",
				"description": "与所选共享带宽包的类型保持一致。",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "请选择带宽包类型",
					"datasource": []map[string]interface{}{
						{"label": "单线（SINGLEISP）", "value": "SINGLEISP"},
						{"label": "多线（BGP）", "value": "BGP"},
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": exprBandwidthPackageVisible,
							},
						},
					},
					{
						"source": []string{"load_balancer_type", "internet_charge_type"},
						"if":     exprBandwidthPackageVisible,
						"then": map[string]interface{}{
							"state": map[string]interface{}{"visible": true},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{"visible": false, "value": ""},
						},
					},
				},
			},
			"internet_max_bandwidth_out": map[string]interface{}{
				"type":    "integer",
				"title":   "带宽上限(Mbps)",
				"default": 1,
				"minimum": 1,
				"maximum": 10240,
			},
			"vip": map[string]interface{}{
				"type":        "string",
				"title":       "绑定 EIP 地址",
				"description": "绑定已有的弹性公网 IP 地址。IPv6 NAT64 不支持。",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入弹性公网 IP 地址",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type === 'OPEN' && $self.formData.address_ip_version !== 'IPV6' }}",
							},
						},
					},
					{
						"source": []string{"load_balancer_type", "address_ip_version"},
						"if":     "{{ $self.formData.load_balancer_type === 'OPEN' && $self.formData.address_ip_version !== 'IPV6' }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{"visible": true},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{"visible": false, "value": ""},
						},
					},
				},
			},
			"cloud_eip_id": map[string]interface{}{
				"type":        "string",
				"title":       "绑定 EIP ID",
				"description": "绑定已有的弹性公网 IP ID。",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 EIP ID",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": "{{ $self.formData.load_balancer_type !== 'OPEN' }}",
							},
						},
					},
					{
						"source": "load_balancer_type",
						"if":     "{{ $self.formData.load_balancer_type !== 'OPEN' }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{"visible": true},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{"visible": false, "value": ""},
						},
					},
				},
			},
			"auto_renew": map[string]interface{}{
				"type":        "boolean",
				"title":       "自动续费",
				"description": "按月付费自动续费",
				"default":     false,
			},
			"tgw_group_name": map[string]interface{}{
				"type":        "string",
				"title":       "TGW 独占集群标签",
				"description": "填写 ziyan_mianliu 可开启自研云免流。",
				"ui:component": map[string]interface{}{
					"placeholder": "例如：ziyan_mianliu",
				},
			},
			"name": map[string]interface{}{
				"type":        "string",
				"title":       "实例名称",
				"description": "最长 60 个字符。",
				"maxLength":   60,
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 CLB 实例名称",
				},
			},
			"memo": map[string]interface{}{
				"type":        "string",
				"title":       "实例备注",
				"description": "写入 CLB 配置的备注，最长 255 个字符。",
				"maxLength":   255,
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        3,
					"placeholder": "请输入实例备注",
				},
			},
			"remark": map[string]interface{}{
				"type":        "string",
				"title":       "审批单备注",
				"description": "展示在审批单上的备注，最长 255 个字符。",
				"maxLength":   255,
				"ui:component": map[string]interface{}{
					"type":        "textarea",
					"rows":        2,
					"placeholder": "请输入审批单备注",
				},
			},
		},
		"required": []string{"bk_biz_id", "region", "name", "cloud_vpc_id", "load_balancer_type"},
		"ui:order": []string{
			"bk_biz_id",
			"region",
			"load_balancer_type",
			"address_ip_version",
			"cloud_vpc_id",
			"cloud_subnet_id",
			"zones",
			"backup_zones",
			"vip_isp",
			"zhi_tong",
			"load_balancer_pass_to_target",
			"sla_type",
			"internet_charge_type",
			"bandwidth_package_id",
			"bandwidthpkg_sub_type",
			"internet_max_bandwidth_out",
			"vip",
			"cloud_eip_id",
			"auto_renew",
			"tgw_group_name",
			"name",
			"memo",
			"remark",
			"applicant",
		},
	}
}

func clbOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"application_id": map[string]interface{}{
				"type":        "string",
				"title":       "申请单ID",
				"description": "bk-hcm 申请单 ID",
			},
			"application_status": map[string]interface{}{
				"type":        "string",
				"title":       "申请状态",
				"description": "pending/pass/delivering/completed/rejected/deliver_error",
			},
			"load_balancer_id": map[string]interface{}{
				"type":        "string",
				"title":       "CLB Cloud ID",
				"description": "腾讯云 CLB Cloud ID（如 lb-xxxxxxxx）",
			},
			"hcm_lb_id": map[string]interface{}{
				"type":        "string",
				"title":       "HCM 内部 ID",
				"description": "bk-hcm 内部 ID（用于删除操作）",
			},
			"private_ipv4_address": map[string]interface{}{
				"type":        "string",
				"title":       "内网 IPv4 地址",
				"description": "CLB 实例的内网 VIP 地址",
			},
			"public_ipv4_address": map[string]interface{}{
				"type":        "string",
				"title":       "公网 IPv4 地址",
				"description": "公网 CLB 实例的公网 VIP 地址",
			},
			"error": map[string]interface{}{
				"type":        "string",
				"title":       "错误信息",
				"description": "交付失败时的错误原因",
			},
			"status": map[string]interface{}{
				"type":  "object",
				"title": "统一状态",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean", "description": "组件是否就绪"},
					"phase":   map[string]interface{}{"type": "string", "description": "running/pending/failed/unknown"},
					"message": map[string]interface{}{"type": "string", "description": "状态描述"},
				},
			},
		},
	}
}

// clbManagedUpdateInputSchema 是已部署托管 CLB 可编辑的基础配置：CLB 本体不可修改，只开放平台侧使用的默认端口池。
// 申请单 ID 等定位信息在执行时由任务层从组件输出合并，不要求随编辑提交。
func clbManagedUpdateInputSchema() map[string]interface{} {
	return withDefaultPortRange(map[string]interface{}{"type": "object", "properties": map[string]interface{}{}})
}

func clbIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"application_id": plugin.HiddenStringField("申请单 ID", "bk-hcm 申请单 ID"),
		},
		"required": []string{"application_id"},
	}
}
