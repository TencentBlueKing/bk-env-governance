package environment

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestBuildApplyPlanNameBasedClassificationAndPendingTransitions(t *testing.T) {
	t.Parallel()
	envID := uint64(10)
	existing := []*model.ComponentInstance{
		{BaseModel: model.BaseModel{ID: 1}, ComponentID: "random-id", EnvironmentID: &envID, Name: "keep", TemplateID: "tpl", InstanceType: "managed", InputConfig: model.JSON(`{"v":1}`)},
		{BaseModel: model.BaseModel{ID: 2}, ComponentID: "draft-id", EnvironmentID: &envID, Name: "draft-remove", TemplateID: "tpl", InstanceType: "managed", HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd},
		{BaseModel: model.BaseModel{ID: 3}, ComponentID: "remove-id", EnvironmentID: &envID, Name: "restore", TemplateID: "tpl", InstanceType: "managed", InputConfig: model.JSON(`{"v":1}`), HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove},
		{BaseModel: model.BaseModel{ID: 4}, ComponentID: "pending-id", EnvironmentID: &envID, Name: "sticky", TemplateID: "tpl", InstanceType: "managed", InputConfig: model.JSON(`{"v":1}`), DesiredConfig: model.JSON(`{"v":2}`), HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate},
		{BaseModel: model.BaseModel{ID: 5}, ComponentID: "draft-keep-id", EnvironmentID: &envID, Name: "draft-keep", TemplateID: "tpl", InstanceType: "managed", HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd},
	}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{
			{Name: "new", ComponentRef: "mysql", Provider: "system", InstanceType: "managed", InputConfig: map[string]any{"v": 1}},
			{Name: "keep", ComponentRef: "mysql", Provider: "system", InstanceType: "managed", InputConfig: map[string]any{"v": 1}},
			{Name: "restore", ComponentRef: "mysql", Provider: "system", InstanceType: "managed", InputConfig: map[string]any{"v": 1}},
			{Name: "sticky", ComponentRef: "mysql", Provider: "system", InstanceType: "managed", InputConfig: map[string]any{"v": 1}},
			{Name: "draft-keep", ComponentRef: "mysql", Provider: "system", InstanceType: "managed", InputConfig: map[string]any{"v": 2}},
		},
		ComponentsPresent: true,
	}
	template := &model.ComponentTemplate{TemplateID: "tpl", Name: "mysql", Provider: "system", Status: model.StatusPublished, Enabled: true}
	templates := map[string]*model.ComponentTemplate{
		"new": template, "keep": template, "restore": template, "sticky": template, "draft-keep": template,
	}
	deps := map[string]model.JSON{"new": nil, "keep": nil, "restore": nil, "sticky": nil, "draft-keep": nil}

	plan, err := buildApplyPlan("space-1", manifest, &model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo"}, existing, templates, deps)
	require.NoError(t, err)
	require.Equal(t, []string{"draft-keep", "new"}, plannedNames(plan.Creates))
	require.Equal(t, []string{"restore", "sticky"}, plannedNames(plan.Updates))
	require.Equal(t, []string{"draft-remove"}, plannedNames(plan.Deletes))
	require.Equal(t, []string{"keep"}, plannedNames(plan.Unchanged))
	require.Equal(t, pendingTransitionDeleteDraft, plan.Deletes[0].PendingTransition)
	require.Equal(t, pendingTransitionKeepAdd, plan.Creates[0].PendingTransition)
	require.Equal(t, pendingTransitionCancelRemove, plan.Updates[0].PendingTransition)
	require.Equal(t, pendingTransitionKeepConfigUpdate, plan.Updates[1].PendingTransition)
}

func plannedNames(items []*plannedComponent) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names
}

func TestBuildApplyPlanTreatsEmptyMetadataMapsAsCleared(t *testing.T) {
	t.Parallel()
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{
			Name:        "demo",
			Labels:      map[string]string{},
			Annotations: map[string]string{},
		},
		ComponentsPresent: true,
	}
	environment := &model.Environment{
		Name:        "demo",
		Labels:      nil,
		Annotations: nil,
	}

	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		environment,
		nil,
		map[string]*model.ComponentTemplate{},
		map[string]model.JSON{},
	)

	require.NoError(t, err)
	require.False(t, plan.EnvironmentMetadataWillUpdate)
}

func TestBuildApplyPlanKeepsDependencyPendingUntilDeploy(t *testing.T) {
	t.Parallel()
	envID := uint64(10)
	template := &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "app", ComponentRef: "mysql", Provider: "system", InstanceType: "managed",
		}},
		ComponentsPresent: true,
	}
	oldDependencies := model.JSON(`[{"component_ref":"old","is_required":true}]`)
	newDependencies := model.JSON(`[{"component_ref":"new","is_required":true}]`)
	existing := &model.ComponentInstance{
		ComponentID: "cmp-app", EnvironmentID: &envID, Name: "app",
		TemplateID: "tpl", InstanceType: "managed", InputConfig: model.JSON(`{}`),
		Dependencies: oldDependencies,
	}

	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo"},
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"app": template},
		map[string]model.JSON{"app": newDependencies},
	)
	require.NoError(t, err)
	require.Equal(t, pendingTransitionToConfigUpdate, plan.Updates[0].PendingTransition)

	existing.Dependencies = newDependencies
	existing.HasPendingChanges = true
	existing.PendingChangeType = model.PendingChangeTypeConfigUpdate
	plan, err = buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo"},
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"app": template},
		map[string]model.JSON{"app": newDependencies},
	)
	require.NoError(t, err)
	require.Equal(t, pendingTransitionKeepConfigUpdate, plan.Updates[0].PendingTransition)
	require.Empty(t, plan.Updates[0].ChangedBlocks)

	plan, err = buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo"},
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"app": template},
		map[string]model.JSON{"app": oldDependencies},
	)
	require.NoError(t, err)
	require.Equal(t, pendingTransitionKeepConfigUpdate, plan.Updates[0].PendingTransition)
	require.Equal(t, []string{"dependencies"}, plan.Updates[0].ChangedBlocks)
}

func TestBuildApplyPlanRejectsDuplicateNormalizedExistingNames(t *testing.T) {
	t.Parallel()
	template := &model.ComponentTemplate{TemplateID: "tpl"}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "mysql_main", ComponentRef: "mysql", InstanceType: model.InstanceTypeManaged,
		}},
	}
	_, err := buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{Name: "demo"},
		[]*model.ComponentInstance{
			{Name: "MYSQL_MAIN", TemplateID: "tpl", InstanceType: model.InstanceTypeManaged},
			{Name: "mysql_main", TemplateID: "tpl", InstanceType: model.InstanceTypeManaged},
		},
		map[string]*model.ComponentTemplate{"mysql_main": template},
		map[string]model.JSON{"mysql_main": model.JSON(`[]`)},
	)

	require.ErrorContains(t, err, "duplicate")
	require.ErrorContains(t, err, "mysql_main")
}

func TestBuildApplyPlanPendingAddCreateHasNoChangedBlocks(t *testing.T) {
	t.Parallel()
	envID := uint64(10)
	template := &model.ComponentTemplate{TemplateID: "tpl"}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "draft", ComponentRef: "mysql", InstanceType: model.InstanceTypeManaged,
			DisplayName: "new", InputConfig: map[string]any{"size": "large"},
		}},
	}
	existing := &model.ComponentInstance{
		EnvironmentID:     &envID,
		Name:              "draft",
		TemplateID:        "tpl",
		InstanceType:      model.InstanceTypeManaged,
		DisplayName:       "old",
		DesiredConfig:     model.JSON(`{"size":"small"}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
	}

	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo"},
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"draft": template},
		map[string]model.JSON{"draft": model.JSON(`[]`)},
	)

	require.NoError(t, err)
	require.Len(t, plan.Creates, 1)
	require.Empty(t, plan.Creates[0].ChangedBlocks)
}

func TestBuildApplyPlanDefensivelySnapshotsInputs(t *testing.T) {
	envID := uint64(10)
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: envID},
		Name:      "demo",
		Status:    model.StatusStopped,
	}
	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-app",
		EnvironmentID: &envID,
		Name:          "app",
		DisplayName:   "before",
		TemplateID:    "tpl",
		InstanceType:  model.InstanceTypeManaged,
		InputConfig:   model.JSON(`{"size":"small"}`),
	}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "app", DisplayName: "after", ComponentRef: "mysql",
			Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"size": "large"},
		}},
		ComponentsPresent: true,
	}
	template := &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system", Version: "1",
	}
	dependencies := model.JSON(`[{"component_ref":"shared","component_id":"cmp-shared","is_required":true}]`)

	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		environment,
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"app": template},
		map[string]model.JSON{"app": dependencies},
	)
	require.NoError(t, err)

	environment.Name = "mutated-env"
	existing.DisplayName = "mutated-existing"
	manifest.Components[0].DisplayName = "mutated-manifest"
	template.Version = "mutated-template"
	dependencies[0] = '{'

	require.Equal(t, "demo", plan.Environment.Name)
	require.Equal(t, "before", plan.Updates[0].Existing.DisplayName)
	require.Equal(t, "after", plan.Updates[0].Manifest.DisplayName)
	require.Equal(t, "1", plan.Updates[0].Template.Version)
	require.JSONEq(t,
		`[{"component_ref":"shared","component_id":"cmp-shared","is_required":true}]`,
		string(plan.Updates[0].Dependencies),
	)
}

func TestExecuteApplyPlanDoesNotMutatePlanOrBuildInputs(t *testing.T) {
	envID := uint64(10)
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: envID},
		Name:      "demo",
		Status:    model.StatusStopped,
	}
	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-app",
		EnvironmentID: &envID,
		Name:          "app",
		DisplayName:   "before",
		TemplateID:    "tpl",
		InstanceType:  model.InstanceTypeManaged,
		InputConfig:   model.JSON(`{"size":"small"}`),
	}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "app", DisplayName: "after", ComponentRef: "mysql",
			Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"size": "large"},
		}},
		ComponentsPresent: true,
	}
	template := &model.ComponentTemplate{TemplateID: "tpl", Name: "mysql", Provider: "system"}
	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		environment,
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"app": template},
		map[string]model.JSON{"app": model.JSON(`[]`)},
	)
	require.NoError(t, err)
	before, err := json.Marshal(plan)
	require.NoError(t, err)

	instanceStore := newMockComponentInstanceStore()
	instanceStore.instances[existing.ComponentID] = existing
	svc := NewService(
		WithEnvStore(newMockEnvStore()),
		WithComponentInstanceStore(instanceStore),
	)
	require.NoError(t, svc.executeApplyPlan(context.Background(), plan, environment))

	after, err := json.Marshal(plan)
	require.NoError(t, err)
	require.JSONEq(t, string(before), string(after))
	require.Equal(t, "before", existing.DisplayName)
	require.JSONEq(t, `{"size":"small"}`, string(existing.InputConfig))
}
