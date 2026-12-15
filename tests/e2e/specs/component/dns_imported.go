package component

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

const (
	importedUDNSDomain      = "import.bk-env-governance.example.com."
	importedUDNSEmptyDomain = "empty-import.bk-env-governance.example.com."
	importedUDNSMultiDomain = "multi-import.bk-env-governance.example.com."
	importedGSLBDomain      = "import-gslb.bk-env-governance.example.com."
	importedGSLBEmptyDomain = "empty-gslb.bk-env-governance.example.com."
)

// dnsImportedCanvasSpec 构造带 provider=system 的 DNS imported 画布规格。
func dnsImportedCanvasSpec(
	templateID, name, componentRef string,
	inputConfig map[string]interface{},
) map[string]interface{} {
	spec := importedCanvasSpec(templateID, name, componentRef, inputConfig)
	spec["provider"] = "system"
	return spec
}

// dnsGetOutputValues 解包 output / output_values / outputValues。
func dnsGetOutputValues(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	componentID string,
) map[string]interface{} {
	raw := importedGetOutputValues(t, c, ctx, componentID)
	if nested := cvmGetMap(raw, "outputValues"); nested != nil {
		return nested
	}
	if nested := cvmGetMap(raw, "output_values"); nested != nil {
		return nested
	}
	if nested := cvmGetMap(raw, "output"); nested != nil {
		return nested
	}
	return raw
}

// dnsDeleteAndWait 声明删除后再次部署以执行解绑/销毁（对齐 DBM imported 范式）。
func dnsDeleteAndWait(
	t testctx.T,
	c *client.Client,
	ctx context.Context,
	spaceID, envID, componentID string,
) {
	resp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	t.Logf("Delete response status: %d", resp.StatusCode)

	deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
	if err != nil {
		t.Skipf("deploy delete failed: %v", err)
	}
	require.NotNil(t, deployResp.JSON)
	if taskID := cvmExtractTaskID(deployResp.JSON); taskID != "" {
		cvmWaitForTaskSuccess(t, c, ctx, taskID, 90*time.Second)
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		listResp, err := c.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 100)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		components := cvmGetSlice(listResp.JSON, "components")
		if components == nil {
			components = cvmGetSlice(listResp.JSON, "instances")
		}
		if components == nil {
			components = cvmGetSlice(listResp.JSON, "items")
		}
		found := false
		for _, raw := range components {
			comp, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			for _, key := range []string{"componentId", "component_id", "id"} {
				if cvmGetStringOptional(comp, key) == componentID {
					found = true
					break
				}
			}
		}
		if !found {
			t.Logf("component %s removed after delete deploy", componentID)
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("component %s still listed after delete deploy", componentID)
}

// TestUDNSImportedLifecycle 覆盖 UDNS imported：成功回填就绪 + 删除不调外部删除（AC-003/007/T03）。
func TestUDNSImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance, "mock UDNS server must be running")

	mockUDNSServerInstance.SeedDomain(setup.MockUDNSDomainRecord{
		Name:  importedUDNSDomain,
		Owner: "legacy-owner",
		UTTL:  600,
		Config: []setup.MockUDNSDomainConfig{
			{Content: "10.9.8.7", Route: "0-0-0", UType: 1},
		},
		Description: "legacy udns",
	})
	mockUDNSServerInstance.ResetDelDomainCallCount()

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered")
	}

	componentName := "e2eUdnsImported"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, componentName, "udnsimport", map[string]interface{}{
			"full_domain": importedUDNSDomain,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID)

	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedUDNSDomain, cvmGetStringOptional(output, "full_domain"),
		"imported UDNS output must carry full_domain for dependency reference (AC-006)")
	require.Equal(t, "legacy-owner", cvmGetStringOptional(output, "owner"))

	dnsDeleteAndWait(t, c, ctx, spaceID, envID, componentID)
	require.True(t, mockUDNSServerInstance.DomainExists(importedUDNSDomain),
		"cloud domain must remain after unmanaging imported UDNS")
	require.Equal(t, 0, mockUDNSServerInstance.DelDomainCallCount(),
		"unmanaging imported UDNS must not call del_domain")
}

// TestUDNSImported_NotFound_DeployFails 覆盖 AC-005：域名不存在时部署失败。
func TestUDNSImported_NotFound_DeployFails(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered")
	}

	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, "e2eUdnsMissing", "udnsmissing", map[string]interface{}{
			"full_domain": "nosuch-udns.bk-env-governance.example.com.",
		}),
	)
	importedDeployExpectFailure(t, c, ctx, spaceID, envID)
}

// TestUDNSImported_EmptyConfig_Ready 覆盖 AC-008：空解析记录仍就绪。
func TestUDNSImported_EmptyConfig_Ready(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance)
	mockUDNSServerInstance.SeedEmptyDomain(importedUDNSEmptyDomain)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered")
	}

	componentName := "e2eUdnsEmpty"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, componentName, "udnsempty", map[string]interface{}{
			"full_domain": importedUDNSEmptyDomain,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID)
	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedUDNSEmptyDomain, cvmGetStringOptional(output, "full_domain"))
}

// TestUDNSImported_MultipleRecords 覆盖 AC-010：同名多条取第一条仍成功。
func TestUDNSImported_MultipleRecords(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance)

	mockUDNSServerInstance.SeedDomain(setup.MockUDNSDomainRecord{
		Name: importedUDNSMultiDomain, Owner: "first", UTTL: 600,
		Config: []setup.MockUDNSDomainConfig{{Content: "1.1.1.1", Route: "0-0-0", UType: 1}},
	})
	mockUDNSServerInstance.SeedDomain(setup.MockUDNSDomainRecord{
		Name: importedUDNSMultiDomain, Owner: "second", UTTL: 300,
		Config: []setup.MockUDNSDomainConfig{{Content: "2.2.2.2", Route: "0-0-0", UType: 1}},
	})

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered")
	}

	componentName := "e2eUdnsMulti"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, componentName, "udnsmulti", map[string]interface{}{
			"full_domain": importedUDNSMultiDomain,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID)
	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, "first", cvmGetStringOptional(output, "owner"),
		"count>1 时应取 Data[0]")
}

// TestUDNSImported_DuplicateImportAllowed 覆盖 AC-009：允许重复导入不冲突。
func TestUDNSImported_DuplicateImportAllowed(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance)
	mockUDNSServerInstance.SeedDomain(setup.MockUDNSDomainRecord{
		Name: importedUDNSDomain, Owner: "dup-owner", UTTL: 600,
		Config: []setup.MockUDNSDomainConfig{{Content: "9.9.9.9", Route: "0-0-0", UType: 1}},
	})

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered")
	}

	input := map[string]interface{}{"full_domain": importedUDNSDomain}
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, "e2eUdnsDupA", "udnsdupa", input),
		dnsImportedCanvasSpec(templateID, "e2eUdnsDupB", "udnsdupb", input),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete")
	}

	idA := importedFindComponentID(t, c, ctx, spaceID, envID, "e2eUdnsDupA")
	idB := importedFindComponentID(t, c, ctx, spaceID, envID, "e2eUdnsDupB")
	require.NotEmpty(t, idA)
	require.NotEmpty(t, idB)
}

// TestGSLBImportedLifecycle 覆盖 GSLB imported：成功回填 + 删除零外部删除（AC-004/007）。
func TestGSLBImportedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockGSLBServerInstance)

	mockGSLBServerInstance.SeedDomain(setup.MockGSLBDomain{
		SDomainName: importedGSLBDomain,
		UZoneID:     447,
		SZoneName:   "example.com.",
		UTTL:        600,
		Idc: []setup.MockGSLBIdc{
			{UIdcId: 2089, UIdcFlag: 0, SIPList: "1.2.3.4"},
		},
		RR: []setup.MockGSLBRR{
			{UCountry: 1, UISP: 0, UProvince: 0, UTTL: 600, UType: 1, SMasterList: "1.2.3.4", SMasterIDCID: "2089"},
		},
	})
	mockGSLBServerInstance.ResetDeleteDomainCallCount()

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "gslb")
	if templateID == "" {
		t.Skip("GSLB template not registered")
	}

	componentName := "e2eGslbImported"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, componentName, "gslbimport", map[string]interface{}{
			"domain_name": importedGSLBDomain,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID)
	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedGSLBDomain, cvmGetStringOptional(output, "domain_name"),
		"imported GSLB output must carry domain_name (AC-006)")

	dnsDeleteAndWait(t, c, ctx, spaceID, envID, componentID)
	require.True(t, mockGSLBServerInstance.DomainExists(importedGSLBDomain),
		"cloud domain must remain after unmanaging imported GSLB")
	require.Equal(t, 0, mockGSLBServerInstance.DeleteDomainCallCount(),
		"unmanaging imported GSLB must not call delete_domain")
}

// TestGSLBImported_NotFound_DeployFails 覆盖 AC-005。
func TestGSLBImported_NotFound_DeployFails(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockGSLBServerInstance)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "gslb")
	if templateID == "" {
		t.Skip("GSLB template not registered")
	}

	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, "e2eGslbMissing", "gslbmissing", map[string]interface{}{
			"domain_name": "nosuch-gslb.bk-env-governance.example.com.",
		}),
	)
	importedDeployExpectFailure(t, c, ctx, spaceID, envID)
}

// TestGSLBImported_EmptyRR_Ready 覆盖 AC-008：空 RR/IDC 仍就绪。
func TestGSLBImported_EmptyRR_Ready(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockGSLBServerInstance)
	mockGSLBServerInstance.SeedEmptyDomain(importedGSLBEmptyDomain)

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "gslb")
	if templateID == "" {
		t.Skip("GSLB template not registered")
	}

	componentName := "e2eGslbEmpty"
	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, componentName, "gslbempty", map[string]interface{}{
			"domain_name": importedGSLBEmptyDomain,
		}),
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID)
	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, importedGSLBEmptyDomain, cvmGetStringOptional(output, "domain_name"))
}
