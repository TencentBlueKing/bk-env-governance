// Package environment provides package functionality.
package environment

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

type createFailingComponentStore struct {
	*mockComponentInstanceStore
	failOnRef string
}

func (m *createFailingComponentStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	if instance != nil && instance.Name == m.failOnRef {
		return errors.New("injected create failure")
	}
	return m.mockComponentInstanceStore.Create(ctx, instance)
}

func TestParseManifest_Valid(t *testing.T) {
	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: my-env\n" +
		`  displayName: "My Env"` + "\n" +
		"components: []\n"
	m, err := ParseManifest(y)
	require.NoError(t, err)
	assert.Equal(t, manifestVersion1, m.Version)
	assert.Equal(t, ManifestKindEnvironment, m.Kind)
	assert.Equal(t, "my-env", m.Environment.Name)
	assert.Empty(t, m.Components)
}

func TestParseManifest_MissingVersion(t *testing.T) {
	_, err := ParseManifest("kind: Environment\n" +
		"environment:\n" +
		"  name: x\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "version")
}

func TestParseManifest_UnsupportedVersion(t *testing.T) {
	_, err := ParseManifest(`version: "99"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: x\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported manifest version")
}

func TestParseManifest_WrongKind(t *testing.T) {
	_, err := ParseManifest(`version: "1"` + "\n" +
		"kind: Other\n" +
		"environment:\n" +
		"  name: x\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid kind")
}

func TestParseManifest_MissingEnvName(t *testing.T) {
	_, err := ParseManifest(`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		`  displayName: "x"` + "\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "environment.name")
}

func TestParseManifest_InvalidYAML(t *testing.T) {
	_, err := ParseManifest(":\n  bad")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "YAML")
}

func TestParseManifest_ComponentRequiredFields(t *testing.T) {
	_, err := ParseManifest(`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: e\n" +
		"components:\n" +
		"  - name: only\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "componentRef")
}

func TestMarshalManifest_RoundTrip(t *testing.T) {
	m := &EnvironmentManifest{
		Version: manifestVersion1,
		Kind:    ManifestKindEnvironment,
		Environment: ManifestEnvironment{
			Name:        "demo",
			DisplayName: "Demo",
			Labels:      map[string]string{"k": "v"},
		},
		Components: []ManifestComponent{
			{Name: "db", ComponentRef: "db", Provider: "system", ComponentType: "mysql"},
		},
	}
	out, err := MarshalManifest(m)
	require.NoError(t, err)
	parsed, err := ParseManifest(out)
	require.NoError(t, err)
	assert.Equal(t, m.Environment.Name, parsed.Environment.Name)
	assert.Len(t, parsed.Components, 1)
	assert.Equal(t, "db", parsed.Components[0].ComponentRef)
}

func TestBuildManifestFromEnvironment_ExcludesRuntime(t *testing.T) {
	envID := uint64(10)
	depJSON := []byte(`[{"component_ref":"redis","is_required":true}]`)
	inst := &model.ComponentInstance{
		ComponentID:       "cmp-1",
		Name:              "mysql",
		DisplayName:       "MySQL",
		Description:       "db",
		Provider:          "system",
		ComponentType:     "mysql",
		InstanceType:      "managed",
		Status:            model.StatusRunning,
		HealthStatus:      model.HealthStatusHealthy,
		InputConfig:       []byte(`{"port":3306}`),
		Dependencies:      depJSON,
		EnvironmentID:     &envID,
		OutputValues:      []byte(`{"host":"h"}`),
		HasPendingChanges: false,
	}
	env := &model.Environment{
		Name:        "env-a",
		DisplayName: "Env A",
		Description: "desc",
		Labels:      model.StringMap{"app": "demo"},
	}
	m := buildManifestFromEnvironment(env, []*model.ComponentInstance{inst})
	require.NotNil(t, m)
	assert.Equal(t, "env-a", m.Environment.Name)
	require.Len(t, m.Components, 1)
	c := m.Components[0]
	assert.Equal(t, "mysql", c.ComponentRef)
	assert.Equal(t, "system", c.Provider)
	assert.Equal(t, "mysql", c.ComponentType)
	assert.Equal(t, float64(3306), c.InputConfig["port"])
	assert.Len(t, c.Dependencies, 1)
	assert.Equal(t, "redis", c.Dependencies[0].ComponentRef)
}

func TestBuildManifestFromEnvironment_SkipsPendingRemove(t *testing.T) {
	envID := uint64(1)
	keep := &model.ComponentInstance{
		ComponentID:   "k1",
		Name:          "a",
		Provider:      "system",
		ComponentType: "mysql",
		EnvironmentID: &envID,
	}
	pr := &model.ComponentInstance{
		ComponentID:       "p1",
		Name:              "gone",
		Provider:          "system",
		ComponentType:     "redis",
		EnvironmentID:     &envID,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
	}
	env := &model.Environment{Name: "e"}
	m := buildManifestFromEnvironment(env, []*model.ComponentInstance{keep, pr})
	require.Len(t, m.Components, 1)
	assert.Equal(t, "a", m.Components[0].ComponentRef)
}

func TestResolveTemplates_AllPresent(t *testing.T) {
	store := newMockComponentTemplateStore()
	store.byProviderType["system\x00mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-m",
		Provider:      "system",
		ComponentType: "mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
	}
	comps := []ManifestComponent{
		{Name: "db", ComponentRef: "db", Provider: "system", ComponentType: "mysql"},
	}
	m, err := resolveTemplates(context.Background(), store, comps)
	require.NoError(t, err)
	assert.Equal(t, "tpl-m", m["db"])
}

func TestResolveTemplates_PartialMissing(t *testing.T) {
	store := newMockComponentTemplateStore()
	store.byProviderType["system\x00mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-m", Status: model.StatusPublished, Enabled: true,
	}
	comps := []ManifestComponent{
		{Name: "db", ComponentRef: "db", Provider: "system", ComponentType: "mysql"},
		{Name: "x", ComponentRef: "x", Provider: "system", ComponentType: "redis"},
	}
	_, err := resolveTemplates(context.Background(), store, comps)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "redis")
	assert.Contains(t, err.Error(), "(ref \"x\")")
}

func TestResolveTemplates_AllMissing(t *testing.T) {
	store := newMockComponentTemplateStore()
	comps := []ManifestComponent{
		{Name: "a", ComponentRef: "a", Provider: "system", ComponentType: "mysql"},
		{Name: "b", ComponentRef: "b", Provider: "system", ComponentType: "redis"},
	}
	_, err := resolveTemplates(context.Background(), store, comps)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mysql")
	assert.Contains(t, err.Error(), "redis")
}

func TestResolveTemplates_NotPublished(t *testing.T) {
	store := newMockComponentTemplateStore()
	store.byProviderType["system\x00mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-m", Status: "draft", Enabled: true,
	}
	_, err := resolveTemplates(context.Background(), store, []ManifestComponent{
		{Name: "db", ComponentRef: "db", Provider: "system", ComponentType: "mysql"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no published template")
}

func TestBuildSaveCanvasRequest(t *testing.T) {
	m := &EnvironmentManifest{
		Components: []ManifestComponent{
			{
				Name: "db", ComponentRef: "db", Provider: "system", ComponentType: "mysql",
				DisplayName: "DB",
				InputConfig: map[string]interface{}{"a": "b"},
				Dependencies: []ManifestDependency{
					{ComponentRef: "cache", IsRequired: true},
				},
			},
		},
	}
	specs, err := buildSaveCanvasRequest(m, map[string]string{"db": "tpl-m"})
	require.NoError(t, err)
	require.Len(t, specs, 1)
	assert.Equal(t, "tpl-m", specs[0].TemplateId)
	assert.Equal(t, "db", specs[0].ComponentRef)
	assert.Equal(t, "cache", specs[0].Dependencies[0].ComponentRef)
	require.NotNil(t, specs[0].InputConfig)
	assert.Equal(t, "b", specs[0].InputConfig.AsMap()["a"])
}

func TestExportEnvironment_NotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	envStoreInst := newMockEnvStore()
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(newMockComponentInstanceStore()),
	)
	_, err := svc.ExportEnvironment(context.Background(), &pb.ExportEnvironmentRequest{
		SpaceId: "space-001", EnvironmentId: "missing",
	})
	require.Error(t, err)
	st, ok := grpcstatus.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.NotFound, st.Code())
}

func TestExportEnvironment_Success(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	envStoreInst := newMockEnvStore()
	envID := uint64(100)
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envID},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "prod",
		DisplayName:   "Prod",
	}
	compStore := newMockComponentInstanceStore()
	compStore.instances["c1"] = &model.ComponentInstance{
		ComponentID: "c1", Name: "db",
		Provider: "system", ComponentType: "mysql",
		InputConfig: []byte(`{"x":1}`), EnvironmentID: &envID,
	}
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(compStore),
	)
	resp, err := svc.ExportEnvironment(context.Background(), &pb.ExportEnvironmentRequest{
		SpaceId: "space-001", EnvironmentId: "env-001",
	})
	require.NoError(t, err)
	require.Contains(t, resp.YamlContent, "prod")
	require.Contains(t, resp.YamlContent, "componentRef: db")
	assert.NotContains(t, strings.ToLower(resp.YamlContent), "healthstatus")
}

func importTestService(
	spaceID string,
	tpl *model.ComponentTemplate,
) (*Service, *mockEnvStore, *mockComponentInstanceStore) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces[spaceID] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: spaceID}
	envStoreInst := newMockEnvStore()
	compStore := newMockComponentInstanceStore()
	tplStore := newMockComponentTemplateStore()
	tplStore.templates[tpl.TemplateID] = tpl
	tplStore.byProviderType[tpl.Provider+"\x00"+tpl.ComponentType] = tpl
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(compStore),
		WithComponentTemplateStore(tplStore),
		WithDepValidator(depgraph.NewValidator()),
	)
	return svc, envStoreInst, compStore
}

func TestImportEnvironment_Success(t *testing.T) {
	tpl := &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Provider:      "system",
		ComponentType: "mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		Category:      "db",
		Version:       "1",
	}
	svc, envSt, _ := importTestService("space-001", tpl)
	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: imported-env\n" +
		`  displayName: "Imported"` + "\n" +
		"components:\n" +
		"  - name: db1\n" +
		"    componentRef: db\n" +
		"    provider: system\n" +
		"    componentType: mysql\n"
	resp, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y})
	require.NoError(t, err)
	require.NotNil(t, resp.Environment)
	assert.Equal(t, "imported-env", resp.Environment.Name)
	assert.NotEmpty(t, envSt.envs[resp.Environment.EnvironmentId])
}

func TestImportEnvironment_NameOverride(t *testing.T) {
	tpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Category: "db", Version: "1",
	}
	svc, envSt, _ := importTestService("space-001", tpl)
	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: old-name\n" +
		`  displayName: "Old"` + "\n" +
		"components: []\n"
	resp, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y, Name: "new-name", DisplayName: "New Title",
	})
	require.NoError(t, err)
	assert.Equal(t, "new-name", resp.Environment.Name)
	e := envSt.envs[resp.Environment.EnvironmentId]
	require.NotNil(t, e)
	assert.Equal(t, "new-name", e.Name)
}

func TestImportEnvironment_InvalidYAML(t *testing.T) {
	tpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Version: "1",
	}
	svc, envSt, _ := importTestService("space-001", tpl)
	_, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: "not: [[",
	})
	require.Error(t, err)
	st, _ := grpcstatus.FromError(err)
	assert.Equal(t, codes.InvalidArgument, st.Code())
	assert.Len(t, envSt.envs, 0)
}

func TestImportEnvironment_NameConflict(t *testing.T) {
	tpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Version: "1",
	}
	svc, envSt, _ := importTestService("space-001", tpl)
	envSt.envs["existing"] = &model.Environment{
		BaseModel: model.BaseModel{ID: 50}, EnvironmentID: "existing",
		SpaceID: "space-001", Name: "taken",
	}
	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: taken\n" +
		"components: []\n"
	_, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y,
	})
	require.Error(t, err)
	st, _ := grpcstatus.FromError(err)
	assert.Equal(t, codes.AlreadyExists, st.Code())
}

func TestImportEnvironment_TemplateMissing(t *testing.T) {
	tpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Version: "1",
	}
	svc, envSt, _ := importTestService("space-001", tpl)
	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: imp-1\n" +
		"components:\n" +
		"  - name: x\n" +
		"    componentRef: x\n" +
		"    provider: system\n" +
		"    componentType: redis\n"
	_, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y,
	})
	require.Error(t, err)
	st, _ := grpcstatus.FromError(err)
	assert.Equal(t, codes.InvalidArgument, st.Code())
	assert.Len(t, envSt.envs, 0)
}

func TestImportEnvironment_SaveCanvasFailureRollsBack(t *testing.T) {
	mysqlTpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Category: "db", Version: "1",
	}
	redisTpl := &model.ComponentTemplate{
		TemplateID: "tpl-redis", Provider: "system", ComponentType: "redis",
		Status: model.StatusPublished, Enabled: true, Category: "cache", Version: "1",
	}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	envStoreInst := newMockEnvStore()
	compStore := newMockComponentInstanceStore()
	tplStore := newMockComponentTemplateStore()
	tplStore.templates[mysqlTpl.TemplateID] = mysqlTpl
	tplStore.templates[redisTpl.TemplateID] = redisTpl
	tplStore.byProviderType["system\x00mysql"] = mysqlTpl
	tplStore.byProviderType["system\x00redis"] = redisTpl
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(compStore),
		WithComponentTemplateStore(tplStore),
		WithDepValidator(depgraph.NewValidator()),
	)

	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: cycle-env\n" +
		"components:\n" +
		"  - name: a\n" +
		"    componentRef: a\n" +
		"    provider: system\n" +
		"    componentType: mysql\n" +
		"    dependencies:\n" +
		"      - componentRef: b\n" +
		"        isRequired: true\n" +
		"  - name: b\n" +
		"    componentRef: b\n" +
		"    provider: system\n" +
		"    componentType: redis\n" +
		"    dependencies:\n" +
		"      - componentRef: a\n" +
		"        isRequired: true\n"
	_, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y,
	})
	require.Error(t, err)
	assert.Len(t, envStoreInst.envs, 0, "environment should be rolled back after SaveCanvas validation failure")
	assert.Len(t, compStore.instances, 0)
}

func TestImportEnvironment_RollbackRestoresComponentCount(t *testing.T) {
	mysqlTpl := &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true, Category: "db", Version: "1",
	}
	redisTpl := &model.ComponentTemplate{
		TemplateID: "tpl-redis", Provider: "system", ComponentType: "redis",
		Status: model.StatusPublished, Enabled: true, Category: "cache", Version: "1",
	}

	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	envStoreInst := newMockEnvStore()
	baseCompStore := newMockComponentInstanceStore()
	compStore := &createFailingComponentStore{
		mockComponentInstanceStore: baseCompStore,
		failOnRef:                  "b",
	}
	tplStore := newMockComponentTemplateStore()
	tplStore.templates[mysqlTpl.TemplateID] = mysqlTpl
	tplStore.templates[redisTpl.TemplateID] = redisTpl
	tplStore.byProviderType["system\x00mysql"] = mysqlTpl
	tplStore.byProviderType["system\x00redis"] = redisTpl

	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(compStore),
		WithComponentTemplateStore(tplStore),
		WithDepValidator(depgraph.NewValidator()),
	)

	y := "\n" +
		`version: "1"` + "\n" +
		"kind: Environment\n" +
		"environment:\n" +
		"  name: partial-fail\n" +
		"components:\n" +
		"  - name: a\n" +
		"    componentRef: a\n" +
		"    provider: system\n" +
		"    componentType: mysql\n" +
		"  - name: b\n" +
		"    componentRef: b\n" +
		"    provider: system\n" +
		"    componentType: redis\n"

	_, err := svc.ImportEnvironment(context.Background(), &pb.ImportEnvironmentRequest{
		SpaceId: "space-001", YamlContent: y,
	})
	require.Error(t, err)
	assert.Len(t, envStoreInst.envs, 0, "environment should be rolled back on import failure")
	assert.Equal(
		t,
		0,
		spaceStore.componentCountDeltaBySpace["space-001"],
		"component count delta should be restored after rollback",
	)
}
