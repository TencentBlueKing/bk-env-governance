package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/rainbow"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

type mockCredResolver struct {
	cred *credgrpc.RainbowCredential
	err  error
}

func (m *mockCredResolver) Resolve(context.Context, string, rainbow.ResolveOptions) (*credgrpc.RainbowCredential, error) {
	return m.cred, m.err
}

type mockAdminClient struct {
	cred        *credgrpc.RainbowCredential
	createFn    func(ctx context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error)
	queryDeptFn func(ctx context.Context, req *rainbow.QueryDeptListRequest) (*rainbow.QueryDeptListResponse, error)
}

func (m *mockAdminClient) WithCredential(cred *credgrpc.RainbowCredential) rainbow.AdminClient {
	return &mockAdminClient{
		cred:        cred,
		createFn:    m.createFn,
		queryDeptFn: m.queryDeptFn,
	}
}

func createAppResponse(appID string) *rainbow.CreateAppResponse {
	return &rainbow.CreateAppResponse{
		RetCode: 0,
		AppInfo: &rainbow.AppInfo{AppID: appID},
	}
}

func (m *mockAdminClient) CreateApp(
	ctx context.Context,
	req *rainbow.CreateAppRequest,
) (*rainbow.CreateAppResponse, error) {
	if m.createFn != nil {
		return m.createFn(ctx, req)
	}
	return createAppResponse("app-default"), nil
}

func (m *mockAdminClient) ChangeEnvInfo(
	context.Context,
	*rainbow.ChangeEnvInfoRequest,
) (*rainbow.ChangeEnvInfoResponse, error) {
	return &rainbow.ChangeEnvInfoResponse{RetCode: 0}, nil
}

func (m *mockAdminClient) QueryDeptList(
	ctx context.Context,
	req *rainbow.QueryDeptListRequest,
) (*rainbow.QueryDeptListResponse, error) {
	if m.queryDeptFn != nil {
		return m.queryDeptFn(ctx, req)
	}
	return &rainbow.QueryDeptListResponse{RetCode: 0, DeptList: nil}, nil
}

func testPlugin(adminClient rainbow.AdminClient, credResolver credResolver) *rainbowAppPlugin {
	l, _ := zap.NewDevelopment()
	return New(adminClient, credResolver, l).(*rainbowAppPlugin)
}

func validCreateConfig() map[string]interface{} {
	return map[string]interface{}{
		"app_name":         "demo-app",
		"space_id":         "space-1",
		"created_by":       "alice",
		"project_managers": "bob",
	}
}

func TestRainbowAppPlugin_Create_Success(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-100"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	out, err := plugin.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	output, ok := out.(*types.RainbowAppOutput)
	require.True(t, ok)
	assert.Equal(t, "app-100", output.AppID)
	require.NotNil(t, gotReq)
	assert.Equal(t, "alice;rb_user;bob", gotReq.ProjectManagers)
	assert.Equal(t, map[string]string{"project_managers": "alice;rb_user;bob"}, output.ConfigWriteback)
	assert.Equal(t, pullSwitchOpen, gotReq.PullSwitch)
}

func TestRainbowAppPlugin_Create_MergesManagersWithoutUserInput(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-101"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	delete(cfg, "project_managers")
	out, err := plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	assert.Equal(t, "alice;rb_user", gotReq.ProjectManagers)
	output, ok := out.(*types.RainbowAppOutput)
	require.True(t, ok)
	assert.Equal(t, map[string]string{"project_managers": "alice;rb_user"}, output.ConfigWriteback)
}

func TestRainbowAppPlugin_Create_RejectsManagersArray(t *testing.T) {
	plugin := testPlugin(
		&mockAdminClient{},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	cfg["project_managers"] = []interface{}{"bob"}
	_, err := plugin.Create(context.Background(), cfg)
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeValidationError, pluginErr.Code)
}

func TestRainbowAppPlugin_Create_SplitsManagersBySemicolon(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-105"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	cfg["project_managers"] = "bob; charlie"
	out, err := plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	assert.Equal(t, "alice;rb_user;bob;charlie", gotReq.ProjectManagers)
	output, ok := out.(*types.RainbowAppOutput)
	require.True(t, ok)
	assert.Equal(t, map[string]string{"project_managers": "alice;rb_user;bob;charlie"}, output.ConfigWriteback)
}

func TestRainbowAppPlugin_Create_DeduplicatesManagers(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-102"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	cfg["project_managers"] = "rb_user;alice;bob"
	out, err := plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	assert.Equal(t, "alice;rb_user;bob", gotReq.ProjectManagers)
	output, ok := out.(*types.RainbowAppOutput)
	require.True(t, ok)
	assert.Equal(t, map[string]string{"project_managers": "alice;rb_user;bob"}, output.ConfigWriteback)
}

func TestRainbowAppPlugin_Create_OmitsEmptyDept(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-103"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	_, err := plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, gotReq)
	assert.Empty(t, gotReq.Dept)
}

func TestRainbowAppPlugin_Create_InjectsDeptFromQuery(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	var gotDeptUser string
	plugin := testPlugin(
		&mockAdminClient{
			queryDeptFn: func(_ context.Context, req *rainbow.QueryDeptListRequest) (*rainbow.QueryDeptListResponse, error) {
				gotDeptUser = req.User
				return &rainbow.QueryDeptListResponse{
					RetCode: 0,
					DeptList: []rainbow.DeptInfo{
						{DeptName: "xxx/xxxx/xxx", DeptID: 1},
						{DeptName: "yyy/yyyy/yyy", DeptID: 2},
					},
				}, nil
			},
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-104"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := plugin.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	assert.Equal(t, "alice", gotDeptUser)
	require.NotNil(t, gotReq)
	assert.Equal(t, "xxx/xxxx/xxx", gotReq.Dept)
}

func TestRainbowAppPlugin_Create_DeptQueryRetCode301_Continues(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			queryDeptFn: func(context.Context, *rainbow.QueryDeptListRequest) (*rainbow.QueryDeptListResponse, error) {
				return &rainbow.QueryDeptListResponse{
					RetCode:  301,
					RetMsg:   "Error 1064 (42000): SQL syntax",
					DeptList: []rainbow.DeptInfo{},
				}, nil
			},
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-105"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	out, err := plugin.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	assert.Equal(t, "app-105", out.(*types.RainbowAppOutput).AppID)
	assert.Empty(t, gotReq.Dept)
}

func TestRainbowAppPlugin_Create_DeptQueryNetworkError_Continues(t *testing.T) {
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			queryDeptFn: func(context.Context, *rainbow.QueryDeptListRequest) (*rainbow.QueryDeptListResponse, error) {
				return nil, types.ErrInternal(assert.AnError)
			},
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-106"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := plugin.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	assert.Empty(t, gotReq.Dept)
}

func TestRainbowAppPlugin_Create_EmptyCreatedBy_UsesSystemOperator(t *testing.T) {
	var gotDeptUser string
	var gotReq *rainbow.CreateAppRequest
	plugin := testPlugin(
		&mockAdminClient{
			queryDeptFn: func(_ context.Context, req *rainbow.QueryDeptListRequest) (*rainbow.QueryDeptListResponse, error) {
				gotDeptUser = req.User
				return &rainbow.QueryDeptListResponse{
					RetCode:  301,
					RetMsg:   "invalid user",
					DeptList: []rainbow.DeptInfo{},
				}, nil
			},
			createFn: func(_ context.Context, req *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				gotReq = req
				return createAppResponse("app-107"), nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	delete(cfg, "created_by")
	_, err := plugin.Create(context.Background(), cfg)
	require.NoError(t, err)
	assert.Equal(t, "system", gotDeptUser)
	assert.Empty(t, gotReq.Dept)
}

func TestRainbowAppPlugin_Create_ValidationErrors(t *testing.T) {
	plugin := testPlugin(
		&mockAdminClient{},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := plugin.Create(context.Background(), map[string]interface{}{
		"space_id": "space-1", "created_by": "alice",
	})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, err.(*types.PluginError).Code)

	_, err = plugin.Create(context.Background(), map[string]interface{}{
		"app_name": "demo", "space_id": "space-1", "created_by": "alice",
		"pull_switch": "INVALID",
	})
	require.Error(t, err)
}

func TestRainbowAppPlugin_Create_APIFailure(t *testing.T) {
	plugin := testPlugin(
		&mockAdminClient{
			createFn: func(context.Context, *rainbow.CreateAppRequest) (*rainbow.CreateAppResponse, error) {
				return &rainbow.CreateAppResponse{RetCode: 1001, RetMsg: "auth failed"}, nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := plugin.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationFailed, err.(*types.PluginError).Code)
}

func TestRainbowAppPlugin_UnsupportedActions(t *testing.T) {
	admin := &mockAdminClient{}
	plugin := testPlugin(
		admin,
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := plugin.Update(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = plugin.Delete(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = plugin.Get(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = plugin.HealthCheck(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)
}

func TestMergeProjectManagers_OrderAndDedup(t *testing.T) {
	got := mergeProjectManagers("alice", "rb_user", "bob", "rb_user", " bob ")
	assert.Equal(t, []string{"alice", "rb_user", "bob"}, got)
}

func assertBackendNotSupported(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeOperationNotSupported, pluginErr.Code)
	assert.Equal(t, "后台暂未支持", pluginErr.Message)
}

// ==================== EnrichConfig ====================

func TestRainbowAppPlugin_EnrichConfig_Create_InjectsContextFields(t *testing.T) {
	p := New(nil, &mockCredResolver{}, zap.NewNop()).(*rainbowAppPlugin)

	config := map[string]interface{}{"app_name": "demo-app"}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator: "alice",
		RequestContext: map[string]string{
			"space_id": "space-1",
		},
	})

	assert.Equal(t, "space-1", config["space_id"])
	assert.Equal(t, "alice", config["created_by"])
}
