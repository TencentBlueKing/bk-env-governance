package spacebcsproject

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupTestStore(t *testing.T) (Store, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.SpaceBcsProject{}))
	return NewMySQLStore(db), db
}

func seed(t *testing.T, db *gorm.DB, spaceID, projectCode, origin, projectName string) {
	t.Helper()
	require.NoError(t, db.Create(&model.SpaceBcsProject{
		SpaceID:     spaceID,
		ProjectCode: projectCode,
		Origin:      origin,
		ProjectName: projectName,
	}).Error)
}

func TestListBySpaceID(t *testing.T) {
	t.Parallel()
	store, db := setupTestStore(t)
	ctx := context.Background()

	seed(t, db, "space-1", "alpha", model.SpaceBcsProjectOriginCreated, "Alpha")
	seed(t, db, "space-1", "beta", model.SpaceBcsProjectOriginExisting, "Beta")
	seed(t, db, "space-2", "gamma", model.SpaceBcsProjectOriginExisting, "Gamma")

	bindings, err := store.ListBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.Len(t, bindings, 2)
	require.Equal(t, "alpha", bindings[0].ProjectCode)
	require.Equal(t, "Alpha", bindings[0].ProjectName)
	require.Equal(t, model.SpaceBcsProjectOriginCreated, bindings[0].Origin)
	require.Equal(t, "beta", bindings[1].ProjectCode)
}

func TestListBySpaceID_NoBindingsReturnsEmpty(t *testing.T) {
	t.Parallel()
	store, _ := setupTestStore(t)

	bindings, err := store.ListBySpaceID(context.Background(), "space-none")
	require.NoError(t, err)
	require.Empty(t, bindings)
}

func TestGetCreatedBySpaceID(t *testing.T) {
	t.Parallel()
	store, db := setupTestStore(t)
	ctx := context.Background()

	seed(t, db, "space-1", "alpha", model.SpaceBcsProjectOriginCreated, "Alpha")
	seed(t, db, "space-1", "beta", model.SpaceBcsProjectOriginExisting, "Beta")
	seed(t, db, "space-2", "gamma", model.SpaceBcsProjectOriginCreated, "Gamma")

	binding, err := store.GetCreatedBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.NotNil(t, binding)
	require.Equal(t, "alpha", binding.ProjectCode)
	require.Equal(t, model.SpaceBcsProjectOriginCreated, binding.Origin)
}

func TestGetCreatedBySpaceID_NoCreatedReturnsNil(t *testing.T) {
	t.Parallel()
	store, db := setupTestStore(t)
	ctx := context.Background()

	seed(t, db, "space-1", "beta", model.SpaceBcsProjectOriginExisting, "Beta")

	binding, err := store.GetCreatedBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.Nil(t, binding)

	binding, err = store.GetCreatedBySpaceID(ctx, "space-none")
	require.NoError(t, err)
	require.Nil(t, binding)
}

func TestGet(t *testing.T) {
	t.Parallel()
	store, db := setupTestStore(t)
	ctx := context.Background()

	seed(t, db, "space-1", "alpha", model.SpaceBcsProjectOriginExisting, "Alpha")

	binding, err := store.Get(ctx, "space-1", "alpha")
	require.NoError(t, err)
	require.NotNil(t, binding)
	require.Equal(t, "Alpha", binding.ProjectName)
}

func TestGet_NotFoundReturnsNil(t *testing.T) {
	t.Parallel()
	store, db := setupTestStore(t)
	ctx := context.Background()

	seed(t, db, "space-1", "alpha", model.SpaceBcsProjectOriginExisting, "Alpha")

	binding, err := store.Get(ctx, "space-1", "missing")
	require.NoError(t, err)
	require.Nil(t, binding)

	// 别的空间关联的同名项目不算本空间的资产。
	binding, err = store.Get(ctx, "space-2", "alpha")
	require.NoError(t, err)
	require.Nil(t, binding)
}

func TestCreate(t *testing.T) {
	t.Parallel()
	store, _ := setupTestStore(t)
	ctx := context.Background()

	err := store.Create(ctx, &model.SpaceBcsProject{
		SpaceID:     "space-1",
		ProjectCode: "alpha",
		ProjectID:   "01234560123456e3acc1024d6bcs44b5",
		Origin:      model.SpaceBcsProjectOriginExisting,
		ProjectName: "Alpha",
	})
	require.NoError(t, err)

	got, err := store.Get(ctx, "space-1", "alpha")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "Alpha", got.ProjectName)
	require.Equal(t, "01234560123456e3acc1024d6bcs44b5", got.ProjectID)
	require.Equal(t, model.SpaceBcsProjectOriginExisting, got.Origin)
	require.Nil(t, got.CreatedSpaceID)
}
