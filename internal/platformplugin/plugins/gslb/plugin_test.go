package gslb

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/gslb"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// ──────────────────── Mock Client ────────────────────

type mockGSLBClient struct {
	addDomainFn        func(ctx context.Context, req *gslb.AddDomainReq) error
	modDomainFn        func(ctx context.Context, req *gslb.ModDomainReq) error
	deleteDomainFn     func(ctx context.Context, req *gslb.DeleteDomainReq) error
	getDomainConfFn    func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error)
	autorunIdcByIPFn   func(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error)
	deleteDomainCalls  int
	getDomainConfCalls int
	addDomainCalls     int
}

func (m *mockGSLBClient) AddDomain(ctx context.Context, req *gslb.AddDomainReq) error {
	m.addDomainCalls++
	if m.addDomainFn != nil {
		return m.addDomainFn(ctx, req)
	}
	return nil
}

func (m *mockGSLBClient) ModDomain(ctx context.Context, req *gslb.ModDomainReq) error {
	if m.modDomainFn != nil {
		return m.modDomainFn(ctx, req)
	}
	return nil
}

func (m *mockGSLBClient) DeleteDomain(ctx context.Context, req *gslb.DeleteDomainReq) error {
	m.deleteDomainCalls++
	if m.deleteDomainFn != nil {
		return m.deleteDomainFn(ctx, req)
	}
	return nil
}

func (m *mockGSLBClient) GetDomainConf(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
	m.getDomainConfCalls++
	if m.getDomainConfFn != nil {
		return m.getDomainConfFn(ctx, req)
	}
	return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
}

func (m *mockGSLBClient) AutorunIdcByIP(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error) {
	if m.autorunIdcByIPFn != nil {
		return m.autorunIdcByIPFn(ctx, req)
	}
	return &gslb.AutorunIdcByIPResp{IDCConfigs: []gslb.IDCAutorunResult{}}, nil
}

// ──────────────────── Test Helpers ────────────────────

func testLogger() *zap.Logger {
	l, _ := zap.NewDevelopment()
	return l
}

var testZones = []pluginconfig.ZoneConfig{
	{Name: "example.com", ID: 447, BaseDomain: "bk-env-governance.example.com"},
	{Name: "example.org", ID: 100, BaseDomain: "app.example.org"},
}

// testGSLBConfig 未开启制裁国家封禁解析的服务配置，用于验证默认线路自身的行为
var testGSLBConfig = pluginconfig.GSLBServiceConfig{
	Zones: testZones,
}

// blockGSLBConfig 开启制裁国家封禁解析的服务配置，与 configs/platform-plugin.yaml 的默认值对齐
func blockGSLBConfig() pluginconfig.GSLBServiceConfig {
	return pluginconfig.GSLBServiceConfig{
		Zones:              testZones,
		DefaultIdcId:       testBlockIdcId,
		EnableCountryBlock: true,
	}
}

func validCreateConfig() map[string]interface{} {
	return map[string]interface{}{
		"zone_name":   "example.com",
		"sub_domain":  "test",
		"proposer":    "user1",
		"owner":       "user1",
		"ttl":         600,
		"department":  "tech",
		"business1":   "platform",
		"business2":   "env",
		"remark":      "test domain",
		"record_type": 1,
		"rr_list":     []interface{}{map[string]interface{}{"uCountry": 1, "uISP": 0, "uProvince": 0, "ip": "1.2.3.4"}},
	}
}

func validUpdateConfig() map[string]interface{} {
	return map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
		"proposer":    "user1",
		"owner":       "user1",
		"ttl":         300,
		"department":  "tech",
		"business1":   "platform",
		"business2":   "env",
		"remark":      "test domain",
		"record_type": 1,
		"rr_list":     []interface{}{map[string]interface{}{"uCountry": 1, "uISP": 0, "uProvince": 0, "ip": "1.2.3.4"}},
	}
}

func domainConfResp() *gslb.GetDomainConfResp {
	return &gslb.GetDomainConfResp{
		BaseResp:    gslb.BaseResp{Result: 0, ErrMsg: "success"},
		UDomainID:   42,
		SDomainName: "test.bk-env-governance.example.com.",
		UZoneID:     447,
		SZoneName:   "example.com.",
		UTTL:        600,
		SCountry:    "1",
		SISP:        "0-0",
		UIDCCount:   1,
		URRCount:    1,
		Idc:         []gslb.IdcRecord{{UIdcId: 1, UIdcFlag: 0, SIPList: "1.2.3.4"}},
		RR:          []gslb.RRRecord{{UCountry: 1, UISP: 0, UTTL: 600, UType: 1, SMasterIDCID: "1", SMasterList: "1.2.3.4"}},
	}
}

// ──────────────────── Create Tests (5.1) ────────────────────

func TestCreate_Success(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			return nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	output, ok := result.(*types.GSLBOutput)
	require.True(t, ok)
	assert.Equal(t, "test.bk-env-governance.example.com.", output.DomainName)
	assert.Equal(t, "test.bk-env-governance.example.com", output.Domain)
	require.NotNil(t, result)

	assert.False(t, output.Status.Ready)
	assert.Equal(t, "creating", output.Status.Phase)
	assert.Equal(t, "test.bk-env-governance.example.com.", output.DomainName)
}

func TestCreate_DomainExists(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return domainConfResp(), nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestCreate_ValidationError_MissingZoneName(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "zone_name")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "zone_name")
}

func TestCreate_ValidationError_MissingSubDomain(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "sub_domain")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_domain")
}

func TestCreate_ZoneLookupFailed(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	config["zone_name"] = "nonexistent.com"

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in configuration")
}

func TestCreate_APIFailure(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			return fmt.Errorf("add_domain failed: Result=1, ErrMsg=server error")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "add domain")
}

func TestCreate_GetDomainConf_TransientFailure(t *testing.T) {
	var addCalls int
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("execute request: connection refused")
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			addCalls++
			return nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Create(context.Background(), validCreateConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "check domain exists")
	assert.Zero(t, addCalls, "should not call AddDomain when existence check fails")
}

// ──────────────────── Update Tests (5.2) ────────────────────

func TestUpdate_Success(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return domainConfResp(), nil
		},
		modDomainFn: func(ctx context.Context, req *gslb.ModDomainReq) error {
			return nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.Update(context.Background(), validUpdateConfig())
	require.NoError(t, err)
	output, ok := result.(*types.GSLBOutput)
	require.True(t, ok)
	assert.Equal(t, "test.bk-env-governance.example.com.", output.DomainName)
	assert.Equal(t, "test.bk-env-governance.example.com", output.Domain)
}

func TestUpdate_DomainNotFound(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Update(context.Background(), validUpdateConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestUpdate_GetDomainConf_NonNotFoundError_ReturnsInternal(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("execute request: connection reset")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Update(context.Background(), validUpdateConfig())
	require.Error(t, err)
	assert.False(t, errors.Is(err, gslb.ErrDomainNotFound))
	assert.Contains(t, err.Error(), "get domain conf")
}

func TestUpdate_ValidationError(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validUpdateConfig()
	delete(config, "domain_name")

	_, err := p.Update(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "domain_name")
}

func TestUpdate_APIFailure(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return domainConfResp(), nil
		},
		modDomainFn: func(ctx context.Context, req *gslb.ModDomainReq) error {
			return fmt.Errorf("mod_domain failed")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Update(context.Background(), validUpdateConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mod domain")
}

// ──────────────────── Delete Tests (5.3) ────────────────────

func TestDelete_Success(t *testing.T) {
	mock := &mockGSLBClient{
		deleteDomainFn: func(ctx context.Context, req *gslb.DeleteDomainReq) error {
			return nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Delete(context.Background(), map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
		"proposer":    "user1",
	})
	assert.NoError(t, err)
}

func TestDelete_Idempotent(t *testing.T) {
	mock := &mockGSLBClient{
		deleteDomainFn: func(ctx context.Context, req *gslb.DeleteDomainReq) error {
			return fmt.Errorf("delete_domain failed: domain not found")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Delete(context.Background(), map[string]interface{}{
		"domain_name": "nonexist.example.com.",
		"proposer":    "user1",
	})
	assert.NoError(t, err)
}

func TestDelete_ValidationError(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"proposer": "user1",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "domain_name")
}

// ──────────────────── Get Tests (5.4) ────────────────────

func TestGet_Success(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return domainConfResp(), nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.Get(context.Background(), map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
	})
	require.NoError(t, err)
	output, ok := result.(*types.GSLBOutput)
	require.True(t, ok)
	assert.Equal(t, "test.bk-env-governance.example.com.", output.DomainName)
	assert.Equal(t, "test.bk-env-governance.example.com", output.Domain)
}

func TestGet_NotFound(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Get(context.Background(), map[string]interface{}{
		"domain_name": "nonexist.example.com.",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestGet_NonNotFoundError_ReturnsInternal(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("GSLB API status 500: upstream")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Get(context.Background(), map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get domain conf")
}

// ──────────────────── HealthCheck Tests (5.5) ────────────────────

func TestHealthCheck_Healthy(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return domainConfResp(), nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
	})
	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_NotFound(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"domain_name": "nonexist.example.com.",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

func TestHealthCheck_APIError(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("connection timeout")
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"domain_name": "test.bk-env-governance.example.com.",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
	assert.Contains(t, result.Message, "timeout")
}

// ──────────────────── Template & Constructor Tests (5.6) ────────────────────

func TestTemplate_ZoneEnumFromConfig(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	tmpl := p.Template()
	require.NotNil(t, tmpl)
	assert.Equal(t, "gslb", tmpl.Name)
	assert.Equal(t, "GSLB 公网域名", tmpl.DisplayName)
	assert.Equal(t, "gslb", tmpl.ComponentType)

	managed, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok)
	require.NotNil(t, managed.Lifecycle)
	require.NotNil(t, managed.Lifecycle.Create)

	inputSchema := managed.Lifecycle.Create.InputSchema
	props := inputSchema["properties"].(map[string]interface{})
	zoneNameProp := props["zone_name"].(map[string]interface{})
	uiComponent := zoneNameProp["ui:component"].(map[string]interface{})
	datasource := uiComponent["datasource"].([]map[string]interface{})
	require.Len(t, datasource, 2)
	assert.Equal(t, "example.com", datasource[0]["value"])
	assert.Equal(t, "example.org", datasource[1]["value"])
	assert.Equal(t, "example.com", zoneNameProp["default"])
}

func TestTemplate_OutputSchemaContainsDomain(t *testing.T) {
	tmpl := gslbTemplate(testZones)
	require.NotNil(t, tmpl)

	managed, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok)
	require.NotNil(t, managed.Lifecycle)
	require.NotNil(t, managed.Lifecycle.Create)

	outputSchema := managed.Lifecycle.Create.OutputSchema
	properties, ok := outputSchema["properties"].(map[string]interface{})
	require.True(t, ok)

	domainField, ok := properties["domain"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "string", domainField["type"])
}

func TestTemplate_CountryBlockSwitchDefaultsToPlatformSetting(t *testing.T) {
	schema := gslbCountryBlockSchema()
	assert.NotContains(t, schema, "default", "组件未显式设置时必须回退平台开关")
}

func TestNew_ZoneMapBuiltCorrectly(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger()).(*gslbPlugin)

	assert.Len(t, p.zoneMap, 2)

	z1, ok := p.zoneMap["example.com"]
	require.True(t, ok)
	assert.Equal(t, 447, z1.ID)
	assert.Equal(t, "bk-env-governance.example.com", z1.BaseDomain)

	z2, ok := p.zoneMap["example.org"]
	require.True(t, ok)
	assert.Equal(t, 100, z2.ID)
	assert.Equal(t, "app.example.org", z2.BaseDomain)
}

// ──────────────────── Defaults Tests ────────────────────

func TestCreate_DefaultsApplied(t *testing.T) {
	var capturedReq *gslb.AddDomainReq
	callCount := 0
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			callCount++
			if callCount == 1 {
				return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
			}
			return domainConfResp(), nil
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			capturedReq = req
			return nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	config := validCreateConfig()
	delete(config, "country")
	delete(config, "isp")

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, "1", capturedReq.SCountry)
	assert.Equal(t, "0-0", capturedReq.SISP)
}

func TestCreate_ValidationError_MissingDepartment(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "department")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "department")
}

func TestCreate_ValidationError_MissingBusiness1(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "business1")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "business1")
}

func TestCreate_ValidationError_MissingRemark(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "remark")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "remark")
}

// ──────────────────── Helper Function Tests (5.7) ────────────────────

func TestLookupZone_Found(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger()).(*gslbPlugin)

	zone, err := p.lookupZone("example.com")
	require.NoError(t, err)
	assert.Equal(t, 447, zone.ID)
	assert.Equal(t, "bk-env-governance.example.com", zone.BaseDomain)
}

func TestLookupZone_NotFound(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger()).(*gslbPlugin)

	_, err := p.lookupZone("notexist.com")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in configuration")
}

func TestBuildDomainName(t *testing.T) {
	tests := []struct {
		subDomain  string
		baseDomain string
		expected   string
	}{
		{"test", "bk-env-governance.example.com", "test.bk-env-governance.example.com."},
		{"test", "bk-env-governance.example.com.", "test.bk-env-governance.example.com."},
		{"test.", "bk-env-governance.example.com", "test.bk-env-governance.example.com."},
		{"", "bk-env-governance.example.com", "bk-env-governance.example.com."},
		{" test ", " bk-env-governance.example.com ", "test.bk-env-governance.example.com."},
	}
	for _, tt := range tests {
		result := buildDomainName(tt.subDomain, tt.baseDomain)
		assert.Equal(t, tt.expected, result, "subDomain=%q baseDomain=%q", tt.subDomain, tt.baseDomain)
	}
}

// ──────────────────── RRList Validation Tests ────────────────────

func TestCreate_ValidationError_MissingRRList(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validCreateConfig()
	delete(config, "rr_list")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rr_list")
}

func TestUpdate_ValidationError_MissingRRList(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	config := validUpdateConfig()
	delete(config, "rr_list")

	_, err := p.Update(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rr_list")
}

func TestCreate_IdcAutoGeneratedFromRR(t *testing.T) {
	var capturedReq *gslb.AddDomainReq
	callCount := 0
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			callCount++
			if callCount == 1 {
				return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
			}
			return domainConfResp(), nil
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			capturedReq = req
			return nil
		},
		autorunIdcByIPFn: func(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error) {
			assert.Equal(t, "1.2.3.4", req.IP)
			return &gslb.AutorunIdcByIPResp{
				IDCConfigs: []gslb.IDCAutorunResult{
					{StrIPList: "1.2.3.4", IDCID: 1, IDCFlag: 0},
				},
			}, nil
		},
	}

	p := New(mock, testGSLBConfig, testLogger())
	_, err := p.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	// IDC 由 autorun_idc_by_ip 自动解析填充
	require.Len(t, capturedReq.Idc, 1)
	assert.Equal(t, 1, capturedReq.Idc[0].UIdcId)
	assert.Equal(t, "1.2.3.4", capturedReq.Idc[0].SIPList)
}

// ──────────────────── 制裁国家封禁解析 Tests ────────────────────

const (
	testBlockIP    = "0.0.0.1"
	testBlockIdcId = 3215
)

var testBlockCountries = []int{33, 46, 47, 48, 49, 53, 54}

// captureAddDomain 构造一个可捕获 add_domain 请求的 mock：域名不存在，autorun 将 1.2.3.4 映射到 IDC 1
func captureAddDomain(captured **gslb.AddDomainReq) *mockGSLBClient {
	return &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, fmt.Errorf("%w", gslb.ErrDomainNotFound)
		},
		addDomainFn: func(ctx context.Context, req *gslb.AddDomainReq) error {
			*captured = req
			return nil
		},
		autorunIdcByIPFn: func(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error) {
			return &gslb.AutorunIdcByIPResp{
				IDCConfigs: []gslb.IDCAutorunResult{
					{StrIPList: "1.2.3.4", IDCID: 1, IDCFlag: 0},
					{StrIPList: "5.6.7.8", IDCID: 2, IDCFlag: 0},
				},
			}, nil
		},
	}
}

// findIdc 按 IDC ID 在请求中查找 IDC 记录
func findIdc(idcList []gslb.IdcRecord, idcID int) *gslb.IdcRecord {
	for i := range idcList {
		if idcList[i].UIdcId == idcID {
			return &idcList[i]
		}
	}
	return nil
}

// blockRRCountries 提取所有指向封禁占位 IP 的 RR 国家编码
func blockRRCountries(rrList []gslb.RRRecord) []int {
	countries := make([]int, 0, len(rrList))
	for _, rr := range rrList {
		if rr.SMasterList == testBlockIP {
			countries = append(countries, rr.UCountry)
		}
	}
	return countries
}

// F-002：A 类型路径在默认线路之外补齐 7 条封禁国家 A 记录
func TestCreate_CountryBlock_AType_AppendsBlockRRs(t *testing.T) {
	var captured *gslb.AddDomainReq
	mock := captureAddDomain(&captured)

	p := New(mock, blockGSLBConfig(), testLogger())
	_, err := p.Create(context.Background(), validCreateConfig())
	require.NoError(t, err)
	require.NotNil(t, captured)

	// 1 条业务默认线路 + 7 条封禁线路
	require.Len(t, captured.RR, 8)
	assert.Equal(t, "1.2.3.4", captured.RR[0].SMasterList)
	assert.Equal(t, testBlockCountries, blockRRCountries(captured.RR))
	for _, rr := range captured.RR[1:] {
		assert.Equal(t, 1, rr.UType, "封禁记录必须是 A 类型")
		assert.Equal(t, testBlockIP, rr.SMasterList)
		assert.Equal(t, "3215", rr.SMasterIDCID)
		assert.Equal(t, 600, rr.UTTL)
		assert.Equal(t, 0, rr.UISP)
		assert.Equal(t, 0, rr.UProvince)
	}

	// 业务 IDC 与封禁占位 IDC 并存
	require.Len(t, captured.Idc, 2)
	bizIdc := findIdc(captured.Idc, 1)
	require.NotNil(t, bizIdc)
	assert.Equal(t, "1.2.3.4", bizIdc.SIPList)
	blockIdc := findIdc(captured.Idc, testBlockIdcId)
	require.NotNil(t, blockIdc)
	assert.Equal(t, testBlockIP, blockIdc.SIPList)
	assert.Equal(t, 1, blockIdc.UIdcFlag)

	// 外层 sCountry / sISP 覆盖封禁国家
	assert.Equal(t, "1;33;46;47;48;49;53;54", captured.SCountry)
	assert.Equal(t, "0-0;0-0;0-0;0-0;0-0;0-0;0-0;0-0", captured.SISP)
}

// F-002：CNAME 类型路径同样补齐封禁国家 A 记录，且复用 CNAME 占位 IDC
func TestCreate_CountryBlock_CNAME_AppendsBlockRRs(t *testing.T) {
	var captured *gslb.AddDomainReq
	mock := captureAddDomain(&captured)

	p := New(mock, blockGSLBConfig(), testLogger())
	config := validCreateConfig()
	delete(config, "rr_list")
	config["record_type"] = 5
	config["cname"] = "target.example.com"

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	require.NotNil(t, captured)

	require.Len(t, captured.RR, 8)
	assert.Equal(t, 5, captured.RR[0].UType)
	assert.Equal(t, "target.example.com.", captured.RR[0].SMasterList)
	assert.Equal(t, testBlockCountries, blockRRCountries(captured.RR))
	assert.Equal(t, "1;33;46;47;48;49;53;54", captured.SCountry)
	assert.Equal(t, "0-0;0-0;0-0;0-0;0-0;0-0;0-0;0-0", captured.SISP)

	// CNAME 占位 IDC 与封禁占位 IDC 一致，不应重复追加
	require.Len(t, captured.Idc, 1)
	assert.Equal(t, testBlockIdcId, captured.Idc[0].UIdcId)
	assert.Equal(t, testBlockIP, captured.Idc[0].SIPList)
}

func TestCreate_CountryBlock_SwitchPrecedence(t *testing.T) {
	enabled, disabled := true, false
	tests := []struct {
		name            string
		platformEnabled bool
		componentFlag   *bool
		expectedRRCount int
	}{
		{name: "组件未填时跟随平台开启", platformEnabled: true, expectedRRCount: 8},
		{name: "组件未填时跟随平台关闭", platformEnabled: false, expectedRRCount: 1},
		{name: "组件显式关闭覆盖平台开启", platformEnabled: true, componentFlag: &disabled, expectedRRCount: 1},
		{name: "组件显式开启覆盖平台关闭", platformEnabled: false, componentFlag: &enabled, expectedRRCount: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured *gslb.AddDomainReq
			cfg := blockGSLBConfig()
			cfg.EnableCountryBlock = tt.platformEnabled
			config := validCreateConfig()
			if tt.componentFlag != nil {
				config["enable_country_block"] = *tt.componentFlag
			}

			p := New(captureAddDomain(&captured), cfg, testLogger())
			_, err := p.Create(context.Background(), config)
			require.NoError(t, err)
			require.Len(t, captured.RR, tt.expectedRRCount)
		})
	}
}

// F-003：手工声明的封禁占位 IP 不参与 autorun，且可被多条 RR 共用
func TestCreate_CountryBlock_ManualPlaceholderRoutes(t *testing.T) {
	var captured *gslb.AddDomainReq
	var autorunIP string
	mock := captureAddDomain(&captured)
	mock.autorunIdcByIPFn = func(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error) {
		autorunIP = req.IP
		return &gslb.AutorunIdcByIPResp{
			IDCConfigs: []gslb.IDCAutorunResult{{StrIPList: "1.2.3.4", IDCID: 1, IDCFlag: 0}},
		}, nil
	}

	cfg := blockGSLBConfig()
	cfg.EnableCountryBlock = false
	p := New(mock, cfg, testLogger())
	config := validCreateConfig()
	config["rr_list"] = []interface{}{
		map[string]interface{}{"uCountry": 1, "uISP": 0, "uProvince": 0, "ip": "1.2.3.4"},
		map[string]interface{}{"uCountry": 33, "uISP": 0, "uProvince": 0, "ip": testBlockIP},
		map[string]interface{}{"uCountry": 46, "uISP": 0, "uProvince": 0, "ip": testBlockIP},
	}

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, "1.2.3.4", autorunIP)
	require.Len(t, captured.RR, 3)
	for _, rr := range captured.RR[1:] {
		assert.Equal(t, "3215", rr.SMasterIDCID)
	}
	blockIdc := findIdc(captured.Idc, testBlockIdcId)
	require.NotNil(t, blockIdc)
	assert.Equal(t, testBlockIP, blockIdc.SIPList)
}

// F-002：业务已自行声明某封禁国家线路时不重复追加，避免触发重复路由校验
func TestCreate_CountryBlock_SkipsRoutesAlreadyDeclared(t *testing.T) {
	var captured *gslb.AddDomainReq
	mock := captureAddDomain(&captured)

	p := New(mock, blockGSLBConfig(), testLogger())
	config := validCreateConfig()
	config["rr_list"] = []interface{}{
		map[string]interface{}{"uCountry": 1, "uISP": 0, "uProvince": 0, "ip": "1.2.3.4"},
		map[string]interface{}{"uCountry": 33, "uISP": 0, "uProvince": 0, "ip": "5.6.7.8"},
	}

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	// 2 条业务线路 + 6 条封禁线路（国家 33 已由业务声明）
	require.Len(t, captured.RR, 8)
	assert.Equal(t, []int{46, 47, 48, 49, 53, 54}, blockRRCountries(captured.RR))
}

// F-002：非封禁 IP 命中封禁占位 IDC 时仍然执行唯一性校验
func TestCreate_CountryBlock_RealIPsInSameIdcStillRejected(t *testing.T) {
	mock := captureAddDomain(new(*gslb.AddDomainReq))
	mock.autorunIdcByIPFn = func(ctx context.Context, req *gslb.AutorunIdcByIPReq) (*gslb.AutorunIdcByIPResp, error) {
		return &gslb.AutorunIdcByIPResp{
			IDCConfigs: []gslb.IDCAutorunResult{
				{StrIPList: "1.2.3.4", IDCID: testBlockIdcId, IDCFlag: 0},
				{StrIPList: "5.6.7.8", IDCID: testBlockIdcId, IDCFlag: 0},
			},
		}, nil
	}

	p := New(mock, blockGSLBConfig(), testLogger())
	config := validCreateConfig()
	config["rr_list"] = []interface{}{
		map[string]interface{}{"uCountry": 1, "uISP": 0, "uProvince": 0, "ip": "1.2.3.4"},
		map[string]interface{}{"uCountry": 2, "uISP": 0, "uProvince": 0, "ip": "5.6.7.8"},
	}

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "唯一 IDC")
}

// F-001：CNAME 目标写成 IP 时只告警不拦截，由使用方为自己的写法负责
func TestCreate_CnameTargetIsIP_WarnsButProceeds(t *testing.T) {
	var captured *gslb.AddDomainReq
	mock := captureAddDomain(&captured)

	core, logs := observer.New(zap.WarnLevel)
	p := New(mock, testGSLBConfig, zap.New(core))

	config := validCreateConfig()
	delete(config, "rr_list")
	config["record_type"] = 5
	config["cname"] = "192.0.2.1"

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, "192.0.2.1.", captured.RR[0].SMasterList)

	warns := logs.FilterMessage("cname target is an IP address, public resolution may not follow").All()
	require.Len(t, warns, 1)
	assert.Equal(t, "192.0.2.1", warns[0].ContextMap()["cname"])
}
