package environment

import (
	"strings"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
)

func TestParseApplyManifest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		yaml       string
		wantErr    string
		wantCount  int
		wantName   string
		wantClears bool
	}{
		{
			name: "new format",
			yaml: `version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
`,
			wantCount: 1,
			wantName:  "demo",
		},
		{
			name: "null components means empty desired set",
			yaml: `version: "1"
kind: Environment
metadata: {name: demo}
components: null
`,
			wantCount: 0,
			wantName:  "demo",
		},
		{
			name: "empty components means empty desired set",
			yaml: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			wantCount: 0,
			wantName:  "demo",
		},
		{
			name: "missing components rejected",
			yaml: `version: "1"
kind: Environment
metadata: {name: demo}
`,
			wantErr: "components",
		},
		{
			name: "legacy environment rejected",
			yaml: `version: "1"
kind: Environment
environment: {name: demo}
components: []
`,
			wantErr: "metadata",
		},
		{
			name: "top-level config rejected",
			yaml: `version: "1"
kind: Environment
metadata: {name: demo}
config: {}
components: []
`,
			wantErr: "config",
		},
		{
			name: "metadata config rejected",
			yaml: `version: "1"
kind: Environment
metadata:
  name: demo
  config: {}
components: []
`,
			wantErr: "metadata.config",
		},
		{
			name: "ordinary unknown and componentType ignored",
			yaml: `version: "1"
kind: Environment
future: true
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
    componentType: mysql
    future: true
`,
			wantCount: 1,
			wantName:  "demo",
		},
		{
			name: "metadata omissions normalize to clear",
			yaml: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			wantCount:  0,
			wantName:   "demo",
			wantClears: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseApplyManifest(tt.yaml)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantName, got.Metadata.Name)
			require.Len(t, got.Components, tt.wantCount)
			require.True(t, got.ComponentsPresent)
			if tt.wantClears {
				require.Empty(t, got.Metadata.DisplayName)
				require.Empty(t, got.Metadata.Description)
				require.Empty(t, got.Metadata.Labels)
				require.Empty(t, got.Metadata.Annotations)
			}
		})
	}
}

func TestParseApplyManifestSizeBoundary(t *testing.T) {
	t.Parallel()
	base := `version: "1"
kind: Environment
metadata: {name: demo}
components: []
padding: `
	exact := base + strings.Repeat("x", maxApplyManifestBytes-len(base))
	_, err := ParseApplyManifest(exact)
	require.NoError(t, err)

	_, err = ParseApplyManifest(exact + "x")
	require.ErrorContains(t, err, "4 MiB")
}

func TestParseApplyManifestRejectsDuplicateNamesAndMissingIdentity(t *testing.T) {
	t.Parallel()
	_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: duplicate
    componentRef: mysql
    provider: system
    instanceType: managed
  - name: duplicate
    componentRef: redis
    provider: system
    instanceType: managed
`)
	require.ErrorContains(t, err, "duplicate")

	_, err = ParseApplyManifest(`version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: missing
`)
	require.ErrorContains(t, err, "componentRef")
}

func TestParseApplyManifestRejectsMultipleDocuments(t *testing.T) {
	_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata: {name: demo}
components: []
---
version: "1"
kind: Environment
metadata: {name: ignored}
components: []
`)

	require.ErrorContains(t, err, "multiple YAML documents")
}

func TestParseApplyManifestUsesIdentifierComponentNameRule(t *testing.T) {
	for _, valid := range []string{"app", "mysql_main", "MYSQL_01"} {
		t.Run("valid_"+valid, func(t *testing.T) {
			require.NoError(t, validateApplyManifest(applyManifestWithComponentName(valid)))
		})
	}
	for name, invalid := range map[string]string{
		"hyphen":  "mysql-main",
		"space":   "mysql main",
		"newline": "mysql\nmain",
		"ansi":    "mysql\x1b[31m",
		"bidi":    "mysql\u202emain",
	} {
		t.Run(name, func(t *testing.T) {
			err := validateApplyManifest(applyManifestWithComponentName(invalid))
			require.ErrorContains(t, err, "invalid component name")
		})
	}
}

func TestParseApplyManifestRejectsUnsafeComponentRefAndProvider(t *testing.T) {
	for name, invalid := range map[string]string{
		"ref_esc":      "mysql\x1b[31m",
		"ref_newline":  "mysql\nref",
		"ref_bidi":     "mysql\u202eref",
		"prov_esc":     "sys\x1b[31m",
		"prov_newline": "sys\nprov",
		"prov_bidi":    "sys\u202eprov",
	} {
		t.Run(name, func(t *testing.T) {
			manifest := applyManifestWithComponentName("app")
			if strings.HasPrefix(name, "ref_") {
				manifest.Components[0].ComponentRef = invalid
			} else {
				manifest.Components[0].Provider = invalid
			}
			err := validateApplyManifest(manifest)
			require.Error(t, err)
			if strings.HasPrefix(name, "ref_") {
				require.ErrorContains(t, err, "invalid componentRef")
			} else {
				require.ErrorContains(t, err, "invalid provider")
			}
			require.NotContains(t, err.Error(), "\x1b")
			require.NotContains(t, err.Error(), "\nref")
			require.NotContains(t, err.Error(), "\nprov")
			require.NotContains(t, err.Error(), "\u202e")
		})
	}
}

func applyManifestWithComponentName(name string) *ApplyManifest {
	return &ApplyManifest{
		Version:  manifestVersion1,
		Kind:     ManifestKindEnvironment,
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: name, ComponentRef: "mysql", Provider: "system",
			InstanceType: model.InstanceTypeManaged,
		}},
		ComponentsPresent: true,
	}
}

func TestParseApplyManifestBcsProject(t *testing.T) {
	t.Parallel()

	t.Run("non-empty string", func(t *testing.T) {
		t.Parallel()
		got, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
  bcsProject: alpha
components: []
`)
		require.NoError(t, err)
		require.Equal(t, "alpha", got.Metadata.BcsProject)
	})

	t.Run("omitted field is unspecified", func(t *testing.T) {
		t.Parallel()
		got, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
components: []
`)
		require.NoError(t, err)
		require.Empty(t, got.Metadata.BcsProject)
	})

	t.Run("empty string rejected", func(t *testing.T) {
		t.Parallel()
		_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
  bcsProject: ""
components: []
`)
		require.ErrorContains(t, err, "metadata.bcsProject must not be empty")
		require.ErrorContains(t, err, "omit the field")
	})

	t.Run("null value reported as empty rather than type error", func(t *testing.T) {
		t.Parallel()
		_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
  bcsProject:
components: []
`)
		require.ErrorContains(t, err, "metadata.bcsProject must not be empty")
		require.NotContains(t, err.Error(), "must be a string")
	})

	t.Run("mapping value fails YAML decode", func(t *testing.T) {
		t.Parallel()
		_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
  bcsProject:
    projectCode: alpha
components: []
`)
		require.Error(t, err)
		require.ErrorContains(t, err, "invalid manifest")
	})

	t.Run("non-string scalar rejected", func(t *testing.T) {
		t.Parallel()
		_, err := ParseApplyManifest(`version: "1"
kind: Environment
metadata:
  name: demo
  bcsProject: 123
components: []
`)
		require.ErrorContains(t, err, "metadata.bcsProject must be a string")
	})
}

func TestBuildApplyExportManifestBcsProject(t *testing.T) {
	t.Parallel()

	t.Run("writes metadata.bcsProject when set", func(t *testing.T) {
		t.Parallel()
		manifest, err := buildApplyExportManifest(
			&model.Environment{Name: "demo", BcsProjectCode: "alpha"},
			nil,
			nil,
			manifestVersion2,
		)
		require.NoError(t, err)
		require.Equal(t, "alpha", manifest.Metadata.BcsProject)
		yamlText, err := MarshalApplyManifest(manifest)
		require.NoError(t, err)
		require.Contains(t, yamlText, "bcsProject: alpha")
	})

	t.Run("omits metadata.bcsProject when empty", func(t *testing.T) {
		t.Parallel()
		manifest, err := buildApplyExportManifest(
			&model.Environment{Name: "demo"},
			nil,
			nil,
			manifestVersion2,
		)
		require.NoError(t, err)
		require.Empty(t, manifest.Metadata.BcsProject)
		yamlText, err := MarshalApplyManifest(manifest)
		require.NoError(t, err)
		require.NotContains(t, yamlText, "bcsProject")
	})
}

func TestBuildApplyExportManifestUsesNewFormatAndTemplateIdentity(t *testing.T) {
	t.Parallel()
	envID := uint64(10)
	env := &model.Environment{
		BaseModel:   model.BaseModel{ID: envID},
		Name:        "demo",
		DisplayName: "Demo",
		Description: "description",
		Labels:      model.StringMap{"tier": "test"},
		Annotations: model.StringMap{"owner": "team"},
		Config:      model.EnvironmentConfig{Namespace: "must-not-export"},
	}
	instance := &model.ComponentInstance{
		EnvironmentID: &envID,
		TemplateID:    "tpl-1",
		Name:          "mysql_main",
		DisplayName:   "MySQL",
		InstanceType:  model.InstanceTypeManaged,
		InputConfig:   model.JSON(`{"size":"small"}`),
	}
	manifest, err := buildApplyExportManifest(
		env,
		[]*model.ComponentInstance{instance},
		map[string]*model.ComponentTemplate{
			"tpl-1": {TemplateID: "tpl-1", Name: "mysql", Provider: "system"},
		},
		manifestVersion1,
	)
	require.NoError(t, err)
	yamlText, err := MarshalApplyManifest(manifest)
	require.NoError(t, err)
	require.Contains(t, yamlText, "metadata:")
	require.Contains(t, yamlText, "componentRef: mysql")
	require.NotContains(t, yamlText, "environment:")
	require.NotContains(t, yamlText, "componentType")
	require.NotContains(t, yamlText, "must-not-export")
	_, err = ParseApplyManifest(yamlText)
	require.NoError(t, err)
}
