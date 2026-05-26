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
