package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// newSpaceBcsProjectDB 每个用例一套独立的内存库，避免用例间通过残留行相互依赖。
func newSpaceBcsProjectDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&SpaceBcsProject{}))
	return db
}

func newCreatedBinding(spaceID, projectCode string) *SpaceBcsProject {
	return &SpaceBcsProject{
		SpaceID:     spaceID,
		ProjectCode: projectCode,
		Origin:      SpaceBcsProjectOriginCreated,
		ProjectName: projectCode,
	}
}

func newExistingBinding(spaceID, projectCode string) *SpaceBcsProject {
	return &SpaceBcsProject{
		SpaceID:     spaceID,
		ProjectCode: projectCode,
		Origin:      SpaceBcsProjectOriginExisting,
		ProjectName: projectCode,
	}
}

func TestSpaceBcsProject_CreatedWritesShadowColumn(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	created := newCreatedBinding("space-1", "alpha")
	require.NoError(t, db.Create(created).Error)
	require.NotNil(t, created.CreatedSpaceID)
	require.Equal(t, "space-1", *created.CreatedSpaceID)

	existing := newExistingBinding("space-1", "beta")
	require.NoError(t, db.Create(existing).Error)
	require.Nil(t, existing.CreatedSpaceID)
}

func TestSpaceBcsProject_OriginValues(t *testing.T) {
	t.Parallel()
	require.Equal(t, "created", SpaceBcsProjectOriginCreated)
	require.Equal(t, "existing", SpaceBcsProjectOriginExisting)
}

func TestSpaceBcsProject_SpaceIDAndProjectCodeAreUnique(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	require.NoError(t, db.Create(newCreatedBinding("space-1", "alpha")).Error)
	require.Error(t, db.Create(newExistingBinding("space-1", "alpha")).Error)
}

func TestSpaceBcsProject_AtMostOneCreatedPerSpace(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	require.NoError(t, db.Create(newCreatedBinding("space-1", "alpha")).Error)
	require.Error(t, db.Create(newCreatedBinding("space-1", "beta")).Error)

	// 内建基数是按空间约束的，别的空间不受影响。
	require.NoError(t, db.Create(newCreatedBinding("space-2", "gamma")).Error)
}

func TestSpaceBcsProject_SpaceCanBindMultipleProjects(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	require.NoError(t, db.Create(newCreatedBinding("space-1", "alpha")).Error)
	require.NoError(t, db.Create(newExistingBinding("space-1", "beta")).Error)
	require.NoError(t, db.Create(newExistingBinding("space-1", "gamma")).Error)
}

func TestSpaceBcsProject_RebindAfterUnbind(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	row := newExistingBinding("space-1", "alpha")
	require.NoError(t, db.Create(row).Error)
	require.NoError(t, db.Delete(row).Error)
	require.NoError(t, db.Create(newExistingBinding("space-1", "alpha")).Error)
}

func TestSpaceBcsProjectTableName(t *testing.T) {
	t.Parallel()
	require.Equal(t, "space_bcs_projects", SpaceBcsProject{}.TableName())
}

func TestSpaceBcsProject_InvalidOriginRejected(t *testing.T) {
	t.Parallel()
	db := newSpaceBcsProjectDB(t)

	err := db.Create(&SpaceBcsProject{
		SpaceID:     "space-1",
		ProjectCode: "alpha",
		Origin:      "other",
		ProjectName: "alpha",
	}).Error
	require.Error(t, err)
	require.Contains(t, err.Error(), "origin")
}
