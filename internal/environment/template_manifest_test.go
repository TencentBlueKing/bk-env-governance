package environment

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
)

const templateTestManifest = `version: "2"
kind: Environment
metadata: {}
resources:
  - name: db
    provider: mysql
    componentRef: mysql
    instanceType: managed
    inputConfig:
      size: '{{ templateVar "size" }}'
      active: '{{ templateVar "active" }}'
      value: '{{ templateVar "value" }}'
components: []
applications: []
`

func TestRenderTemplateManifest(t *testing.T) {
	content := strings.Replace(templateTestManifest, "components: []", `
      items:
        - ' {{ templateVar "size" }} '
        - 'release-${var.size}'
        - '{{ .__env.name }}'
        - '{{ configSetFile "game/start.sh" }}'
components: []
`, 1)
	variables := []*pb.TemplateVariable{
		{Name: "size", Type: "number", DefaultValue: "4"},
		{Name: "active", Type: "boolean", DefaultValue: "false"},
		{Name: "value", Type: "string", Required: true},
	}
	_, err := parseTemplateManifest(content, variables)
	require.NoError(t, err)
	_, err = renderTemplateManifest(templateTestManifest, variables, nil, ApplyManifestMetadata{Name: "demo"})
	require.ErrorContains(t, err, "value")
	manifest, err := renderTemplateManifest(content, variables,
		map[string]string{"value": "a\nversion: injected"}, ApplyManifestMetadata{Name: "demo"})
	require.NoError(t, err)
	require.Equal(t, "demo", manifest.Metadata.Name)
	require.EqualValues(t, 4, manifest.Components[0].InputConfig["size"])
	require.Equal(t, false, manifest.Components[0].InputConfig["active"])
	require.Equal(t, "a\nversion: injected", manifest.Components[0].InputConfig["value"])
	items := manifest.Components[0].InputConfig["items"].([]any)
	require.EqualValues(t, 4, items[0])
	require.Equal(t, "release-${var.size}", items[1])
	require.Equal(t, "{{ .__env.name }}", items[2])
	require.Equal(t, `{{ configSetFile "game/start.sh" }}`, items[3])
	_, err = parseTemplateManifest(templateTestManifest, append(variables, variables[0]))
	require.ErrorContains(t, err, "duplicate")
	_, err = parseTemplateManifest(templateTestManifest, []*pb.TemplateVariable{{Name: "size", Type: "number", DefaultValue: "bad"}})
	require.ErrorContains(t, err, "number")
}

func TestTemplateRejectsSensitiveDefaults(t *testing.T) {
	variables := []*pb.TemplateVariable{
		{Name: "size", Type: "number", DefaultValue: "4"},
		{Name: "active", Type: "boolean", DefaultValue: "false"},
		{Name: "value", Type: "string", Sensitive: true, Required: true},
	}
	_, err := parseTemplateManifest(templateTestManifest, variables)
	require.NoError(t, err)

	variables[2].DefaultValue = "private-default-canary"
	_, err = parseTemplateManifest(templateTestManifest, variables)
	require.ErrorContains(t, err, "敏感变量")
	require.NotContains(t, err.Error(), "private-default-canary")
}

func TestTemplateRejectsInvalidVariableReferencesWithPath(t *testing.T) {
	variables := []*pb.TemplateVariable{
		{Name: "size", Type: "number"},
		{Name: "active", Type: "boolean"},
		{Name: "value", Type: "string"},
	}
	for _, tt := range []struct{ name, old, updated, path, message string }{
		{"未声明", `templateVar "value"`, `templateVar "unknown"`, "resources[0].inputConfig.value", "未声明"},
		{"保留名称", `templateVar "value"`, `templateVar "__proto__"`, "resources[0].inputConfig.value", "保留名称"},
		{"嵌入文本", `'{{ templateVar "value" }}'`, `'prefix-{{ templateVar "value" }}'`,
			"resources[0].inputConfig.value", "整个值"},
		{"缺少引号", `templateVar "value"`, `templateVar value`, "resources[0].inputConfig.value", "整个值"},
		{"不支持管道", `templateVar "value"`, `templateVar "value" | lower`,
			"resources[0].inputConfig.value", "整个值"},
		{"组件标识", `name: db`, `name: '{{ templateVar "value" }}'`, "resources[0].name", "inputConfig"},
		{"环境元数据", `metadata: {}`, `metadata: {name: '{{ templateVar "value" }}'}`, "metadata.name", "inputConfig"},
		{"不支持策略", "    inputConfig:", "    policies:\n      name: '{{ templateVar \"value\" }}'\n    inputConfig:",
			"resources[0].policies.name", "inputConfig"},
		{"不支持内嵌策略", "    inputConfig:", "    inputConfig:\n      policies:\n        name: '{{ templateVar \"value\" }}'",
			"resources[0].inputConfig.policies.name", "inputConfig"},
		{"不支持内嵌钩子", "    inputConfig:", "    inputConfig:\n      hooks:\n        - '{{ templateVar \"value\" }}'",
			"resources[0].inputConfig.hooks[0]", "inputConfig"},
		{"不通过 YAML 合并键注入", "    inputConfig:", "    inputConfig:\n      <<:\n        key: '{{ templateVar \"value\" }}'",
			"resources[0].inputConfig.<<.key", "inputConfig"},
		{"不支持映射键", `      size:`, `      '{{ templateVar "value" }}':`, "resources[0].inputConfig", "键"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			manifest := strings.Replace(templateTestManifest, tt.old, tt.updated, 1)
			_, err := parseTemplateManifest(manifest, variables)
			require.ErrorContains(t, err, tt.path)
			require.ErrorContains(t, err, tt.message)
		})
	}
}

func TestTemplateRejectsNamesDroppedByHTTPClient(t *testing.T) {
	for _, name := range []string{"__proto__", "constructor", "prototype"} {
		t.Run(name, func(t *testing.T) {
			_, err := templateValues([]*pb.TemplateVariable{{Name: name, Type: "string"}}, nil, true)
			require.ErrorContains(t, err, "保留名称")
		})
	}
}

func TestExtractTemplateVariablesUsesSameReferenceRules(t *testing.T) {
	content := strings.Replace(templateTestManifest, "components: []", `
      copy: '{{ templateVar "size" }}'
      literal: '${var.old}'
      builtin: '{{ .__env.name }}'
components: []
`, 1)
	root, err := templateYAML(content)
	require.NoError(t, err)
	variables, err := extractTemplateVariables(root)
	require.NoError(t, err)
	require.Len(t, variables, 3)
	require.Equal(t, "size", variables[0].GetName())
	require.Equal(t, "active", variables[1].GetName())
	require.Equal(t, "value", variables[2].GetName())

	content = strings.Replace(content, `copy: '{{`, `copy: 'prefix-{{`, 1)
	root, err = templateYAML(content)
	require.NoError(t, err)
	_, err = extractTemplateVariables(root)
	require.ErrorContains(t, err, "resources[0].inputConfig.copy")
}
