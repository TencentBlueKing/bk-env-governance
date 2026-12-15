package esdbm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestCreate_CustomSpec(t *testing.T) {
	t.Parallel()

	var captured *dbm.CreateESParams
	client := &stubDBMClient{
		getCreateTicketID: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return nil, dbm.ErrClusterNotFound
		},
		createES: func(_ context.Context, params *dbm.CreateESParams, _ string) (string, error) {
			captured = params
			return "8001", nil
		},
	}
	p := New(client, zap.NewNop(), WithDefaults(Defaults{HTTPPort: 9200, IPSource: "resource_pool"}))

	result, err := p.Create(context.Background(), map[string]interface{}{
		"component_id":   "component-es-1",
		"bk_biz_id":      3,
		"db_app_abbr":    "app",
		"cluster_name":   "es-test",
		"remark":         "自动化测试备注",
		"spec":           "__custom__",
		"master_spec_id": 4001,
		"master_count":   3,
		"hot_spec_id":    4002,
		"hot_count":      1,
		"city_code":      "sz",
	})
	require.NoError(t, err)
	output := result.(*types.DBMESOutput)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "8001", output.TicketID)
	require.NotNil(t, captured)
	assert.Equal(t, dbm.TicketTypeESApply, captured.TicketType)
	assert.Equal(t, "7.14.2", captured.DBVersion)
	assert.Equal(t, 9200, captured.HTTPPort)
	assert.Equal(t, "component-es-1", captured.IdempotencyKey)
	assert.Equal(t, "sz", captured.CityCode)
	assert.Equal(t, "自动化测试备注", captured.Remark)
	assert.Contains(t, captured.ResourceSpec, "master")
	assert.Contains(t, captured.ResourceSpec, "hot")
	assert.Equal(t, "自动化测试备注", output.Remark)
}

func TestCreate_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config map[string]interface{}
		field  string
	}{
		{
			name: "missing component_id",
			config: map[string]interface{}{
				"bk_biz_id": 3, "db_app_abbr": "app", "cluster_name": "es", "spec": "__custom__",
			},
			field: "component_id",
		},
		{
			name: "missing bk_biz_id",
			config: map[string]interface{}{
				"component_id": "c1", "db_app_abbr": "app", "cluster_name": "es", "spec": "__custom__",
			},
			field: "bk_biz_id",
		},
		{
			name: "missing cluster_name",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "db_app_abbr": "app", "spec": "__custom__",
			},
			field: "cluster_name",
		},
		{
			name: "missing db_app_abbr",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "cluster_name": "es", "spec": "__custom__",
			},
			field: "db_app_abbr",
		},
		{
			name: "unsupported version",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "db_app_abbr": "app", "cluster_name": "es",
				"db_version": "6.8.0", "spec": "__custom__", "master_spec_id": 1, "master_count": 3,
				"hot_spec_id": 2, "hot_count": 1,
			},
			field: "db_version",
		},
		{
			name: "master count too small",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "db_app_abbr": "app", "cluster_name": "es",
				"spec": "__custom__", "master_spec_id": 1, "master_count": 2,
				"hot_spec_id": 2, "hot_count": 1,
			},
			field: "master",
		},
		{
			name: "no data role",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "db_app_abbr": "app", "cluster_name": "es",
				"spec": "__custom__", "master_spec_id": 1, "master_count": 3,
			},
			field: "hot",
		},
		{
			name: "missing spec id",
			config: map[string]interface{}{
				"component_id": "c1", "bk_biz_id": 3, "db_app_abbr": "app", "cluster_name": "es",
				"spec": "__custom__", "master_count": 3, "hot_spec_id": 2, "hot_count": 1,
			},
			field: "master_spec_id",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := New(&stubDBMClient{}, zap.NewNop())
			_, err := p.Create(context.Background(), tt.config)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.field)
		})
	}
}

func TestCreate_OptionalRemark(t *testing.T) {
	t.Parallel()

	var captured *dbm.CreateESParams
	client := &stubDBMClient{
		createES: func(_ context.Context, params *dbm.CreateESParams, _ string) (string, error) {
			captured = params
			return "8004", nil
		},
	}
	p := New(client, zap.NewNop(), WithSpecPresets(validPresets()))
	config := validPresetConfig()
	delete(config, "remark")

	result, err := p.Create(context.Background(), config)

	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Empty(t, captured.Remark)
	assert.Empty(t, result.(*types.DBMESOutput).Remark)
}

func TestCreate_PresetSpecIgnoresCustomFields(t *testing.T) {
	t.Parallel()

	var captured *dbm.CreateESParams
	client := &stubDBMClient{
		createES: func(_ context.Context, params *dbm.CreateESParams, _ string) (string, error) {
			captured = params
			return "8003", nil
		},
	}
	p := New(client, zap.NewNop(), WithSpecPresets(validPresets()))

	config := validPresetConfig()
	config["master_spec_id"] = 9001
	config["master_count"] = 5
	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	require.NotNil(t, captured)
	master, ok := captured.ResourceSpec["master"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 4001, master["spec_id"])
	assert.Equal(t, 3, master["count"])
	assert.Equal(t, map[string]any{"city": "", "sub_zone_ids": []any{}}, master["location_spec"])
	assert.Equal(t, "es-test", captured.ClusterAlias)
	assert.Equal(t, 9200, captured.HTTPPort)
	assert.Equal(t, dbm.IPSource("resource_pool"), captured.IPSource)
}

func TestCreate_PresetSpecRequiresPresets(t *testing.T) {
	t.Parallel()

	p := New(&stubDBMClient{}, zap.NewNop())
	_, err := p.Create(context.Background(), validPresetConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no es spec_presets configured")
}

func TestCreate_UnknownSpecName(t *testing.T) {
	t.Parallel()

	p := New(&stubDBMClient{}, zap.NewNop(), WithSpecPresets(validPresets()))
	config := validPresetConfig()
	config["spec"] = "gold"
	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown spec "gold"`)
	assert.Contains(t, err.Error(), "standard")
}

func TestCreate_RecoversExistingClusterByName(t *testing.T) {
	t.Parallel()

	client := &stubDBMClient{
		findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
			return &dbm.ClusterInfo{ClusterID: "901", Domain: "es.example", Status: "online"}, nil
		},
	}
	p := New(client, zap.NewNop(), WithSpecPresets(validPresets()))

	result, err := p.Create(context.Background(), validPresetConfig())
	require.NoError(t, err)
	output := result.(*types.DBMESOutput)
	assert.Equal(t, "901", output.ClusterID)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, 0, client.createESCalls)
}

func TestCreate_UsesExistingTicket(t *testing.T) {
	t.Parallel()

	client := &stubDBMClient{
		getCreateTicketID: func(context.Context, string) (string, error) { return "8002", nil },
	}
	p := New(client, zap.NewNop(), WithSpecPresets(validPresets()))
	result, err := p.Create(context.Background(), validPresetConfig())
	require.NoError(t, err)
	assert.Equal(t, "8002", result.(*types.DBMESOutput).TicketID)
	assert.Equal(t, 0, client.createESCalls)
}

func TestDelete_OnlineDisablesBeforeDestroy(t *testing.T) {
	t.Parallel()

	calls := []string{}
	clusterLookups := 0
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			clusterLookups++
			if clusterLookups > 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return &dbm.ClusterInfo{ClusterID: "901", Status: "online"}, nil
		},
		disableES: func(context.Context, string, string) (string, error) {
			calls = append(calls, "disable")
			return "8101", nil
		},
		deleteES: func(context.Context, string, string) (string, error) {
			calls = append(calls, "delete")
			return "8102", nil
		},
	}
	p := New(client, zap.NewNop(), WithPollInterval(time.Millisecond), WithPollTimeout(time.Second))

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"disable", "delete"}, calls)
	output := result.(*types.DBMESOutput)
	assert.Equal(t, "deleted", output.Status.Phase)
	assert.Equal(t, "8101", output.DisableTicketID)
	assert.Equal(t, "8102", output.DeleteTicketID)
}

func TestDelete_OfflineSkipsDisable(t *testing.T) {
	t.Parallel()

	calls := []string{}
	clusterLookups := 0
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			clusterLookups++
			if clusterLookups > 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return &dbm.ClusterInfo{ClusterID: "901", Status: "offline"}, nil
		},
		disableES: func(context.Context, string, string) (string, error) {
			calls = append(calls, "disable")
			return "8101", nil
		},
		deleteES: func(context.Context, string, string) (string, error) {
			calls = append(calls, "delete")
			return "8102", nil
		},
	}
	p := New(client, zap.NewNop(), WithPollInterval(time.Millisecond), WithPollTimeout(time.Second))

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"delete"}, calls)
	output := result.(*types.DBMESOutput)
	assert.Equal(t, "deleted", output.Status.Phase)
	assert.Empty(t, output.DisableTicketID)
}

func TestDelete_TicketFailureReturnsOperationFailed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status string
		client *stubDBMClient
	}{
		{
			name:   "disable ticket rejected",
			status: "online",
			client: &stubDBMClient{
				disableES: func(context.Context, string, string) (string, error) {
					return "", errors.New("dbm rejected disable ticket")
				},
			},
		},
		{
			name:   "destroy ticket rejected",
			status: "offline",
			client: &stubDBMClient{
				deleteES: func(context.Context, string, string) (string, error) {
					return "", errors.New("dbm rejected destroy ticket")
				},
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.client.getClusterInfo = func(context.Context, string) (*dbm.ClusterInfo, error) {
				return &dbm.ClusterInfo{ClusterID: "901", Status: tt.status}, nil
			}
			p := New(tt.client, zap.NewNop(), WithPollInterval(time.Millisecond), WithPollTimeout(time.Second))

			_, err := p.Delete(context.Background(), map[string]interface{}{
				"component_id": "component-es-1",
				"cluster_id":   "901",
			})
			assertPluginErrorCode(t, err, types.ErrCodeOperationFailed)
		})
	}
}

func TestDelete_PollToleratesTransientTicketErrors(t *testing.T) {
	t.Parallel()

	clusterLookups := 0
	statusCalls := 0
	client := &stubDBMClient{
		getClusterInfo: func(context.Context, string) (*dbm.ClusterInfo, error) {
			clusterLookups++
			if clusterLookups > 1 {
				return nil, dbm.ErrClusterNotFound
			}
			return &dbm.ClusterInfo{ClusterID: "901", Status: "offline"}, nil
		},
		deleteES: func(context.Context, string, string) (string, error) { return "8102", nil },
		getTicketStatus: func(_ context.Context, id string) (*dbm.TicketStatus, error) {
			statusCalls++
			if statusCalls == 1 {
				return nil, errors.New("dbm temporarily unavailable")
			}
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
	}
	p := New(client, zap.NewNop(), WithPollInterval(time.Millisecond), WithPollTimeout(5*time.Second))

	result, err := p.Delete(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	require.NoError(t, err)
	assert.Equal(t, "deleted", result.(*types.DBMESOutput).Status.Phase)
	assert.Equal(t, 2, statusCalls)
}

func TestDelete_MissingClusterIsIdempotent(t *testing.T) {
	t.Parallel()

	p := New(&stubDBMClient{}, zap.NewNop())
	result, err := p.Delete(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"bk_biz_id":    3,
		"cluster_name": "missing",
	})
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestGet_UsesESClusterTypeAndHealthCheck(t *testing.T) {
	t.Parallel()

	var clusterType dbm.ClusterType
	client := &stubDBMClient{
		findClusterByName: func(_ context.Context, _ int, _ string, typ dbm.ClusterType) (*dbm.ClusterInfo, error) {
			clusterType = typ
			return &dbm.ClusterInfo{
				ClusterID: "901", Domain: "es.example", Port: 9200, Version: "7.14.2",
				BkBizID: 3, Status: "online",
			}, nil
		},
	}
	p := New(client, zap.NewNop())
	config := map[string]interface{}{
		"component_id": "component-es-1",
		"bk_biz_id":    3,
		"cluster_name": "es-test",
	}

	result, err := p.Get(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, dbm.ClusterTypeES, clusterType)
	assert.True(t, result.(*types.DBMESOutput).Status.Ready)

	health, err := p.HealthCheck(context.Background(), config)
	require.NoError(t, err)
	assert.True(t, health.Healthy)
	assert.Equal(t, "healthy", health.Status)
}

func TestGet_ByClusterID(t *testing.T) {
	t.Parallel()

	client := &stubDBMClient{
		getCreateTicketID: func(context.Context, string) (string, error) { return "8201", nil },
		getClusterInfo: func(_ context.Context, id string) (*dbm.ClusterInfo, error) {
			return &dbm.ClusterInfo{
				ClusterID: id, Domain: "es.example", Port: 9200, Version: "7.14.2",
				BkBizID: 3, CreateTime: "2026-07-29T10:00:00Z", Status: "online",
			}, nil
		},
		findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
			t.Fatal("提供 cluster_id 时不应回退到按名字查询")
			return nil, nil
		},
	}
	p := New(client, zap.NewNop(), WithTicketHost("https://dbm.example.com/"))

	result, err := p.Get(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	require.NoError(t, err)
	output := result.(*types.DBMESOutput)
	assert.Equal(t, "901", output.ClusterID)
	assert.Equal(t, "es.example", output.Domain)
	assert.Equal(t, int32(9200), output.Port)
	assert.Equal(t, "7.14.2", output.Version)
	assert.Equal(t, "8201", output.TicketID)
	assert.Equal(t, "https://dbm.example.com/ticket/8201", output.TicketURL)
	assert.True(t, output.Status.Ready)
}

func TestGet_ClusterNotFound(t *testing.T) {
	t.Parallel()

	p := New(&stubDBMClient{}, zap.NewNop())
	_, err := p.Get(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	assertPluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	t.Parallel()

	client := &stubDBMClient{
		getClusterInfo: func(_ context.Context, id string) (*dbm.ClusterInfo, error) {
			return &dbm.ClusterInfo{ClusterID: id, Domain: "es.example", Status: "offline"}, nil
		},
	}
	p := New(client, zap.NewNop())

	health, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"cluster_id":   "901",
	})
	require.NoError(t, err)
	assert.False(t, health.Healthy)
	assert.Equal(t, "unhealthy", health.Status)
	assert.Equal(t, "offline", health.Details["phase"])
}

func TestGet_CreateTicketPending(t *testing.T) {
	t.Parallel()

	client := &stubDBMClient{
		getCreateTicketID: func(context.Context, string) (string, error) { return "8201", nil },
		getTicketStatus: func(context.Context, string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: "8201", Status: dbm.TicketStatusRunning}, nil
		},
		findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
			t.Fatal("pending 时不应查询集群")
			return nil, nil
		},
	}
	p := New(client, zap.NewNop())
	result, err := p.Get(context.Background(), map[string]interface{}{
		"component_id": "component-es-1",
		"bk_biz_id":    3,
		"cluster_name": "es-test",
	})
	require.NoError(t, err)
	output := result.(*types.DBMESOutput)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "8201", output.TicketID)
}

func assertPluginErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	var pluginErr *types.PluginError
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, code, pluginErr.Code)
}

func validPresets() map[string]SpecPreset {
	return map[string]SpecPreset{
		"standard": {
			Master: map[string]any{"spec_id": 4001, "count": 3},
			Hot:    map[string]any{"spec_id": 4002, "count": 1},
		},
	}
}

func validPresetConfig() map[string]interface{} {
	return map[string]interface{}{
		"component_id": "component-es-1",
		"bk_biz_id":    3,
		"db_app_abbr":  "app",
		"cluster_name": "es-test",
		"remark":       "自动化测试备注",
		"spec":         "standard",
	}
}

type stubDBMClient struct {
	createES          func(context.Context, *dbm.CreateESParams, string) (string, error)
	getCreateTicketID func(context.Context, string) (string, error)
	getDeleteTicketID func(context.Context, string) (string, error)
	getTicketStatus   func(context.Context, string) (*dbm.TicketStatus, error)
	getClusterInfo    func(context.Context, string) (*dbm.ClusterInfo, error)
	findClusterByName func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error)
	deleteES          func(context.Context, string, string) (string, error)
	disableES         func(context.Context, string, string) (string, error)
	createESCalls     int
}

func (s *stubDBMClient) CreateES(ctx context.Context, p *dbm.CreateESParams, creator string) (string, error) {
	s.createESCalls++
	if s.createES != nil {
		return s.createES(ctx, p, creator)
	}
	return "", errors.New("unexpected CreateES call")
}
func (s *stubDBMClient) GetCreateTicketIDByIdempotencyKey(ctx context.Context, key string) (string, error) {
	if s.getCreateTicketID != nil {
		return s.getCreateTicketID(ctx, key)
	}
	return "", dbm.ErrTicketNotFound
}
func (s *stubDBMClient) GetDeleteTicketIDByClusterID(ctx context.Context, id string) (string, error) {
	if s.getDeleteTicketID != nil {
		return s.getDeleteTicketID(ctx, id)
	}
	return "", dbm.ErrTicketNotFound
}
func (s *stubDBMClient) GetTicketStatus(ctx context.Context, id string) (*dbm.TicketStatus, error) {
	if s.getTicketStatus != nil {
		return s.getTicketStatus(ctx, id)
	}
	return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
}
func (s *stubDBMClient) GetClusterInfo(ctx context.Context, id string) (*dbm.ClusterInfo, error) {
	if s.getClusterInfo != nil {
		return s.getClusterInfo(ctx, id)
	}
	return nil, dbm.ErrClusterNotFound
}
func (s *stubDBMClient) FindClusterByName(
	ctx context.Context, biz int, name string, typ dbm.ClusterType,
) (*dbm.ClusterInfo, error) {
	if s.findClusterByName != nil {
		return s.findClusterByName(ctx, biz, name, typ)
	}
	return nil, dbm.ErrClusterNotFound
}
func (s *stubDBMClient) DeleteES(ctx context.Context, id, creator string) (string, error) {
	if s.deleteES != nil {
		return s.deleteES(ctx, id, creator)
	}
	return "", errors.New("unexpected DeleteES call")
}
func (s *stubDBMClient) DisableES(ctx context.Context, id, creator string) (string, error) {
	if s.disableES != nil {
		return s.disableES(ctx, id, creator)
	}
	return "", errors.New("unexpected DisableES call")
}

var _ dbm.ESClient = (*stubDBMClient)(nil)
