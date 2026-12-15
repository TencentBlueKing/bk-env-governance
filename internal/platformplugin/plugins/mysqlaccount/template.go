// Package mysqlaccount 定义 DBM MySQL 账号授权组件模板。
package mysqlaccount

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// dbmMySQLAccountMeta 定义 DBM MySQL 账号授权组件的模板元信息。
var dbmMySQLAccountMeta = plugin.ComponentTemplateMeta{
	Name:          "mysql-account",
	DisplayName:   "DBM MySQL 账号授权",
	Description:   "已停止新建，请改用 DBM MySQL 组件的 policies.accounts[]；存量实例保留查询、健康检查与删除能力。",
	Version:       "v1.2.2",
	Status:        "deprecated",
	Category:      plugin.CategoryDatabase,
	ComponentType: types.ComponentTypeMySQLAccount,
	Layer:         "component",
	Tags:          []string{"mysql", "account", "permission", "dbm", "database"},
}

// dbmMySQLAccountTemplate 返回 DBM MySQL 账号授权组件模板定义。
func dbmMySQLAccountTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		dbmMySQLAccountMeta,
		plugin.ProviderTemplateExt{
			Provider: types.ProviderDBM,
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "MySQL 账号授权",
				Description: "已停止新建，请改用 MySQL 组件的 policies.accounts[]",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newManagedCreateAction(),
					Delete:      newManagedDeleteAction(),
					Get:         newManagedGetAction(),
					HealthCheck: newManagedHealthCheckAction(),
				},
			},
		},
	)
}

func newManagedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "已停止新建，请改用 MySQL 组件的 policies.accounts[]",
		TimeoutSeconds: 1900,
		RetryCount:     3,
		InputSchema:    dbmMySQLAccountInputSchema(),
		OutputSchema:   dbmMySQLAccountOutputSchema(),
	}
}

func newManagedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "删除组件实例（不回收 DBM 账号、授权规则与机器授权，需到 DBM 控制台手动清理）",
		TimeoutSeconds: 300,
		RetryCount:     3,
		InputSchema:    dbmMySQLAccountRuntimeSchema(),
	}
}

func newManagedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取 MySQL 账号授权状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLAccountRuntimeSchema(),
		OutputSchema:   dbmMySQLAccountOutputSchema(),
	}
}

func newManagedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查 MySQL 账号授权状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLAccountRuntimeSchema(),
	}
}

func dbmMySQLAccountInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"description": "提示：删除本组件仅移除环境治理侧的实例记录，不会回收 DBM 侧的账号、授权规则与机器授权；" +
			"如需清理请到 DBM 控制台手动处理。",
		"ui:order": []string{"bk_biz_id", "account", "rule", "authorize"},
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID"),
			"account":   dbmMySQLAccountSectionSchema(),
			"rule":      dbmMySQLRuleSectionSchema(),
			"authorize": dbmMySQLAuthorizeSectionSchema(),
		},
		"required": []string{"bk_biz_id", "account", "rule"},
	}
}

// dbmMySQLAccountSectionSchema 账号分段：账号名 + 密码（对应 DBM「新建账号」）。
func dbmMySQLAccountSectionSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"title":       "账号",
		"description": "创建 MySQL 账号（账号名业务内唯一，已存在则创建失败）",
		"ui:group": map[string]interface{}{
			"showTitle": true,
		},
		"ui:order": []string{"account_user", "account_password"},
		"properties": map[string]interface{}{
			"account_user": map[string]interface{}{
				"type":        "string",
				"title":       "账号名",
				"description": "由 1~32 位字母、数字、下划线(_)、点(.)、减号(-)组成，以字母或数字开头",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ /^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$/.test($self.value) }}`,
						"message":   "账号名由 1~32 位字母、数字、下划线、点、减号组成，以字母或数字开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 app_rw",
				},
			},
			"account_password": map[string]interface{}{
				"type":  "string",
				"title": "账号密码",
				"description": "密码长度为 6 ~ 30；包含小写字母、数字、指定特殊字符(!@#_+[?(%*&)、" +
					"大写字母中的任意 1 种；平台不会保存密码，请自行保管",
				"ui:rules": []interface{}{
					"required",
					map[string]interface{}{
						"validator": `{{ !!$self.value && $self.value.length >= 6 && $self.value.length <= 30 }}`,
						"message":   "密码长度为 6 ~ 30",
					},
					map[string]interface{}{
						"validator": `{{ /^[A-Za-z0-9!@#_+\[?(%*&)]+$/.test($self.value) }}`,
						"message":   "包含小写字母、数字、指定特殊字符(!@#_+[?(%*&)、大写字母中的任意 1 种",
					},
				},
				"ui:component": map[string]interface{}{
					"type":        "password",
					"placeholder": "长度 6~30，含小写字母/数字/特殊字符/大写字母",
				},
			},
		},
		"required": []string{"account_user", "account_password"},
	}
}

// dbmMySQLRuleSectionSchema 授权规则分段：访问 DB + 权限（对应 DBM「授权规则」）。
func dbmMySQLRuleSectionSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"title":       "授权规则",
		"description": "为账号授予对指定 DB 的权限",
		"ui:group": map[string]interface{}{
			"showTitle": true,
		},
		"ui:order": []string{"access_db", "priv_dml", "priv_ddl", "priv_glob"},
		"properties": map[string]interface{}{
			"access_db": map[string]interface{}{
				"type":        "string",
				"title":       "访问 DB",
				"description": "授权可访问的数据库，% 代表全部",
				"ui:rules":    []interface{}{"required"},
				"ui:component": map[string]interface{}{
					"placeholder": "如 app_db 或 %",
				},
			},
			"priv_dml": map[string]interface{}{
				"type":        "string",
				"title":       "DML 权限",
				"description": "逗号分隔，可选：select, insert, update, delete, show view",
				"ui:component": map[string]interface{}{
					"placeholder": "如 select,insert,update,delete",
				},
			},
			"priv_ddl": map[string]interface{}{
				"type":  "string",
				"title": "DDL 权限",
				"description": "逗号分隔，可选：create, alter, drop, index, execute, create view, " +
					"trigger, event, create routine, alter routine, references, create temporary tables",
				"ui:component": map[string]interface{}{
					"placeholder": "如 create,alter,drop",
				},
			},
			"priv_glob": map[string]interface{}{
				"type":  "string",
				"title": "全局权限",
				"description": "逗号分隔，可选：file, trigger, event, create routine, alter routine, " +
					"replication client, replication slave, reload, process, show databases",
				"ui:component": map[string]interface{}{
					"placeholder": "如 show databases,process",
				},
			},
		},
		"required": []string{"access_db"},
	}
}

// dbmMySQLAuthorizeSectionSchema 集群授权分段（可选）：来源机器授权到目标集群。
func dbmMySQLAuthorizeSectionSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"title":       "集群授权（可选）",
		"description": "将来源机器授权访问目标 MySQL 集群；填写「目标集群 ID」和「来源机器」后才会提交机器授权工单",
		"ui:group": map[string]interface{}{
			"showTitle": true,
		},
		"ui:order": []string{"cluster_type", "cluster_ids", "target_instances", "source_ips"},
		"properties": map[string]interface{}{
			"cluster_type": map[string]interface{}{
				"type":        "string",
				"title":       "目标集群类型",
				"description": "如 tendbha / tendbsingle",
			},
			"cluster_ids": map[string]interface{}{
				"type":        "array",
				"title":       "目标集群 ID",
				"description": "目标 DBM 集群 ID 列表",
				"items":       map[string]interface{}{"type": "integer"},
			},
			"target_instances": map[string]interface{}{
				"type":        "array",
				"title":       "目标实例域名",
				"description": "目标实例访问域名列表",
				"items":       map[string]interface{}{"type": "string"},
			},
			"source_ips": map[string]interface{}{
				"type":        "array",
				"title":       "来源机器",
				"description": "被授权访问 MySQL 的来源机器列表",
				"items": map[string]interface{}{
					"type":     "object",
					"ui:order": []string{"ip", "bk_host_id"},
					"properties": map[string]interface{}{
						"ip": map[string]interface{}{
							"type":  "string",
							"title": "IP",
						},
						"bk_host_id": map[string]interface{}{
							"type":  "integer",
							"title": "主机 ID",
						},
					},
					"required": []string{"ip"},
				},
			},
		},
	}
}

// managed 删除/查询类操作不要求用户额外传参，运行时由插件基于持久化的 account 字段执行。
func dbmMySQLAccountRuntimeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
	}
}

func dbmMySQLAccountOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"account_id": map[string]interface{}{
				"type":        "integer",
				"description": "账号 ID",
			},
			"account_user": map[string]interface{}{
				"type":        "string",
				"description": "账号名",
			},
			"access_db": map[string]interface{}{
				"type":        "string",
				"description": "访问 DB",
			},
			"rule_ids": map[string]interface{}{
				"type":        "array",
				"description": "授权规则 ID 列表",
				"items":       map[string]interface{}{"type": "integer"},
			},
			"authorize_ticket_id": map[string]interface{}{
				"type":        "string",
				"description": "机器授权工单 ID",
			},
			"authorize_ticket_url": map[string]interface{}{
				"type":        "string",
				"description": "机器授权工单详情链接",
			},
			"status": dbmMySQLAccountStatusSchema(),
		},
	}
}

func dbmMySQLAccountStatusSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "object",
		"description": "统一状态结构",
		"properties": map[string]interface{}{
			"ready": map[string]interface{}{
				"type":        "boolean",
				"description": "资源是否就绪",
			},
			"phase": map[string]interface{}{
				"type":        "string",
				"description": "当前阶段",
			},
			"message": map[string]interface{}{
				"type":        "string",
				"description": "状态说明",
			},
			"reason": map[string]interface{}{
				"type":        "string",
				"description": "状态原因（可选，用于调试）",
			},
		},
		"required": []string{"ready", "phase"},
	}
}
