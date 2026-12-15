package env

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
	cred         *credgrpc.RainbowCredential
	changeEnvFn  func(ctx context.Context, req *rainbow.ChangeEnvInfoRequest) (*rainbow.ChangeEnvInfoResponse, error)
	changeCalled bool
}

func (m *mockAdminClient) WithCredential(cred *credgrpc.RainbowCredential) rainbow.AdminClient {
	return &mockAdminClient{
		cred:        cred,
		changeEnvFn: m.changeEnvFn,
	}
}

func (m *mockAdminClient) CreateApp(
	context.Context,
	*rainbow.CreateAppRequest,
) (*rainbow.CreateAppResponse, error) {
	return &rainbow.CreateAppResponse{RetCode: 0}, nil
}

func (m *mockAdminClient) ChangeEnvInfo(
	ctx context.Context,
	req *rainbow.ChangeEnvInfoRequest,
) (*rainbow.ChangeEnvInfoResponse, error) {
	m.changeCalled = true
	if m.changeEnvFn != nil {
		return m.changeEnvFn(ctx, req)
	}
	return &rainbow.ChangeEnvInfoResponse{RetCode: 0}, nil
}

func (m *mockAdminClient) QueryDeptList(
	context.Context,
	*rainbow.QueryDeptListRequest,
) (*rainbow.QueryDeptListResponse, error) {
	return &rainbow.QueryDeptListResponse{RetCode: 0}, nil
}

func testPlugin(adminClient rainbow.AdminClient, credResolver credResolver) *rainbowEnvPlugin {
	l, _ := zap.NewDevelopment()
	return New(adminClient, credResolver, l).(*rainbowEnvPlugin)
}

func validCreateConfig() map[string]interface{} {
	return map[string]interface{}{
		"app_id":     "app-100",
		"env_name":   "prod",
		"env_type":   string(rainbow.EnvTypeProduction),
		"env_desc":   "prod env",
		"space_id":   "space-1",
		"created_by": "alice",
	}
}

func TestRainbowEnvPlugin_Create_Success(t *testing.T) {
	var gotReq *rainbow.ChangeEnvInfoRequest
	p := testPlugin(
		&mockAdminClient{
			changeEnvFn: func(_ context.Context, req *rainbow.ChangeEnvInfoRequest) (*rainbow.ChangeEnvInfoResponse, error) {
				gotReq = req
				return &rainbow.ChangeEnvInfoResponse{RetCode: 0}, nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	out, err := p.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	output, ok := out.(*types.RainbowEnvOutput)
	require.True(t, ok)
	assert.Equal(t, "app-100", output.AppID)
	assert.Equal(t, "prod", output.EnvName)
	assert.Equal(t, string(rainbow.EnvTypeProduction), output.EnvType)
	assert.Equal(t, "prod env", output.EnvDesc)
	assert.True(t, output.Status.Ready)

	require.NotNil(t, gotReq)
	assert.Equal(t, "app-100", gotReq.AppID)
	assert.Equal(t, rainbow.OpTypeAdd, gotReq.OpType)
	assert.Equal(t, "alice", gotReq.User)
	require.NotNil(t, gotReq.EnvInfo)
	assert.Equal(t, "prod", gotReq.EnvInfo.EnvName)
	assert.Equal(t, rainbow.EnvTypeProduction, gotReq.EnvInfo.EnvType)
	assert.Equal(t, "prod env", gotReq.EnvInfo.EnvDesc)
}

func TestRainbowEnvPlugin_Create_OmitsEmptyEnvDesc(t *testing.T) {
	var gotReq *rainbow.ChangeEnvInfoRequest
	p := testPlugin(
		&mockAdminClient{
			changeEnvFn: func(_ context.Context, req *rainbow.ChangeEnvInfoRequest) (*rainbow.ChangeEnvInfoResponse, error) {
				gotReq = req
				return &rainbow.ChangeEnvInfoResponse{RetCode: 0}, nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cfg := validCreateConfig()
	delete(cfg, "env_desc")
	_, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, gotReq.EnvInfo)
	assert.Empty(t, gotReq.EnvInfo.EnvDesc)
}

func TestRainbowEnvPlugin_Create_ValidationErrors(t *testing.T) {
	p := testPlugin(
		&mockAdminClient{},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	cases := []map[string]interface{}{
		{"env_name": "prod", "env_type": string(rainbow.EnvTypeProduction), "space_id": "space-1"},
		{"app_id": "app-1", "env_type": string(rainbow.EnvTypeProduction), "space_id": "space-1"},
		{"app_id": "app-1", "env_name": "prod", "space_id": "space-1"},
	}
	for _, cfg := range cases {
		_, err := p.Create(context.Background(), cfg)
		require.Error(t, err)
		assert.Equal(t, types.ErrCodeValidationError, err.(*types.PluginError).Code)
	}
}

func TestRainbowEnvPlugin_Create_Conflict(t *testing.T) {
	p := testPlugin(
		&mockAdminClient{
			changeEnvFn: func(context.Context, *rainbow.ChangeEnvInfoRequest) (*rainbow.ChangeEnvInfoResponse, error) {
				return &rainbow.ChangeEnvInfoResponse{
					RetCode: rainbow.RetCodeEnvNameExists,
					RetMsg:  "环境名已存在",
				}, nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	pluginErr := err.(*types.PluginError)
	assert.Equal(t, types.ErrCodeResourceExists, pluginErr.Code)
	assert.Contains(t, pluginErr.Message, "prod")
	assert.Contains(t, pluginErr.Message, "app-100")
}

func TestRainbowEnvPlugin_Create_APIFailure(t *testing.T) {
	p := testPlugin(
		&mockAdminClient{
			changeEnvFn: func(context.Context, *rainbow.ChangeEnvInfoRequest) (*rainbow.ChangeEnvInfoResponse, error) {
				return &rainbow.ChangeEnvInfoResponse{RetCode: 100, RetMsg: "没有权限:api signature failed"}, nil
			},
		},
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationFailed, err.(*types.PluginError).Code)
}

func TestRainbowEnvPlugin_Create_CredentialResolveFailure(t *testing.T) {
	credErr := types.ErrCredentialMissing()
	p := testPlugin(
		&mockAdminClient{},
		&mockCredResolver{err: credErr},
	)

	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeCredentialMissing, err.(*types.PluginError).Code)
}

func TestRainbowEnvPlugin_UnsupportedActions(t *testing.T) {
	admin := &mockAdminClient{}
	p := testPlugin(
		admin,
		&mockCredResolver{cred: &credgrpc.RainbowCredential{UserID: "rb_user", UserKey: "k"}},
	)

	_, err := p.Update(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = p.Delete(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = p.Get(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	_, err = p.HealthCheck(context.Background(), map[string]interface{}{"app_id": "app-1"})
	assertBackendNotSupported(t, err)

	assert.False(t, admin.changeCalled, "unsupported actions must not call AdminClient")
}

func TestRainbowEnvPlugin_EnrichConfig_Create_InjectsContextFields(t *testing.T) {
	p := New(nil, &mockCredResolver{}, zap.NewNop()).(*rainbowEnvPlugin)

	config := map[string]interface{}{
		"app_id":   "app-1",
		"env_name": "prod",
		"env_type": string(rainbow.EnvTypeProduction),
	}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{
		Operator: "alice",
		RequestContext: map[string]string{
			"space_id": "space-1",
		},
	})

	assert.Equal(t, "space-1", config["space_id"])
	assert.Equal(t, "alice", config["created_by"])
}

func assertBackendNotSupported(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	pluginErr, ok := err.(*types.PluginError)
	require.True(t, ok)
	assert.Equal(t, types.ErrCodeOperationNotSupported, pluginErr.Code)
	assert.Equal(t, "后台暂未支持", pluginErr.Message)
}
