package iam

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

func setupTestStore(t *testing.T) Store {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.IAMGradeManager{}, &model.IAMRole{}))
	return NewMySQLStore(db)
}

func TestCreateAndGetGradeManagerBySpaceID(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateGradeManager(ctx, &model.IAMGradeManager{
		SpaceID:        "space-1",
		GradeManagerID: 1000,
	}))

	got, err := store.GetGradeManagerBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, 1000, got.GradeManagerID)
}

func TestGetGradeManagerBySpaceID_NotFoundReturnsNil(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)

	got, err := store.GetGradeManagerBySpaceID(context.Background(), "missing")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestCreateGradeManager_SpaceIDUnique(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateGradeManager(ctx, &model.IAMGradeManager{
		SpaceID:        "space-1",
		GradeManagerID: 1,
	}))
	require.Error(t, store.CreateGradeManager(ctx, &model.IAMGradeManager{
		SpaceID:        "space-1",
		GradeManagerID: 2,
	}))
}

func TestCreateAndGetAdminRoleBySpaceID(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateRole(ctx, &model.IAMRole{
		Name:           "space(space-1)-admin",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    3,
	}))

	got, err := store.GetAdminRoleBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, 3, got.UserGroupID)
	require.Equal(t, model.IAMRoleCodeAdmin, got.RoleCode)
	require.True(t, got.IsGradeManager)
}

func TestGetAdminRoleBySpaceID_NotFoundReturnsNil(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)

	got, err := store.GetAdminRoleBySpaceID(context.Background(), "missing")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestCreateRole_UserGroupIDUnique(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateRole(ctx, &model.IAMRole{
		Name:           "space(space-1)-admin",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    3,
	}))
	require.Error(t, store.CreateRole(ctx, &model.IAMRole{
		Name:        "space(space-2)-developer",
		RoleCode:    "developer",
		SpaceID:     "space-2",
		UserGroupID: 3,
	}))
}

func TestCreateRole_SameSpaceMultipleRoleCodes(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateRole(ctx, &model.IAMRole{
		Name:           "space(space-1)-admin",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    3,
	}))
	require.NoError(t, store.CreateRole(ctx, &model.IAMRole{
		Name:        "space(space-1)-developer",
		RoleCode:    "developer",
		SpaceID:     "space-1",
		UserGroupID: 4,
	}))

	admin, err := store.GetAdminRoleBySpaceID(ctx, "space-1")
	require.NoError(t, err)
	require.Equal(t, 3, admin.UserGroupID)
	require.Equal(t, model.IAMRoleCodeAdmin, admin.RoleCode)
}

func TestCreateRole_SpaceRoleCodeUnique(t *testing.T) {
	t.Parallel()
	store := setupTestStore(t)
	ctx := context.Background()

	require.NoError(t, store.CreateRole(ctx, &model.IAMRole{
		Name:           "space(space-1)-admin",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    3,
	}))
	require.Error(t, store.CreateRole(ctx, &model.IAMRole{
		Name:           "space(space-1)-admin-dup",
		RoleCode:       model.IAMRoleCodeAdmin,
		SpaceID:        "space-1",
		IsGradeManager: true,
		UserGroupID:    5,
	}))
}
