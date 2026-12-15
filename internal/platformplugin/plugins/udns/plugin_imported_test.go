package udns

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/udns"
)

func importedUDNSConfig(fullDomain string) map[string]interface{} {
	return map[string]interface{}{
		"instance_type": string(types.InstanceTypeImported),
		"full_domain":   fullDomain,
	}
}

func sampleImportedRecord(fullDomain string) udns.DomainRecord {
	return udns.DomainRecord{
		Name:        fullDomain,
		Owner:       "owner1",
		Operator:    "op1",
		UTTL:        600,
		Description: "imported domain",
		Config: []udns.DomainConfig{
			{Content: "10.0.0.1", Route: "0-0-0", UType: 1},
		},
		BusinessName:     "接口服务",
		BusinessGroup:    "平台",
		BelongProduction: "环境治理",
		Environment:      "testing",
	}
}

// ==================== T001：模板 Version / InstanceTypes / Lifecycle ====================

func TestTemplate_Imported_VersionAndLifecycle(t *testing.T) {
	tmpl := udnsTemplate(testBaseDomains)
	require.NotNil(t, tmpl)
	assert.Equal(t, "v1.1.1", tmpl.Version)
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

	schema := imported.Lifecycle.Create.InputSchema
	properties, ok := schema["properties"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, properties, "full_domain")
	assert.NotContains(t, properties, "base_domain")
	assert.NotContains(t, properties, "sub_domain")
	fullDomainField, ok := properties["full_domain"].(map[string]interface{})
	require.True(t, ok)
	assert.NotEmpty(t, fullDomainField["pattern"], "full_domain 应有 JSON Schema pattern")
}

// ==================== T002：Capabilities ====================

func TestCapabilities_Imported_OnlyCreateGetDelete(t *testing.T) {
	p := New(&mockUDNSClient{}, testPluginConfig(), testLogger(t))
	caps := p.Capabilities()
	require.NotNil(t, caps)

	assert.Contains(t, caps.SupportedInstanceTypes, string(types.InstanceTypeImported))
	actions := caps.InstanceCapabilities[string(types.InstanceTypeImported)]
	assert.ElementsMatch(t, []string{"create", "get", "delete"}, actions)

	err := plugin.CheckCapability(caps, "imported", "update", types.ComponentTypeUDNS)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationNotSupported, types.GetErrorCode(err))

	err = plugin.CheckCapability(caps, "imported", "health_check", types.ComponentTypeUDNS)
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationNotSupported, types.GetErrorCode(err))
}

// ==================== T003：imported Create 成功回填 ====================

func TestCreate_Imported_CountOne_ReadyActive(t *testing.T) {
	fullDomain := "legacy.bk-env-governance.example.com."
	record := sampleImportedRecord(fullDomain)
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 1, Data: []udns.DomainRecord{record}},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	out, err := p.Create(context.Background(), importedUDNSConfig("legacy.bk-env-governance.example.com"))
	require.NoError(t, err)
	o, ok := out.(*types.UDNSOutput)
	require.True(t, ok)
	assert.Equal(t, fullDomain, o.FullDomain)
	assert.Equal(t, "legacy.bk-env-governance.example.com", o.Domain)
	assert.Equal(t, "owner1", o.Owner)
	assert.Equal(t, "op1", o.Operator)
	assert.Equal(t, 600, o.UTTL)
	assert.Equal(t, "imported domain", o.Description)
	require.Len(t, o.Config, 1)
	assert.Equal(t, "10.0.0.1", o.Config[0].Content)
	assert.True(t, o.Status.Ready, "imported Create 必须 ready=true")
	assert.Equal(t, "active", o.Status.Phase)
	assert.Equal(t, 0, mock.addDomainCallCount, "imported 不得调用 AddDomain")
}

// ==================== T007：Create 边角 ====================

func TestCreate_Imported_CountZero_NotFound(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0, Data: nil},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Create(context.Background(), importedUDNSConfig("missing.example.com"))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
}

func TestCreate_Imported_CountGreaterThanOne_TakesFirstAndWarns(t *testing.T) {
	fullDomain := "dup.example.com."
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 2,
			Data: []udns.DomainRecord{
				{Name: fullDomain, Owner: "first", UTTL: 600},
				{Name: fullDomain, Owner: "second", UTTL: 300},
			},
		},
	}
	p := New(mock, testPluginConfig(), logger)

	out, err := p.Create(context.Background(), importedUDNSConfig("dup.example.com"))
	require.NoError(t, err)
	o := out.(*types.UDNSOutput)
	assert.Equal(t, "first", o.Owner)
	assert.True(t, o.Status.Ready)
	assert.NotEmpty(t, logs.All(), "count>1 应打 warn 日志")
}

func TestCreate_Imported_MissingOrInvalidFullDomain(t *testing.T) {
	mock := &mockUDNSClient{}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Create(context.Background(), importedUDNSConfig(""))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Equal(t, 0, mock.queryDomainCallCount, "校验失败前不得调用外部查询")

	_, err = p.Create(context.Background(), importedUDNSConfig("not a domain!!!"))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Equal(t, 0, mock.queryDomainCallCount)
}

// ==================== T008：Get / Delete / 空解析 ====================

func TestGet_Imported_Exists(t *testing.T) {
	fullDomain := "get-import.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 1,
			Data:  []udns.DomainRecord{sampleImportedRecord(fullDomain)},
		},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	out, err := p.Get(context.Background(), importedUDNSConfig("get-import.example.com"))
	require.NoError(t, err)
	o := out.(*types.UDNSOutput)
	assert.Equal(t, fullDomain, o.FullDomain)
	assert.True(t, o.Status.Ready)
}

func TestGet_Imported_NotFound(t *testing.T) {
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{Count: 0},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	_, err := p.Get(context.Background(), importedUDNSConfig("gone.example.com"))
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeResourceNotFound, types.GetErrorCode(err))
}

func TestDelete_Imported_ZeroExternalDelete(t *testing.T) {
	mock := &mockUDNSClient{}
	p := New(mock, testPluginConfig(), testLogger(t))

	out, err := p.Delete(context.Background(), importedUDNSConfig("legacy.example.com"))
	require.NoError(t, err)
	assert.Nil(t, out)
	assert.Equal(t, 0, mock.deleteDomainCallCount, "imported Delete 不得调用 DeleteDomain")
}

func TestCreate_Imported_EmptyConfigStillReady(t *testing.T) {
	fullDomain := "empty-rr.example.com."
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 1,
			Data: []udns.DomainRecord{{
				Name:   fullDomain,
				Owner:  "owner1",
				UTTL:   600,
				Config: nil,
			}},
		},
	}
	p := New(mock, testPluginConfig(), testLogger(t))

	out, err := p.Create(context.Background(), importedUDNSConfig("empty-rr.example.com"))
	require.NoError(t, err)
	o := out.(*types.UDNSOutput)
	assert.True(t, o.Status.Ready)
	assert.Equal(t, "active", o.Status.Phase)
	assert.Empty(t, o.Config)
}

// ==================== T009：EnrichConfig no-op ====================

func TestEnrichConfig_Imported_InjectsAuditContext_NotOwner(t *testing.T) {
	cfg := testPluginConfig()
	cfg.TestOwner = "test-user"
	p := New(&mockUDNSClient{}, cfg, testLogger(t)).(*udnsPlugin)

	createCfg := importedUDNSConfig("x.example.com")
	p.EnrichConfig(types.ActionCreate, createCfg, plugin.ActionContext{
		Operator: "alice",
		RequestContext: map[string]string{
			"space_id":       "space-1",
			"environment_id": "env-1",
		},
	})
	_, hasOwner := createCfg["owner"]
	assert.False(t, hasOwner, "imported Create 不得注入 owner")
	_, hasOperator := createCfg["operator"]
	assert.False(t, hasOperator, "imported Create 不得注入 operator")
	assert.Equal(t, "space-1", createCfg["space_id"])
	assert.Equal(t, "env-1", createCfg["environment_id"])

	deleteCfg := importedUDNSConfig("x.example.com")
	p.EnrichConfig(types.ActionDelete, deleteCfg, plugin.ActionContext{Operator: "alice"})
	_, hasOperator = deleteCfg["operator"]
	assert.False(t, hasOperator, "imported Delete 不得注入 operator")
}

// ==================== T010：审计日志 ====================

func TestCreate_Imported_AuditLog_ContainsKeyFields(t *testing.T) {
	fullDomain := "audit.example.com."
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	mock := &mockUDNSClient{
		queryDomainResp: &udns.QueryDomainResp{
			Count: 1,
			Data:  []udns.DomainRecord{{Name: fullDomain, Owner: "o", UTTL: 600}},
		},
	}
	p := New(mock, testPluginConfig(), logger).(*udnsPlugin)

	cfg := importedUDNSConfig("audit.example.com")
	p.EnrichConfig(types.ActionCreate, cfg, plugin.ActionContext{
		Operator: "alice",
		RequestContext: map[string]string{
			"space_id":       "space-1",
			"environment_id": "env-1",
		},
	})
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-name", "alice"))

	out, err := p.Create(ctx, cfg)
	require.NoError(t, err)
	require.NotNil(t, out)

	entries := logs.FilterMessage("udns imported create").All()
	require.NotEmpty(t, entries, "成功路径应写审计日志")
	fields := entries[0].ContextMap()
	assert.Equal(t, "alice", fields["operator"])
	assert.Equal(t, fullDomain, fields["domain"])
	assert.Equal(t, "space-1", fields["space_id"])
	assert.Equal(t, "env-1", fields["environment_id"])
}
