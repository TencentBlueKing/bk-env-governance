package environment

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
	"gopkg.in/yaml.v3"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func mysqlSecretTemplate(t *testing.T) *model.ComponentTemplate {
	t.Helper()
	instanceTypes, err := json.Marshal(map[string]*componentpb.InstanceTypeDefinition{
		model.InstanceTypeManaged: {SpecSchema: mustProtoStruct(t, map[string]any{"properties": map[string]any{
			"password": map[string]any{"type": "string", "x-secret": true},
			"auth": map[string]any{"type": "object", "properties": map[string]any{
				"token": map[string]any{"type": "string", "x-secret": true},
			}},
		}})},
	})
	require.NoError(t, err)
	return &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system", Layer: "component", InstanceTypes: instanceTypes,
	}
}

func mustProtoStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

func threeSegmentFixture(t *testing.T) ([]*model.ComponentInstance, map[string]*model.ComponentTemplate) {
	t.Helper()
	clbTpl := testplugin.Template()
	clbTpl.Name = "policy-demo"
	appTpl := testapp.Template()
	cvmTpl := &model.ComponentTemplate{TemplateID: "tpl-cvm", Name: "cvm", Provider: "system", Layer: "resource"}
	mysqlTpl := mysqlSecretTemplate(t)
	templates := map[string]*model.ComponentTemplate{
		clbTpl.TemplateID: clbTpl, appTpl.TemplateID: appTpl, cvmTpl.TemplateID: cvmTpl, mysqlTpl.TemplateID: mysqlTpl,
	}
	instances := []*model.ComponentInstance{
		{Name: "cvm_group", TemplateID: "tpl-cvm", InstanceType: "managed", InputConfig: model.JSON(`{"count":2}`)},
		{Name: "clb_main", TemplateID: clbTpl.TemplateID, InstanceType: "managed", InputConfig: model.JSON(
			`{"region":"gz","policies":{"rules":[{"listener":"HTTP-80","backends":"{{ .app_svr.instance_ids }}"}]}}`)},
		{Name: "mysql_main", TemplateID: "tpl-mysql", InstanceType: "managed", InputConfig: model.JSON(
			`{"password":"p@ss","auth":{"token":"t0k","user":"root"},"port":3306}`)},
		{Name: "app_svr", TemplateID: appTpl.TemplateID, InstanceType: "managed", InputConfig: model.JSON(
			`{"carrier":{"type":"cvm","name":"cvm_group"},"db":"{{ .mysql_main.host }}"}`)},
	}
	return instances, templates
}

func TestExport_ThreeSegmentWithPoliciesAndMaskedSecrets(t *testing.T) {
	// AC-001：导出按三段组织，策略与 inputConfig 同级，密码字段脱敏
	instances, templates := threeSegmentFixture(t)
	manifest, err := buildApplyExportManifest(&model.Environment{Name: "demo"}, instances, templates, manifestVersion2)
	require.NoError(t, err)
	text, err := MarshalApplyManifest(manifest)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(text), &doc))
	assert.Equal(t, manifestVersion2, doc["version"])
	names := func(segment string) []string {
		var out []string
		for _, raw := range doc[segment].([]any) {
			out = append(out, raw.(map[string]any)["name"].(string))
		}
		return out
	}
	assert.Equal(t, []string{"clb_main", "cvm_group"}, names("resources"))
	assert.Equal(t, []string{"mysql_main"}, names("components"))
	assert.Equal(t, []string{"app_svr"}, names("applications"))

	var clb, mysql map[string]any
	for _, raw := range doc["resources"].([]any) {
		if item := raw.(map[string]any); item["name"] == "clb_main" {
			clb = item
		}
	}
	mysql = doc["components"].([]any)[0].(map[string]any)
	assert.Contains(t, clb, "policies")
	assert.NotContains(t, clb["inputConfig"], "policies")
	input := mysql["inputConfig"].(map[string]any)
	assert.Equal(t, redact.Masked, input["password"])
	assert.Equal(t, redact.Masked, input["auth"].(map[string]any)["token"])
	assert.Equal(t, "root", input["auth"].(map[string]any)["user"])
	assert.NotContains(t, text, "p@ss")

}

func TestExport_Version1SingleComponentsList(t *testing.T) {
	instances, templates := threeSegmentFixture(t)
	manifest, err := buildApplyExportManifest(&model.Environment{Name: "demo"}, instances, templates, manifestVersion1)
	require.NoError(t, err)
	text, err := MarshalApplyManifest(manifest)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(text), &doc))
	assert.Equal(t, manifestVersion1, doc["version"])
	assert.NotContains(t, doc, ManifestSegmentResources)
	assert.NotContains(t, doc, ManifestSegmentApplications)
	assert.Len(t, doc[ManifestSegmentComponents], 4)
	assert.NotContains(t, text, "p@ss")

	parsed, err := ParseApplyManifest(text)
	require.NoError(t, err)
	for _, c := range parsed.Components {
		assert.Empty(t, c.Segment)
	}
}

func TestExport_Version2RejectsTemplatesWithoutLayer(t *testing.T) {
	instances, templates := threeSegmentFixture(t)
	templates["tpl-cvm"].Layer = ""
	templates["tpl-mysql"].Layer = ""

	_, err := buildApplyExportManifest(&model.Environment{Name: "demo"}, instances, templates, manifestVersion2)
	require.ErrorIs(t, err, errManifestLayerUndeclared)
	assert.Contains(t, err.Error(), "cvm, mysql")

	_, err = buildApplyExportManifest(&model.Environment{Name: "demo"}, instances, templates, manifestVersion1)
	require.NoError(t, err)
}

func TestExport_Version2EmptyEnvironmentRoundTrip(t *testing.T) {
	manifest, err := buildApplyExportManifest(&model.Environment{Name: "demo"}, nil, nil, manifestVersion2)
	require.NoError(t, err)
	text, err := MarshalApplyManifest(manifest)
	require.NoError(t, err)
	assert.Contains(t, text, "resources: []")
	assert.Contains(t, text, "components: []")
	assert.Contains(t, text, "applications: []")

	parsed, err := ParseApplyManifest(text)
	require.NoError(t, err)
	assert.Empty(t, parsed.Components)
}

func TestParseApplyManifest_ThreeSegments(t *testing.T) {
	instances, templates := threeSegmentFixture(t)
	manifest, err := buildApplyExportManifest(&model.Environment{Name: "demo"}, instances, templates, manifestVersion2)
	require.NoError(t, err)
	text, err := MarshalApplyManifest(manifest)
	require.NoError(t, err)

	parsed, err := ParseApplyManifest(text)
	require.NoError(t, err)
	require.Len(t, parsed.Components, 4)
	segments := map[string]string{}
	for _, c := range parsed.Components {
		segments[c.Name] = c.Segment
	}
	assert.Equal(t, map[string]string{
		"cvm_group": ManifestSegmentResources, "clb_main": ManifestSegmentResources,
		"mysql_main": ManifestSegmentComponents, "app_svr": ManifestSegmentApplications,
	}, segments)
}

func TestParseApplyManifest_VersionBoundary(t *testing.T) {
	const header = "kind: Environment\nmetadata:\n  name: demo\n"
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"v1 拒绝 resources 段", `version: "1"` + "\n" + header + "components: []\nresources: []\n",
			`top-level resources requires manifest version "2"`},
		{"v1 拒绝 applications 段", `version: "1"` + "\n" + header + "components: []\napplications: []\n",
			`top-level applications requires manifest version "2"`},
		{"v1 必须有 components", `version: "1"` + "\n" + header, "missing required field: components"},
		{"v2 拒绝未知顶层字段", `version: "2"` + "\n" + header + "components: []\nextras: []\n",
			`unknown top-level field "extras"`},
		{"v2 至少一段", `version: "2"` + "\n" + header, "missing required field: resources, components or applications"},
		{"未知版本", `version: "3"` + "\n" + header + "components: []\n", `unsupported manifest version "3"`},
		{"缺少版本", header + "components: []\n", "missing required field: version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseApplyManifest(tt.yaml)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}

	_, err := ParseApplyManifest(`version: "2"` + "\n" + header + "resources: []\n")
	require.NoError(t, err)
}

func TestParseApplyManifest_ApplicationPoliciesRejected(t *testing.T) {
	_, err := ParseApplyManifest(`version: "2"
kind: Environment
metadata:
  name: demo
applications:
  - name: app_svr
    componentRef: demo-app
    provider: system
    instanceType: managed
    policies:
      rules: []
`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must not declare policies")
}

func TestValidateManifestLayer(t *testing.T) {
	appTpl := testapp.Template()
	resourceTpl := &model.ComponentTemplate{Name: "cvm", Layer: "resource"}
	componentTpl := &model.ComponentTemplate{Name: "mysql", Layer: "component"}
	undeclaredTpl := &model.ComponentTemplate{Name: "legacy"}
	entry := func(segment string) *ApplyManifestComponent {
		return &ApplyManifestComponent{Name: "x", Segment: segment}
	}

	// version 2：三段都与模板层级一一对应，components 段不再例外
	require.NoError(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentApplications), appTpl))
	require.NoError(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentResources), resourceTpl))
	require.NoError(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentComponents), componentTpl))
	require.Error(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentComponents), appTpl))
	require.Error(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentComponents), resourceTpl))
	require.Error(t, validateManifestLayer(manifestVersion2, entry(ManifestSegmentApplications), resourceTpl))
	err := validateManifestLayer(manifestVersion2, entry(ManifestSegmentComponents), undeclaredTpl)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `use manifest version "1"`)

	// version 1：不区分层级
	for _, tpl := range []*model.ComponentTemplate{appTpl, resourceTpl, undeclaredTpl} {
		require.NoError(t, validateManifestLayer(manifestVersion1, entry(""), tpl))
	}
}

func TestRestoreMaskedSecrets(t *testing.T) {
	tpl := mysqlSecretTemplate(t)
	existing := &model.ComponentInstance{InputConfig: model.JSON(`{"password":"old","auth":{"token":"tok"}}`)}

	component := &ApplyManifestComponent{Name: "mysql_main", InstanceType: "managed", InputConfig: map[string]any{
		"password": redact.Masked, "auth": map[string]any{"token": redact.Masked}, "port": 3306,
	}}
	require.NoError(t, restoreMaskedSecrets(component, tpl, existing))
	assert.Equal(t, "old", component.InputConfig["password"])
	assert.Equal(t, "tok", component.InputConfig["auth"].(map[string]any)["token"])

	// 导入到新环境：没有可沿用的值，移除占位字段
	fresh := &ApplyManifestComponent{Name: "mysql_main", InstanceType: "managed", InputConfig: map[string]any{
		"password": redact.Masked, "port": 3306,
	}}
	require.NoError(t, restoreMaskedSecrets(fresh, tpl, nil))
	assert.NotContains(t, fresh.InputConfig, "password")
	assert.Equal(t, 3306, fresh.InputConfig["port"])
}

func TestValidateApplyManifestComponents_ReferenceCycleRejected(t *testing.T) {
	// AC-004：YAML 中 clb_main 与 app_web 相互引用 → 导入被拒绝并提示成环
	plain := &model.ComponentTemplate{TemplateID: "tpl-plain", ComponentType: "plain"}
	clbTpl := testplugin.Template()
	manifest := &ApplyManifest{Components: []ApplyManifestComponent{
		{
			Name: "clb_main", Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"region": "gz"},
			Policies: map[string]any{"rules": []any{
				map[string]any{"listener": "HTTP-80", "backends": "{{ .app_web.service_endpoints }}"},
			}},
			Dependencies: []ManifestDependency{{ComponentRef: "app_web", IsRequired: true}},
		},
		{
			Name: "app_web", Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig:  map[string]any{"lb": "{{ .clb_main.load_balancer_id }}"},
			Dependencies: []ManifestDependency{{ComponentRef: "clb_main", IsRequired: true}},
		},
	}}
	err := NewService().validateApplyManifestComponents(context.Background(), "", manifest, nil,
		map[string]*model.ComponentTemplate{"clb_main": clbTpl, "app_web": plain})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")
}

func TestValidateApplyManifestComponents_OmittedPoliciesNotCountedInDAG(t *testing.T) {
	// clb_main 已有策略引用 app_web，YAML 中不再声明 policies：导入后策略被移除，成环判断不得沿用旧策略
	plain := &model.ComponentTemplate{TemplateID: "tpl-plain", ComponentType: "plain"}
	clbTpl := testplugin.Template()
	existing := []*model.ComponentInstance{{
		Name: "clb_main", ComponentID: "cmp-clb", TemplateID: clbTpl.TemplateID, InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(
			`{"region":"gz","policies":{"rules":[{"listener":"HTTP-80","backends":"{{ .app_web.service_endpoints }}"}]}}`),
	}}
	manifest := &ApplyManifest{Components: []ApplyManifestComponent{
		{
			Name: "clb_main", Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"region": "gz"},
		},
		{
			Name: "app_web", Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"lb": "{{ .clb_main.load_balancer_id }}"},
		},
	}}
	err := NewService().validateApplyManifestComponents(context.Background(), "", manifest, existing,
		map[string]*model.ComponentTemplate{"clb_main": clbTpl, "app_web": plain})
	require.NoError(t, err)
}
