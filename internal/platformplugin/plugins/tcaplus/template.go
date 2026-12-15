package tcaplus

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

var tcaplusTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "tcaplus",
	DisplayName:   "Tcaplus 区表",
	Description:   "基于 bkrepo 表结构包和 Tcaplus OMS 创建并治理 Zone 与表。",
	Version:       "v0.3.3",
	Category:      plugin.CategoryDatabase,
	ComponentType: types.ComponentTypeTcaplus,
	Layer:         "component",
	Tags:          []string{"tcaplus", "database", "schema", "oms"},
}

func tcaplusTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		tcaplusTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管分区（新建 Zone）",
				Description: "由平台在声明的 Zone ID 范围内分配 ZoneID 并新建分区，在分区中创建 schema_source 指定的表",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:        tcaplusManagedCreateAction(),
					Update:        tcaplusUpdateAction(),
					Delete:        tcaplusDeleteAction(),
					Get:           tcaplusGetAction(),
					HealthCheck:   tcaplusHealthCheckAction(),
					CustomActions: tcaplusCustomActions(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "纳管分区（选择已存在 Zone）",
				Description: "纳管 Tcaplus OMS 上已存在的 Zone，并在各 Zone 中创建 schema_source 指定的表",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      tcaplusImportedCreateAction(),
					Update:      tcaplusUpdateAction(),
					Delete:      tcaplusDeleteAction(),
					Get:         tcaplusGetAction(),
					HealthCheck: tcaplusHealthCheckAction(),
				},
			},
		},
	)
}

// tcaplusCustomActions 声明 Zone 级清档与重建，只允许对运行中组件触发；超时覆盖重建后 180s 等待与清档轮询。
func tcaplusCustomActions() []*plugin.CustomActionDefinition {
	return []*plugin.CustomActionDefinition{
		{
			Name:             customActionTruncate,
			Description:      "清空组件全部 Zone 内已生效表的数据",
			ApplicableStatus: []string{componentStatusRunning},
			TimeoutSeconds:   1800,
		},
		{
			Name:             customActionRebuild,
			Description:      "按已生效表结构包对组件全部 Zone 删表重建，重建成功后等待并清档",
			ApplicableStatus: []string{componentStatusRunning},
			TimeoutSeconds:   1800,
		},
	}
}

func tcaplusManagedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "在 Zone ID 范围内分配并新建 Zone，解析 bkrepo 表结构包并创建表",
		TimeoutSeconds: 600,
		RetryCount:     3,
		InputSchema:    tcaplusManagedInputSchema(),
		OutputSchema:   tcaplusOutputSchema(),
	}
}

func tcaplusImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionCreate),
		Description:    "解析 bkrepo 表结构包，纳管 OMS 已存在的 Zone 并创建表",
		TimeoutSeconds: 600,
		RetryCount:     3,
		InputSchema:    tcaplusImportedInputSchema(),
		OutputSchema:   tcaplusOutputSchema(),
	}
}

func tcaplusUpdateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionUpdate),
		Description:    "按新表结构包执行 Tcaplus 表结构变更",
		TimeoutSeconds: 600,
		RetryCount:     3,
		InputSchema:    tcaplusUpdateInputSchema(),
		OutputSchema:   tcaplusOutputSchema(),
	}
}

func tcaplusDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionDelete),
		Description:    "按 managed/adopted 来源清理 Tcaplus 表与 Zone",
		TimeoutSeconds: 600,
		RetryCount:     3,
		InputSchema:    tcaplusRuntimeSchema(),
		OutputSchema:   tcaplusOutputSchema(),
	}
}

func tcaplusGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionGet),
		Description:    "查询 Tcaplus Zone、表与事务状态",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    tcaplusRuntimeSchema(),
		OutputSchema:   tcaplusOutputSchema(),
	}
}

func tcaplusHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         string(types.ActionHealthCheck),
		Description:    "检查 Tcaplus 组件状态和 drift",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    tcaplusRuntimeSchema(),
	}
}

// tcaplusCommonFields 返回托管/纳管两种实例类型共用的顶层字段。
// schema_source 和 keep_data 由调用方按 create_tables 开关条件注入，不在此处返回。
func tcaplusCommonFields() map[string]interface{} {
	return map[string]interface{}{
		// component_id 由 plugin proxy 自动注入到 rawConfig，不在 schema 中声明，
		// 否则表单提交空字符串会阻止 proxy 注入正确值。
		"bk_biz_id": map[string]interface{}{
			"type":        "integer",
			"title":       "业务 ID",
			"description": "同时作为 bkrepo 路径 /tcaplus/{bk_biz_id}/ 的业务目录，从当前空间业务 ID 自动填入",
			"minimum":     1,
			"ui:component": map[string]interface{}{
				"disabled": "{{!!$context.bkBizId}}",
			},
			"ui:reactions": []map[string]interface{}{
				{
					"lifetime": "init",
					"then": map[string]interface{}{
						"state": map[string]interface{}{
							"value": "{{$context.bkBizId || undefined}}",
						},
					},
				},
			},
		},
		"oms_credential_id": tcaplusOMSCredentialField(),
		"app_id": map[string]interface{}{
			"type":        "integer",
			"title":       "Tcaplus 项目 / App ID",
			"description": "在 Tcaplus 控制台获取，对应 OMS 上的 ProjectInfo；所选 OMS 凭证须已获该 App 授权",
			"minimum":     1,
		},
		// set_id 由 OMS 凭证与 app_id 联动加载，用户从下拉列表中选择集群
		"set_id": map[string]interface{}{
			"type":        "integer",
			"title":       "Tcaplus Set ID（集群）",
			"description": "Zone 归属的 Tcaplus Set；选项由上方「OMS 凭证」与「项目 / App ID」联动加载",
			"minimum":     1,
			"ui:component": map[string]interface{}{
				"name":        "select",
				"placeholder": "请先选择 OMS 凭证并填写项目 / App ID",
				"remoteConfig": map[string]interface{}{
					"url": "{{ '/api/v1/plugin-resources/select/tcaplus-sets?app_id=' + $rootData.app_id" +
						" + '&space_id=' + encodeURIComponent($context.spaceId || '')" +
						" + '&credential_id=' + encodeURIComponent($rootData.oms_credential_id || '') }}",
					"method": "GET",
				},
			},
			// 凭证或 app_id 变化时清空已选集群，二者均有值时才重新加载；逐位输入 app_id 的失败提示由前端合并。
			"ui:reactions": []map[string]interface{}{
				tcaplusSetReloadReaction("oms_credential_id"),
				tcaplusSetReloadReaction("app_id"),
			},
		},
		"create_tables": map[string]interface{}{
			"type":        "boolean",
			"title":       "是否创建表",
			"description": "开启后需填写 bkrepo 表结构来源，关闭则仅创建/纳管 Zone，不创建表",
			"default":     false,
		},
		// keep_data 和 schema_source 由调用方注入，与 create_tables 联动显示/隐藏
	}
}

// createTablesConditionalReactions 返回"仅当 create_tables=true 时可见"所需的 ui:reactions。
// 遵循 udns/listener 等组件的标准模式：
//   - lifetime:init：用 if/else 基于 $rootData.create_tables 设置初始可见性（默认 false → 隐藏）
//   - source:create_tables：用 if/else 基于 $dep[0].value（变化后的新值）动态切换
func createTablesConditionalReactions() []map[string]interface{} {
	return []map[string]interface{}{
		{
			"lifetime": "init",
			"if":       "{{ $rootData.create_tables === true }}",
			"then":     map[string]interface{}{"state": map[string]interface{}{"visible": true}},
			"else":     map[string]interface{}{"state": map[string]interface{}{"visible": false}},
		},
		{
			"source": "create_tables",
			"if":     "{{ $dep[0].value === true }}",
			"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
			"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false}},
		},
	}
}

// tcaplusTableFields 返回与建表相关的字段（keep_data、schema_source），
// 均通过 ui:reactions 与 create_tables 开关联动，默认隐藏。
func tcaplusTableFields() map[string]interface{} {
	schemaSource := tcaplusSchemaSourceSchema()
	schemaSource["ui:reactions"] = createTablesConditionalReactions()

	return map[string]interface{}{
		"keep_data": map[string]interface{}{
			"type":         "boolean",
			"title":        "更新时保留数据",
			"default":      true,
			"ui:reactions": createTablesConditionalReactions(),
		},
		"schema_source": schemaSource,
	}
}

// tcaplusManagedInputSchema 返回托管分区（本组件新建 Zone）的输入 Schema。
// ZoneID 不由用户填写，插件 Create 时在 zone_range 内分配，结果只写入组件输出。
func tcaplusManagedInputSchema() map[string]interface{} {
	fields := tcaplusCommonFields()
	fields["zone_range"] = map[string]interface{}{
		"type":  "object",
		"title": "Zone ID 分配范围",
		"description": "闭区间，取值 1~99999。首次创建时在范围内分配 App 内未被占用的最小 ZoneID，" +
			"创建后 ZoneID 固定不变，修改范围不影响已创建的 Zone",
		"required": []string{"min", "max"},
		"ui:order": []string{"min", "max"},
		"properties": map[string]interface{}{
			"min": map[string]interface{}{"type": "integer", "title": "最小 ZoneID", "minimum": 1, "maximum": 99999},
			"max": map[string]interface{}{"type": "integer", "title": "最大 ZoneID", "minimum": 1, "maximum": 99999},
		},
	}
	for k, v := range tcaplusTableFields() {
		fields[k] = v
	}
	schema := map[string]interface{}{
		"type":       "object",
		"properties": fields,
		"required":   []string{"bk_biz_id", "oms_credential_id", "app_id", "set_id", "zone_range"},
		"ui:order": []string{
			"bk_biz_id", "oms_credential_id", "app_id", "set_id", "zone_range", "create_tables", "keep_data", "schema_source",
		},
	}
	for k, v := range schemaSourceConditionalRequired() {
		schema[k] = v
	}
	return schema
}

// tcaplusImportedInputSchema 返回纳管分区（OMS 已存在 Zone）的输入 Schema。
// set_id 与 zone_ids 必填：Create 按 ZoneID 精确查询核验 Zone 存在且属于该 Set。
func tcaplusImportedInputSchema() map[string]interface{} {
	fields := tcaplusCommonFields()
	fields["zone_ids"] = map[string]interface{}{
		"type":  "array",
		"title": "Zone ID 列表（纳管）",
		"description": "指定要纳管的 OMS 已有 Zone ID 列表。Create 时校验各 Zone 存在且属于所选 Set，" +
			"不存在报 ADOPTED_ZONE_NOT_FOUND",
		"minItems":    1,
		"uniqueItems": true,
		"items": map[string]interface{}{
			"type":    "integer",
			"minimum": 1,
		},
	}
	for k, v := range tcaplusTableFields() {
		fields[k] = v
	}
	schema := map[string]interface{}{
		"type":       "object",
		"properties": fields,
		"required":   []string{"bk_biz_id", "oms_credential_id", "app_id", "set_id", "zone_ids"},
		"ui:order": []string{
			"bk_biz_id", "oms_credential_id", "app_id", "set_id", "zone_ids", "create_tables", "keep_data", "schema_source",
		},
	}
	for k, v := range schemaSourceConditionalRequired() {
		schema[k] = v
	}
	return schema
}

// tcaplusSchemaSourceSchema 返回 schema_source 字段的完整定义。
//
// 交互逻辑：
//   - type 固定为 "bkrepo"，对用户隐藏（无需选择）
//   - branch：create_tables 变为 true 时立即加载分支列表；bk_biz_id 变化时重新加载
//   - version：branch 变化时加载版本列表
//   - artifact：version 变化时加载制品文件列表
//   - 三个级联字段均随 create_tables 切换显示/隐藏
func tcaplusSchemaSourceSchema() map[string]interface{} {
	branchField := map[string]interface{}{
		"type":  "string",
		"title": "业务分支 / 环境",
		// pattern 移至 schemaSourceConditionalRequired 的 then 块，
		// 仅 create_tables=true 时校验，避免 create_tables=false 时空值报错
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择业务分支",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/branches?bk_biz_id=' + $rootData.bk_biz_id" +
					tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": append([]map[string]interface{}{
			// bk_biz_id 变化时：如果 create_tables=true 则清空并重新拉取分支列表
			{
				"source": "bk_biz_id",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.create_tables && $rootData.bk_biz_id && $loadDataSource() }}"},
				},
			},
			// create_tables 变化时：开启则显示并立即加载分支（bk_biz_id 已自动填入），关闭则隐藏并清空
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true, "value": ""},
					"actions": []string{"{{ $rootData.bk_biz_id && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// 初始化：根据当前 create_tables 值设置可见性；若 create_tables=true 则同时加载数据（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.bk_biz_id && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		}, tcaplusRepoChangeReactions()...),
	}

	versionField := map[string]interface{}{
		"type":  "string",
		"title": "版本号",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请先选择业务分支",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/versions?bk_biz_id=' + $rootData.bk_biz_id + " +
					"'&branch=' + $rootData.schema_source.branch" + tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			// branch 变化时：清空版本选择并拉取新版本列表（需 create_tables=true 且 branch 非空）
			{
				"source": "schema_source.branch",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.create_tables && $rootData.schema_source.branch && $loadDataSource() }}"},
				},
			},
			// create_tables 切换时控制可见性，关闭时清空已选版本
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// 初始化：create_tables=true 时显示并加载版本列表（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.schema_source.branch && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		},
	}

	artifactField := map[string]interface{}{
		"type":  "string",
		"title": "制品文件名",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请先选择版本",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/artifacts?bk_biz_id=' + $rootData.bk_biz_id + " +
					"'&branch=' + $rootData.schema_source.branch + " +
					"'&version=' + $rootData.schema_source.version" + tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			// version 变化时：清空制品选择并拉取新制品列表（需 create_tables=true 且 version 非空）
			{
				"source": "schema_source.version",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.create_tables && $rootData.schema_source.version && $loadDataSource() }}"},
				},
			},
			// create_tables 切换时控制可见性，关闭时清空已选制品
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// 初始化：create_tables=true 时显示并加载制品列表（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.schema_source.version && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
		},
	}

	return map[string]interface{}{
		"type":        "object",
		"title":       "表结构来源",
		"description": "完整路径由平台拼接：/tcaplus/{bk_biz_id}/{branch}/{version}/{artifact}",
		// required 移至外层 if/then，仅 create_tables=true 时才校验子字段必填
		"ui:order": []string{"type", "credential_id", "project", "repo", "branch", "version", "artifact"},
		"properties": map[string]interface{}{
			// type 下拉框：目前仅支持 bkrepo，默认选中第一项；与 create_tables 联动显示/隐藏
			"type": map[string]interface{}{
				"type":    "string",
				"title":   "来源类型",
				"default": "bkrepo",
				"enum":    []string{"bkrepo"},
				"ui:component": map[string]interface{}{
					"name": "select",
					"props": map[string]interface{}{
						"placeholder": "请选择来源类型",
					},
				},
				"ui:reactions": createTablesConditionalReactions(),
			},
			"credential_id": tcaplusCredentialField(),
			"project":       tcaplusRepoSegmentField("bkrepo 项目", "业务 bkrepo 项目名；与凭证、仓库同时填写，均不填时使用平台默认仓库"),
			"repo":          tcaplusRepoSegmentField("bkrepo 仓库", "业务 bkrepo 通用制品仓库名；与凭证、项目同时填写"),
			"branch":        branchField,
			"version":       versionField,
			"artifact":      artifactField,
		},
	}
}

// schemaSourceConditionalRequired 返回一个 JSON Schema if/then 块：
// 仅当顶层 create_tables=true 时，要求 schema_source 及其子字段全部必填。
// 直接嵌入 tcaplusManagedInputSchema/tcaplusImportedInputSchema 的 schema map 中。
func schemaSourceConditionalRequired() map[string]interface{} {
	return map[string]interface{}{
		"if": map[string]interface{}{
			"properties": map[string]interface{}{
				"create_tables": map[string]interface{}{"const": true},
			},
			"required": []string{"create_tables"},
		},
		"then": map[string]interface{}{
			"required": []string{"schema_source"},
			"properties": map[string]interface{}{
				"schema_source": map[string]interface{}{
					"required": []string{"type", "branch", "version", "artifact"},
					// branch pattern 仅在 create_tables=true 时生效，避免隐藏状态下空值触发校验
					"properties": map[string]interface{}{
						"branch": map[string]interface{}{
							"pattern": "^[a-zA-Z0-9._-]{1,64}$",
						},
					},
				},
			},
		},
	}
}

// tcaplusUpdateInputSchema 返回 Update 动作的输入 Schema。
//
// 设计原则：
//   - 区配置（app_id / set_id）展示但不可编辑；Zone 以组件输出为准，不在表单中展示。
//   - create_tables 继承创建时配置，隐藏且不可修改。
//   - create_tables=true 时，schema_source 和 keep_data 用户可修改——这是 Update 的核心操作。
//   - create_tables=false 时，schema_source 和 keep_data 隐藏，与创建时配置保持一致。
//   - bk_biz_id 由上下文自动填入，只读展示。
//
// tcaplusUpdateSchemaSourceSchema 返回 Update 专用的表结构来源 Schema。
//
// 与 Create 版本的区别：
//   - 保留 create_tables 联动的显隐 reactions（继承创建时配置）
//   - 保留级联加载 reactions（bk_biz_id → branch，branch → version，version → artifact）
//   - 每个字段的 lifetime:init reaction 在 create_tables=true 时同步触发 $loadDataSource()，
//     确保已保存的值能正确显示在下拉框中（回填场景）
func tcaplusUpdateSchemaSourceSchema() map[string]interface{} {
	branchField := map[string]interface{}{
		"type":  "string",
		"title": "业务分支 / 环境",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请选择业务分支",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/branches?bk_biz_id=' + $rootData.bk_biz_id" +
					tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": append([]map[string]interface{}{
			// 初始化：create_tables=true 时显示并加载分支列表（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.bk_biz_id && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			// create_tables 切换时控制显隐
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// bk_biz_id 变化时重新加载
			{
				"source": "bk_biz_id",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.bk_biz_id && $loadDataSource() }}"},
				},
			},
		}, tcaplusRepoChangeReactions()...),
	}

	versionField := map[string]interface{}{
		"type":  "string",
		"title": "版本号",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请先选择业务分支",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/versions?bk_biz_id=' + $rootData.bk_biz_id + " +
					"'&branch=' + $rootData.schema_source.branch" + tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			// 初始化：create_tables=true 且 branch 有值时加载版本列表（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.schema_source.branch && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			// create_tables 切换时控制显隐
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// branch 变化时清空并重新加载
			{
				"source": "schema_source.branch",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.schema_source.branch && $loadDataSource() }}"},
				},
			},
		},
	}

	artifactField := map[string]interface{}{
		"type":  "string",
		"title": "制品文件名",
		"ui:component": map[string]interface{}{
			"name":        "select",
			"placeholder": "请先选择版本",
			"remoteConfig": map[string]interface{}{
				"url": "{{ '/api/v1/plugin-resources/select/tcaplus-schema/artifacts?bk_biz_id=' + $rootData.bk_biz_id + " +
					"'&branch=' + $rootData.schema_source.branch + " +
					"'&version=' + $rootData.schema_source.version" + tcaplusSchemaRepoQuery + " }}",
				"method": "GET",
			},
		},
		"ui:reactions": []map[string]interface{}{
			// 初始化：create_tables=true 且 version 有值时加载制品列表（回填场景）
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $rootData.schema_source.version && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			// create_tables 切换时控制显隐
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then":   map[string]interface{}{"state": map[string]interface{}{"visible": true}},
				"else":   map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
			// version 变化时清空并重新加载
			{
				"source": "schema_source.version",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"value": ""},
					"actions": []string{"{{ $rootData.schema_source.version && $loadDataSource() }}"},
				},
			},
		},
	}

	return map[string]interface{}{
		"type":        "object",
		"title":       "表结构来源",
		"description": "完整路径由平台拼接：/tcaplus/{bk_biz_id}/{branch}/{version}/{artifact}",
		"ui:order":    []string{"type", "credential_id", "project", "repo", "branch", "version", "artifact"},
		"properties": map[string]interface{}{
			"type": map[string]interface{}{
				"type":    "string",
				"title":   "来源类型",
				"default": "bkrepo",
				"enum":    []string{"bkrepo"},
				"ui:component": map[string]interface{}{
					"name": "select",
					"props": map[string]interface{}{
						"placeholder": "请选择来源类型",
					},
				},
				"ui:reactions": createTablesConditionalReactions(),
			},
			"credential_id": tcaplusCredentialField(),
			"project":       tcaplusRepoSegmentField("bkrepo 项目", "业务 bkrepo 项目名；与凭证、仓库同时填写，均不填时使用平台默认仓库"),
			"repo":          tcaplusRepoSegmentField("bkrepo 仓库", "业务 bkrepo 通用制品仓库名；与凭证、项目同时填写"),
			"branch":        branchField,
			"version":       versionField,
			"artifact":      artifactField,
		},
	}
}

func tcaplusUpdateInputSchema() map[string]interface{} {
	schemaSource := tcaplusUpdateSchemaSourceSchema()
	// schema_source 外层容器跟随 create_tables 联动显隐
	schemaSource["ui:reactions"] = createTablesConditionalReactions()

	fields := map[string]interface{}{
		// component_id 由 proxy 自动注入，不在 schema 中声明，否则表单提交空串会阻止 proxy 注入
		"bk_biz_id": map[string]interface{}{
			"type":        "integer",
			"title":       "业务 ID",
			"description": "用于定位 bkrepo 表结构包路径，由上下文自动填入",
			"minimum":     1,
			"ui:component": map[string]interface{}{
				"disabled": true,
			},
			"ui:reactions": []map[string]interface{}{
				{
					"lifetime": "init",
					"then": map[string]interface{}{
						"state": map[string]interface{}{
							"value": "{{$context.bkBizId || undefined}}",
						},
					},
				},
			},
		},
		// OMS 凭证可更换（密钥轮换或改用新授权的密钥），新凭证须已获该 App 授权
		"oms_credential_id": tcaplusOMSCredentialField(),
		// 区配置：展示（只读），不允许变更
		"app_id": map[string]interface{}{
			"type":        "integer",
			"title":       "Tcaplus 项目 / App ID",
			"description": "创建时指定，更新时不可变更",
			"minimum":     1,
			"ui:component": map[string]interface{}{
				"disabled": true,
			},
		},
		"set_id": map[string]interface{}{
			"type":        "integer",
			"title":       "Tcaplus Set ID（集群）",
			"description": "创建时指定，更新时不可变更",
			"minimum":     1,
			"ui:component": map[string]interface{}{
				"disabled": true,
			},
		},
		// create_tables 继承创建时配置，隐藏，不允许修改。
		// 不设置 default，由平台从已保存配置回填；若原来是 false，更新时也应保持 false。
		"create_tables": map[string]interface{}{
			"type":     "boolean",
			"ui:props": map[string]interface{}{"visible": false},
		},
		// keep_data 与 create_tables 联动显隐：仅 create_tables=true 时展示
		"keep_data": map[string]interface{}{
			"type":         "boolean",
			"title":        "更新时保留数据",
			"description":  "关闭后，manifest 中已移除的表将被删除；开启则标记为 orphaned 保留数据",
			"default":      true,
			"ui:reactions": createTablesConditionalReactions(),
		},
		"schema_source": schemaSource,
		// output_values 由平台注入，用户不感知
		"output_values": map[string]interface{}{
			"type":     "object",
			"ui:props": map[string]interface{}{"visible": false},
		},
	}

	// instance_type 隐藏字段：平台注入，用于区分托管/纳管；Update 本身不校验它，
	// 但声明在 schema 中确保平台能从 Create 配置中把值携带过来。
	fields["instance_type"] = map[string]interface{}{
		"type":     "string",
		"ui:props": map[string]interface{}{"visible": false},
	}

	schema := map[string]interface{}{
		"type":       "object",
		"properties": fields,
		// set_id 不放入 required：Update 会从 prevOutput 自动回填，前端无需强制提交
		"required": []string{"bk_biz_id", "oms_credential_id"},
		// 展示顺序：先展示不可变的区配置，再展示可修改的表配置；隐藏字段也必须在列表中
		"ui:order": []string{
			"bk_biz_id",
			"oms_credential_id",
			"app_id",
			"set_id",
			"keep_data",
			"schema_source",
			"create_tables",
			"output_values",
			"instance_type",
		},
	}
	// create_tables=true 时才要求 schema_source 及子字段必填，与创建 schema 保持一致
	for k, v := range schemaSourceConditionalRequired() {
		schema[k] = v
	}
	return schema
}

func tcaplusRuntimeSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			// component_id 由 proxy 自动注入，不在 schema 中声明
			"output_values": map[string]interface{}{
				"type":        "object",
				"title":       "历史输出",
				"description": "由任务层注入的上一次执行状态，用于重试和状态恢复",
			},
		},
	}
}

func tcaplusOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"zone_id_list": map[string]interface{}{
				"type":        "array",
				"description": "本组件管理或纳管的 Zone ID 列表",
				"items":       map[string]interface{}{"type": "integer"},
			},
			"app_id": map[string]interface{}{
				"type":        "integer",
				"description": "Tcaplus App ID",
			},
			"set_id": map[string]interface{}{
				"type":        "integer",
				"description": "Tcaplus Set ID",
			},
			"zone_id": map[string]interface{}{
				"type":        "integer",
				"description": "本组件的 Zone ID，游戏服直接引用",
			},
			"ready": map[string]interface{}{
				"type":        "boolean",
				"description": "组件是否就绪",
			},
			"schema_resolved": map[string]interface{}{
				"type":        "object",
				"description": "已解析的 bkrepo 表结构包摘要",
			},
			"zones_state": map[string]interface{}{
				"type":        "array",
				"description": "Zone 状态列表",
			},
			"tables_state": map[string]interface{}{
				"type":        "array",
				"description": "表状态列表",
			},
			"pending_tasks": map[string]interface{}{
				"type":        "array",
				"description": "未终态事务或异步任务",
			},
			"last_apply": map[string]interface{}{
				"type":        "object",
				"description": "最近一次动作摘要",
			},
			"status": map[string]interface{}{
				"type":        "object",
				"description": "统一状态",
			},
		},
	}
}

// tcaplusSchemaRepoQuery 是三级下拉 URL 追加的业务仓库参数；凭证为空时后端使用平台默认仓库。
const tcaplusSchemaRepoQuery = " + '&space_id=' + encodeURIComponent($context.spaceId || '')" +
	" + '&credential_id=' + encodeURIComponent($rootData.schema_source.credential_id || '')" +
	" + '&project=' + encodeURIComponent($rootData.schema_source.project || '')" +
	" + '&repo=' + encodeURIComponent($rootData.schema_source.repo || '')"

// tcaplusCredentialField 返回业务仓库凭证下拉：只列当前空间有效的 generic 凭证（key 为用户名，value 为密码）。
func tcaplusCredentialField() map[string]interface{} {
	return map[string]interface{}{
		"type":  "string",
		"title": "bkrepo 凭证",
		"description": "空间级 generic 凭证，key 为 bkrepo 用户名、value 为密码；" +
			"与项目、仓库同时填写，均不填时使用平台默认仓库",
		"ui:component": map[string]interface{}{
			"name":         "select",
			"clearable":    true,
			"placeholder":  "不选则使用平台默认仓库",
			"remoteConfig": spaceGenericCredentialRemote(),
		},
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"if":       "{{ $rootData.create_tables === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $context.spaceId && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false}},
			},
			{
				"source": "create_tables",
				"if":     "{{ $dep[0].value === true }}",
				"then": map[string]interface{}{
					"state":   map[string]interface{}{"visible": true},
					"actions": []string{"{{ $context.spaceId && $loadDataSource() }}"},
				},
				"else": map[string]interface{}{"state": map[string]interface{}{"visible": false, "value": ""}},
			},
		},
	}
}

// tcaplusOMSCredentialField 返回 OMS 凭证下拉：只列当前空间有效的 generic 凭证（key 为 SecretId，value 为 SecretKey）。
func tcaplusOMSCredentialField() map[string]interface{} {
	return map[string]interface{}{
		"type":  "string",
		"title": "Tcaplus OMS 凭证",
		"description": "空间级 generic 凭证，key 为 Tcaplus 控制台的 SecretId、value 为 SecretKey；" +
			"OMS 密钥按 App 授权，须已获下方 App 的授权",
		"minLength": 1,
		"ui:component": map[string]interface{}{
			"name":         "select",
			"placeholder":  "请选择 OMS 凭证",
			"remoteConfig": spaceGenericCredentialRemote(),
		},
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"then": map[string]interface{}{
					"actions": []string{"{{ $context.spaceId && $loadDataSource() }}"},
				},
			},
		},
	}
}

// spaceGenericCredentialRemote 返回当前空间有效 generic 凭证列表的下拉数据源。
func spaceGenericCredentialRemote() map[string]interface{} {
	return map[string]interface{}{
		"url": "{{ '/api/v1/spaces/' + $context.spaceId + " +
			"'/credentials?type=generic&status=active&pageSize=100' }}",
		"method": "GET",
		"dataMapping": map[string]interface{}{
			"dataKey":  "credentials",
			"labelKey": "name",
			"valueKey": "id",
		},
	}
}

// tcaplusSetReloadReaction 在 source 变化时清空已选集群，OMS 凭证与 app_id 均有值时重新加载。
func tcaplusSetReloadReaction(source string) map[string]interface{} {
	return map[string]interface{}{
		"source": source,
		"then": map[string]interface{}{
			"state":   map[string]interface{}{"value": ""},
			"actions": []string{"{{ $rootData.oms_credential_id && $rootData.app_id && $loadDataSource() }}"},
		},
	}
}

// tcaplusRepoSegmentField 返回 bkrepo 项目 / 仓库输入框；允许为空（沿用平台默认仓库）。
func tcaplusRepoSegmentField(title, description string) map[string]interface{} {
	return map[string]interface{}{
		"type":         "string",
		"title":        title,
		"description":  description,
		"pattern":      "^([a-zA-Z0-9._-]{1,64})?$",
		"ui:reactions": createTablesConditionalReactions(),
	}
}

// tcaplusRepoChangeReactions 让业务分支在凭证、项目或仓库变化时清空并重新加载。
func tcaplusRepoChangeReactions() []map[string]interface{} {
	reactions := make([]map[string]interface{}, 0, 3)
	for _, source := range []string{"schema_source.credential_id", "schema_source.project", "schema_source.repo"} {
		reactions = append(reactions, map[string]interface{}{
			"source": source,
			"then": map[string]interface{}{
				"state":   map[string]interface{}{"value": ""},
				"actions": []string{"{{ $rootData.create_tables && $rootData.bk_biz_id && $loadDataSource() }}"},
			},
		})
	}
	return reactions
}
