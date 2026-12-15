package gslb

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/metadata"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/gslb"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func importedGSLBConfig(domainName string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
		"domain_name":   domainName,
	}
}

func importedDomainConf(domainName string) *gslb.GetDomainConfResp {
	return &gslb.GetDomainConfResp{
		BaseResp:    gslb.BaseResp{Result: 0, ErrMsg: "success"},
		UDomainID:   99,
		SDomainName: domainName,
		UZoneID:     447,
		SZoneName:   "example.com.",
		UTTL:        300,
		SCountry:    "1",
		SISP:        "0-0",
		UIDCCount:   1,
		URRCount:    1,
		Idc:         []gslb.IdcRecord{{UIdcId: 7, UIdcFlag: 0, SIPList: "9.9.9.9"}},
		RR:          []gslb.RRRecord{{UCountry: 1, UISP: 0, UTTL: 300, UType: 1, SMasterIDCID: "7", SMasterList: "9.9.9.9"}},
	}
}

// ==================== T012：模板 / Capabilities ====================

func TestTemplate_Imported_VersionAndLifecycle(t *testing.T) {
	tmpl := gslbTemplate(testZones)
	require.NotNil(t, tmpl)
	assert.Equal(t, "v1.2.1", tmpl.Version)
	assert.Equal(t, "component", tmpl.Layer)

	assert.Contains(t, tmpl.InstanceTypes, types.InstanceTypeManaged)
	imported, ok := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.True(t, ok, "模板应声明 imported 实例类型")
	require.NotNil(t, imported.Lifecycle)
	assert.NotNil(t, imported.Lifecycle.Create)
	assert.NotNil(t, imported.Lifecycle.Get)
	assert.NotNil(t, imported.Lifecycle.Delete)
	assert.Nil(t, imported.Lifecycle.Update)
	assert.Nil(t, imported.Lifecycle.HealthCheck)

	// Create/Get/Delete 复用 gslbGetInputSchema（仅 domain_name，不含 proposer）
	for _, action := range []*plugin.ActionDefinitionV2{
		imported.Lifecycle.Create,
		imported.Lifecycle.Get,
		imported.Lifecycle.Delete,
	} {
		properties, ok := action.InputSchema["properties"].(map[string]interface{})
		require.True(t, ok)
		assert.Contains(t, properties, "domain_name")
		assert.NotContains(t, properties, "proposer", "imported 不得使用含 proposer 的 Delete schema")
		assert.NotContains(t, properties, "zone_name")
		assert.NotContains(t, properties, "sub_domain")
	}
}

func TestCapabilities_Imported_OnlyCreateGetDelete(t *testing.T) {
	p := New(&mockGSLBClient{}, testGSLBConfig, testLogger())
	caps := p.Capabilities()
	require.NotNil(t, caps)

	assert.Contains(t, caps.SupportedInstanceTypes, string(types.InstanceTypeImported))
	actions := caps.InstanceCapabilities[string(types.InstanceTypeImported)]
	assert.ElementsMatch(t, []string{"create", "get", "delete"}, actions)

	err := plugin.CheckCapability(caps, "imported", "update", types.ComponentTypeGSLB)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationNotSupported, types.GetErrorCode(err))

	err = plugin.CheckCapability(caps, "imported", "health_check", types.ComponentTypeGSLB)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationNotSupported, types.GetErrorCode(err))
}

// ==================== T013：imported Create ====================

func TestCreate_Imported_Success_ReadyActive(t *testing.T) {
	domainName := "legacy.bk-env-governance.example.com."
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			assert.Equal(t, domainName, req.SDomainName)
			return importedDomainConf(domainName), nil
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	out, err := p.Create(context.Background(), importedGSLBConfig(domainName))
	require.NoError(t, err)
	o, ok := out.(*types.GSLBOutput)
	require.True(t, ok)
	assert.Equal(t, 99, o.DomainID)
	assert.Equal(t, domainName, o.DomainName)
	assert.Equal(t, "example.com.", o.ZoneName)
	assert.Equal(t, 300, o.TTL)
	require.Len(t, o.IdcList, 1)
	require.Len(t, o.RRList, 1)
	assert.True(t, o.Status.Ready)
	assert.Equal(t, "active", o.Status.Phase)
	assert.Equal(t, 0, mock.addDomainCalls, "imported 不得调用 AddDomain")
}

func TestCreate_Imported_DomainNotFound(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, gslb.ErrDomainNotFound
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	_, err := p.Create(context.Background(), importedGSLBConfig("missing.example.com."))
	require.Error(t, err)
	assert.True(t, errors.Is(err, gslb.ErrDomainNotFound) || types.GetErrorCode(err) == types.ErrCodeResourceNotFound)
}

func TestCreate_Imported_ZeroDomainID_Fails(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			resp := importedDomainConf(req.SDomainName)
			resp.UDomainID = 0
			return resp, nil
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	_, err := p.Create(context.Background(), importedGSLBConfig("zero.example.com."))
	require.Error(t, err)
}

func TestCreate_Imported_EmptyRRAndIDC_StillReady(t *testing.T) {
	domainName := "empty.example.com."
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return &gslb.GetDomainConfResp{
				UDomainID:   11,
				SDomainName: domainName,
				UZoneID:     1,
				SZoneName:   "example.com.",
				UTTL:        600,
				Idc:         nil,
				RR:          nil,
			}, nil
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	out, err := p.Create(context.Background(), importedGSLBConfig(domainName))
	require.NoError(t, err)
	o := out.(*types.GSLBOutput)
	assert.True(t, o.Status.Ready)
	assert.Equal(t, "active", o.Status.Phase)
	assert.Empty(t, o.RRList)
	assert.Empty(t, o.IdcList)
}

// ==================== T014：Get / Delete / EnrichConfig / 审计 ====================

func TestGet_Imported_Exists(t *testing.T) {
	domainName := "get-import.example.com."
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return importedDomainConf(domainName), nil
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	out, err := p.Get(context.Background(), importedGSLBConfig(domainName))
	require.NoError(t, err)
	o := out.(*types.GSLBOutput)
	assert.Equal(t, 99, o.DomainID)
	assert.True(t, o.Status.Ready)
}

func TestGet_Imported_NotFound(t *testing.T) {
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return nil, gslb.ErrDomainNotFound
		},
	}
	p := New(mock, testGSLBConfig, testLogger())

	_, err := p.Get(context.Background(), importedGSLBConfig("gone.example.com."))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
}

func TestDelete_Imported_ZeroExternalDelete(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	out, err := p.Delete(context.Background(), importedGSLBConfig("legacy.example.com."))
	require.NoError(t, err)
	assert.Nil(t, out)
	assert.Equal(t, 0, mock.deleteDomainCalls)
}

func TestEnrichConfig_Imported_InjectsAuditContext_NotOwner(t *testing.T) {
	p := New(&mockGSLBClient{}, testGSLBConfig, testLogger()).(*gslbPlugin)

	createCfg := importedGSLBConfig("x.example.com.")
	p.EnrichConfig(types.ActionCreate, createCfg, plugin.ActionContext{
		Operator: "alice",
		RequestContext: map[string]string{
			"space_id":       "space-1",
			"environment_id": "env-1",
		},
	})
	_, hasProposer := createCfg["proposer"]
	assert.False(t, hasProposer)
	_, hasOwner := createCfg["owner"]
	assert.False(t, hasOwner)
	assert.Equal(t, "space-1", createCfg["space_id"])
	assert.Equal(t, "env-1", createCfg["environment_id"])

	deleteCfg := importedGSLBConfig("x.example.com.")
	p.EnrichConfig(types.ActionDelete, deleteCfg, plugin.ActionContext{Operator: "alice"})
	_, hasProposer = deleteCfg["proposer"]
	assert.False(t, hasProposer)
}

func TestCreate_Imported_InvalidDomainName_BeforeExternalCall(t *testing.T) {
	mock := &mockGSLBClient{}
	p := New(mock, testGSLBConfig, testLogger())

	_, err := p.Create(context.Background(), importedGSLBConfig(""))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Equal(t, 0, mock.getDomainConfCalls)

	_, err = p.Create(context.Background(), importedGSLBConfig("not a domain!!!"))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Equal(t, 0, mock.getDomainConfCalls)
}

func TestCreate_Imported_AuditLog_ContainsKeyFields(t *testing.T) {
	domainName := "audit.example.com."
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	mock := &mockGSLBClient{
		getDomainConfFn: func(ctx context.Context, req *gslb.GetDomainConfReq) (*gslb.GetDomainConfResp, error) {
			return importedDomainConf(domainName), nil
		},
	}
	p := New(mock, pluginconfig.GSLBServiceConfig{Zones: testZones}, logger).(*gslbPlugin)

	cfg := importedGSLBConfig(domainName)
	p.EnrichConfig(types.ActionCreate, cfg, plugin.ActionContext{
		Operator: "bob",
		RequestContext: map[string]string{
			"space_id":       "space-1",
			"environment_id": "env-1",
		},
	})
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-name", "bob"))

	out, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, out)

	entries := logs.FilterMessage("gslb imported create").All()
	require.NotEmpty(t, entries)
	fields := entries[0].ContextMap()
	assert.Equal(t, "bob", fields["operator"])
	assert.Equal(t, domainName, fields["domain"])
	assert.Equal(t, "space-1", fields["space_id"])
	assert.Equal(t, "env-1", fields["environment_id"])
}
