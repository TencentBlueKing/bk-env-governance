//go:build integration

package environment_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	environmentservice "github.com/Tencent/bk-env-governance/internal/environment"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/tests/integration/internal/testmysql"
	"github.com/stretchr/testify/require"
)

type failComponentUpdateStore struct {
	componentstore.ComponentInstanceStore
	componentID string
}

type failOnceRestoreStore struct {
	componentstore.ComponentInstanceStore
	failed bool
}

func (store *failOnceRestoreStore) RestoreDeleted(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	if !store.failed {
		store.failed = true
		return errors.New("injected transient restore failure")
	}
	return store.ComponentInstanceStore.RestoreDeleted(ctx, instance)
}

type failOnceCountSpaceStore struct {
	spacestore.SpaceStore
	failed bool
}

func (store *failOnceCountSpaceStore) IncrementComponentCountBySpaceID(
	ctx context.Context,
	spaceID string,
	delta int,
) error {
	if delta == -1 && !store.failed {
		store.failed = true
		return errors.New("injected count failure")
	}
	return store.SpaceStore.IncrementComponentCountBySpaceID(ctx, spaceID, delta)
}

func (store *failComponentUpdateStore) Update(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	if instance != nil && instance.ComponentID == store.componentID {
		return errors.New("injected update failure")
	}
	return store.ComponentInstanceStore.Update(ctx, instance)
}

func TestApplyEnvironmentClearsDeclaredMetadataInMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{},
		&model.Environment{},
		&model.ComponentTemplate{},
		&model.ComponentInstance{},
	))
	spaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	instanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()

	require.NoError(t, spaceStore.Create(ctx, &model.Space{
		SpaceID: "space-apply", Name: "space-apply", DisplayName: "Apply",
	}))
	environment := &model.Environment{
		EnvironmentID: "env-apply", SpaceID: "space-apply", Name: "demo",
		DisplayName: "old", Description: "old", Status: model.StatusUndeployed,
		Labels: model.StringMap{"old": "label"}, Annotations: model.StringMap{"old": "annotation"},
	}
	require.NoError(t, envStore.Create(ctx, environment))

	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)
	_, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-apply",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
	})
	require.NoError(t, err)

	reloaded, err := envStore.GetByEnvironmentID(ctx, "env-apply")
	require.NoError(t, err)
	require.Empty(t, reloaded.DisplayName)
	require.Empty(t, reloaded.Description)
	require.Empty(t, reloaded.Labels)
	require.Empty(t, reloaded.Annotations)
}

func TestApplyEnvironmentDeletesPendingDraftAndDecrementsCountInMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{},
		&model.Environment{},
		&model.ComponentTemplate{},
		&model.ComponentInstance{},
	))
	spaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	instanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()

	require.NoError(t, spaceStore.Create(ctx, &model.Space{
		SpaceID: "space-apply-draft",
		Name:    "space-apply-draft",
		Statistics: model.SpaceStatistics{
			ComponentCount: 1,
		},
	}))
	environment := &model.Environment{
		EnvironmentID: "env-apply-draft",
		SpaceID:       "space-apply-draft",
		Name:          "demo",
		Status:        model.StatusUndeployed,
	}
	require.NoError(t, envStore.Create(ctx, environment))
	require.NoError(t, templateStore.Create(ctx, &model.ComponentTemplate{
		TemplateID: "tpl-apply-draft",
		Name:       "mysql",
		Provider:   "system",
		Status:     model.StatusPublished,
		Enabled:    true,
	}))
	require.NoError(t, instanceStore.Create(ctx, &model.ComponentInstance{
		ComponentID:       "cmp-apply-draft",
		SpaceID:           "space-apply-draft",
		EnvironmentID:     &environment.ID,
		TemplateID:        "tpl-apply-draft",
		Name:              "mysql_main",
		InstanceType:      model.InstanceTypeManaged,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
	}))

	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)
	_, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-apply-draft",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
	})
	require.NoError(t, err)

	deleted, err := instanceStore.GetByComponentID(ctx, "cmp-apply-draft")
	require.NoError(t, err)
	require.Nil(t, deleted)
	reloadedSpace, err := spaceStore.GetBySpaceID(ctx, "space-apply-draft")
	require.NoError(t, err)
	require.Zero(t, reloadedSpace.Statistics.ComponentCount)
}

func TestApplyEnvironmentPreflightFailureHasZeroMySQLWrites(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{}, &model.Environment{}, &model.ComponentTemplate{}, &model.ComponentInstance{},
	))
	spaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	instanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()
	require.NoError(t, spaceStore.Create(ctx, &model.Space{SpaceID: "space-zero", Name: "space-zero"}))
	environment := &model.Environment{
		EnvironmentID: "env-zero", SpaceID: "space-zero", Name: "demo",
		DisplayName: "before", Status: model.StatusStopped,
	}
	require.NoError(t, envStore.Create(ctx, environment))
	require.NoError(t, templateStore.Create(ctx, &model.ComponentTemplate{
		TemplateID: "tpl-valid", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}))
	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)

	_, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-zero",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo, displayName: after}
components:
  - {name: valid, componentRef: mysql, provider: system, instanceType: managed}
  - {name: invalid, componentRef: missing, provider: system, instanceType: managed}
`,
	})
	require.Error(t, err)
	reloaded, err := envStore.GetByEnvironmentID(ctx, "env-zero")
	require.NoError(t, err)
	require.Equal(t, "before", reloaded.DisplayName)
	instances, total, err := instanceStore.ListByEnvironment(
		ctx, environment.ID, &componentstore.ListOptions{Page: 1, PageSize: 100},
	)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, instances)
}

func TestApplyEnvironmentPartialUpdateFailureKeepsCompleteCreatedDependenciesInMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{}, &model.Environment{}, &model.ComponentTemplate{}, &model.ComponentInstance{},
	))
	spaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	baseInstanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()
	require.NoError(t, spaceStore.Create(ctx, &model.Space{SpaceID: "space-partial", Name: "space-partial"}))
	environment := &model.Environment{
		EnvironmentID: "env-partial", SpaceID: "space-partial", Name: "demo", Status: model.StatusStopped,
	}
	require.NoError(t, envStore.Create(ctx, environment))
	require.NoError(t, templateStore.Create(ctx, &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}))
	require.NoError(t, baseInstanceStore.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-update", SpaceID: "space-partial", EnvironmentID: &environment.ID,
		TemplateID: "tpl", Name: "z-update", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{}`),
	}))
	failingStore := &failComponentUpdateStore{
		ComponentInstanceStore: baseInstanceStore,
		componentID:            "cmp-update",
	}
	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(failingStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)

	_, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-partial",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: a-create
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - {componentRef: z-update, isRequired: true}
  - name: z-update
    displayName: changed
    componentRef: mysql
    provider: system
    instanceType: managed
`,
	})
	require.ErrorContains(t, err, "injected update failure")
	instances, _, err := baseInstanceStore.ListByEnvironment(
		ctx, environment.ID, &componentstore.ListOptions{Page: 1, PageSize: 100},
	)
	require.NoError(t, err)
	var created *model.ComponentInstance
	for _, instance := range instances {
		if instance.Name == "a-create" {
			created = instance
		}
	}
	require.NotNil(t, created)
	dependencies, err := created.GetDependencies()
	require.NoError(t, err)
	require.Len(t, dependencies, 1)
	require.Equal(t, "cmp-update", dependencies[0].ComponentID)
}

func TestApplyEnvironmentRecoversPendingRemoveAndSharedRefsInMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{}, &model.Environment{}, &model.ComponentTemplate{}, &model.ComponentInstance{},
	))
	spaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	instanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()
	require.NoError(t, spaceStore.Create(ctx, &model.Space{SpaceID: "space-recover", Name: "space-recover"}))
	environment := &model.Environment{
		EnvironmentID: "env-recover", SpaceID: "space-recover", Name: "demo", Status: model.StatusStopped,
	}
	require.NoError(t, envStore.Create(ctx, environment))
	require.NoError(t, templateStore.Create(ctx, &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}))
	shared := &model.ComponentInstance{
		ComponentID: "cmp-shared", SpaceID: "space-recover", Name: "shared_db",
	}
	require.NoError(t, instanceStore.Create(ctx, shared))
	pending := &model.ComponentInstance{
		ComponentID: "cmp-app", SpaceID: "space-recover", EnvironmentID: &environment.ID,
		TemplateID: "tpl", Name: "app", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{}`), HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
	}
	require.NoError(t, instanceStore.Create(ctx, pending))
	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)
	manifestWithoutDependency := `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
`
	_, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-recover", YamlContent: manifestWithoutDependency,
	})
	require.NoError(t, err)
	recovered, err := instanceStore.GetByComponentID(ctx, "cmp-app")
	require.NoError(t, err)
	require.False(t, recovered.HasPendingChanges)

	manifestWithDependency := `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - {componentRef: shared_db, isRequired: true}
`
	_, err = service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-recover", YamlContent: manifestWithDependency,
	})
	require.NoError(t, err)
	reloadedShared, err := instanceStore.GetByComponentID(ctx, "cmp-shared")
	require.NoError(t, err)
	require.Contains(t, reloadedShared.SharedRefs, strconv.FormatUint(environment.ID, 10))

	_, err = service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-recover",
		YamlContent: manifestWithoutDependency,
	})
	require.NoError(t, err)
	reloadedShared, err = instanceStore.GetByComponentID(ctx, "cmp-shared")
	require.NoError(t, err)
	require.Empty(t, reloadedShared.SharedRefs)
}

func TestApplyEnvironmentRetriesTransientRestoreAndRemainsRetryConsistentInMySQL(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(
		&model.Space{}, &model.Environment{}, &model.ComponentTemplate{}, &model.ComponentInstance{},
	))
	baseSpaceStore := spacestore.NewMySQLStore(database.DB)
	envStore := environmentstore.NewMySQLEnvironmentStore(database.DB)
	baseInstanceStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	templateStore := componentstore.NewMySQLComponentTemplateStore(database.DB)
	ctx := context.Background()
	require.NoError(t, baseSpaceStore.Create(ctx, &model.Space{
		SpaceID: "space-retry", Name: "space-retry",
		Statistics: model.SpaceStatistics{ComponentCount: 1},
	}))
	environment := &model.Environment{
		EnvironmentID: "env-retry", SpaceID: "space-retry", Name: "demo", Status: model.StatusStopped,
	}
	require.NoError(t, envStore.Create(ctx, environment))
	require.NoError(t, templateStore.Create(ctx, &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}))
	require.NoError(t, baseInstanceStore.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-draft", SpaceID: "space-retry", EnvironmentID: &environment.ID,
		TemplateID: "tpl", Name: "draft", InstanceType: model.InstanceTypeManaged,
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd,
	}))
	spaceStore := &failOnceCountSpaceStore{SpaceStore: baseSpaceStore}
	instanceStore := &failOnceRestoreStore{ComponentInstanceStore: baseInstanceStore}
	service := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)
	request := &pb.ApplyEnvironmentRequest{
		SpaceId: "space-retry",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
	}

	_, err := service.ApplyEnvironment(ctx, request)
	require.ErrorContains(t, err, "injected count failure")
	restored, err := baseInstanceStore.GetByComponentID(ctx, "cmp-draft")
	require.NoError(t, err)
	require.NotNil(t, restored)
	reloadedSpace, err := baseSpaceStore.GetBySpaceID(ctx, "space-retry")
	require.NoError(t, err)
	require.Equal(t, 1, reloadedSpace.Statistics.ComponentCount)

	_, err = service.ApplyEnvironment(ctx, request)
	require.NoError(t, err)
	deleted, err := baseInstanceStore.GetByComponentID(ctx, "cmp-draft")
	require.NoError(t, err)
	require.Nil(t, deleted)
	reloadedSpace, err = baseSpaceStore.GetBySpaceID(ctx, "space-retry")
	require.NoError(t, err)
	require.Zero(t, reloadedSpace.Statistics.ComponentCount)
}
