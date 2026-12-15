package udns

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/udns"
)

// 与 schema 一致的测试用常量：Create/Update 必填与校验规则
const (
	testBaseDomain = "*.bk-env-governance.example.com" // schema enum 唯一可选值
)

var testBaseDomains = []string{testBaseDomain}

func testPluginConfig() pluginconfig.UDNSServiceConfig {
	return pluginconfig.UDNSServiceConfig{BaseDomains: testBaseDomains}
}

// validCreateConfig 返回符合 Create 必填与 config 校验的配置（base_domain, sub_domain, owner, config 必填）
func validCreateConfig(baseDomain, subDomain, owner string, withConfig bool) map[string]interface{} {
	cfg := map[string]interface{}{
		"base_domain": baseDomain,
		"sub_domain":  subDomain,
		"owner":       owner,
	}
	if withConfig {
		cfg["config"] = []map[string]interface{}{
			{"content": "1.2.3.4", "route": "0-0-0", "uType": 1},
		}
	}
	return cfg
}

// validUpdateConfig 返回符合 Update 校验的配置（base_domain, sub_domain, owner, config 必填，config 含默认线路 0-0-0，uttl>0）
func validUpdateConfig(baseDomain, subDomain, owner string, uttl int) map[string]interface{} {
	return map[string]interface{}{
		"base_domain": baseDomain,
		"sub_domain":  subDomain,
		"owner":       owner,
		"uttl":        uttl,
		"config": []map[string]interface{}{
			{"content": "1.2.3.4", "route": "0-0-0", "uType": 1},
		},
	}
}

func testLogger(t *testing.T) *zap.Logger {
	t.Helper()
	logger, _ := zap.NewDevelopment()
	return logger
}

// mockUDNSClient 用于测试的 UDNS 客户端
type mockUDNSClient struct {
	queryAppsDomainsResp  *udns.QueryAppsDomainsResp
	queryAppsDomainsErr   error
	queryDomainResp       *udns.QueryDomainResp
	queryDomainErr        error
	queryDomainCallCount  int
	queryDomainResps      []*udns.QueryDomainResp
	addDomainResult       map[string]*udns.DomainResult
	addDomainErr          error
	addDomainCallCount    int
	deleteDomainResult    map[string]*udns.DomainResult
	deleteDomainErr       error
	deleteDomainCallCount int
	modDomainResult       map[string]*udns.DomainResult
	modDomainErr          error
	lastModDomainReq      []*udns.ModDomainReq
}

func (m *mockUDNSClient) QueryAppsDomains(_ context.Context, _ *udns.QueryAppsDomainsReq) (*udns.QueryAppsDomainsResp, error) {
	return m.queryAppsDomainsResp, m.queryAppsDomainsErr
}

func (m *mockUDNSClient) QueryDomain(_ context.Context, _ *udns.QueryDomainReq) (*udns.QueryDomainResp, error) {
	m.queryDomainCallCount++
	if len(m.queryDomainResps) > 0 {
		idx := m.queryDomainCallCount - 1
		if idx < len(m.queryDomainResps) {
			return m.queryDomainResps[idx], m.queryDomainErr
		}
	}
	return m.queryDomainResp, m.queryDomainErr
}

func (m *mockUDNSClient) AddDomain(_ context.Context, _ []*udns.AddDomainReq) (map[string]*udns.DomainResult, error) {
	m.addDomainCallCount++
	return m.addDomainResult, m.addDomainErr
}

func (m *mockUDNSClient) DeleteDomain(_ context.Context, _ *udns.DeleteDomainReq) (map[string]*udns.DomainResult, error) {
	m.deleteDomainCallCount++
	return m.deleteDomainResult, m.deleteDomainErr
}

func (m *mockUDNSClient) ModDomain(_ context.Context, req []*udns.ModDomainReq) (map[string]*udns.DomainResult, error) {
	m.lastModDomainReq = req
	return m.modDomainResult, m.modDomainErr
}

func TestNew_ShouldReturnValidPlugin(t *testing.T) {
	mock := &mockUDNSClient{}
	p := New(mock, testPluginConfig(), testLogger(t))
	require.NotNil(t, p)
	assert.Equal(t, types.ComponentTypeUDNS, p.ComponentType())
	assert.NotNil(t, p.Template())
	assert.Equal(t, "udns", p.Template().Name)
}

func TestTemplate_BaseDomainShouldUseFixedEnumOptions(t *testing.T) {
	tmpl := udnsTemplate(testBaseDomains)
	require.NotNil(t, tmpl)

	managed, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok)
	require.NotNil(t, managed)
	require.NotNil(t, managed.Lifecycle)
	require.NotNil(t, managed.Lifecycle.Create)

	properties, ok := managed.Lifecycle.Create.InputSchema["properties"].(map[string]interface{})
	require.True(t, ok)

	baseDomain, ok := properties["base_domain"].(map[string]interface{})
	require.True(t, ok)

	uiComponent, ok := baseDomain["ui:component"].(map[string]interface{})
	require.True(t, ok)

	datasource, ok := uiComponent["datasource"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, datasource, 1)
	assert.Equal(t, "*.bk-env-governance.example.com", datasource[0]["value"])
}

func TestCreate_Success(t *testing.T) {
	fullDomain := "myapp.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0, Data: nil},
		addDomainResult: map[string]*udns.DomainResult{fullDomain: {Success: true, Message: "ok"}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validCreateConfig(testBaseDomain, "myapp", "owner1", true)
	cfg["description"] = "test"
	cfg["uttl"] = 600
	out, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, out)
	o, ok := out.(*types.UDNSOutput)
	require.True(t, ok)
	assert.Equal(t, fullDomain, o.FullDomain)
	assert.Equal(t, "myapp.bk-env-governance.example.com", o.Domain)
	assert.Equal(t, "owner1", o.Owner)
	assert.False(t, o.Status.Ready)
	assert.Equal(t, "creating", o.Status.Phase)
}

func TestCreate_DomainAlreadyExists(t *testing.T) {
	fullDomain := "exist.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 1,
			Data:  []udns.DomainRecord{{Name: fullDomain, Owner: "x"}},
		},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validCreateConfig(testBaseDomain, "exist", "owner1", true)
	_, err := p.Create(context.Background(), cfg)
	require.Error(t, err)
	assert.True(t, types.GetErrorCode(err) == types.ErrCodeResourceExists)
}

func TestCreate_ValidationFailure(t *testing.T) {
	mock := &mockUDNSClient{}
	p := New(mock, testPluginConfig(), testLogger(t))

	// 缺少 sub_domain（空字符串）
	_, err := p.Create(context.Background(), validCreateConfig(testBaseDomain, "", "owner1", true))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))

	// 缺少 base_domain
	_, err = p.Create(context.Background(), validCreateConfig("", "myapp", "owner1", true))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))

	// 缺少 config（必填且至少一条记录）
	_, err = p.Create(context.Background(), validCreateConfig(testBaseDomain, "myapp", "owner1", false))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))

	// 空 config 数组
	_, err = p.Create(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "myapp",
		"owner":       "owner1",
		"config":      []map[string]interface{}{},
	})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestCreate_APIFailure(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0},
		addDomainErr:    errors.New("api error"),
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validCreateConfig(testBaseDomain, "myapp", "owner1", true)
	_, err := p.Create(context.Background(), cfg)
	require.Error(t, err)
}

func TestDelete_Success(t *testing.T) {
	fullDomain := "del.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		deleteDomainResult: map[string]*udns.DomainResult{fullDomain: {Success: true}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "del",
	})
	require.NoError(t, err)
}

func TestDelete_Idempotent(t *testing.T) {
	mock := &mockUDNSClient{
		deleteDomainErr: errors.New("domain not found"),
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "none",
	})
	require.NoError(t, err)
}

func TestDelete_MissingDomainIdentifier(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t))
	_, err := p.Delete(context.Background(), map[string]interface{}{})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestGet_Success(t *testing.T) {
	fullDomain := "get.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 1,
			Data: []udns.DomainRecord{{
				Name:        fullDomain,
				Owner:       "owner1",
				Operator:    "op",
				UTTL:        600,
				Description: "desc",
			}},
		},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	out, err := p.Get(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "get",
	})
	require.NoError(t, err)
	o, ok := out.(*types.UDNSOutput)
	require.True(t, ok)
	assert.Equal(t, fullDomain, o.FullDomain)
	assert.Equal(t, "get.bk-env-governance.example.com", o.Domain)
	assert.Equal(t, "owner1", o.Owner)
}

func TestGet_NotFound(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0, Data: nil},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Get(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "none",
	})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
}

func TestHealthCheck_Healthy(t *testing.T) {
	fullDomain := "hc.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain}}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "hc",
	})
	require.NoError(t, err)
	require.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Unhealthy(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0, Data: nil},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "none",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
}

func TestHealthCheck_APIError(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainErr: errors.New("network error"),
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "x",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

func TestUpdate_Success(t *testing.T) {
	fullDomain := "myapp.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResps: []*udns.QueryDomainResp{
			{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain, Owner: "old-owner", UTTL: 600}}},
			{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain, Owner: "new-owner", UTTL: 300, Description: "updated"}}},
		},
		modDomainResult: map[string]*udns.DomainResult{fullDomain: {Success: true, Message: "ok"}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validUpdateConfig(testBaseDomain, "myapp", "new-owner", 300)
	cfg["description"] = "updated"
	out, err := p.Update(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, out)
	o, ok := out.(*types.UDNSOutput)
	require.True(t, ok)
	assert.Equal(t, fullDomain, o.FullDomain)
	assert.Equal(t, "myapp.bk-env-governance.example.com", o.Domain)
	assert.Equal(t, "new-owner", o.Owner)
	assert.Equal(t, 300, o.UTTL)
	assert.True(t, o.Status.Ready)
	require.Len(t, mock.lastModDomainReq, 1)
	assert.Equal(t, 300, mock.lastModDomainReq[0].UTTL)
}

func TestTemplate_OutputSchemaContainsDomain(t *testing.T) {
	tmpl := udnsTemplate(testBaseDomains)
	require.NotNil(t, tmpl)

	managed, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok)
	require.NotNil(t, managed)
	require.NotNil(t, managed.Lifecycle)
	require.NotNil(t, managed.Lifecycle.Create)

	outputSchema := managed.Lifecycle.Create.OutputSchema
	properties, ok := outputSchema["properties"].(map[string]interface{})
	require.True(t, ok)

	domainField, ok := properties["domain"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "string", domainField["type"])
}

func TestUpdate_DomainNotFound(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0, Data: nil},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validUpdateConfig(testBaseDomain, "notexist", "owner1", 600)
	_, err := p.Update(context.Background(), cfg)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
}

func TestUpdate_ValidationFailure_EmptyBaseDomain(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t))
	cfg := validUpdateConfig("", "myapp", "owner1", 600)
	_, err := p.Update(context.Background(), cfg)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestUpdate_ValidationFailure_EmptySubDomain(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t))
	cfg := validUpdateConfig(testBaseDomain, "", "owner1", 600)
	_, err := p.Update(context.Background(), cfg)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestUpdate_DefaultsUTTLTo600WhenNotPositive(t *testing.T) {
	fullDomain := "myapp.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResps: []*udns.QueryDomainResp{
			{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain, Owner: "old-owner", UTTL: 600}}},
			{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain, Owner: "owner1", UTTL: 600}}},
		},
		modDomainResult: map[string]*udns.DomainResult{fullDomain: {Success: true, Message: "ok"}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validUpdateConfig(testBaseDomain, "myapp", "owner1", 0)
	out, err := p.Update(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, mock.lastModDomainReq, 1)
	assert.Equal(t, 600, mock.lastModDomainReq[0].UTTL)
}

func TestUpdate_ValidationFailure_EmptyConfig(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t))
	_, err := p.Update(context.Background(), map[string]interface{}{
		"base_domain": testBaseDomain,
		"sub_domain":  "x",
		"owner":       "owner1",
		"uttl":        600,
		"config":      []map[string]interface{}{},
	})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
}

func TestUpdate_ModDomainAPIFailure(t *testing.T) {
	fullDomain := "fail.bk-env-governance.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 1, Data: []udns.DomainRecord{{Name: fullDomain}}},
		modDomainErr:    errors.New("api error"),
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	cfg := validUpdateConfig(testBaseDomain, "fail", "owner1", 600)
	_, err := p.Update(context.Background(), cfg)
	require.Error(t, err)
}

func TestBuildFullDomain(t *testing.T) {
	tests := []struct {
		base     string
		sub      string
		expected string
	}{
		{"dev.example.com.", "myapp", "myapp.dev.example.com."},
		{"*.dev.example.com.", "myapp", "myapp.dev.example.com."},
		{"example.com.", "svc", "svc.example.com."},
		{"example.com.", "", "example.com."},
	}
	for _, tt := range tests {
		got := buildFullDomain(tt.base, tt.sub)
		assert.Equal(t, tt.expected, got, "base=%q sub=%q", tt.base, tt.sub)
	}
}

// ==================== EnrichConfig ====================

func TestUDNSPlugin_EnrichConfig_Create_NoOperatorLeavesOwnerEmpty(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{"full_domain": "x.example.com"}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{})

	_, ok := config["owner"]
	assert.False(t, ok)
}

func TestUDNSPlugin_EnrichConfig_Create_FallsBackToTestOwner(t *testing.T) {
	cfg := testPluginConfig()
	cfg.TestOwner = "test-user"
	p := New(&mockUDNSClient{}, cfg, testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{})

	assert.Equal(t, "test-user", config["owner"])
}

func TestUDNSPlugin_EnrichConfig_Create_PrefersOperator(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "alice", config["owner"])
}

func TestUDNSPlugin_EnrichConfig_Create_OperatorTakesPrecedenceOverTestOwner(t *testing.T) {
	cfg := testPluginConfig()
	cfg.TestOwner = "test-user"
	p := New(&mockUDNSClient{}, cfg, testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "alice", config["owner"])
}

func TestUDNSPlugin_EnrichConfig_Update_InjectsOperatorAndOwner(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionUpdate, config, plugin.ActionContext{Operator: "bob"})

	require.Equal(t, "bob", config["operator"])
	assert.Equal(t, "bob", config["owner"])
}

func TestUDNSPlugin_EnrichConfig_Update_FallsBackToTestOwnerWhenNoOperator(t *testing.T) {
	cfg := testPluginConfig()
	cfg.TestOwner = "test-user"
	p := New(&mockUDNSClient{}, cfg, testLogger(t)).(*udnsPlugin)

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionUpdate, config, plugin.ActionContext{})

	_, ok := config["operator"]
	assert.False(t, ok)
	assert.Equal(t, "test-user", config["owner"])
}
