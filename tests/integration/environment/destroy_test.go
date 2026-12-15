//go:build integration

package environment_test

import (
	"context"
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

func TestDestroyEnvironmentEmptyAndDryRunInMySQL(t *testing.T) {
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
	space := &model.Space{
		SpaceID: "space-destroy-it",
		Name:    "destroy-it",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 1,
		},
	}
	require.NoError(t, spaceStore.Create(ctx, space))

	env := &model.Environment{
		EnvironmentID: "env-destroy-it",
		SpaceID:       space.SpaceID,
		Name:          "destroy-env",
		DisplayName:   "Destroy Env",
		Status:        model.StatusUndeployed,
	}
	require.NoError(t, envStore.Create(ctx, env))

	svc := environmentservice.NewService(
		environmentservice.WithSpaceStore(spaceStore),
		environmentservice.WithEnvStore(envStore),
		environmentservice.WithComponentInstanceStore(instanceStore),
		environmentservice.WithComponentTemplateStore(templateStore),
	)

	dry, err := svc.DestroyEnvironment(ctx, &pb.DestroyEnvironmentRequest{
		SpaceId: space.SpaceID, EnvironmentId: env.EnvironmentID, DryRun: true,
	})
	require.NoError(t, err)
	require.True(t, dry.GetDryRun())
	require.False(t, dry.GetDeleted())
	got, err := envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
	require.NoError(t, err)
	require.NotNil(t, got)

	resp, err := svc.DestroyEnvironment(ctx, &pb.DestroyEnvironmentRequest{
		SpaceId: space.SpaceID, EnvironmentId: env.EnvironmentID,
	})
	require.NoError(t, err)
	require.True(t, resp.GetDeleted())
	require.Empty(t, resp.GetTaskId())

	got, err = envStore.GetByEnvironmentID(ctx, env.EnvironmentID)
	require.NoError(t, err)
	require.Nil(t, got)

	updatedSpace, err := spaceStore.GetBySpaceID(ctx, space.SpaceID)
	require.NoError(t, err)
	require.Equal(t, 0, updatedSpace.Statistics.EnvironmentCount)
}
