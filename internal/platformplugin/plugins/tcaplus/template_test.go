package tcaplus

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestTcaplusTemplate_ShouldExposeManagerAndImportedInstanceTypes(t *testing.T) {
	// 测试场景：Tcaplus 模板应同时注册托管分区和纳管分区两种实例类型
	// 前置条件：创建插件模板
	// 输入数据：无
	// 预期结果：模板包含 managed 和 imported 两种实例类型，各自有完整生命周期
	tmpl := tcaplusTemplate()

	assert.Equal(t, "tcaplus", tmpl.Name)
	assert.Equal(t, string(types.ComponentTypeTcaplus), tmpl.ComponentType)
	assert.Equal(t, string(types.ProviderSystem), tmpl.Provider)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v0.3.3", tmpl.Version)

	managed := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.NotNil(t, managed)
	require.NotNil(t, managed.Lifecycle.Create)
	require.NotNil(t, managed.Lifecycle.Get)
	require.NotNil(t, managed.Lifecycle.Delete)
	require.NotNil(t, managed.Lifecycle.HealthCheck)

	imported := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.NotNil(t, imported)
	require.NotNil(t, imported.Lifecycle.Create)
	require.NotNil(t, imported.Lifecycle.Get)
	require.NotNil(t, imported.Lifecycle.Delete)
	require.NotNil(t, imported.Lifecycle.HealthCheck)
}

func TestTcaplusTemplate_ManagedDeclaresTruncateAndRebuild(t *testing.T) {
	tmpl := tcaplusTemplate()

	managed := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.NotNil(t, managed)
	actions := map[string]*plugin.CustomActionDefinition{}
	for _, a := range managed.Lifecycle.CustomActions {
		actions[a.Name] = a
	}
	for _, name := range []string{"truncate", "rebuild"} {
		action, ok := actions[name]
		require.True(t, ok, "managed 生命周期应声明 %s", name)
		assert.Equal(t, []string{"running"}, action.ApplicableStatus, name)
		assert.Equal(t, int32(1800), action.TimeoutSeconds, name)
	}
	assert.Len(t, actions, 2)

	assert.Empty(t, tmpl.InstanceTypes[types.InstanceTypeImported].Lifecycle.CustomActions, "纳管实例一期不提供清档与重建")
}

func TestTcaplusManagedInputSchema_ShouldUseBkRepoSchemaSource(t *testing.T) {
	// 测试场景：托管分区的输入 schema 按 zone_range 声明分配范围、create_tables 开关及 bkrepo 路径字段
	// 前置条件：创建托管分区 create action schema
	// 输入数据：无
	// 预期结果：
	//   - schema_source 固定 type=bkrepo，zone_range 必填，不再有 zone_ids
	//   - create_tables 开关存在且默认 false
	//   - schema_source 不在顶层 required 中（由 create_tables 联动控制）
	schema := tcaplusManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})

	assert.Contains(t, properties, "bk_biz_id")
	assert.Contains(t, properties, "set_id")
	assert.Contains(t, properties, "app_id")
	assert.NotContains(t, properties, "zone_ids")
	assert.Contains(t, properties, "zone_range")
	assert.Contains(t, properties, "keep_data")
	assert.Contains(t, properties, "create_tables")
	assert.NotContains(t, properties, "managed_zones")
	assert.NotContains(t, properties, "adopted_zones")

	createTablesField := properties["create_tables"].(map[string]interface{})
	assert.Equal(t, false, createTablesField["default"])

	schemaSource := properties["schema_source"].(map[string]interface{})
	sourceProperties := schemaSource["properties"].(map[string]interface{})
	typeField := sourceProperties["type"].(map[string]interface{})
	assert.Equal(t, "bkrepo", typeField["default"])
	assert.Contains(t, typeField["enum"], "bkrepo")
	assert.Contains(t, sourceProperties, "branch")
	assert.Contains(t, sourceProperties, "version")
	assert.Contains(t, sourceProperties, "artifact")

	// schema_source 不再是顶层 required 字段（由 create_tables 开关联动控制）
	required := schema["required"].([]string)
	assert.Contains(t, required, "bk_biz_id")
	assert.Contains(t, required, "set_id")
	assert.Contains(t, required, "app_id")
	assert.Contains(t, required, "zone_range")
	assert.NotContains(t, required, "schema_source")

	zoneRange := properties["zone_range"].(map[string]interface{})
	assert.Equal(t, []string{"min", "max"}, zoneRange["required"])
	for _, key := range []string{"min", "max"} {
		bound := zoneRange["properties"].(map[string]interface{})[key].(map[string]interface{})
		assert.Equal(t, "integer", bound["type"])
		assert.Equal(t, 1, bound["minimum"])
		assert.Equal(t, 99999, bound["maximum"])
	}

	appIDSchema := properties["app_id"].(map[string]interface{})
	assert.Equal(t, "integer", appIDSchema["type"])
	assert.GreaterOrEqual(t, appIDSchema["minimum"].(int), 1)

	uiOrder := schema["ui:order"].([]string)
	assert.Contains(t, uiOrder, "app_id")
	assert.Contains(t, uiOrder, "zone_range")
	assert.NotContains(t, uiOrder, "zone_ids")
	assert.Contains(t, uiOrder, "create_tables")
}

func TestTcaplusImportedInputSchema_ShouldUseBkRepoSchemaSource(t *testing.T) {
	// 测试场景：纳管分区的输入 schema
	// 前置条件：创建纳管分区 create action schema
	// 输入数据：无
	// 预期结果：
	//   - 纳管模式 set_id 必填（Create 需核验 Zone 归属该 Set）
	//   - zone_ids 必填（用户必须明确指定要纳管的 Zone）
	//   - schema_source 不在顶层 required 中
	schema := tcaplusImportedInputSchema()
	properties := schema["properties"].(map[string]interface{})

	assert.Contains(t, properties, "bk_biz_id")
	assert.Contains(t, properties, "zone_ids")
	assert.Contains(t, properties, "create_tables")
	assert.Contains(t, properties, "set_id")
	assert.NotContains(t, properties, "managed_zones")
	assert.NotContains(t, properties, "adopted_zones")

	required := schema["required"].([]string)
	assert.Contains(t, required, "zone_ids", "zone_ids 在纳管模式下为必填")
	assert.Contains(t, required, "set_id", "纳管模式 set_id 必填")
	assert.NotContains(t, required, "schema_source")
}

func TestTcaplusBkBizId_ShouldAutoFillFromContext(t *testing.T) {
	// 测试场景：bk_biz_id 字段应通过 ui:reactions 从 $context.bkBizId 自动填入，且在有值时禁用编辑
	// 预期结果：字段包含 init lifetime 的 ui:reactions 和基于 $context.bkBizId 的 disabled 表达式
	schema := tcaplusManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})
	bizIDField := properties["bk_biz_id"].(map[string]interface{})

	uiComp := bizIDField["ui:component"].(map[string]interface{})
	disabled := uiComp["disabled"].(string)
	assert.Contains(t, disabled, "$context.bkBizId")

	reactions := bizIDField["ui:reactions"].([]map[string]interface{})
	require.NotEmpty(t, reactions)
	initReaction := reactions[0]
	assert.Equal(t, "init", initReaction["lifetime"])
	state := initReaction["then"].(map[string]interface{})["state"].(map[string]interface{})
	assert.Contains(t, state["value"].(string), "$context.bkBizId")
}

func TestTcaplusInputSchema_ShouldConfigureBkRepoCascadeSelect(t *testing.T) {
	// 测试场景：Tcaplus 表结构来源通过 JSON Schema 配置三层级联。
	// 前置条件：创建托管分区 create action schema。
	// 输入数据：无。
	// 预期结果：
	//   - branch/version/artifact 均指向 plugin resource select 接口
	//   - 均无 lifetime:init，避免上游为空时发起无效请求（参考 CLB VPC/子网模式）
	//   - action 包含守卫条件（$rootData.XXX && $loadDataSource()）防止空值时触发请求
	schema := tcaplusManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})
	schemaSource := properties["schema_source"].(map[string]interface{})
	sourceProperties := schemaSource["properties"].(map[string]interface{})

	branchField := sourceProperties["branch"].(map[string]interface{})
	branchComponent := branchField["ui:component"].(map[string]interface{})
	branchRemote := branchComponent["remoteConfig"].(map[string]interface{})
	assert.Contains(t, branchRemote["url"], "/api/v1/plugin-resources/select/tcaplus-schema/branches")
	assert.Contains(t, branchRemote["url"], "$rootData.bk_biz_id")
	branchReactions := branchField["ui:reactions"].([]map[string]interface{})
	require.NotEmpty(t, branchReactions)
	// 第一个 reaction 必须是 source:bk_biz_id 级联触发（不是 init），action 含守卫条件
	branchSourceReaction := branchReactions[0]
	assert.NotEqual(t, "init", branchSourceReaction["lifetime"], "branch cascade reaction must not be lifetime:init")
	assert.Equal(t, "bk_biz_id", branchSourceReaction["source"])
	branchActions := branchSourceReaction["then"].(map[string]interface{})["actions"].([]string)
	assert.Contains(t, branchActions[0], "$rootData.bk_biz_id")
	assert.Contains(t, branchActions[0], "$loadDataSource()")
	// 后续 reactions 是可见性守卫，允许含 lifetime:init
	assert.True(t, len(branchReactions) > 1, "branch should have visibility reactions in addition to cascade reaction")

	versionField := sourceProperties["version"].(map[string]interface{})
	versionComponent := versionField["ui:component"].(map[string]interface{})
	versionRemote := versionComponent["remoteConfig"].(map[string]interface{})
	assert.Contains(t, versionRemote["url"], "/api/v1/plugin-resources/select/tcaplus-schema/versions")
	assert.Contains(t, versionRemote["url"], "$rootData.schema_source.branch")
	versionReactions := versionField["ui:reactions"].([]map[string]interface{})
	require.NotEmpty(t, versionReactions)
	versionCascadeReaction := versionReactions[0]
	assert.NotEqual(t, "init", versionCascadeReaction["lifetime"], "version cascade reaction must not be lifetime:init")
	versionActions := versionCascadeReaction["then"].(map[string]interface{})["actions"].([]string)
	assert.Contains(t, versionActions[0], "$rootData.schema_source.branch")
	assert.Contains(t, versionActions[0], "$loadDataSource()")

	artifactField := sourceProperties["artifact"].(map[string]interface{})
	artifactComponent := artifactField["ui:component"].(map[string]interface{})
	artifactRemote := artifactComponent["remoteConfig"].(map[string]interface{})
	assert.Contains(t, artifactRemote["url"], "/api/v1/plugin-resources/select/tcaplus-schema/artifacts")
	assert.Contains(t, artifactRemote["url"], "$rootData.schema_source.version")
	artifactReactions := artifactField["ui:reactions"].([]map[string]interface{})
	require.NotEmpty(t, artifactReactions)
	artifactCascadeReaction := artifactReactions[0]
	assert.NotEqual(t, "init", artifactCascadeReaction["lifetime"], "artifact cascade reaction must not be lifetime:init")
	artifactActions := artifactCascadeReaction["then"].(map[string]interface{})["actions"].([]string)
	assert.Contains(t, artifactActions[0], "$rootData.schema_source.version")
	assert.Contains(t, artifactActions[0], "$loadDataSource()")
}

func TestTcaplusSchemaSource_ShouldDeclareBusinessRepoAndCredential(t *testing.T) {
	// 测试场景：表结构来源可选业务仓库与空间级 generic 凭证。
	// 预期结果：
	//   - schema_source 含 credential_id / project / repo，且不在 required 中（三者可同时为空，沿用平台仓库）
	//   - credential_id 下拉调用当前空间凭证列表接口，只列 generic 且有效的凭证
	//   - 三级下拉请求携带 space_id / credential_id / project / repo
	for name, schema := range map[string]map[string]interface{}{
		"managed": tcaplusManagedInputSchema(),
		"update":  tcaplusUpdateInputSchema(),
	} {
		t.Run(name, func(t *testing.T) {
			schemaSource := schema["properties"].(map[string]interface{})["schema_source"].(map[string]interface{})
			sourceProperties := schemaSource["properties"].(map[string]interface{})
			for _, key := range []string{"credential_id", "project", "repo"} {
				assert.Contains(t, sourceProperties, key)
			}
			assert.Equal(t,
				[]string{"type", "credential_id", "project", "repo", "branch", "version", "artifact"},
				schemaSource["ui:order"])

			credential := sourceProperties["credential_id"].(map[string]interface{})
			remote := credential["ui:component"].(map[string]interface{})["remoteConfig"].(map[string]interface{})
			assert.Contains(t, remote["url"], "'/api/v1/spaces/' + $context.spaceId + '/credentials")
			assert.Contains(t, remote["url"], "type=generic")
			assert.Contains(t, remote["url"], "status=active")
			assert.Equal(t, map[string]interface{}{"dataKey": "credentials", "labelKey": "name", "valueKey": "id"},
				remote["dataMapping"])

			for _, key := range []string{"branch", "version", "artifact"} {
				field := sourceProperties[key].(map[string]interface{})
				url := field["ui:component"].(map[string]interface{})["remoteConfig"].(map[string]interface{})["url"]
				for _, param := range []string{"space_id=", "credential_id=", "project=", "repo="} {
					assert.Contains(t, url, param, "%s url should carry %s", key, param)
				}
			}
		})
	}
}

func TestTcaplusInputSchema_ShouldRequireOMSCredentialAndDriveSetSelect(t *testing.T) {
	// 测试场景：OMS 密钥按 App 授权，组件须选择空间级 generic 凭证访问业务 App。
	// 预期结果：
	//   - 创建表单 oms_credential_id 必填且排在 app_id 之前；更新表单可修改（密钥轮换）
	//   - 凭证下拉只列当前空间有效的 generic 凭证
	//   - 创建表单 Set 下拉携带 space_id / credential_id，凭证或 App 变化时清空并重新加载
	for name, schema := range map[string]map[string]interface{}{
		"managed":  tcaplusManagedInputSchema(),
		"imported": tcaplusImportedInputSchema(),
		"update":   tcaplusUpdateInputSchema(),
	} {
		t.Run(name, func(t *testing.T) {
			properties := schema["properties"].(map[string]interface{})
			field := properties["oms_credential_id"].(map[string]interface{})
			remote := field["ui:component"].(map[string]interface{})["remoteConfig"].(map[string]interface{})
			assert.Contains(t, remote["url"], "'/api/v1/spaces/' + $context.spaceId + '/credentials")
			assert.Contains(t, remote["url"], "type=generic")
			assert.Contains(t, remote["url"], "status=active")
			assert.Contains(t, schema["required"], "oms_credential_id")

			order := schema["ui:order"].([]string)
			assert.Less(t, indexOf(order, "oms_credential_id"), indexOf(order, "app_id"))
		})
	}

	for name, schema := range map[string]map[string]interface{}{
		"managed":  tcaplusManagedInputSchema(),
		"imported": tcaplusImportedInputSchema(),
	} {
		t.Run(name+"/set_select", func(t *testing.T) {
			setField := schema["properties"].(map[string]interface{})["set_id"].(map[string]interface{})
			url := setField["ui:component"].(map[string]interface{})["remoteConfig"].(map[string]interface{})["url"]
			assert.Contains(t, url, "space_id=")
			assert.Contains(t, url, "$rootData.oms_credential_id")

			sources := map[string]string{}
			for _, reaction := range setField["ui:reactions"].([]map[string]interface{}) {
				source, _ := reaction["source"].(string)
				actions := reaction["then"].(map[string]interface{})["actions"].([]string)
				sources[source] = actions[0]
			}
			for _, source := range []string{"oms_credential_id", "app_id"} {
				require.Contains(t, sources, source)
				assert.Contains(t, sources[source], "$rootData.oms_credential_id && $rootData.app_id")
			}
		})
	}
}

func indexOf(items []string, target string) int {
	for i, item := range items {
		if item == target {
			return i
		}
	}
	return -1
}

func TestTcaplusUpdateInputSchema_ShouldNotExposeZoneIDs(t *testing.T) {
	// 测试场景：更新时 Zone 以输出为准，表单不再展示或提交 zone_ids。
	schema := tcaplusUpdateInputSchema()
	properties := schema["properties"].(map[string]interface{})

	assert.NotContains(t, properties, "zone_ids")
	assert.NotContains(t, schema["ui:order"], "zone_ids")
}

func TestTcaplusOutputSchema_ShouldDeclareConnectionOutputs(t *testing.T) {
	// 测试场景：游戏服引用 Tcaplus 组件的 app_id / set_id / zone_id。
	properties := tcaplusOutputSchema()["properties"].(map[string]interface{})

	for _, key := range []string{"app_id", "set_id", "zone_id"} {
		field := properties[key].(map[string]interface{})
		assert.Equal(t, "integer", field["type"], key)
	}
	assert.Contains(t, properties, "zone_id_list")
	assert.Contains(t, properties, "schema_resolved")
}
