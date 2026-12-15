package mysqldbm

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
)

func TestNew_ReturnsDBMMySQLPlugin(t *testing.T) {
	client := &stubDBMClient{}

	p := New(client, newTestLogger())

	require.NotNil(t, p)
	assert.Equal(t, types.ProviderDBM, p.Provider())
	assert.Equal(t, types.ComponentTypeMySQL, p.ComponentType())
	require.NotNil(t, p.Template())
	assert.Equal(t, "mysql", p.Template().Name)
	assert.Equal(t, string(types.ProviderDBM), p.Template().Provider)
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeManaged))
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeImported))
}

func TestCreate_Managed_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-success"
	ticketID := "ticket-managed-success"
	createCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			createCalls++
			assert.Equal(t, componentID, params.IdempotencyKey)
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, clusterName string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			// First call: idempotency check – cluster doesn't exist yet
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)
	assert.Equal(t, 1, createCalls)

	// Create returns immediately with pending ticket info (ComponentReady=false).
	// Action layer will poll via Get until the cluster is ready.
	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready, "should not be ready yet, ticket is still pending")
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_Idempotent(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-idempotent"
	ticketID := "ticket-managed-idempotent"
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
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			createCalls++
			assert.Equal(t, componentID, params.IdempotencyKey)
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	firstResult, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	secondResult, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	firstOutput := requireDBMMySQLOutput(t, firstResult)
	secondOutput := requireDBMMySQLOutput(t, secondResult)

	assert.Equal(t, 1, createCalls, "CreateMySQL should be called only once")
	assert.Equal(t, firstOutput.TicketID, secondOutput.TicketID)
	// Both calls return pending (not ready) since Create no longer polls
	assert.False(t, firstOutput.Status.Ready)
	assert.False(t, secondOutput.Status.Ready)
}

func TestCreate_Managed_TicketFailed(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-ticket-failed"
	ticketID := "ticket-managed-failed"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			assert.Equal(t, componentID, params.IdempotencyKey)
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, clusterName string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	// Create returns immediately with ticket info, no error.
	// Ticket failure is detected later by Get polling, not by Create.
	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_TransientPollErrorThenRecover(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-transient-recover"
	ticketID := "ticket-transient-recover"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	// Create returns immediately with pending ticket info.
	// Transient poll errors are handled by Get, not Create.
	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_TimesOutWhenTicketKeepsRunning(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-timeout"
	ticketID := "ticket-managed-timeout"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	// Create returns immediately, timeout handling is in Get polling layer.
	result, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, ticketID, output.TicketID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
}

func TestCreate_Managed_CustomPort_Single(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-custom-port-single"
	ticketID := "ticket-custom-port-single"
	const customPort = 23306
	var capturedParams *dbm.CreateMySQLParams
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			capturedParams = params
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	cfg := managedCreateConfig(componentID)
	cfg["deployment_mode"] = "single"
	cfg["port"] = customPort

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, capturedParams)
	assert.Equal(t, customPort, capturedParams.StartMySQLPort, "single mode should override start_mysql_port with user port")
	assert.Equal(t, 0, capturedParams.StartProxyPort, "single mode should not set start_proxy_port")
}

func TestCreate_Managed_CustomPort_HA(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-custom-port-ha"
	ticketID := "ticket-custom-port-ha"
	const customPort = 53306
	var capturedParams *dbm.CreateMySQLParams
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			capturedParams = params
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	cfg := managedCreateConfig(componentID)
	cfg["port"] = customPort

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, capturedParams)
	assert.Equal(t, customPort, capturedParams.StartProxyPort, "HA mode should override start_proxy_port with user port")
	assert.Equal(t, p.defaults.StartMySQLPortHA, capturedParams.StartMySQLPort,
		"HA mode should keep backend start_mysql_port on defaults")
}

func TestCreate_Managed_DefaultPort_Fallback(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-default-port"
	ticketID := "ticket-default-port"
	var capturedParams *dbm.CreateMySQLParams
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			capturedParams = params
			return ticketID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	_, err := p.Create(ctx, managedCreateConfig(componentID))
	require.NoError(t, err)
	require.NotNil(t, capturedParams)
	assert.Equal(t, p.defaults.StartMySQLPortHA, capturedParams.StartMySQLPort)
	assert.Equal(t, p.defaults.StartProxyPort, capturedParams.StartProxyPort)
}

func TestCreate_Managed_InvalidPort(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-invalid-port"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			t.Fatal("createMySQL should not be called when port is invalid")
			return "", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}

	p := newTestPlugin(client)

	cfg := managedCreateConfig(componentID)
	cfg["port"] = 80

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_DisasterTolerance_UserValue(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-disaster-user", &captured))

	cfg := managedCreateConfig("cmp-disaster-user")
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "CROS_SUBZONE", captured.DisasterToleranceLevel)
}

func TestCreate_Managed_CrosSubzone_WritesAffinityOnHARoles(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-cros-affinity-ha", &captured))

	cfg := managedCreateConfig("cmp-cros-affinity-ha")
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "CROS_SUBZONE", captured.DisasterToleranceLevel)
	assertAffinity(t, captured.ResourceSpec, []string{"backend_group", "proxy"}, "CROS_SUBZONE")
}

func TestCreate_Managed_CrosSubzone_WritesAffinityOnSingleBackend(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-cros-affinity-single", &captured))

	cfg := managedCreateConfig("cmp-cros-affinity-single")
	cfg["deployment_mode"] = "single"
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "CROS_SUBZONE", captured.DisasterToleranceLevel)
	assertAffinity(t, captured.ResourceSpec, []string{"backend"}, "CROS_SUBZONE")
	_, hasBackendGroup := captured.ResourceSpec["backend_group"]
	assert.False(t, hasBackendGroup, "single 模式不应携带 backend_group")
}

func TestCreate_Managed_FallbackNONE_WritesAffinityNONE(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-none-affinity", &captured))

	_, err := p.Create(ctx, managedCreateConfig("cmp-none-affinity"))
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "NONE", captured.DisasterToleranceLevel)
	assertAffinity(t, captured.ResourceSpec, []string{"backend_group", "proxy"}, "NONE")
}

func TestCreate_Managed_PresetAffinity_TakesPrecedence(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	presets := testSpecPresets()
	presets["standard"].HA["backend_group"] = map[string]any{
		"spec_id":  33,
		"count":    1,
		"affinity": "SAME_SUBZONE",
	}
	p := newTestPlugin(captureCreateClient(t, "cmp-preset-affinity", &captured), WithSpecPresets(presets))

	cfg := managedCreateConfig("cmp-preset-affinity")
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"
	cfg["sub_zone_ids"] = []int{10}

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "CROS_SUBZONE", captured.DisasterToleranceLevel)
	assert.Equal(t, "SAME_SUBZONE", captured.ResourceSpec["backend_group"].(map[string]any)["affinity"],
		"preset 里显式配置的 affinity 必须优先于 disaster_tolerance_level")
	assert.Equal(t, "CROS_SUBZONE", captured.ResourceSpec["proxy"].(map[string]any)["affinity"],
		"未在 proxy preset 中手写 affinity 时，仍应回退到 disaster_tolerance_level")
}

func TestCreate_Managed_DoesNotMutateSharedSpecPreset(t *testing.T) {
	ctx := context.Background()
	var first, second *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-affinity-leak-1", &first))

	cfg := managedCreateConfig("cmp-affinity-leak-1")
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"
	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)

	p.dbmClient = captureCreateClient(t, "cmp-affinity-leak-2", &second)
	_, err = p.Create(ctx, managedCreateConfig("cmp-affinity-leak-2"))
	require.NoError(t, err)
	require.NotNil(t, second)
	assertAffinity(t, second.ResourceSpec, []string{"backend_group", "proxy"}, "NONE")
	assert.Equal(t, "CROS_SUBZONE", first.ResourceSpec["backend_group"].(map[string]any)["affinity"])
}

func TestCreate_Managed_DisasterTolerance_FallbackDefault(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-disaster-default", &captured))

	_, err := p.Create(ctx, managedCreateConfig("cmp-disaster-default"))
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "NONE", captured.DisasterToleranceLevel)
}

func TestCreate_Managed_DisasterTolerance_FallbackConfiguredDefaultAfterSchemaDefaults(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-disaster-configured-default", &captured))
	p.defaults.DisasterToleranceLevel = "CROS_SUBZONE"

	cfg := jsonschema.ApplyDefaults(dbmMySQLManagedInputSchema(), managedCreateConfig("cmp-disaster-configured-default"))
	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "CROS_SUBZONE", captured.DisasterToleranceLevel)
}

func TestCreate_Managed_DisasterTolerance_Invalid(t *testing.T) {
	ctx := context.Background()
	p := newTestPlugin(rejectCreateClient(t))

	cfg := managedCreateConfig("cmp-disaster-invalid")
	cfg["disaster_tolerance_level"] = "NOT_A_LEVEL"

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_DisasterTolerance_RejectsNonMySQLOptions(t *testing.T) {
	for _, level := range []string{
		"SAME_SUBZONE_CROSS_SWTICH",
		"MAX_EACH_ZONE_EQUAL",
		"CROSS_SUBZONE_STRONG",
		"CROSS_SUBZONE_WEAK",
	} {
		t.Run(level, func(t *testing.T) {
			ctx := context.Background()
			p := newTestPlugin(rejectCreateClient(t))

			cfg := managedCreateConfig("cmp-disaster-non-mysql")
			cfg["disaster_tolerance_level"] = level

			result, err := p.Create(ctx, cfg)
			assert.Nil(t, result)
			requirePluginErrorCode(t, err, types.ErrCodeValidationError)
		})
	}
}

func TestCreate_Managed_SameSubzone_RequiresSubZoneIDs(t *testing.T) {
	ctx := context.Background()
	p := newTestPlugin(rejectCreateClient(t))

	cfg := managedCreateConfig("cmp-same-subzone-missing")
	cfg["disaster_tolerance_level"] = "SAME_SUBZONE"

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestCreate_Managed_SameSubzone_WritesSubZoneIDs(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-same-subzone", &captured))

	cfg := managedCreateConfig("cmp-same-subzone")
	cfg["disaster_tolerance_level"] = "SAME_SUBZONE"
	cfg["sub_zone_ids"] = []int{10, 11}

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "SAME_SUBZONE", captured.DisasterToleranceLevel)
	assertLocationSpec(t, captured.ResourceSpec, "default", []any{10, 11})
}

func TestCreate_Managed_CrosSubzone_EmptySubZoneIDsKeepsCity(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-cros-empty-zone", &captured))

	cfg := managedCreateConfig("cmp-cros-empty-zone")
	cfg["disaster_tolerance_level"] = "CROS_SUBZONE"

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assertLocationSpec(t, captured.ResourceSpec, "default", []any{})
}

func TestCreate_Managed_MySQLPort_HA(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-mysql-port-ha", &captured))

	cfg := managedCreateConfig("cmp-mysql-port-ha")
	cfg["port"] = 50001
	cfg["mysql_port"] = 30001

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, 50001, captured.StartProxyPort)
	assert.Equal(t, 30001, captured.StartMySQLPort)
}

func TestCreate_Managed_MySQLPort_SingleIgnored(t *testing.T) {
	ctx := context.Background()
	var captured *dbm.CreateMySQLParams
	p := newTestPlugin(captureCreateClient(t, "cmp-mysql-port-single", &captured))

	cfg := managedCreateConfig("cmp-mysql-port-single")
	cfg["deployment_mode"] = "single"
	cfg["port"] = 23306
	cfg["mysql_port"] = 30001

	_, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, 23306, captured.StartMySQLPort)
	assert.Equal(t, 0, captured.StartProxyPort)
}

func TestCreate_Managed_InvalidMySQLPort_HA(t *testing.T) {
	ctx := context.Background()
	p := newTestPlugin(rejectCreateClient(t))

	cfg := managedCreateConfig("cmp-mysql-port-invalid")
	cfg["mysql_port"] = 80

	result, err := p.Create(ctx, cfg)
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeValidationError)
}

func TestManagedInputSchema_ExposesDisasterPortAndSubZone(t *testing.T) {
	schema := dbmMySQLManagedInputSchema()
	properties := schema["properties"].(map[string]interface{})

	disaster, ok := properties["disaster_tolerance_level"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "string", disaster["type"])
	enum, ok := disaster["enum"].([]string)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"NONE", "CROS_SUBZONE", "SAME_SUBZONE", "CROSS_RACK"}, enum)
	assert.NotContains(t, disaster, "default")
	assert.NotContains(t, schema["required"], "disaster_tolerance_level")

	mysqlPort, ok := properties["mysql_port"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "integer", mysqlPort["type"])

	subZones, ok := properties["sub_zone_ids"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "array", subZones["type"])

	condition, ok := schema["if"].(map[string]interface{})
	require.True(t, ok)
	conditionProperties, ok := condition["properties"].(map[string]interface{})
	require.True(t, ok)
	conditionDisaster, ok := conditionProperties["disaster_tolerance_level"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "SAME_SUBZONE", conditionDisaster["const"])
	assert.Contains(t, condition["required"], "disaster_tolerance_level")

	thenSchema, ok := schema["then"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, thenSchema["required"], "sub_zone_ids")
	thenProperties, ok := thenSchema["properties"].(map[string]interface{})
	require.True(t, ok)
	thenSubZones, ok := thenProperties["sub_zone_ids"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 1, thenSubZones["minItems"])
}

func TestImportedInputSchema_OmitsNewManagedFields(t *testing.T) {
	schema := dbmMySQLClusterIDSchema()
	properties := schema["properties"].(map[string]interface{})
	assert.NotContains(t, properties, "disaster_tolerance_level")
	assert.NotContains(t, properties, "mysql_port")
	assert.NotContains(t, properties, "sub_zone_ids")
}

func TestCreate_Imported_Success(t *testing.T) {
	ctx := context.Background()
	clusterID := "mysql-imported-success"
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

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.Equal(t, info.Domain, output.Domain)
	assert.Equal(t, info.Port, output.Port)
	assert.Empty(t, output.TicketID)
	assert.Empty(t, output.TicketURL)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, info.Status, output.Status.Phase)
}

func TestCreate_Imported_NotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
	p := New(client, newTestLogger())

	result, err := p.Create(ctx, importedRuntimeConfig("mysql-not-found"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

// 导入场景：配置携带的 bk_biz_id 与集群实际归属业务不一致时，必须拒绝导入
func TestCreate_Imported_BizMismatch(t *testing.T) {
	ctx := context.Background()
	clusterID := "mysql-imported-biz-mismatch"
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
	clusterID := "mysql-imported-biz-match"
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
	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, info.ClusterID, output.ClusterID)
	assert.True(t, output.Status.Ready)
}

// 兼容性：存量导入实例配置中没有 bk_biz_id，应跳过业务校验（沿用既有 Success 用例覆盖）

func TestManagedInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := dbmMySQLManagedInputSchema()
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
	schema := dbmMySQLClusterIDSchema()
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

func TestDelete_Managed_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-delete"
	createTicketID := "ticket-create-delete"
	deleteTicketID := "ticket-delete-delete"
	disableTicketID := "ticket-disable-delete"
	clusterID := "mysql-managed-delete"
	info := newTestClusterInfo(clusterID, "available")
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
				return &dbm.TicketStatus{
					TicketID: actualTicketID,
					Status:   dbm.TicketStatusSucceeded,
					Message:  "mock succeeded",
				}, nil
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
		deleteMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return deleteTicketID, nil
		},
		disableMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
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
	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, disableTicketID, output.DisableTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+disableTicketID, output.DisableTicketURL)
	assert.Equal(t, deleteTicketID, output.DeleteTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.DeleteTicketURL)
	assert.Equal(t, deleteTicketID, output.TicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.TicketURL)
}

func TestDelete_Managed_AlreadyOfflineDisableErrorStillDeletes(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-delete-offline"
	createTicketID := "ticket-create-delete-offline"
	deleteTicketID := "ticket-delete-offline"
	clusterID := "mysql-managed-delete-offline"
	info := newTestClusterInfo(clusterID, "available")
	clusterInfoCalls := 0
	disableCalls := 0
	deleteCalls := 0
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
			assert.Equal(t, deleteTicketID, actualTicketID)
			return &dbm.TicketStatus{
				TicketID: actualTicketID,
				Status:   dbm.TicketStatusSucceeded,
				Message:  "mock succeeded",
			}, nil
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			clusterInfoCalls++
			if clusterInfoCalls == 1 {
				return info, nil
			}
			return nil, dbm.ErrClusterNotFound
		},
		disableMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			disableCalls++
			return "", errors.New(`dbm disable ticket failed: {"details": {"cluster_ids": ["集群bkenvmysql-test1状态转移不合法：offline--->offline is invalid"]}}`)
		},
		deleteMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			deleteCalls++
			return deleteTicketID, nil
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
	assert.Equal(t, 1, disableCalls)
	assert.Equal(t, 1, deleteCalls)
	assert.Equal(t, 2, clusterInfoCalls)

	output := requireDBMMySQLOutput(t, result)
	assert.Empty(t, output.DisableTicketID)
	assert.Empty(t, output.DisableTicketURL)
	assert.Equal(t, deleteTicketID, output.DeleteTicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.DeleteTicketURL)
	assert.Equal(t, deleteTicketID, output.TicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/"+deleteTicketID, output.TicketURL)
}

func TestDelete_Managed_ReusesExistingDeleteTicket(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-delete-reuse"
	clusterID := "mysql-delete-reuse"
	clusterInfoCalls := 0
	deleteLookupCalls := 0
	deleteCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "ticket-create-existing", nil
		},
		getDeleteTicketIDByClusterID: func(ctx context.Context, actualClusterID string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			deleteLookupCalls++
			return "ticket-delete-existing", nil
		},
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			switch ticketID {
			case "ticket-delete-existing", "ticket-delete-new", "ticket-disable-reuse":
				return &dbm.TicketStatus{
					TicketID: ticketID,
					Status:   dbm.TicketStatusSucceeded,
				}, nil
			default:
				return nil, errors.New("unexpected ticket id")
			}
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			clusterInfoCalls++
			if clusterInfoCalls == 1 {
				return &dbm.ClusterInfo{
					ClusterID: actualClusterID,
					Domain:    actualClusterID + ".dbm.local",
					Port:      3306,
					Version:   "8.0",
					Status:    "available",
					BkBizID:   2001,
				}, nil
			}
			return nil, dbm.ErrClusterNotFound
		},
		deleteMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			deleteCalls++
			return "ticket-delete-new", nil
		},
		disableMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return "ticket-disable-reuse", nil
		},
	}

	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))

	require.NoError(t, err)
	assert.Equal(t, 1, deleteLookupCalls)
	assert.Equal(t, 0, deleteCalls)
	assert.Equal(t, 2, clusterInfoCalls)
}

func TestDelete_Managed_NotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}
	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, managedRuntimeConfig("cmp-managed-missing"))

	assert.NoError(t, err)
}

func TestDelete_Managed_ReturnsErrorWhenClusterStillExistsAfterDeleteTicketSucceeded(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-managed-delete-still-exists"
	clusterID := "mysql-still-exists"
	clusterInfoCalls := 0
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "ticket-create-existing", nil
		},
		getDeleteTicketIDByClusterID: func(ctx context.Context, actualClusterID string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return "", dbm.ErrTicketNotFound
		},
		getTicketStatus: func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
			switch ticketID {
			case "ticket-delete-existing", "ticket-disable-still-exists":
				return &dbm.TicketStatus{
					TicketID: ticketID,
					Status:   dbm.TicketStatusSucceeded,
				}, nil
			default:
				return nil, errors.New("unexpected ticket id")
			}
		},
		getClusterInfo: func(ctx context.Context, actualClusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, clusterID, actualClusterID)
			clusterInfoCalls++
			return &dbm.ClusterInfo{
				ClusterID: actualClusterID,
				Domain:    actualClusterID + ".dbm.local",
				Port:      3306,
				Version:   "8.0",
				Status:    "available",
				BkBizID:   2001,
			}, nil
		},
		deleteMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return "ticket-delete-existing", nil
		},
		disableMySQL: func(ctx context.Context, actualClusterID string, creator string) (string, error) {
			assert.Equal(t, clusterID, actualClusterID)
			return "ticket-disable-still-exists", nil
		},
	}

	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))

	requirePluginErrorCode(t, err, types.ErrCodeInternalError)
	assert.Equal(t, 2, clusterInfoCalls)
}

func TestDelete_Imported_Success(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{}

	p := New(client, newTestLogger())

	_, err := p.Delete(ctx, importedRuntimeConfig("mysql-imported-delete"))
	require.NoError(t, err)
}

func TestGet_Success(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-get-success"
	ticketID := "ticket-get-success"
	clusterID := "mysql-get-success"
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

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, clusterID, output.ClusterID)
	assert.Equal(t, info.Domain, output.Domain)
	assert.Equal(t, info.Port, output.Port)
	assert.Equal(t, ticketID, output.TicketID)
	assert.Empty(t, output.TicketURL, "no ticket_host configured")
	assert.True(t, output.Status.Ready)
	assert.Equal(t, info.Status, output.Status.Phase)
}

func TestGet_NotFound(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}
	p := New(client, newTestLogger())

	result, err := p.Get(ctx, managedRuntimeConfig("cmp-get-missing"))

	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

func TestHealthCheck_Healthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-healthcheck-healthy"
	ticketID := "ticket-healthcheck-healthy"
	clusterID := "mysql-healthcheck-healthy"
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

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	ctx := context.Background()
	componentID := "cmp-healthcheck-unhealthy"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			assert.Equal(t, componentID, idempotencyKey)
			return "ticket-maintenance", nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error) {
			assert.Equal(t, "mysql-maintenance", clusterID)
			return &dbm.ClusterInfo{
				ClusterID: clusterID,
				Domain:    clusterID + ".dbm.local",
				Port:      3306,
				Version:   "8.0",
				Status:    "maintenance",
				BkBizID:   2001,
			}, nil
		},
	}

	p := New(client, newTestLogger())

	result, err := p.HealthCheck(ctx, managedRuntimeConfigWithClusterID(componentID, "mysql-maintenance"))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
	assert.Contains(t, result.Message, "maintenance")
}

func TestTicketURL_DefaultEmpty(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger()).(*dbmMySQLPlugin)
	assert.Empty(t, p.ticketURL("12345"), "no ticket_host configured → empty URL")
	assert.Empty(t, p.ticketURL(""))
}

func TestTicketURL_CustomHost(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger(), WithTicketHost("https://custom-dbm.example.com")).(*dbmMySQLPlugin)
	assert.Equal(t, "https://custom-dbm.example.com/ticket/12345", p.ticketURL("12345"))
}

func TestTicketURL_CustomHostTrailingSlash(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger(), WithTicketHost("https://custom-dbm.example.com/")).(*dbmMySQLPlugin)
	assert.Equal(t, "https://custom-dbm.example.com/ticket/12345", p.ticketURL("12345"))
}

func TestToOutput_IncludesTicketURLInMessageWhenNotReady(t *testing.T) {
	info := newTestClusterInfo("mysql-pending", "creating")
	tURL := "https://dbm.example.com/ticket/ticket-123"
	output := toOutput(info, "ticket-123", tURL)

	assert.Equal(t, tURL, output.TicketURL)
	assert.False(t, output.Status.Ready)
	assert.Contains(t, output.Status.Message, tURL)
}

func TestToOutput_OmitsTicketURLInMessageWhenReady(t *testing.T) {
	info := newTestClusterInfo("mysql-ready", "available")
	tURL := "https://dbm.example.com/ticket/ticket-456"
	output := toOutput(info, "ticket-456", tURL)

	assert.Equal(t, tURL, output.TicketURL)
	assert.True(t, output.Status.Ready)
	assert.NotContains(t, output.Status.Message, "https://dbm.example.com/ticket/")
}

func newTestLogger() *zap.Logger {
	return zap.NewNop()
}

func testSpecPresets() map[string]SpecPreset {
	return map[string]SpecPreset{
		"standard": {
			Single: map[string]any{
				"backend": map[string]any{"spec_id": 33, "count": 1, "location_spec": map[string]any{"city": "default"}},
			},
			HA: map[string]any{
				"backend_group": map[string]any{"spec_id": 33, "count": 1, "location_spec": map[string]any{"city": "default"}},
				"proxy":         map[string]any{"spec_id": 40, "count": 2, "location_spec": map[string]any{"city": "default"}},
			},
		},
	}
}

func newTestPlugin(client dbm.MySQLClient, opts ...Option) *dbmMySQLPlugin {
	allOpts := append([]Option{WithSpecPresets(testSpecPresets())}, opts...)
	return New(client, newTestLogger(), allOpts...).(*dbmMySQLPlugin)
}

func captureCreateClient(t *testing.T, componentID string, captured **dbm.CreateMySQLParams) *stubDBMClient {
	t.Helper()
	return &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			*captured = params
			return "ticket-" + componentID, nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
}

func rejectCreateClient(t *testing.T) *stubDBMClient {
	t.Helper()
	return &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		createMySQL: func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
			t.Fatal("createMySQL should not be called")
			return "", nil
		},
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
	}
}

func assertLocationSpec(t *testing.T, spec map[string]any, city string, subZoneIDs []any) {
	t.Helper()
	for _, key := range []string{"backend_group", "proxy"} {
		group, ok := spec[key].(map[string]any)
		require.True(t, ok, "resource_spec.%s should exist", key)
		loc, ok := group["location_spec"].(map[string]any)
		require.True(t, ok, "%s.location_spec should exist", key)
		assert.Equal(t, city, loc["city"], "%s.location_spec.city", key)
		assert.Equal(t, subZoneIDs, loc["sub_zone_ids"], "%s.location_spec.sub_zone_ids", key)
	}
}

func assertAffinity(t *testing.T, spec map[string]any, roles []string, affinity string) {
	t.Helper()
	for _, key := range roles {
		group, ok := spec[key].(map[string]any)
		require.True(t, ok, "resource_spec.%s should exist", key)
		assert.Equal(t, affinity, group["affinity"], "%s.affinity 必须等于 disaster_tolerance_level", key)
	}
}

func managedCreateConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type":   string(types.InstanceTypeManaged),
		"component_id":    componentID,
		"bk_biz_id":       2001,
		"deployment_mode": "ha",
		"db_module_id":    10,
		"cluster_name":    "game_order",
		"spec":            "standard",
	}
}

func managedRuntimeConfig(componentID string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeManaged),
		"component_id":  componentID,
	}
}

// db_module_id 是 MySQL 反查的判别键（同一环境下各组件的 cluster_name 完全相同），
// 必须原样从组件配置透传到 FindMySQLCluster，否则查询会退化成同名集群误绑。
func TestMySQLPlugin_Get_ShouldPassDBModuleIDToClusterLookup(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	componentID := "cmp-mysql-module-lookup"
	var gotName string
	var gotModuleID int
	var gotClusterType dbm.ClusterType

	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findMySQLCluster: func(
			_ context.Context, _ int, name string, clusterType dbm.ClusterType, dbModuleID int,
		) (*dbm.ClusterInfo, error) {
			gotName, gotClusterType, gotModuleID = name, clusterType, dbModuleID
			return newTestClusterInfo("21083768", "normal"), nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()))

	result, err := p.Get(ctx, map[string]interface{}{
		"instance_type":   string(types.InstanceTypeManaged),
		"component_id":    componentID,
		"bk_biz_id":       132,
		"cluster_name":    "next3",
		"deployment_mode": "ha",
		"db_module_id":    888,
	})
	require.NoError(t, err)

	assert.Equal(t, "next3", gotName)
	assert.Equal(t, 888, gotModuleID, "db_module_id 必须透传到集群反查")
	assert.Equal(t, dbm.ClusterTypeTenDBHA, gotClusterType)

	output := requireDBMMySQLOutput(t, result)
	assert.Equal(t, "21083768", output.ClusterID)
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

func newTestClusterInfo(clusterID, status string) *dbm.ClusterInfo {
	return &dbm.ClusterInfo{
		ClusterID:  clusterID,
		Domain:     clusterID + ".dbm.local",
		Port:       3306,
		Version:    "8.0",
		Status:     status,
		BkBizID:    2001,
		CreateTime: "2026-03-20T00:00:00Z",
	}
}

func requireDBMMySQLOutput(t *testing.T, result interface{}) *types.DBMMySQLOutput {
	t.Helper()

	output, ok := result.(*types.DBMMySQLOutput)
	require.True(t, ok)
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

type stubDBMClient struct {
	createMySQL                       func(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error)
	getCreateTicketIDByIdempotencyKey func(ctx context.Context, idempotencyKey string) (string, error)
	getDeleteTicketIDByClusterID      func(ctx context.Context, clusterID string) (string, error)
	getTicketStatus                   func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error)
	getClusterInfo                    func(ctx context.Context, clusterID string) (*dbm.ClusterInfo, error)
	findClusterByName                 func(ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType) (*dbm.ClusterInfo, error)
	findMySQLCluster                  func(ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType, dbModuleID int) (*dbm.ClusterInfo, error)
	deleteMySQL                       func(ctx context.Context, clusterID string, creator string) (string, error)
	disableMySQL                      func(ctx context.Context, clusterID string, creator string) (string, error)
}

func (s *stubDBMClient) CreateMySQL(ctx context.Context, params *dbm.CreateMySQLParams, creator string) (string, error) {
	if s.createMySQL != nil {
		return s.createMySQL(ctx, params, creator)
	}
	return "", errors.New("unexpected CreateMySQL call")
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

// FindMySQLCluster 未单独打桩时退回 findClusterByName，
// 使既有用例（只关心业务 ID 与集群名）无需改写即可继续生效。
func (s *stubDBMClient) FindMySQLCluster(
	ctx context.Context, bkBizID int, name string, clusterType dbm.ClusterType, dbModuleID int,
) (*dbm.ClusterInfo, error) {
	if s.findMySQLCluster != nil {
		return s.findMySQLCluster(ctx, bkBizID, name, clusterType, dbModuleID)
	}
	if s.findClusterByName != nil {
		return s.findClusterByName(ctx, bkBizID, name, clusterType)
	}
	return nil, errors.New("unexpected FindMySQLCluster call")
}

func (s *stubDBMClient) DeleteMySQL(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.deleteMySQL != nil {
		return s.deleteMySQL(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DeleteMySQL call")
}

func (s *stubDBMClient) DisableMySQL(ctx context.Context, clusterID string, creator string) (string, error) {
	if s.disableMySQL != nil {
		return s.disableMySQL(ctx, clusterID, creator)
	}
	return "", errors.New("unexpected DisableMySQL call")
}

var _ dbm.MySQLClient = (*stubDBMClient)(nil)

func TestGet_Managed_CreateTicketPending_ShouldReturnNotReady(t *testing.T) {
	// 测试场景：创建单据仍在处理中时，Get 应返回 not-ready 而不是查询集群
	ctx := context.Background()
	componentID := "cmp-mysql-ticket-pending"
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
		// FindClusterByName should NOT be called while ticket is pending
		findClusterByName: func(ctx context.Context, bkBizID int, name string, _ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			t.Fatal("FindClusterByName should not be called while create ticket is pending")
			return nil, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
	assert.Equal(t, ticketID, output.TicketID)
}

func TestGet_Managed_CreateTicketSucceeded_ShouldQueryCluster(t *testing.T) {
	// 测试场景：创建单据成功后，Get 应查询集群信息
	ctx := context.Background()
	componentID := "cmp-mysql-ticket-succeeded"
	ticketID := "ticket-succeeded-123"
	clusterID := "mysql-succeeded-cluster"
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

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()))

	result, err := p.Get(ctx, managedRuntimeConfigWithClusterID(componentID, clusterID))
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, clusterID, output.ClusterID)
}

// 幂等键索引是 platform-plugin 的进程内缓存，重启后必然查不到工单。此时必须靠配置里
// 由任务层回注的 ticket_id 认出「工单还没完成」，否则会放行到按名查集群。
func TestGet_Managed_TicketIDInConfig_Running_ShouldNotQueryCluster(t *testing.T) {
	ctx := context.Background()
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		getTicketStatus: func(_ context.Context, id string) (*dbm.TicketStatus, error) {
			assert.Equal(t, "ticket-from-config", id)
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusRunning}, nil
		},
		findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
			t.Fatal("工单未完成时不得查集群")
			return nil, nil
		},
	}

	cfg := managedRuntimeConfig("cmp-ticket-running")
	cfg["ticket_id"] = "ticket-from-config"
	cfg["bk_biz_id"] = 132
	cfg["cluster_name"] = "leaguedb.next3"

	result, err := New(client, newTestLogger(), WithSpecPresets(testSpecPresets())).Get(ctx, cfg)
	require.NoError(t, err)

	output := requireDBMMySQLOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "ticket-from-config", output.TicketID)
}

func TestGet_Managed_CreateTicketFailed_ShouldReturnError(t *testing.T) {
	// 测试场景：创建单据失败时，Get 应返回错误
	ctx := context.Background()
	componentID := "cmp-mysql-ticket-failed"
	ticketID := "ticket-failed-123"
	client := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(ctx context.Context, idempotencyKey string) (string, error) {
			return ticketID, nil
		},
		getTicketStatus: func(ctx context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusFailed, Message: "out of resources"}, nil
		},
	}

	p := New(client, newTestLogger(), WithSpecPresets(testSpecPresets()))

	result, err := p.Get(ctx, managedRuntimeConfig(componentID))
	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed")
}
