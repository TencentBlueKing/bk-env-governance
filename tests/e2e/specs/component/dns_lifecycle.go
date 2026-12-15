package component

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

const (
	dnsE2EBaseDomain = "*.bk-env-governance.example.com"
	dnsE2EZoneName   = "example.com"

	// nestedTplSourceDomain 为嵌套模板用例的依赖组件（imported UDNS）预置域名。
	nestedTplSourceDomain = "nested-tpl-src.bk-env-governance.example.com."

	// GSLB 制裁国家封禁解析固定占位值。
	gslbBlockIP    = "0.0.0.1"
	gslbBlockIdcID = 3215
)

// gslbBlockCountries 制裁国家编码：伊朗 / 朝鲜 / 古巴 / 叙利亚 / 克里米亚 / 顿涅茨克 / 卢甘斯克
var gslbBlockCountries = []int{33, 46, 47, 48, 49, 53, 54}

// TestUDNSManagedLifecycle 覆盖 UDNS managed 全生命周期：创建→查询→修改→删除（AC-012）。
func TestUDNSManagedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance, "mock UDNS server must be running")

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered; skip managed lifecycle")
	}

	subDomain := fmt.Sprintf("e2eudns%d", time.Now().Unix()%100000)
	fullDomain := subDomain + ".bk-env-governance.example.com."
	componentName := "e2eUdnsManaged"

	importedSaveCanvas(t, c, ctx, spaceID, envID, map[string]interface{}{
		"templateId":   templateID,
		"name":         componentName,
		"displayName":  componentName,
		"componentRef": "udnsmanaged",
		"provider":     "system",
		"instanceType": "managed",
		"inputConfig": map[string]interface{}{
			"sub_domain":  subDomain,
			"base_domain": dnsE2EBaseDomain,
			"record_type": 1,
			"config": []map[string]interface{}{
				{"content": "10.0.0.1", "route": "0-0-0"},
			},
			"uttl":           600,
			"description":    "e2e managed udns",
			"business_name":  "E2E",
			"business_group": "IEG",
			"environment":    "testing",
		},
	})

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "managed UDNS component must exist")
	require.True(t, mockUDNSServerInstance.DomainExists(fullDomain),
		"managed create must persist domain in mock UDNS")

	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.Equal(t, fullDomain, cvmGetStringOptional(output, "full_domain"),
		"managed Get/output must carry full_domain")

	// 修改：更新解析 IP 后再次部署
	_, err := c.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
		"inputConfig": map[string]interface{}{
			"sub_domain":  subDomain,
			"base_domain": dnsE2EBaseDomain,
			"record_type": 1,
			"config": []map[string]interface{}{
				{"content": "10.0.0.2", "route": "0-0-0"},
			},
			"uttl":        300,
			"description": "e2e managed udns updated",
		},
	})
	require.NoError(t, err)
	taskID = cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Update deploy did not complete")
	}

	dnsDeleteAndWait(t, c, ctx, spaceID, envID, componentID)
	require.False(t, mockUDNSServerInstance.DomainExists(fullDomain),
		"managed delete must remove domain from mock UDNS")
}

// TestUDNSNestedTemplateFromDependencyOutput 覆盖「嵌套模板不得被任务编排误解析」：
// managed UDNS 把依赖组件的输出写在 config 数组元素的 content 字段里（非顶层字符串），
// 部署必须走通编排渲染阶段（AC-001 / AC-002），且插件收到的是平台模板引擎解析后的
// 业务值而不是模板或 \{\{ 残留（AC-005）。
func TestUDNSNestedTemplateFromDependencyOutput(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockUDNSServerInstance, "mock UDNS server must be running")

	// 依赖组件：预置一条云上域名，imported 部署后其输出携带 full_domain 供引用
	mockUDNSServerInstance.SeedDomain(setup.MockUDNSDomainRecord{
		Name:  nestedTplSourceDomain,
		Owner: "e2e-owner",
		UTTL:  600,
		Config: []setup.MockUDNSDomainConfig{
			{Content: "10.0.0.77", Route: "0-0-0", UType: 1},
		},
		Description: "nested template source",
	})

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "udns")
	if templateID == "" {
		t.Skip("UDNS template not registered; skip nested template case")
	}

	sourceName := "e2eUdnsNestedSrc"
	targetName := "e2eUdnsNestedTarget"
	subDomain := fmt.Sprintf("e2enested%d", time.Now().Unix()%100000)
	targetDomain := subDomain + ".bk-env-governance.example.com."

	importedSaveCanvas(t, c, ctx, spaceID, envID,
		dnsImportedCanvasSpec(templateID, sourceName, "udnsnestedsrc", map[string]interface{}{
			"full_domain": nestedTplSourceDomain,
		}),
		map[string]interface{}{
			"templateId":   templateID,
			"name":         targetName,
			"displayName":  targetName,
			"componentRef": "udnsnestedtarget",
			"provider":     "system",
			"instanceType": "managed",
			"inputConfig": map[string]interface{}{
				"sub_domain":  subDomain,
				"base_domain": dnsE2EBaseDomain,
				"record_type": 1,
				// 关键：模板表达式位于数组元素的字段里，而非顶层字符串。
				// 此处引用依赖的 full_domain（mock 不校验解析值格式），
				// 用例关注的是嵌套模板能否被平台模板引擎解析，而非记录语义。
				"config": []map[string]interface{}{
					{
						"content": fmt.Sprintf("{{ .%s.full_domain }}", sourceName),
						"route":   "0-0-0",
					},
				},
				"uttl":           600,
				"description":    "e2e nested template udns",
				"business_name":  "E2E",
				"business_group": "IEG",
				"environment":    "testing",
			},
			"dependencies": []map[string]interface{}{
				{"componentRef": sourceName, "isRequired": true},
			},
		},
	)

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}
	// AC-001：步骤进入组件动作执行，域名被真实创建
	require.True(t, mockUDNSServerInstance.DomainExists(targetDomain),
		"nested template deploy must reach the component action and create the domain")

	// AC-005：插件收到的是解析后的业务值
	contents := mockUDNSServerInstance.DomainConfigContents(targetDomain)
	require.Equal(t, []string{nestedTplSourceDomain}, contents,
		"plugin must receive the resolved dependency output, not the raw template")

	targetID := importedFindComponentID(t, c, ctx, spaceID, envID, targetName)
	require.NotEmpty(t, targetID, "managed UDNS component must exist")
	dnsDeleteAndWait(t, c, ctx, spaceID, envID, targetID)
}

// TestGSLBManagedLifecycle 覆盖 GSLB managed 全生命周期：创建→查询→修改→删除（AC-012）。
// A 类型会触发 autorun_idc_by_ip（无 nSysId），同时验证 mock 白名单（AC-T04）。
func TestGSLBManagedLifecycle(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockGSLBServerInstance, "mock GSLB server must be running")

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "gslb")
	if templateID == "" {
		t.Skip("GSLB template not registered; skip managed lifecycle")
	}

	subDomain := fmt.Sprintf("e2egslb%d", time.Now().Unix()%100000)
	fullDomain := subDomain + ".bk-env-governance.example.com."
	componentName := "e2eGslbManaged"

	importedSaveCanvas(t, c, ctx, spaceID, envID, map[string]interface{}{
		"templateId":   templateID,
		"name":         componentName,
		"displayName":  componentName,
		"componentRef": "gslbmanaged",
		"provider":     "system",
		"instanceType": "managed",
		"inputConfig": map[string]interface{}{
			"sub_domain":       subDomain,
			"zone_name":        dnsE2EZoneName,
			"department":       "BKEE",
			"business1":        "IEG",
			"business2":        "互动娱乐",
			"remark":           "e2e managed gslb",
			"record_type":      1,
			"ttl":              300,
			"cooperation_flag": 0,
			"rr_list": []map[string]interface{}{
				{
					"ip":        "1.2.3.4",
					"uCountry":  1,
					"uISP":      0,
					"uProvince": 0,
				},
			},
		},
	})

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "managed GSLB component must exist")
	require.True(t, mockGSLBServerInstance.DomainExists(fullDomain),
		"managed create must persist domain in mock GSLB")

	// 默认开启制裁国家封禁解析：默认线路之外应补齐 7 条封禁 A 记录
	created, ok := mockGSLBServerInstance.Domain(fullDomain)
	require.True(t, ok, "managed create must persist domain conf in mock GSLB")
	require.Equal(t, gslbBlockCountries, gslbBlockRRCountries(created),
		"managed create must append country block RRs")
	require.Len(t, created.RR, len(gslbBlockCountries)+1,
		"managed create must keep the business default RR alongside block RRs")
	require.NotNil(t, gslbFindIdc(created, gslbBlockIdcID),
		"managed create must carry the country block placeholder IDC")

	output := dnsGetOutputValues(t, c, ctx, componentID)
	require.NotEmpty(t, cvmGetStringOptional(output, "domain_name"),
		"managed Get/output must carry domain_name")

	_, err := c.Component.UpdateInstance(ctx, componentID, map[string]interface{}{
		"inputConfig": map[string]interface{}{
			"sub_domain":       subDomain,
			"zone_name":        dnsE2EZoneName,
			"department":       "BKEE",
			"business1":        "IEG",
			"business2":        "互动娱乐",
			"remark":           "e2e managed gslb updated",
			"record_type":      1,
			"ttl":              600,
			"cooperation_flag": 0,
			"rr_list": []map[string]interface{}{
				{
					"ip":        "5.6.7.8",
					"uCountry":  1,
					"uISP":      0,
					"uProvince": 0,
				},
			},
		},
	})
	require.NoError(t, err)
	taskID = cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Update deploy did not complete")
	}

	// Update 路径同样补齐封禁解析（存量域名再部署即可补齐）
	updated, ok := mockGSLBServerInstance.Domain(fullDomain)
	require.True(t, ok, "managed update must keep domain conf in mock GSLB")
	require.Equal(t, gslbBlockCountries, gslbBlockRRCountries(updated),
		"managed update must append country block RRs")

	dnsDeleteAndWait(t, c, ctx, spaceID, envID, componentID)
	require.False(t, mockGSLBServerInstance.DomainExists(fullDomain),
		"managed delete must remove domain from mock GSLB")
}

// TestGSLBCountryBlockDisabled 覆盖 enable_country_block=false：只写业务默认线路，不补封禁解析。
func TestGSLBCountryBlockDisabled(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	startMockDNSForDocker(t)
	require.NotNil(t, mockGSLBServerInstance, "mock GSLB server must be running")

	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	templateID := importedFindTemplateID(t, c, ctx, "gslb")
	if templateID == "" {
		t.Skip("GSLB template not registered; skip country block toggle")
	}

	subDomain := fmt.Sprintf("e2egslbnb%d", time.Now().Unix()%100000)
	fullDomain := subDomain + ".bk-env-governance.example.com."
	componentName := "e2eGslbNoBlock"

	importedSaveCanvas(t, c, ctx, spaceID, envID, map[string]interface{}{
		"templateId":   templateID,
		"name":         componentName,
		"displayName":  componentName,
		"componentRef": "gslbnoblock",
		"provider":     "system",
		"instanceType": "managed",
		"inputConfig": map[string]interface{}{
			"sub_domain":           subDomain,
			"zone_name":            dnsE2EZoneName,
			"department":           "BKEE",
			"business1":            "IEG",
			"business2":            "互动娱乐",
			"remark":               "e2e managed gslb without country block",
			"record_type":          1,
			"ttl":                  300,
			"cooperation_flag":     0,
			"enable_country_block": false,
			"rr_list": []map[string]interface{}{
				{
					"ip":        "1.2.3.4",
					"uCountry":  1,
					"uISP":      0,
					"uProvince": 0,
				},
			},
		},
	})

	taskID := cvmDeployAndWait(t, c, ctx, spaceID, envID)
	if taskID == "" {
		t.Skip("Deploy did not complete, skipping remaining checks")
	}

	componentID := importedFindComponentID(t, c, ctx, spaceID, envID, componentName)
	require.NotEmpty(t, componentID, "managed GSLB component must exist")

	created, ok := mockGSLBServerInstance.Domain(fullDomain)
	require.True(t, ok, "managed create must persist domain conf in mock GSLB")
	require.Len(t, created.RR, 1, "country block disabled must keep only the business RR")
	require.Empty(t, gslbBlockRRCountries(created),
		"country block disabled must not append block RRs")
	require.Equal(t, "1", created.SCountry,
		"country block disabled must keep sCountry from the business RR only")

	dnsDeleteAndWait(t, c, ctx, spaceID, envID, componentID)
}

// gslbBlockRRCountries 提取指向封禁占位 IP 的 RR 国家编码
func gslbBlockRRCountries(d setup.MockGSLBDomain) []int {
	countries := make([]int, 0, len(d.RR))
	for _, rr := range d.RR {
		if rr.SMasterList == gslbBlockIP {
			countries = append(countries, rr.UCountry)
		}
	}
	return countries
}

// gslbFindIdc 按 IDC ID 查找 IDC 记录
func gslbFindIdc(d setup.MockGSLBDomain, idcID int) *setup.MockGSLBIdc {
	for i := range d.Idc {
		if d.Idc[i].UIdcId == idcID {
			return &d.Idc[i]
		}
	}
	return nil
}
