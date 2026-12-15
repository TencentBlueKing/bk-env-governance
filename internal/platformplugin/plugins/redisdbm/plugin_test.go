package redisdbm

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestNew_ReturnsDBMRedisPlugin(t *testing.T) {
	client := &stubDBMClient{}

	p := New(client, newTestLogger())

	require.NotNil(t, p)
	assert.Equal(t, types.ProviderDBM, p.Provider())
	assert.Equal(t, types.ComponentTypeRedis, p.ComponentType())
	require.NotNil(t, p.Template())
	assert.Equal(t, "redis", p.Template().Name)
	assert.Equal(t, string(types.ProviderDBM), p.Template().Provider)
	assert.Equal(t, "component", p.Template().Layer)
	assert.Equal(t, "v1.2.3", p.Template().Version)
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeManaged))
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeImported))
}

func TestCreate_Managed_Cluster_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-cluster"
	ticketID := "ticket-redis-cluster"
	clusterID := "redis-cluster"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	findCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			assert.Equal(t, componentID, params.IdempotencyKey)
			assert.Equal(t, dbm.TicketType("REDIS_CLUSTER_APPLY"), params.TicketType)
			assert.Equal(t, dbm.ClusterTypeTwemproxyRedisInstance, params.ClusterType)
			assert.Equal(t, "bkenv", params.DBAppAbbr)
			assert.Equal(t, 2001, params.BkBizID)
			assert.Equal(t, "bkenv-test-01", params.ClusterName)
			assert.Equal(t, "bkenv-test-01", params.ClusterAlias, "default: cluster_alias = cluster_name")
			assert.Equal(t, 50000, params.ProxyPort, "default: proxy_port = 50000")
			assert.Equal(t, dbm.IPSource("resource_pool"), params.IPSource, "default: ip_source = resource_pool")
			assert.Equal(t, "CROS_SUBZONE", params.DisasterToleranceLevel, "user-supplied disaster tolerance takes priority")
			assert.Equal(t, "自动化测试备注", params.Remark, "user-supplied remark is passed through")
			assert.Equal(t, 4, params.ClusterShardNum, "cluster mode: cluster_shard_num defaults to 4 when omitted")
			assert.Empty(t, params.Infos, "cluster mode should not have infos")
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, actualTicketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, ticketID, actualTicketID)
			return &dbm.TicketStatus{
				TicketID: actualTicketID,
				Status:   dbm.TicketStatusSucceeded,
			}, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			assert.Equal(t, 2001, bkBizID)
			assert.Equal(t, "bkenv-test-01", name)
			findCalls++
			if findCalls == 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return info, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 1, createCalls)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.Empty(t, output.TicketURL, "no ticket_host configured")
	assert.False(t, output.Status.Ready, "Create returns immediately without polling")
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_MasterSlave_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-master-slave"
	ticketID := "ticket-redis-master-slave"
	clusterID := "redis-master-slave"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	findCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			assert.Equal(t, componentID, params.IdempotencyKey)
			assert.Equal(t, dbm.TicketType("REDIS_INS_APPLY"), params.TicketType)
			assert.Equal(t, dbm.ClusterTypeRedisInstance, params.ClusterType)
			assert.Equal(t, "bkenv", params.DBAppAbbr)
			assert.Equal(t, 30000, params.Port, "master_slave mode should pass port=30000")
			assert.Equal(t, "CROS_SUBZONE", params.DisasterToleranceLevel, "user-supplied disaster tolerance takes priority for master_slave too")
			assert.Equal(t, "自动化测试备注", params.Remark, "user-supplied remark is passed through for master_slave")
			assert.Zero(t, params.ClusterShardNum, "master_slave mode should not send cluster_shard_num")
			require.Len(t, params.Infos, 1)
			assert.Equal(t, "bkenv-ms-01", params.Infos[0].ClusterName)
			assert.Equal(t, 2, params.Infos[0].Databases, "databases 未传时默认 2，与预设无关")
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, actualTicketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, ticketID, actualTicketID)
			return &dbm.TicketStatus{TicketID: actualTicketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			assert.Equal(t, 2001, bkBizID)
			assert.Equal(t, "bkenv-ms-01", name)
			findCalls++
			if findCalls == 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return info, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, managedMasterSlaveConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 1, createCalls)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready, "Create returns immediately without polling")
}

func TestCreate_Managed_MasterSlave_PerformanceSpec_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-master-slave-performance"
	ticketID := "ticket-redis-master-slave-performance"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Equal(t, 30000, params.Port)
			require.Len(t, params.Infos, 1)
			assert.Equal(t, 2, params.Infos[0].Databases, "未传 databases 时默认 2（不再从 performance 预设读取）")
			require.NotNil(t, params.ResourceSpec)
			backend := params.ResourceSpec["backend_group"].(map[string]any)
			assert.Equal(t, 41001, backend["spec_id"])
			assert.Equal(t, 1, backend["count"])
			assert.Equal(t, "CROS_SUBZONE", backend["affinity"],
				"backend_group 必须携带 affinity，等于 disaster_tolerance_level")
			backendLoc := backend["location_spec"].(map[string]any)
			assert.NotEmpty(t, backendLoc["city"])
			assert.Equal(t, []any{}, backendLoc["sub_zone_ids"],
				"location_spec 必须保留 sub_zone_ids 字段（默认空数组，DBM 侧随机分配）")
			assert.NotContains(t, params.ResourceSpec, "proxy",
				"master_slave 模式不应产生 proxy 组，避免误传 DBM")
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	cfg := managedMasterSlaveConfig(componentID)
	cfg["spec"] = "performance"

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready)
}

func TestCreate_Managed_Idempotent(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-idempotent"
	ticketID := "ticket-redis-idempotent"
	clusterID := "redis-idempotent"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	lookupCalls := 0
	findCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			lookupCalls++
			if lookupCalls == 1 {
				return "", dbm.ErrTicketNotFound
			}
			return ticketID, nil
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, actualTicketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, ticketID, actualTicketID)
			return &dbm.TicketStatus{TicketID: actualTicketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			findCalls++
			if findCalls == 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return info, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	firstResult, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err)

	secondResult, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err)

	firstOutput := requireDBMRedisOutput(t, firstResult)
	secondOutput := requireDBMRedisOutput(t, secondResult)

	assert.Equal(t, 1, createCalls, "CreateRedis should only be called once")
	assert.Equal(t, firstOutput.TicketID, secondOutput.TicketID)
	assert.False(t, secondOutput.Status.Ready, "Create returns immediately without polling")
}

func TestCreate_Managed_ProcessRestart_Recovery(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-restart-recovery"
	clusterID := "redis-restart-recovery"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return info, nil
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			return "", errors.New("should not be called")
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 0, createCalls, "CreateRedis should NOT be called when cluster already exists")

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.True(t, output.Status.Ready)
	assert.Empty(t, output.TicketID, "no ticket when recovered from existing cluster")
}

func TestCreate_Imported_Success(t *testing.T) {
	ctx := context.Background()
	clusterID := "redis-imported-success"
	info := newTestClusterInfo(clusterID, "available")
	client := &stubDBMClient{
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return info, nil
		},
	}

	p := New(client, newTestLogger())

	result, err := p.Create(ctx, importedRuntimeConfig(clusterID))
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.Equal(t, info.Domain, output.Domain)
	assert.Equal(t, info.Port, output.Port)
	assert.Empty(t, output.TicketID)
	assert.Empty(t, output.TicketURL)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, info.Status, output.Status.Phase)
}

func TestCreate_Imported_ClusterNotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger())

	result, err := p.Create(ctx, importedRuntimeConfig("redis-not-found"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

// 导入场景：配置携带的 bk_biz_id 与集群实际归属业务不一致时，必须拒绝导入
func TestCreate_Imported_BizMismatch(t *testing.T) {
	ctx := context.Background()
	clusterID := "redis-imported-biz-mismatch"
	info := newTestClusterInfo(clusterID, "available") // BkBizID = 2001
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return info, nil
		},
	}
	p := New(client, newTestLogger())

	cfg := importedRuntimeConfig(clusterID)
	cfg["bk_biz_id"] = 9999
	result, err := p.Create(ctx, cfg)

	assert.Nil(t, result)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "2001")
	assert.Contains(t, pluginErr.Message, "9999")
}

// 导入场景：bk_biz_id 与集群归属业务一致时正常导入
func TestCreate_Imported_BizMatch(t *testing.T) {
	ctx := context.Background()
	clusterID := "redis-imported-biz-match"
	info := newTestClusterInfo(clusterID, "available") // BkBizID = 2001
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return info, nil
		},
	}
	p := New(client, newTestLogger())

	cfg := importedRuntimeConfig(clusterID)
	cfg["bk_biz_id"] = 2001
	result, err := p.Create(ctx, cfg)

	require.NoError(t, err)
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.True(t, output.Status.Ready)
}

func TestManagedInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())
	properties := schema["properties"].(map[string]interface{})
	bkBizID := properties["bk_biz_id"].(map[string]interface{})
	uiComponent := bkBizID["ui:component"].(map[string]interface{})
	uiProps := bkBizID["ui:props"].(map[string]interface{})
	reactions, ok := bkBizID["ui:reactions"].([]interface{})
	require.True(t, ok)
	require.NotEmpty(t, reactions)

	assert.Equal(t, false, uiProps["visible"])
	assert.Equal(t, true, uiComponent["disabled"])
	assert.Equal(
		t,
		"{{ $context.bkBizId }}",
		reactions[0].(map[string]interface{})["then"].(map[string]interface{})["state"].(map[string]interface{})["value"],
	)
}

// 导入表单必须包含隐藏 bk_biz_id 字段，运行时由 $context.bkBizId 自动注入，供业务归属校验使用
func TestImportedClusterIDSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := dbmRedisClusterIDSchema()
	properties := schema["properties"].(map[string]interface{})
	bkBizID, ok := properties["bk_biz_id"].(map[string]interface{})
	require.True(t, ok, "imported cluster id schema should include hidden bk_biz_id field")
	uiComponent := bkBizID["ui:component"].(map[string]interface{})
	uiProps := bkBizID["ui:props"].(map[string]interface{})
	reactions, ok := bkBizID["ui:reactions"].([]interface{})
	require.True(t, ok)
	require.NotEmpty(t, reactions)

	assert.Equal(t, false, uiProps["visible"])
	assert.Equal(t, true, uiComponent["disabled"])
	assert.Equal(
		t,
		"{{ $context.bkBizId }}",
		reactions[0].(map[string]interface{})["then"].(map[string]interface{})["state"].(map[string]interface{})["value"],
	)

	// bk_biz_id 对用户隐藏，不参与必填校验（兼容存量实例）
	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.NotContains(t, required, "bk_biz_id")
}

func TestManagedInputSchema_SpecUsesDeploymentModeSpecificDatasource(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())
	properties := schema["properties"].(map[string]interface{})
	deploymentMode := properties["deployment_mode"].(map[string]interface{})
	deploymentModeUI := deploymentMode["ui:component"].(map[string]interface{})
	spec := properties["spec"].(map[string]interface{})
	uiComponent := spec["ui:component"].(map[string]interface{})
	reactions := spec["ui:reactions"].([]map[string]interface{})

	assert.Equal(t, "select", deploymentModeUI["name"])
	modeDatasource := deploymentModeUI["datasource"].([]map[string]interface{})
	require.Len(t, modeDatasource, 2)
	assert.Equal(t, "主从", modeDatasource[0]["label"])
	assert.Equal(t, "master_slave", modeDatasource[0]["value"])
	assert.Equal(t, "集群", modeDatasource[1]["label"])
	assert.Equal(t, "cluster", modeDatasource[1]["value"])

	datasource := uiComponent["datasource"].([]map[string]interface{})
	require.Empty(t, datasource)
	assert.Equal(t, true, uiComponent["disabled"])

	require.Len(t, reactions, 2)
	assert.Equal(t, "deployment_mode", reactions[0]["source"])
	assert.Equal(t, "{{ !!$dep[0].value }}", reactions[0]["if"])
	then := reactions[0]["then"].(map[string]interface{})
	state := then["state"].(map[string]interface{})
	assert.Equal(t, "", state["value"])
	assert.Equal(t, false, state["disabled"])
	thenActions := then["actions"].([]string)
	require.Len(t, thenActions, 1)
	assert.Contains(t, thenActions[0], "$self.setSchema")
	assert.Contains(t, thenActions[0], "datasource")

	elseState := reactions[0]["else"].(map[string]interface{})["state"].(map[string]interface{})
	assert.Equal(t, "", elseState["value"])
	assert.Equal(t, true, elseState["disabled"])
	elseActions := reactions[0]["else"].(map[string]interface{})["actions"].([]string)
	require.Len(t, elseActions, 1)
	assert.Contains(t, elseActions[0], "datasource: []")

	assert.Equal(t, "init", reactions[1]["lifetime"])
	initState := reactions[1]["then"].(map[string]interface{})["state"].(map[string]interface{})
	assert.Equal(t, "{{ !$rootData.deployment_mode }}", initState["disabled"])
	initActions := reactions[1]["then"].(map[string]interface{})["actions"].([]string)
	require.Len(t, initActions, 1)
	assert.Contains(t, initActions[0], "$rootData.deployment_mode")

	specDetail := properties["spec_detail"].(map[string]interface{})
	detailReactions := specDetail["ui:reactions"].([]map[string]interface{})
	require.Len(t, detailReactions, 2)
	assert.Equal(t, []string{"deployment_mode", "spec"}, detailReactions[0]["source"])
	detailValue := detailReactions[0]["then"].(map[string]interface{})["state"].(map[string]interface{})["value"].(string)
	assert.Contains(t, detailValue, "4C16G200GB", "spec_detail 应展示 description 文本")
	assert.NotContains(t, detailValue, "backend_group(spec_id=", "spec_detail 不再拼接资源 spec_id 细节")
	assert.NotContains(t, detailValue, "主从模式", "spec_detail 不再拼接模式名前缀")
	assert.Contains(t, detailReactions[1]["then"].(map[string]interface{})["state"].(map[string]interface{})["value"], "$rootData.spec")
}

func TestManagedInputSchema_SpecDatasourceUsesNameOnly(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())
	properties := schema["properties"].(map[string]interface{})
	specReactions := properties["spec"].(map[string]interface{})["ui:reactions"].([]map[string]interface{})

	thenActions := specReactions[0]["then"].(map[string]interface{})["actions"].([]string)
	require.Len(t, thenActions, 1)
	assert.Contains(t, thenActions[0], "示例高性能主从模版", "datasource label 应使用 ModeSpec.Name")
	assert.Contains(t, thenActions[0], "示例高性能集群模版", "datasource label 应使用 ModeSpec.Name")
	assert.NotContains(t, thenActions[0], "（4C16G200GB", "datasource label 不再拼接 description")
	assert.NotContains(t, thenActions[0], "（4C32G300GB", "datasource label 不再拼接 description")
}

func TestManagedInputSchema_UsesFillingFriendlyOrder(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())

	assert.Equal(t, []string{
		"bk_biz_id",
		"deployment_mode",
		"spec",
		"spec_detail",
		"db_version",
		"db_app_abbr",
		"cluster_name",
		"databases",
		"cluster_shard_num",
		"bk_cloud_id",
		"city_code",
		"disaster_tolerance_level",
		"proxy_pwd",
		"remark",
	}, schema["ui:order"])
}

func TestManagedInputSchema_HasRemarkFieldAsOptionalString(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())

	properties, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	remark, ok := properties["remark"].(map[string]interface{})
	require.True(t, ok, "remark field should exist in properties")
	assert.Equal(t, "string", remark["type"])
	assert.Equal(t, "申请备注", remark["title"])
	assert.Equal(t, 200, remark["maxLength"], "remark should carry JSON Schema maxLength=200")
	assert.Equal(t, "", remark["default"], "optional remark should default to empty string for form init")

	uiComponent, ok := remark["ui:component"].(map[string]interface{})
	require.True(t, ok)
	_, hasName := uiComponent["name"]
	assert.False(t, hasName,
		"remark should render as default string input, not a named component (e.g. textarea)")
	assert.NotEmpty(t, uiComponent["placeholder"], "remark should keep a placeholder hint")

	_, hasUIRules := remark["ui:rules"]
	assert.False(t, hasUIRules,
		"optional remark must not set ui:rules; bkui-form custom validators can fail on empty values")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.NotContains(t, required, "remark", "remark should be optional in required list")
}

func TestManagedInputSchema_HasDisasterToleranceLevelFieldOptionalCrossSubzone(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())

	properties, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	disaster, ok := properties["disaster_tolerance_level"].(map[string]interface{})
	require.True(t, ok, "disaster_tolerance_level field should exist in properties")
	assert.Equal(t, "string", disaster["type"])
	assert.Equal(t, "容灾要求", disaster["title"])
	assert.Equal(t, "CROS_SUBZONE", disaster["default"], "default should be CROS_SUBZONE")

	enum, ok := disaster["enum"].([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"CROS_SUBZONE"}, enum, "only CROS_SUBZONE is supported for now")

	uiComponent, ok := disaster["ui:component"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "select", uiComponent["name"])
	datasource, ok := uiComponent["datasource"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, datasource, 1)
	assert.Equal(t, "跨院区（园区随机）", datasource[0]["label"])
	assert.Equal(t, "CROS_SUBZONE", datasource[0]["value"])

	_, hasRules := disaster["ui:rules"]
	assert.False(t, hasRules, "disaster_tolerance_level should not carry ui:rules; it is optional")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.NotContains(t, required, "disaster_tolerance_level",
		"disaster_tolerance_level should be optional in required list")
}

func TestManagedInputSchema_HasClusterShardNumFieldForClusterMode(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())

	properties, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)

	shard, ok := properties["cluster_shard_num"].(map[string]interface{})
	require.True(t, ok, "cluster_shard_num field should exist in properties")
	assert.Equal(t, "integer", shard["type"])
	assert.Equal(t, "集群分片数", shard["title"])
	assert.Equal(t, 4, shard["default"], "cluster_shard_num defaults to 4")
	assert.Equal(t, 1, shard["minimum"], "cluster_shard_num should carry JSON Schema minimum=1")
	assert.Equal(t, 256, shard["maximum"], "cluster_shard_num should carry JSON Schema maximum=256")

	uiComponent, ok := shard["ui:component"].(map[string]interface{})
	require.True(t, ok, "cluster_shard_num should keep a ui:component with placeholder")
	_, hasName := uiComponent["name"]
	assert.False(t, hasName,
		"cluster_shard_num should render via the default integer input (no unsupported name like input-number)")
	assert.NotEmpty(t, uiComponent["placeholder"], "cluster_shard_num should keep a placeholder hint")

	reactions, ok := shard["ui:reactions"].([]map[string]interface{})
	require.True(t, ok, "cluster_shard_num should react on deployment_mode")
	require.NotEmpty(t, reactions)
	assert.Equal(t, "deployment_mode", reactions[0]["source"], "cluster_shard_num should depend on deployment_mode")

	elseState, ok := reactions[0]["else"].(map[string]interface{})["state"].(map[string]interface{})
	require.True(t, ok)
	_, hasValue := elseState["value"]
	assert.False(t, hasValue,
		"master_slave 隐藏时禁止 value:nil，否则 AJV integer 校验失败并误拦前端保存")
}

func TestDelete_Managed_OnlineCluster(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-delete-online"
	createTicketID := "ticket-create-redis-delete"
	deleteTicketID := "ticket-delete-redis"
	disableTicketID := "ticket-disable-redis"
	clusterID := "redis-managed-delete"
	info := newTestClusterInfo(clusterID, "online")
	clusterInfoCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return createTicketID, nil
		},
		getDeleteTicketIDByClusterID: func(ctx context.Context, actualClusterID string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return "", dbm.ErrTicketNotFound
		},
		getTicketStatus: func(ctx context.Context, actualTicketID string) (*dbm.TicketStatus, error) {
			switch actualTicketID {
			case deleteTicketID, disableTicketID:
				return &dbm.TicketStatus{TicketID: actualTicketID, Status: dbm.TicketStatusSucceeded}, nil
			default:
				return nil, errors.New("unexpected ticket id")
			}
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			clusterInfoCalls++
			if clusterInfoCalls == 1 {
				return info, nil
			}
			return nil, dbm.ErrClusterNotFound
		},
		deleteRedis: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return deleteTicketID, nil
		},
		disableRedis: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return disableTicketID, nil
		},
	}

	p := New(
		client,
		newTestLogger(),
		WithPollInterval(0),
		WithTicketHost("https://dbm.example.com"),
	)

	result, err := p.Delete(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	assert.Equal(t, 2, clusterInfoCalls)
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, disableTicketID, output.DisableTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+disableTicketID, output.DisableTicketURL)
	assert.Equal(t, deleteTicketID, output.DeleteTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.DeleteTicketURL)
	assert.Equal(t, deleteTicketID, output.TicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.TicketURL)
}

func TestDelete_Managed_ClusterNotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}
	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, managedRuntimeConfig("cmp-redis-missing"))

	assert.NoError(t, err, "delete of non-existent cluster should be idempotent (nil)")
}

func TestDelete_Imported(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{}

	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, importedRuntimeConfig("redis-imported-delete"))
	require.NoError(t, err, "imported delete should return nil immediately")
}

func TestGet_Managed_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-get"
	ticketID := "ticket-redis-get"
	clusterID := "redis-get-success"
	info := newTestClusterInfo(clusterID, "available")
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return info, nil
		},
	}

	p := New(client, newTestLogger())

	result, err := p.Get(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, clusterID, output.ClusterID)
	assert.Equal(t, info.Domain, output.Domain)
	assert.Equal(t, ticketID, output.TicketID)
	assert.True(t, output.Status.Ready)
}

func TestGet_Managed_ClusterNotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}
	p := New(client, newTestLogger())

	result, err := p.Get(ctx, managedRuntimeConfig("cmp-redis-get-missing"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

func TestHealthCheck_Healthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-hc-healthy"
	ticketID := "ticket-redis-hc-healthy"
	clusterID := "redis-hc-healthy"
	info := newTestClusterInfo(clusterID, "online")
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return info, nil
		},
	}

	p := New(client, newTestLogger())

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-hc-unhealthy"
	clusterID := "redis-hc-offline"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "ticket-offline", nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return &dbm.ClusterInfo{
				ClusterID: clusterID,
				Domain:    clusterID + ".dbm.local",
				Port:      36379,
				Version:   "Redis-6",
				Status:    "offline",
				BkBizID:   2001,
			}, nil
		},
	}

	p := New(client, newTestLogger())

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Message, "offline")
}

func TestCreate_Managed_RetryWithTicketID_Running(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-retry-running"
	prevTicketID := "ticket-redis-prev-running"
	clusterID := "redis-retry-running"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	pollCalls := 0
	client := &stubDBMClient{
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			pollCalls++
			if pollCalls == 1 {
				assert.Equal(t, prevTicketID, ticketID)
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusRunning}, nil
			}
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return info, nil
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			return "", errors.New("should not be called")
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["ticket_id"] = prevTicketID

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, 0, createCalls, "should NOT create a new ticket when resuming previous ticket")

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, prevTicketID, output.TicketID)
	assert.False(t, output.Status.Ready, "Create no longer polls; action layer polls via Get")
}

func TestCreate_Managed_RetryWithTicketID_Failed_ReportsError(t *testing.T) {
	// After the async-poll refactor, Create with a previously-failed ticket
	// still returns that ticket_id (for recoverTicket to handle), but no longer
	// polls internally — it returns partial output without error so the action
	// layer can persist the ticket info and start polling via Get.
	ctx := context.Background()
	componentID := "cmp-redis-retry-failed"
	prevTicketID := "ticket-redis-prev-failed"
	createCalls := 0
	client := &stubDBMClient{
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, prevTicketID, ticketID)
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusFailed, Message: "resource pool exhausted"}, nil
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			return "", errors.New("should not be called")
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["ticket_id"] = prevTicketID

	result, err := p.Create(ctx, cfg)
	// Create no longer polls, so failed ticket is returned as partial output without error.
	// The action layer will discover the failure during poll via Get.
	require.NoError(t, err)
	assert.Equal(t, 0, createCalls, "should NOT create a new ticket when previous ticket failed")

	require.NotNil(t, result, "partial output should be returned for retry recovery")
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, prevTicketID, output.TicketID)
	assert.False(t, output.Status.Ready)
}

func TestCreate_Managed_RetryWithTicketID_Terminated_CreatesNew(t *testing.T) {
	// After the async-poll refactor, when previous ticket is terminated,
	// Create creates a new ticket and immediately returns partial output
	// (no internal poll). The action layer polls via Get until the cluster is ready.
	ctx := context.Background()
	componentID := "cmp-redis-retry-terminated"
	prevTicketID := "ticket-redis-prev-terminated"
	newTicketID := "ticket-redis-new"
	createCalls := 0
	client := &stubDBMClient{
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			if ticketID == prevTicketID {
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusTerminated, Message: "manually revoked"}, nil
			}
			return nil, errors.New("unexpected ticket id")
		},
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			createCalls++
			return newTicketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["ticket_id"] = prevTicketID

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, 1, createCalls, "should create a new ticket when previous ticket was terminated")

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, newTicketID, output.TicketID)
	assert.False(t, output.Status.Ready, "should not be ready (no poll, ticket just created)")
}

func TestCreate_Managed_PollFailure_ReturnsPartialOutput(t *testing.T) {
	// After the async-poll refactor, Create no longer polls internally.
	// It returns partial output (ticket_id) immediately without error.
	// The action layer will discover poll failures during its own polling via Get.
	ctx := context.Background()
	componentID := "cmp-redis-poll-fail"
	ticketID := "ticket-redis-poll-fail"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err, "Create should return without error (no internal poll)")
	require.NotNil(t, result, "partial output should be returned")

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
	assert.Equal(t, 2001, output.BkBizID)
}

func TestCreate_Managed_RetryWithTicketID_AlreadySucceeded(t *testing.T) {
	// After the async-poll refactor, even when a previous ticket is already succeeded,
	// Create returns partial output with that ticket_id (no internal poll).
	// The action layer will poll via Get, find the cluster, and complete.
	ctx := context.Background()
	componentID := "cmp-redis-retry-succeeded"
	prevTicketID := "ticket-redis-prev-succeeded"
	client := &stubDBMClient{
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, prevTicketID, ticketID)
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["ticket_id"] = prevTicketID

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, prevTicketID, output.TicketID)
	assert.False(t, output.Status.Ready, "Create no longer resolves cluster; action layer polls via Get")
}

func TestCreate_Managed_MissingComponentID(t *testing.T) {
	ctx := context.Background()
	cfg := managedClusterConfig("")

	p := New(&stubDBMClient{}, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingDeploymentMode(t *testing.T) {
	ctx := context.Background()
	cfg := managedClusterConfig("cmp-missing-mode")
	cfg["deployment_mode"] = ""

	p := New(&stubDBMClient{}, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingBkBizID(t *testing.T) {
	ctx := context.Background()
	cfg := managedClusterConfig("cmp-missing-biz")
	cfg["bk_biz_id"] = 0

	p := New(&stubDBMClient{}, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingClusterName(t *testing.T) {
	ctx := context.Background()
	cfg := managedClusterConfig("cmp-missing-name")
	cfg["cluster_name"] = ""

	p := New(&stubDBMClient{}, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingRemark_Allowed(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-missing-remark"
	ticketID := "ticket-missing-remark"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Empty(t, params.Remark, "omitted remark should pass through as empty string")
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	delete(cfg, "remark")

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err, "remark is optional; create should succeed")
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.Empty(t, output.Remark)
}

func TestCreate_Managed_OmittedDisasterTolerance_UsesDefault(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-omit-disaster"
	ticketID := "ticket-omit-disaster"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Equal(t, "CROS_SUBZONE", params.DisasterToleranceLevel,
				"omitted disaster_tolerance_level should fall back to configured default (CROS_SUBZONE)")
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	delete(cfg, "disaster_tolerance_level")

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err, "disaster_tolerance_level is optional; create should succeed")
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_NoDefaultDisasterTolerance_FallsBackToCrossSubzone(t *testing.T) {
	// 即便平台配置未设置 defaults.disaster_tolerance_level，插件也应回退到 CROS_SUBZONE，
	// 而不是把空字符串或 NONE 透传给 DBM。
	ctx := context.Background()
	componentID := "cmp-empty-disaster-defaults"
	ticketID := "ticket-empty-disaster-defaults"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Equal(t, "CROS_SUBZONE", params.DisasterToleranceLevel,
				"empty defaults should still fall back to CROS_SUBZONE, not NONE")
			return ticketID, nil
		},
	}

	defaults := testDefaults()
	defaults.DisasterToleranceLevel = ""

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(defaults))

	cfg := managedClusterConfig(componentID)
	delete(cfg, "disaster_tolerance_level")

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_Cluster_UserShardNumOverride(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-cluster-shard-override"
	ticketID := "ticket-redis-cluster-shard-override"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Equal(t, 6, params.ClusterShardNum, "user-supplied cluster_shard_num should override the default")
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["cluster_shard_num"] = 6

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_Cluster_EnrichesResourceSpec(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-cluster-enrich"
	ticketID := "ticket-redis-cluster-enrich"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			require.NotNil(t, params.ResourceSpec)

			for _, role := range []string{"backend_group", "proxy"} {
				group, ok := params.ResourceSpec[role].(map[string]any)
				require.True(t, ok, "cluster 模式下应包含 %s", role)
				assert.Equal(t, "CROS_SUBZONE", group["affinity"],
					"%s.affinity 必须来自 disaster_tolerance_level", role)

				loc, ok := group["location_spec"].(map[string]any)
				require.True(t, ok, "%s.location_spec 必须存在", role)
				assert.Equal(t, "深圳", loc["city"], "%s.location_spec.city 应等于 city_code", role)
				assert.Equal(t, []any{}, loc["sub_zone_ids"],
					"%s.location_spec.sub_zone_ids 缺省应为空数组而不是缺失", role)
			}
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["city_code"] = "深圳"

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_Cluster_PreservesPresetOverrides(t *testing.T) {
	// preset 里若手写了 affinity / location_spec.sub_zone_ids / 其它扩展字段，
	// enrich 逻辑必须尊重原值不做覆盖，只补齐缺失字段。
	ctx := context.Background()
	componentID := "cmp-redis-cluster-preserve"
	ticketID := "ticket-redis-cluster-preserve"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			backend := params.ResourceSpec["backend_group"].(map[string]any)
			assert.Equal(t, "SAME_SUBZONE", backend["affinity"],
				"preset 里显式配置的 affinity 必须优先于 disaster_tolerance_level")

			loc := backend["location_spec"].(map[string]any)
			assert.Equal(t, "深圳", loc["city"], "city 仍以 city_code 为准")
			assert.Equal(t, []any{100, 101}, loc["sub_zone_ids"],
				"preset 里手写的 sub_zone_ids 必须保留")

			assert.Equal(t, "TwemproxyRedisInstance", backend["spec_machine_type"],
				"preset 里的扩展字段（spec_machine_type 等）必须透传给 DBM")

			proxy := params.ResourceSpec["proxy"].(map[string]any)
			assert.Equal(t, "CROS_SUBZONE", proxy["affinity"],
				"未在 proxy preset 中手写 affinity 时，仍应回退到 disaster_tolerance_level")
			return ticketID, nil
		},
	}

	customPresets := map[string]SpecPreset{
		"custom": {
			Cluster: ModeSpec{
				Name:        "自定义集群模版",
				Description: "含 preset 手写 override",
				BackendGroup: map[string]any{
					"spec_id":           153,
					"count":             1,
					"affinity":          "SAME_SUBZONE",
					"spec_machine_type": "TwemproxyRedisInstance",
					"location_spec": map[string]any{
						"sub_zone_ids": []any{100, 101},
					},
				},
				Proxy: map[string]any{
					"spec_id": 152,
					"count":   2,
				},
			},
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(customPresets), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["spec"] = "custom"
	cfg["city_code"] = "深圳"

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_Cluster_SendsCapKeyAndEmptyConfig(t *testing.T) {
	// 与 DBM 前端建单一致：顶层需要携带 config: {}，避免 DBM 侧对空指针字段做特殊处理。
	ctx := context.Background()
	componentID := "cmp-redis-cluster-cap-key"
	ticketID := "ticket-redis-cluster-cap-key"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			require.NotNil(t, params.RequestConfig, "顶层必须携带 config 字段（对齐 DBM 建单表单）")
			assert.Empty(t, params.RequestConfig, "缺省 config 应为空 map，不是 nil")
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, managedClusterConfig(componentID))
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestCreate_Managed_Cluster_OutputContainsRemark(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-redis-cluster-remark-output"
	ticketID := "ticket-redis-cluster-remark-output"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			return ticketID, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	cfg := managedClusterConfig(componentID)
	cfg["remark"] = "跨院区容灾-业务A"

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.Equal(t, "跨院区容灾-业务A", output.Remark, "Create should echo the user-supplied remark back on output")
}

// ==================== Helpers ====================

func newTestLogger() *zap.Logger {
	return zap.NewNop()
}

func newTestClusterInfo(clusterID, status string) *dbm.ClusterInfo {
	return &dbm.ClusterInfo{
		ClusterID:  clusterID,
		Domain:     clusterID + ".dbm.local",
		Port:       36379,
		Version:    "Redis-6",
		Status:     status,
		BkBizID:    2001,
		CreateTime: "2026-03-20T00:00:00Z",
	}
}

func requireDBMRedisOutput(t *testing.T, result interface{}) *types.DBMRedisOutput {
	t.Helper()
	output, ok := result.(*types.DBMRedisOutput)
	require.True(t, ok, "expected *types.DBMRedisOutput, got %T", result)
	return output
}

func requirePluginErrorCode(t *testing.T, err error, code string) *types.PluginError {
	t.Helper()
	var pluginErr *types.PluginError
	require.Error(t, err)
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, code, pluginErr.Code)
	return pluginErr
}

func testSpecPresets() map[string]SpecPreset {
	return map[string]SpecPreset{
		"standard": {
			MasterSlave: ModeSpec{
				Name:        "通用主从模版",
				Description: "1C2G50GB",
				BackendGroup: map[string]any{
					"spec_id": 153,
					"count":   1,
				},
			},
			Cluster: ModeSpec{
				Name:        "通用集群模版",
				Description: "2C4G100GB",
				BackendGroup: map[string]any{
					"spec_id": 153,
					"count":   1,
				},
				Proxy: map[string]any{
					"spec_id": 152,
					"count":   2,
				},
			},
		},
		"performance": {
			MasterSlave: ModeSpec{
				Name:        "示例高性能主从模版",
				Description: "4C16G200GB",
				BackendGroup: map[string]any{
					"spec_id": 41001,
					"count":   1,
				},
			},
			Cluster: ModeSpec{
				Name:        "示例高性能集群模版",
				Description: "4C32G300GB",
				BackendGroup: map[string]any{
					"spec_id": 41002,
					"count":   1,
				},
				Proxy: map[string]any{
					"spec_id": 41003,
					"count":   2,
				},
			},
		},
	}
}

func testDefaults() Defaults {
	return Defaults{
		DBVersion:              "Redis-6",
		IPSource:               "resource_pool",
		DisasterToleranceLevel: "CROS_SUBZONE",
		ProxyPort:              50000,
		Port:                   30000,
	}
}

func managedClusterConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type":            "managed",
		"component_id":             componentID,
		"deployment_mode":          "cluster",
		"bk_biz_id":                2001,
		"bk_cloud_id":              0,
		"db_app_abbr":              "bkenv",
		"cluster_name":             "bkenv-test-01",
		"remark":                   "自动化测试备注",
		"disaster_tolerance_level": "CROS_SUBZONE",
	}
}

func managedMasterSlaveConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type":            "managed",
		"component_id":             componentID,
		"deployment_mode":          "master_slave",
		"bk_biz_id":                2001,
		"bk_cloud_id":              0,
		"db_app_abbr":              "bkenv",
		"cluster_name":             "bkenv-ms-01",
		"remark":                   "自动化测试备注",
		"disaster_tolerance_level": "CROS_SUBZONE",
	}
}

func managedRuntimeConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeManaged),
		"component_id":  componentID,
	}
}

func managedRuntimeConfigWithClusterID(componentID, clusterID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeManaged),
		"component_id":  componentID,
		"cluster_id":    clusterID,
	}
}

func importedRuntimeConfig(clusterID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
		"cluster_id":    clusterID,
	}
}

// ==================== stubDBMClient ====================

type stubDBMClient struct {
	createRedis                       func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error)
	getCreateTicketIDByIdempotencyKey func(ctx context.Context, idempotencyKey string) (string, error)
	getDeleteTicketIDByClusterID      func(ctx context.Context, clusterID string) (string, error)
	getTicketStatus                   func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error)
	getClusterInfo                    func(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error)
	findClusterByName                 func(ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType) (*dbm.ClusterInfo, error)
	deleteRedis                       func(ctx context.Context, clusterID string, creator string) (string, error)
	disableRedis                      func(ctx context.Context, clusterID string, creator string) (string, error)
}

func (s *stubDBMClient) CreateRedis(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
	if s.createRedis != nil {
		return s.createRedis(ctx, params, creator)
	}
	return "", errors.New("unexpected CreateRedis call")
}

func (s *stubDBMClient) GetCreateTicketIDByIdempotencyKey(ctx context.Context, idempotencyKey string) (string, error) {
	if s.getCreateTicketIDByIdempotencyKey != nil {
		return s.getCreateTicketIDByIdempotencyKey(ctx, idempotencyKey)
	}
	return "", errors.New("unexpected GetCreateTicketIDByIdempotencyKey call")
}

func (s *stubDBMClient) GetDeleteTicketIDByClusterID(ctx context.Context, clusterID string) (string, error) {
	if s.getDeleteTicketIDByClusterID != nil {
		return s.getDeleteTicketIDByClusterID(ctx, clusterID)
	}
	return "", errors.New("unexpected GetDeleteTicketIDByClusterID call")
}

func (s *stubDBMClient) GetTicketStatus(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
	if s.getTicketStatus != nil {
		return s.getTicketStatus(ctx, ticketID)
	}
	return nil, errors.New("unexpected GetTicketStatus call")
}

func (s *stubDBMClient) GetClusterInfo(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
	if s.getClusterInfo != nil {
		return s.getClusterInfo(ctx, clusterID)
	}
	return nil, errors.New("unexpected GetClusterInfo call")
}

func (s *stubDBMClient) FindClusterByName(
	ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType,
) (*dbm.ClusterInfo, error) {
	if s.findClusterByName != nil {
		return s.findClusterByName(ctx, bkBizID, name, clusterType)
	}
	return nil, errors.New("unexpected FindClusterByName call")
}

func (s *stubDBMClient) DeleteRedis(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.deleteRedis != nil {
		return s.deleteRedis(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DeleteRedis call")
}

func (s *stubDBMClient) DisableRedis(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.disableRedis != nil {
		return s.disableRedis(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DisableRedis call")
}

var _ dbm.RedisClient = (*stubDBMClient)(nil)

func TestGet_Managed_CreateTicketPending_ShouldReturnNotReady(t *testing.T) {
	// 测试场景：创建单据仍在处理中时，Get 应返回 not-ready 而不是查询集群
	ctx := context.Background()
	componentID := "cmp-redis-ticket-pending"
	ticketID := "ticket-pending-123"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			assert.Equal(t, ticketID, id)
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusRunning}, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			t.Fatal("FindClusterByName should not be called while create ticket is pending")
			return nil, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestGet_Managed_CreateTicketSucceeded_ShouldQueryCluster(t *testing.T) {
	// 测试场景：创建单据成功后，Get 应查询集群信息
	ctx := context.Background()
	componentID := "cmp-redis-ticket-succeeded"
	ticketID := "ticket-succeeded-123"
	clusterID := "redis-succeeded-cluster"
	info := newTestClusterInfo(clusterID, "normal")
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return info, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)

	output := requireDBMRedisOutput(t, result)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, clusterID, output.ClusterID)
}

func TestGet_Managed_CreateTicketFailed_ShouldReturnError(t *testing.T) {
	// 测试场景：创建单据失败时，Get 应返回错误
	ctx := context.Background()
	componentID := "cmp-redis-ticket-failed"
	ticketID := "ticket-failed-123"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusFailed, Message: "out of resources"}, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed")
}

// === Story 137005930: Redis databases 用户化 ===

func TestCreate_Managed_MasterSlave_DatabasesDefault2(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			require.Len(t, params.Infos, 1)
			assert.Equal(t, 2, params.Infos[0].Databases)
			return "ticket-db-default", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))
	result, err := p.Create(ctx, managedMasterSlaveConfig("cmp-redis-db-default"))
	require.NoError(t, err)
	requireDBMRedisOutput(t, result)
}

func TestCreate_Managed_MasterSlave_DatabasesCustom4(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			require.Len(t, params.Infos, 1)
			assert.Equal(t, 4, params.Infos[0].Databases)
			return "ticket-db-4", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	cfg := managedMasterSlaveConfig("cmp-redis-db-4")
	cfg["databases"] = 4
	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))
	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	requireDBMRedisOutput(t, result)
}

func TestCreate_Managed_MasterSlave_DatabasesOutOfRange(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))

	for _, bad := range []int{1, 17} {
		cfg := managedMasterSlaveConfig("cmp-redis-db-bad")
		cfg["databases"] = bad
		result, err := p.Create(ctx, cfg)
		assert.Nil(t, result)
		requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	}
}

func TestCreate_Managed_Cluster_IgnoresDatabases(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createRedis: func(ctx context.Context, params *dbm.CreateRedisParams, creator string) (string, error) {
			assert.Empty(t, params.Infos, "cluster 模式不应写入 Infos/databases")
			return "ticket-cluster-ignore-db", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	cfg := managedClusterConfig("cmp-redis-cluster-ignore-db")
	cfg["databases"] = 4
	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults()))
	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	requireDBMRedisOutput(t, result)
}

func TestManagedInputSchema_DatabasesFieldAndVisibility(t *testing.T) {
	schema := dbmRedisManagedInputSchema(testSpecPresets())
	properties := schema["properties"].(map[string]interface{})
	dbField, ok := properties["databases"].(map[string]interface{})
	require.True(t, ok, "应存在 databases 字段")
	assert.Equal(t, 2, dbField["default"])
	assert.Equal(t, 2, dbField["minimum"])
	assert.Equal(t, 16, dbField["maximum"])

	reactions, ok := dbField["ui:reactions"].([]map[string]interface{})
	require.True(t, ok)
	require.NotEmpty(t, reactions)

	foundMasterSlaveVisible := false
	foundClusterHideNoClear := false
	for _, r := range reactions {
		src, _ := r["source"].(string)
		if src != "deployment_mode" {
			continue
		}
		ifCond, _ := r["if"].(string)
		thenState, _ := r["then"].(map[string]interface{})["state"].(map[string]interface{})
		elseState, _ := r["else"].(map[string]interface{})["state"].(map[string]interface{})
		if strings.Contains(ifCond, "master_slave") {
			if thenState["visible"] == true {
				foundMasterSlaveVisible = true
			}
			if elseState != nil {
				_, hasValue := elseState["value"]
				assert.False(t, hasValue, "cluster 分支禁止 value:nil 清空")
				if elseState["visible"] == false {
					foundClusterHideNoClear = true
				}
			}
		}
	}
	assert.True(t, foundMasterSlaveVisible)
	assert.True(t, foundClusterHideNoClear)
}

func TestTranslateConfig_Redis_Performance_P99Under50ms(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger(), WithSpecPresets(testSpecPresets()), WithDefaults(testDefaults())).(*dbmRedisPlugin)
	valid := &managedCreateInput{
		ComponentID: "perf-redis-valid",
		DBMRedisConfig: types.DBMRedisConfig{
			BkBizID: 2001, DeploymentMode: "master_slave", DBAppAbbr: "bkenv",
			ClusterName: "perf", Spec: "standard", Remark: "perf", Databases: 2,
		},
	}
	invalid := &managedCreateInput{
		ComponentID: "perf-redis-invalid",
		DBMRedisConfig: types.DBMRedisConfig{
			BkBizID: 2001, DeploymentMode: "master_slave", DBAppAbbr: "bkenv",
			ClusterName: "perf", Spec: "standard", Remark: "perf", Databases: 1,
		},
	}
	samples := make([]time.Duration, 0, 2000)
	for i := 0; i < 1000; i++ {
		start := time.Now()
		_, err := p.translateConfig(valid)
		require.NoError(t, err)
		samples = append(samples, time.Since(start))
		start = time.Now()
		_, err = p.translateConfig(invalid)
		require.Error(t, err)
		samples = append(samples, time.Since(start))
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	p99 := samples[int(float64(len(samples))*0.99)]
	assert.Less(t, p99, 50*time.Millisecond, "P99=%v should be < 50ms", p99)
}
