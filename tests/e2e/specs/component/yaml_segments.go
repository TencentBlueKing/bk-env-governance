package component

import (
	"context"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

type segmentEnv struct {
	spaceID string
	envID   string
	names   map[string]string // cvm / clb / mysql / app → 实例名
}

// newSegmentEnv 在一个环境中准备资源层 cvm 与 clb（带 policies.rules）、组件层 mysql（含 x-secret 口令）、应用层 app。
func newSegmentEnv(t testctx.T) *segmentEnv {
	client := e2e.NewClient()
	ctx := context.Background()
	f := newPolicyFixture(t)

	register := func(payload map[string]interface{}) string {
		resp, err := client.Component.RegisterTemplate(ctx, f.spaceID, payload)
		require.NoError(t, err)
		id := getString(t, getMap(t, resp.JSON, "template"), "templateId")
		t.Cleanup(func() {
			_, _ = client.Component.DeleteTemplate(ctx, id)
		})
		_, err = client.Component.SetTemplateStatus(ctx, id, "published")
		require.NoError(t, err)
		return id
	}
	create := func(templateID string, extra map[string]interface{}) string {
		payload := fixtures.NewComponentInstancePayload(templateID)
		for k, v := range extra {
			payload[k] = v
		}
		resp, err := client.Component.CreateInstance(ctx, f.spaceID, f.envID, payload)
		require.NoError(t, err)
		return getString(t, getMap(t, resp.JSON, "instance"), "name")
	}

	cvmTpl := fixtures.NewComponentTemplatePayload()
	cvmTpl["componentType"] = "cvm"
	cvmTpl["layer"] = "resource"
	mysqlTpl := fixtures.NewComponentTemplatePayload()
	mysqlTpl["layer"] = "component"
	mysqlTpl["instanceTypes"] = map[string]interface{}{"managed": map[string]interface{}{
		"title": "托管",
		"specSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"password": map[string]interface{}{"type": "string", "x-secret": true},
		}},
	}}

	names := map[string]string{}
	names["cvm"] = create(register(cvmTpl), nil)
	names["mysql"] = create(register(mysqlTpl), map[string]interface{}{
		"inputConfig": map[string]interface{}{"password": "Secr3t!", "port": 3306},
	})
	names["app"] = create(register(fixtures.NewApplicationTemplatePayload("cvm")), map[string]interface{}{
		"inputConfig": map[string]interface{}{"carrier": map[string]interface{}{"type": "cvm", "name": names["cvm"]}},
	})
	names["clb"] = create(f.templateID, map[string]interface{}{
		"inputConfig": map[string]interface{}{"cloud_vpc_id": "vpc-1"},
		"policies": map[string]interface{}{"rules": []interface{}{map[string]interface{}{
			"listener": "HTTP-80", "backends": fmt.Sprintf("{{ .%s.instances }}", names["app"]),
		}}},
	})
	return &segmentEnv{spaceID: f.spaceID, envID: f.envID, names: names}
}

func segmentNames(doc map[string]interface{}, segment string) []string {
	var out []string
	items, _ := doc[segment].([]interface{})
	for _, raw := range items {
		if item, ok := raw.(map[string]interface{}); ok {
			out = append(out, fmt.Sprint(item["name"]))
		}
	}
	return out
}

// TestYAMLSegments_ExportAndImportToNewEnv 验证导出按三段组织、策略与 inputConfig 同级、口令脱敏（AC-001），
// 修改环境名后导入到新环境，实例全部创建且引用与 carrier 指向新环境中的同名实例（AC-002）。
func TestYAMLSegments_ExportAndImportToNewEnv(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	env := newSegmentEnv(t)

	resp, err := client.Environment.ExportYAML(ctx, env.spaceID, env.envID)
	require.NoError(t, err)
	text := getString(t, resp.JSON, "yamlContent")
	require.False(t, strings.Contains(text, "Secr3t!"), "secret must be masked in export")

	var doc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(text), &doc))
	require.Equal(t, "2", doc["version"], "export defaults to manifest version 2")
	resources := segmentNames(doc, "resources")
	require.Len(t, resources, 2)
	require.Contains(t, resources, env.names["cvm"])
	require.Contains(t, resources, env.names["clb"])
	require.Equal(t, []string{env.names["mysql"]}, segmentNames(doc, "components"))
	require.Equal(t, []string{env.names["app"]}, segmentNames(doc, "applications"))
	for _, raw := range doc["resources"].([]interface{}) {
		item := raw.(map[string]interface{})
		if item["name"] == env.names["clb"] {
			require.NotNil(t, item["policies"])
		}
	}
	mysql := doc["components"].([]interface{})[0].(map[string]interface{})
	require.Equal(t, "******", mysql["inputConfig"].(map[string]interface{})["password"])

	newName := "e2e-env-copy-" + strings.ToLower(fixtures.RandomSuffix())[:8]
	doc["metadata"].(map[string]interface{})["name"] = newName
	copied, err := yaml.Marshal(doc)
	require.NoError(t, err)
	applyResp, err := client.Environment.ApplyYAML(ctx, env.spaceID, map[string]interface{}{"yamlContent": string(copied)})
	require.NoError(t, err)
	newEnvID := getString(t, applyResp.JSON, "environmentId")
	require.NotEqual(t, env.envID, newEnvID)
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, env.spaceID, newEnvID)
	})

	listResp, err := client.Component.ListInstancesByEnv(ctx, env.spaceID, newEnvID, 1, 50)
	require.NoError(t, err)
	instances := getSlice(t, listResp.JSON, "instances")
	require.Len(t, instances, 4)
	byName := map[string]map[string]interface{}{}
	for _, raw := range instances {
		inst := raw.(map[string]interface{})
		byName[fmt.Sprint(inst["name"])] = inst
	}
	app := byName[env.names["app"]]
	require.NotNil(t, app)
	carrier := getMap(t, getMap(t, app, "desiredConfig"), "carrier")
	require.Equal(t, env.names["cvm"], getString(t, carrier, "name"))
	require.Contains(t, byName, env.names["cvm"])
	clb := byName[env.names["clb"]]
	rules := getSlice(t, getMap(t, clb, "policies"), "rules")
	backends := rules[0].(map[string]interface{})["backends"]
	require.Equal(t, fmt.Sprintf("{{ .%s.instances }}", env.names["app"]), backends)
	_, hasPassword := getMap(t, byName[env.names["mysql"]], "desiredConfig")["password"]
	require.False(t, hasPassword, "masked secret must not be imported into a new environment")
}

// TestYAMLSegments_Version1StillImports 验证 version 1 单一 components 列表导出后仍可导入（AC-003）。
func TestYAMLSegments_Version1StillImports(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	env := newSegmentEnv(t)

	resp, err := client.Environment.ExportYAMLWithVersion(ctx, env.spaceID, env.envID, "1")
	require.NoError(t, err)
	text := getString(t, resp.JSON, "yamlContent")
	var doc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(text), &doc))
	require.Equal(t, "1", doc["version"])
	require.Nil(t, doc["resources"])
	require.Nil(t, doc["applications"])
	require.Len(t, segmentNames(doc, "components"), 4)

	applyResp, err := client.Environment.ApplyYAML(ctx, env.spaceID, map[string]interface{}{
		"yamlContent": text, "dryRun": true,
	})
	require.NoError(t, err)
	// dry-run 以已部署配置为基线：这些组件尚未部署，因此计入 create；关键是旧格式被接受且不产生删除
	summary := getMap(t, applyResp.JSON, "summary")
	if deleted, ok := summary["delete"].(float64); ok {
		require.Equal(t, 0.0, deleted)
	}
	total := 0.0
	for _, key := range []string{"create", "update", "unchanged"} {
		if v, ok := summary[key].(float64); ok {
			total += v
		}
	}
	require.Equal(t, 4.0, total)
}

// TestYAMLSegments_ReferenceCycleRejected 验证 YAML 中组件相互引用时导入被拒绝并提示成环（AC-004）。
func TestYAMLSegments_ReferenceCycleRejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	env := newSegmentEnv(t)

	resp, err := client.Environment.ExportYAML(ctx, env.spaceID, env.envID)
	require.NoError(t, err)
	var doc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(getString(t, resp.JSON, "yamlContent")), &doc))
	mysql := doc["components"].([]interface{})[0].(map[string]interface{})
	mysql["inputConfig"].(map[string]interface{})["upstream"] = fmt.Sprintf("{{ .%s.vip }}", env.names["clb"])
	mysql["dependencies"] = []interface{}{map[string]interface{}{"componentRef": env.names["clb"], "isRequired": true}}
	for _, raw := range doc["resources"].([]interface{}) {
		item := raw.(map[string]interface{})
		if item["name"] == env.names["clb"] {
			rules := item["policies"].(map[string]interface{})["rules"].([]interface{})
			rules[0].(map[string]interface{})["backends"] = fmt.Sprintf("{{ .%s.instances }}", env.names["mysql"])
		}
	}
	text, err := yaml.Marshal(doc)
	require.NoError(t, err)
	applyResp, err := client.Environment.ApplyYAML(ctx, env.spaceID, map[string]interface{}{
		"yamlContent": string(text), "dryRun": true,
	})
	require.Error(t, err)
	if applyResp != nil {
		require.Contains(t, string(applyResp.Body), "循环依赖")
	}
}

// TestYAMLSegments_Version2RequiresTemplateLayer 验证环境含未声明 layer 的模板时默认（version 2）导出被拒，
// version 1 仍可导出；version 2 的 components 段中放入资源层条目时导入被拒。
func TestYAMLSegments_Version2RequiresTemplateLayer(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()
	env := newSegmentEnv(t)

	resp, err := client.Environment.ExportYAML(ctx, env.spaceID, env.envID)
	require.NoError(t, err)
	var doc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(getString(t, resp.JSON, "yamlContent")), &doc))
	resources := doc["resources"].([]interface{})
	doc["components"] = append(doc["components"].([]interface{}), resources...)
	doc["resources"] = []interface{}{}
	misplaced, err := yaml.Marshal(doc)
	require.NoError(t, err)
	applyResp, err := client.Environment.ApplyYAML(ctx, env.spaceID, map[string]interface{}{
		"yamlContent": string(misplaced), "dryRun": true,
	})
	require.Error(t, err)
	if applyResp != nil {
		require.Contains(t, string(applyResp.Body), "belongs to resources")
	}

	tplResp, err := client.Component.RegisterTemplate(ctx, env.spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	templateID := getString(t, getMap(t, tplResp.JSON, "template"), "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)
	_, err = client.Component.CreateInstance(ctx, env.spaceID, env.envID, fixtures.NewComponentInstancePayload(templateID))
	require.NoError(t, err)

	exportResp, err := client.Environment.ExportYAML(ctx, env.spaceID, env.envID)
	require.Error(t, err)
	if exportResp != nil {
		require.Contains(t, string(exportResp.Body), "manifestVersion=1")
	}
	v1Resp, err := client.Environment.ExportYAMLWithVersion(ctx, env.spaceID, env.envID, "1")
	require.NoError(t, err)
	require.Contains(t, getString(t, v1Resp.JSON, "yamlContent"), `version: "1"`)
}
