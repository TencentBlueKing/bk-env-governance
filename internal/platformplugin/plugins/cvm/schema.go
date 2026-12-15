package cvm

import (
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
)

// buildCVMOutputSchema 构造 CVM 组件的输出 schema。
func buildCVMOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]interface{}{
			"order_id": map[string]interface{}{
				"type":        "integer",
				"title":       "申领工单 ID",
				"description": "HCM CVM 申领工单 ID",
			},
			"order_status": map[string]interface{}{
				"type":        "string",
				"title":       "申领工单状态",
				"description": "HCM CVM 申领工单状态",
			},
			"asset_ids": map[string]interface{}{
				"type":        "array",
				"title":       "资产 ID 列表",
				"description": "CVM 交付后的 HCM 资产 ID 列表",
				"items":       map[string]interface{}{"type": "string"},
			},
			"ips": map[string]interface{}{
				"type":        "array",
				"title":       "IP 列表",
				"description": "CVM 交付后的 IP 列表",
				"items":       map[string]interface{}{"type": "string"},
			},
			"recycle_order_status": map[string]interface{}{
				"type":        "string",
				"title":       "删除状态",
				"description": "CVM 删除状态，当前直接返回 completed",
			},
			"status": map[string]interface{}{
				"type":        "object",
				"title":       "组件状态",
				"description": "统一组件状态信息",
				"properties": map[string]interface{}{
					"ready": map[string]interface{}{
						"type":  "boolean",
						"title": "是否就绪",
					},
					"phase": map[string]interface{}{
						"type":  "string",
						"title": "状态阶段",
					},
					"message": map[string]interface{}{
						"type":  "string",
						"title": "状态消息",
					},
				},
			},
			"bk_biz_id": bkBizIDOutputSchema(),
			"hosts":     hostsOutputSchema(),
		},
	}
}

func bkBizIDOutputSchema() map[string]any {
	return map[string]any{"type": "integer", "title": "蓝鲸业务 ID", "description": "主机所属业务"}
}

// hostsOutputSchema 逐台主机明细；bk_host_id / bk_cloud_id / ip / cloud_inst_id 为应用层载体标准字段。
func hostsOutputSchema() map[string]any {
	return map[string]any{
		"type":        "array",
		"title":       "主机明细",
		"description": "逐台主机的实例 ID、内网 IP 与云上状态",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cloud_id": map[string]any{"type": "string", "title": "云主机实例 ID"},
				"ips": map[string]any{
					"type": "array", "title": "内网 IP", "items": map[string]any{"type": "string"},
				},
				"status":        map[string]any{"type": "string", "title": "云上状态"},
				"ready":         map[string]any{"type": "boolean", "title": "是否就绪"},
				"bk_host_id":    map[string]any{"type": "integer", "title": "蓝鲸主机 ID"},
				"bk_cloud_id":   map[string]any{"type": "integer", "title": "云区域 ID"},
				"ip":            map[string]any{"type": "string", "title": "主内网 IP"},
				"cloud_inst_id": map[string]any{"type": "string", "title": "云主机实例 ID"},
			},
		},
	}
}

// buildCVMInputSchema 构造 CVM 组件的表单 schema。
func buildCVMInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"ui:order": []string{
			"bk_biz_id",
			"require_type",
			"expect_time",
			"replicas",
			"region",
			"device_type",
			"image_id",
			"charge_type",
			"charge_months",
			"system_disk",
			"data_disk",
		},
		"required": []string{
			"bk_biz_id",
			"require_type",
			"expect_time",
			"replicas",
			"region",
			"image_id",
			"system_disk",
			"charge_type",
		},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"require_type": map[string]interface{}{
				"type":    "integer",
				"title":   "需求类型",
				"enum":    []int{1, 2, 3, 6, 7},
				"default": 1,
				"ui:component": map[string]interface{}{
					"name":      "select",
					"clearable": false,
					"datasource": []map[string]interface{}{
						{"label": "常规项目", "value": 1},
						{"label": "春节保障", "value": 2},
						{"label": "机房裁撤", "value": 3},
						{"label": "滚服项目", "value": 6},
						{"label": "小额绿通", "value": 7},
					},
				},
			},
			"expect_time": map[string]interface{}{
				"type":        "string",
				"title":       "期望交付时间",
				"description": "格式：2006-01-02 15:04:05",
				"default":     "",
				"ui:component": map[string]interface{}{
					"name":        "dateTimeStringPicker",
					"type":        "datetime",
					"format":      "yyyy-MM-dd HH:mm:ss",
					"placeholder": "请选择期望交付时间",
				},
			},
			"replicas": map[string]interface{}{
				"type":    "integer",
				"title":   "申请数量",
				"minimum": 1,
				"default": 1,
			},
			"region": map[string]interface{}{
				"type":        "string",
				"title":       "地域",
				"description": "如：ap-shanghai、ap-guangzhou",
				"default":     "ap-nanjing",
			},
			"device_type": map[string]interface{}{
				"type":    "string",
				"title":   "机型",
				"default": "S3.2XLARGE16",
			},
			"image_id": map[string]interface{}{
				"type":        "string",
				"title":       "镜像 ID",
				"description": "如：img-fjxtfi0n",
				"default":     "img-fjxtfi0n",
			},
			"charge_type": map[string]interface{}{
				"type":    "string",
				"title":   "计费模式",
				"enum":    []string{"POSTPAID_BY_HOUR", "PREPAID"},
				"default": "POSTPAID_BY_HOUR",
				"ui:component": map[string]interface{}{
					"name": "radio",
					"datasource": []map[string]interface{}{
						{"label": "按量计费", "value": "POSTPAID_BY_HOUR"},
						{"label": "包年包月", "value": "PREPAID"},
					},
				},
			},
			"charge_months": map[string]interface{}{
				"type":    "integer",
				"title":   "计费时长（月）",
				"minimum": 1,
				"default": 1,
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"if":       "{{ $rootData.charge_type === 'PREPAID' }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": true,
							},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": false,
							},
						},
					},
					{
						"source": "charge_type",
						"if":     "{{ $dep[0].value === 'PREPAID' }}",
						"then": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": true,
							},
						},
						"else": map[string]interface{}{
							"state": map[string]interface{}{
								"visible": false,
							},
						},
					},
				},
			},
			"system_disk": systemDiskSchema("系统盘", 11),
			"data_disk": map[string]interface{}{
				"type":  "array",
				"title": "数据盘",
				"items": diskSchema("", 0),
				"ui:component": map[string]interface{}{
					"name": "bfArray",
				},
				"default": []interface{}{},
			},
		},
	}
}

// buildCVMImportedInputSchema 构造导入已有 CVM 的表单 schema。
// 画布填写阶段不做实时校验，真实存在性校验发生在部署任务查询环节
// （bk-hcm get_biz_cvm / list_biz_cvm，业务维度接口，bk_biz_id 自动注入；
// 不提供云账号选项，查询不限定账号，按实例 ID/内网 IP 在全业务范围内反查）。
// 一个组件可一次纳管多台主机：实例 ID 列表与内网 IP 列表至少填写一项，
// 两者都填时只使用实例 ID 列表（由插件在部署时校验，含数量上限）。
func buildCVMImportedInputSchema() map[string]any {
	return map[string]any{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"ui:order": []string{
			"bk_biz_id",
			"region",
			"instance_ids",
			"ips",
		},
		"required": []string{"bk_biz_id", "region"},
		"properties": map[string]any{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"region": map[string]any{
				"type":        "string",
				"title":       "地域",
				"description": "已有主机所在地域（如 ap-shanghai），以云上实际信息为准",
				"ui:component": map[string]any{
					"placeholder": "请输入主机所在地域",
				},
			},
			"instance_ids": importedTargetInputSchema(
				"云主机实例 ID 列表",
				fmt.Sprintf("云主机实例 ID（如 ins-xxxxxxxx）或 HCM 主机 ID；"+
					"填写多台时用分号、逗号、空格或换行分隔，最多 %d 台。"+
					"与内网 IP 列表至少填写一项，两者都填时只使用本项",
					maxImportedCVMTargets),
				"多台用分号/逗号/空格分隔，如 ins-aaaa;ins-bbbb",
			),
			"ips": importedTargetInputSchema(
				"内网 IP 列表",
				fmt.Sprintf("主机内网 IP；填写多台时用分号、逗号、空格或换行分隔，最多 %d 台。"+
					"与云主机实例 ID 列表至少填写一项",
					maxImportedCVMTargets),
				"多台用分号/逗号/空格分隔，如 10.0.0.1;10.0.0.2",
			),
		},
	}
}

// importedTargetInputSchema 构造导入标识输入字段：单个文本域，
// 多个标识用分号、逗号、空格或换行分隔（便于从表格/文档整列粘贴）。
func importedTargetInputSchema(title, description, placeholder string) map[string]any {
	return map[string]any{
		"type":        "string",
		"title":       title,
		"description": description,
		"ui:component": map[string]any{
			"type":        "textarea",
			"rows":        3,
			"placeholder": placeholder,
		},
	}
}

// buildCVMImportedOutputSchema 构造导入 CVM 的输出 schema。
// 与托管（managed）共享 ips/status 键名，依赖引用可透明复用；
// 另补充 cloud_ids（供依赖引用）、hosts（逐台明细，用于定位异常主机）
// 与 missing_targets（HCM 未确认的标识；部分未命中和全部未命中时都输出）。
// 不声明 asset_ids：bk-hcm 业务主机接口不返回固资号，导入路径无从回填。
func buildCVMImportedOutputSchema() map[string]any {
	return map[string]any{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]any{
			"cloud_ids": map[string]any{
				"type":        "array",
				"title":       "云主机实例 ID 列表",
				"description": "已纳管主机的云上实例 ID（cloud_id）列表",
				"items":       map[string]any{"type": "string"},
			},
			"ips": map[string]any{
				"type":        "array",
				"title":       "IP 列表",
				"description": "已纳管主机的内网 IP 列表（多台汇总去重）",
				"items":       map[string]any{"type": "string"},
			},
			"bk_biz_id": bkBizIDOutputSchema(),
			"hosts":     hostsOutputSchema(),
			"missing_targets": map[string]any{
				"type":        "array",
				"title":       "未找到的标识",
				"description": "在 bk-hcm 中未定位到的实例 ID / 内网 IP（不存在或无访问权限）",
				"items":       map[string]any{"type": "string"},
			},
			"status": map[string]any{
				"type":        "object",
				"title":       "组件状态",
				"description": "统一组件状态信息",
				"properties": map[string]any{
					"ready": map[string]any{
						"type":  "boolean",
						"title": "是否就绪",
					},
					"phase": map[string]any{
						"type":  "string",
						"title": "状态阶段",
					},
					"message": map[string]any{
						"type":  "string",
						"title": "状态消息",
					},
				},
			},
		},
	}
}

func systemDiskSchema(title string, order int) map[string]interface{} {
	schema := baseDiskSchema(title, order)
	properties := schema["properties"].(map[string]interface{})
	delete(properties, "disk_num")
	schema["ui:order"] = []string{"disk_type", "disk_size"}
	schema["ui:group"] = map[string]interface{}{
		"showTitle": true,
		"layout": map[string]interface{}{
			"container": map[string]interface{}{
				"display":             "grid",
				"gridGap":             "24px",
				"gridTemplateColumns": "1fr 1fr",
			},
		},
	}
	for _, field := range []string{"disk_type", "disk_size"} {
		if prop, ok := properties[field].(map[string]interface{}); ok {
			prop["ui:props"] = map[string]interface{}{
				"labelWidth": 0.1,
				"showTitle":  false,
			}
		}
	}
	schema["default"] = map[string]interface{}{
		"disk_type": "CLOUD_PREMIUM",
		"disk_size": 100,
	}
	return schema
}

func diskSchema(title string, order int) map[string]interface{} {
	schema := baseDiskSchema(title, order)
	properties := schema["properties"].(map[string]interface{})
	delete(properties, "disk_num")
	schema["ui:order"] = []string{"disk_type", "disk_size"}
	schema["default"] = map[string]interface{}{
		"disk_type": "CLOUD_PREMIUM",
		"disk_size": 100,
	}
	return schema
}

func baseDiskSchema(title string, order int) map[string]interface{} {
	schema := map[string]interface{}{
		"type":     "object",
		"required": []string{"disk_type", "disk_size"},
		"properties": map[string]interface{}{
			"disk_type": map[string]interface{}{
				"type":    "string",
				"title":   "磁盘类型",
				"enum":    []string{"CLOUD_PREMIUM", "CLOUD_SSD"},
				"default": "CLOUD_PREMIUM",
				"ui:component": map[string]interface{}{
					"name":      "select",
					"clearable": false,
					"datasource": []map[string]interface{}{
						{"label": "高性能云盘", "value": "CLOUD_PREMIUM"},
						{"label": "SSD云硬盘", "value": "CLOUD_SSD"},
					},
				},
			},
			"disk_size": map[string]interface{}{
				"type":    "integer",
				"title":   "磁盘大小（G）",
				"default": 100,
			},
			"disk_num": map[string]interface{}{
				"type":    "integer",
				"title":   "磁盘数量",
				"default": 1,
			},
		},
	}
	if title != "" {
		schema["title"] = title
	}
	if order > 0 {
		schema["ui:order"] = []string{"disk_type", "disk_size", "disk_num"}
	}
	return schema
}
