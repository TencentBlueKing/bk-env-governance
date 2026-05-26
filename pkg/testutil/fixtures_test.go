// Package testutil provides package functionality.
package testutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestSpaceFixture(t *testing.T) {
	t.Run("default space has valid fields", func(t *testing.T) {
		space := NewSpaceFixture().Build()
		assert.NotEmpty(t, space.SpaceID)
		assert.NotEmpty(t, space.Name)
		assert.Equal(t, "active", space.Status)
		assert.NotEmpty(t, space.Owner)
	})

	t.Run("builder overrides fields", func(t *testing.T) {
		space := NewSpaceFixture().
			WithName("my-space").
			WithOwner("test-user").
			WithDisplayName("My Space").
			Build()
		assert.Equal(t, "my-space", space.Name)
		assert.Equal(t, "test-user", space.Owner)
		assert.Equal(t, "My Space", space.DisplayName)
	})
}

func TestEnvironmentFixture(t *testing.T) {
	t.Run("default environment has valid fields", func(t *testing.T) {
		env := NewEnvironmentFixture().Build()
		assert.NotEmpty(t, env.EnvironmentID)
		assert.NotEmpty(t, env.SpaceID)
		assert.NotEmpty(t, env.Name)
		assert.Equal(t, "undeployed", env.Status)
	})

	t.Run("builder overrides fields", func(t *testing.T) {
		env := NewEnvironmentFixture().
			WithSpaceID("space-123").
			WithName("prod").
			WithStatus("running").
			Build()
		assert.Equal(t, "space-123", env.SpaceID)
		assert.Equal(t, "prod", env.Name)
		assert.Equal(t, "running", env.Status)
	})
}

func TestComponentFixture(t *testing.T) {
	t.Run("default component has valid fields", func(t *testing.T) {
		comp := NewComponentFixture().Build()
		assert.NotEmpty(t, comp.ComponentID)
		assert.NotEmpty(t, comp.SpaceID)
		assert.NotEmpty(t, comp.Name)
	})

	t.Run("builder overrides fields", func(t *testing.T) {
		envID := uint64(1)
		comp := NewComponentFixture().
			WithSpaceID("space-abc").
			WithEnvironmentID(&envID).
			WithName("mysql-main").
			Build()
		assert.Equal(t, "space-abc", comp.SpaceID)
		require.NotNil(t, comp.EnvironmentID)
		assert.Equal(t, uint64(1), *comp.EnvironmentID)
		assert.Equal(t, "mysql-main", comp.Name)
	})
}

func TestFixturesWithDB(t *testing.T) {
	t.Run("fixtures can be persisted to test DB", func(t *testing.T) {
		db := SetupTestDB(t, &model.Space{}, &model.Environment{})

		space := NewSpaceFixture().WithName("db-test").Build()
		err := db.Create(&space).Error
		require.NoError(t, err)
		assert.NotZero(t, space.ID)

		env := NewEnvironmentFixture().WithSpaceID(space.SpaceID).Build()
		err = db.Create(&env).Error
		require.NoError(t, err)
		assert.NotZero(t, env.ID)
	})
}
