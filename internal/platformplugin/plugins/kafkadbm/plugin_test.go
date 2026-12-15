package kafkadbm

import (
	"context"
	"errors"
	"fmt"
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

func TestNew_ReturnsDBMKafkaPlugin(t *testing.T) {
	client := &stubDBMClient{}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	require.NotNil(t, p)
	assert.Equal(t, types.ProviderDBM, p.Provider())
	assert.Equal(t, types.ComponentTypeKafka, p.ComponentType())
	require.NotNil(t, p.Template())
	assert.Equal(t, "kafka", p.Template().Name)
	assert.Equal(t, string(types.ProviderDBM), p.Template().Provider)
	assert.Equal(t, "component", p.Template().Layer)
	assert.Equal(t, "v1.2.1", p.Template().Version)
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeManaged))
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeImported))
}

func TestCreate_Managed_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-create"
	ticketID := "ticket-kafka-create"
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			createCalls++
			assert.Equal(t, componentID, params.IdempotencyKey)
			assert.Equal(t, dbm.TicketType("KAFKA_APPLY"), params.TicketType)
			assert.Equal(t, 2001, params.BkBizID)
			assert.Equal(t, "bkenv-kafka-01", params.ClusterName)
			assert.Equal(t, "bkenv-kafka-01", params.ClusterAlias, "cluster_alias = cluster_name")
			assert.Equal(t, 9200, params.Port, "port from defaults")
			assert.Equal(t, dbm.IPSource("resource_pool"), params.IPSource, "ip_source from defaults")
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 1, createCalls)

	// Create returns immediately with pending ticket info (ComponentReady=false).
	// Action layer will poll via Get until the cluster is ready.
	output := requireDBMKafkaOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready, "should not be ready yet, ticket is still pending")
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_DefaultValues(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-defaults"
	ticketID := "ticket-kafka-defaults"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			assert.Equal(t, "2.4.0", params.DBVersion, "db_version defaults to 2.4.0")
			assert.Equal(t, "bkenv-kafka-01", params.ClusterAlias, "cluster_alias defaults to cluster_name")
			assert.Equal(t, 2, params.ReplicationNum, "replication_num from defaults")
			assert.Equal(t, 4, params.PartitionNum, "partition_num from defaults")
			assert.Equal(t, 168, params.RetentionHours, "retention_hours from defaults")
			assert.Equal(t, -1, params.RetentionBytes, "retention_bytes from defaults")
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_TranslateConfig_FlatResourceSpec(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-flat-mapping"
	ticketID := "ticket-kafka-flat-mapping"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			require.NotNil(t, params.ResourceSpec)

			zk, ok := params.ResourceSpec["zookeeper"]
			require.True(t, ok, "resource_spec should contain zookeeper")
			zkMap, ok := zk.(map[string]any)
			require.True(t, ok)
			assert.Equal(t, 631, zkMap["spec_id"])
			assert.Equal(t, 3, zkMap["count"])

			br, ok := params.ResourceSpec["broker"]
			require.True(t, ok, "resource_spec should contain broker")
			brMap, ok := br.(map[string]any)
			require.True(t, ok)
			assert.Equal(t, 629, brMap["spec_id"])
			assert.Equal(t, 2, brMap["count"])

			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_TranslateConfig_CityOverride(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-city-override"
	ticketID := "ticket-kafka-city-override"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			require.NotNil(t, params.ResourceSpec)

			zk := params.ResourceSpec["zookeeper"].(map[string]any)
			zkLoc := zk["location_spec"].(map[string]any)
			assert.Equal(t, "sz", zkLoc["city"], "zookeeper city should be overridden to sz")

			br := params.ResourceSpec["broker"].(map[string]any)
			brLoc := br["location_spec"].(map[string]any)
			assert.Equal(t, "sz", brLoc["city"], "broker city should be overridden to sz")

			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	cfg := managedCreateConfig(componentID)
	cfg["city_code"] = "sz"

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_Idempotent(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-idempotent"
	ticketID := "ticket-kafka-idempotent"
	createCalls := 0
	lookupCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			lookupCalls++
			if lookupCalls == 1 {
				return "", dbm.ErrTicketNotFound
			}
			// Second call: ticket already exists from first Create
			return ticketID, nil
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			createCalls++
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	firstResult, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	secondResult, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	firstOutput := requireDBMKafkaOutput(t, firstResult)
	secondOutput := requireDBMKafkaOutput(t, secondResult)

	assert.Equal(t, 1, createCalls, "CreateKafka should only be called once")
	assert.Equal(t, firstOutput.TicketID, secondOutput.TicketID)
	// Both calls return pending (not ready) since Create no longer polls
	assert.False(t, firstOutput.Status.Ready)
	assert.False(t, secondOutput.Status.Ready)
}

func TestCreate_Managed_ProcessRestart_Recovery(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-restart-recovery"
	clusterID := "kafka-restart-recovery"
	info := newTestClusterInfo(clusterID, "available")
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return info, nil
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			createCalls++
			return "", errors.New("should not be called")
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 0, createCalls, "CreateKafka should NOT be called when cluster already exists")

	output := requireDBMKafkaOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.True(t, output.Status.Ready)
	assert.Empty(t, output.TicketID, "no ticket when recovered from existing cluster")
}

func TestCreate_Managed_MissingComponentID(t *testing.T) {
	ctx := context.Background()
	cfg := managedCreateConfig("")

	p := New(&stubDBMClient{}, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingBkBizID(t *testing.T) {
	ctx := context.Background()
	cfg := managedCreateConfig("cmp-missing-biz")
	cfg["bk_biz_id"] = 0

	p := New(&stubDBMClient{}, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingClusterName(t *testing.T) {
	ctx := context.Background()
	cfg := managedCreateConfig("cmp-missing-name")
	cfg["cluster_name"] = ""

	p := New(&stubDBMClient{}, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_MissingDBAppAbbr(t *testing.T) {
	ctx := context.Background()
	cfg := managedCreateConfig("cmp-missing-abbr")
	cfg["db_app_abbr"] = ""

	p := New(&stubDBMClient{}, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Imported_Success(t *testing.T) {
	ctx := context.Background()
	clusterID := "kafka-imported-success"
	info := newTestClusterInfo(clusterID, "available")
	client := &stubDBMClient{
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return info, nil
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, importedRuntimeConfig(clusterID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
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
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Create(ctx, importedRuntimeConfig("kafka-not-found"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

// 导入场景：配置携带的 bk_biz_id 与集群实际归属业务不一致时，必须拒绝导入
func TestCreate_Imported_BizMismatch(t *testing.T) {
	ctx := context.Background()
	clusterID := "kafka-imported-biz-mismatch"
	info := newTestClusterInfo(clusterID, "available") // BkBizID = 2001
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return info, nil
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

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
	clusterID := "kafka-imported-biz-match"
	info := newTestClusterInfo(clusterID, "available") // BkBizID = 2001
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return info, nil
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	cfg := importedRuntimeConfig(clusterID)
	cfg["bk_biz_id"] = 2001
	result, err := p.Create(ctx, cfg)

	require.NoError(t, err)
	output := requireDBMKafkaOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.True(t, output.Status.Ready)
}

func TestManagedInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := dbmKafkaManagedInputSchema()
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
	schema := dbmKafkaClusterIDSchema()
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

func TestDelete_Managed_OnlineCluster(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-delete-online"
	createTicketID := "ticket-create-kafka-delete"
	deleteTicketID := "ticket-delete-kafka"
	disableTicketID := "ticket-disable-kafka"
	clusterID := "kafka-managed-delete"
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
		deleteKafka: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return deleteTicketID, nil
		},
		disableKafka: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return disableTicketID, nil
		},
	}

	p := New(
		client,
		newTestLogger(),
		WithDefaults(testDefaults()),
		WithPollInterval(0),
		WithTicketHost("https://dbm.example.com"),
	)

	result, err := p.Delete(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	assert.Equal(t, 2, clusterInfoCalls)
	output := requireDBMKafkaOutput(t, result)
	assert.Equal(t, disableTicketID, output.DisableTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+disableTicketID, output.DisableTicketURL)
	assert.Equal(t, deleteTicketID, output.DeleteTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.DeleteTicketURL)
	assert.Equal(t, deleteTicketID, output.TicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.TicketURL)
}

func TestDelete_Managed_OfflineCluster(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-delete-offline"
	createTicketID := "ticket-create-kafka-delete-offline"
	deleteTicketID := "ticket-delete-kafka-offline"
	clusterID := "kafka-managed-delete-offline"
	info := newTestClusterInfo(clusterID, "offline")
	disableCalled := false
	clusterInfoCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return createTicketID, nil
		},
		getDeleteTicketIDByClusterID: func(ctx context.Context, actualClusterID string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		getTicketStatus: func(ctx context.Context, actualTicketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: actualTicketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			clusterInfoCalls++
			if clusterInfoCalls == 1 {
				return info, nil
			}
			return nil, dbm.ErrClusterNotFound
		},
		deleteKafka: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return deleteTicketID, nil
		},
		disableKafka: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			disableCalled = true
			return "", errors.New("should not be called")
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	_, err := p.Delete(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	assert.False(t, disableCalled, "DisableKafka should not be called for offline cluster")
}

func TestDelete_Managed_ClusterNotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	_, err := p.Delete(ctx, managedRuntimeConfig("cmp-kafka-missing"))

	assert.NoError(t, err, "delete of non-existent cluster should be idempotent (nil)")
}

func TestDelete_Imported(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	_, err := p.Delete(ctx, importedRuntimeConfig("kafka-imported-delete"))
	require.NoError(t, err, "imported delete should return nil immediately")
}

func TestGet_Managed_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-get"
	ticketID := "ticket-kafka-get"
	clusterID := "kafka-get-success"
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

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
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
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfig("cmp-kafka-get-missing"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

func TestHealthCheck_Healthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-hc-healthy"
	ticketID := "ticket-kafka-hc-healthy"
	clusterID := "kafka-hc-healthy"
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

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-hc-unhealthy"
	clusterID := "kafka-hc-offline"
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
				Port:      9200,
				Version:   "2.4.0",
				Status:    "offline",
				BkBizID:   2001,
			}, nil
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Message, "offline")
}

func newTestLogger() *zap.Logger {
	return zap.NewNop()
}

func newTestClusterInfo(clusterID, status string) *dbm.ClusterInfo {
	return &dbm.ClusterInfo{
		ClusterID:  clusterID,
		Domain:     clusterID + ".dbm.local",
		Port:       9200,
		Version:    "2.4.0",
		Status:     status,
		BkBizID:    2001,
		CreateTime: "2026-03-20T00:00:00Z",
	}
}

func requireDBMKafkaOutput(t *testing.T, result interface{}) *types.DBMKafkaOutput {
	t.Helper()
	output, ok := result.(*types.DBMKafkaOutput)
	require.True(t, ok, "expected *types.DBMKafkaOutput, got %T", result)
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

func managedCreateConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type":     "managed",
		"component_id":      componentID,
		"bk_biz_id":         2001,
		"bk_cloud_id":       0,
		"db_app_abbr":       "bkenv",
		"cluster_name":      "bkenv-kafka-01",
		"zookeeper_spec_id": 631,
		"broker_spec_id":    629,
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

func testDefaults() Defaults {
	return Defaults{
		Port:           9200,
		IPSource:       "resource_pool",
		ReplicationNum: 2,
		PartitionNum:   4,
		RetentionHours: 168,
		RetentionBytes: -1,
		ZookeeperCount: 3,
	}
}

type stubDBMClient struct {
	createKafka                       func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error)
	getCreateTicketIDByIdempotencyKey func(ctx context.Context, idempotencyKey string) (string, error)
	getDeleteTicketIDByClusterID      func(ctx context.Context, clusterID string) (string, error)
	getTicketStatus                   func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error)
	getClusterInfo                    func(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error)
	findClusterByName                 func(ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType) (*dbm.ClusterInfo, error)
	deleteKafka                       func(ctx context.Context, clusterID string, creator string) (string, error)
	disableKafka                      func(ctx context.Context, clusterID string, creator string) (string, error)
}

func (s *stubDBMClient) CreateKafka(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
	if s.createKafka != nil {
		return s.createKafka(ctx, params, creator)
	}
	return "", errors.New("unexpected CreateKafka call")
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

func (s *stubDBMClient) DeleteKafka(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.deleteKafka != nil {
		return s.deleteKafka(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DeleteKafka call")
}

func (s *stubDBMClient) DisableKafka(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.disableKafka != nil {
		return s.disableKafka(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DisableKafka call")
}

var _ dbm.KafkaClient = (*stubDBMClient)(nil)

func TestGet_Managed_CreateTicketPending_ShouldReturnNotReady(t *testing.T) {
	// 测试场景：创建单据仍在处理中时，Get 应返回 not-ready 而不是查询集群
	ctx := context.Background()
	componentID := "cmp-kafka-ticket-pending"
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

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestGet_Managed_CreateTicketSucceeded_ShouldQueryCluster(t *testing.T) {
	// 测试场景：创建单据成功后，Get 应查询集群信息
	ctx := context.Background()
	componentID := "cmp-kafka-ticket-succeeded"
	ticketID := "ticket-succeeded-123"
	clusterID := "kafka-succeeded-cluster"
	info := newTestClusterInfo(clusterID, "available")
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

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)

	output := requireDBMKafkaOutput(t, result)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, clusterID, output.ClusterID)
}

func TestGet_Managed_CreateTicketFailed_ShouldReturnError(t *testing.T) {
	// 测试场景：创建单据失败时，Get 应返回错误
	ctx := context.Background()
	componentID := "cmp-kafka-ticket-failed"
	ticketID := "ticket-failed-123"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusFailed, Message: "out of resources"}, nil
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed")
}

// === Story 137005930: Kafka 扁平规格 ===

func TestCreate_Managed_FlatSpec_DefaultBrokerAndZKCount(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-flat-defaults"
	ticketID := "ticket-kafka-flat-defaults"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			zk := params.ResourceSpec["zookeeper"].(map[string]any)
			assert.Equal(t, 631, zk["spec_id"])
			assert.Equal(t, 3, zk["count"], "ZK count 来自配置默认 3")
			br := params.ResourceSpec["broker"].(map[string]any)
			assert.Equal(t, 629, br["spec_id"])
			assert.Equal(t, 2, br["count"], "broker_count 未传时默认 2")
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))
	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)
	requireDBMKafkaOutput(t, result)
}

func TestCreate_Managed_RejectNonEmptySpec(t *testing.T) {
	ctx := context.Background()
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			createCalls++
			return "should-not-create", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	cfg := managedCreateConfig("cmp-kafka-reject-spec")
	cfg["spec"] = "standard"

	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))
	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "zookeeper_spec_id")
	assert.Contains(t, pluginErr.Message, "broker_spec_id")
	assert.Equal(t, 0, createCalls, "拒旧 spec 时不得调用 DBM Create")
}

func TestCreate_Managed_ZKCountFromConfigFollows(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			zk := params.ResourceSpec["zookeeper"].(map[string]any)
			assert.Equal(t, 5, zk["count"], "配置 ZookeeperCount=5 时应跟随")
			return "ticket-zk5", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	defaults := testDefaults()
	defaults.ZookeeperCount = 5
	p := New(client, newTestLogger(), WithDefaults(defaults), WithPollInterval(0))

	cfg := managedCreateConfig("cmp-kafka-zk5")
	cfg["zookeeper_count"] = 99 // 用户覆盖应被忽略
	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	requireDBMKafkaOutput(t, result)
}

func TestCreate_Managed_MissingSpecIDs(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	cfg := managedCreateConfig("cmp-kafka-missing-zk")
	delete(cfg, "zookeeper_spec_id")
	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)

	cfg2 := managedCreateConfig("cmp-kafka-missing-br")
	delete(cfg2, "broker_spec_id")
	result, err = p.Create(ctx, cfg2)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_BrokerCountMustGEReplication(t *testing.T) {
	ctx := context.Background()
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			createCalls++
			return "should-not", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	cfg := managedCreateConfig("cmp-kafka-broker-lt-repl")
	cfg["replication_num"] = 3
	cfg["broker_count"] = 2
	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "Broker 节点数必须 ≥ 副本数")
	assert.Equal(t, 0, createCalls)
}

func TestCreate_Managed_BrokerCountGTReplication(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createKafka: func(ctx context.Context, params *dbm.CreateKafkaParams, creator string) (string, error) {
			assert.Equal(t, 2, params.ReplicationNum)
			br := params.ResourceSpec["broker"].(map[string]any)
			assert.Equal(t, 3, br["count"])
			return "ticket-br3", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()), WithPollInterval(0))

	cfg := managedCreateConfig("cmp-kafka-broker-gt-repl")
	cfg["replication_num"] = 2
	cfg["broker_count"] = 3
	result, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	requireDBMKafkaOutput(t, result)
}

func TestManagedInputSchema_FlatSpecFields(t *testing.T) {
	schema := dbmKafkaManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})
	assert.NotContains(t, properties, "spec")
	assert.NotContains(t, properties, "spec_detail")
	assert.NotContains(t, properties, "zookeeper_count")
	assert.Contains(t, properties, "zookeeper_spec_id")
	assert.Contains(t, properties, "broker_spec_id")
	assert.Contains(t, properties, "broker_count")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.Contains(t, required, "zookeeper_spec_id")
	assert.Contains(t, required, "broker_spec_id")
}

func TestManagedInputSchema_BrokerCountReactionsAndRules(t *testing.T) {
	schema := dbmKafkaManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})
	broker := properties["broker_count"].(map[string]interface{})

	reactions, ok := broker["ui:reactions"].([]map[string]interface{})
	require.True(t, ok)
	require.NotEmpty(t, reactions)

	foundRaise := false
	foundKeep := false
	for _, r := range reactions {
		src, _ := r["source"].(string)
		if src != "replication_num" {
			if srcs, ok := r["source"].([]string); ok {
				for _, s := range srcs {
					if s == "replication_num" {
						src = "replication_num"
					}
				}
			}
		}
		if src != "replication_num" {
			continue
		}
		ifCond, _ := r["if"].(string)
		thenState, _ := r["then"].(map[string]interface{})["state"].(map[string]interface{})
		if ifCond != "" && thenState != nil {
			if val, has := thenState["value"]; has {
				valStr := fmt.Sprintf("%v", val)
				if strings.Contains(ifCond, "<") {
					foundRaise = true
					// 抬升目标来自 replication_num 依赖（$dep[0]）或字面量
					assert.True(t,
						strings.Contains(valStr, "$dep[0]") || strings.Contains(valStr, "replication_num"),
						"抬升 value 应引用副本数依赖: %s", valStr,
					)
				}
			}
		}
		elseState, hasElse := r["else"].(map[string]interface{})
		if hasElse {
			foundKeep = true
			_ = elseState
		}
	}
	assert.True(t, foundRaise, "应有 broker_count < replication_num 时抬升的 reaction")
	_ = foundKeep

	rules, ok := broker["ui:rules"].([]interface{})
	require.True(t, ok)
	foundRule := false
	for _, rule := range rules {
		ruleMap, ok := rule.(map[string]interface{})
		if !ok {
			continue
		}
		msg, _ := ruleMap["message"].(string)
		if strings.Contains(msg, "副本") || strings.Contains(msg, "Broker") {
			foundRule = true
		}
	}
	assert.True(t, foundRule, "ui:rules 应含 broker ≥ 副本数约束")
}

func TestGet_Managed_LegacySpecInDesiredConfig_DoesNotFail(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-kafka-legacy-spec-get"
	ticketID := "ticket-legacy-get"
	clusterID := "kafka-legacy-cluster"
	info := newTestClusterInfo(clusterID, "available")
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			return info, nil
		},
	}
	p := New(client, newTestLogger(), WithDefaults(testDefaults()))

	cfg := managedRuntimeConfigWithClusterID(componentID, clusterID)
	cfg["spec"] = "standard" // 存量 DesiredConfig 含旧 spec
	result, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	output := requireDBMKafkaOutput(t, result)
	assert.Equal(t, clusterID, output.ClusterID)
}

func TestTranslateConfig_Performance_P99Under50ms(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger(), WithDefaults(testDefaults())).(*dbmKafkaPlugin)
	valid := &managedCreateInput{
		ComponentID: "perf-valid",
		DBMKafkaConfig: types.DBMKafkaConfig{
			BkBizID: 2001, DBAppAbbr: "bkenv", ClusterName: "perf",
			ZookeeperSpecID: 631, BrokerSpecID: 629, BrokerCount: 2, ReplicationNum: 2,
		},
	}
	invalid := &managedCreateInput{
		ComponentID: "perf-invalid",
		DBMKafkaConfig: types.DBMKafkaConfig{
			BkBizID: 2001, DBAppAbbr: "bkenv", ClusterName: "perf",
			ZookeeperSpecID: 631, BrokerSpecID: 629, BrokerCount: 2, ReplicationNum: 3,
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
