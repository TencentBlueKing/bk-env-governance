// Package space provides package functionality.
package space

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&model.Space{})
	require.NoError(t, err)

	return db
}

func intPtr(v int) *int { return &v }

func createTestSpace(name string, bkBizID int) *model.Space {
	return &model.Space{
		SpaceID:     "space-" + name,
		Name:        name,
		DisplayName: "Test Space " + name,
		Description: "test",
		Status:      "active",
		Owner:       "owner-1",
		BkBizID:     intPtr(bkBizID),
	}
}

func TestGetByBkBizID_Found(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLStore(db)
	ctx := context.Background()

	space := createTestSpace("biz-test-1", 100)
	err := store.Create(ctx, space)
	require.NoError(t, err)

	found, err := store.GetByBkBizID(ctx, 100)
	assert.NoError(t, err)
	assert.NotNil(t, found)
	assert.Equal(t, "biz-test-1", found.Name)
	assert.Equal(t, intPtr(100), found.BkBizID)
}

func TestGetByBkBizID_NotFound(t *testing.T) {
	db := setupTestDB(t)
	store := NewMySQLStore(db)
	ctx := context.Background()

	found, err := store.GetByBkBizID(ctx, 999)
	assert.NoError(t, err)
	assert.Nil(t, found)
}

func TestDeleteSpaceCommitsWithConfigSetSnapshots(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.ConfigSet{}, &model.ConfigSetVersion{}))
	ctx := context.Background()
	store := NewMySQLStore(db)
	sp := createTestSpace("configset", 1)
	require.NoError(t, store.Create(ctx, sp))
	require.NoError(t, db.Create(&model.ConfigSet{ConfigSetID: "b", SpaceID: sp.SpaceID, Name: "scripts"}).Error)
	require.NoError(t, db.Create(&model.ConfigSetVersion{ConfigSetID: "b", SpaceID: sp.SpaceID, Version: 1}).Error)
	require.NoError(t, db.Exec("CREATE TRIGGER fail_delete BEFORE UPDATE ON spaces BEGIN SELECT RAISE(ABORT, '模拟空间删除失败'); END").Error)
	require.Error(t, store.DeleteBySpaceID(ctx, sp.SpaceID))
	for _, record := range []any{&model.Space{}, &model.ConfigSet{}, &model.ConfigSetVersion{}} {
		var count int64
		require.NoError(t, db.Model(record).Where("space_id = ?", sp.SpaceID).Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
	require.NoError(t, db.Exec("DROP TRIGGER fail_delete").Error)
	require.NoError(t, store.DeleteBySpaceID(ctx, sp.SpaceID))
	for _, record := range []any{&model.Space{}, &model.ConfigSet{}, &model.ConfigSetVersion{}} {
		var count int64
		require.NoError(t, db.Model(record).Where("space_id = ?", sp.SpaceID).Count(&count).Error)
		require.Zero(t, count)
	}
}
