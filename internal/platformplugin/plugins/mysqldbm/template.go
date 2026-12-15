// Package mysqldbm 定义 DBM MySQL 组件模板。
package mysqldbm

import (
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	schemaFieldDisasterToleranceLevel = "disaster_tolerance_level"
	schemaFieldSubZoneIDs             = "sub_zone_ids"
	schemaKeyState                    = "state"
	schemaKeyDisabled                 = "disabled"
	schemaKeyVisible                  = "visible"
	schemaKeyThen                     = "then"
	schemaAnnotationUpdate            = "x-update"
	schemaAnnotationKey               = "x-key"
	schemaAnnotationSecret            = "x-secret"
	schemaAnnotationRef               = "x-ref"
	updateModeImmutable               = "immutable"
	updateModeInPlace                 = "in_place"
	refModeForbid                     = "forbid"
	policyFieldAccounts               = "accounts"
	subResourceTypeAccount            = "account"
	accountKeyFormat                  = "account/{name}"
	accountNamePattern                = "^[A-Za-z_][A-Za-z0-9_]*$"
	accountPasswordPattern            = `^[A-Za-z0-9!@#_+\[?(%*&)]+$`
	accountPasswordMinLength          = 6
	accountPasswordMaxLength          = 30

	schemaKeyType        = "type"
	schemaKeyTitle       = "title"
	schemaKeyDescription = "description"
	schemaKeyProperties  = "properties"
	schemaKeyRequired    = "required"
	schemaKeyItems       = "items"
	schemaKeyDefault     = "default"
	schemaTypeObject     = "object"
	schemaTypeString     = "string"
	schemaTypeInteger    = "integer"
	schemaTypeArray      = "array"

	fieldName      = "name"
	fieldGrants    = "grants"
	fieldPassword  = "password"
	fieldUser      = "user"
	fieldAccessDB  = "access_db"
	fieldDML       = "dml"
	fieldDDL       = "ddl"
	fieldGlob      = "glob"
	fieldBkBizID   = "bk_biz_id"
	fieldClusterID = "cluster_id"
	fieldAccountID = "account_id"
	fieldRuleIDs   = "rule_ids"
	fieldSourceIPs = "source_ips"
	fieldIP        = "ip"
	fieldBkHostID  = "bk_host_id"
	modeSingle     = "single"
	modeHA         = "ha"
	uiCompSelect   = "select"
	uiKeyLabel     = "label"
	uiKeyValue     = "value"
)

// dbmMySQLMeta 定义 DBM MySQL 专属模板元信息。
var dbmMySQLMeta = plugin.ComponentTemplateMeta{
	Name:          "mysql",
	DisplayName:   "DBM MySQL",
	Description:   "基于蓝鲸 DBM 的 MySQL 集群，支持托管创建与导入纳管。",
	Version:       "v1.1.0",
	Category:      plugin.CategoryDatabase,
	ComponentType: types.ComponentTypeMySQL,
	Layer:         "component",
	Tags:          []string{"mysql", "database", "dbm", "middleware"},
}

// dbmMySQLTemplate 返回 DBM MySQL 组件模板定义。
func dbmMySQLTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		dbmMySQLMeta,
		plugin.ProviderTemplateExt{
			Provider:         types.ProviderDBM,
			SubResourceTypes: dbmMySQLSubResourceTypes(),
			PolicyContracts:  dbmMySQLPolicyContracts(),
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 MySQL",
				Description: "通过 DBM 创建并全生命周期管理 MySQL 集群",
				SpecSchema:  dbmMySQLManagedInputSchema(),
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newManagedCreateAction(),
					Update:      newManagedUpdateAction(),
					Delete:      newManagedDeleteAction(),
					Get:         newManagedGetAction(),
					HealthCheck: newManagedHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 MySQL",
				Description: "导入已有 DBM MySQL 集群，仅做状态管理与纳管解绑",
				SpecSchema:  dbmMySQLClusterIDSchema(),
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      newImportedCreateAction(),
					Update:      newImportedUpdateAction(),
					Delete:      newImportedDeleteAction(),
					Get:         newImportedGetAction(),
					HealthCheck: newImportedHealthCheckAction(),
				},
			},
		},
	)
}

func dbmMySQLSubResourceTypes() []*plugin.SubResourceTypeDefinition {
	return []*plugin.SubResourceTypeDefinition{
		{
			Name:       subResourceTypeAccount,
			Title:      "MySQL 账号",
			SpecSchema: dbmMySQLAccountSubResourceSpecSchema(),
		},
	}
}

func dbmMySQLPolicyContracts() []*plugin.PolicyContractDefinition {
	return []*plugin.PolicyContractDefinition{
		{
			Field:            policyFieldAccounts,
			Title:            "数据库账号",
			UniqueBy:         []string{fieldName},
			KeyFormat:        accountKeyFormat,
			SubResourceTypes: []string{subResourceTypeAccount},
			ItemSchema:       dbmMySQLAccountPolicyItemSchema(),
			OutputSchema:     dbmMySQLAccountPolicyOutputSchema(),
		},
	}
}

func dbmMySQLAccountPolicyItemSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType:          schemaTypeObject,
		"additionalProperties": false,
		schemaKeyRequired:      []string{fieldName, fieldPassword, fieldGrants},
		schemaKeyProperties: map[string]interface{}{
			fieldName: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "账号名",
				schemaKeyDescription:   "MySQL 账号名，满足 [A-Za-z_][A-Za-z0-9_]*，创建后不可修改",
				"pattern":              accountNamePattern,
				schemaAnnotationUpdate: updateModeImmutable,
				schemaAnnotationRef:    refModeForbid,
			},
			fieldPassword: dbmMySQLAccountPasswordSchema(),
			fieldGrants: map[string]interface{}{
				schemaKeyType:        schemaTypeArray,
				schemaKeyTitle:       "库级授权规则",
				schemaKeyDescription: "为账号授予对指定 DB 的 DML / DDL / 全局权限",
				"minItems":           1,
				schemaAnnotationKey:  fieldAccessDB,
				schemaKeyItems:       dbmMySQLAccountGrantSchema(),
			},
			fieldSourceIPs: dbmMySQLAccountSourceIPsSchema(),
		},
	}
}

// dbmMySQLAccountSourceIPsSchema 描述集群授权的访问来源机器。
// 不填时只创建账号和授权规则，不向集群提交授权单据（DBM 不接受空访问源的授权单据）。
func dbmMySQLAccountSourceIPsSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType:  schemaTypeArray,
		schemaKeyTitle: "访问来源机器",
		schemaKeyDescription: "允许使用该账号访问本集群的机器；填写后会向本集群提交授权单据，" +
			"不填则只创建账号与授权规则。移除来源机器不会回收 DBM 上已生效的授权",
		schemaAnnotationUpdate: updateModeInPlace,
		schemaAnnotationKey:    fieldIP,
		schemaKeyItems: map[string]interface{}{
			schemaKeyType:          schemaTypeObject,
			"additionalProperties": false,
			schemaKeyRequired:      []string{fieldIP},
			schemaKeyProperties: map[string]interface{}{
				fieldIP: map[string]interface{}{
					schemaKeyType:        schemaTypeString,
					schemaKeyTitle:       "IP",
					schemaKeyDescription: "来源机器 IP",
				},
				fieldBkHostID: map[string]interface{}{
					schemaKeyType:        schemaTypeInteger,
					schemaKeyTitle:       "主机 ID",
					schemaKeyDescription: "可选，蓝鲸 CMDB 主机 ID",
				},
			},
		},
	}
}

func dbmMySQLAccountPasswordSchema() map[string]interface{} {
	rule := fmt.Sprintf("长度 %d ~ %d，可包含大小写字母、数字及特殊字符 !@#_+[?(%%*&)",
		accountPasswordMinLength, accountPasswordMaxLength)
	return map[string]interface{}{
		schemaKeyType:          schemaTypeString,
		schemaKeyTitle:         "账号密码",
		schemaKeyDescription:   rule + "；创建后不可修改",
		"minLength":            accountPasswordMinLength,
		"maxLength":            accountPasswordMaxLength,
		"pattern":              accountPasswordPattern,
		schemaAnnotationSecret: true,
		schemaAnnotationUpdate: updateModeImmutable,
		"ui:component": map[string]interface{}{
			schemaKeyType: fieldPassword,
		},
	}
}

func dbmMySQLAccountGrantSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType:          schemaTypeObject,
		"additionalProperties": false,
		schemaKeyRequired:      []string{fieldAccessDB},
		schemaKeyProperties: map[string]interface{}{
			fieldAccessDB: map[string]interface{}{
				schemaKeyType:        schemaTypeString,
				schemaKeyTitle:       "访问 DB",
				schemaKeyDescription: "授权可访问的数据库，% 代表全部",
			},
			fieldDML: map[string]interface{}{
				schemaKeyType:        schemaTypeArray,
				schemaKeyTitle:       "DML 权限",
				schemaKeyDescription: "如 select, insert, update, delete, show view",
				schemaKeyItems:       map[string]interface{}{schemaKeyType: schemaTypeString},
			},
			fieldDDL: map[string]interface{}{
				schemaKeyType:        schemaTypeArray,
				schemaKeyTitle:       "DDL 权限",
				schemaKeyDescription: "如 create, alter, drop, index, execute",
				schemaKeyItems:       map[string]interface{}{schemaKeyType: schemaTypeString},
			},
			fieldGlob: map[string]interface{}{
				schemaKeyType:        schemaTypeArray,
				schemaKeyTitle:       "全局权限",
				schemaKeyDescription: "如 show databases, process, replication client",
				schemaKeyItems:       map[string]interface{}{schemaKeyType: schemaTypeString},
			},
		},
	}
}

func dbmMySQLAccountPolicyOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType:     schemaTypeObject,
		schemaKeyRequired: []string{fieldUser, fieldPassword},
		schemaKeyProperties: map[string]interface{}{
			fieldUser: map[string]interface{}{
				schemaKeyType:        schemaTypeString,
				schemaKeyDescription: "数据库账号名",
			},
			fieldPassword: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyDescription:   "账号密码",
				schemaAnnotationSecret: true,
			},
		},
	}
}

func dbmMySQLAccountSubResourceSpecSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType:     schemaTypeObject,
		schemaKeyRequired: []string{fieldName, fieldPassword, fieldGrants},
		schemaKeyProperties: map[string]interface{}{
			fieldName: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				"pattern":              accountNamePattern,
				schemaAnnotationUpdate: updateModeImmutable,
				schemaAnnotationRef:    refModeForbid,
			},
			fieldPassword: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaAnnotationSecret: true,
				schemaAnnotationUpdate: updateModeImmutable,
			},
			fieldGrants: map[string]interface{}{
				schemaKeyType:          schemaTypeArray,
				schemaAnnotationUpdate: updateModeInPlace,
				schemaAnnotationKey:    fieldAccessDB,
				schemaKeyItems:         dbmMySQLAccountGrantSchema(),
			},
			fieldSourceIPs: dbmMySQLAccountSourceIPsSchema(),
		},
	}
}

func withImmutableField(field map[string]interface{}) map[string]interface{} {
	field[schemaAnnotationUpdate] = updateModeImmutable
	return field
}

func newManagedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "通过 DBM 创建新的 MySQL 集群",
		TimeoutSeconds: 1900,
		RetryCount:     3,
		InputSchema:    dbmMySQLManagedInputSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func newManagedUpdateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionUpdate),
		Description:    "更新 DBM MySQL 子资源（如账号策略）",
		TimeoutSeconds: 600,
		RetryCount:     1,
		InputSchema:    dbmMySQLManagedInputSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func dbmMySQLManagedInputSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType: schemaTypeObject,
		schemaKeyProperties: map[string]interface{}{
			fieldBkBizID: withImmutableField(plugin.HiddenBkBizIDField("业务ID", "蓝鲸业务 ID")),
			"deployment_mode": map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "部署模式",
				schemaKeyDescription:   "single: 单节点; ha: 高可用",
				"enum":                 []string{modeSingle, modeHA},
				schemaAnnotationUpdate: updateModeImmutable,
				"ui:component": map[string]interface{}{
					fieldName: uiCompSelect,
					"datasource": []map[string]interface{}{
						{uiKeyLabel: "单节点 (single)", uiKeyValue: modeSingle},
						{uiKeyLabel: "高可用 (ha)", uiKeyValue: modeHA},
					},
				},
			},
			"db_module_id": map[string]interface{}{
				schemaKeyType:          schemaTypeInteger,
				schemaKeyTitle:         "数据库参数模块",
				schemaKeyDescription:   "DBM 数据库参数模块 ID",
				schemaAnnotationUpdate: updateModeImmutable,
			},
			"cluster_name": map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "集群名称",
				schemaKeyDescription:   "集群名；建议在业务内唯一，常用英文、数字、下划线或连字符",
				schemaAnnotationUpdate: updateModeImmutable,
				"ui:rules": []interface{}{
					schemaKeyRequired,
					map[string]interface{}{
						"validator": `{{ /^[A-Za-z0-9][A-Za-z0-9_-]*$/.test($self.value) }}`,
						"message":   "集群名称只能包含字母、数字、下划线和连字符，且不能以下划线或连字符开头",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "如 my-mysql-cluster",
				},
			},
			"spec": map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "规格",
				schemaKeyDescription:   "机器规格预设，映射到配置文件中的 spec_presets",
				"enum":                 []string{defaultSpecName, "medium", "large"},
				schemaKeyDefault:       defaultSpecName,
				schemaAnnotationUpdate: updateModeImmutable,
			},
			fieldCity: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "地域",
				schemaKeyDescription:   "城市/地域编码",
				schemaKeyDefault:       defaultCity,
				schemaAnnotationUpdate: updateModeImmutable,
			},
			"bk_cloud_id": map[string]interface{}{
				schemaKeyType:          schemaTypeInteger,
				schemaKeyTitle:         "云区域",
				schemaKeyDescription:   "云区域 ID，0 表示直连区域",
				schemaKeyDefault:       0,
				schemaAnnotationUpdate: updateModeImmutable,
			},
			"port": map[string]interface{}{
				schemaKeyType:          schemaTypeInteger,
				schemaKeyTitle:         "访问端口",
				schemaKeyDescription:   "可选。single 模式指定 MySQL 端口；HA 模式指定 Proxy 端口（用户实际访问入口）。未填写时使用系统默认值。",
				"minimum":              1024,
				"maximum":              65535,
				schemaAnnotationUpdate: updateModeImmutable,
				"ui:rules": []interface{}{
					map[string]interface{}{
						"validator": "{{ !$self.value || (Number.isInteger(Number($self.value)) && " +
							"Number($self.value) >= 1024 && Number($self.value) <= 65535) }}",
						"message": "端口必须是 1024-65535 之间的整数",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "留空使用默认端口",
				},
			},
			"mysql_port": map[string]interface{}{
				schemaKeyType:          schemaTypeInteger,
				schemaKeyTitle:         "MySQL 起始端口",
				schemaKeyDescription:   "可选。仅 HA 生效，覆盖后端 MySQL 起始端口。single 模式忽略。未填写时使用平台默认值。",
				"minimum":              1024,
				"maximum":              65535,
				schemaAnnotationUpdate: updateModeImmutable,
				"ui:component": map[string]interface{}{
					"placeholder": "留空使用默认 MySQL 端口",
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "deployment_mode",
						"if":     `{{ $dep[0].value === 'ha' }}`,
						schemaKeyThen: map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyDisabled: false,
								schemaKeyVisible:  true,
							},
						},
						"else": map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyDisabled: true,
								schemaKeyVisible:  false,
							},
						},
					},
					{
						"lifetime": "init",
						schemaKeyThen: map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyDisabled: "{{ $rootData.deployment_mode !== 'ha' }}",
								schemaKeyVisible:  "{{ $rootData.deployment_mode === 'ha' }}",
							},
						},
					},
				},
			},
			schemaFieldDisasterToleranceLevel: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "容灾级别",
				schemaKeyDescription:   "选填。支持跨园区、指定园区、跨机架和无容灾；缺省回退平台默认值。指定园区需同时填写园区 ID。",
				schemaAnnotationUpdate: updateModeImmutable,
				"enum": []string{
					defaultDisasterToleranceLevel,
					disasterCrossSubzone,
					disasterSameSubzone,
					disasterCrossRack,
				},
				"ui:component": map[string]interface{}{
					fieldName: uiCompSelect,
					"datasource": []map[string]interface{}{
						{uiKeyLabel: "无", uiKeyValue: defaultDisasterToleranceLevel},
						{uiKeyLabel: "跨园区", uiKeyValue: disasterCrossSubzone},
						{uiKeyLabel: "指定园区", uiKeyValue: disasterSameSubzone},
						{uiKeyLabel: "跨机架", uiKeyValue: disasterCrossRack},
					},
				},
			},
			schemaFieldSubZoneIDs: map[string]interface{}{
				schemaKeyType:          schemaTypeArray,
				schemaKeyTitle:         "园区 ID",
				schemaKeyDescription:   "指定园区（SAME_SUBZONE）时必填；其它级别可选。",
				schemaAnnotationUpdate: updateModeImmutable,
				schemaKeyItems: map[string]interface{}{
					schemaKeyType: schemaTypeInteger,
					"minimum":     1,
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "disaster_tolerance_level",
						"if":     `{{ $dep[0].value === 'SAME_SUBZONE' }}`,
						schemaKeyThen: map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyVisible:  true,
								schemaKeyDisabled: false,
							},
						},
						"else": map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyVisible:  false,
								schemaKeyDisabled: true,
							},
						},
					},
					{
						"lifetime": "init",
						schemaKeyThen: map[string]interface{}{
							schemaKeyState: map[string]interface{}{
								schemaKeyVisible: "{{ $rootData.disaster_tolerance_level === 'SAME_SUBZONE' }}",
							},
						},
					},
				},
			},
		},
		"required": []string{"bk_biz_id", "deployment_mode", "db_module_id", "cluster_name"},
		"if": map[string]interface{}{
			"properties": map[string]interface{}{
				schemaFieldDisasterToleranceLevel: map[string]interface{}{"const": disasterSameSubzone},
			},
			"required": []string{schemaFieldDisasterToleranceLevel},
		},
		schemaKeyThen: map[string]interface{}{
			"required": []string{schemaFieldSubZoneIDs},
			"properties": map[string]interface{}{
				schemaFieldSubZoneIDs: map[string]interface{}{"minItems": 1},
			},
		},
	}
}

func newManagedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "删除 DBM MySQL 集群",
		TimeoutSeconds: 300,
		RetryCount:     3,
		InputSchema:    dbmMySQLManagedRuntimeSchema(),
	}
}

func newManagedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取 DBM MySQL 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLManagedRuntimeSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func newManagedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查 DBM MySQL 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLManagedRuntimeSchema(),
	}
}

func newImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "导入已有 DBM MySQL 集群",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLClusterIDSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func newImportedUpdateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionUpdate),
		Description:    "更新导入 DBM MySQL 子资源（如账号策略）",
		TimeoutSeconds: 600,
		RetryCount:     1,
		InputSchema:    dbmMySQLClusterIDSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func newImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "解除 DBM MySQL 集群纳管",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLClusterIDSchema(),
	}
}

func newImportedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "获取导入 DBM MySQL 集群状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLClusterIDSchema(),
		OutputSchema:   dbmMySQLOutputSchema(),
	}
}

func newImportedHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查导入 DBM MySQL 集群健康状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    dbmMySQLClusterIDSchema(),
	}
}

func dbmMySQLClusterIDSchema() map[string]interface{} {
	return map[string]interface{}{
		schemaKeyType: schemaTypeObject,
		"ui:order":    []string{fieldBkBizID, fieldClusterID},
		schemaKeyProperties: map[string]interface{}{
			fieldBkBizID: withImmutableField(plugin.HiddenBkBizIDField("业务 ID", "蓝鲸业务 ID，用于校验集群归属业务")),
			fieldClusterID: map[string]interface{}{
				schemaKeyType:          schemaTypeString,
				schemaKeyTitle:         "集群 ID",
				schemaKeyDescription:   "DBM 集群 ID",
				schemaAnnotationUpdate: updateModeImmutable,
				"ui:rules": []interface{}{
					schemaKeyRequired,
					map[string]interface{}{
						"validator": `{{ /^\d+$/.test($self.value) }}`,
						"message":   "DBM 集群 ID 只能包含数字",
					},
				},
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 DBM MySQL 集群 ID（数字）",
				},
			},
		},
		schemaKeyRequired: []string{fieldClusterID},
	}
}

// managed 删除/查询类操作不要求用户额外传参，运行时由插件基于注入的 component_id 查询 DBM。
func dbmMySQLManagedRuntimeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
	}
}

func dbmMySQLOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"cluster_id": map[string]interface{}{
				"type":        "string",
				"description": "DBM 集群 ID",
			},
			"domain": map[string]interface{}{
				"type":        "string",
				"description": "访问域名",
			},
			"port": map[string]interface{}{
				"type":        "integer",
				"description": "访问端口",
			},
			"version": map[string]interface{}{
				"type":        "string",
				"description": "MySQL 版本",
			},
			"bk_biz_id": map[string]interface{}{
				"type":        "integer",
				"description": "所属业务 ID",
			},
			"create_time": map[string]interface{}{
				"type":        "string",
				"description": "创建时间",
			},
			"ticket_id": map[string]interface{}{
				"type":        "string",
				"description": "关联工单 ID",
			},
			"ticket_url": map[string]interface{}{
				"type":        "string",
				"description": "DBM 单据详情链接",
			},
			"status": dbmMySQLStatusSchema(),
		},
	}
}

func dbmMySQLStatusSchema() map[string]interface{} {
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
